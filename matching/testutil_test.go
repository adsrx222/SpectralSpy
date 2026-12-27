package matching_test

import (
	"github.com/adsrx222/SpectralSpy/fingerprint"
	"math"
)

func makeSine(n int, freq float64) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = math.Sin(2 * math.Pi * freq * float64(i) / fingerprint.SAMPLE_RATE)
	}
	return out
}
