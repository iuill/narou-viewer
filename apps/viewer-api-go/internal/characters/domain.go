package characters

import "narou-viewer/apps/viewer-api-go/internal/episodeorder"

type profilesDocument struct {
	profilesHeader
	Characters []characterProfile
}

type profilesHeader struct {
	SchemaVersion             int                  `json:"schema_version"`
	NovelID                   string               `json:"novel_id"`
	ProcessedUpToEpisodeIndex *string              `json:"processed_up_to_episode_index"`
	IdentityMergeEvents       []identityMergeEvent `json:"identity_merge_events,omitempty"`
}

type characterEventsDocument struct {
	characterEventsHeader
	Characters []characterEventRecord
}

type characterEventsHeader struct {
	SchemaVersion             int                  `json:"schema_version"`
	NovelID                   string               `json:"novel_id"`
	ProcessedUpToEpisodeIndex *string              `json:"processed_up_to_episode_index"`
	NextCharacterOrdinal      int                  `json:"next_character_ordinal"`
	RetiredCharacterIDs       []retiredCharacterID `json:"retired_character_ids,omitempty"`
	IdentityMergeEvents       []identityMergeEvent `json:"identity_merge_events,omitempty"`
	UnresolvedMentions        []unresolvedMention  `json:"unresolved_mentions,omitempty"`
	EpisodeEtags              []episodeEtag        `json:"episode_etags,omitempty"`
}

type retiredCharacterID struct {
	CharacterID string `json:"character_id"`
	MergedInto  string `json:"merged_into,omitempty"`
}

type identityMergeEvent struct {
	SourceCharacterID     string `json:"source_character_id"`
	TargetCharacterID     string `json:"target_character_id"`
	EffectiveEpisodeIndex string `json:"effective_episode_index"`
}

type unresolvedMention struct {
	Mention      string   `json:"mention"`
	EpisodeIndex string   `json:"episode_index"`
	Reason       string   `json:"reason,omitempty"`
	CandidateIDs []string `json:"candidate_ids,omitempty"`
}

type episodeEtag struct {
	EpisodeIndex string `json:"episode_index"`
	ContentEtag  string `json:"content_etag"`
}

type characterEventRecord struct {
	CharacterID                 string             `json:"character_id"`
	CanonicalName               textVersion        `json:"canonical_name"`
	PreferredNames              []textVersion      `json:"preferred_names,omitempty"`
	FullName                    *textVersion       `json:"full_name"`
	FullNameHistory             []textVersion      `json:"full_name_history,omitempty"`
	Gender                      *textVersion       `json:"gender"`
	GenderHistory               []textVersion      `json:"gender_history,omitempty"`
	FirstAppearanceEpisodeIndex string             `json:"first_appearance_episode_index"`
	Aliases                     []textVersion      `json:"aliases"`
	Facts                       []characterFact    `json:"facts"`
	Mentions                    []characterMention `json:"mentions"`
}

type characterFact struct {
	Kind         string `json:"kind"`
	Text         string `json:"text"`
	EpisodeIndex string `json:"episode_index"`
}

type characterMention struct {
	Text         string `json:"text"`
	EpisodeIndex string `json:"episode_index"`
	Count        int    `json:"count,omitempty"`
}

type characterProfile struct {
	CharacterID                 string                `json:"character_id"`
	CanonicalName               textVersion           `json:"canonical_name"`
	PreferredNames              []textVersion         `json:"preferred_names,omitempty"`
	FullName                    *textVersion          `json:"full_name"`
	FullNameHistory             []textVersion         `json:"full_name_history,omitempty"`
	Gender                      *textVersion          `json:"gender"`
	GenderHistory               []textVersion         `json:"gender_history,omitempty"`
	FirstAppearanceEpisodeIndex string                `json:"first_appearance_episode_index"`
	Aliases                     []textVersion         `json:"aliases"`
	AppearanceHistory           []historyVersion      `json:"appearance_history"`
	PersonalityHistory          []historyVersion      `json:"personality_history"`
	SummaryHistory              []historyVersion      `json:"summary_history"`
	ImportanceMetrics           *importanceMetricsDoc `json:"importance_metrics"`
}

type textVersion struct {
	Text         string `json:"text"`
	EpisodeIndex string `json:"episode_index"`
}

type historyVersion struct {
	Text         string `json:"text"`
	EpisodeIndex string `json:"episode_index"`
}

type importanceMetricsDoc struct {
	EpisodeMentions []episodeMentionDoc `json:"episode_mentions"`
}

type episodeMentionDoc struct {
	EpisodeIndex string `json:"episode_index"`
	Count        int    `json:"count"`
}

type HeuristicEpisode struct {
	EpisodeIndex string
	Text         string
	ContentEtag  string
}

type GeneratedCharacter struct {
	CharacterID                 string
	CanonicalName               string
	CanonicalEpisodeIndex       string
	NameHistory                 []GeneratedTextVersion
	FullName                    *string
	FullNameEpisodeIndex        string
	FullNameHistory             []GeneratedTextVersion
	Gender                      *string
	GenderEpisodeIndex          string
	GenderHistory               []GeneratedTextVersion
	FirstAppearanceEpisodeIndex string
	Aliases                     []GeneratedTextVersion
	AppearanceHistory           []GeneratedHistoryVersion
	PersonalityHistory          []GeneratedHistoryVersion
	SummaryHistory              []GeneratedHistoryVersion
	Appearance                  *string
	Personality                 *string
	Summary                     *string
}

type GeneratedUnresolvedMention struct {
	Mention      string
	EpisodeIndex string
	Reason       string
	CandidateIDs []string
}

type GeneratedRetiredCharacterID struct {
	CharacterID string
	MergedInto  string
}

type GeneratedIdentityMergeEvent struct {
	SourceCharacterID     string
	TargetCharacterID     string
	EffectiveEpisodeIndex string
}

type GeneratedEpisodeDigest struct {
	EpisodeIndex string
	ContentEtag  string
}

type SaveGeneratedSummaryOptions struct {
	TOCPositions            episodeorder.Order
	ReplaceFromEpisodeIndex string
	UnresolvedMentions      []GeneratedUnresolvedMention
	SetUnresolvedMentions   bool
	IssuedCharacterIDs      []string
	RetiredCharacterIDs     []GeneratedRetiredCharacterID
	IdentityMergeEvents     []GeneratedIdentityMergeEvent
	NextCharacterOrdinal    int
}

type GeneratedCharacterIDAllocator struct {
	novelID     string
	nextOrdinal int
	usedIDs     map[string]bool
	issuedIDs   map[string]bool
	retiredIDs  map[string]string
}

type GeneratedTextVersion struct {
	Text         string `json:"text"`
	EpisodeIndex string `json:"episodeIndex"`
}

type GeneratedHistoryVersion struct {
	EpisodeIndex string `json:"episodeIndex"`
	Text         string `json:"text"`
}
