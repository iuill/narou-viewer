package terms

const (
	CategoryOrganization = "organization"
	CategoryPlace        = "place"
	CategoryItem         = "item"
	CategorySkill        = "skill"
	CategoryRace         = "race"
	CategoryEvent        = "event"
	CategoryOther        = "other"
)

type TextVersion struct {
	Text         string `json:"text"`
	EpisodeIndex string `json:"episodeIndex"`
}

type CategoryVersion struct {
	Category     string `json:"category"`
	EpisodeIndex string `json:"episodeIndex"`
}

type HistoryVersion struct {
	Text         string `json:"text"`
	EpisodeIndex string `json:"episodeIndex"`
}

type GeneratedTerm struct {
	Term               string            `json:"term"`
	ReadingHistory     []TextVersion     `json:"readingHistory"`
	CategoryHistory    []CategoryVersion `json:"categoryHistory"`
	DescriptionHistory []HistoryVersion  `json:"descriptionHistory"`
	DescriptionFacts   []HistoryVersion  `json:"descriptionFacts"`
}

type Term struct {
	Term        string  `json:"term"`
	Reading     *string `json:"reading"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
}

type TermsResponse struct {
	Status                    string  `json:"status"`
	NovelID                   string  `json:"novelId"`
	UpToEpisodeIndex          string  `json:"upToEpisodeIndex"`
	ProcessedUpToEpisodeIndex *string `json:"processedUpToEpisodeIndex"`
	Terms                     []Term  `json:"terms"`
}

func NormalizeCategory(category string) string {
	switch category {
	case CategoryOrganization, CategoryPlace, CategoryItem, CategorySkill, CategoryRace, CategoryEvent, CategoryOther:
		return category
	default:
		return CategoryOther
	}
}
