package audiofile

import (
	"math"
	"path/filepath"
	"testing"
)

func TestWAVRoundTripAndPreparation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.wav")
	samples := make([]float64, 8000)
	for i := range samples {
		samples[i] = 0.2 * math.Sin(2*math.Pi*300*float64(i)/8000)
	}
	if err := WriteWAV(path, samples, 8000); err != nil {
		t.Fatal(err)
	}
	decoded, err := ReadWAV(path, 16000, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded) != 16000 {
		t.Fatal("resampling did not preserve duration")
	}
	peak := func(s []float64) float64 {
		p := 0.0
		for _, v := range s {
			p = math.Max(p, math.Abs(v))
		}
		return p
	}
	if math.Abs(peak(decoded)-0.2) > 0.001 {
		t.Fatal("gain changed without normalization")
	}
	normalized, err := ReadWAV(path, 16000, true)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(peak(normalized)-0.99) > 1e-10 {
		t.Fatal("normalization changed")
	}
	if _, err := ReadWAV(path, 0, true); err == nil {
		t.Fatal("invalid target rate accepted")
	}
}
