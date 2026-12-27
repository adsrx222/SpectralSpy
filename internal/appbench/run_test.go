package appbench

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/adsrx222/SpectralSpy/fingerprint"
	"github.com/adsrx222/SpectralSpy/internal/benchio"
	"github.com/adsrx222/SpectralSpy/matching"
	app "github.com/adsrx222/SpectralSpy/src"
)

func fixtures() benchio.QuerySet {
	return benchio.QuerySet{Profile: fingerprint.Default().Profile(), Matcher: matching.DefaultConfig(), Cases: []benchio.QueryCase{
		{ID: "known", Fingerprints: []fingerprint.Fingerprint{{Hash: 1}}, ExpectedSongID: "a"},
		{ID: "unknown", Fingerprints: []fingerprint.Fingerprint{{Hash: 999}}},
	}}
}

func TestRunReadOnlyApplicationReplay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog with spaces.sqlite")
	writer, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.InitSchema(writer); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Exec(`INSERT INTO audio_hashes VALUES(1,'a',0),(2,'b',0)`); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := OpenReadOnly(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO audio_hashes VALUES(3,'forbidden',0)`); err == nil {
		t.Fatal("benchmark can modify catalog")
	}
	c := DefaultConfig()
	c.Rates = []int{500}
	c.Duration = 60 * time.Millisecond
	c.Warmup = 10 * time.Millisecond
	c.Repeats = 1
	c.SQLiteRepeats = 2
	c.MaxWorkers = 8
	report, err := Run(context.Background(), db, c, fixtures())
	if err != nil {
		t.Fatal(err)
	}
	if len(report.SQLite) != 4 || len(report.Loads) != 1 {
		t.Fatal("missing observations")
	}
	for _, observation := range report.SQLite {
		if !observation.Correct {
			t.Fatal("wrong SQLite response counted")
		}
	}
	load := report.Loads[0]
	if load.Requests == 0 || load.Correct != load.Requests || load.FailureRate != 0 || load.StatusCounts[404] == 0 || load.StatusCounts[200] == 0 || load.KnownRequests == 0 || load.UnknownRequests == 0 || load.UniqueCases != 2 {
		t.Fatalf("expected 404s treated as errors or incorrect response validation: %+v", load)
	}
	if report.Catalog.Tracks != 2 || report.Catalog.UniqueHashes != 2 || report.Catalog.MaxTracksPerHash != 1 {
		t.Fatal("incorrect catalog statistics")
	}
	if load.CorrectThroughput <= 0 || load.IssuedRate <= 0 || len(load.Observations) != load.Requests {
		t.Fatal("missing throughput/raw data")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Run(ctx, db, c, fixtures()); err == nil {
		t.Fatal("cancelled run succeeded")
	}
	bad := fixtures()
	bad.Cases[0].ExpectedSongID = "missing"
	if _, err := Run(context.Background(), db, c, bad); err == nil {
		t.Fatal("missing expected catalog track accepted")
	}
}

func TestOpenReadOnlyDoesNotCreateDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.sqlite")
	if _, err := OpenReadOnly(context.Background(), path); err == nil {
		t.Fatal("missing database opened")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("benchmark created a database")
	}
}

func TestConfigAndReplayValidation(t *testing.T) {
	c := DefaultConfig()
	q := fixtures()
	q.Cases[1].ExpectedSongID = "a"
	if err := validate(c, q); err == nil {
		t.Fatal("no unknown cases accepted")
	}
	q = fixtures()
	q.Cases[1].ID = q.Cases[0].ID
	if err := validate(c, q); err == nil {
		t.Fatal("duplicate cases accepted")
	}
	q = fixtures()
	q.Profile.ID = "old"
	if err := validate(c, q); err == nil {
		t.Fatal("wrong profile accepted")
	}
	q = fixtures()
	c.Rates = []int{50, 50}
	if err := validate(c, q); err == nil {
		t.Fatal("duplicate rates accepted")
	}
}
