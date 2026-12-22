package extraction

import (
	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

const (
	defaultExtractionMaxChunkChars = 4000
	defaultExtractionMaxBatchChars = 12000
)

type EpisodeInput struct {
	EpisodeIndex   string
	Title          string
	Chapter        *string
	Subchapter     *string
	HTML           string
	ReaderDocument library.ReaderDocument
}

type Chunk struct {
	EpisodeIndex string
	Title        string
	Chapter      *string
	Subchapter   *string
	ChunkIndex   int
	ChunkCount   int
	Text         string
}

type Batch struct {
	BatchIndex     int
	BatchCount     int
	EpisodeIndexes []string
	Chunks         []Chunk
	// TOCPositions holds the work's 1-based episode positions, shared read-only by all its batches.
	TOCPositions episodeorder.Order `json:"-"`
}

type BatchBudget struct {
	MaxTextChars  int
	MaxTextTokens int
}

type Delta struct {
	NewCharacters      []characters.GeneratedCharacter
	CharacterUpdates   []characters.GeneratedCharacter
	MergeProposals     []MergeProposal
	UnresolvedMentions []UnresolvedMention
	Terms              []terms.GeneratedTerm
}

type MergeProposal struct {
	SourceCharacterID     string  `json:"sourceCharacterId"`
	TargetCharacterID     string  `json:"targetCharacterId"`
	Confidence            float64 `json:"confidence"`
	Reason                string  `json:"reason"`
	EffectiveEpisodeIndex string  `json:"-"`
}

type UnresolvedMention struct {
	Mention      string `json:"mention"`
	EpisodeIndex string `json:"episodeIndex"`
	Reason       string `json:"reason"`
}

type GenerationState struct {
	UnresolvedMentions    []characters.GeneratedUnresolvedMention
	IssuedCharacterIDs    []string
	RetiredCharacterIDs   []characters.GeneratedRetiredCharacterID
	IdentityMergeEvents   []characters.GeneratedIdentityMergeEvent
	PersistenceCharacters []characters.GeneratedCharacter
	NextOrdinal           int
	Terms                 []terms.GeneratedTerm
}

const MergeAutoApplyConfidence = 0.75

func IsAutoApplicableMergeConfidence(confidence float64) bool {
	return confidence >= MergeAutoApplyConfidence && confidence <= 1
}
