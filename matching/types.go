package matching

import "github.com/adsrx222/SpectralSpy/fingerprint"

// Occurrence is a stored fingerprint, independent of the storage backend.
// AnchorTime is in samples. Weight must be finite and positive. The containing
// map's hash key is authoritative; Hash is retained for existing callers.
type Occurrence struct {
	Hash       uint64
	SongID     string
	AnchorTime float64
	Weight     float64
}

// DBEntry is retained as a source-compatible name for Occurrence.
type DBEntry = Occurrence

type Decision string

const (
	Matched   Decision = "matched"
	NoMatch   Decision = "no_match"
	Ambiguous Decision = "ambiguous"
)

// Candidate contains evidence from its strongest single offset bin. Each distinct
// query occurrence contributes at most one vote to a bin.
type Candidate struct {
	SongID         string
	Score          float64
	AlignedMatches int
	TimeOffset     float64 // seconds
}

// Result retains evidence even when the configured acceptance policy rejects it.
// Confidence is an evidence ratio, not a probability. Without a runner-up it is
// the best score, preserving the existing HTTP confidence convention.
type Result struct {
	Decision                Decision
	Best                    Candidate
	RunnerUp                Candidate
	Confidence              float64
	UniqueQueryFingerprints int
}

// Config separates alignment timing from acceptance policy. Profile must describe
// both the query and catalog. Default thresholds retain permissive acceptance;
// tune stricter settings against independent positive and negative queries.
type Config struct {
	Profile           fingerprint.Profile
	MinAlignedMatches int
	MinScore          float64
	MinConfidence     float64 // applied only when a runner-up exists
}

type Matcher struct{ config Config }

type offsetKey struct {
	song string
	bin  int64
}

type evidence struct {
	score   float64
	matches int
}
