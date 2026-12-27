package matching_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/adsrx222/SpectralSpy/fingerprint"
	"github.com/adsrx222/SpectralSpy/matching"
)

func BenchmarkMatching(b *testing.B) {
	for _, count := range []int{32, 128, 512} {
		for _, songs := range []int{1, 10, 100} {
			b.Run(fmt.Sprintf("query=%d/songs=%d", count, songs), func(b *testing.B) {
				query := make([]fingerprint.Fingerprint, count)
				catalog := make(map[uint64][]matching.Occurrence, count)
				for i := range query {
					query[i] = fingerprint.Fingerprint{Hash: uint64(i + 1), AnchorTime: float64(i * fingerprint.HOP_SIZE)}
					for song := 0; song < songs; song++ {
						catalog[query[i].Hash] = append(catalog[query[i].Hash], matching.Occurrence{SongID: fmt.Sprintf("track-%04d", song), AnchorTime: query[i].AnchorTime, Weight: 1})
					}
				}
				b.ReportAllocs()
				b.ResetTimer()
				for n := 0; n < b.N; n++ {
					if _, err := matching.Default().Match(context.Background(), query, catalog); err != nil {
						b.Fatal(err)
					}
				}
				b.StopTimer()
				b.ReportMetric(float64(count*songs), "candidate_rows/op")
			})
		}
	}
}
