package evaluation

import (
	"fmt"
	"math"

	"github.com/adsrx222/SpectralSpy/fingerprint"
	"github.com/adsrx222/SpectralSpy/matching"
)

func DefaultConfig() Config {
	mc := matching.DefaultConfig()
	mc.MinAlignedMatches = 3
	mc.MinConfidence = 1.2
	return Config{Seed: 42, Durations: []float64{0.5, 1, 2, 5}, QueriesPerTrack: 3, Repeats: 5, Warmup: 1, OffsetTolerance: 0.1,
		Engine: fingerprint.DefaultConfig(), Matcher: mc, Conditions: []Condition{
			{Name: "clean", Kind: "clean"},
			{Name: "noise_30db", Kind: "noise", Params: map[string]float64{"snr_db": 30}},
			{Name: "noise_10db", Kind: "noise", Params: map[string]float64{"snr_db": 10}},
			{Name: "noise_0db", Kind: "noise", Params: map[string]float64{"snr_db": 0}},
			{Name: "noise_minus5db", Kind: "noise", Params: map[string]float64{"snr_db": -5}},
			{Name: "clipping_0.3", Kind: "clipping", Params: map[string]float64{"level": 0.3}},
			{Name: "lowpass_2khz", Kind: "lowpass", Params: map[string]float64{"cutoff_hz": 2000}},
			{Name: "echo_80ms", Kind: "echo", Params: map[string]float64{"delay_ms": 80, "decay": 0.4}},
		}}
}

func FFmpegConditions() []Condition {
	return []Condition{
		{Name: "mp3_96kbps", Kind: "mp3", Params: map[string]float64{"bitrate_kbps": 96}},
		{Name: "mp3_16kbps", Kind: "mp3", Params: map[string]float64{"bitrate_kbps": 16}},
		{Name: "eq_notch_1khz", Kind: "eq", Params: map[string]float64{"frequency_hz": 1000, "gain_db": -12, "q": 1}},
		{Name: "compressor_4to1", Kind: "compression", Params: map[string]float64{"ratio": 4, "threshold_db": -18}},
	}
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func (c Config) Validate() error {
	if err := c.Engine.Validate(); err != nil {
		return err
	}
	if _, err := matching.New(c.Matcher); err != nil {
		return err
	}
	engine, err := fingerprint.New(c.Engine)
	if err != nil {
		return err
	}
	if !engine.Profile().Compatible(c.Matcher.Profile) {
		return fmt.Errorf("engine and matcher profiles differ")
	}
	if len(c.Durations) == 0 || c.QueriesPerTrack < 1 || c.Repeats < 1 || c.Warmup < 0 || !finite(c.OffsetTolerance) || c.OffsetTolerance < 0 {
		return fmt.Errorf("invalid durations, query count, repeat count, warmup, or offset tolerance")
	}
	seenDur := map[int]bool{}
	minDuration := math.Inf(1)
	for _, d := range c.Durations {
		if !finite(d) || d <= 0 || d*float64(c.Engine.SampleRate) >= float64(int(^uint(0)>>1)) {
			return fmt.Errorf("invalid duration %v", d)
		}
		samples := int(math.Round(d * float64(c.Engine.SampleRate)))
		if samples < 1 || seenDur[samples] {
			return fmt.Errorf("durations must have distinct positive sample lengths")
		}
		seenDur[samples] = true
		minDuration = math.Min(minDuration, float64(samples)/float64(c.Engine.SampleRate))
	}
	names := map[string]bool{}
	clean := 0
	for _, condition := range c.Conditions {
		if condition.Name == "" || names[condition.Name] {
			return fmt.Errorf("condition names must be nonempty and unique")
		}
		names[condition.Name] = true
		if condition.Kind == "clean" {
			clean++
		}
		if err := validateCondition(condition, c.Engine.SampleRate, minDuration); err != nil {
			return fmt.Errorf("condition %q: %w", condition.Name, err)
		}
	}
	if clean != 1 {
		return fmt.Errorf("exactly one clean condition is required")
	}
	return nil
}

func validateCondition(c Condition, rate int, minDuration float64) error {
	required := map[string][]string{
		"clean": {}, "noise": {"snr_db"}, "clipping": {"level"}, "lowpass": {"cutoff_hz"}, "echo": {"delay_ms", "decay"},
		"mp3": {"bitrate_kbps"}, "eq": {"frequency_hz", "gain_db", "q"}, "compression": {"ratio", "threshold_db"},
	}
	keys, ok := required[c.Kind]
	if !ok {
		return fmt.Errorf("unknown kind %q", c.Kind)
	}
	if len(c.Params) != len(keys) {
		return fmt.Errorf("expected parameters %v", keys)
	}
	for _, key := range keys {
		v, ok := c.Params[key]
		if !ok || !finite(v) {
			return fmt.Errorf("missing/nonfinite %s", key)
		}
	}
	p := c.Params
	switch c.Kind {
	case "noise":
		if p["snr_db"] < -100 || p["snr_db"] > 100 {
			return fmt.Errorf("SNR must be between -100 and 100 dB")
		}
	case "clipping":
		if p["level"] <= 0 || p["level"] > 1 {
			return fmt.Errorf("clip level must be in (0,1]")
		}
	case "lowpass":
		if p["cutoff_hz"] <= 0 || p["cutoff_hz"] >= float64(rate)/2 {
			return fmt.Errorf("cutoff must be below Nyquist")
		}
	case "echo":
		if p["delay_ms"] < 1000/float64(rate) || p["delay_ms"] >= minDuration*1000 || p["decay"] <= 0 || p["decay"] > 1 {
			return fmt.Errorf("echo must fit inside every query and decay must be in (0,1]")
		}
	case "mp3":
		if p["bitrate_kbps"] < 8 || p["bitrate_kbps"] > 320 || math.Trunc(p["bitrate_kbps"]) != p["bitrate_kbps"] {
			return fmt.Errorf("invalid MP3 bitrate")
		}
	case "eq":
		if p["frequency_hz"] <= 0 || p["frequency_hz"] >= float64(rate)/2 || p["q"] <= 0 || p["q"] > 1000 || math.Abs(p["gain_db"]) > 60 {
			return fmt.Errorf("invalid EQ parameters")
		}
	case "compression":
		if p["ratio"] < 1 || p["ratio"] > 20 || p["threshold_db"] < -60 || p["threshold_db"] > 0 {
			return fmt.Errorf("invalid compressor parameters")
		}
	}
	return nil
}
