package benchaudio

import (
	"context"
	"math"
	"os/exec"
	"testing"
	"time"

	"github.com/adsrx222/SpectralSpy/evaluation"
)

func TestOptionalFFmpegConditions(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("optional FFmpeg executable unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if version, err := FFmpegVersion(ctx); err != nil || version == "" {
		t.Fatalf("version: %q, %v", version, err)
	}
	samples := make([]float64, 22050)
	for i := range samples {
		samples[i] = 0.5 * math.Sin(2*math.Pi*1000*float64(i)/44100)
	}
	for _, condition := range evaluation.FFmpegConditions() {
		t.Run(condition.Name, func(t *testing.T) {
			result, err := FFmpeg(ctx, samples, 44100, condition)
			if err != nil {
				t.Fatal(err)
			}
			if len(result) == 0 {
				t.Fatal("empty transform")
			}
			for _, s := range result {
				if math.IsNaN(s) || math.IsInf(s, 0) {
					t.Fatal("invalid transformed samples")
				}
			}
		})
	}
}
