package matching_test

import (
	"context"
	"fmt"
	"math"

	"github.com/adsrx222/SpectralSpy/fingerprint"
	"github.com/adsrx222/SpectralSpy/matching"
)

func ExampleMatcher_Match() {
	ctx := context.Background()
	engine, err := fingerprint.New(fingerprint.DefaultConfig())
	if err != nil {
		panic(err)
	}
	// A test tone keeps this example independent of audio files and databases.
	samples := make([]float64, engine.Config().SampleRate)
	for i := range samples {
		samples[i] = math.Sin(2 * math.Pi * 1000 * float64(i) / float64(engine.Config().SampleRate))
	}
	indexed, err := engine.Process(ctx, samples)
	if err != nil {
		panic(err)
	}
	catalog := make(map[uint64][]matching.Occurrence)
	for _, fp := range indexed.Fingerprints {
		catalog[fp.Hash] = append(catalog[fp.Hash], matching.Occurrence{SongID: "example-track", AnchorTime: fp.AnchorTime, Weight: 1})
	}
	config := matching.DefaultConfig()
	config.Profile = engine.Profile()
	matcher, err := matching.New(config)
	if err != nil {
		panic(err)
	}
	query, err := engine.Process(ctx, samples)
	if err != nil {
		panic(err)
	}
	// Persistent integrations should load catalogProfile from stored metadata.
	catalogProfile := indexed.Profile
	for _, profile := range []fingerprint.Profile{query.Profile, catalogProfile} {
		if err := matcher.CheckProfile(profile); err != nil {
			panic(err)
		}
	}
	result, err := matcher.Match(ctx, query.Fingerprints, catalog)
	if err != nil {
		panic(err)
	}
	fmt.Println(result.Decision, result.Best.SongID)
	// Output: matched example-track
}
