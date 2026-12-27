package fingerprint

import (
	"context"

	"gonum.org/v1/gonum/dsp/fourier"
)

// BuildSpectrogram uses the default configuration. Prefer Engine.Process when
// cancellation and input errors need to be distinguished from empty output.
func BuildSpectrogram(ctx context.Context, samples []float64) Spectrogram {
	sg := defaultEngine.buildSpectrogram(ctx, samples)
	if ctx.Err() != nil {
		return Spectrogram{}
	}
	return sg
}

func (e *Engine) buildSpectrogram(ctx context.Context, samples []float64) Spectrogram {
	c := e.config
	sg := Spectrogram{BinHz: float64(c.SampleRate) / float64(c.WindowSize)}
	if len(samples) == 0 {
		return sg
	}
	frames := 1 + (len(samples)-1)/c.HopSize
	sg.Mags = make([][]float64, frames)
	sg.Times = make([]float64, frames)
	e.parallel(ctx, frames, func(start, end int) {
		fft := fourier.NewFFT(c.WindowSize)
		chunk := make([]float64, c.WindowSize)
		for frame := start; frame < end; frame++ {
			if ctx.Err() != nil {
				return
			}
			offset := frame * c.HopSize
			for j := range chunk {
				if j < len(samples)-offset {
					chunk[j] = samples[offset+j] * e.window[j]
				} else {
					chunk[j] = 0
				}
			}
			coeffs := fft.Coefficients(nil, chunk)
			// A real FFT already returns its one-sided spectrum; do not halve it again.
			mags := make([]float64, len(coeffs))
			for k, v := range coeffs {
				mags[k] = (real(v)*real(v) + imag(v)*imag(v)) * e.weights[k]
			}
			sg.Mags[frame] = mags
			sg.Times[frame] = float64(offset) + float64(c.WindowSize)/2
		}
	})
	return sg
}
