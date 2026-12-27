package fingerprint_test

import (
	"context"
	"errors"
	"math"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/adsrx222/SpectralSpy/fingerprint"
)

func TestGenerateHashEntries_UnsortedTethers(t *testing.T) {
	anchor := fingerprint.ConstellationPoint{Timestamp: 0, Frequency: 100, BinIndex: 100}
	valid := fingerprint.ConstellationPoint{Timestamp: 4096, Frequency: 100, BinIndex: 100}
	peaks := [][]fingerprint.ConstellationPoint{{anchor}, nil, {
		{Timestamp: 4096, Frequency: 110, BinIndex: 110}, valid,
	}}
	fps := fingerprint.GenerateHashEntries(context.Background(), peaks)
	if len(fps) != 1 || fps[0].Hash != fingerprint.HashPair(anchor, valid) {
		t.Fatalf("valid tether skipped: %+v", fps)
	}
}

func TestFindPeaks_TopKRestoresFrequencyOrder(t *testing.T) {
	row := make([]float64, 80)
	for i, bin := range []int{6, 18, 30, 42, 54, 66} {
		row[bin] = []float64{2, 6, 3, 5, 4, 1}[i]
	}
	peaks := fingerprint.FindPeaks(context.Background(), fingerprint.Spectrogram{Mags: [][]float64{row}, Times: []float64{2048}, BinHz: 1})
	if len(peaks) != 1 || len(peaks[0]) != 5 {
		t.Fatalf("unexpected peaks: %+v", peaks)
	}
	for i, p := range peaks[0] {
		if p.BinIndex != 6+i*12 {
			t.Fatalf("wrong retained/order peak %d: %+v", i, p)
		}
	}
}

func TestEngine_ConfigValidation(t *testing.T) {
	tests := []struct {
		name   string
		change func(*fingerprint.Config)
	}{
		{"sample rate", func(c *fingerprint.Config) { c.SampleRate = 0 }},
		{"window", func(c *fingerprint.Config) { c.WindowSize = 1 }},
		{"hop", func(c *fingerprint.Config) { c.HopSize = c.WindowSize + 1 }},
		{"neighborhood", func(c *fingerprint.Config) { c.PeakNeighborhoodTime = -1 }},
		{"target", func(c *fingerprint.Config) { c.TargetTimeStart = 0 }},
		{"target order", func(c *fingerprint.Config) { c.TargetTimeEnd = 1 }},
		{"fanout", func(c *fingerprint.Config) { c.MaxFanOut = 0 }},
		{"peaks", func(c *fingerprint.Config) { c.MaxPeaksPerFrame = 0 }},
		{"threshold", func(c *fingerprint.Config) { c.ThresholdFactor = math.NaN() }},
		{"workers", func(c *fingerprint.Config) { c.Workers = -1 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := fingerprint.DefaultConfig()
			tt.change(&c)
			if _, err := fingerprint.New(c); err == nil {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
}

func TestEngine_ConfigIsolationAndProfile(t *testing.T) {
	c := fingerprint.DefaultConfig()
	c.Workers = 1
	serial, err := fingerprint.New(c)
	if err != nil {
		t.Fatal(err)
	}
	c.Workers = 4
	parallel, err := fingerprint.New(c)
	if err != nil {
		t.Fatal(err)
	}
	if !serial.Profile().Compatible(parallel.Profile()) {
		t.Fatal("worker count changed compatibility")
	}
	c.MaxFanOut = 1
	limited, err := fingerprint.New(c)
	if err != nil {
		t.Fatal(err)
	}
	if serial.Profile().Compatible(limited.Profile()) {
		t.Fatal("different extraction settings share profile")
	}
	copy := serial.Config()
	copy.HopSize = 1
	if serial.Config().HopSize == 1 {
		t.Fatal("configuration escaped engine")
	}
	samples := makeSine(fingerprint.SAMPLE_RATE, 1000)
	a, err := serial.Process(context.Background(), samples)
	if err != nil {
		t.Fatal(err)
	}
	b, err := parallel.Process(context.Background(), samples)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a.Fingerprints, b.Fingerprints) {
		t.Fatal("worker count changed fingerprints")
	}
	if a.Profile != serial.Profile() || a.Metrics.TotalDuration <= 0 {
		t.Fatal("missing extraction metadata")
	}
	limitedFingerprints := limitedResult(t, limited, samples).Fingerprints
	for _, frame := range a.Peaks {
		count := 0
		for _, fp := range limitedFingerprints {
			if fp.AnchorTime == frame[0].Timestamp {
				count++
			}
		}
		if count > len(frame) {
			t.Fatalf("configured fanout limit ignored: %d", count)
		}
	}
}

func limitedResult(t *testing.T, e *fingerprint.Engine, samples []float64) fingerprint.Result {
	t.Helper()
	r, err := e.Process(context.Background(), samples)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestEngine_NondefaultSampleRateKeepsUpperSpectrum(t *testing.T) {
	c := fingerprint.DefaultConfig()
	c.SampleRate = 8000
	c.WindowSize = 256
	c.HopSize = 64
	c.PeakNeighborhoodTime = 1
	e, err := fingerprint.New(c)
	if err != nil {
		t.Fatal(err)
	}
	samples := make([]float64, 8000)
	for i := range samples {
		samples[i] = math.Sin(2 * math.Pi * 3000 * float64(i) / 8000)
	}
	result, err := e.Process(context.Background(), samples)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, frame := range result.Peaks {
		for _, p := range frame {
			if math.Abs(p.Frequency-3000) < 40 {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("upper half of real FFT spectrum was discarded")
	}
	if result.Profile.SampleRate != 8000 || result.Profile.HopSize != 64 {
		t.Fatal("incorrect timing profile")
	}
}

func TestEngine_ErrorsDiscardPartialResults(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result, err := fingerprint.Default().Process(ctx, makeSine(1000, 440))
	if !errors.Is(err, context.Canceled) || len(result.Fingerprints) != 0 || result.Profile.ID != "" {
		t.Fatalf("cancellation: %+v, %v", result, err)
	}
	for _, bad := range []float64{math.NaN(), math.Inf(1), math.MaxFloat64} {
		result, err = fingerprint.Default().Process(context.Background(), []float64{0, bad})
		if !errors.Is(err, fingerprint.ErrInvalidSamples) || len(result.Fingerprints) != 0 {
			t.Fatalf("invalid input: %+v, %v", result, err)
		}
	}
	deadline, stop := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer stop()
	if _, err := fingerprint.Default().Process(deadline, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline: %v", err)
	}
	result, err = fingerprint.Default().Process(context.Background(), nil)
	if err != nil || len(result.Fingerprints) != 0 || result.Profile.ID == "" {
		t.Fatalf("empty input: %+v, %v", result, err)
	}
}

func TestEngine_SharedInstanceConcurrent(t *testing.T) {
	e := fingerprint.Default()
	samples := makeSine(8192, 1000)
	want := limitedResult(t, e, samples).Fingerprints
	var wg sync.WaitGroup
	for n := 0; n < 8; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			result, err := e.Process(context.Background(), samples)
			if err != nil || !reflect.DeepEqual(result.Fingerprints, want) {
				t.Errorf("concurrent extraction differs: %v", err)
			}
		}()
	}
	wg.Wait()
}
