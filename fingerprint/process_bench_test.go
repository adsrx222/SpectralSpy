package fingerprint_test

import (
	"context"
	"fmt"
	"math"
	"testing"

	"github.com/adsrx222/SpectralSpy/fingerprint"
)

// Synthetic signals make runtime/allocation regression checks reproducible.
// They are not a music identification or acoustic robustness dataset.
func BenchmarkExtraction(b *testing.B) {
	for _, seconds := range []int{1, 5, 10} {
		for _, workers := range []int{1, 0} {
			b.Run(fmt.Sprintf("seconds=%d/workers=%d", seconds, workers), func(b *testing.B) {
				config := fingerprint.DefaultConfig()
				config.Workers = workers
				engine, err := fingerprint.New(config)
				if err != nil {
					b.Fatal(err)
				}
				samples := make([]float64, seconds*config.SampleRate)
				for i := range samples {
					t := float64(i) / float64(config.SampleRate)
					samples[i] = 0.4*math.Sin(2*math.Pi*(440*t+180*t*t)) + 0.2*math.Sin(2*math.Pi*997*t)
				}
				prepared, err := engine.Process(context.Background(), samples)
				if err != nil {
					b.Fatal(err)
				}
				if len(prepared.Fingerprints) == 0 {
					b.Fatal("synthetic extraction workload must exercise fingerprint generation")
				}
				density := float64(len(prepared.Fingerprints)) / float64(seconds)
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if _, err := engine.Process(context.Background(), samples); err != nil {
						b.Fatal(err)
					}
				}
				b.StopTimer()
				b.ReportMetric(float64(seconds)*float64(b.N)/b.Elapsed().Seconds(), "audio_s/s")
				b.ReportMetric(density, "fingerprints/audio_s")
			})
		}
	}
}
