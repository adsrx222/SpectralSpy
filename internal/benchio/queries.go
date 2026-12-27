package benchio

import (
	"context"
	"fmt"

	"github.com/adsrx222/SpectralSpy/evaluation"
	"github.com/adsrx222/SpectralSpy/fingerprint"
	"github.com/adsrx222/SpectralSpy/matching"
)

// QuerySet is an optional replay artifact. Known IDs must equal the existing
// SQLite song IDs; unknown cases use an empty ExpectedSongID.
type QuerySet struct {
	Profile fingerprint.Profile `json:"profile"`
	Matcher matching.Config     `json:"matcher"`
	Cases   []QueryCase         `json:"cases"`
}

type QueryCase struct {
	ID             string                    `json:"id"`
	Fingerprints   []fingerprint.Fingerprint `json:"fingerprints"`
	ExpectedSongID string                    `json:"expected_song_id"`
}

func ReplayQueries(ctx context.Context, report evaluation.Report, corpus evaluation.Corpus) (QuerySet, error) {
	engine, err := fingerprint.New(report.Config.Engine)
	if err != nil {
		return QuerySet{}, err
	}
	set := QuerySet{Profile: engine.Profile(), Matcher: report.Config.Matcher}
	tracks := map[string][]float64{}
	for _, group := range [][]evaluation.Track{corpus.Catalog, corpus.Unknown} {
		for _, t := range group {
			tracks[t.ID] = t.Samples
		}
	}
	for _, query := range report.Queries {
		samples, ok := tracks[query.TrackID]
		if !ok || query.StartSample < 0 || query.SampleCount <= 0 || query.StartSample > len(samples)-query.SampleCount {
			return QuerySet{}, fmt.Errorf("invalid replay span %s", query.ID)
		}
		result, err := engine.Process(ctx, samples[query.StartSample:query.StartSample+query.SampleCount])
		if err != nil {
			return QuerySet{}, err
		}
		// Empty extraction is a valid core rejection case, but the HTTP endpoint's
		// contract rejects an empty request with 400, not the unknown-track 404.
		if len(result.Fingerprints) == 0 {
			continue
		}
		expected := ""
		if query.Known {
			expected = query.TrackID
		}
		set.Cases = append(set.Cases, QueryCase{ID: query.ID, Fingerprints: result.Fingerprints, ExpectedSongID: expected})
	}
	if len(set.Cases) == 0 {
		return QuerySet{}, fmt.Errorf("no nonempty fingerprint payloads to export")
	}
	return set, nil
}
