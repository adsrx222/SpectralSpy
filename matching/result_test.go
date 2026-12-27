package matching_test

import (
	"context"
	"errors"
	"math"
	"reflect"
	"sync"
	"testing"

	"github.com/adsrx222/SpectralSpy/fingerprint"
	"github.com/adsrx222/SpectralSpy/matching"
)

func TestMatcher_AlignedEvidenceBeatsScatteredVotes(t *testing.T) {
	query := []fingerprint.Fingerprint{{Hash: 1}, {Hash: 2}, {Hash: 3}}
	occurrences := map[uint64][]matching.Occurrence{
		1: {{SongID: "A", Weight: 1}, {SongID: "B", Weight: 1}},
		2: {{SongID: "A", AnchorTime: fingerprint.HOP_SIZE, Weight: 1}, {SongID: "B", Weight: 1}},
		3: {{SongID: "A", AnchorTime: 2 * fingerprint.HOP_SIZE, Weight: 1}},
	}
	result, err := matching.Default().Match(context.Background(), query, occurrences)
	if err != nil {
		t.Fatal(err)
	}
	if result.Decision != matching.Matched || result.Best.SongID != "B" || result.Best.Score != 2 || result.Best.AlignedMatches != 2 || result.RunnerUp.Score != 1 || result.Confidence != 2 {
		t.Fatalf("wrong aligned ranking: %+v", result)
	}
}

func TestMatcher_DuplicatesAndDistinctRepetitions(t *testing.T) {
	query := []fingerprint.Fingerprint{{Hash: 1}, {Hash: 1}, {Hash: 1, AnchorTime: fingerprint.HOP_SIZE}}
	occurrences := map[uint64][]matching.Occurrence{1: {
		{SongID: "A", Weight: 1}, {SongID: "A", Weight: 1},
		{SongID: "A", AnchorTime: fingerprint.HOP_SIZE, Weight: 1},
	}}
	result, err := matching.Default().Match(context.Background(), query, occurrences)
	if err != nil {
		t.Fatal(err)
	}
	if result.Best.Score != 2 || result.Best.AlignedMatches != 2 || result.UniqueQueryFingerprints != 2 {
		t.Fatalf("inflated or lost evidence: %+v", result)
	}
	// Different database anchors inside one bin are still one query vote.
	result, err = matching.Default().Match(context.Background(), query[:1], map[uint64][]matching.Occurrence{1: {{SongID: "A", Weight: 1}, {SongID: "A", AnchorTime: 1, Weight: 2}}})
	if err != nil || result.Best.Score != 2 || result.Best.AlignedMatches != 1 {
		t.Fatalf("one query generated multiple votes: %+v, %v", result, err)
	}
}

func TestMatcher_DeterministicTiesAndInputOrder(t *testing.T) {
	query := []fingerprint.Fingerprint{{Hash: 2}, {Hash: 1}}
	entries := map[uint64][]matching.Occurrence{
		1: {{SongID: "B", Weight: 1}, {SongID: "A", AnchorTime: fingerprint.HOP_SIZE, Weight: 1}, {SongID: "A", Weight: 1}},
		2: {{SongID: "B", Weight: 1}, {SongID: "A", AnchorTime: fingerprint.HOP_SIZE, Weight: 1}, {SongID: "A", Weight: 1}},
	}
	var want matching.Result
	for n := 0; n < 30; n++ {
		query[0], query[1] = query[1], query[0]
		for _, row := range entries {
			row[0], row[2] = row[2], row[0]
		}
		got, err := matching.Default().Match(context.Background(), query, entries)
		if err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			want = got
		}
		if !reflect.DeepEqual(want, got) || got.Best.SongID != "A" || got.Best.TimeOffset != 0 {
			t.Fatalf("unstable tie: %+v", got)
		}
	}
}

func TestMatcher_AcceptancePolicy(t *testing.T) {
	query := []fingerprint.Fingerprint{{Hash: 1}}
	entries := map[uint64][]matching.Occurrence{1: {{SongID: "A", Weight: 1}, {SongID: "B", Weight: 1}}}
	c := matching.DefaultConfig()
	c.MinConfidence = 1.1
	m, err := matching.New(c)
	if err != nil {
		t.Fatal(err)
	}
	result, err := m.Match(context.Background(), query, entries)
	if err != nil || result.Decision != matching.Ambiguous || result.Best.SongID != "A" {
		t.Fatalf("ambiguity lost: %+v, %v", result, err)
	}
	c.MinAlignedMatches = 2
	m, err = matching.New(c)
	if err != nil {
		t.Fatal(err)
	}
	result, err = m.Match(context.Background(), query, entries)
	if err != nil || result.Decision != matching.NoMatch || result.Best.Score != 1 {
		t.Fatalf("weak evidence accepted or discarded: %+v, %v", result, err)
	}
	c = matching.DefaultConfig()
	c.MinScore = 2
	m, err = matching.New(c)
	if err != nil {
		t.Fatal(err)
	}
	result, err = m.Match(context.Background(), query, entries)
	if err != nil || result.Decision != matching.NoMatch {
		t.Fatalf("score threshold ignored: %+v, %v", result, err)
	}
	result, err = matching.Default().Match(context.Background(), query, nil)
	if err != nil || result.Decision != matching.NoMatch {
		t.Fatalf("no evidence: %+v, %v", result, err)
	}
}

func TestMatcher_ConfigurationAndTimingProfile(t *testing.T) {
	c := fingerprint.DefaultConfig()
	c.SampleRate = 8000
	c.WindowSize = 256
	c.HopSize = 64
	e, err := fingerprint.New(c)
	if err != nil {
		t.Fatal(err)
	}
	config := matching.DefaultConfig()
	config.Profile = e.Profile()
	m, err := matching.New(config)
	if err != nil {
		t.Fatal(err)
	}
	config.Profile.HopSize = 1
	if m.Config().Profile.HopSize != 64 {
		t.Fatal("configuration escaped matcher")
	}
	if err := m.CheckProfile(fingerprint.Default().Profile()); !errors.Is(err, matching.ErrIncompatibleProfile) {
		t.Fatalf("profile mismatch accepted: %v", err)
	}
	if err := m.CheckProfile(e.Profile()); err != nil {
		t.Fatal(err)
	}
	for _, offset := range []float64{-128, 128} {
		q := []fingerprint.Fingerprint{{Hash: 1, AnchorTime: 128}}
		result, err := m.Match(context.Background(), q, map[uint64][]matching.Occurrence{1: {{SongID: "A", AnchorTime: 128 + offset, Weight: 1}}})
		if err != nil || result.Best.TimeOffset != offset/8000 {
			t.Fatalf("wrong offset: %+v, %v", result, err)
		}
	}
	for _, bad := range []matching.Config{
		{}, {Profile: e.Profile(), MinAlignedMatches: 0, MinConfidence: 1},
		{Profile: e.Profile(), MinAlignedMatches: 1, MinConfidence: 0.5},
		{Profile: e.Profile(), MinAlignedMatches: 1, MinConfidence: 1, MinScore: math.NaN()},
	} {
		if _, err := matching.New(bad); err == nil {
			t.Fatal("invalid configuration accepted")
		}
	}
}

func TestMatcher_ValidationAndCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result, err := matching.Default().Match(ctx, nil, nil)
	if !errors.Is(err, context.Canceled) || result.Best.SongID != "" {
		t.Fatalf("cancellation: %+v, %v", result, err)
	}
	for _, anchor := range []float64{-1, math.NaN(), math.Inf(1), 1 << 62} {
		_, err := matching.Default().Match(context.Background(), []fingerprint.Fingerprint{{Hash: 1, AnchorTime: anchor}}, nil)
		if !errors.Is(err, matching.ErrInvalidQuery) {
			t.Fatalf("invalid query accepted: %v", err)
		}
	}
	for _, entry := range []matching.Occurrence{
		{SongID: "A", Weight: math.Inf(1)}, {SongID: "A", Weight: 0},
		{SongID: "A", Weight: 1, AnchorTime: -1}, {Weight: 1},
	} {
		_, err := matching.Default().Match(context.Background(), []fingerprint.Fingerprint{{Hash: 1}}, map[uint64][]matching.Occurrence{1: {entry}})
		if !errors.Is(err, matching.ErrInvalidOccurrence) {
			t.Fatalf("invalid occurrence accepted: %v", err)
		}
	}
}

func TestMatcher_SharedInstanceConcurrent(t *testing.T) {
	query := []fingerprint.Fingerprint{{Hash: 1}}
	entries := map[uint64][]matching.Occurrence{1: {{SongID: "A", Weight: 1}}}
	var wg sync.WaitGroup
	for n := 0; n < 8; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			result, err := matching.Default().Match(context.Background(), query, entries)
			if err != nil || result.Best.SongID != "A" {
				t.Errorf("concurrent match: %+v, %v", result, err)
			}
		}()
	}
	wg.Wait()
}
