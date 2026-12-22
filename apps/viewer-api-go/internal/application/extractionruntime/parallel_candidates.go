package extractionruntime

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	appextraction "narou-viewer/apps/viewer-api-go/internal/application/extraction"
	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	core "narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/extraction/checkpointstore"
	"narou-viewer/apps/viewer-api-go/internal/store"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

func (r *Runtime) extractParallelIdentityCandidatesWithKnown(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, knownCharacters []characters.GeneratedCharacter, knownTerms []terms.GeneratedTerm, batches []extractionBatch, progressSink func(appextraction.BatchProgress), initialUnresolved []characters.GeneratedUnresolvedMention, identityMergeEventSets ...[]characters.GeneratedIdentityMergeEvent) ([]parallelIdentityCandidate, []terms.GeneratedTerm, []core.MergeProposal, []ai.UsageRequest, []characters.GeneratedUnresolvedMention, error) {
	return r.extractParallelIdentityCandidatesWithKnownAndCheckpoint(ctx, config, novelID, upToEpisodeIndex, knownCharacters, knownTerms, batches, progressSink, initialUnresolved, nil, identityMergeEventSets...)
}

func (r *Runtime) extractParallelIdentityCandidatesWithKnownAndCheckpoint(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, knownCharacters []characters.GeneratedCharacter, knownTerms []terms.GeneratedTerm, batches []extractionBatch, progressSink func(appextraction.BatchProgress), initialUnresolved []characters.GeneratedUnresolvedMention, checkpoint *appextraction.ParallelCheckpointSession, identityMergeEventSets ...[]characters.GeneratedIdentityMergeEvent) ([]parallelIdentityCandidate, []terms.GeneratedTerm, []core.MergeProposal, []ai.UsageRequest, []characters.GeneratedUnresolvedMention, error) {
	results := make([]parallelIdentityExtractionResult, len(batches))
	identityMergeEvents := []characters.GeneratedIdentityMergeEvent(nil)
	if len(identityMergeEventSets) > 0 {
		identityMergeEvents = identityMergeEventSets[0]
	}
	var sinkMu sync.Mutex
	completedCount := 0
	completedCandidateCount := 0
	completedTermNames := map[string]bool{}
	resumed := map[int]bool{}
	pendingIndexes := make([]int, 0, len(batches))
	if checkpoint != nil {
		appextraction.ReportStage(progressSink, "loadingCheckpoint")
		for _, saved := range checkpoint.Results {
			if saved.Stage != "parallel_entities" {
				return nil, nil, nil, nil, initialUnresolved, parallelCheckpointIncompatibleError(checkpoint, fmt.Sprintf("unexpected parallel checkpoint stage: %q", saved.Stage))
			}
			if saved.BatchIndex < 1 || saved.BatchIndex > len(batches) {
				return nil, nil, nil, nil, initialUnresolved, parallelCheckpointIncompatibleError(checkpoint, fmt.Sprintf("parallel checkpoint batch index out of range: %d", saved.BatchIndex))
			}
			index := saved.BatchIndex - 1
			if resumed[index] {
				return nil, nil, nil, nil, initialUnresolved, parallelCheckpointIncompatibleError(checkpoint, fmt.Sprintf("duplicate parallel checkpoint batch index: %d", saved.BatchIndex))
			}
			batch := batches[index]
			if saved.BatchFingerprint != parallelCheckpointBatchFingerprint(batch) {
				return nil, nil, nil, nil, initialUnresolved, parallelCheckpointIncompatibleError(checkpoint, fmt.Sprintf("parallel batch fingerprint mismatch: batch %d", saved.BatchIndex))
			}
			results[index] = parallelIdentityExtractionResultFromDelta(index, batch, parallelCheckpointDeltaToCore(saved.Delta), knownCharacters)
			resumed[index] = true
			completedCount++
			completedCandidateCount += len(results[index].Candidates)
			for _, term := range results[index].Terms {
				if name := strings.TrimSpace(term.Term); name != "" {
					completedTermNames[name] = true
				}
			}
		}
	}
	for index := range batches {
		if !resumed[index] {
			pendingIndexes = append(pendingIndexes, index)
		}
	}
	if progressSink != nil && len(batches) > 0 {
		progressSink(appextraction.BatchProgress{
			Phase: "parallelReady", Batch: batches[0], CompletedBatchCount: completedCount,
			MergedCharacterCount: completedCandidateCount, MergedTermCount: len(completedTermNames),
		})
	}
	concurrency := parallelIdentityLLMConcurrency(config, batches, pendingIndexes)
	workerSlots := newParallelWorkerSlots(concurrency)
	runErr := runParallelIdentityLLMJobs(ctx, len(pendingIndexes), concurrency, extractionMemoryAdmissionLimit(config), func(requestCtx context.Context, pendingIndex int) error {
		index := pendingIndexes[pendingIndex]
		workerIndex := <-workerSlots
		defer func() { workerSlots <- workerIndex }()
		batch := batches[index]
		if progressSink != nil {
			sinkMu.Lock()
			progressSink(appextraction.BatchProgress{Phase: "parallelPrepare", Batch: batch, WorkerIndex: workerIndex, CompletedBatchCount: completedCount})
			sinkMu.Unlock()
		}
		boundary := extractionBatchBoundary(batch)
		projectedCharacters := projectGeneratedCharactersAtBoundary(knownCharacters, boundary, batch.TOCPositions)
		projectedUnresolved := filterGeneratedUnresolvedAtBoundary(initialUnresolved, boundary, batch.TOCPositions)
		projectedUnresolved = core.ApplyIdentityMergeEventsToUnresolvedMentions(projectedUnresolved, identityMergeEvents, boundary, batch.TOCPositions)
		startedAt := time.Now()
		if progressSink != nil {
			sinkMu.Lock()
			progressSink(appextraction.BatchProgress{Phase: "parallelStart", Batch: batch, WorkerIndex: workerIndex, CompletedBatchCount: completedCount})
			sinkMu.Unlock()
		}
		result, err := r.generateOpenRouterBatchForFocus(requestCtx, config, novelID, upToEpisodeIndex, projectedCharacters, knownTerms, batch, "parallel_entities", projectedUnresolved)
		extraction := parallelIdentityExtractionResult{RequestIndex: index, Batch: batch, Usage: result.AppendUsage(nil), Err: err}
		for usageIndex := range extraction.Usage {
			extraction.Usage[usageIndex].RequestIndex = index
		}
		if err == nil {
			extraction.Unresolved = result.Delta.UnresolvedMentions
			extraction.Terms = result.Delta.Terms
			extraction.MergeProposals = append([]core.MergeProposal{}, result.Delta.MergeProposals...)
			for proposalIndex := range extraction.MergeProposals {
				extraction.MergeProposals[proposalIndex].EffectiveEpisodeIndex = boundary
			}
			extraction.Candidates = parallelIdentityCandidatesFromDeltaWithKnown(novelID, index, batch, result.Delta, projectedCharacters)
			if checkpoint != nil && checkpoint.OnBatchComplete != nil {
				if progressSink != nil {
					sinkMu.Lock()
					progressSink(appextraction.BatchProgress{Phase: "parallelCheckpoint", Batch: batch, WorkerIndex: workerIndex})
					sinkMu.Unlock()
				}
				if saveErr := checkpoint.OnBatchComplete(checkpointstore.ParallelBatchResult{
					Stage:            "parallel_entities",
					BatchIndex:       batch.BatchIndex,
					BatchFingerprint: parallelCheckpointBatchFingerprint(batch),
					EpisodeIndexes:   append([]string{}, batch.EpisodeIndexes...),
					Delta:            parallelCheckpointDeltaFromCore(result.Delta),
					CompletedAt:      ai.NowISO(),
				}); saveErr != nil {
					err = saveErr
					extraction.Err = saveErr
				}
			}
		}
		results[index] = extraction
		if progressSink != nil {
			sinkMu.Lock()
			phase := "error"
			if err == nil {
				phase = "complete"
				completedCount++
				completedCandidateCount += len(extraction.Candidates)
				for _, term := range extraction.Terms {
					if name := strings.TrimSpace(term.Term); name != "" {
						completedTermNames[name] = true
					}
				}
			}
			progressSink(appextraction.BatchProgress{
				Phase:                   phase,
				Batch:                   batch,
				WorkerIndex:             workerIndex,
				CompletedBatchCount:     completedCount,
				ElapsedMs:               time.Since(startedAt).Milliseconds(),
				GeneratedCharacterCount: len(extraction.Candidates),
				MergedCharacterCount:    completedCandidateCount,
				GeneratedTermCount:      len(extraction.Terms),
				MergedTermCount:         len(completedTermNames),
			})
			sinkMu.Unlock()
		}
		return err
	})

	if len(batches) > 0 {
		appextraction.ReportStage(progressSink, "collectingBatches")
	}
	candidates := []parallelIdentityCandidate{}
	usageRequests := []ai.UsageRequest{}
	rawTerms := []terms.GeneratedTerm{}
	mergeProposals := []core.MergeProposal{}
	unresolved := append([]characters.GeneratedUnresolvedMention{}, initialUnresolved...)
	for _, result := range results {
		usageRequests = append(usageRequests, result.Usage...)
		if result.Err != nil {
			continue
		}
		candidates = append(candidates, result.Candidates...)
		mergeProposals = append(mergeProposals, result.MergeProposals...)
		unresolved = mergeGeneratedUnresolvedMentions(unresolved, result.Unresolved)
		rawTerms = append(rawTerms, result.Terms...)
	}
	if runErr != nil {
		return nil, nil, nil, usageRequests, unresolved, runErr
	}
	return candidates, rawTerms, mergeProposals, usageRequests, unresolved, nil
}

func parallelCheckpointIncompatibleError(checkpoint *appextraction.ParallelCheckpointSession, reason string) error {
	if checkpoint != nil && checkpoint.OnIncompatible != nil {
		if err := checkpoint.OnIncompatible(reason); err != nil {
			return err
		}
	}
	return fmt.Errorf("parallel checkpoint is incompatible: %s", reason)
}

func extractionBatchBoundary(batch extractionBatch) string {
	boundary := ""
	for _, episodeIndex := range batch.EpisodeIndexes {
		if boundary == "" || batch.TOCPositions.Before(boundary, episodeIndex) {
			boundary = episodeIndex
		}
	}
	return boundary
}

func parallelCheckpointBatchFingerprint(batch extractionBatch) string {
	return appextraction.CheckpointFingerprint(nil, appextraction.CheckpointBatchInput(batch))
}

func parallelIdentityExtractionResultFromDelta(index int, batch extractionBatch, delta core.Delta, knownCharacters []characters.GeneratedCharacter) parallelIdentityExtractionResult {
	boundary := extractionBatchBoundary(batch)
	mergeProposals := append([]core.MergeProposal{}, delta.MergeProposals...)
	for proposalIndex := range mergeProposals {
		mergeProposals[proposalIndex].EffectiveEpisodeIndex = boundary
	}
	return parallelIdentityExtractionResult{
		RequestIndex:   index,
		Batch:          batch,
		Candidates:     parallelIdentityCandidatesFromDeltaWithKnown("", index, batch, delta, projectGeneratedCharactersAtBoundary(knownCharacters, boundary, batch.TOCPositions)),
		MergeProposals: mergeProposals,
		Unresolved:     delta.UnresolvedMentions,
		Terms:          delta.Terms,
	}
}

func parallelCheckpointDeltaFromCore(delta core.Delta) checkpointstore.ParallelCheckpointDelta {
	result := checkpointstore.ParallelCheckpointDelta{
		NewCharacters:    delta.NewCharacters,
		CharacterUpdates: delta.CharacterUpdates,
		Terms:            delta.Terms,
	}
	for _, proposal := range delta.MergeProposals {
		result.MergeProposals = append(result.MergeProposals, checkpointstore.ParallelMergeProposal{
			SourceCharacterID: proposal.SourceCharacterID, TargetCharacterID: proposal.TargetCharacterID,
			Confidence: proposal.Confidence, Reason: proposal.Reason, EffectiveEpisodeIndex: proposal.EffectiveEpisodeIndex,
		})
	}
	for _, mention := range delta.UnresolvedMentions {
		result.UnresolvedMentions = append(result.UnresolvedMentions, checkpointstore.ParallelUnresolvedMention{
			Mention: mention.Mention, EpisodeIndex: mention.EpisodeIndex, Reason: mention.Reason,
		})
	}
	return result
}

func parallelCheckpointDeltaToCore(delta checkpointstore.ParallelCheckpointDelta) core.Delta {
	result := core.Delta{
		NewCharacters:    delta.NewCharacters,
		CharacterUpdates: delta.CharacterUpdates,
		Terms:            delta.Terms,
	}
	for _, proposal := range delta.MergeProposals {
		result.MergeProposals = append(result.MergeProposals, core.MergeProposal{
			SourceCharacterID: proposal.SourceCharacterID, TargetCharacterID: proposal.TargetCharacterID,
			Confidence: proposal.Confidence, Reason: proposal.Reason, EffectiveEpisodeIndex: proposal.EffectiveEpisodeIndex,
		})
	}
	for _, mention := range delta.UnresolvedMentions {
		result.UnresolvedMentions = append(result.UnresolvedMentions, core.UnresolvedMention{
			Mention: mention.Mention, EpisodeIndex: mention.EpisodeIndex, Reason: mention.Reason,
		})
	}
	return result
}

func projectGeneratedCharactersAtBoundary(values []characters.GeneratedCharacter, boundary string, order episodeorder.Order) []characters.GeneratedCharacter {
	if strings.TrimSpace(boundary) == "" {
		return nil
	}
	result := make([]characters.GeneratedCharacter, 0, len(values))
	for _, value := range values {
		if value.FirstAppearanceEpisodeIndex != "" && !order.Within(value.FirstAppearanceEpisodeIndex, boundary) {
			continue
		}
		value.NameHistory = filterGeneratedTextVersionsAtBoundary(value.NameHistory, boundary, order)
		value.FullNameHistory = filterGeneratedTextVersionsAtBoundary(value.FullNameHistory, boundary, order)
		value.GenderHistory = filterGeneratedTextVersionsAtBoundary(value.GenderHistory, boundary, order)
		value.Aliases = filterGeneratedTextVersionsAtBoundary(value.Aliases, boundary, order)
		value.AppearanceHistory = filterGeneratedHistoryVersionsAtBoundary(value.AppearanceHistory, boundary, order)
		value.PersonalityHistory = filterGeneratedHistoryVersionsAtBoundary(value.PersonalityHistory, boundary, order)
		value.SummaryHistory = filterGeneratedHistoryVersionsAtBoundary(value.SummaryHistory, boundary, order)
		if len(value.NameHistory) > 0 {
			latest := value.NameHistory[len(value.NameHistory)-1]
			value.CanonicalName = latest.Text
			value.CanonicalEpisodeIndex = latest.EpisodeIndex
		} else if value.CanonicalEpisodeIndex != "" && !order.Within(value.CanonicalEpisodeIndex, boundary) {
			continue
		}
		value.FullName, value.FullNameEpisodeIndex = core.LatestGeneratedTextVersionValue(nil, "", value.FullNameHistory, order)
		value.Gender, value.GenderEpisodeIndex = core.LatestGeneratedTextVersionValue(nil, "", value.GenderHistory, order)
		result = append(result, value)
	}
	return result
}

func filterGeneratedTextVersionsAtBoundary(values []characters.GeneratedTextVersion, boundary string, order episodeorder.Order) []characters.GeneratedTextVersion {
	result := make([]characters.GeneratedTextVersion, 0, len(values))
	for _, value := range values {
		if order.Within(value.EpisodeIndex, boundary) {
			result = append(result, value)
		}
	}
	if order != nil {
		sort.SliceStable(result, func(i, j int) bool { return order.Before(result[i].EpisodeIndex, result[j].EpisodeIndex) })
	}
	return result
}

func filterGeneratedHistoryVersionsAtBoundary(values []characters.GeneratedHistoryVersion, boundary string, order episodeorder.Order) []characters.GeneratedHistoryVersion {
	result := make([]characters.GeneratedHistoryVersion, 0, len(values))
	for _, value := range values {
		if order.Within(value.EpisodeIndex, boundary) {
			result = append(result, value)
		}
	}
	return result
}

func filterGeneratedUnresolvedAtBoundary(values []characters.GeneratedUnresolvedMention, boundary string, order episodeorder.Order) []characters.GeneratedUnresolvedMention {
	result := make([]characters.GeneratedUnresolvedMention, 0, len(values))
	for _, value := range values {
		if order.Within(value.EpisodeIndex, boundary) {
			result = append(result, value)
		}
	}
	return result
}

func parallelIdentityCandidatesFromDeltaWithKnown(novelID string, requestIndex int, batch extractionBatch, delta extractionDelta, knownCharacters []characters.GeneratedCharacter) []parallelIdentityCandidate {
	_ = novelID
	knownByID := generatedCharacterMapByID(knownCharacters)
	candidates := make([]parallelIdentityCandidate, 0, len(delta.NewCharacters)+len(delta.CharacterUpdates))
	appendCandidate := func(character characters.GeneratedCharacter, persistence characters.GeneratedCharacter) {
		candidates = append(candidates, parallelIdentityCandidate{
			LocalID:                 fmt.Sprintf("b%d-c%d", requestIndex+1, len(candidates)+1),
			Source:                  "batch",
			BatchIndex:              batch.BatchIndex,
			Character:               character,
			PersistenceCharacter:    persistence,
			HasPersistenceCharacter: true,
		})
	}
	for _, character := range delta.NewCharacters {
		appendCandidate(character, character)
	}
	for _, update := range delta.CharacterUpdates {
		if known, ok := knownByID[strings.TrimSpace(update.CharacterID)]; ok {
			appendCandidate(core.MergeGeneratedCharacter(known, update, batch.TOCPositions), update)
		}
	}
	return candidates
}

func generatedCharacterMapByID(values []characters.GeneratedCharacter) map[string]characters.GeneratedCharacter {
	result := map[string]characters.GeneratedCharacter{}
	for _, value := range values {
		id := strings.TrimSpace(value.CharacterID)
		if id != "" {
			result[id] = value
		}
	}
	return result
}

func seedParallelIdentityCandidates(seed []characters.GeneratedCharacter) []parallelIdentityCandidate {
	candidates := make([]parallelIdentityCandidate, 0, len(seed))
	for _, item := range seed {
		id := strings.TrimSpace(item.CharacterID)
		if id == "" {
			continue
		}
		candidates = append(candidates, parallelIdentityCandidate{
			LocalID:   "seed:" + id,
			Source:    "seed",
			Character: item,
		})
	}
	return candidates
}

func discoveryParallelIdentityCandidates(discovered []characters.GeneratedCharacter) []parallelIdentityCandidate {
	candidates := make([]parallelIdentityCandidate, 0, len(discovered))
	for index, item := range discovered {
		candidates = append(candidates, parallelIdentityCandidate{
			LocalID:    fmt.Sprintf("d%d", index+1),
			Source:     "discovery",
			BatchIndex: 0,
			Character:  item,
		})
	}
	return candidates
}
