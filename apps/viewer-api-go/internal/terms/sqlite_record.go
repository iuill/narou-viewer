package terms

// These types define the SQLite row format independently of the format used by
// extraction checkpoints and model output.
type sqliteMetadata struct {
	ProcessedUpToEpisodeIndex string `json:"processed_up_to_episode_index"`
}

type sqliteTerm struct {
	Term               string                  `json:"term"`
	ReadingHistory     []sqliteTextVersion     `json:"reading_history"`
	CategoryHistory    []sqliteCategoryVersion `json:"category_history"`
	DescriptionHistory []sqliteTextVersion     `json:"description_history"`
	DescriptionFacts   []sqliteTextVersion     `json:"description_facts"`
}

type sqliteTextVersion struct {
	Text         string `json:"text"`
	EpisodeIndex string `json:"episode_index"`
}

type sqliteCategoryVersion struct {
	Category     string `json:"category"`
	EpisodeIndex string `json:"episode_index"`
}

func newSQLiteTerm(value GeneratedTerm) sqliteTerm {
	return sqliteTerm{
		Term:               value.Term,
		ReadingHistory:     mapSQLiteValues(value.ReadingHistory, func(v TextVersion) sqliteTextVersion { return sqliteTextVersion(v) }),
		CategoryHistory:    mapSQLiteValues(value.CategoryHistory, func(v CategoryVersion) sqliteCategoryVersion { return sqliteCategoryVersion(v) }),
		DescriptionHistory: mapSQLiteValues(value.DescriptionHistory, func(v HistoryVersion) sqliteTextVersion { return sqliteTextVersion(v) }),
		DescriptionFacts:   mapSQLiteValues(value.DescriptionFacts, func(v HistoryVersion) sqliteTextVersion { return sqliteTextVersion(v) }),
	}
}

func (value sqliteTerm) generated() GeneratedTerm {
	return GeneratedTerm{
		Term:               value.Term,
		ReadingHistory:     mapSQLiteValues(value.ReadingHistory, func(v sqliteTextVersion) TextVersion { return TextVersion(v) }),
		CategoryHistory:    mapSQLiteValues(value.CategoryHistory, func(v sqliteCategoryVersion) CategoryVersion { return CategoryVersion(v) }),
		DescriptionHistory: mapSQLiteValues(value.DescriptionHistory, func(v sqliteTextVersion) HistoryVersion { return HistoryVersion(v) }),
		DescriptionFacts:   mapSQLiteValues(value.DescriptionFacts, func(v sqliteTextVersion) HistoryVersion { return HistoryVersion(v) }),
	}
}

func mapSQLiteValues[A, B any](values []A, convert func(A) B) []B {
	if values == nil {
		return nil
	}
	result := make([]B, len(values))
	for i, v := range values {
		result[i] = convert(v)
	}
	return result
}
