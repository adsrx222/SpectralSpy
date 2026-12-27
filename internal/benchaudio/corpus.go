package benchaudio

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/adsrx222/SpectralSpy/evaluation"
	"github.com/adsrx222/SpectralSpy/internal/audiofile"
	"github.com/adsrx222/SpectralSpy/internal/benchio"
)

type Source struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}
type Manifest struct {
	Catalog []Source `json:"catalog"`
	Unknown []Source `json:"unknown"`
}

// LoadManifest resolves paths relative to the manifest. Samples are downmixed,
// linearly resampled, then peak-normalized once per full recording. Decoding is
// never included in extraction timings. Only authorized local WAVs are read.
func LoadManifest(ctx context.Context, path string, rate int) (evaluation.Corpus, error) {
	var manifest Manifest
	if err := benchio.ReadJSON(path, &manifest); err != nil {
		return evaluation.Corpus{}, err
	}
	base, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return evaluation.Corpus{}, err
	}
	var corpus evaluation.Corpus
	for role, sources := range [][]Source{manifest.Catalog, manifest.Unknown} {
		for _, source := range sources {
			if err := ctx.Err(); err != nil {
				return evaluation.Corpus{}, err
			}
			if source.Path == "" {
				return evaluation.Corpus{}, fmt.Errorf("empty path for %q", source.ID)
			}
			file := source.Path
			if !filepath.IsAbs(file) {
				file = filepath.Join(base, file)
			}
			info, err := os.Stat(file)
			if err != nil {
				return evaluation.Corpus{}, err
			}
			if !info.Mode().IsRegular() {
				return evaluation.Corpus{}, fmt.Errorf("not a regular audio file: %s", file)
			}
			samples, err := audiofile.ReadWAV(file, rate, true)
			if err != nil {
				return evaluation.Corpus{}, fmt.Errorf("decode %q: %w", source.ID, err)
			}
			track := evaluation.Track{ID: source.ID, Source: file, Samples: samples}
			if role == 0 {
				corpus.Catalog = append(corpus.Catalog, track)
			} else {
				corpus.Unknown = append(corpus.Unknown, track)
			}
		}
	}
	return corpus, nil
}
