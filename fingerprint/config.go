package fingerprint

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
)

// AlgorithmVersion changes when extraction semantics change. Rebuild catalogs
// produced by the original engine before using this version's queries.
const AlgorithmVersion = "spectralspy-v2"

// Config describes extraction. Start with DefaultConfig and change only the
// required settings. Samples must already be mono at SampleRate.
type Config struct {
	SampleRate           int
	WindowSize           int
	HopSize              int
	PeakNeighborhoodTime int
	PeakNeighborhoodFreq int
	TargetTimeStart      int
	TargetTimeEnd        int
	TargetFreqBins       int
	MaxFanOut            int
	MaxPeaksPerFrame     int
	ThresholdFactor      float64
	// Workers is a per-call limit; zero uses runtime.GOMAXPROCS(0).
	Workers int
}

func DefaultConfig() Config {
	return Config{
		SampleRate: SAMPLE_RATE, WindowSize: WINDOW_SIZE, HopSize: HOP_SIZE,
		PeakNeighborhoodTime: PEAK_NEIGHBORHOOD_TIME,
		PeakNeighborhoodFreq: PEAK_NEIGHBORHOOD_FREQ,
		TargetTimeStart:      TARGET_ZONE_TIME_START, TargetTimeEnd: TARGET_ZONE_TIME_END,
		TargetFreqBins: TARGET_ZONE_FREQ_BINS, MaxFanOut: MAX_FAN_OUT,
		MaxPeaksPerFrame: MAX_PEAKS_PER_FRAME, ThresholdFactor: CFAR_FACTOR,
	}
}

func (c Config) Validate() error {
	switch {
	case c.SampleRate <= 0:
		return fmt.Errorf("sample rate must be positive")
	case c.WindowSize < 2:
		return fmt.Errorf("window size must be at least two")
	case c.HopSize <= 0 || c.HopSize > c.WindowSize:
		return fmt.Errorf("hop size must be between one and window size")
	case c.PeakNeighborhoodTime < 0 || c.PeakNeighborhoodFreq < 0:
		return fmt.Errorf("peak neighborhoods must be nonnegative")
	case c.TargetTimeStart < 1 || c.TargetTimeEnd < c.TargetTimeStart:
		return fmt.Errorf("target time range must be forward and ordered")
	case c.TargetFreqBins < 0 || c.MaxFanOut < 1 || c.MaxPeaksPerFrame < 1:
		return fmt.Errorf("target frequency radius must be nonnegative and peak limits positive")
	case math.IsNaN(c.ThresholdFactor) || math.IsInf(c.ThresholdFactor, 0) || c.ThresholdFactor <= 0:
		return fmt.Errorf("threshold factor must be finite and positive")
	case c.Workers < 0:
		return fmt.Errorf("workers must be nonnegative")
	}
	return nil
}

// Profile identifies compatible extraction settings. Workers is excluded because
// concurrency does not affect fingerprint content. Persist this beside a catalog
// when implementing storage that supports metadata.
type Profile struct {
	Version    string
	ID         string
	SampleRate int
	HopSize    int
}

func (c Config) profile() Profile {
	c.Workers = 0
	data, _ := json.Marshal(c) // validated Config contains only finite scalars
	sum := sha256.Sum256(append([]byte(AlgorithmVersion+":"), data...))
	return Profile{Version: AlgorithmVersion, ID: hex.EncodeToString(sum[:]), SampleRate: c.SampleRate, HopSize: c.HopSize}
}

// Compatible reports exact extraction compatibility, including timing units.
func (p Profile) Compatible(other Profile) bool {
	return p.ID != "" && p == other
}
