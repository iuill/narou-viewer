package extractionruntime

import (
	"context"
	"errors"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	appextraction "narou-viewer/apps/viewer-api-go/internal/application/extraction"
	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	core "narou-viewer/apps/viewer-api-go/internal/extraction"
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

func (r *Runtime) GenerateParallelIdentity(ctx context.Context, request appextraction.GenerationRequest, initial appextraction.GenerationSeed, checkpoint *appextraction.ParallelCheckpointSession) ([]characters.GeneratedCharacter, extractionGenerationState, []ai.UsageRequest, error) {
	novelID, upToEpisodeIndex, batches := request.NovelID, request.UpToEpisodeIndex, request.Batches
	startedAt := time.Now()
	generated, state, requests, err := r.generateOpenRouterExtractionParallelIdentityWithSeedState(ctx, request, initial, checkpoint)
	status := "ok"
	if err != nil {
		status = "error"
	}
	r.log("parallel_identity", startedAt, "status", status, "novelId", novelID, "upToEpisodeIndex", upToEpisodeIndex, "batchCount", len(batches), "characterCount", len(generated), "requestCount", len(requests))
	return generated, state, requests, err
}

func (r *Runtime) GenerateDiscoveryParallelCorrection(ctx context.Context, request appextraction.GenerationRequest, initial appextraction.GenerationSeed) ([]characters.GeneratedCharacter, extractionGenerationState, []ai.UsageRequest, error) {
	novelID, upToEpisodeIndex, batches := request.NovelID, request.UpToEpisodeIndex, request.Batches
	startedAt := time.Now()
	generated, state, requests, err := r.generateOpenRouterExtractionDiscoveryParallelCorrectionWithSeedState(ctx, request, initial)
	status := "ok"
	if err != nil {
		status = "error"
	}
	r.log("discovery_parallel_correction", startedAt, "status", status, "novelId", novelID, "upToEpisodeIndex", upToEpisodeIndex, "batchCount", len(batches), "characterCount", len(generated), "requestCount", len(requests))
	return generated, state, requests, err
}

func (r *Runtime) generateOpenRouterExtractionParallelIdentityWithSeedState(ctx context.Context, request appextraction.GenerationRequest, initial appextraction.GenerationSeed, checkpoint *appextraction.ParallelCheckpointSession) ([]characters.GeneratedCharacter, extractionGenerationState, []ai.UsageRequest, error) {
	config, novelID, upToEpisodeIndex := request.Config, request.NovelID, request.UpToEpisodeIndex
	batches, progressSink := request.Batches, request.ProgressSink
	seed, seedIdentityMergeEvents, seedTerms, initialUnresolved := initial.Characters, initial.IdentityMergeEvents, initial.Terms, initial.Unresolved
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

func (r *Runtime) generateOpenRouterExtractionDiscoveryParallelCorrectionWithSeedState(ctx context.Context, request appextraction.GenerationRequest, initial appextraction.GenerationSeed) ([]characters.GeneratedCharacter, extractionGenerationState, []ai.UsageRequest, error) {
	config, novelID, upToEpisodeIndex := request.Config, request.NovelID, request.UpToEpisodeIndex
	batches, progressSink := request.Batches, request.ProgressSink
	seed, seedIdentityMergeEvents, seedTerms, initialUnresolved := initial.Characters, initial.IdentityMergeEvents, initial.Terms, initial.Unresolved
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
