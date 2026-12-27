package fingerprint

import (
	"context"
	"encoding/binary"
	"math"

	"github.com/zeebo/xxh3"
)

// HashPair preserves the original pair encoding: frequencies and time delta are
// encoded as float64 values. Timestamps are sample positions, not seconds.
func HashPair(anchor, tether ConstellationPoint) uint64 {
	var buf [24]byte
	binary.LittleEndian.PutUint64(buf[0:8], math.Float64bits(anchor.Frequency))
	binary.LittleEndian.PutUint64(buf[8:16], math.Float64bits(tether.Frequency))
	binary.LittleEndian.PutUint64(buf[16:24], math.Float64bits(tether.Timestamp-anchor.Timestamp))
	return xxh3.Hash(buf[:])
}

func GenerateHashEntries(ctx context.Context, peaks [][]ConstellationPoint) []Fingerprint {
	fps := defaultEngine.generateHashEntries(ctx, peaks)
	if ctx.Err() != nil {
		return nil
	}
	return fps
}

func (e *Engine) generateHashEntries(ctx context.Context, peaks [][]ConstellationPoint) []Fingerprint {
	if len(peaks) == 0 {
		return nil
	}
	c := e.config
	results := make([][]Fingerprint, len(peaks))
	e.parallel(ctx, len(peaks), func(start, end int) {
		for t := start; t < end; t++ {
			if ctx.Err() != nil {
				return
			}
			remaining := len(peaks) - 1 - t
			if c.TargetTimeStart > remaining {
				continue
			}
			tetherEnd := t + min(c.TargetTimeEnd, remaining)
			for _, anchor := range peaks[t] {
				if ctx.Err() != nil {
					return
				}
				count := 0
			tetherSearch:
				for nt := t + c.TargetTimeStart; nt <= tetherEnd; nt++ {
					if ctx.Err() != nil {
						return
					}
					for _, tether := range peaks[nt] {
						// Do not assume externally supplied peaks are sorted.
						if math.Abs(float64(tether.BinIndex)-float64(anchor.BinIndex)) > float64(c.TargetFreqBins) {
							continue
						}
						results[t] = append(results[t], Fingerprint{Hash: HashPair(anchor, tether), AnchorTime: anchor.Timestamp})
						count++
						if count >= c.MaxFanOut {
							break tetherSearch
						}
					}
				}
			}
		}
	})
	total := 0
	for _, row := range results {
		total += len(row)
	}
	fps := make([]Fingerprint, 0, total)
	for _, row := range results {
		fps = append(fps, row...)
	}
	return fps
}
