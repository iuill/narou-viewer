package extractionruntime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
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

const (
	defaultParallelIdentityLLMConcurrency     = 3
	maxParallelIdentityLLMConcurrency         = 20
	defaultParallelIdentityLLMStartIntervalMS = 250
	defaultParallelIdentityMaxReduceItems     = 240
	defaultParallelIdentityMaxReduceTokens    = 60000
)

var errParallelIdentityOneShotTooLarge = errors.New("parallel_identity target is too large")

type parallelIdentityCandidate struct {
	LocalID                 string
	Source                  string
	BatchIndex              int
	Character               characters.GeneratedCharacter
	PersistenceCharacter    characters.GeneratedCharacter
	HasPersistenceCharacter bool
}

type parallelIdentityCluster struct {
	LocalIDs      []string `json:"localIds"`
	CanonicalName string   `json:"canonicalName"`
	Confidence    float64  `json:"confidence"`
	Reason        string   `json:"reason"`
}

func (r *Runtime) GenerateParallelIdentity(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, seed []characters.GeneratedCharacter, seedIdentityMergeEvents []characters.GeneratedIdentityMergeEvent, seedTerms []terms.GeneratedTerm, batches []extractionBatch, progressSink func(appextraction.BatchProgress), pendingUnresolved []characters.GeneratedUnresolvedMention, checkpoint *appextraction.ParallelCheckpointSession) ([]characters.GeneratedCharacter, extractionGenerationState, []ai.UsageRequest, error) {
	startedAt := time.Now()
	generated, state, requests, err := r.generateOpenRouterExtractionParallelIdentityWithSeedState(ctx, config, novelID, upToEpisodeIndex, seed, seedIdentityMergeEvents, seedTerms, batches, progressSink, pendingUnresolved, checkpoint)
	status := "ok"
	if err != nil {
		status = "error"
	}
	r.log("parallel_identity", startedAt, "status", status, "novelId", novelID, "upToEpisodeIndex", upToEpisodeIndex, "batchCount", len(batches), "characterCount", len(generated), "requestCount", len(requests))
	return generated, state, requests, err
}

func (r *Runtime) GenerateDiscoveryParallelCorrection(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, seed []characters.GeneratedCharacter, seedIdentityMergeEvents []characters.GeneratedIdentityMergeEvent, seedTerms []terms.GeneratedTerm, batches []extractionBatch, progressSink func(appextraction.BatchProgress), pendingUnresolved []characters.GeneratedUnresolvedMention) ([]characters.GeneratedCharacter, extractionGenerationState, []ai.UsageRequest, error) {
	startedAt := time.Now()
	generated, state, requests, err := r.generateOpenRouterExtractionDiscoveryParallelCorrectionWithSeedState(ctx, config, novelID, upToEpisodeIndex, seed, seedIdentityMergeEvents, seedTerms, batches, progressSink, pendingUnresolved)
	status := "ok"
	if err != nil {
		status = "error"
	}
	r.log("discovery_parallel_correction", startedAt, "status", status, "novelId", novelID, "upToEpisodeIndex", upToEpisodeIndex, "batchCount", len(batches), "characterCount", len(generated), "requestCount", len(requests))
	return generated, state, requests, err
}

func (r *Runtime) generateOpenRouterExtractionParallelIdentity(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, seed []characters.GeneratedCharacter, seedTerms []terms.GeneratedTerm, batches []extractionBatch, progressSink func(appextraction.BatchProgress), initialUnresolved []characters.GeneratedUnresolvedMention) ([]characters.GeneratedCharacter, extractionGenerationState, []ai.UsageRequest, error) {
	return r.generateOpenRouterExtractionParallelIdentityWithSeedState(ctx, config, novelID, upToEpisodeIndex, seed, nil, seedTerms, batches, progressSink, initialUnresolved)
}

func (r *Runtime) generateOpenRouterExtractionParallelIdentityWithSeedState(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, seed []characters.GeneratedCharacter, seedIdentityMergeEvents []characters.GeneratedIdentityMergeEvent, seedTerms []terms.GeneratedTerm, batches []extractionBatch, progressSink func(appextraction.BatchProgress), initialUnresolved []characters.GeneratedUnresolvedMention, checkpoints ...*appextraction.ParallelCheckpointSession) ([]characters.GeneratedCharacter, extractionGenerationState, []ai.UsageRequest, error) {
	var order episodeorder.Order
	if len(batches) > 0 {
		order = batches[0].TOCPositions
	}

	if config == nil {
		return nil, extractionGenerationState{}, nil, errors.New("AI生成プロファイルが見つかりません。")
	}
	allocator, err := characters.LoadGeneratedCharacterIDAllocator(r.stateDir, novelID, seed)
	if err != nil {
		return nil, extractionGenerationState{}, nil, err
	}
	visibleSeed := core.ApplyIdentityMergeEvents(seed, seedIdentityMergeEvents, upToEpisodeIndex, order)
	appextraction.ReportStage(progressSink, "planningBatches")
	runtimeBatches, err := r.parallelIdentityRuntimeBatches(ctx, config, novelID, upToEpisodeIndex, visibleSeed, seedTerms, batches, initialUnresolved, seedIdentityMergeEvents)
	if err != nil {
		return nil, extractionStateFromAllocator(initialUnresolved, allocator), nil, err
	}
	var checkpoint *appextraction.ParallelCheckpointSession
	if len(checkpoints) > 0 {
		checkpoint = checkpoints[0]
	}
	extracted, rawTerms, mergeProposals, usageRequests, unresolved, err := r.extractParallelIdentityCandidatesWithKnownAndCheckpoint(ctx, config, novelID, upToEpisodeIndex, visibleSeed, seedTerms, runtimeBatches, progressSink, initialUnresolved, checkpoint, seedIdentityMergeEvents)
	if err != nil {
		return nil, extractionStateFromAllocator(initialUnresolved, allocator), usageRequests, err
	}
	candidates := seedParallelIdentityCandidates(visibleSeed)
	candidates = append(candidates, extracted...)
	clusters, identityUsage, err := r.resolveParallelIdentityClusters(ctx, config, novelID, upToEpisodeIndex, candidates, order, progressSink)
	if identityUsage.Kind != "" {
		identityUsage.RequestIndex = len(usageRequests)
		usageRequests = append(usageRequests, identityUsage)
	}
	if err != nil {
		return nil, extractionStateFromAllocator(unresolved, allocator), usageRequests, err
	}
	appextraction.ReportStage(progressSink, "mergingCharacters")
	generated, persistenceCharacters, identityMergeEvents := buildParallelIdentityGeneratedState(candidates, clusters, mergeProposals, allocator, upToEpisodeIndex, parallelIdentityInitialState{PersistenceCharacters: seed, IdentityMergeEvents: seedIdentityMergeEvents, TOCPositions: order})
	sortGeneratedCharacters(generated)
	unresolved = core.FilterResolvedGeneratedUnresolvedMentionsWithIdentityEvents(unresolved, identityMergeEvents, upToEpisodeIndex, generated, order)
	state := extractionStateFromAllocator(unresolved, allocator)
	appextraction.ReportStage(progressSink, "mergingTerms")
	state.Terms = core.FilterAndMergeParallelTermFacts(seedTerms, rawTerms, generated)
	state.IdentityMergeEvents = identityMergeEvents
	state.PersistenceCharacters = persistenceCharacters
	return generated, state, usageRequests, nil
}

func (r *Runtime) generateOpenRouterExtractionDiscoveryParallelCorrection(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, seed []characters.GeneratedCharacter, seedTerms []terms.GeneratedTerm, batches []extractionBatch, progressSink func(appextraction.BatchProgress), initialUnresolved []characters.GeneratedUnresolvedMention) ([]characters.GeneratedCharacter, extractionGenerationState, []ai.UsageRequest, error) {
	return r.generateOpenRouterExtractionDiscoveryParallelCorrectionWithSeedState(ctx, config, novelID, upToEpisodeIndex, seed, nil, seedTerms, batches, progressSink, initialUnresolved)
}

func (r *Runtime) generateOpenRouterExtractionDiscoveryParallelCorrectionWithSeedState(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, seed []characters.GeneratedCharacter, seedIdentityMergeEvents []characters.GeneratedIdentityMergeEvent, seedTerms []terms.GeneratedTerm, batches []extractionBatch, progressSink func(appextraction.BatchProgress), initialUnresolved []characters.GeneratedUnresolvedMention) ([]characters.GeneratedCharacter, extractionGenerationState, []ai.UsageRequest, error) {
	var order episodeorder.Order
	if len(batches) > 0 {
		order = batches[0].TOCPositions
	}

	if config == nil {
		return nil, extractionGenerationState{}, nil, errors.New("AI生成プロファイルが見つかりません。")
	}
	allocator, err := characters.LoadGeneratedCharacterIDAllocator(r.stateDir, novelID, seed)
	if err != nil {
		return nil, extractionGenerationState{}, nil, err
	}
	visibleSeed := core.ApplyIdentityMergeEvents(seed, seedIdentityMergeEvents, upToEpisodeIndex, order)
	appextraction.ReportStage(progressSink, "planningBatches")
	discoveryBatches, err := r.parallelIdentityRuntimeBatches(ctx, config, novelID, upToEpisodeIndex, nil, seedTerms, batches, initialUnresolved, seedIdentityMergeEvents)
	if err != nil {
		return nil, extractionStateFromAllocator(initialUnresolved, allocator), nil, err
	}
	discovered, discoveryUsage, err := r.discoverParallelIdentityNames(ctx, extractionNameDiscoveryConfig(config), novelID, upToEpisodeIndex, discoveryBatches, progressSink)
	if err != nil {
		return nil, extractionStateFromAllocator(initialUnresolved, allocator), discoveryUsage, err
	}
	appextraction.ReportStage(progressSink, "planningBatches")
	discovered = allocator.Assign(discovered)
	knownCharacters := append([]characters.GeneratedCharacter{}, visibleSeed...)
	knownCharacters = append(knownCharacters, discovered...)
	detailBatches, err := r.parallelIdentityRuntimeBatches(ctx, config, novelID, upToEpisodeIndex, knownCharacters, seedTerms, batches, initialUnresolved, seedIdentityMergeEvents)
	if err != nil {
		return nil, extractionStateFromAllocator(initialUnresolved, allocator), discoveryUsage, err
	}
	extracted, rawTerms, mergeProposals, usageRequests, unresolved, err := r.extractParallelIdentityCandidatesWithKnown(ctx, config, novelID, upToEpisodeIndex, knownCharacters, seedTerms, detailBatches, progressSink, initialUnresolved, seedIdentityMergeEvents)
	usageRequests = append(discoveryUsage, usageRequests...)
	for index := range usageRequests {
		usageRequests[index].RequestIndex = index
	}
	if err != nil {
		return nil, extractionStateFromAllocator(initialUnresolved, allocator), usageRequests, err
	}
	candidates := seedParallelIdentityCandidates(visibleSeed)
	candidates = append(candidates, discoveryParallelIdentityCandidates(discovered)...)
	candidates = append(candidates, extracted...)
	clusters, identityUsage, err := r.resolveParallelIdentityClusters(ctx, config, novelID, upToEpisodeIndex, candidates, order, progressSink)
	if identityUsage.Kind != "" {
		identityUsage.RequestIndex = len(usageRequests)
		usageRequests = append(usageRequests, identityUsage)
	}
	if err != nil {
		return nil, extractionStateFromAllocator(unresolved, allocator), usageRequests, err
	}
	appextraction.ReportStage(progressSink, "mergingCharacters")
	generated, persistenceCharacters, identityMergeEvents := buildParallelIdentityGeneratedState(candidates, clusters, mergeProposals, allocator, upToEpisodeIndex, parallelIdentityInitialState{PersistenceCharacters: seed, IdentityMergeEvents: seedIdentityMergeEvents, TOCPositions: order})
	sortGeneratedCharacters(generated)
	preCorrectionGenerated := append([]characters.GeneratedCharacter{}, generated...)
	appextraction.ReportStage(progressSink, "correctingCharacters")
	generated, correctionUsage, err := r.correctParallelIdentityCharacters(ctx, config, novelID, upToEpisodeIndex, generated, order)
	if correctionUsage.Kind != "" {
		correctionUsage.RequestIndex = len(usageRequests)
		usageRequests = append(usageRequests, correctionUsage)
	}
	if err != nil {
		return nil, extractionStateFromAllocator(unresolved, allocator), usageRequests, err
	}
	persistenceCharacters = applyParallelIdentityCurrentProjectionToPersistence(persistenceCharacters, preCorrectionGenerated, generated, identityMergeEvents, upToEpisodeIndex, order)
	sortGeneratedCharacters(generated)
	unresolved = core.FilterResolvedGeneratedUnresolvedMentionsWithIdentityEvents(unresolved, identityMergeEvents, upToEpisodeIndex, generated, order)
	state := extractionStateFromAllocator(unresolved, allocator)
	appextraction.ReportStage(progressSink, "mergingTerms")
	state.Terms = core.FilterAndMergeParallelTermFacts(seedTerms, rawTerms, generated)
	state.IdentityMergeEvents = identityMergeEvents
	state.PersistenceCharacters = persistenceCharacters
	return generated, state, usageRequests, nil
}

func (r *Runtime) parallelIdentityRuntimeBatches(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, knownCharacters []characters.GeneratedCharacter, knownTerms []terms.GeneratedTerm, batches []extractionBatch, pendingUnresolved []characters.GeneratedUnresolvedMention, identityMergeEventSets ...[]characters.GeneratedIdentityMergeEvent) ([]extractionBatch, error) {
	identityMergeEvents := []characters.GeneratedIdentityMergeEvent(nil)
	if len(identityMergeEventSets) > 0 {
		identityMergeEvents = identityMergeEventSets[0]
	}
	runtimeBatches := []extractionBatch{}
	for _, batch := range batches {
		boundary := extractionBatchBoundary(batch)
		projectedCharacters := projectGeneratedCharactersAtBoundary(knownCharacters, boundary, batch.TOCPositions)
		projectedUnresolved := filterGeneratedUnresolvedAtBoundary(pendingUnresolved, boundary, batch.TOCPositions)
		remaining := append([]extractionChunk{}, batch.Chunks...)
		for len(remaining) > 0 {
			runtimeBatch, nextRemaining, err := r.nextRuntimeBatchForFocus(ctx, config, novelID, upToEpisodeIndex, projectedCharacters, knownTerms, batch, remaining, "parallel_entities", projectedUnresolved, identityMergeEvents)
			if err != nil {
				return nil, err
			}
			runtimeBatches = append(runtimeBatches, runtimeBatch)
			remaining = nextRemaining
		}
	}
	return renumberParallelIdentityRuntimeBatches(runtimeBatches), nil
}

func renumberParallelIdentityRuntimeBatches(values []extractionBatch) []extractionBatch {
	for index := range values {
		values[index].BatchIndex = index + 1
		values[index].BatchCount = len(values)
	}
	return values
}

type parallelIdentityExtractionResult struct {
	RequestIndex   int
	Batch          extractionBatch
	Candidates     []parallelIdentityCandidate
	MergeProposals []core.MergeProposal
	Unresolved     []extractionUnresolvedMention
	Terms          []terms.GeneratedTerm
	Usage          []ai.UsageRequest
	Err            error
}

func parallelIdentityLLMStartInterval() time.Duration {
	raw := strings.TrimSpace(os.Getenv("EXTRACTION_LLM_START_INTERVAL_MS"))
	if raw == "" {
		return time.Duration(defaultParallelIdentityLLMStartIntervalMS) * time.Millisecond
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return time.Duration(defaultParallelIdentityLLMStartIntervalMS) * time.Millisecond
	}
	return time.Duration(value) * time.Millisecond
}

func parallelIdentityMaxReduceItems() int {
	return positiveEnvInt("EXTRACTION_PARALLEL_MAX_REDUCE_ITEMS", defaultParallelIdentityMaxReduceItems)
}

func parallelIdentityMaxReduceTokens() int {
	return positiveEnvInt("EXTRACTION_PARALLEL_MAX_REDUCE_TOKENS", defaultParallelIdentityMaxReduceTokens)
}

func runParallelIdentityLLMJobs(ctx context.Context, jobCount int, concurrency int, admissionLimit func() int, run func(context.Context, int) error) error {
	if jobCount == 0 {
		return nil
	}
	if concurrency < 1 {
		concurrency = defaultParallelIdentityLLMConcurrency
	}
	if concurrency > maxParallelIdentityLLMConcurrency {
		concurrency = maxParallelIdentityLLMConcurrency
	}
	done := make(chan struct{}, concurrency)
	startInterval := parallelIdentityLLMStartInterval()
	var nextStart time.Time
	var wg sync.WaitGroup
	var errMu sync.Mutex
	var firstErr error
	setErr := func(err error) {
		if err == nil {
			return
		}
		errMu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		errMu.Unlock()
	}

	inFlight := 0
schedule:
	for index := 0; index < jobCount; index++ {
		for {
			if ctx.Err() != nil {
				break schedule
			}
			limit := concurrency
			if admissionLimit != nil {
				limit = max(1, min(limit, admissionLimit()))
			}
			if inFlight < limit {
				break
			}
			select {
			case <-done:
				inFlight--
			case <-ctx.Done():
				break schedule
			}
		}
		if wait := time.Until(nextStart); wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				break schedule
			}
		}
		if ctx.Err() != nil {
			break
		}
		nextStart = time.Now().Add(startInterval)
		inFlight++
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { done <- struct{}{} }()
			if err := run(ctx, index); err != nil {
				setErr(err)
			}
		}()
	}
	wg.Wait()
	errMu.Lock()
	defer errMu.Unlock()
	if firstErr != nil {
		return firstErr
	}
	return ctx.Err()
}

func newParallelWorkerSlots(concurrency int) chan int {
	if concurrency < 1 {
		concurrency = 1
	}
	slots := make(chan int, concurrency)
	for workerIndex := 1; workerIndex <= concurrency; workerIndex++ {
		slots <- workerIndex
	}
	return slots
}

func (r *Runtime) extractParallelIdentityCandidates(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, knownTerms []terms.GeneratedTerm, batches []extractionBatch, progressSink func(appextraction.BatchProgress), initialUnresolved []characters.GeneratedUnresolvedMention) ([]parallelIdentityCandidate, []terms.GeneratedTerm, []core.MergeProposal, []ai.UsageRequest, []characters.GeneratedUnresolvedMention, error) {
	return r.extractParallelIdentityCandidatesWithKnown(ctx, config, novelID, upToEpisodeIndex, nil, knownTerms, batches, progressSink, initialUnresolved)
}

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

func (r *Runtime) resolveParallelIdentityClusters(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, candidates []parallelIdentityCandidate, order episodeorder.Order, progressSink func(appextraction.BatchProgress)) (clusters []parallelIdentityCluster, usage ai.UsageRequest, err error) {
	timing := r.startReduceTiming("parallel_identity_resolution", novelID, upToEpisodeIndex, len(candidates))
	defer func() { timing.finish(usage, err) }()
	appextraction.ReportStage(progressSink, "preparingIdentityResolution")
	clusters, usage, err = r.resolveParallelIdentityClustersRequest(ctx, config, novelID, upToEpisodeIndex, candidates, order, false, timing, func() {
		appextraction.ReportStage(progressSink, "awaitingIdentityResolution")
	})
	if err == nil || !isParallelIdentityOneShotTooLarge(err) {
		return clusters, usage, err
	}
	clusters, groupedUsage, err := r.resolveParallelIdentityClustersByNameGroups(ctx, config, novelID, upToEpisodeIndex, candidates, order, err, timing, progressSink)
	return clusters, aggregateParallelIdentityUsage("extraction_identity_resolution", []ai.UsageRequest{usage, groupedUsage}), err
}

func (r *Runtime) resolveParallelIdentityClustersRequest(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, candidates []parallelIdentityCandidate, order episodeorder.Order, recoveringOutput bool, timing *extractionReduceTiming, onRequest func(), comparisonGroups ...[]parallelIdentityCandidate) ([]parallelIdentityCluster, ai.UsageRequest, error) {
	if len(candidates) == 0 {
		return nil, ai.UsageRequest{}, nil
	}
	if len(candidates) == 1 {
		return []parallelIdentityCluster{{LocalIDs: []string{candidates[0].LocalID}, CanonicalName: candidates[0].Character.CanonicalName, Confidence: 1}}, ai.UsageRequest{}, nil
	}
	if maxItems := parallelIdentityMaxReduceItems(); len(candidates) > maxItems {
		timing.limit(&timing.itemLimits, "item_limit", len(candidates))
		return nil, ai.UsageRequest{}, fmt.Errorf("%w for one-shot identity resolution: %d candidates exceeds limit %d; use serial or reduce target episodes.", errParallelIdentityOneShotTooLarge, len(candidates), maxItems)
	}
	startedAt := time.Now()
	systemPrompt := strings.Join([]string{
		"あなたは日本語小説のキャラクター同一人物判定専用アシスタントです。",
		"入力された候補人物を、本文上で同一人物と判断できるものだけ cluster 化してください。",
		"名前や別名が似ているだけで同一人物にしないでください。",
		"役職、関係名、説明的な呼称だけを根拠に統合しないでください。",
		"出力は JSON のみです。",
	}, " ")
	cards := parallelIdentityCandidateCards(candidates, order)
	var groupByLocalID map[string]int
	if len(comparisonGroups) > 1 {
		systemPrompt += " comparisonGroup が同じ候補同士だけを比較し、異なるグループをまたぐ cluster は出力しないでください。"
		groupByLocalID = make(map[string]int, len(candidates))
		cardIndex := 0
		for index, group := range comparisonGroups {
			for _, candidate := range group {
				cards[cardIndex]["comparisonGroup"] = index + 1
				groupByLocalID[candidate.LocalID] = index + 1
				cardIndex++
			}
		}
	}
	payload := map[string]any{
		"novelId":          novelID,
		"upToEpisodeIndex": upToEpisodeIndex,
		"candidates":       cards,
		"outputContract":   "Return {\"clusters\":[{\"localIds\":[...],\"canonicalName\":\"...\",\"confidence\":0.0,\"reason\":\"...\"}]}. Include only clusters you are confident about; omitted candidates will be kept as separate people.",
	}
	raw, _ := json.MarshalIndent(payload, "", "  ")
	userPrompt := string(raw)
	responseFormat := parallelIdentityClusterResponseFormat()
	promptTokens := estimateOpenRouterChatRequestTokens([]ai.ChatMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt},
	}, nil, responseFormat)
	if maxTokens := parallelIdentityMaxReduceTokens(); promptTokens > maxTokens {
		timing.limit(&timing.promptLimits, "prompt_limit", len(candidates))
		return nil, ai.UsageRequest{}, fmt.Errorf("%w for one-shot identity resolution: estimated prompt tokens %d exceeds limit %d; use serial or reduce target episodes.", errParallelIdentityOneShotTooLarge, promptTokens, maxTokens)
	}
	maxTokens, temperature, err := resolveOpenRouterGenerationOptions(ctx, config.APIKey, config.ModelID, config.ProviderOrder, extractionDefaultMaxTokens, promptTokens, 0.1)
	if err != nil {
		if errors.Is(err, errOpenRouterContextTooLarge) {
			timing.limit(&timing.contextLimits, "model_context_limit", len(candidates))
			err = fmt.Errorf("%w for identity resolution: %v", errParallelIdentityOneShotTooLarge, err)
		}
		return nil, ai.UsageRequest{}, err
	}
	if maxTokens < extractionMinimumCompletionTokens {
		timing.limit(&timing.contextLimits, "model_context_limit", len(candidates))
		return nil, ai.UsageRequest{}, fmt.Errorf("%w: OpenRouter request has only %d output tokens available for character identity resolution; at least %d are required", errParallelIdentityOneShotTooLarge, maxTokens, extractionMinimumCompletionTokens)
	}
	if err := timing.admitRequest(recoveringOutput, len(candidates)); err != nil {
		return nil, ai.UsageRequest{}, err
	}
	if onRequest != nil {
		onRequest()
	}
	var decoded struct {
		Clusters []parallelIdentityCluster `json:"clusters"`
	}
	result, outputAttempts, err := generateOpenRouterChatWithOutputRetry(ctx, ai.OpenRouterConfig{
		APIKey:            config.APIKey,
		ModelID:           config.ModelID,
		ProviderOrder:     config.ProviderOrder,
		AllowFallbacks:    config.AllowFallbacks,
		RequireParameters: config.RequireParameters,
		ReasoningEffort:   config.ReasoningEffort,
		Temperature:       temperature,
		MaxTokens:         maxTokens,
		ResponseFormat:    responseFormat,
	}, []ai.ChatMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt},
	}, func(result ai.ChatResult) error {
		decoded.Clusters = nil
		if contractErr := validateRequiredJSONArrayItems(result.Answer, "clusters", []string{"localIds", "canonicalName", "confidence", "reason"}); contractErr != nil {
			return contractErr
		}
		if decodeErr := decodeRequiredJSONArray(result.Answer, "clusters", &decoded.Clusters); decodeErr != nil {
			return decodeErr
		}
		for _, cluster := range decoded.Clusters {
			if len(cluster.LocalIDs) < 2 || strings.TrimSpace(cluster.CanonicalName) == "" || !(cluster.Confidence >= 0 && cluster.Confidence <= 1) {
				return errors.New("モデル出力の clusters に不正な項目があります")
			}
		}
		return nil
	}, timing.observeRequest(len(candidates), max(1, len(comparisonGroups)), promptTokens, maxTokens))
	status := "ok"
	if err != nil {
		status = "error"
	}
	r.log("parallel_identity_resolve_openrouter", startedAt, "status", status, "novelId", novelID, "upToEpisodeIndex", upToEpisodeIndex, "candidates", len(candidates), "inputTokens", result.InputTokens, "outputTokens", result.OutputTokens, "totalTokens", result.TotalTokens)
	usage := parallelIdentityUsageFromChatResult("extraction_identity_resolution", promptTokens, outputAttempts, result)
	if err != nil {
		if errors.Is(err, ai.ErrOpenRouterTruncatedResponse) {
			timing.limit(&timing.truncated, "truncated_output", len(candidates))
			err = fmt.Errorf("%w: %w", errParallelIdentityOneShotTooLarge, err)
		}
		return nil, usage, err
	}
	clusters := filterAutoApplicableParallelIdentityClusters(decoded.Clusters)
	if groupByLocalID != nil {
		filtered := clusters[:0]
		for _, cluster := range clusters {
			group := groupByLocalID[cluster.LocalIDs[0]]
			if group == 0 {
				continue
			}
			sameGroup := true
			for _, id := range cluster.LocalIDs[1:] {
				if groupByLocalID[id] != group {
					sameGroup = false
					break
				}
			}
			if sameGroup {
				filtered = append(filtered, cluster)
			}
		}
		clusters = filtered
	}
	return completeParallelIdentitySingletons(clusters, candidates), usage, nil
}

func filterAutoApplicableParallelIdentityClusters(values []parallelIdentityCluster) []parallelIdentityCluster {
	result := make([]parallelIdentityCluster, 0, len(values))
	for _, value := range values {
		value.LocalIDs = normalizeParallelIdentityLocalIDs(value.LocalIDs)
		if !core.IsAutoApplicableMergeConfidence(value.Confidence) || len(value.LocalIDs) < 2 {
			continue
		}
		result = append(result, value)
	}
	return result
}

func (r *Runtime) resolveParallelIdentityClustersByNameGroups(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, candidates []parallelIdentityCandidate, order episodeorder.Order, oneShotSizeError error, timing *extractionReduceTiming, progressSink func(appextraction.BatchProgress)) ([]parallelIdentityCluster, ai.UsageRequest, error) {
	maxItems := parallelIdentityMaxReduceItems()
	appextraction.ReportStage(progressSink, "planningIdentityGroups")
	groups := parallelIdentityCandidateNameGroups(candidates, maxItems)
	total := 0
	for _, group := range groups {
		if len(group) >= 2 {
			total++
		}
	}
	report := stageCounter(progressSink, "resolvingIdentityGroups", total)
	completed := 0
	clusters := []parallelIdentityCluster{}
	usageParts := []ai.UsageRequest{}
	var resolve func([][]parallelIdentityCandidate, bool, bool) error
	resolve = func(batch [][]parallelIdentityCandidate, recoveringOutput, countOriginalGroups bool) error {
		if len(batch) == 0 {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		markDone := func() {
			if countOriginalGroups && report != nil {
				completed += len(batch)
				report(completed)
			}
		}
		flat := []parallelIdentityCandidate{}
		for _, group := range batch {
			flat = append(flat, group...)
		}
		var groupClusters []parallelIdentityCluster
		var groupUsage ai.UsageRequest
		err := oneShotSizeError
		// A single group containing all candidates would repeat the failed request.
		if len(batch) > 1 || len(flat) != len(candidates) {
			groupClusters, groupUsage, err = r.resolveParallelIdentityClustersRequest(ctx, config, novelID, upToEpisodeIndex, flat, order, recoveringOutput, timing, nil, batch...)
		}
		if groupUsage.Kind != "" {
			usageParts = append(usageParts, groupUsage)
		}
		if err == nil {
			for _, cluster := range groupClusters {
				if len(cluster.LocalIDs) > 1 {
					clusters = append(clusters, cluster)
				}
			}
			markDone()
			return nil
		}
		if errors.Is(err, errReduceOutputRecoveryLimit) {
			timing.skippedComparisonGroups += len(batch)
			markDone()
			return nil
		}
		if !isParallelIdentityOneShotTooLarge(err) {
			return err
		}
		recoveringOutput = recoveringOutput || errors.Is(err, ai.ErrOpenRouterTruncatedResponse)
		if len(batch) > 1 {
			mid := len(batch) / 2
			if err := resolve(batch[:mid], recoveringOutput, countOriginalGroups); err != nil {
				return err
			}
			return resolve(batch[mid:], recoveringOutput, countOriginalGroups)
		}
		if len(flat) == 2 {
			timing.skippedPairs++
			markDone()
			return nil
		}
		// Keep a shared candidate across splits. It is evidence to compare,
		// not a forced merge, so results can only connect through accepted clusters.
		mid := (len(flat) + 1) / 2
		// Both fragments belong to the same original comparison group.
		if err := resolve([][]parallelIdentityCandidate{flat[:mid]}, recoveringOutput, false); err != nil {
			return err
		}
		right := append([]parallelIdentityCandidate{flat[0]}, flat[mid:]...)
		if err := resolve([][]parallelIdentityCandidate{right}, recoveringOutput, false); err != nil {
			return err
		}
		markDone()
		return nil
	}

	// Pack disjoint groups up to the item ceiling, then enforce the exact
	// prompt-token ceiling before sending each request.
	batch := [][]parallelIdentityCandidate{}
	recoveringOutput := errors.Is(oneShotSizeError, ai.ErrOpenRouterTruncatedResponse)
	batchItems := 0
	batchIDs := map[string]bool{}
	for _, group := range groups {
		if len(group) < 2 {
			continue
		}
		overlap := false
		for _, candidate := range group {
			if batchIDs[candidate.LocalID] {
				overlap = true
				break
			}
		}
		if overlap || batchItems+len(group) > maxItems {
			if err := resolve(batch, recoveringOutput, true); err != nil {
				return nil, aggregateParallelIdentityUsage("extraction_identity_resolution", usageParts), err
			}
			batch, batchItems, batchIDs = nil, 0, map[string]bool{}
		}
		batch = append(batch, group)
		batchItems += len(group)
		for _, candidate := range group {
			batchIDs[candidate.LocalID] = true
		}
	}
	if err := resolve(batch, recoveringOutput, true); err != nil {
		return nil, aggregateParallelIdentityUsage("extraction_identity_resolution", usageParts), err
	}
	return completeParallelIdentitySingletons(mergeOverlappingParallelIdentityClusters(clusters), candidates), aggregateParallelIdentityUsage("extraction_identity_resolution", usageParts), nil
}

type parallelIdentityDiscoveredName struct {
	Name         string   `json:"name"`
	Aliases      []string `json:"aliases"`
	EpisodeIndex string   `json:"episodeIndex"`
	Reason       string   `json:"reason"`
}

func (r *Runtime) discoverParallelIdentityNames(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, batches []extractionBatch, progressSink func(appextraction.BatchProgress)) ([]characters.GeneratedCharacter, []ai.UsageRequest, error) {
	if len(batches) == 0 {
		return nil, nil, nil
	}
	type discoveryResult struct {
		RequestIndex int
		Names        []parallelIdentityDiscoveredName
		Usage        ai.UsageRequest
		Err          error
	}
	results := make([]discoveryResult, len(batches))
	appextraction.ReportStage(progressSink, "dispatchingDiscovery")
	concurrency := parallelIdentityLLMConcurrency(config, batches, nil)
	workerSlots := newParallelWorkerSlots(concurrency)
	var sinkMu sync.Mutex
	completedCount := 0
	runErr := runParallelIdentityLLMJobs(ctx, len(batches), concurrency, extractionMemoryAdmissionLimit(config), func(requestCtx context.Context, index int) error {
		workerIndex := <-workerSlots
		defer func() { workerSlots <- workerIndex }()
		batch := batches[index]
		startedAt := time.Now()
		if progressSink != nil {
			sinkMu.Lock()
			progressSink(appextraction.BatchProgress{Phase: "discoveryStart", Batch: batch, WorkerIndex: workerIndex, CompletedBatchCount: completedCount})
			sinkMu.Unlock()
		}
		names, usage, err := r.discoverParallelIdentityNamesForBatch(requestCtx, config, novelID, upToEpisodeIndex, index, batch)
		results[index] = discoveryResult{RequestIndex: index, Names: names, Usage: usage, Err: err}
		if progressSink != nil {
			sinkMu.Lock()
			phase := "discoveryError"
			if err == nil {
				phase = "discoveryComplete"
				completedCount++
			}
			progressSink(appextraction.BatchProgress{
				Phase:                   phase,
				Batch:                   batch,
				WorkerIndex:             workerIndex,
				CompletedBatchCount:     completedCount,
				ElapsedMs:               time.Since(startedAt).Milliseconds(),
				GeneratedCharacterCount: len(names),
			})
			sinkMu.Unlock()
		}
		return err
	})
	appextraction.ReportStage(progressSink, "collectingDiscovery")
	merged := []parallelIdentityDiscoveredName{}
	usageRequests := []ai.UsageRequest{}
	for _, result := range results {
		if result.Usage.Kind != "" {
			result.Usage.RequestIndex = len(usageRequests)
			usageRequests = append(usageRequests, result.Usage)
		}
		for _, item := range result.Names {
			name := strings.TrimSpace(item.Name)
			if name == "" {
				continue
			}
			item.Name = name
			merged = append(merged, item)
		}
	}
	if runErr != nil {
		return nil, usageRequests, runErr
	}
	return discoveredNamesToGeneratedCharacters(merged, upToEpisodeIndex), usageRequests, nil
}

func (r *Runtime) discoverParallelIdentityNamesForBatch(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, requestIndex int, batch extractionBatch) ([]parallelIdentityDiscoveredName, ai.UsageRequest, error) {
	startedAt := time.Now()
	modelBatch, modelUpToEpisodeIndex, modelToActualEpisodeIndex := extractionBatchWithModelEpisodeReferences(batch, upToEpisodeIndex)
	strictResponseFormat := parallelIdentityDiscoveryResponseFormat(modelBatch.EpisodeIndexes...)
	responseFormat := resolveParallelIdentityDiscoveryResponseFormat(ctx, config, modelBatch.EpisodeIndexes)
	systemPrompt := strings.Join([]string{
		"あなたは日本語小説の登場人物名候補を発見するアシスタントです。",
		"本文に登場する人物名、通称、役職名つきの人物呼称だけを抽出してください。",
		"地名、組織名、種族名、一般名詞、説明だけの語は除外してください。",
		"episodeIndexにはbatch内の短い参照値（ep1、ep2など）だけを使用し、元の長いIDや推測した値は出力しないでください。",
		"出力は JSON のみです。",
	}, " ")
	payload := map[string]any{
		"novelId":          novelID,
		"upToEpisodeIndex": modelUpToEpisodeIndex,
		"batch":            extractionBatchPromptPayload(modelBatch),
		"outputContract":   "Return {\"characters\":[{\"name\":\"...\",\"aliases\":[\"...\"],\"episodeIndex\":\"...\",\"reason\":\"...\"}]}.",
	}
	if responseFormat["type"] == "json_object" {
		payload["expectedJSONSchema"] = strictResponseFormat["json_schema"].(map[string]any)["schema"]
	}
	raw, _ := json.MarshalIndent(payload, "", "  ")
	userPrompt := string(raw)
	promptTokens := estimateOpenRouterChatRequestTokens([]ai.ChatMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt},
	}, nil, responseFormat)
	maxTokens, temperature, err := resolveOpenRouterGenerationOptions(ctx, config.APIKey, config.ModelID, config.ProviderOrder, 2048, promptTokens, 0.1)
	if err != nil {
		return nil, ai.UsageRequest{}, err
	}
	var normalized []parallelIdentityDiscoveredName
	result, outputAttempts, err := generateOpenRouterChatWithOutputRetry(ctx, ai.OpenRouterConfig{
		APIKey:            config.APIKey,
		ModelID:           config.ModelID,
		ProviderOrder:     config.ProviderOrder,
		AllowFallbacks:    config.AllowFallbacks,
		RequireParameters: config.RequireParameters,
		ReasoningEffort:   config.ReasoningEffort,
		Temperature:       temperature,
		MaxTokens:         maxTokens,
		ResponseFormat:    responseFormat,
	}, []ai.ChatMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt},
	}, func(result ai.ChatResult) error {
		var decoded []parallelIdentityDiscoveredName
		if contractErr := validateRequiredJSONArrayItems(result.Answer, "characters", []string{"name", "aliases", "episodeIndex", "reason"}); contractErr != nil {
			return contractErr
		}
		if decodeErr := decodeRequiredJSONArray(result.Answer, "characters", &decoded); decodeErr != nil {
			return decodeErr
		}
		for index := range decoded {
			if actualEpisodeIndex, ok := modelToActualEpisodeIndex[strings.TrimSpace(decoded[index].EpisodeIndex)]; ok {
				decoded[index].EpisodeIndex = actualEpisodeIndex
			}
			character := decoded[index]
			if strings.TrimSpace(character.Name) == "" || character.Aliases == nil {
				return errors.New("モデル出力の characters に不正な名前発見項目があります")
			}
		}
		var normalizeErr error
		normalized, normalizeErr = normalizeDiscoveredNamesForBatch(decoded, batch, upToEpisodeIndex)
		return normalizeErr
	})
	status := "ok"
	if err != nil {
		status = "error"
	}
	r.log("parallel_identity_name_discovery_openrouter", startedAt, "status", status, "novelId", novelID, "upToEpisodeIndex", upToEpisodeIndex, "requestIndex", requestIndex, "inputTokens", result.InputTokens, "outputTokens", result.OutputTokens, "totalTokens", result.TotalTokens)
	usage := ai.UsageRequest{}
	if outputAttempts > 0 {
		usage = ai.UsageRequest{
			Kind:         "extraction_name_discovery",
			InputTokens:  result.InputTokens,
			OutputTokens: result.OutputTokens,
			TotalTokens:  result.TotalTokens, Cost: result.Cost,
		}
		usedInputFallback := usage.InputTokens <= 0
		if usage.InputTokens <= 0 {
			usage.InputTokens = promptTokens * outputAttempts
		}
		if usage.TotalTokens <= 0 || usedInputFallback {
			usage.TotalTokens = usage.InputTokens + usage.OutputTokens
		}
	}
	if err != nil {
		return nil, usage, err
	}
	return normalized, usage, nil
}

func resolveParallelIdentityDiscoveryResponseFormat(ctx context.Context, config *store.ResolvedAIGenerationConfig, episodeIndexes []string) map[string]any {
	jsonObject := map[string]any{"type": "json_object"}
	if config == nil || !core.FitsStructuredOutputEpisodeIndexEnum(episodeIndexes) {
		return jsonObject
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	info, ok := ai.LookupOpenRouterModelInfo(lookupCtx, config.APIKey, config.ModelID, config.ProviderOrder)
	cancel()
	if !ok || !info.SupportsParameter("structured_outputs") {
		return jsonObject
	}
	return parallelIdentityDiscoveryResponseFormat(episodeIndexes...)
}

func normalizeDiscoveredNamesForBatch(values []parallelIdentityDiscoveredName, batch extractionBatch, upToEpisodeIndex string) ([]parallelIdentityDiscoveredName, error) {
	allowed := map[string]bool{}
	boundary := ""
	for _, episodeIndex := range append(append([]string{}, batch.EpisodeIndexes...), extractionBatchChunkEpisodeIndexes(batch)...) {
		episodeIndex = strings.TrimSpace(episodeIndex)
		if !isDigitsEpisodeIndex(episodeIndex) {
			continue
		}
		allowed[episodeIndex] = true
		if boundary == "" || batch.TOCPositions.Before(boundary, episodeIndex) {
			boundary = episodeIndex
		}
	}
	if boundary == "" {
		return nil, errors.New("name discovery batch has no valid episode indexes")
	}
	result := make([]parallelIdentityDiscoveredName, len(values))
	for index, value := range values {
		episodeIndex := strings.TrimSpace(value.EpisodeIndex)
		if episodeIndex == "" {
			episodeIndex = boundary
		}
		if !isDigitsEpisodeIndex(episodeIndex) || !allowed[episodeIndex] || (isDigitsEpisodeIndex(upToEpisodeIndex) && !batch.TOCPositions.Within(episodeIndex, upToEpisodeIndex)) {
			return nil, fmt.Errorf("name discovery response contained episodeIndex %q outside the current discovery batch", value.EpisodeIndex)
		}
		value.EpisodeIndex = episodeIndex
		result[index] = value
	}
	return result, nil
}

func extractionBatchChunkEpisodeIndexes(batch extractionBatch) []string {
	result := make([]string, 0, len(batch.Chunks))
	for _, chunk := range batch.Chunks {
		result = append(result, chunk.EpisodeIndex)
	}
	return result
}

func isDigitsEpisodeIndex(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	for _, character := range value {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

func discoveredNamesToGeneratedCharacters(values []parallelIdentityDiscoveredName, fallbackEpisodeIndex string) []characters.GeneratedCharacter {
	generated := make([]characters.GeneratedCharacter, 0, len(values))
	for _, value := range values {
		name := strings.TrimSpace(value.Name)
		if name == "" {
			continue
		}
		episodeIndex := strings.TrimSpace(value.EpisodeIndex)
		if episodeIndex == "" {
			episodeIndex = fallbackEpisodeIndex
		}
		aliases := []characters.GeneratedTextVersion{{Text: name, EpisodeIndex: episodeIndex}}
		for _, alias := range value.Aliases {
			alias = strings.TrimSpace(alias)
			if alias != "" && alias != name {
				aliases = append(aliases, characters.GeneratedTextVersion{Text: alias, EpisodeIndex: episodeIndex})
			}
		}
		character := characters.GeneratedCharacter{
			CanonicalName:               name,
			CanonicalEpisodeIndex:       episodeIndex,
			FirstAppearanceEpisodeIndex: episodeIndex,
			Aliases:                     mergeGeneratedTextVersionLists(aliases),
			NameHistory:                 []characters.GeneratedTextVersion{{Text: name, EpisodeIndex: episodeIndex}},
		}
		if reason := strings.TrimSpace(value.Reason); reason != "" {
			character.SummaryHistory = []characters.GeneratedHistoryVersion{{EpisodeIndex: episodeIndex, Text: reason}}
		}
		generated = append(generated, character)
	}
	return generated
}

type parallelIdentityCorrection struct {
	CharacterID   string   `json:"characterId"`
	CanonicalName string   `json:"canonicalName"`
	Aliases       []string `json:"aliases"`
	Keep          *bool    `json:"keep"`
	Reason        string   `json:"reason"`
}

func (r *Runtime) correctParallelIdentityCharacters(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, generated []characters.GeneratedCharacter, order episodeorder.Order) (corrected []characters.GeneratedCharacter, usage ai.UsageRequest, err error) {
	timing := r.startReduceTiming("parallel_identity_correction", novelID, upToEpisodeIndex, len(generated))
	defer func() { timing.finish(usage, err) }()
	corrected, usage, err = r.correctParallelIdentityCharactersRequest(ctx, config, novelID, upToEpisodeIndex, generated, order, false, timing)
	if err == nil || !isParallelIdentityOneShotTooLarge(err) {
		return corrected, usage, err
	}
	if len(generated) == 1 {
		timing.skipped++
		return generated, usage, nil
	}
	// Do not send the same request again when it already hit a size limit.
	chunkSize := parallelIdentityMaxReduceItems()
	if len(generated) <= chunkSize {
		chunkSize = (len(generated) + 1) / 2
	}
	corrected, chunkUsage, err := r.correctParallelIdentityCharactersInChunks(ctx, config, novelID, upToEpisodeIndex, generated, order, chunkSize, errors.Is(err, ai.ErrOpenRouterTruncatedResponse), timing)
	return corrected, aggregateParallelIdentityUsage("extraction_correction", []ai.UsageRequest{usage, chunkUsage}), err
}

func (r *Runtime) correctParallelIdentityCharactersRequest(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, generated []characters.GeneratedCharacter, order episodeorder.Order, recoveringOutput bool, timing *extractionReduceTiming) ([]characters.GeneratedCharacter, ai.UsageRequest, error) {
	if len(generated) == 0 {
		return generated, ai.UsageRequest{}, nil
	}
	if maxItems := parallelIdentityMaxReduceItems(); len(generated) > maxItems {
		timing.limit(&timing.itemLimits, "item_limit", len(generated))
		return nil, ai.UsageRequest{}, fmt.Errorf("%w for one-shot correction: %d characters exceeds limit %d; use serial or reduce target episodes.", errParallelIdentityOneShotTooLarge, len(generated), maxItems)
	}
	startedAt := time.Now()
	systemPrompt := strings.Join([]string{
		"あなたは日本語小説のキャラクター一覧を最終補正するアシスタントです。",
		"人物でない候補、重複後に残った不要候補、不自然な代表名を補正してください。",
		"本文根拠が弱い候補は keep=false にできます。出力は JSON のみです。",
	}, " ")
	payload := map[string]any{
		"novelId":          novelID,
		"upToEpisodeIndex": upToEpisodeIndex,
		"characters":       correctionCharacterCards(generated, order),
		"outputContract":   "Return {\"characters\":[{\"characterId\":\"...\",\"canonicalName\":\"...\",\"aliases\":[\"...\"],\"keep\":true,\"reason\":\"...\"}]}. Omitted characters are kept unchanged.",
	}
	raw, _ := json.MarshalIndent(payload, "", "  ")
	userPrompt := string(raw)
	responseFormat := parallelIdentityCorrectionResponseFormat()
	promptTokens := estimateOpenRouterChatRequestTokens([]ai.ChatMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt},
	}, nil, responseFormat)
	if maxTokens := parallelIdentityMaxReduceTokens(); promptTokens > maxTokens {
		timing.limit(&timing.promptLimits, "prompt_limit", len(generated))
		return nil, ai.UsageRequest{}, fmt.Errorf("%w for one-shot correction: estimated prompt tokens %d exceeds limit %d; use serial or reduce target episodes.", errParallelIdentityOneShotTooLarge, promptTokens, maxTokens)
	}
	maxTokens, temperature, err := resolveOpenRouterGenerationOptions(ctx, config.APIKey, config.ModelID, config.ProviderOrder, extractionDefaultMaxTokens, promptTokens, 0.1)
	if err != nil {
		if errors.Is(err, errOpenRouterContextTooLarge) {
			timing.limit(&timing.contextLimits, "model_context_limit", len(generated))
			err = fmt.Errorf("%w for correction: %v", errParallelIdentityOneShotTooLarge, err)
		}
		return nil, ai.UsageRequest{}, err
	}
	if maxTokens < extractionMinimumCompletionTokens {
		timing.limit(&timing.contextLimits, "model_context_limit", len(generated))
		return nil, ai.UsageRequest{}, fmt.Errorf("%w: OpenRouter request has only %d output tokens available for correction; at least %d are required", errParallelIdentityOneShotTooLarge, maxTokens, extractionMinimumCompletionTokens)
	}
	if err := timing.admitRequest(recoveringOutput, len(generated)); err != nil {
		return nil, ai.UsageRequest{}, err
	}
	var decoded struct {
		Characters []parallelIdentityCorrection `json:"characters"`
	}
	result, outputAttempts, err := generateOpenRouterChatWithOutputRetry(ctx, ai.OpenRouterConfig{
		APIKey:            config.APIKey,
		ModelID:           config.ModelID,
		ProviderOrder:     config.ProviderOrder,
		AllowFallbacks:    config.AllowFallbacks,
		RequireParameters: config.RequireParameters,
		ReasoningEffort:   config.ReasoningEffort,
		Temperature:       temperature,
		MaxTokens:         maxTokens,
		ResponseFormat:    responseFormat,
	}, []ai.ChatMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt},
	}, func(result ai.ChatResult) error {
		decoded.Characters = nil
		if contractErr := validateRequiredJSONArrayItems(result.Answer, "characters", []string{"characterId", "canonicalName", "aliases", "keep", "reason"}); contractErr != nil {
			return contractErr
		}
		if decodeErr := decodeRequiredJSONArray(result.Answer, "characters", &decoded.Characters); decodeErr != nil {
			return decodeErr
		}
		for _, correction := range decoded.Characters {
			if strings.TrimSpace(correction.CharacterID) == "" || correction.Aliases == nil || correction.Keep == nil {
				return errors.New("モデル出力の characters に不正な補正項目があります")
			}
		}
		return nil
	}, timing.observeRequest(len(generated), 1, promptTokens, maxTokens))
	status := "ok"
	if err != nil {
		status = "error"
	}
	r.log("parallel_identity_correction_openrouter", startedAt, "status", status, "novelId", novelID, "upToEpisodeIndex", upToEpisodeIndex, "characterCount", len(generated), "inputTokens", result.InputTokens, "outputTokens", result.OutputTokens, "totalTokens", result.TotalTokens)
	usage := parallelIdentityUsageFromChatResult("extraction_correction", promptTokens, outputAttempts, result)
	if err != nil {
		if errors.Is(err, ai.ErrOpenRouterTruncatedResponse) {
			timing.limit(&timing.truncated, "truncated_output", len(generated))
			err = fmt.Errorf("%w: %w", errParallelIdentityOneShotTooLarge, err)
		}
		return nil, usage, err
	}
	corrected := applyParallelIdentityCorrections(generated, decoded.Characters, upToEpisodeIndex, order)
	return corrected, usage, nil
}

func parallelIdentityUsageFromChatResult(kind string, promptTokens int, outputAttempts int, result ai.ChatResult) ai.UsageRequest {
	if outputAttempts <= 0 {
		return ai.UsageRequest{}
	}
	usage := ai.UsageRequest{Kind: kind, InputTokens: result.InputTokens, OutputTokens: result.OutputTokens, TotalTokens: result.TotalTokens, Cost: result.Cost}
	usedInputFallback := usage.InputTokens <= 0
	if usage.InputTokens <= 0 {
		usage.InputTokens = promptTokens * outputAttempts
	}
	if usage.TotalTokens <= 0 || usedInputFallback {
		usage.TotalTokens = usage.InputTokens + usage.OutputTokens
	}
	return usage
}

func (r *Runtime) correctParallelIdentityCharactersInChunks(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, generated []characters.GeneratedCharacter, order episodeorder.Order, maxItems int, recoveringOutput bool, timing *extractionReduceTiming) ([]characters.GeneratedCharacter, ai.UsageRequest, error) {
	corrected := make([]characters.GeneratedCharacter, 0, len(generated))
	usageParts := []ai.UsageRequest{}
	for start := 0; start < len(generated); start += maxItems {
		if err := ctx.Err(); err != nil {
			return nil, aggregateParallelIdentityUsage("extraction_correction", usageParts), err
		}
		end := start + maxItems
		if end > len(generated) {
			end = len(generated)
		}
		chunk := generated[start:end]
		chunkCorrected, chunkUsage, err := r.correctParallelIdentityCharactersRequest(ctx, config, novelID, upToEpisodeIndex, chunk, order, recoveringOutput, timing)
		if chunkUsage.Kind != "" {
			usageParts = append(usageParts, chunkUsage)
		}
		if err != nil {
			if errors.Is(err, errReduceOutputRecoveryLimit) {
				timing.skipped += len(chunk)
				corrected = append(corrected, chunk...)
				continue
			}
			if !isParallelIdentityOneShotTooLarge(err) {
				return nil, aggregateParallelIdentityUsage("extraction_correction", usageParts), err
			}
			if len(chunk) == 1 {
				timing.skipped++
				chunkCorrected = chunk
			} else {
				recoveringChunk := recoveringOutput || errors.Is(err, ai.ErrOpenRouterTruncatedResponse)
				left, leftUsage, err := r.correctParallelIdentityCharactersInChunks(ctx, config, novelID, upToEpisodeIndex, chunk[:len(chunk)/2], order, maxItems, recoveringChunk, timing)
				usageParts = append(usageParts, leftUsage)
				if err != nil {
					return nil, aggregateParallelIdentityUsage("extraction_correction", usageParts), err
				}
				right, rightUsage, err := r.correctParallelIdentityCharactersInChunks(ctx, config, novelID, upToEpisodeIndex, chunk[len(chunk)/2:], order, maxItems, recoveringChunk, timing)
				usageParts = append(usageParts, rightUsage)
				if err != nil {
					return nil, aggregateParallelIdentityUsage("extraction_correction", usageParts), err
				}
				chunkCorrected = append(left, right...)
			}
		}
		corrected = append(corrected, chunkCorrected...)
	}
	return corrected, aggregateParallelIdentityUsage("extraction_correction", usageParts), nil
}

func applyParallelIdentityCorrections(generated []characters.GeneratedCharacter, corrections []parallelIdentityCorrection, fallbackEpisodeIndex string, order episodeorder.Order) []characters.GeneratedCharacter {
	correctionByID := map[string]parallelIdentityCorrection{}
	for _, correction := range corrections {
		id := strings.TrimSpace(correction.CharacterID)
		if id != "" {
			correctionByID[id] = correction
		}
	}
	result := []characters.GeneratedCharacter{}
	for _, character := range generated {
		correction, ok := correctionByID[strings.TrimSpace(character.CharacterID)]
		if ok && correction.Keep != nil && !*correction.Keep {
			continue
		}
		if ok {
			if name := strings.TrimSpace(correction.CanonicalName); name != "" {
				episodeIndex := generatedCharacterNameEpisodeIndex(character, name, order)
				if episodeIndex == "" {
					episodeIndex = fallbackEpisodeIndex
				}
				character.CanonicalName = name
				character.CanonicalEpisodeIndex = episodeIndex
				character.NameHistory = mergeGeneratedTextVersionLists(character.NameHistory, []characters.GeneratedTextVersion{{Text: name, EpisodeIndex: episodeIndex}})
			}
			aliases := []characters.GeneratedTextVersion{}
			for _, alias := range correction.Aliases {
				alias = strings.TrimSpace(alias)
				if alias != "" {
					episodeIndex := generatedCharacterNameEpisodeIndex(character, alias, order)
					if episodeIndex == "" {
						episodeIndex = fallbackEpisodeIndex
					}
					aliases = append(aliases, characters.GeneratedTextVersion{Text: alias, EpisodeIndex: episodeIndex})
				}
			}
			character.Aliases = mergeGeneratedTextVersionLists(character.Aliases, aliases)
		}
		result = append(result, character)
	}
	return result
}

func generatedCharacterNameEpisodeIndex(character characters.GeneratedCharacter, name string, order episodeorder.Order) string {
	name = strings.TrimSpace(name)
	best := ""
	consider := func(text string, episodeIndex string) {
		if strings.TrimSpace(text) != name || !isDigitsEpisodeIndex(episodeIndex) {
			return
		}
		if best == "" || order.Before(episodeIndex, best) {
			best = episodeIndex
		}
	}
	consider(character.CanonicalName, character.CanonicalEpisodeIndex)
	for _, versions := range [][]characters.GeneratedTextVersion{character.NameHistory, character.FullNameHistory, character.Aliases} {
		for _, version := range versions {
			consider(version.Text, version.EpisodeIndex)
		}
	}
	return best
}

func correctionCharacterCards(values []characters.GeneratedCharacter, order episodeorder.Order) []map[string]any {
	cards := make([]map[string]any, 0, len(values))
	for _, character := range values {
		cards = append(cards, map[string]any{
			"characterId":                 character.CharacterID,
			"canonicalName":               character.CanonicalName,
			"aliases":                     generatedTextVersionTexts(character.Aliases),
			"firstAppearanceEpisodeIndex": character.FirstAppearanceEpisodeIndex,
			"summary":                     core.LatestGeneratedHistoryText(character.SummaryHistory, order),
			"appearance":                  core.LatestGeneratedHistoryText(character.AppearanceHistory, order),
			"personality":                 core.LatestGeneratedHistoryText(character.PersonalityHistory, order),
		})
	}
	return cards
}

func parallelIdentityCandidateCards(candidates []parallelIdentityCandidate, order episodeorder.Order) []map[string]any {
	cards := make([]map[string]any, 0, len(candidates))
	for _, candidate := range candidates {
		character := candidate.Character
		card := map[string]any{
			"localId":                     candidate.LocalID,
			"source":                      candidate.Source,
			"canonicalName":               character.CanonicalName,
			"aliases":                     generatedTextVersionTexts(character.Aliases),
			"firstAppearanceEpisodeIndex": firstNonEmptySummaryString(character.FirstAppearanceEpisodeIndex, character.CanonicalEpisodeIndex),
			"summary":                     core.LatestGeneratedHistoryText(character.SummaryHistory, order),
			"appearance":                  core.LatestGeneratedHistoryText(character.AppearanceHistory, order),
			"personality":                 core.LatestGeneratedHistoryText(character.PersonalityHistory, order),
		}
		if candidate.BatchIndex > 0 {
			card["batchIndex"] = candidate.BatchIndex
		}
		if character.FullName != nil && strings.TrimSpace(*character.FullName) != "" {
			card["fullName"] = strings.TrimSpace(*character.FullName)
		}
		if character.Gender != nil && strings.TrimSpace(*character.Gender) != "" {
			card["gender"] = strings.TrimSpace(*character.Gender)
		}
		cards = append(cards, card)
	}
	return cards
}

func generatedTextVersionTexts(values []characters.GeneratedTextVersion) []string {
	result := []string{}
	seen := map[string]bool{}
	for _, value := range values {
		text := strings.TrimSpace(value.Text)
		if text == "" || seen[text] {
			continue
		}
		seen[text] = true
		result = append(result, text)
		if len(result) >= 12 {
			break
		}
	}
	return result
}

func isParallelIdentityOneShotTooLarge(err error) bool {
	return errors.Is(err, errParallelIdentityOneShotTooLarge)
}

func aggregateParallelIdentityUsage(kind string, values []ai.UsageRequest) ai.UsageRequest {
	usage := ai.UsageRequest{Kind: kind}
	hasUsage := false
	for _, value := range values {
		if value.Kind == "" {
			continue
		}
		hasUsage = true
		usage.InputTokens += value.InputTokens
		usage.OutputTokens += value.OutputTokens
		usage.TotalTokens += value.TotalTokens
		usage.CachedInputTokens += value.CachedInputTokens
		usage.ReasoningOutputTokens += value.ReasoningOutputTokens
		usage.Cost += value.Cost
	}
	if !hasUsage {
		return ai.UsageRequest{}
	}
	if usage.TotalTokens <= 0 {
		usage.TotalTokens = usage.InputTokens + usage.OutputTokens
	}
	return usage
}

func mergeOverlappingParallelIdentityClusters(clusters []parallelIdentityCluster) []parallelIdentityCluster {
	if len(clusters) < 2 {
		return clusters
	}
	parent := make([]int, len(clusters))
	for index := range parent {
		parent[index] = index
	}
	var find func(int) int
	find = func(index int) int {
		if parent[index] != index {
			parent[index] = find(parent[index])
		}
		return parent[index]
	}
	union := func(a int, b int) {
		rootA := find(a)
		rootB := find(b)
		if rootA != rootB {
			parent[rootB] = rootA
		}
	}

	ownerByLocalID := map[string]int{}
	for index, cluster := range clusters {
		for _, localID := range cluster.LocalIDs {
			localID = strings.TrimSpace(localID)
			if localID == "" {
				continue
			}
			if owner, ok := ownerByLocalID[localID]; ok {
				union(owner, index)
			} else {
				ownerByLocalID[localID] = index
			}
		}
	}

	clusterIndexes := map[int][]int{}
	clusterOrder := []int{}
	for index := range clusters {
		root := find(index)
		if _, ok := clusterIndexes[root]; !ok {
			clusterOrder = append(clusterOrder, root)
		}
		clusterIndexes[root] = append(clusterIndexes[root], index)
	}

	merged := []parallelIdentityCluster{}
	for _, root := range clusterOrder {
		combined := parallelIdentityCluster{}
		seenLocalIDs := map[string]bool{}
		for _, index := range clusterIndexes[root] {
			cluster := clusters[index]
			for _, localID := range cluster.LocalIDs {
				localID = strings.TrimSpace(localID)
				if localID == "" || seenLocalIDs[localID] {
					continue
				}
				seenLocalIDs[localID] = true
				combined.LocalIDs = append(combined.LocalIDs, localID)
			}
			if combined.CanonicalName == "" {
				combined.CanonicalName = strings.TrimSpace(cluster.CanonicalName)
			}
			if cluster.Confidence > combined.Confidence {
				combined.Confidence = cluster.Confidence
			}
			if combined.Reason == "" {
				combined.Reason = strings.TrimSpace(cluster.Reason)
			}
		}
		if len(combined.LocalIDs) > 0 {
			merged = append(merged, combined)
		}
	}
	return merged
}

func parallelIdentityCandidateNameGroups(candidates []parallelIdentityCandidate, maxItems int) [][]parallelIdentityCandidate {
	if len(candidates) == 0 {
		return nil
	}
	if maxItems < 1 {
		maxItems = 1
	}
	parent := make([]int, len(candidates))
	for index := range parent {
		parent[index] = index
	}
	var find func(int) int
	find = func(index int) int {
		if parent[index] != index {
			parent[index] = find(parent[index])
		}
		return parent[index]
	}
	union := func(a int, b int) {
		rootA := find(a)
		rootB := find(b)
		if rootA != rootB {
			parent[rootB] = rootA
		}
	}

	ownerByName := map[string]int{}
	for index, candidate := range candidates {
		for _, key := range parallelIdentityCandidateNameKeys(candidate.Character) {
			if owner, ok := ownerByName[key]; ok {
				union(owner, index)
			} else {
				ownerByName[key] = index
			}
		}
	}

	groupIndexes := map[int][]int{}
	groupOrder := []int{}
	for index := range candidates {
		root := find(index)
		if _, ok := groupIndexes[root]; !ok {
			groupOrder = append(groupOrder, root)
		}
		groupIndexes[root] = append(groupIndexes[root], index)
	}

	groups := [][]parallelIdentityCandidate{}
	for _, root := range groupOrder {
		groups = append(groups, parallelIdentityCandidateComponentGroups(candidates, groupIndexes[root], maxItems)...)
	}
	return groups
}

func parallelIdentityCandidateComponentGroups(candidates []parallelIdentityCandidate, indexes []int, maxItems int) [][]parallelIdentityCandidate {
	if len(indexes) == 0 {
		return nil
	}
	if maxItems < 1 {
		maxItems = 1
	}
	if maxItems == 1 {
		groups := make([][]parallelIdentityCandidate, 0, len(indexes))
		for _, index := range indexes {
			groups = append(groups, []parallelIdentityCandidate{candidates[index]})
		}
		return groups
	}

	anchorIndex := indexes[0]
	for _, index := range indexes {
		if strings.TrimSpace(candidates[index].Character.CharacterID) != "" {
			anchorIndex = index
			break
		}
	}
	if len(indexes) <= maxItems {
		group := make([]parallelIdentityCandidate, 0, len(indexes))
		group = append(group, candidates[anchorIndex])
		for _, index := range indexes {
			if index != anchorIndex {
				group = append(group, candidates[index])
			}
		}
		return [][]parallelIdentityCandidate{group}
	}

	nonAnchorIndexes := make([]int, 0, len(indexes)-1)
	for _, index := range indexes {
		if index != anchorIndex {
			nonAnchorIndexes = append(nonAnchorIndexes, index)
		}
	}
	groups := [][]parallelIdentityCandidate{}
	capacity := maxItems - 1
	for start := 0; start < len(nonAnchorIndexes); start += capacity {
		end := start + capacity
		if end > len(nonAnchorIndexes) {
			end = len(nonAnchorIndexes)
		}
		group := make([]parallelIdentityCandidate, 0, 1+end-start)
		group = append(group, candidates[anchorIndex])
		for _, index := range nonAnchorIndexes[start:end] {
			group = append(group, candidates[index])
		}
		groups = append(groups, group)
	}
	return groups
}

func parallelIdentityCandidateNameKeys(character characters.GeneratedCharacter) []string {
	values := []string{character.CanonicalName}
	if character.FullName != nil {
		values = append(values, *character.FullName)
	}
	for _, fullName := range character.FullNameHistory {
		values = append(values, fullName.Text)
	}
	for _, alias := range character.Aliases {
		values = append(values, alias.Text)
	}
	keys := []string{}
	seen := map[string]bool{}
	for _, value := range values {
		key := normalizeParallelIdentityNameKey(value)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		keys = append(keys, key)
	}
	return keys
}

func normalizeParallelIdentityNameKey(value string) string {
	value = strings.Map(func(r rune) rune {
		if r == '　' || r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, strings.ToLower(strings.TrimSpace(value)))
	return value
}

func completeParallelIdentitySingletons(clusters []parallelIdentityCluster, candidates []parallelIdentityCandidate) []parallelIdentityCluster {
	allowed := map[string]bool{}
	for _, candidate := range candidates {
		localID := strings.TrimSpace(candidate.LocalID)
		if localID != "" {
			allowed[localID] = true
		}
	}

	known := map[string]bool{}
	result := []parallelIdentityCluster{}
	for _, cluster := range clusters {
		localIDs := []string{}
		for _, id := range normalizeParallelIdentityLocalIDs(cluster.LocalIDs) {
			if !allowed[id] || known[id] {
				continue
			}
			known[id] = true
			localIDs = append(localIDs, id)
		}
		if len(localIDs) == 0 {
			continue
		}
		cluster.LocalIDs = localIDs
		result = append(result, cluster)
	}
	for _, candidate := range candidates {
		localID := strings.TrimSpace(candidate.LocalID)
		if localID == "" || known[localID] {
			continue
		}
		result = append(result, parallelIdentityCluster{
			LocalIDs:      []string{localID},
			CanonicalName: candidate.Character.CanonicalName,
			Confidence:    1,
		})
	}
	return result
}

func normalizeParallelIdentityLocalIDs(values []string) []string {
	seen := map[string]bool{}
	result := []string{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

type parallelIdentityInitialState struct {
	TOCPositions          episodeorder.Order
	PersistenceCharacters []characters.GeneratedCharacter
	IdentityMergeEvents   []characters.GeneratedIdentityMergeEvent
}

func buildParallelIdentityGeneratedState(candidates []parallelIdentityCandidate, clusters []parallelIdentityCluster, proposals []core.MergeProposal, allocator *characters.GeneratedCharacterIDAllocator, effectiveEpisodeIndex string, initialStates ...parallelIdentityInitialState) ([]characters.GeneratedCharacter, []characters.GeneratedCharacter, []characters.GeneratedIdentityMergeEvent) {
	var order episodeorder.Order
	raw := []characters.GeneratedCharacter{}
	events := []characters.GeneratedIdentityMergeEvent{}
	if len(initialStates) > 0 {
		order = initialStates[0].TOCPositions
		raw = append(raw, initialStates[0].PersistenceCharacters...)
		events = append(events, initialStates[0].IdentityMergeEvents...)
	}
	rawIndexByStableID := map[string]int{}
	rawIndexByLocalID := map[string]int{}
	for index, character := range raw {
		if stableID := strings.TrimSpace(character.CharacterID); stableID != "" {
			rawIndexByStableID[stableID] = index
		}
	}
	for _, candidate := range candidates {
		stableID := strings.TrimSpace(candidate.Character.CharacterID)
		if stableID != "" {
			if index, ok := rawIndexByStableID[stableID]; ok {
				if candidate.Source != "seed" {
					persistenceCharacter := candidate.Character
					if candidate.HasPersistenceCharacter {
						persistenceCharacter = candidate.PersistenceCharacter
					}
					raw[index] = core.MergeGeneratedCharacter(raw[index], persistenceCharacter, order)
				}
				rawIndexByLocalID[candidate.LocalID] = index
				continue
			}
			rawIndexByStableID[stableID] = len(raw)
		}
		rawIndexByLocalID[candidate.LocalID] = len(raw)
		raw = append(raw, candidate.Character)
	}
	raw = allocator.Assign(raw)
	characterIDByLocalID := map[string]string{}
	for localID, index := range rawIndexByLocalID {
		if index >= 0 && index < len(raw) {
			characterIDByLocalID[localID] = raw[index].CharacterID
		}
	}
	proposalEvents := core.IdentityMergeEventsFromProposals(proposals, effectiveEpisodeIndex, raw)
	events = append(events, parallelIdentityClusterMergeEvents(clusters, characterIDByLocalID, raw, effectiveEpisodeIndex, proposalEvents, order)...)
	events = append(events, proposalEvents...)
	events = core.NormalizeGeneratedIdentityMergeEvents(events)
	generated := core.ApplyIdentityMergeEvents(raw, events, effectiveEpisodeIndex, order)
	return generated, raw, events
}

func parallelIdentityClusterMergeEvents(clusters []parallelIdentityCluster, characterIDByLocalID map[string]string, raw []characters.GeneratedCharacter, effectiveEpisodeIndex string, preferredEvents []characters.GeneratedIdentityMergeEvent, order episodeorder.Order) []characters.GeneratedIdentityMergeEvent {
	events := []characters.GeneratedIdentityMergeEvent{}
	byID := generatedCharacterMapByID(raw)
	preferredTargetsBySource := map[string][]string{}
	for _, event := range preferredEvents {
		preferredTargetsBySource[event.SourceCharacterID] = append(preferredTargetsBySource[event.SourceCharacterID], event.TargetCharacterID)
	}
	for _, cluster := range clusters {
		ids := []string{}
		seen := map[string]bool{}
		for _, localID := range cluster.LocalIDs {
			id := strings.TrimSpace(characterIDByLocalID[localID])
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			ids = append(ids, id)
		}
		if len(ids) < 2 {
			continue
		}
		targetID := parallelIdentityPreferredTargetID(ids, preferredTargetsBySource)
		if targetID == "" {
			targetID = parallelIdentityGeneratedRepresentativeID(byID, ids, order)
		}
		for _, sourceID := range ids {
			if sourceID != targetID {
				events = append(events, characters.GeneratedIdentityMergeEvent{SourceCharacterID: sourceID, TargetCharacterID: targetID, EffectiveEpisodeIndex: effectiveEpisodeIndex})
			}
		}
	}
	return events
}

func parallelIdentityPreferredTargetID(ids []string, targetsBySource map[string][]string) string {
	if len(targetsBySource) == 0 {
		return ""
	}
	allowed := map[string]bool{}
	for _, id := range ids {
		allowed[id] = true
	}
	mergedInto := map[string]string{}
	for _, id := range ids {
		for _, target := range targetsBySource[id] {
			if allowed[target] {
				mergedInto[id] = target
			}
		}
	}
	for _, id := range ids {
		if target := mergedInto[id]; target != "" && mergedInto[target] == "" {
			return target
		}
	}
	return ""
}

func parallelIdentityGeneratedRepresentativeID(byID map[string]characters.GeneratedCharacter, ids []string, order episodeorder.Order) string {
	if len(ids) == 0 {
		return ""
	}
	best := ids[0]
	for _, id := range ids[1:] {
		left, right := byID[id], byID[best]
		diff := order.Compare(firstNonEmptySummaryString(left.FirstAppearanceEpisodeIndex, left.CanonicalEpisodeIndex), firstNonEmptySummaryString(right.FirstAppearanceEpisodeIndex, right.CanonicalEpisodeIndex))
		if diff < 0 || (diff == 0 && id < best) {
			best = id
		}
	}
	return best
}

func applyParallelIdentityCurrentProjectionToPersistence(persistence []characters.GeneratedCharacter, before []characters.GeneratedCharacter, current []characters.GeneratedCharacter, events []characters.GeneratedIdentityMergeEvent, effectiveEpisodeIndex string, order episodeorder.Order) []characters.GeneratedCharacter {
	currentByID := generatedCharacterMapByID(current)
	removedCurrentIDs := map[string]bool{}
	for _, character := range before {
		if _, ok := currentByID[strings.TrimSpace(character.CharacterID)]; !ok {
			removedCurrentIDs[strings.TrimSpace(character.CharacterID)] = true
		}
	}
	mergedInto := map[string]string{}
	for _, event := range core.NormalizeGeneratedIdentityMergeEvents(events) {
		if order.Within(event.EffectiveEpisodeIndex, effectiveEpisodeIndex) {
			mergedInto[event.SourceCharacterID] = event.TargetCharacterID
		}
	}
	resolveTarget := func(id string) string {
		seen := map[string]bool{}
		for mergedInto[id] != "" && !seen[id] {
			seen[id] = true
			id = mergedInto[id]
		}
		return id
	}
	result := make([]characters.GeneratedCharacter, 0, len(persistence))
	for _, raw := range persistence {
		if removedCurrentIDs[resolveTarget(strings.TrimSpace(raw.CharacterID))] {
			continue
		}
		index := len(result)
		result = append(result, raw)
		projected, ok := currentByID[strings.TrimSpace(raw.CharacterID)]
		if !ok {
			continue
		}
		if name := strings.TrimSpace(projected.CanonicalName); name != "" {
			episodeIndex := generatedCharacterNameEpisodeIndex(raw, name, order)
			if episodeIndex == "" {
				episodeIndex = effectiveEpisodeIndex
			}
			result[index].CanonicalName = name
			result[index].CanonicalEpisodeIndex = episodeIndex
			result[index].NameHistory = mergeGeneratedTextVersionLists(append(result[index].NameHistory, characters.GeneratedTextVersion{Text: name, EpisodeIndex: episodeIndex}))
		}
		for _, alias := range projected.Aliases {
			name := strings.TrimSpace(alias.Text)
			if name != "" && generatedCharacterNameEpisodeIndex(raw, name, order) == "" {
				result[index].Aliases = mergeGeneratedTextVersionLists(append(result[index].Aliases, characters.GeneratedTextVersion{Text: name, EpisodeIndex: effectiveEpisodeIndex}))
			}
		}
	}
	return result
}

func extractionConfigWithModel(config *store.ResolvedAIGenerationConfig, modelID string) *store.ResolvedAIGenerationConfig {
	if config == nil {
		return nil
	}
	copied := *config
	if strings.TrimSpace(modelID) != "" {
		copied.ModelID = modelID
	}
	return &copied
}

func extractionNameDiscoveryConfig(config *store.ResolvedAIGenerationConfig) *store.ResolvedAIGenerationConfig {
	if config == nil {
		return nil
	}
	return extractionConfigWithModel(config, config.ExtractionNameDiscoveryModelID)
}

func extractionBatchPromptPayload(batch extractionBatch) map[string]any {
	chunks := make([]map[string]any, 0, len(batch.Chunks))
	for _, chunk := range batch.Chunks {
		chunks = append(chunks, map[string]any{
			"episodeIndex": chunk.EpisodeIndex,
			"title":        chunk.Title,
			"chunkIndex":   chunk.ChunkIndex,
			"chunkCount":   chunk.ChunkCount,
			"text":         truncateRunes(chunk.Text, 6000),
		})
	}
	return map[string]any{
		"batchIndex":     batch.BatchIndex,
		"batchCount":     batch.BatchCount,
		"episodeIndexes": batch.EpisodeIndexes,
		"chunks":         chunks,
	}
}
