package benchaudio

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/adsrx222/SpectralSpy/evaluation"
	"github.com/adsrx222/SpectralSpy/internal/audiofile"
)

func FFmpegVersion(ctx context.Context) (string, error) {
	out, err := exec.CommandContext(ctx, "ffmpeg", "-version").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("ffmpeg -version: %w", err)
	}
	return strings.SplitN(string(out), "\n", 2)[0], nil
}

func FFmpeg(ctx context.Context, samples []float64, rate int, c evaluation.Condition) ([]float64, error) {
	dir, err := os.MkdirTemp("", "spectralspy-transform-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	input := filepath.Join(dir, "input.wav")
	if err := audiofile.WriteWAV(input, samples, rate); err != nil {
		return nil, err
	}
	output := filepath.Join(dir, "output.wav")
	args := []string{"-nostdin", "-v", "error", "-y", "-i", input}
	p := c.Params
	switch c.Kind {
	case "mp3":
		encoded := filepath.Join(dir, "encoded.mp3")
		encode := append(append([]string(nil), args...), "-codec:a", "libmp3lame", "-b:a", strconv.Itoa(int(p["bitrate_kbps"]))+"k", encoded)
		if err := ffmpeg(ctx, encode); err != nil {
			return nil, err
		}
		args = []string{"-nostdin", "-v", "error", "-y", "-i", encoded}
	case "eq":
		args = append(args, "-af", fmt.Sprintf("equalizer=f=%g:width_type=q:width=%g:g=%g", p["frequency_hz"], p["q"], p["gain_db"]))
	case "compression":
		args = append(args, "-af", fmt.Sprintf("acompressor=ratio=%g:threshold=%gdB", p["ratio"], p["threshold_db"]))
	default:
		return nil, fmt.Errorf("unsupported external transform %q", c.Kind)
	}
	args = append(args, "-ac", "1", "-ar", strconv.Itoa(rate), "-c:a", "pcm_s16le", output)
	if err := ffmpeg(ctx, args); err != nil {
		return nil, err
	}
	// Preserve transformed gain; do not normalize away the tested alteration.
	return audiofile.ReadWAV(output, rate, false)
}

func ffmpeg(ctx context.Context, args []string) error {
	output, err := exec.CommandContext(ctx, "ffmpeg", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
