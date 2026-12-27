// Package appbench measures the existing SQLite/HTTP application independently
// of core extraction and matching evaluation. It never ingests or migrates data.
package appbench

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/adsrx222/SpectralSpy/evaluation"
	"github.com/adsrx222/SpectralSpy/fingerprint"
	"github.com/adsrx222/SpectralSpy/internal/benchio"
	"github.com/adsrx222/SpectralSpy/matching"
	app "github.com/adsrx222/SpectralSpy/src"
	"github.com/gin-gonic/gin"
	vegeta "github.com/tsenart/vegeta/v12/lib"
)

type Config struct {
	Seed           int64         `json:"replay_seed"`
	Rates          []int         `json:"offered_rates"`
	Duration       time.Duration `json:"duration_nanoseconds"`
	Warmup         time.Duration `json:"warmup_nanoseconds"`
	Repeats        int           `json:"load_repeats"`
	SQLiteRepeats  int           `json:"sqlite_repeats_per_case"`
	Timeout        time.Duration `json:"request_timeout_nanoseconds"`
	MaxWorkers     uint64        `json:"max_client_workers"`
	P95Target      time.Duration `json:"p95_target_nanoseconds"`
	MaxFailureRate float64       `json:"max_failure_rate"`
}

func DefaultConfig() Config {
	return Config{Seed: 42, Rates: []int{50, 100, 200}, Duration: 30 * time.Second, Warmup: 2 * time.Second, Repeats: 3, SQLiteRepeats: 5, Timeout: 10 * time.Second, MaxWorkers: 256, P95Target: 100 * time.Millisecond, MaxFailureRate: 0.01}
}

type Observation struct {
	IssuedAt time.Time `json:"issued_at_utc"`
	CaseID   string    `json:"case_id"`
	Seconds  float64   `json:"seconds"`
	Status   int       `json:"status"`
	Correct  bool      `json:"correct"`
	Error    string    `json:"error,omitempty"`
}

type Load struct {
	KnownRequests     int                `json:"known_requests"`
	UnknownRequests   int                `json:"unknown_requests"`
	UniqueCases       int                `json:"distinct_replayed_cases"`
	OfferedRate       int                `json:"offered_rps"`
	Repeat            int                `json:"repeat"`
	OfferedSeconds    float64            `json:"offered_seconds"`
	ElapsedSeconds    float64            `json:"elapsed_seconds_including_drain"`
	Requests          int                `json:"requests"`
	Correct           int                `json:"correct_responses"`
	FailureRate       float64            `json:"failure_rate"`
	IssuedRate        float64            `json:"issued_rps"`
	CorrectThroughput float64            `json:"correct_responses_per_elapsed_second"`
	Latency           evaluation.Latency `json:"latency"`
	StatusCounts      map[int]int        `json:"status_counts"`
	MeetsTargets      bool               `json:"meets_targets"`
	Observations      []Observation      `json:"observations"`
}

type Catalog struct {
	Tracks            int     `json:"distinct_tracks"`
	Occurrences       int     `json:"fingerprint_occurrences"`
	UniqueHashes      int     `json:"unique_hashes"`
	MeanTracksPerHash float64 `json:"mean_tracks_per_hash"`
	MaxTracksPerHash  int     `json:"max_tracks_per_hash"`
}

type Report struct {
	Kind               string             `json:"kind"`
	Started            time.Time          `json:"started_utc"`
	Completed          time.Time          `json:"completed_utc"`
	Config             Config             `json:"config"`
	Queries            benchio.QuerySet   `json:"query_set"`
	SQLite             []Observation      `json:"sqlite_lookup_and_match_observations"`
	SQLiteLatency      evaluation.Latency `json:"sqlite_lookup_and_match_latency"`
	Loads              []Load             `json:"http_loads"`
	Catalog            Catalog            `json:"catalog_statistics"`
	HighestPassingRate int                `json:"highest_offered_rps_meeting_targets_in_every_repeat"`
}

func OpenReadOnly(ctx context.Context, path string) (*sql.DB, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	uri := url.URL{Scheme: "file", Path: absolute}
	db, err := sql.Open("sqlite3", uri.String()+"?mode=ro&_query_only=1&_busy_timeout=5000")
	if err != nil {
		return nil, err
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func validate(c Config, q benchio.QuerySet) error {
	if len(c.Rates) == 0 || c.Duration <= 0 || c.Warmup < 0 || c.Repeats < 1 || c.SQLiteRepeats < 1 || c.Timeout <= 0 || c.MaxWorkers < 1 || c.P95Target <= 0 || math.IsNaN(c.MaxFailureRate) || math.IsInf(c.MaxFailureRate, 0) || c.MaxFailureRate < 0 || c.MaxFailureRate > 1 {
		return fmt.Errorf("invalid application benchmark settings")
	}
	seenRates := map[int]bool{}
	for _, rate := range c.Rates {
		if rate < 1 || seenRates[rate] {
			return fmt.Errorf("rates must be positive and unique")
		}
		seenRates[rate] = true
	}
	if !q.Profile.Compatible(fingerprint.Default().Profile()) || !q.Profile.Compatible(q.Matcher.Profile) {
		return fmt.Errorf("replay profile must match the application's default profile")
	}
	if len(q.Cases) < 2 {
		return fmt.Errorf("provide at least two varied replay cases")
	}
	positive, negative := 0, 0
	ids := map[string]bool{}
	for _, fixture := range q.Cases {
		if fixture.ExpectedSongID == "" {
			negative++
		} else {
			positive++
		}
		if fixture.ID == "" || ids[fixture.ID] || len(fixture.Fingerprints) == 0 || len(fixture.Fingerprints) > app.MAX_REQUEST_LENGTH {
			return fmt.Errorf("invalid replay case %q", fixture.ID)
		}
		ids[fixture.ID] = true
		body, err := json.Marshal(app.IdentifyRequest{Fingerprints: fixture.Fingerprints})
		if err != nil {
			return err
		}
		if len(body) > 2*1024*1024 {
			return fmt.Errorf("case %q exceeds HTTP body limit", fixture.ID)
		}
	}
	if positive == 0 || negative == 0 {
		return fmt.Errorf("include both known and unknown replay cases")
	}
	return nil
}

func Run(ctx context.Context, db *sql.DB, c Config, queries benchio.QuerySet) (Report, error) {
	if err := validate(c, queries); err != nil {
		return Report{}, err
	}
	matcher, err := matching.New(queries.Matcher)
	if err != nil {
		return Report{}, err
	}
	for _, fixture := range queries.Cases {
		if _, err := matcher.Match(ctx, fixture.Fingerprints, nil); err != nil {
			return Report{}, fmt.Errorf("fixture %q: %w", fixture.ID, err)
		}
	}
	// A typo or mismatched catalog ID must not quietly turn a positive workload
	// into repeated fast no-match responses.
	seen := map[string]bool{}
	for _, fixture := range queries.Cases {
		if fixture.ExpectedSongID != "" && !seen[fixture.ExpectedSongID] {
			var found int
			if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM audio_hashes WHERE song_id = ?)", fixture.ExpectedSongID).Scan(&found); err != nil {
				return Report{}, err
			}
			if found == 0 {
				return Report{}, fmt.Errorf("expected song %q is absent from SQLite", fixture.ExpectedSongID)
			}
			seen[fixture.ExpectedSongID] = true
		}
	}
	report := Report{Kind: "sqlite_http_application", Started: time.Now().UTC(), Config: c, Queries: queries}
	identifier := app.NewIdentifier(db, matcher, slog.New(slog.NewTextHandler(io.Discard, nil)))
	var latencies []float64
	for _, fixture := range queries.Cases {
		// One explicit untimed SQLite warmup per fixture.
		if _, err := identifier.Identify(ctx, fixture.Fingerprints); err != nil && !errors.Is(err, app.ErrNoMatch) {
			return Report{}, err
		}
		for n := 0; n < c.SQLiteRepeats; n++ {
			t := time.Now()
			response, err := identifier.Identify(ctx, fixture.Fingerprints)
			elapsed := time.Since(t).Seconds()
			status := http.StatusOK
			if errors.Is(err, app.ErrNoMatch) {
				status = http.StatusNotFound
			} else if err != nil {
				return Report{}, err
			}
			correct := (fixture.ExpectedSongID == "" && status == 404) || (fixture.ExpectedSongID != "" && status == 200 && response.SongID == fixture.ExpectedSongID)
			report.SQLite = append(report.SQLite, Observation{CaseID: fixture.ID, IssuedAt: t.UTC(), Seconds: elapsed, Status: status, Correct: correct})
			latencies = append(latencies, elapsed)
		}
	}
	report.SQLiteLatency = evaluation.Summarize(latencies)
	router := gin.New()
	router.POST("/identify", identifier.Handler())
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return Report{}, fmt.Errorf("start loopback benchmark server: %w", err)
	}
	server := &http.Server{Handler: router, ReadHeaderTimeout: 5 * time.Second}
	defer server.Close()
	go func() { _ = server.Serve(listener) }()
	serverURL := "http://" + listener.Addr().String()
	targets := make([]vegeta.Target, len(queries.Cases))
	for i, fixture := range queries.Cases {
		body, err := json.Marshal(app.IdentifyRequest{Fingerprints: fixture.Fingerprints})
		if err != nil {
			return Report{}, err
		}
		targets[i] = vegeta.Target{Method: http.MethodPost, URL: fmt.Sprintf("%s/identify?case=%d", serverURL, i), Body: body, Header: http.Header{"Content-Type": []string{"application/json"}}}
	}
	for _, rate := range c.Rates {
		passed := true
		for repeat := 0; repeat < c.Repeats; repeat++ {
			if c.Warmup > 0 {
				if _, err := attack(ctx, c, queries, targets, rate, repeat, c.Warmup, false); err != nil {
					return Report{}, err
				}
			}
			load, err := attack(ctx, c, queries, targets, rate, repeat, c.Duration, true)
			if err != nil {
				return Report{}, err
			}
			passed = passed && load.MeetsTargets
			report.Loads = append(report.Loads, load)
		}
		if passed && rate > report.HighestPassingRate {
			report.HighestPassingRate = rate
		}
	}
	if err := db.QueryRowContext(ctx, "SELECT COUNT(DISTINCT song_id), COUNT(*) FROM audio_hashes").Scan(&report.Catalog.Tracks, &report.Catalog.Occurrences); err != nil {
		return Report{}, err
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(AVG(n),0), COALESCE(MAX(n),0) FROM (SELECT COUNT(DISTINCT song_id) AS n FROM audio_hashes GROUP BY hash)`).Scan(&report.Catalog.UniqueHashes, &report.Catalog.MeanTracksPerHash, &report.Catalog.MaxTracksPerHash); err != nil {
		return Report{}, err
	}
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	report.Completed = time.Now().UTC()
	return report, nil
}

func attack(ctx context.Context, c Config, queries benchio.QuerySet, targets []vegeta.Target, rate, repeat int, duration time.Duration, record bool) (Load, error) {
	attacker := vegeta.NewAttacker(vegeta.Workers(min(uint64(10), c.MaxWorkers)), vegeta.MaxWorkers(c.MaxWorkers), vegeta.Timeout(c.Timeout), vegeta.MaxBody(64*1024))
	stop := context.AfterFunc(ctx, func() { attacker.Stop() })
	defer stop()
	// Use an explicit 50/50 known/unknown workload instead of replaying only
	// the known prefix of a large exported query set at lower offered rates.
	groups := [2][]vegeta.Target{}
	for i, target := range targets {
		role := 0
		if queries.Cases[i].ExpectedSongID == "" {
			role = 1
		}
		groups[role] = append(groups[role], target)
	}
	rng := rand.New(rand.NewSource(c.Seed + int64(repeat)))
	for _, group := range groups {
		rng.Shuffle(len(group), func(i, j int) { group[i], group[j] = group[j], group[i] })
	}
	var sequence atomic.Uint64
	targeter := func(target *vegeta.Target) error {
		n := sequence.Add(1) - 1
		group := groups[n%2]
		*target = group[(n/2)%uint64(len(group))]
		return nil
	}
	load := Load{OfferedRate: rate, Repeat: repeat, OfferedSeconds: duration.Seconds(), StatusCounts: map[int]int{}}
	var latencies []float64
	var earliest, latest time.Time
	seenCases := map[string]bool{}
	t := time.Now()
	for result := range attacker.Attack(targeter, vegeta.Rate{Freq: rate, Per: time.Second}, duration, "application") {
		if !record {
			continue
		}
		load.Requests++
		load.StatusCounts[int(result.Code)]++
		if earliest.IsZero() || result.Timestamp.Before(earliest) {
			earliest = result.Timestamp
		}
		if result.Timestamp.After(latest) {
			latest = result.Timestamp
		}
		observation := Observation{IssuedAt: result.Timestamp.UTC(), Seconds: result.Latency.Seconds(), Status: int(result.Code), Error: result.Error}
		parsed, err := url.Parse(result.URL)
		index := -1
		if err == nil {
			if n, err := strconv.Atoi(parsed.Query().Get("case")); err == nil {
				index = n
			}
		}
		if index >= 0 && index < len(queries.Cases) {
			fixture := queries.Cases[index]
			observation.CaseID = fixture.ID
			seenCases[fixture.ID] = true
			if fixture.ExpectedSongID == "" {
				load.UnknownRequests++
			} else {
				load.KnownRequests++
			}
			if result.Error == "" || result.Code == http.StatusNotFound {
				if fixture.ExpectedSongID == "" {
					var body app.APIError
					observation.Correct = result.Code == 404 && json.Unmarshal(result.Body, &body) == nil && body.Error == "No matching song found"
				} else {
					var body app.IdentifyResponse
					observation.Correct = result.Code == 200 && json.Unmarshal(result.Body, &body) == nil && body.SongID == fixture.ExpectedSongID
				}
			}
		}
		if observation.Correct {
			observation.Error = ""
			load.Correct++
		}
		latencies = append(latencies, observation.Seconds)
		load.Observations = append(load.Observations, observation)
	}
	load.ElapsedSeconds = time.Since(t).Seconds()
	if err := ctx.Err(); err != nil {
		return Load{}, err
	}
	if !record {
		return load, nil
	}
	if load.Requests == 0 {
		return Load{}, fmt.Errorf("load test issued no requests")
	}
	load.UniqueCases = len(seenCases)
	load.FailureRate = float64(load.Requests-load.Correct) / float64(load.Requests)
	load.IssuedRate = float64(load.Requests) / duration.Seconds()
	if load.Requests > 1 && latest.After(earliest) {
		load.IssuedRate = float64(load.Requests-1) / latest.Sub(earliest).Seconds()
	}
	load.CorrectThroughput = float64(load.Correct) / load.ElapsedSeconds
	load.Latency = evaluation.Summarize(latencies)
	load.MeetsTargets = load.Latency.P95 != nil && *load.Latency.P95 <= c.P95Target.Seconds() && load.FailureRate <= c.MaxFailureRate && load.IssuedRate >= 0.95*float64(rate)
	return load, nil
}
