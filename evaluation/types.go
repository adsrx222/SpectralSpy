// Package evaluation measures extraction, matching, and catalog identification
// using samples supplied by its caller. It has no database, HTTP, or codec dependency.
package evaluation

import (
	"context"
	"time"

	"github.com/adsrx222/SpectralSpy/fingerprint"
	"github.com/adsrx222/SpectralSpy/matching"
)

type Track struct {
	ID      string
	Samples []float64
	Source  string
}

type Corpus struct{ Catalog, Unknown []Track }

type Condition struct {
	Name   string             `json:"name"`
	Kind   string             `json:"kind"`
	Params map[string]float64 `json:"parameters"`
}

type Config struct {
	Seed            int64              `json:"seed"`
	Durations       []float64          `json:"durations_seconds"`
	QueriesPerTrack int                `json:"queries_per_track_per_duration"`
	Repeats         int                `json:"timing_repeats"`
	Warmup          int                `json:"timing_warmup"`
	OffsetTolerance float64            `json:"offset_tolerance_seconds"`
	Engine          fingerprint.Config `json:"engine"`
	Matcher         matching.Config    `json:"matcher"`
	Conditions      []Condition        `json:"conditions"`
}

// Transform handles optional codec/filter conditions. Preparation is outside
// performance timing. Implementations must not modify the supplied samples.
type Transform func(ctx context.Context, samples []float64, sampleRate int, condition Condition) ([]float64, error)

type TrackInfo struct {
	ID       string  `json:"id"`
	Source   string  `json:"source"`
	Samples  int     `json:"samples"`
	Duration float64 `json:"duration_seconds"`
	SHA256   string  `json:"normalized_samples_sha256"`
}

type Query struct {
	ID          string  `json:"id"`
	TrackID     string  `json:"source_track_id"`
	Known       bool    `json:"known"`
	StartSample int     `json:"start_sample"`
	SampleCount int     `json:"sample_count"`
	Duration    float64 `json:"duration_seconds"`
}

type Timing struct {
	QueryID              string  `json:"query_id"`
	Duration             float64 `json:"audio_duration_seconds"`
	Repeat               int     `json:"repeat"`
	Seconds              float64 `json:"seconds"`
	Fingerprints         int     `json:"query_fingerprints"`
	CandidateOccurrences int     `json:"candidate_occurrences,omitempty"`
	CandidateSongs       int     `json:"candidate_songs,omitempty"`
}

type Outcome string

const (
	Correct         Outcome = "correct_identification"
	Wrong           Outcome = "wrong_identification"
	RejectedKnown   Outcome = "rejected_known"
	FalseAccept     Outcome = "false_accept_unknown"
	RejectedUnknown Outcome = "rejected_unknown"
)

type Trial struct {
	QueryID              string             `json:"query_id"`
	TrackID              string             `json:"source_track_id"`
	Known                bool               `json:"known"`
	Duration             float64            `json:"reference_duration_seconds"`
	ActualDuration       float64            `json:"transformed_duration_seconds"`
	Condition            string             `json:"condition"`
	Outcome              Outcome            `json:"outcome"`
	Decision             matching.Decision  `json:"decision"`
	Best                 matching.Candidate `json:"best"`
	RunnerUp             matching.Candidate `json:"runner_up"`
	Confidence           float64            `json:"confidence"`
	Fingerprints         int                `json:"fingerprints"`
	CandidateOccurrences int                `json:"candidate_occurrences"`
	ExpectedOffset       *float64           `json:"expected_offset_seconds"`
	OffsetError          *float64           `json:"absolute_offset_error_seconds"`
	HashPrecision        *float64           `json:"unique_hash_precision"`
	HashRecall           *float64           `json:"unique_hash_recall"`
}

type Latency struct {
	Count int      `json:"count"`
	Mean  float64  `json:"mean_seconds"`
	P50   float64  `json:"p50_seconds"`
	P95   *float64 `json:"p95_seconds"`
	P99   *float64 `json:"p99_seconds"`
}

type Performance struct {
	Duration                 float64 `json:"audio_duration_seconds"`
	Latency                  Latency `json:"latency"`
	MeanFingerprints         float64 `json:"mean_query_fingerprints"`
	MeanDensity              float64 `json:"mean_fingerprints_per_audio_second"`
	MeanRealTimeFactor       float64 `json:"mean_real_time_factor"`
	MeanCandidateOccurrences float64 `json:"mean_candidate_occurrences"`
	MeanCandidateSongs       float64 `json:"mean_candidate_songs"`
}

type Quality struct {
	Condition             string   `json:"condition"`
	Duration              float64  `json:"duration_seconds"`
	KnownQueries          int      `json:"known_queries"`
	UnknownQueries        int      `json:"unknown_queries"`
	KnownTracks           int      `json:"known_source_tracks"`
	UnknownTracks         int      `json:"unknown_source_tracks"`
	Correct               int      `json:"correct_identifications"`
	Wrong                 int      `json:"wrong_identifications"`
	RejectedKnown         int      `json:"rejected_known"`
	FalseAccepts          int      `json:"false_accepts"`
	RejectedUnknown       int      `json:"rejected_unknown"`
	CorrectRate           *float64 `json:"correct_identification_rate"`
	WrongRate             *float64 `json:"wrong_identification_rate"`
	KnownRejectionRate    *float64 `json:"known_rejection_rate"`
	FalseAcceptRate       *float64 `json:"unknown_false_accept_rate"`
	OffsetErrors          *Latency `json:"correct_match_absolute_offset_error"`
	OffsetWithinTolerance *float64 `json:"correct_match_offset_within_tolerance_rate"`
}

type Report struct {
	Version           int           `json:"report_version"`
	Kind              string        `json:"kind"`
	Started           time.Time     `json:"started_utc"`
	Completed         time.Time     `json:"completed_utc"`
	Config            Config        `json:"config"`
	Catalog           []TrackInfo   `json:"catalog"`
	Unknown           []TrackInfo   `json:"unknown"`
	Queries           []Query       `json:"queries"`
	Extraction        []Timing      `json:"extraction_observations"`
	Matching          []Timing      `json:"matching_observations"`
	Trials            []Trial       `json:"quality_trials"`
	ExtractionSummary []Performance `json:"extraction_summary"`
	MatchingSummary   []Performance `json:"matching_summary"`
	Quality           []Quality     `json:"identification_rejection_summary"`
	Robustness        []Quality     `json:"robustness_summary"`
}

type Runner struct {
	Config    Config
	Transform Transform
}

type preparedQuery struct {
	query   Query
	samples []float64
}

type qualityKey struct {
	condition string
	duration  float64
}
