package extractionruntime

import (
	"narou-viewer/apps/viewer-api-go/internal/characters"
	core "narou-viewer/apps/viewer-api-go/internal/extraction"
)

type extractionChunk = core.Chunk
type extractionBatch = core.Batch
type extractionBatchBudget = core.BatchBudget
type extractionDelta = core.Delta
type extractionUnresolvedMention = core.UnresolvedMention
type extractionGenerationState = core.GenerationState

const (
	extractionDefaultMaxTokens        = 12000
	extractionMinimumCompletionTokens = 512
)

func extractionLimits() (int, int) {
	return core.Limits()
}

func extractExtractionEpisodeText(episode core.EpisodeInput) string {
	return core.ExtractEpisodeText(episode)
}

func createExtractionChunksFromText(episode core.EpisodeInput, text string, maxChunkChars int) []extractionChunk {
	return core.CreateChunksFromText(episode, text, maxChunkChars)
}

func createExtractionBatches(chunks []extractionChunk, maxBatchChars int) []extractionBatch {
	return core.CreateBatches(chunks, maxBatchChars)
}

func normalizeExtractionOpenRouterResponseForEpisodes(raw []byte, novelID string, fallbackEpisodeIndex string, allowedEpisodeIndexes []string) (extractionDelta, error) {
	return core.NormalizeOpenRouterResponseForEpisodes(raw, novelID, fallbackEpisodeIndex, allowedEpisodeIndexes)
}

func mergeGeneratedUnresolvedMentions(existing []characters.GeneratedUnresolvedMention, incoming []extractionUnresolvedMention) []characters.GeneratedUnresolvedMention {
	return core.MergeGeneratedUnresolvedMentions(existing, incoming)
}

func sortGeneratedCharacters(values []characters.GeneratedCharacter) {
	core.SortGeneratedCharacters(values)
}

func mergeGeneratedTextVersionLists(lists ...[]characters.GeneratedTextVersion) []characters.GeneratedTextVersion {
	return core.MergeGeneratedTextVersionLists(lists...)
}

func firstNonEmptySummaryString(values ...string) string {
	return core.FirstNonEmptyString(values...)
}
