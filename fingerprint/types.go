package fingerprint

import (
	"time"
)

type Spectrogram struct {
	Mags  [][]float64
	Times []float64
	BinHz float64
}

type ConstellationPoint struct {
	Timestamp float64
	Frequency float64
	Magnitude float64
	BinIndex  int
}

// Fingerprint identifies a spectral pair. AnchorTime is a sample position,
// despite its historical name; JSON field names retain the HTTP contract.
type Fingerprint struct {
	Hash       uint64  `json:"hash,string"`
	AnchorTime float64 `json:"anchor_time"`
}

type StageMetrics struct {
	SpectrogramDuration time.Duration `json:"spectrogram_duration"`
	PeakFindDuration    time.Duration `json:"peak_find_duration"`
	HashGenDuration     time.Duration `json:"hash_gen_duration"`
	TotalDuration       time.Duration `json:"total_duration"`
}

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

// Profile identifies compatible extraction settings. Workers is excluded because
// concurrency does not affect fingerprint content. Persist this beside a catalog
// when implementing storage that supports metadata.
type Profile struct {
	Version    string
	ID         string
	SampleRate int
	HopSize    int
}

// Engine is immutable after construction and safe for concurrent calls. Callers
// must not modify input samples while extraction is running.
type Engine struct {
	config  Config
	profile Profile
	window  []float64
	weights []float64
}

// Result carries extraction provenance along with fingerprints, nonempty peak
// frames, and stage timings. Profile must match the catalog used for matching.
type Result struct {
	Fingerprints []Fingerprint
	Peaks        [][]ConstellationPoint
	Profile      Profile
	Metrics      StageMetrics
}
