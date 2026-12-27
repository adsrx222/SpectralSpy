package matching

import (
	"fmt"
	"math"

	"github.com/adsrx222/SpectralSpy/fingerprint"
)

func DefaultConfig() Config {
	return Config{Profile: fingerprint.Default().Profile(), MinAlignedMatches: 1, MinConfidence: 1}
}

func New(config Config) (*Matcher, error) {
	if config.Profile.Version != fingerprint.AlgorithmVersion || config.Profile.ID == "" || config.Profile.SampleRate <= 0 || config.Profile.HopSize <= 0 {
		return nil, fmt.Errorf("matching configuration: invalid fingerprint profile")
	}
	if config.MinAlignedMatches < 1 || !finite(config.MinScore) || config.MinScore < 0 || !finite(config.MinConfidence) || config.MinConfidence < 1 {
		return nil, fmt.Errorf("matching configuration: minimum matches must be positive, score nonnegative, and confidence at least one")
	}
	return &Matcher{config: config}, nil
}

func (m *Matcher) Config() Config { return m.config }

var defaultMatcher = func() *Matcher {
	m, err := New(DefaultConfig())
	if err != nil {
		panic(err)
	}
	return m
}()

// Default returns the shared immutable matcher. Match is safe for concurrent use
// if callers do not modify its input slices or occurrence map during a call.
func Default() *Matcher { return defaultMatcher }

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
