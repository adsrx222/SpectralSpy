//go:build integration

package SpectralSpy

import (
	"fmt"
	"github.com/adsrx222/SpectralSpy/fingerprint"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
)

const WAVEFORM_PATH = "../workspace/waveforms"

func findRandomSlice(waveformPath string, clipLen int) ([]float64, error) {
	randomSong, err := findRandomClip(waveformPath)
	if err != nil {
		return nil, fmt.Errorf("error finding waveform: %w", err)
	}

	waveform, err := processWAV(randomSong)
	if err != nil {
		return nil, fmt.Errorf(
			"error processing waveform %s: %w",
			randomSong,
			err,
		)
	}

	const sampleRate = 44100
	clipSamples := clipLen * sampleRate

	if clipSamples <= 0 {
		return nil, fmt.Errorf(
			"invalid clip length: %d seconds",
			clipLen,
		)
	}

	if len(waveform) < clipSamples {
		return nil, fmt.Errorf(
			"waveform is too short: %d samples (%.2f seconds), requested %d seconds",
			len(waveform),
			float64(len(waveform))/sampleRate,
			clipLen,
		)
	}

	maxStart := len(waveform) - clipSamples
	start := rand.Intn(maxStart + 1)
	end := start + clipSamples

	clip := make([]float64, clipSamples)
	copy(clip, waveform[start:end])

	return clip, nil
}

func hashSet(entries []fingerprint.Fingerprint) map[uint64]struct{} {
	m := make(map[uint64]struct{}, len(entries))
	for _, e := range entries {
		m[e.Hash] = struct{}{}
	}
	return m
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

func findRandomClip(waveformPath string) (string, error) {
	entries, err := os.ReadDir(waveformPath)
	if err != nil {
		return "", fmt.Errorf("reading directory: %w", err)
	}

	var wavFiles []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		if strings.EqualFold(filepath.Ext(entry.Name()), ".wav") {
			wavFiles = append(wavFiles, entry.Name())
		}
	}

	if len(wavFiles) == 0 {
		return "", fmt.Errorf("no .wav files found in directory: %s", waveformPath)
	}

	idx := rand.Intn(len(wavFiles))

	return filepath.Join(waveformPath, wavFiles[idx]), nil
}
