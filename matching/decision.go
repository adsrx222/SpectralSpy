package matching

func (m *Matcher) decide(result *Result) {
	result.Decision = NoMatch
	if result.Best.SongID == "" || result.Best.AlignedMatches < m.config.MinAlignedMatches || result.Best.Score < m.config.MinScore {
		return
	}
	if result.RunnerUp.SongID != "" && result.Confidence < m.config.MinConfidence {
		result.Decision = Ambiguous
		return
	}
	result.Decision = Matched
}
