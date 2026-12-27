package fingerprint

import (
	"context"
	"sort"
)

// FindPeaks uses the default configuration. Peaks in each frame are ordered by bin.
func FindPeaks(ctx context.Context, sg Spectrogram) [][]ConstellationPoint {
	if len(sg.Times) != len(sg.Mags) {
		return nil
	}
	if len(sg.Mags) > 0 {
		for _, row := range sg.Mags {
			if len(row) != len(sg.Mags[0]) {
				return nil
			}
		}
	}
	peaks := defaultEngine.findPeaks(ctx, sg)
	if ctx.Err() != nil {
		return nil
	}
	return peaks
}

func (e *Engine) findPeaks(ctx context.Context, sg Spectrogram) [][]ConstellationPoint {
	frames := len(sg.Mags)
	if frames == 0 {
		return nil
	}
	bins := len(sg.Mags[0])
	c := e.config
	peaks := make([][]ConstellationPoint, frames)
	e.parallel(ctx, frames, func(start, end int) {
		for t := start; t < end; t++ {
			if ctx.Err() != nil {
				return
			}
			var local []ConstellationPoint
			tMin := t - min(c.PeakNeighborhoodTime, t)
			tMax := t + min(c.PeakNeighborhoodTime, frames-1-t)
			for f, mag := range sg.Mags[t] {
				if f%256 == 0 && ctx.Err() != nil {
					return
				}
				if mag <= 0 {
					continue
				}
				fMin := f - min(c.PeakNeighborhoodFreq, f)
				fMax := f + min(c.PeakNeighborhoodFreq, bins-1-f)
				var average float64
				count := 0
				isMax := true
				for nt := tMin; nt <= tMax && isMax; nt++ {
					if ctx.Err() != nil {
						return
					}
					for nf := fMin; nf <= fMax; nf++ {
						neighbor := sg.Mags[nt][nf]
						count++
						average += (neighbor - average) / float64(count)
						if neighbor > mag {
							isMax = false
						}
					}
				}
				if isMax && mag > average*c.ThresholdFactor {
					local = append(local, ConstellationPoint{Timestamp: sg.Times[t], Frequency: float64(f) * sg.BinHz, Magnitude: mag, BinIndex: f})
				}
			}
			if len(local) > c.MaxPeaksPerFrame {
				sort.Slice(local, func(i, j int) bool {
					if local[i].Magnitude != local[j].Magnitude {
						return local[i].Magnitude > local[j].Magnitude
					}
					return local[i].BinIndex < local[j].BinIndex
				})
				local = local[:c.MaxPeaksPerFrame]
			}
			// Top-K selection sorts by magnitude. Restore frequency order for consumers.
			sort.Slice(local, func(i, j int) bool { return local[i].BinIndex < local[j].BinIndex })
			peaks[t] = local
		}
	})
	return peaks
}
