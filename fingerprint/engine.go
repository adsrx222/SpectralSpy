package fingerprint

import (
	"context"
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
)

var ErrInvalidSamples = errors.New("invalid audio samples")

// Engine is immutable after construction and safe for concurrent calls. Callers
// must not modify input samples while extraction is running.
type Engine struct {
	config  Config
	profile Profile
	window  []float64
	weights []float64
}

func New(config Config) (*Engine, error) {
	if err := config.Validate(); err != nil {
		return nil, fmt.Errorf("fingerprint configuration: %w", err)
	}
	e := &Engine{config: config, profile: config.profile()}
	e.window = make([]float64, config.WindowSize)
	for n := range e.window {
		e.window[n] = 0.5 * (1 - math.Cos(2*math.Pi*float64(n)/float64(config.WindowSize-1)))
	}
	e.weights = make([]float64, config.WindowSize/2+1)
	for k := range e.weights {
		freq := float64(k) * float64(config.SampleRate) / float64(config.WindowSize)
		switch {
		case freq < 150:
			e.weights[k] = math.Pow(freq/150, 2)
		case freq <= 5000:
			e.weights[k] = 1
		case freq <= 8000:
			e.weights[k] = math.Exp(-(freq - 5000) / 1000)
		}
	}
	return e, nil
}

func (e *Engine) Config() Config   { return e.config }
func (e *Engine) Profile() Profile { return e.profile }

var defaultEngine = func() *Engine {
	e, err := New(DefaultConfig())
	if err != nil {
		panic(err)
	}
	return e
}()

// Default returns the shared immutable engine with DefaultConfig.
func Default() *Engine { return defaultEngine }

func (e *Engine) parallel(ctx context.Context, frames int, work func(start, end int)) {
	if frames == 0 || ctx.Err() != nil {
		return
	}
	workers := e.config.Workers
	if workers == 0 {
		workers = runtime.GOMAXPROCS(0)
	}
	workers = min(workers, frames)
	chunk := 1 + (frames-1)/workers
	var wg sync.WaitGroup
	for start := 0; start < frames; start += chunk {
		end := min(start+chunk, frames)
		wg.Add(1)
		go func() {
			defer wg.Done()
			work(start, end)
		}()
	}
	wg.Wait()
}
