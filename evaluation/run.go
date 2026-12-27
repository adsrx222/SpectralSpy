package evaluation

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"math/rand"
	"sort"
	"time"

	"github.com/adsrx222/SpectralSpy/fingerprint"
	"github.com/adsrx222/SpectralSpy/matching"
)

type Runner struct {
	Config    Config
	Transform Transform
}

type preparedQuery struct {
	query   Query
	samples []float64
}

// Run indexes full catalog tracks and replays the same sampled excerpts under
// every condition. Timed extraction excludes indexing, decoding and transforms;
// timed matching excludes candidate retrieval. Quality is counted once per case,
// never once per timing repeat. Inputs must not be modified during the run.
func (r Runner) Run(ctx context.Context, corpus Corpus) (Report, error) {
	report := Report{Version: 1, Kind: "core_evaluation", Started: time.Now().UTC(), Config: r.Config}
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	if err := r.Config.Validate(); err != nil {
		return Report{}, err
	}
	catalog, unknown, err := validateCorpus(ctx, corpus, r.Config)
	if err != nil {
		return Report{}, err
	}
	report.Catalog = catalog
	report.Unknown = unknown
	engine, err := fingerprint.New(r.Config.Engine)
	if err != nil {
		return Report{}, err
	}
	matcher, err := matching.New(r.Config.Matcher)
	if err != nil {
		return Report{}, err
	}
	index := make(map[uint64][]matching.Occurrence)
	tracks := append([]Track(nil), corpus.Catalog...)
	sort.Slice(tracks, func(i, j int) bool { return tracks[i].ID < tracks[j].ID })
	for _, track := range tracks {
		extracted, err := engine.Process(ctx, track.Samples)
		if err != nil {
			return Report{}, fmt.Errorf("index %q: %w", track.ID, err)
		}
		if len(extracted.Fingerprints) == 0 {
			return Report{}, fmt.Errorf("catalog track %q produced no fingerprints", track.ID)
		}
		for _, fp := range extracted.Fingerprints {
			index[fp.Hash] = append(index[fp.Hash], matching.Occurrence{Hash: fp.Hash, SongID: track.ID, AnchorTime: fp.AnchorTime, Weight: 1})
		}
	}
	queries := prepareQueries(corpus, r.Config)
	for _, prepared := range queries {
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
		q := prepared.query
		report.Queries = append(report.Queries, q)
		clean, err := engine.Process(ctx, prepared.samples)
		if err != nil {
			return Report{}, fmt.Errorf("query %s: %w", q.ID, err)
		}
		for n := -r.Config.Warmup; n < r.Config.Repeats; n++ {
			t := time.Now()
			extracted, err := engine.Process(ctx, prepared.samples)
			elapsed := time.Since(t).Seconds()
			if err != nil {
				return Report{}, err
			}
			if n >= 0 {
				report.Extraction = append(report.Extraction, Timing{QueryID: q.ID, Duration: q.Duration, Repeat: n, Seconds: elapsed, Fingerprints: len(extracted.Fingerprints)})
			}
		}
		candidates, rows, songs := retrieve(clean.Fingerprints, index)
		var cleanMatch matching.Result
		for n := -r.Config.Warmup; n < r.Config.Repeats; n++ {
			t := time.Now()
			result, err := matcher.Match(ctx, clean.Fingerprints, candidates)
			elapsed := time.Since(t).Seconds()
			if err != nil {
				return Report{}, err
			}
			cleanMatch = result
			if n >= 0 {
				report.Matching = append(report.Matching, Timing{QueryID: q.ID, Duration: q.Duration, Repeat: n, Seconds: elapsed, Fingerprints: len(clean.Fingerprints), CandidateOccurrences: rows, CandidateSongs: songs})
			}
		}
		for _, condition := range r.Config.Conditions {
			if err := ctx.Err(); err != nil {
				return Report{}, err
			}
			extracted := clean
			result := cleanMatch
			candidateRows := rows
			actualDuration := q.Duration
			if condition.Kind != "clean" {
				samples, err := transform(ctx, prepared.samples, r.Config.Engine.SampleRate, condition, querySeed(r.Config.Seed, q.ID+":"+condition.Name), r.Transform)
				if err != nil {
					return Report{}, fmt.Errorf("query %s, condition %s: %w", q.ID, condition.Name, err)
				}
				if len(samples) == 0 {
					return Report{}, fmt.Errorf("condition %s returned empty audio", condition.Name)
				}
				actualDuration = float64(len(samples)) / float64(r.Config.Engine.SampleRate)
				extracted, err = engine.Process(ctx, samples)
				if err != nil {
					return Report{}, err
				}
				var subset map[uint64][]matching.Occurrence
				subset, candidateRows, _ = retrieve(extracted.Fingerprints, index)
				result, err = matcher.Match(ctx, extracted.Fingerprints, subset)
				if err != nil {
					return Report{}, err
				}
			}
			trial := classify(q, result, float64(q.StartSample)/float64(r.Config.Engine.SampleRate))
			trial.Condition = condition.Name
			trial.ActualDuration = actualDuration
			trial.Fingerprints = len(extracted.Fingerprints)
			trial.CandidateOccurrences = candidateRows
			trial.HashPrecision, trial.HashRecall = hashOverlap(clean.Fingerprints, extracted.Fingerprints)
			report.Trials = append(report.Trials, trial)
		}
	}
	report.ExtractionSummary = performanceSummary(report.Extraction)
	report.MatchingSummary = performanceSummary(report.Matching)
	for _, summary := range qualitySummary(report.Trials, r.Config.OffsetTolerance) {
		isClean := false
		for _, c := range r.Config.Conditions {
			if c.Name == summary.Condition {
				isClean = c.Kind == "clean"
				break
			}
		}
		if isClean {
			report.Quality = append(report.Quality, summary)
		} else {
			report.Robustness = append(report.Robustness, summary)
		}
	}
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	report.Completed = time.Now().UTC()
	return report, nil
}

func retrieve(query []fingerprint.Fingerprint, index map[uint64][]matching.Occurrence) (map[uint64][]matching.Occurrence, int, int) {
	subset := make(map[uint64][]matching.Occurrence)
	songs := make(map[string]bool)
	rows := 0
	seen := make(map[uint64]bool)
	for _, fp := range query {
		if seen[fp.Hash] {
			continue
		}
		seen[fp.Hash] = true
		entries := index[fp.Hash]
		if len(entries) == 0 {
			continue
		}
		subset[fp.Hash] = entries
		rows += len(entries)
		for _, entry := range entries {
			songs[entry.SongID] = true
		}
	}
	return subset, rows, len(songs)
}

func classify(q Query, result matching.Result, offset float64) Trial {
	trial := Trial{QueryID: q.ID, TrackID: q.TrackID, Known: q.Known, Duration: q.Duration,
		Decision: result.Decision, Best: result.Best, RunnerUp: result.RunnerUp, Confidence: result.Confidence}
	if q.Known {
		trial.ExpectedOffset = &offset
	}
	accepted := result.Decision == matching.Matched
	switch {
	case q.Known && accepted && result.Best.SongID == q.TrackID:
		trial.Outcome = Correct
		error := math.Abs(result.Best.TimeOffset - offset)
		trial.OffsetError = &error
	case q.Known && accepted:
		trial.Outcome = Wrong
	case q.Known:
		trial.Outcome = RejectedKnown
	case accepted:
		trial.Outcome = FalseAccept
	default:
		trial.Outcome = RejectedUnknown
	}
	return trial
}

func hashOverlap(clean, changed []fingerprint.Fingerprint) (*float64, *float64) {
	a, b := map[uint64]bool{}, map[uint64]bool{}
	for _, fp := range clean {
		a[fp.Hash] = true
	}
	for _, fp := range changed {
		b[fp.Hash] = true
	}
	overlap := 0
	for hash := range b {
		if a[hash] {
			overlap++
		}
	}
	return fraction(overlap, len(b)), fraction(overlap, len(a))
}

func validateCorpus(ctx context.Context, corpus Corpus, c Config) ([]TrackInfo, []TrackInfo, error) {
	if len(corpus.Catalog) < 2 || len(corpus.Unknown) < 1 {
		return nil, nil, fmt.Errorf("quality evaluation requires at least two catalog tracks and one held-out unknown track")
	}
	ids, digests := map[string]bool{}, map[string]string{}
	var infos [2][]TrackInfo
	for role, tracks := range [][]Track{corpus.Catalog, corpus.Unknown} {
		for _, track := range tracks {
			if err := ctx.Err(); err != nil {
				return nil, nil, err
			}
			if track.ID == "" || ids[track.ID] {
				return nil, nil, fmt.Errorf("duplicate or empty track ID %q", track.ID)
			}
			ids[track.ID] = true
			for _, duration := range c.Durations {
				samples := int(math.Round(duration * float64(c.Engine.SampleRate)))
				if len(track.Samples) < samples || len(track.Samples)-samples+1 < c.QueriesPerTrack {
					return nil, nil, fmt.Errorf("track %q cannot provide %d distinct %gs excerpts: %d samples available", track.ID, c.QueriesPerTrack, duration, len(track.Samples))
				}
			}
			hash := sha256.New()
			var block [8192]byte
			position := 0
			for i, sample := range track.Samples {
				if i%1024 == 0 {
					if err := ctx.Err(); err != nil {
						return nil, nil, err
					}
				}
				if !finite(sample) || math.Abs(sample) > 1 {
					return nil, nil, fmt.Errorf("track %q samples must be finite and in [-1,1]", track.ID)
				}
				binary.LittleEndian.PutUint64(block[position:position+8], math.Float64bits(sample))
				position += 8
				if position == len(block) {
					hash.Write(block[:])
					position = 0
				}
			}
			hash.Write(block[:position])
			digest := hex.EncodeToString(hash.Sum(nil))
			if other, exists := digests[digest]; exists {
				return nil, nil, fmt.Errorf("tracks %q and %q contain identical samples; catalog and unknown recordings must be disjoint", track.ID, other)
			}
			digests[digest] = track.ID
			infos[role] = append(infos[role], TrackInfo{ID: track.ID, Source: track.Source, Samples: len(track.Samples), Duration: float64(len(track.Samples)) / float64(c.Engine.SampleRate), SHA256: digest})
		}
		sort.Slice(infos[role], func(i, j int) bool { return infos[role][i].ID < infos[role][j].ID })
	}
	return infos[0], infos[1], nil
}

func prepareQueries(corpus Corpus, c Config) []preparedQuery {
	var result []preparedQuery
	for role, original := range [][]Track{corpus.Catalog, corpus.Unknown} {
		tracks := append([]Track(nil), original...)
		sort.Slice(tracks, func(i, j int) bool { return tracks[i].ID < tracks[j].ID })
		for _, track := range tracks {
			for _, duration := range c.Durations {
				length := int(math.Round(duration * float64(c.Engine.SampleRate)))
				rng := rand.New(rand.NewSource(querySeed(c.Seed, fmt.Sprintf("%q/%d", track.ID, length))))
				used := make(map[int]bool)
				for n := 0; n < c.QueriesPerTrack; n++ {
					// Uniform distinct sample offsets, without rejection-loop behavior near a
					// full selection: Floyd's sampling algorithm, O(queries) memory and time.
					j := len(track.Samples) - length - c.QueriesPerTrack + 1 + n
					start := rng.Intn(j + 1)
					if used[start] {
						start = j
					}
					used[start] = true
					q := Query{ID: fmt.Sprintf("%q/%d/%d", track.ID, length, n), TrackID: track.ID, Known: role == 0, StartSample: start, SampleCount: length, Duration: float64(length) / float64(c.Engine.SampleRate)}
					result = append(result, preparedQuery{query: q, samples: track.Samples[start : start+length]})
				}
			}
		}
	}
	return result
}
