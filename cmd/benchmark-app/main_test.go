package main

import (
	"bytes"
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/adsrx222/SpectralSpy/fingerprint"
	"github.com/adsrx222/SpectralSpy/internal/appbench"
	"github.com/adsrx222/SpectralSpy/internal/benchio"
	"github.com/adsrx222/SpectralSpy/matching"
	app "github.com/adsrx222/SpectralSpy/src"
)

func TestApplicationCommandEndToEnd(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "catalog.sqlite")
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.InitSchema(db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO audio_hashes VALUES(1,'a',0),(2,'b',0)`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	fixtures := benchio.QuerySet{Profile: fingerprint.Default().Profile(), Matcher: matching.DefaultConfig(), Cases: []benchio.QueryCase{
		{ID: "known", Fingerprints: []fingerprint.Fingerprint{{Hash: 1}}, ExpectedSongID: "a"},
		{ID: "unknown", Fingerprints: []fingerprint.Fingerprint{{Hash: 999}}},
	}}
	queryPath := filepath.Join(dir, "queries.json")
	if err := benchio.WriteJSON(queryPath, fixtures); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := run(context.Background(), []string{"--db", path, "--queries", queryPath, "--output", filepath.Join(dir, "results"), "--rates", "500", "--duration", "60ms", "--warmup", "0", "--repeats", "1", "--sqlite-repeats", "1"}, &output); err != nil {
		t.Fatal(err)
	}
	paths, err := filepath.Glob(filepath.Join(dir, "results", "application-*", "report.json"))
	if err != nil || len(paths) != 1 {
		t.Fatal("completed report missing", err)
	}
	var report struct {
		Environment benchio.Environment `json:"environment"`
		Application appbench.Report     `json:"application"`
	}
	if err := benchio.ReadJSON(paths[0], &report); err != nil {
		t.Fatal(err)
	}
	if report.Application.Kind != "sqlite_http_application" || len(report.Application.Loads) != 1 || report.Application.Loads[0].FailureRate != 0 {
		t.Fatal("invalid application result")
	}
}

func TestApplicationCommandRequiresInputs(t *testing.T) {
	var output bytes.Buffer
	if err := run(context.Background(), nil, &output); err == nil {
		t.Fatal("missing inputs accepted")
	}
}
