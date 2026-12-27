package main

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/adsrx222/SpectralSpy/evaluation"
	"github.com/adsrx222/SpectralSpy/internal/audiofile"
	"github.com/adsrx222/SpectralSpy/internal/benchio"
)

func TestCoreCommandEndToEnd(t *testing.T) {
	dir := t.TempDir()
	for n, freq := range []float64{440, 1000, 1760} {
		samples := make([]float64, 132300)
		for i := range samples {
			t := float64(i) / 44100
			samples[i] = 0.6 * math.Sin(2*math.Pi*freq*t)
		}
		name := []string{"a.wav", "b.wav", "unknown.wav"}[n]
		if err := audiofile.WriteWAV(filepath.Join(dir, name), samples, 44100); err != nil {
			t.Fatal(err)
		}
	}
	manifest := filepath.Join(dir, "manifest.json")
	if err := os.WriteFile(manifest, []byte(`{"catalog":[{"id":"a","path":"a.wav"},{"id":"b","path":"b.wav"}],"unknown":[{"id":"u","path":"unknown.wav"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := run(context.Background(), []string{"--manifest", manifest, "--output", filepath.Join(dir, "results"), "--durations", "1", "--queries", "1", "--repeats", "1", "--warmup", "0", "--export-app-queries"}, &output); err != nil {
		t.Fatal(err)
	}
	paths, err := filepath.Glob(filepath.Join(dir, "results", "core-*", "report.json"))
	if err != nil || len(paths) != 1 {
		t.Fatalf("no completed report: %v", err)
	}
	var result struct {
		Environment benchio.Environment `json:"environment"`
		Evaluation  evaluation.Report   `json:"evaluation"`
	}
	if err := benchio.ReadJSON(paths[0], &result); err != nil {
		t.Fatal(err)
	}
	if result.Environment.Go == "" || len(result.Evaluation.Quality) != 1 || len(result.Evaluation.Robustness) != 7 || len(result.Evaluation.Queries) != 3 {
		t.Fatal("missing result groups/provenance")
	}
	if result.Evaluation.Quality[0].KnownQueries != 2 || result.Evaluation.Quality[0].UnknownQueries != 1 {
		t.Fatal("wrong manifest denominators")
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(paths[0]), "application_queries.json"))
	if err != nil {
		t.Fatal(err)
	}
	var set benchio.QuerySet
	if err := json.Unmarshal(data, &set); err != nil {
		t.Fatal(err)
	}
	if len(set.Cases) == 0 || set.Profile.ID != result.Evaluation.Config.Matcher.Profile.ID {
		t.Fatal("bad application replay export")
	}
}

func TestCoreCommandRejectsUnsupportedOrInvalidArguments(t *testing.T) {
	var output bytes.Buffer
	for _, args := range [][]string{{}, {"--dbpath", "old.sqlite"}, {"--manifest", "missing", "--output", t.TempDir(), "--durations", "NaN"}} {
		if err := run(context.Background(), args, &output); err == nil {
			t.Fatal("invalid invocation succeeded")
		}
	}
}
