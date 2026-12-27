package matching

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"

	"github.com/adsrx222/SpectralSpy/fingerprint"
)

var (
	ErrInvalidQuery        = errors.New("invalid query fingerprints")
	ErrInvalidOccurrence   = errors.New("invalid candidate occurrence")
	ErrIncompatibleProfile = errors.New("incompatible fingerprint profile")
)

type offsetKey struct {
	song string
	bin  int64
}
type evidence struct {
	score   float64
	matches int
}

func betterCandidate(a, b Candidate) bool {
	if a.Score != b.Score {
		return a.Score > b.Score
	}
	if a.AlignedMatches != b.AlignedMatches {
		return a.AlignedMatches > b.AlignedMatches
	}
	if a.SongID != b.SongID {
		return a.SongID < b.SongID
	}
	return a.TimeOffset < b.TimeOffset
}

// CheckProfile verifies extraction compatibility before retrieving or matching
// data from a catalog that records provenance. Legacy SQLite catalogs have no
// metadata; their application must ensure they were rebuilt with the same config.
func (m *Matcher) CheckProfile(profile fingerprint.Profile) error {
	if !m.config.Profile.Compatible(profile) {
		return ErrIncompatibleProfile
	}
	return nil
}

func validAnchor(t float64) bool { return finite(t) && t >= 0 && t < float64(1<<62) }

// Match ranks each song by its strongest aligned offset, then applies the
// acceptance policy. Exact query duplicates and duplicate catalog rows cannot
// inflate evidence. Repetitions at distinct query positions remain independent.
// Ties use aligned count, song ID, and (within a song) the earliest offset.
func (m *Matcher) Match(ctx context.Context, query []fingerprint.Fingerprint, occurrences map[uint64][]Occurrence) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	unique := make(map[fingerprint.Fingerprint]struct{}, len(query))
	ordered := make([]fingerprint.Fingerprint, 0, len(query))
	for i, fp := range query {
		if i%1024 == 0 {
			if err := ctx.Err(); err != nil {
				return Result{}, err
			}
		}
		if !validAnchor(fp.AnchorTime) {
			return Result{}, fmt.Errorf("%w: invalid anchor at %d", ErrInvalidQuery, i)
		}
		if _, seen := unique[fp]; !seen {
			unique[fp] = struct{}{}
			ordered = append(ordered, fp)
		}
	}
	// Fix accumulation order so caller ordering and map iteration cannot change ties.
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].Hash != ordered[j].Hash {
			return ordered[i].Hash < ordered[j].Hash
		}
		return ordered[i].AnchorTime < ordered[j].AnchorTime
	})
	hist := make(map[offsetKey]evidence)
	for _, q := range ordered {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		votes := make(map[offsetKey]float64)
		for i, de := range occurrences[q.Hash] {
			if i%1024 == 0 {
				if err := ctx.Err(); err != nil {
					return Result{}, err
				}
			}
			if de.SongID == "" || !validAnchor(de.AnchorTime) || !finite(de.Weight) || de.Weight <= 0 {
				return Result{}, fmt.Errorf("%w: hash %d row %d", ErrInvalidOccurrence, q.Hash, i)
			}
			bin := int64(math.Round((de.AnchorTime - q.AnchorTime) / float64(m.config.Profile.HopSize)))
			key := offsetKey{song: de.SongID, bin: bin}
			// Multiple catalog occurrences in one bin still represent one query vote.
			if de.Weight > votes[key] {
				votes[key] = de.Weight
			}
		}
		for key, weight := range votes {
			ev := hist[key]
			ev.score += weight
			ev.matches++
			if !finite(ev.score) {
				return Result{}, fmt.Errorf("%w: score overflow", ErrInvalidOccurrence)
			}
			hist[key] = ev
		}
	}
	bestBySong := make(map[string]Candidate)
	for key, ev := range hist {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		candidate := Candidate{SongID: key.song, Score: ev.score, AlignedMatches: ev.matches, TimeOffset: float64(key.bin) * float64(m.config.Profile.HopSize) / float64(m.config.Profile.SampleRate)}
		old, exists := bestBySong[key.song]
		if !exists || betterCandidate(candidate, old) {
			bestBySong[key.song] = candidate
		}
	}
	candidates := make([]Candidate, 0, len(bestBySong))
	for _, candidate := range bestBySong {
		candidates = append(candidates, candidate)
	}
	sort.Slice(candidates, func(i, j int) bool {
		return betterCandidate(candidates[i], candidates[j])
	})
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	result := Result{UniqueQueryFingerprints: len(ordered)}
	if len(candidates) > 0 {
		result.Best = candidates[0]
		result.Confidence = result.Best.Score
	}
	if len(candidates) > 1 {
		result.RunnerUp = candidates[1]
		result.Confidence = result.Best.Score / result.RunnerUp.Score
		if math.IsInf(result.Confidence, 0) {
			result.Confidence = math.MaxFloat64
		}
	}
	m.decide(&result)
	return result, nil
}

// MatchFingerprints is the compatibility helper for Default. Errors return zero
// values. New callers should use Matcher.Match for decisions and explicit errors.
func MatchFingerprints(query []fingerprint.Fingerprint, db map[uint64][]DBEntry) (string, float64, float64, float64) {
	result, err := defaultMatcher.Match(context.Background(), query, db)
	if err != nil || result.Decision != Matched {
		return "", 0, 0, 0
	}
	return result.Best.SongID, result.Best.Score, result.Best.TimeOffset, result.Confidence
}
