package extractionruntime

import (
	"context"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	appextraction "narou-viewer/apps/viewer-api-go/internal/application/extraction"
	"narou-viewer/apps/viewer-api-go/internal/characters"
	core "narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/store"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

func (r *Runtime) generateOpenRouterExtractionParallelIdentity(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, seed []characters.GeneratedCharacter, seedTerms []terms.GeneratedTerm, batches []extractionBatch, progressSink func(appextraction.BatchProgress), initialUnresolved []characters.GeneratedUnresolvedMention) ([]characters.GeneratedCharacter, extractionGenerationState, []ai.UsageRequest, error) {
	return r.generateOpenRouterExtractionParallelIdentityWithSeedState(ctx, appextraction.GenerationRequest{Config: config, NovelID: novelID, UpToEpisodeIndex: upToEpisodeIndex, Batches: batches, ProgressSink: progressSink}, appextraction.GenerationSeed{Characters: seed, Terms: seedTerms, Unresolved: initialUnresolved}, nil)
}
func (r *Runtime) generateOpenRouterExtractionDiscoveryParallelCorrection(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, seed []characters.GeneratedCharacter, seedTerms []terms.GeneratedTerm, batches []extractionBatch, progressSink func(appextraction.BatchProgress), initialUnresolved []characters.GeneratedUnresolvedMention) ([]characters.GeneratedCharacter, extractionGenerationState, []ai.UsageRequest, error) {
	return r.generateOpenRouterExtractionDiscoveryParallelCorrectionWithSeedState(ctx, appextraction.GenerationRequest{Config: config, NovelID: novelID, UpToEpisodeIndex: upToEpisodeIndex, Batches: batches, ProgressSink: progressSink}, appextraction.GenerationSeed{Characters: seed, Terms: seedTerms, Unresolved: initialUnresolved})
}
func (r *Runtime) extractParallelIdentityCandidates(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, knownTerms []terms.GeneratedTerm, batches []extractionBatch, progressSink func(appextraction.BatchProgress), initialUnresolved []characters.GeneratedUnresolvedMention) ([]parallelIdentityCandidate, []terms.GeneratedTerm, []core.MergeProposal, []ai.UsageRequest, []characters.GeneratedUnresolvedMention, error) {
	return r.extractParallelIdentityCandidatesWithKnown(ctx, config, novelID, upToEpisodeIndex, nil, knownTerms, batches, progressSink, initialUnresolved)
}
