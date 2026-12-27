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
