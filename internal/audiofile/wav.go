// Package audiofile provides WAV preparation shared by the application and evaluators.
package audiofile

import (
	"fmt"
	"math"
	"os"

	"github.com/go-audio/audio"
	"github.com/go-audio/wav"
)

func ReadWAV(path string, targetRate int, normalize bool) ([]float64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	decoder := wav.NewDecoder(f)
	if !decoder.IsValidFile() {
		return nil, fmt.Errorf("Invalid WAV File: %s", path)
	}

	buf, err := decoder.FullPCMBuffer()
	if err != nil {
		return nil, err
	}

	if buf == nil || len(buf.Data) == 0 {
		return nil, fmt.Errorf("Empty WAV File: %s", path)
	}

	channels := buf.Format.NumChannels
	if channels <= 0 || len(buf.Data)%channels != 0 || buf.SourceBitDepth < 1 || buf.SourceBitDepth > 32 || targetRate <= 0 {
		return nil, fmt.Errorf("unsupported PCM layout")
	}
	sampleRate := buf.Format.SampleRate
	if sampleRate <= 0 {
		return nil, fmt.Errorf("invalid input sample rate")
	}

	// convert PCM integer samples to float64
	scale := float64(int64(1) << (buf.SourceBitDepth - 1))

	// convert to mono
	mono := make([]float64, 0, len(buf.Data)/channels)

	for i := 0; i < len(buf.Data); i += channels {
		var sum float64
		for c := 0; c < channels; c++ {
			sum += float64(buf.Data[i+c]) / scale
		}
		mono = append(mono, sum/float64(channels))
	}

	// Resample to the caller's target rate.
	resampled, err := resampleAudio(mono, sampleRate, targetRate)
	if err != nil {
		return nil, err
	}

	// peak-normalize
	if normalize {
		normalizePeak(resampled)
	}

	return resampled, nil
}

func resampleAudio(input []float64, inputRate int, outputRate int) ([]float64, error) {
	if inputRate == outputRate {
		return input, nil
	}

	ratio := float64(outputRate) / float64(inputRate)
	outputLen := int(math.Ceil(float64(len(input)) * ratio))

	output := make([]float64, outputLen)

	// linear interpolation
	for i := range output {
		pos := float64(i) / ratio

		i0 := int(pos)
		i1 := i0 + 1

		if i0 >= len(input) {
			i0 = len(input) - 1
		}
		if i1 >= len(input) {
			i1 = len(input) - 1
		}

		t := pos - float64(i0)

		output[i] = input[i0]*(1-t) + input[i1]*t
	}

	return output, nil
}

func normalizePeak(samples []float64) {
	var peak float64
	for _, x := range samples {
		if math.Abs(x) > peak {
			peak = math.Abs(x)
		}
	}

	if peak == 0 {
		return
	}

	gain := 0.99 / peak

	for i := range samples {
		samples[i] *= gain
	}
}

func WriteWAV(path string, samples []float64, sampleRate int) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	encoder := wav.NewEncoder(
		f,
		sampleRate,
		16,
		1,
		1,
	)

	// convert float64 samples [-1, 1] to int16 PCM
	data := make([]int, len(samples))

	for i, sample := range samples {
		if sample > 1.0 {
			sample = 1.0
		} else if sample < -1.0 {
			sample = -1.0
		}

		data[i] = int(sample * 32767.0)
	}

	buffer := &audio.IntBuffer{
		Data: data,
		Format: &audio.Format{
			NumChannels: 1,
			SampleRate:  sampleRate,
		},
		SourceBitDepth: 16,
	}

	if err := encoder.Write(buffer); err != nil {
		return err
	}

	return encoder.Close()
}
