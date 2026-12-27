package matching_test

import (
	"context"
	"github.com/adsrx222/SpectralSpy/fingerprint"
	"github.com/adsrx222/SpectralSpy/matching"
	"testing"
)

func TestDataRace_ConcurrentMatchFingerprints(t *testing.T) {
	fps := fingerprint.Process(context.Background(), makeSine(fingerprint.SAMPLE_RATE, 440))
	db := map[uint64][]matching.DBEntry{}
	for _, fp := range fps {
		db[fp.Hash] = append(db[fp.Hash], matching.DBEntry{
			Hash: fp.Hash, SongID: "s1", AnchorTime: fp.AnchorTime, Weight: 1.0,
		})
	}

	const workers = 8
	done := make(chan struct{}, workers)
	for i := 0; i < workers; i++ {
		go func() {
			_, _, _, _ = matching.MatchFingerprints(fps, db)
			done <- struct{}{}
		}()
	}
	for i := 0; i < workers; i++ {
		<-done
	}
}

func TestMatchFingerprints_OffsetMarginConfidence(t *testing.T) {
	db := map[uint64][]matching.DBEntry{
		10: {{Hash: 10, SongID: "A", AnchorTime: 0.0, Weight: 1.0}},
		11: {{Hash: 11, SongID: "A", AnchorTime: fingerprint.HOP_SIZE, Weight: 1.0}},
		12: {{Hash: 12, SongID: "A", AnchorTime: 2 * fingerprint.HOP_SIZE, Weight: 1.0}},
		20: {{Hash: 20, SongID: "B", AnchorTime: 0.0, Weight: 1.0}},
	}

	query := []fingerprint.Fingerprint{
		{Hash: 10, AnchorTime: 0.0},
		{Hash: 11, AnchorTime: fingerprint.HOP_SIZE},
		{Hash: 12, AnchorTime: 2 * fingerprint.HOP_SIZE},
		{Hash: 20, AnchorTime: 0.0},
	}

	song, _, _, confidence := matching.MatchFingerprints(query, db)
	if song != "A" {
		t.Errorf("expected song A, got %s", song)
	}
	if confidence <= 1.0 {
		t.Errorf("expected confidence > 1 when A dominates, got %.3f", confidence)
	}
}

func TestMatchFingerprints_InsufficientData(t *testing.T) {
	db := map[uint64][]matching.DBEntry{
		42: {{Hash: 42, SongID: "X", AnchorTime: 5.0, Weight: 1.0}},
	}

	query := []fingerprint.Fingerprint{{Hash: 42, AnchorTime: 5.0}}
	song, score, _, _ := matching.MatchFingerprints(query, db)
	if song != "X" {
		t.Errorf("expected X, got %q", song)
	}
	if score == 0 {
		t.Error("expected non-zero score for single matching fingerprint")
	}
}

func TestMatchFingerprints_DuplicateCollidingHashes(t *testing.T) {
	db := map[uint64][]matching.DBEntry{
		77: {{Hash: 77, SongID: "dup", AnchorTime: 1.0, Weight: 1.0}},
	}

	// Exact duplicate occurrences must contribute only one vote to the bin.
	query := []fingerprint.Fingerprint{
		{Hash: 77, AnchorTime: 1.0},
		{Hash: 77, AnchorTime: 1.0},
		{Hash: 77, AnchorTime: 1.0},
	}
	song, score, _, _ := matching.MatchFingerprints(query, db)
	if song != "dup" {
		t.Errorf("expected dup, got %q", song)
	}
	if score != 1.0 {
		t.Errorf("expected score 1 for duplicate query occurrences, got %.1f", score)
	}
}

func TestMatchFingerprints_BoundaryEmptyDB(t *testing.T) {
	query := []fingerprint.Fingerprint{{Hash: 999, AnchorTime: 1.0}}
	song, score, offset, confidence := matching.MatchFingerprints(query, map[uint64][]matching.DBEntry{})
	if song != "" || score != 0 || offset != 0 || confidence != 0 {
		t.Errorf("expected all-zero results for empty DB, got song=%q score=%.1f offset=%.1f confidence=%.1f",
			song, score, offset, confidence)
	}
}

func TestMatchFingerprints_BoundaryNilDB(t *testing.T) {
	query := []fingerprint.Fingerprint{{Hash: 1, AnchorTime: 0.0}}
	song, score, _, _ := matching.MatchFingerprints(query, nil)
	if song != "" || score != 0 {
		t.Errorf("expected empty result for nil DB, got song=%q score=%.1f", song, score)
	}
}

func TestMatchFingerprints_CorrectSongIdentification(t *testing.T) {
	samples := makeSine(fingerprint.SAMPLE_RATE*2, 880)
	fps := fingerprint.Process(context.Background(), samples)
	if len(fps) == 0 {
		t.Fatal("no fingerprints generated")
	}

	db := map[uint64][]matching.DBEntry{}
	for _, fp := range fps {
		db[fp.Hash] = append(db[fp.Hash], matching.DBEntry{
			Hash: fp.Hash, SongID: "sine880", AnchorTime: fp.AnchorTime, Weight: 1.0,
		})
	}

	// Query with the same fingerprints; must match the registered song.
	song, score, _, _ := matching.MatchFingerprints(fps, db)
	if song != "sine880" {
		t.Errorf("expected sine880, got %q", song)
	}
	if score == 0 {
		t.Error("expected non-zero score for exact match")
	}
}

func TestMatchFingerprints(t *testing.T) {
	db := map[uint64][]matching.DBEntry{
		100: {{Hash: 100, SongID: "song-A", AnchorTime: 1.0, Weight: 1.0}},
		200: {{Hash: 200, SongID: "song-A", AnchorTime: 1.5, Weight: 1.0}},
		300: {{Hash: 300, SongID: "song-B", AnchorTime: 0.5, Weight: 1.0}},
	}

	tests := []struct {
		name          string
		query         []fingerprint.Fingerprint
		expectedSong  string
		expectedScore float64
	}{
		{
			name: "Exact Match",
			query: []fingerprint.Fingerprint{
				{Hash: 100, AnchorTime: 1.0},
				{Hash: 200, AnchorTime: 1.5},
			},
			expectedSong:  "song-A",
			expectedScore: 2.0,
		},
		{
			name: "Offset Match",
			query: []fingerprint.Fingerprint{
				{Hash: 100, AnchorTime: 2.0}, // 1 second late
				{Hash: 200, AnchorTime: 2.5}, // 1 second late
			},
			expectedSong:  "song-A",
			expectedScore: 2.0,
		},
		{
			name: "Partial Match Multi-Song",
			query: []fingerprint.Fingerprint{
				{Hash: 300, AnchorTime: 1.0},
				{Hash: 200, AnchorTime: 2.0},
			},
			// Tied at 1: the lexicographically first song wins deterministically.
			expectedSong:  "song-A",
			expectedScore: 1.0,
		},
		{
			name: "No Match",
			query: []fingerprint.Fingerprint{
				{Hash: 999, AnchorTime: 1.0},
			},
			expectedSong:  "",
			expectedScore: 0.0,
		},
		{
			name:          "Empty Query",
			query:         []fingerprint.Fingerprint{},
			expectedSong:  "",
			expectedScore: 0.0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			song, score, _, _ := matching.MatchFingerprints(tt.query, db)

			if tt.expectedScore > 0 && score != tt.expectedScore {
				t.Errorf("Expected score %f, got %f", tt.expectedScore, score)
			}
			if tt.expectedSong != "" && song != tt.expectedSong {
				t.Errorf("Expected song %s, got %s", tt.expectedSong, song)
			}
		})
	}
}
