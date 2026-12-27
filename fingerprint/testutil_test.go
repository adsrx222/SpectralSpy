package fingerprint_test

import (
	"context"
	"github.com/adsrx222/SpectralSpy/fingerprint"
	"math"
	"math/rand"
)

func makeSilence(n int) []float64 {
	return make([]float64, n)
}

func makeSine(n int, freq float64) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = math.Sin(2 * math.Pi * freq * float64(i) / fingerprint.SAMPLE_RATE)
	}
	return out
}

func addNoise(signal []float64, snrDB float64, rng *rand.Rand) []float64 {
	var signalPower float64
	for _, s := range signal {
		signalPower += s * s
	}
	signalPower /= float64(len(signal))

	noisePower := signalPower / math.Pow(10, snrDB/10)
	noiseAmp := math.Sqrt(noisePower)

	noisy := make([]float64, len(signal))
	for i, s := range signal {
		var norm float64
		if rng != nil {
			norm = rng.NormFloat64()
		} else {
			norm = rand.NormFloat64()
		}
		noisy[i] = s + (norm * noiseAmp)
	}
	return noisy
}

func hashesFrom(entries []fingerprint.Fingerprint) []uint64 {
	out := make([]uint64, len(entries))
	for i, e := range entries {
		out[i] = e.Hash
	}
	return out
}

func hashSet(entries []fingerprint.Fingerprint) map[uint64]struct{} {
	m := make(map[uint64]struct{}, len(entries))
	for _, e := range entries {
		m[e.Hash] = struct{}{}
	}
	return m
}

func makeSpectrogram(samples []float64) fingerprint.Spectrogram {
	ctx := context.Background()
	return fingerprint.BuildSpectrogram(ctx, samples)
}
