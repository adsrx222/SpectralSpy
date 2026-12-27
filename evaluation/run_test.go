package evaluation

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/adsrx222/SpectralSpy/fingerprint"
	"github.com/adsrx222/SpectralSpy/matching"
)

func testConfig() Config {
	c := DefaultConfig()
	c.Engine.SampleRate = 8000
	c.Engine.WindowSize = 256
	c.Engine.HopSize = 64
	c.Engine.Workers = 1
	e, _ := fingerprint.New(c.Engine)
	c.Matcher.Profile = e.Profile()
	c.Durations = []float64{0.2, 0.3}
	c.QueriesPerTrack = 2
	c.Repeats = 2
	c.Warmup = 1
	c.Conditions = []Condition{{Name: "clean", Kind: "clean"}, {Name: "noise", Kind: "noise", Params: map[string]float64{"snr_db": 10}}}
	return c
}

func testCorpus() Corpus {
	signal := func(f float64) []float64 {
		out := make([]float64, 4800)
		for i := range out {
			t := float64(i) / 8000
			out[i] = 0.6*math.Sin(2*math.Pi*(f*t+100*t*t)) + 0.15*math.Sin(2*math.Pi*(f+80)*t)
		}
		return out
	}
	return Corpus{Catalog: []Track{{ID: "a", Samples: signal(300)}, {ID: "b", Samples: signal(900)}}, Unknown: []Track{{ID: "unknown", Samples: signal(1800)}}}
}

func TestRunner_ReproducibleQueriesAndQuality(t *testing.T) {
	c := testConfig()
	corpus := testCorpus()
	runner := Runner{Config: c}
	first, err := runner.Run(context.Background(), corpus)
	if err != nil {
		t.Fatal(err)
	}
	corpus.Catalog[0], corpus.Catalog[1] = corpus.Catalog[1], corpus.Catalog[0]
	second, err := runner.Run(context.Background(), corpus)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first.Queries, second.Queries) || !reflect.DeepEqual(first.Trials, second.Trials) {
		t.Fatal("seeded quality depends on timing or corpus order")
	}
	if len(first.Queries) != 12 || len(first.Extraction) != 24 || len(first.Matching) != 24 || len(first.Trials) != 24 {
		t.Fatal("timing repeats changed quality denominators")
	}
	if len(first.Quality) != 2 || len(first.Robustness) != 2 {
		t.Fatal("clean and robustness summaries not separated")
	}
	for _, row := range append(first.Quality, first.Robustness...) {
		if row.KnownQueries != 4 || row.UnknownQueries != 2 || row.KnownTracks != 2 || row.UnknownTracks != 1 {
			t.Fatalf("wrong denominators: %+v", row)
		}
		if row.Correct+row.Wrong+row.RejectedKnown != row.KnownQueries || row.FalseAccepts+row.RejectedUnknown != row.UnknownQueries {
			t.Fatal("outcomes do not partition queries")
		}
	}
	for _, row := range first.ExtractionSummary {
		if row.Latency.P95 != nil || row.Latency.P99 != nil {
			t.Fatal("unsupported tail estimates emitted")
		}
	}
	for _, q := range first.Queries {
		if q.SampleCount != int(q.Duration*8000) {
			t.Fatal("reported duration differs from actual input")
		}
	}
	for _, trial := range first.Trials {
		if !trial.Known && trial.OffsetError != nil {
			t.Fatal("unknown input has offset accuracy")
		}
		if trial.HashPrecision != nil && (*trial.HashPrecision < 0 || *trial.HashPrecision > 1) {
			t.Fatal("invalid hash precision")
		}
	}
	c.Seed++
	queries := prepareQueries(corpus, c)
	if reflect.DeepEqual(first.Queries[0], queries[0].query) {
		t.Fatal("seed has no effect")
	}
}

func TestRunner_InvalidCorpusAndConfiguration(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Corpus, *Config)
	}{
		{"single candidate", func(p *Corpus, c *Config) { p.Catalog = p.Catalog[:1] }},
		{"no unknown", func(p *Corpus, c *Config) { p.Unknown = nil }},
		{"duplicate ID", func(p *Corpus, c *Config) { p.Unknown[0].ID = p.Catalog[0].ID }},
		{"leaked recording", func(p *Corpus, c *Config) { p.Unknown[0].Samples = append([]float64(nil), p.Catalog[0].Samples...) }},
		{"short recording", func(p *Corpus, c *Config) { p.Catalog[0].Samples = p.Catalog[0].Samples[:50] }},
		{"invalid samples", func(p *Corpus, c *Config) { p.Unknown[0].Samples[0] = math.NaN() }},
		{"no repeats", func(p *Corpus, c *Config) { c.Repeats = 0 }},
		{"duplicate duration", func(p *Corpus, c *Config) { c.Durations = []float64{0.2, 0.2} }},
		{"no clean", func(p *Corpus, c *Config) { c.Conditions = c.Conditions[1:] }},
		{"duplicate condition", func(p *Corpus, c *Config) { c.Conditions = append(c.Conditions, c.Conditions[0]) }},
		{"bad SNR", func(p *Corpus, c *Config) { c.Conditions[1].Params["snr_db"] = math.NaN() }},
		{"bad parameter", func(p *Corpus, c *Config) { c.Conditions[1].Params["snr"] = 10 }},
		{"missing transformer", func(p *Corpus, c *Config) { c.Conditions = append(c.Conditions, FFmpegConditions()[0]) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			corpus, c := testCorpus(), testConfig()
			tt.change(&corpus, &c)
			if _, err := (Runner{Config: c}).Run(context.Background(), corpus); err == nil {
				t.Fatal("invalid run succeeded")
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (Runner{Config: testConfig()}).Run(ctx, testCorpus()); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestSamplingAllAvailableOffsetsTerminates(t *testing.T) {
	c := testConfig()
	c.Durations = []float64{0.2}
	c.QueriesPerTrack = 5
	corpus := testCorpus()
	for i := range corpus.Catalog {
		corpus.Catalog[i].Samples = corpus.Catalog[i].Samples[:1604]
	}
	corpus.Unknown[0].Samples = corpus.Unknown[0].Samples[:1604]
	queries := prepareQueries(corpus, c)
	seen := map[int]bool{}
	for _, q := range queries {
		if q.query.TrackID == "a" {
			seen[q.query.StartSample] = true
		}
	}
	if len(seen) != 5 {
		t.Fatal("sample offsets are not distinct")
	}
}

func TestClassifyAndAggregateOutcomes(t *testing.T) {
	query := Query{ID: "known", TrackID: "a", Known: true, Duration: 1}
	correct := classify(query, matching.Result{Decision: matching.Matched, Best: matching.Candidate{SongID: "a", TimeOffset: 2.1}}, 2)
	wrong := classify(query, matching.Result{Decision: matching.Matched, Best: matching.Candidate{SongID: "b"}}, 2)
	rejected := classify(query, matching.Result{Decision: matching.Ambiguous}, 2)
	query.Known = false
	query.TrackID = "unknown"
	acceptedUnknown := classify(query, matching.Result{Decision: matching.Matched}, 0)
	rejectedUnknown := classify(query, matching.Result{Decision: matching.NoMatch}, 0)
	rows := qualitySummary([]Trial{correct, wrong, rejected, acceptedUnknown, rejectedUnknown}, 0.2)
	q := rows[0]
	if q.Correct != 1 || q.Wrong != 1 || q.RejectedKnown != 1 || q.FalseAccepts != 1 || q.RejectedUnknown != 1 || *q.CorrectRate != 1.0/3 || *q.FalseAcceptRate != 0.5 {
		t.Fatalf("wrong aggregation: %+v", q)
	}
	if correct.OffsetError == nil || math.Abs(*correct.OffsetError-0.1) > 1e-10 || wrong.OffsetError != nil || acceptedUnknown.ExpectedOffset != nil {
		t.Fatal("offset errors are not conditional on correct identification")
	}
	p, r := hashOverlap([]fingerprint.Fingerprint{{Hash: 1}, {Hash: 1}, {Hash: 2}}, []fingerprint.Fingerprint{{Hash: 1}, {Hash: 1}, {Hash: 3}})
	if *p != 0.5 || *r != 0.5 {
		t.Fatal("hash diagnostic mixes sets and occurrences")
	}
}

func TestTransformSeedsAndSNRDirection(t *testing.T) {
	samples := make([]float64, 8000)
	for i := range samples {
		samples[i] = 0.5
	}
	power := func(a []float64) float64 {
		v := 0.0
		for i, x := range a {
			v += (x - samples[i]) * (x - samples[i])
		}
		return v
	}
	condition := Condition{Kind: "noise", Params: map[string]float64{"snr_db": 0}}
	noisy, err := transform(context.Background(), samples, 8000, condition, 42, nil)
	if err != nil {
		t.Fatal(err)
	}
	repeat, _ := transform(context.Background(), samples, 8000, condition, 42, nil)
	condition.Params["snr_db"] = 30
	quiet, _ := transform(context.Background(), samples, 8000, condition, 42, nil)
	if !reflect.DeepEqual(noisy, repeat) || math.Abs(power(noisy)/power(quiet)-1000) > 1e-7 {
		t.Fatal("incorrect SNR units/direction or nondeterministic noise")
	}
	for _, s := range samples {
		if s != 0.5 {
			t.Fatal("transform mutated clean query")
		}
	}
	echo, _ := transform(context.Background(), []float64{1, 0, 0}, 1000, Condition{Kind: "echo", Params: map[string]float64{"delay_ms": 1, "decay": 0.5}}, 0, nil)
	if !reflect.DeepEqual(echo, []float64{1, 0.5, 0}) {
		t.Fatal("echo changed origin or used feedback")
	}
}

func TestSummarizeTailSupport(t *testing.T) {
	values := make([]float64, 100)
	for i := range values {
		values[i] = float64(i + 1)
	}
	small := Summarize(values[:19])
	if small.P95 != nil || small.P99 != nil {
		t.Fatal("small sample tails exposed")
	}
	result := Summarize(values)
	if result.P50 != 50 || *result.P95 != 95 || *result.P99 != 99 || result.Mean != 50.5 {
		t.Fatalf("wrong quantiles: %+v", result)
	}
}
