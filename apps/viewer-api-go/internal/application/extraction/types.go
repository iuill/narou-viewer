package extraction

import (
	"context"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	core "narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/extraction/checkpointstore"
	"narou-viewer/apps/viewer-api-go/internal/store"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

type RequestOptions struct {
	ProfileID          *string
	Transient          *store.AIGenerationTransientConfig
	ResolvedConfig     *store.ResolvedAIGenerationConfig
	GenerationMode     string
	GenerationStrategy string
	ProfileResolution  bool
	PreviewOnly        bool
	BatchProgressSink  func(BatchProgress)
	SummaryInputs      *Inputs
}

type BatchProgress struct {
	Stage                   string
	StageProgress           *core.StageProgress
	TargetEpisodeNumber     int
	Phase                   string
	Batch                   core.Batch
	WorkerIndex             int
	CompletedBatchCount     int
	ElapsedMs               int64
	GeneratedCharacterCount int
	MergedCharacterCount    int
	GeneratedTermCount      int
	MergedTermCount         int
}

// ReportStage reports a job operation without changing its batch counters.
func ReportStage(sink func(BatchProgress), stage string) {
	if sink != nil {
		sink(BatchProgress{Stage: stage})
	}
}

type Inputs struct {
	Episodes     []characters.HeuristicEpisode
	Batches      []core.Batch
	TOCPositions episodeorder.Order
}

// WithBatches replaces the batches while preserving the work's shared TOC positions.
func (inputs Inputs) WithBatches(batches []core.Batch) Inputs {
	for index := range batches {
		batches[index].TOCPositions = inputs.TOCPositions
	}
	inputs.Batches = batches
	return inputs
}

type BatchResult struct {
	Delta      core.Delta
	Usage      ai.UsageRequest
	RetryUsage []ai.UsageRequest
}

func (r BatchResult) AppendUsage(requests []ai.UsageRequest) []ai.UsageRequest {
	if r.Usage.Kind != "" {
		requests = append(requests, r.Usage)
	}
	return append(requests, r.RetryUsage...)
}

type ParallelCheckpointSession struct {
	Results         []checkpointstore.ParallelBatchResult
	OnBatchComplete func(checkpointstore.ParallelBatchResult) error
	OnIncompatible  func(string) error
}

type PromptPreview struct {
	SystemPrompt string               `json:"systemPrompt"`
	Batches      []PromptPreviewBatch `json:"batches"`
}

type PromptPreviewBatch struct {
	BatchIndex     int                  `json:"batchIndex"`
	BatchCount     int                  `json:"batchCount"`
	EpisodeIndexes []string             `json:"episodeIndexes"`
	ChunkCount     int                  `json:"chunkCount"`
	Chunks         []PromptPreviewChunk `json:"chunks"`
}

type PromptPreviewChunk struct {
	EpisodeIndex string  `json:"episodeIndex"`
	Title        string  `json:"title"`
	Chapter      *string `json:"chapter"`
	Subchapter   *string `json:"subchapter"`
	ChunkIndex   int     `json:"chunkIndex"`
	ChunkCount   int     `json:"chunkCount"`
	Text         string  `json:"text"`
}

type PreparedPreview struct {
	Inputs  Inputs
	Preview PromptPreview
}

type Result struct {
	NovelID                   string                         `json:"novelId"`
	NovelTitle                string                         `json:"novelTitle"`
	UpToEpisodeIndex          string                         `json:"upToEpisodeIndex"`
	ProcessedUpToEpisodeIndex *string                        `json:"processedUpToEpisodeIndex"`
	ProfileID                 *string                        `json:"profileId"`
	ProfileLabel              *string                        `json:"profileLabel"`
	GenerationMode            string                         `json:"generationMode"`
	GenerationStrategy        string                         `json:"generationStrategy"`
	ModelID                   *string                        `json:"modelId"`
	Reasoning                 *ai.OpenRouterReasoningRequest `json:"reasoning,omitempty"`
	Characters                []characters.Character         `json:"characters"`
	Terms                     []terms.Term                   `json:"terms"`
}

type FinalCounts struct {
	CharacterCount int
	TermCount      int
}

type SettingsProvider interface {
	GetAIGenerationSettings() (ai.SettingsResponse, error)
}

type Generator interface {
	LockTarget(novelID string, upToEpisodeIndex string) func()
	GenerateAndSave(ctx context.Context, novelID string, upToEpisodeIndex string, resolvedOverride *store.ResolvedAIGenerationConfig, strategy string, progressSink func(BatchProgress)) (FinalCounts, error)
	GeneratePreview(ctx context.Context, novelID string, upToEpisodeIndex string, resolvedOverride *store.ResolvedAIGenerationConfig, strategy string, progressSink func(BatchProgress), episodeIndexes []string, preloaded *Inputs) (Result, error)
}

// ReprocessPlan separates the trusted prefix from the part to replace.
type ReprocessPlan struct {
	From        string
	Through     string
	RemovedTail string
	SavedOrder  episodeorder.Order
}

type WorkflowPorts interface {
	LockTarget(novelID string, upToEpisodeIndex string) func()
	GetAIGenerationSettings() (ai.SettingsResponse, error)
	ResolveActiveAIGenerationConfig() (*store.ResolvedAIGenerationConfig, error)
	NovelTitle(ctx context.Context, novelID string) *string
	RecordUsage(run ai.UsageRun) error
	Limits() (int, int)
	LoadInputs(ctx context.Context, novelID string, upToEpisodeIndex string, maxChunkChars int, maxBatchChars int, afterEpisodeIndex string, progressSink func(BatchProgress)) (Inputs, error)
	EpisodeOrder(ctx context.Context, novelID string) (episodeorder.Order, error)
	LoadGenerationSeed(novelID string, upToEpisodeIndex string) ([]characters.GeneratedCharacter, []characters.GeneratedIdentityMergeEvent, *string, bool, error)
	LoadGeneratedCharactersBeforeEpisode(novelID string, episodeIndex string, order episodeorder.Order) ([]characters.GeneratedCharacter, []characters.GeneratedIdentityMergeEvent, *string, bool, error)
	LoadGeneratedTermsAtOrBefore(novelID string, committedFrontier string, order episodeorder.Order) ([]terms.GeneratedTerm, *string, bool, error)
	LoadGeneratedTermsBeforeEpisode(novelID string, episodeIndex string, order episodeorder.Order) ([]terms.GeneratedTerm, *string, bool, error)
	PlanReprocess(ctx context.Context, novelID string, processedEpisodeIndex *string, requestedUpToEpisodeIndex string, order episodeorder.Order) (ReprocessPlan, error)
	LoadPendingUnresolved(novelID string, reprocessFromEpisodeIndex string, order episodeorder.Order) ([]characters.GeneratedUnresolvedMention, error)
	RebatchInputs(ctx context.Context, inputs Inputs, config *store.ResolvedAIGenerationConfig, fallbackMaxBatchChars int, progressSink func(BatchProgress)) Inputs
	LoadIDAllocator(novelID string, seed []characters.GeneratedCharacter) (*characters.GeneratedCharacterIDAllocator, error)
	PlanRuntimeBatch(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, knownCharacters []characters.GeneratedCharacter, knownTerms []terms.GeneratedTerm, template core.Batch, chunks []core.Chunk, unresolvedMentions []characters.GeneratedUnresolvedMention, identityMergeEvents []characters.GeneratedIdentityMergeEvent) (core.Batch, []core.Chunk, error)
	GenerateBatch(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, knownCharacters []characters.GeneratedCharacter, knownTerms []terms.GeneratedTerm, batch core.Batch, unresolvedMentions []characters.GeneratedUnresolvedMention) (BatchResult, error)
	GenerateParallelIdentity(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, seed []characters.GeneratedCharacter, seedIdentityMergeEvents []characters.GeneratedIdentityMergeEvent, seedTerms []terms.GeneratedTerm, batches []core.Batch, progressSink func(BatchProgress), pendingUnresolved []characters.GeneratedUnresolvedMention, checkpoint *ParallelCheckpointSession) ([]characters.GeneratedCharacter, core.GenerationState, []ai.UsageRequest, error)
	GenerateDiscoveryParallelCorrection(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, seed []characters.GeneratedCharacter, seedIdentityMergeEvents []characters.GeneratedIdentityMergeEvent, seedTerms []terms.GeneratedTerm, batches []core.Batch, progressSink func(BatchProgress), pendingUnresolved []characters.GeneratedUnresolvedMention) ([]characters.GeneratedCharacter, core.GenerationState, []ai.UsageRequest, error)
	LoadCheckpoint(novelID string, upToEpisodeIndex string) (checkpointstore.Checkpoint, error)
	QuarantineCheckpoint(novelID string, upToEpisodeIndex string, reason string, cause error) error
	SaveCheckpoint(novelID string, upToEpisodeIndex string, checkpoint checkpointstore.Checkpoint) error
	SaveParallelCheckpointBatch(novelID, upToEpisodeIndex, fingerprint string, result checkpointstore.ParallelBatchResult) error
	DeleteCheckpoint(novelID string, upToEpisodeIndex string) error
	CommitGenerated(novelID, boundary string, result CommitResult) error
	CommitRemovedTail(novelID, boundary, cutoff string, order episodeorder.Order) error
	CommitHeuristic(novelID, boundary string, inputs Inputs) error
	BuildGeneratedPreview(novelID string, upToEpisodeIndex string, generated []characters.GeneratedCharacter, episodes []characters.HeuristicEpisode, episodeIndexes []string, options characters.SaveGeneratedSummaryOptions) (characters.SummaryResponse, error)
	BuildHeuristicPreview(novelID string, upToEpisodeIndex string, episodes []characters.HeuristicEpisode, episodeIndexes []string) (characters.SummaryResponse, error)
	LoadRequiredPreview(novelID string, upToEpisodeIndex string, episodeIndexes []string) (characters.SummaryResponse, error)
	CheckpointExists(novelID string, upToEpisodeIndex string) bool
}

type CommitResult struct {
	Characters       []characters.GeneratedCharacter
	Terms            []terms.GeneratedTerm
	Episodes         []characters.HeuristicEpisode
	Options          characters.SaveGeneratedSummaryOptions
	ReplaceTermsFrom string
}
