package fingerprint

import (
	"context"
	"fmt"
	"math"
	"time"
)

// Result carries extraction provenance along with fingerprints, nonempty peak
// frames, and stage timings. Profile must match the catalog used for matching.
type Result struct {
	Fingerprints []Fingerprint
	Peaks        [][]ConstellationPoint
	Profile      Profile
	Metrics      StageMetrics
}

// Process extracts fingerprints. It returns no partial result on error. Samples
// must be finite mono values at the configured sample rate; input is not modified.
func (e *Engine) Process(ctx context.Context, samples []float64) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	total := time.Now()
	for i, s := range samples {
		if i%1024 == 0 {
			if err := ctx.Err(); err != nil {
				return Result{}, err
			}
		}
		if math.IsNaN(s) || math.IsInf(s, 0) || math.Abs(s) > math.Sqrt(math.MaxFloat64)/float64(e.config.WindowSize) {
			return Result{}, fmt.Errorf("%w: nonfinite or overflowing value at %d", ErrInvalidSamples, i)
		}
	}
	result := Result{Profile: e.profile}
	t := time.Now()
	sg := e.buildSpectrogram(ctx, samples)
	result.Metrics.SpectrogramDuration = time.Since(t)
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	t = time.Now()
	peaks := e.findPeaks(ctx, sg)
	result.Metrics.PeakFindDuration = time.Since(t)
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	t = time.Now()
	result.Fingerprints = e.generateHashEntries(ctx, peaks)
	result.Metrics.HashGenDuration = time.Since(t)
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	for _, frame := range peaks {
		if len(frame) > 0 {
			result.Peaks = append(result.Peaks, frame)
		}
	}
	result.Metrics.TotalDuration = time.Since(total)
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	return result, nil
}

// Process is the compatibility helper for the default engine. Errors produce nil;
// new callers should use Default().Process to receive explicit errors and metadata.
func Process(ctx context.Context, samples []float64) []Fingerprint {
	result, _ := defaultEngine.Process(ctx, samples)
	return result.Fingerprints
}

func ProcessWithPeaks(ctx context.Context, samples []float64) ([]Fingerprint, [][]ConstellationPoint) {
	result, _ := defaultEngine.Process(ctx, samples)
	return result.Fingerprints, result.Peaks
}

func ProcessWithMetrics(ctx context.Context, samples []float64) ([]Fingerprint, StageMetrics) {
	result, _ := defaultEngine.Process(ctx, samples)
	return result.Fingerprints, result.Metrics
}
