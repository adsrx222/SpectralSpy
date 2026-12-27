package evaluation

import (
	"math"
	"sort"
)

func fraction(n, d int) *float64 {
	if d == 0 {
		return nil
	}
	v := float64(n) / float64(d)
	return &v
}

// Summarize uses empirical nearest-rank quantiles. P95/P99 are omitted below
// 20/100 observations respectively; even larger counts do not imply independence.
func Summarize(values []float64) Latency {
	result := Latency{Count: len(values)}
	if len(values) == 0 {
		return result
	}
	ordered := append([]float64(nil), values...)
	sort.Float64s(ordered)
	for _, v := range ordered {
		result.Mean += v / float64(len(ordered))
	}
	quantile := func(p float64) float64 { return ordered[int(math.Ceil(p*float64(len(ordered))))-1] }
	result.P50 = quantile(0.5)
	if len(values) >= 20 {
		v := quantile(0.95)
		result.P95 = &v
	}
	if len(values) >= 100 {
		v := quantile(0.99)
		result.P99 = &v
	}
	return result
}

func performanceSummary(raw []Timing) []Performance {
	groups := map[float64][]Timing{}
	for _, observation := range raw {
		groups[observation.Duration] = append(groups[observation.Duration], observation)
	}
	durations := make([]float64, 0, len(groups))
	for d := range groups {
		durations = append(durations, d)
	}
	sort.Float64s(durations)
	var result []Performance
	for _, d := range durations {
		group := groups[d]
		row := Performance{Duration: d}
		times := make([]float64, 0, len(group))
		for _, o := range group {
			times = append(times, o.Seconds)
			row.MeanFingerprints += float64(o.Fingerprints) / float64(len(group))
			row.MeanDensity += float64(o.Fingerprints) / d / float64(len(group))
			row.MeanRealTimeFactor += o.Seconds / d / float64(len(group))
			row.MeanCandidateOccurrences += float64(o.CandidateOccurrences) / float64(len(group))
			row.MeanCandidateSongs += float64(o.CandidateSongs) / float64(len(group))
		}
		row.Latency = Summarize(times)
		result = append(result, row)
	}
	return result
}

func qualitySummary(raw []Trial, tolerance float64) []Quality {
	type key struct {
		condition string
		duration  float64
	}
	groups := map[key][]Trial{}
	for _, trial := range raw {
		k := key{trial.Condition, trial.Duration}
		groups[k] = append(groups[k], trial)
	}
	keys := make([]key, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].condition != keys[j].condition {
			return keys[i].condition < keys[j].condition
		}
		return keys[i].duration < keys[j].duration
	})
	var summaries []Quality
	for _, k := range keys {
		q := Quality{Condition: k.condition, Duration: k.duration}
		known, unknown := map[string]bool{}, map[string]bool{}
		var offsets []float64
		within := 0
		for _, trial := range groups[k] {
			if trial.Known {
				q.KnownQueries++
				known[trial.TrackID] = true
			} else {
				q.UnknownQueries++
				unknown[trial.TrackID] = true
			}
			switch trial.Outcome {
			case Correct:
				q.Correct++
			case Wrong:
				q.Wrong++
			case RejectedKnown:
				q.RejectedKnown++
			case FalseAccept:
				q.FalseAccepts++
			case RejectedUnknown:
				q.RejectedUnknown++
			}
			if trial.OffsetError != nil {
				offsets = append(offsets, *trial.OffsetError)
				if *trial.OffsetError <= tolerance {
					within++
				}
			}
		}
		q.KnownTracks = len(known)
		q.UnknownTracks = len(unknown)
		q.CorrectRate = fraction(q.Correct, q.KnownQueries)
		q.WrongRate = fraction(q.Wrong, q.KnownQueries)
		q.KnownRejectionRate = fraction(q.RejectedKnown, q.KnownQueries)
		q.FalseAcceptRate = fraction(q.FalseAccepts, q.UnknownQueries)
		if len(offsets) > 0 {
			stats := Summarize(offsets)
			q.OffsetErrors = &stats
			q.OffsetWithinTolerance = fraction(within, len(offsets))
		}
		summaries = append(summaries, q)
	}
	return summaries
}
