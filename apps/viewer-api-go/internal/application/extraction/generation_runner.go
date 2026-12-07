package extraction

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"sort"
	"sync"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	core "narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/extraction/checkpointstore"
	"narou-viewer/apps/viewer-api-go/internal/state/schemaguard"
	"narou-viewer/apps/viewer-api-go/internal/store"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

const (
	extractionContractVersion = 2
	CheckpointSchemaVersion   = checkpointstore.SchemaVersion
)

type generationRunner struct {
	ports WorkflowPorts
}

func (r generationRunner) GenerateParallelIdentityWithCheckpoint(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, seed []characters.GeneratedCharacter, seedIdentityMergeEvents []characters.GeneratedIdentityMergeEvent, seedTerms []terms.GeneratedTerm, batches []core.Batch, progressSink func(BatchProgress), initialUnresolved []characters.GeneratedUnresolvedMention) ([]characters.GeneratedCharacter, core.GenerationState, []ai.UsageRequest, error) {
	ReportStage(progressSink, "loadingCheckpoint")
	allocator, err := r.ports.LoadIDAllocator(novelID, seed)
	if err != nil {
		return nil, core.GenerationState{}, nil, err
	}
	fingerprintInputs := includeCheckpointTOCPrefix(CheckpointGenerationInputs(seed, seedTerms, batches, initialUnresolved, allocator), batches, upToEpisodeIndex)
	fingerprintInputs["strategy"] = GenerationStrategyParallelIdentity
	fingerprint := CheckpointFingerprint(config, fingerprintInputs)
	checkpoint, err := r.loadCheckpointForGeneration(novelID, upToEpisodeIndex, fingerprint)
	if err != nil {
		return nil, core.GenerationState{}, nil, err
	}
	if checkpoint.ParallelStrategy != "" && checkpoint.ParallelStrategy != GenerationStrategyParallelIdentity {
		quarantineErr := r.ports.QuarantineCheckpoint(novelID, upToEpisodeIndex, "parallel strategy mismatch", nil)
		if quarantineErr == nil {
			quarantineErr = errors.New("parallel checkpoint is incompatible: parallel strategy mismatch")
		}
		return nil, core.GenerationState{}, nil, quarantineErr
	}
	var saveMu sync.Mutex
	session := &ParallelCheckpointSession{
		Results: append([]checkpointstore.ParallelBatchResult{}, checkpoint.ParallelBatchResults...),
		OnIncompatible: func(reason string) error {
			return r.ports.QuarantineCheckpoint(novelID, upToEpisodeIndex, reason, nil)
		},
		OnBatchComplete: func(result checkpointstore.ParallelBatchResult) error {
			saveMu.Lock()
			defer saveMu.Unlock()
			for _, existing := range checkpoint.ParallelBatchResults {
				if existing.Stage == result.Stage && existing.BatchIndex == result.BatchIndex {
					return nil
				}
			}
			checkpoint.ParallelStrategy = GenerationStrategyParallelIdentity
			checkpoint.ParallelBatchResults = append(checkpoint.ParallelBatchResults, result)
			sort.Slice(checkpoint.ParallelBatchResults, func(i, j int) bool {
				if checkpoint.ParallelBatchResults[i].Stage != checkpoint.ParallelBatchResults[j].Stage {
					return checkpoint.ParallelBatchResults[i].Stage < checkpoint.ParallelBatchResults[j].Stage
				}
				return checkpoint.ParallelBatchResults[i].BatchIndex < checkpoint.ParallelBatchResults[j].BatchIndex
			})
			checkpoint.GenerationFingerprint = fingerprint
			checkpoint.UpdatedAt = ai.NowISO()
			return r.ports.SaveCheckpoint(novelID, upToEpisodeIndex, checkpoint)
		},
	}
	return r.ports.GenerateParallelIdentity(ctx, config, novelID, upToEpisodeIndex, seed, seedIdentityMergeEvents, seedTerms, batches, progressSink, initialUnresolved, session)
}

func (r generationRunner) GenerateWithCheckpoint(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, seed []characters.GeneratedCharacter, seedIdentityMergeEvents []characters.GeneratedIdentityMergeEvent, seedTerms []terms.GeneratedTerm, batches []core.Batch, progressSink func(BatchProgress), initialUnresolved []characters.GeneratedUnresolvedMention) ([]characters.GeneratedCharacter, core.GenerationState, []ai.UsageRequest, error) {
	ReportStage(progressSink, "loadingCheckpoint")
	allocator, err := r.ports.LoadIDAllocator(novelID, seed)
	if err != nil {
		return nil, core.GenerationState{}, nil, err
	}
	checkpointFingerprint := CheckpointFingerprint(config, includeCheckpointTOCPrefix(CheckpointGenerationInputs(seed, seedTerms, batches, initialUnresolved, allocator), batches, upToEpisodeIndex))
	checkpoint, err := r.loadCheckpointForGeneration(novelID, upToEpisodeIndex, checkpointFingerprint)
	if err != nil {
		return nil, core.GenerationState{}, nil, err
	}
	processedBatches := map[int]bool{}
	for _, batchIndex := range checkpoint.ProcessedBatchIndexes {
		processedBatches[batchIndex] = true
	}
	hasCheckpointSnapshot := CheckpointHasSnapshot(checkpoint)
	rawGenerated := append([]characters.GeneratedCharacter{}, seed...)
	identityMergeEvents := core.NormalizeGeneratedIdentityMergeEvents(seedIdentityMergeEvents)
	generated := core.ApplyIdentityMergeEvents(rawGenerated, identityMergeEvents, upToEpisodeIndex, batchTOCOrder(batches))
	generatedTerms := append([]terms.GeneratedTerm{}, seedTerms...)
	if hasCheckpointSnapshot {
		rawGenerated = append([]characters.GeneratedCharacter{}, checkpoint.Characters...)
		identityMergeEvents = append([]characters.GeneratedIdentityMergeEvent{}, checkpoint.IdentityMergeEvents...)
		generated = core.ApplyIdentityMergeEvents(rawGenerated, identityMergeEvents, upToEpisodeIndex, batchTOCOrder(batches))
		generatedTerms = append([]terms.GeneratedTerm{}, checkpoint.Terms...)
	}
	if hasCheckpointSnapshot {
		allocator.ApplyState(checkpoint.NextCharacterOrdinal, checkpoint.IssuedCharacterIDs, checkpoint.RetiredCharacterIDs)
	}
	pendingUnresolved := append([]characters.GeneratedUnresolvedMention{}, initialUnresolved...)
	if hasCheckpointSnapshot {
		pendingUnresolved = append([]characters.GeneratedUnresolvedMention{}, checkpoint.PendingUnresolvedMentions...)
	}
	usageRequests := []ai.UsageRequest{}
	for _, batch := range batches {
		if processedBatches[batch.BatchIndex] || (len(checkpoint.ProcessedBatchIndexes) == 0 && allEpisodeIndexesProcessed(batch.EpisodeIndexes, checkpoint.ProcessedEpisodeIndexes)) {
			continue
		}
		remainingChunks := append([]core.Chunk{}, batch.Chunks...)
		logicalBatchStartedAt := time.Now()
		batchGeneratedCharacters := 0
		batchGeneratedTerms := 0
		for len(remainingChunks) > 0 {
			ReportStage(progressSink, "planningBatches")
			runtimeBatch, nextRemaining, err := r.ports.PlanRuntimeBatch(ctx, config, novelID, upToEpisodeIndex, generated, generatedTerms, batch, remainingChunks, pendingUnresolved, identityMergeEvents)
			if err != nil {
				return nil, generationStateFromAllocator(pendingUnresolved, allocator), usageRequests, err
			}
			if progressSink != nil {
				progressSink(BatchProgress{Phase: "start", Batch: runtimeBatch})
			}
			promptUnresolved := core.ApplyIdentityMergeEventsToUnresolvedMentions(pendingUnresolved, identityMergeEvents, runtimeBatchBoundary(runtimeBatch), runtimeBatch.TOCPositions)
			result, err := r.ports.GenerateBatch(ctx, config, novelID, upToEpisodeIndex, generated, generatedTerms, runtimeBatch, promptUnresolved)
			if result.Usage.Kind != "" {
				usageRequests = append(usageRequests, result.Usage)
			}
			if err != nil {
				return nil, generationStateFromAllocator(pendingUnresolved, allocator), usageRequests, err
			}
			ReportStage(progressSink, "applyingBatch")
			var changed int
			rawGenerated, changed = core.ApplyDeltaWithoutMergeProposals(novelID, rawGenerated, result.Delta, allocator, runtimeBatch.TOCPositions)
			identityMergeEvents = core.NormalizeGeneratedIdentityMergeEvents(append(identityMergeEvents, core.IdentityMergeEventsFromProposals(result.Delta.MergeProposals, runtimeBatchBoundary(runtimeBatch), rawGenerated)...))
			generated = core.ApplyIdentityMergeEvents(rawGenerated, identityMergeEvents, upToEpisodeIndex, batchTOCOrder(batches))
			generatedTerms = core.FilterAndMergeTermDeltas(generatedTerms, result.Delta.Terms, generated)
			pendingUnresolved = core.FilterResolvedGeneratedUnresolvedMentionsWithIdentityEvents(core.MergeGeneratedUnresolvedMentions(pendingUnresolved, result.Delta.UnresolvedMentions), identityMergeEvents, upToEpisodeIndex, generated, batchTOCOrder(batches))
			remainingChunks = nextRemaining
			batchGeneratedCharacters += changed
			batchGeneratedTerms += len(result.Delta.Terms)
		}
		elapsedMs := time.Since(logicalBatchStartedAt).Milliseconds()
		ReportStage(progressSink, "savingCheckpoint")
		checkpoint.ProcessedEpisodeIndexes = mergeStringSets(checkpoint.ProcessedEpisodeIndexes, batch.EpisodeIndexes)
		checkpoint.ProcessedBatchIndexes = appendUniqueInt(checkpoint.ProcessedBatchIndexes, batch.BatchIndex)
		checkpoint.Characters = rawGenerated
		checkpoint.Terms = generatedTerms
		checkpoint.PendingUnresolvedMentions = pendingUnresolved
		checkpoint.IssuedCharacterIDs = allocator.IssuedCharacterIDs()
		checkpoint.RetiredCharacterIDs = allocator.RetiredCharacterIDs()
		checkpoint.IdentityMergeEvents = identityMergeEvents
		checkpoint.NextCharacterOrdinal = allocator.NextCharacterOrdinal()
		checkpoint.SchemaVersion = CheckpointSchemaVersion
		checkpoint.NovelID = novelID
		checkpoint.UpToEpisodeIndex = upToEpisodeIndex
		checkpoint.GenerationFingerprint = checkpointFingerprint
		checkpoint.UpdatedAt = ai.NowISO()
		if err := r.ports.SaveCheckpoint(novelID, upToEpisodeIndex, checkpoint); err != nil {
			return nil, generationStateFromAllocator(pendingUnresolved, allocator), usageRequests, err
		}
		if progressSink != nil {
			progressSink(BatchProgress{
				Phase:                   "complete",
				Batch:                   batch,
				ElapsedMs:               elapsedMs,
				GeneratedCharacterCount: batchGeneratedCharacters,
				MergedCharacterCount:    len(generated),
				GeneratedTermCount:      batchGeneratedTerms,
				MergedTermCount:         len(generatedTerms),
			})
		}
	}
	state := generationStateFromAllocator(pendingUnresolved, allocator)
	state.Terms = generatedTerms
	state.IdentityMergeEvents = identityMergeEvents
	state.PersistenceCharacters = rawGenerated
	return generated, state, usageRequests, nil
}

func (r generationRunner) GeneratePreview(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, seed []characters.GeneratedCharacter, seedIdentityMergeEvents []characters.GeneratedIdentityMergeEvent, seedTerms []terms.GeneratedTerm, batches []core.Batch, progressSink func(BatchProgress), initialUnresolved []characters.GeneratedUnresolvedMention) ([]characters.GeneratedCharacter, core.GenerationState, []ai.UsageRequest, error) {
	rawGenerated := append([]characters.GeneratedCharacter{}, seed...)
	identityMergeEvents := core.NormalizeGeneratedIdentityMergeEvents(seedIdentityMergeEvents)
	generated := core.ApplyIdentityMergeEvents(rawGenerated, identityMergeEvents, upToEpisodeIndex, batchTOCOrder(batches))
	generatedTerms := append([]terms.GeneratedTerm{}, seedTerms...)
	allocator, err := r.ports.LoadIDAllocator(novelID, generated)
	if err != nil {
		return nil, core.GenerationState{}, nil, err
	}
	pendingUnresolved := append([]characters.GeneratedUnresolvedMention{}, initialUnresolved...)
	usageRequests := []ai.UsageRequest{}
	for _, batch := range batches {
		remainingChunks := append([]core.Chunk{}, batch.Chunks...)
		logicalBatchStartedAt := time.Now()
		batchGeneratedCharacters := 0
		batchGeneratedTerms := 0
		for len(remainingChunks) > 0 {
			runtimeBatch, nextRemaining, err := r.ports.PlanRuntimeBatch(ctx, config, novelID, upToEpisodeIndex, generated, generatedTerms, batch, remainingChunks, pendingUnresolved, identityMergeEvents)
			if err != nil {
				return nil, generationStateFromAllocator(pendingUnresolved, allocator), usageRequests, err
			}
			if progressSink != nil {
				progressSink(BatchProgress{Phase: "start", Batch: runtimeBatch})
			}
			promptUnresolved := core.ApplyIdentityMergeEventsToUnresolvedMentions(pendingUnresolved, identityMergeEvents, runtimeBatchBoundary(runtimeBatch), runtimeBatch.TOCPositions)
			result, err := r.ports.GenerateBatch(ctx, config, novelID, upToEpisodeIndex, generated, generatedTerms, runtimeBatch, promptUnresolved)
			if result.Usage.Kind != "" {
				usageRequests = append(usageRequests, result.Usage)
			}
			if err != nil {
				return nil, generationStateFromAllocator(pendingUnresolved, allocator), usageRequests, err
			}
			var changed int
			rawGenerated, changed = core.ApplyDeltaWithoutMergeProposals(novelID, rawGenerated, result.Delta, allocator, runtimeBatch.TOCPositions)
			identityMergeEvents = core.NormalizeGeneratedIdentityMergeEvents(append(identityMergeEvents, core.IdentityMergeEventsFromProposals(result.Delta.MergeProposals, runtimeBatchBoundary(runtimeBatch), rawGenerated)...))
			generated = core.ApplyIdentityMergeEvents(rawGenerated, identityMergeEvents, upToEpisodeIndex, batchTOCOrder(batches))
			generatedTerms = core.FilterAndMergeTermDeltas(generatedTerms, result.Delta.Terms, generated)
			pendingUnresolved = core.FilterResolvedGeneratedUnresolvedMentionsWithIdentityEvents(core.MergeGeneratedUnresolvedMentions(pendingUnresolved, result.Delta.UnresolvedMentions), identityMergeEvents, upToEpisodeIndex, generated, batchTOCOrder(batches))
			remainingChunks = nextRemaining
			batchGeneratedCharacters += changed
			batchGeneratedTerms += len(result.Delta.Terms)
		}
		if progressSink != nil {
			progressSink(BatchProgress{
				Phase:                   "complete",
				Batch:                   batch,
				ElapsedMs:               time.Since(logicalBatchStartedAt).Milliseconds(),
				GeneratedCharacterCount: batchGeneratedCharacters,
				MergedCharacterCount:    len(generated),
				GeneratedTermCount:      batchGeneratedTerms,
				MergedTermCount:         len(generatedTerms),
			})
		}
	}
	state := generationStateFromAllocator(pendingUnresolved, allocator)
	state.Terms = generatedTerms
	state.IdentityMergeEvents = identityMergeEvents
	state.PersistenceCharacters = rawGenerated
	return generated, state, usageRequests, nil
}

func (r generationRunner) loadCheckpointForGeneration(novelID string, upToEpisodeIndex string, expectedFingerprint string) (checkpointstore.Checkpoint, error) {
	checkpoint, err := r.ports.LoadCheckpoint(novelID, upToEpisodeIndex)
	if errors.Is(err, os.ErrNotExist) {
		return EmptyCheckpoint(novelID, upToEpisodeIndex, expectedFingerprint), nil
	}
	if err != nil {
		if _, ok := schemaguard.AsGuardError(err); !ok {
			return checkpointstore.Checkpoint{}, err
		}
		return checkpointstore.Checkpoint{}, r.ports.QuarantineCheckpoint(novelID, upToEpisodeIndex, "schema or payload validation failed", err)
	}
	reason := ""
	switch {
	case checkpoint.SchemaVersion != CheckpointSchemaVersion:
		reason = "schema version mismatch"
	case checkpoint.NovelID != novelID || checkpoint.UpToEpisodeIndex != upToEpisodeIndex:
		reason = "checkpoint target mismatch"
	case expectedFingerprint != "" && checkpoint.GenerationFingerprint != expectedFingerprint:
		reason = "generation fingerprint mismatch"
	}
	if reason != "" {
		return checkpointstore.Checkpoint{}, r.ports.QuarantineCheckpoint(novelID, upToEpisodeIndex, reason, nil)
	}
	return NormalizeCheckpoint(checkpoint), nil
}

func EmptyCheckpoint(novelID string, upToEpisodeIndex string, fingerprint string) checkpointstore.Checkpoint {
	return checkpointstore.Checkpoint{
		SchemaVersion:         CheckpointSchemaVersion,
		NovelID:               novelID,
		UpToEpisodeIndex:      upToEpisodeIndex,
		GenerationFingerprint: fingerprint,
		Characters:            []characters.GeneratedCharacter{},
		Terms:                 []terms.GeneratedTerm{},
	}
}

func NormalizeCheckpoint(checkpoint checkpointstore.Checkpoint) checkpointstore.Checkpoint {
	if checkpoint.Characters == nil {
		checkpoint.Characters = []characters.GeneratedCharacter{}
	}
	if checkpoint.Terms == nil {
		checkpoint.Terms = []terms.GeneratedTerm{}
	}
	if checkpoint.PendingUnresolvedMentions == nil {
		checkpoint.PendingUnresolvedMentions = []characters.GeneratedUnresolvedMention{}
	}
	if checkpoint.IssuedCharacterIDs == nil {
		checkpoint.IssuedCharacterIDs = []string{}
	}
	if checkpoint.RetiredCharacterIDs == nil {
		checkpoint.RetiredCharacterIDs = []characters.GeneratedRetiredCharacterID{}
	}
	if checkpoint.IdentityMergeEvents == nil {
		checkpoint.IdentityMergeEvents = []characters.GeneratedIdentityMergeEvent{}
	}
	return checkpoint
}

func batchTOCOrder(batches []core.Batch) episodeorder.Order {
	if len(batches) > 0 {
		return batches[0].TOCPositions
	}
	return nil
}

func includeCheckpointTOCPrefix(input map[string]any, batches []core.Batch, boundary string) map[string]any {
	if order := batchTOCOrder(batches); !order.IsNumericThrough(boundary) {
		input["tocPrefix"] = order.Through(boundary)
	}
	return input
}

func runtimeBatchBoundary(batch core.Batch) string {
	boundary := ""
	for _, episodeIndex := range batch.EpisodeIndexes {
		if boundary == "" || batch.TOCPositions.Before(boundary, episodeIndex) {
			boundary = episodeIndex
		}
	}
	for _, chunk := range batch.Chunks {
		if boundary == "" || batch.TOCPositions.Before(boundary, chunk.EpisodeIndex) {
			boundary = chunk.EpisodeIndex
		}
	}
	return boundary
}

func CheckpointHasSnapshot(checkpoint checkpointstore.Checkpoint) bool {
	return len(checkpoint.ProcessedBatchIndexes) > 0 ||
		len(checkpoint.ProcessedEpisodeIndexes) > 0 ||
		len(checkpoint.Characters) > 0 ||
		len(checkpoint.IdentityMergeEvents) > 0 ||
		len(checkpoint.Terms) > 0 ||
		len(checkpoint.PendingUnresolvedMentions) > 0
}

func CheckpointFingerprint(config *store.ResolvedAIGenerationConfig, extra any) string {
	input := struct {
		ProfileID         string   `json:"profileId"`
		ModelID           string   `json:"modelId"`
		ProviderOrder     []string `json:"providerOrder"`
		AllowFallbacks    bool     `json:"allowFallbacks"`
		RequireParameters bool     `json:"requireParameters"`
		SystemPrompt      string   `json:"systemPrompt"`
		ContractVersion   int      `json:"contractVersion"`
		Extra             any      `json:"extra"`
	}{
		Extra: extra, ContractVersion: extractionContractVersion,
	}
	if config != nil {
		input.ProfileID = config.ProfileID
		input.ModelID = config.ModelID
		input.ProviderOrder = append([]string{}, config.ProviderOrder...)
		input.AllowFallbacks = config.AllowFallbacks
		input.RequireParameters = config.RequireParameters
		if config.SystemPrompt != nil {
			input.SystemPrompt = *config.SystemPrompt
		}
	}
	raw, err := json.Marshal(input)
	if err != nil {
		raw = []byte("")
	}
	sum := sha1.Sum(raw)
	return hex.EncodeToString(sum[:])
}

func CheckpointBatchInputs(batches []core.Batch) []map[string]any {
	inputs := make([]map[string]any, 0, len(batches))
	for _, batch := range batches {
		inputs = append(inputs, CheckpointBatchInput(batch))
	}
	return inputs
}

func CheckpointGenerationInputs(seed []characters.GeneratedCharacter, seedTerms []terms.GeneratedTerm, batches []core.Batch, initialUnresolved []characters.GeneratedUnresolvedMention, allocator *characters.GeneratedCharacterIDAllocator) map[string]any {
	input := map[string]any{
		"batches":            CheckpointBatchInputs(batches),
		"seedCharacters":     seed,
		"seedTerms":          seedTerms,
		"unresolvedMentions": initialUnresolved,
	}
	if allocator != nil {
		input["nextCharacterOrdinal"] = allocator.NextCharacterOrdinal()
		input["issuedCharacterIds"] = allocator.IssuedCharacterIDs()
		input["retiredCharacterIds"] = allocator.RetiredCharacterIDs()
	}
	return input
}

func CheckpointBatchInput(batch core.Batch) map[string]any {
	chunkHashes := make([]string, 0, len(batch.Chunks))
	for _, chunk := range batch.Chunks {
		sum := sha1.Sum([]byte(chunk.EpisodeIndex + "\x00" + chunk.Title + "\x00" + chunk.Text))
		chunkHashes = append(chunkHashes, hex.EncodeToString(sum[:]))
	}
	return map[string]any{
		"batchIndex":     batch.BatchIndex,
		"episodeIndexes": append([]string{}, batch.EpisodeIndexes...),
		"chunkHashes":    chunkHashes,
	}
}

func generationStateFromAllocator(unresolved []characters.GeneratedUnresolvedMention, allocator *characters.GeneratedCharacterIDAllocator) core.GenerationState {
	state := core.GenerationState{
		UnresolvedMentions: append([]characters.GeneratedUnresolvedMention{}, unresolved...),
	}
	if allocator != nil {
		state.IssuedCharacterIDs = allocator.IssuedCharacterIDs()
		state.RetiredCharacterIDs = allocator.RetiredCharacterIDs()
		state.NextOrdinal = allocator.NextCharacterOrdinal()
	}
	return state
}

func allEpisodeIndexesProcessed(episodeIndexes []string, processed []string) bool {
	if len(episodeIndexes) == 0 || len(processed) == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, value := range processed {
		seen[value] = true
	}
	for _, value := range episodeIndexes {
		if !seen[value] {
			return false
		}
	}
	return true
}

func mergeStringSets(existing []string, incoming []string) []string {
	result := append([]string{}, existing...)
	seen := map[string]bool{}
	for _, value := range result {
		seen[value] = true
	}
	for _, value := range incoming {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

func appendUniqueInt(existing []int, value int) []int {
	for _, current := range existing {
		if current == value {
			return existing
		}
	}
	return append(existing, value)
}
