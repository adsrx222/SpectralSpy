package evaluation

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"math/rand"
)

func querySeed(seed int64, id string) int64 {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d:%s", seed, id)))
	return int64(binary.LittleEndian.Uint64(sum[:8]))
}

func transform(ctx context.Context, samples []float64, rate int, c Condition, seed int64, external Transform) ([]float64, error) {
	out := append([]float64(nil), samples...)
	switch c.Kind {
	case "clean":
		return out, nil
	case "noise":
		var power float64
		for _, s := range samples {
			power += s * s
		}
		power /= float64(len(samples))
		amplitude := math.Sqrt(power / math.Pow(10, c.Params["snr_db"]/10))
		rng := rand.New(rand.NewSource(seed))
		for i := range out {
			out[i] += rng.NormFloat64() * amplitude
		}
	case "clipping":
		level := c.Params["level"]
		for i, s := range out {
			out[i] = math.Max(-level, math.Min(level, s))
		}
	case "lowpass":
		alpha := 1 - math.Exp(-2*math.Pi*c.Params["cutoff_hz"]/float64(rate))
		state := 0.0
		for i, s := range samples {
			state += alpha * (s - state)
			out[i] = state
		}
	case "echo":
		delay := int(math.Round(c.Params["delay_ms"] * float64(rate) / 1000))
		for i := delay; i < len(out); i++ {
			out[i] += c.Params["decay"] * samples[i-delay]
		}
	default:
		if external == nil {
			return nil, fmt.Errorf("condition %q requires an external transformer", c.Name)
		}
		return external(ctx, out, rate, c)
	}
	return out, nil
}
