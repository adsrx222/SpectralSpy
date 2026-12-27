//go:build integration

package SpectralSpy

import (
	"context"
	"fmt"
	"github.com/adsrx222/SpectralSpy/fingerprint"
	"math/rand"
	"testing"
	"time"
)

func TestGenerateHashes(t *testing.T) {
	samples, err := findRandomSlice(WAVEFORM_PATH, 8)
	if err != nil {
		t.Fatalf("failed to load random wav: %v", err)
	}

	entries := fingerprint.Process(context.Background(), samples)
	if len(entries) == 0 {
		t.Error("Process returned no entries for random WAV")
	}
}

func TestHashMatchClip(t *testing.T) {
	samples, err := findRandomSlice(WAVEFORM_PATH, 8)
	if err != nil {
		t.Fatalf("failed to load WAV: %v", err)
	}

	const clipLen = fingerprint.SAMPLE_RATE * 5
	const noiseLevel = 0.01

	if len(samples) < clipLen {
		t.Fatalf("RANDOM WAV is shorter than 5 seconds (%d samples)", len(samples))
	}

	seed := time.Now().UnixNano()
	rng := rand.New(rand.NewSource(seed))

	maxStart := len(samples) - clipLen
	startSample := rng.Intn(maxStart + 1)
	endSample := startSample + clipLen

	startSec := float64(startSample) / fingerprint.SAMPLE_RATE
	endSec := float64(endSample) / fingerprint.SAMPLE_RATE

	t.Logf("random seed  : %d", seed)
	t.Logf("clip window  : %.3fs – %.3fs", startSec, endSec)
	t.Logf("noise level  : %.0f%% of peak amplitude", noiseLevel*100)

	cleanClip := samples[startSample:endSample]
	cleanEntries := fingerprint.Process(context.Background(), cleanClip)

	if len(cleanEntries) == 0 {
		t.Fatal("clean clip produced no hash entries")
	}

	noisyClip := addNoise(cleanClip, noiseLevel, rng)
	noisyEntries := fingerprint.Process(context.Background(), noisyClip)

	cleanHS := hashSet(cleanEntries)

	var matched []uint64
	for _, e := range noisyEntries {
		if _, ok := cleanHS[e.Hash]; ok {
			matched = append(matched, e.Hash)
		}
	}

	pct := float64(len(matched)) / float64(len(cleanEntries)) * 100

	fmt.Printf("\nClean clip entries : %d\n", len(cleanEntries))
	fmt.Printf("Noisy clip entries : %d\n", len(noisyEntries))
	fmt.Printf("Matched            : %d / %d (%.2f%%)\n\n",
		len(matched), len(cleanEntries), pct)

	limit := min(200, len(matched))
	for i := 0; i < limit; i++ {
		fmt.Printf("match %d: %016x\n", i, matched[i])
	}
	if len(matched) > 200 {
		fmt.Printf("... and %d more\n", len(matched)-200)
	}
}
