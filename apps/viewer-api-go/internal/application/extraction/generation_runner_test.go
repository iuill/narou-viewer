package extraction

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	core "narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/extraction/checkpointstore"
	"narou-viewer/apps/viewer-api-go/internal/store"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

func runnerBatches(indexes ...string) []core.Batch {
	batches := make([]core.Batch, 0, len(indexes))
	for index, episodeIndex := range indexes {
		batches = append(batches, core.Batch{
			BatchIndex:     index + 1,
			BatchCount:     len(indexes),
			EpisodeIndexes: []string{episodeIndex},
			Chunks:         []core.Chunk{{EpisodeIndex: episodeIndex, Title: "第" + episodeIndex + "話", Text: "本文" + episodeIndex}},
		})
	}
	return batches
}

func runnerCheckpointFingerprint(config *store.ResolvedAIGenerationConfig, novelID string, seed []characters.GeneratedCharacter, batches []core.Batch) string {
	allocator := characters.NewGeneratedCharacterIDAllocator(novelID, seed)
	return CheckpointFingerprint(config, CheckpointGenerationInputs(seed, nil, batches, nil, allocator))
}

func parallelRunnerCheckpointFingerprint(config *store.ResolvedAIGenerationConfig, novelID string, seed []characters.GeneratedCharacter, batches []core.Batch) string {
	allocator := characters.NewGeneratedCharacterIDAllocator(novelID, seed)
	inputs := CheckpointGenerationInputs(seed, nil, batches, nil, allocator)
	inputs["strategy"] = GenerationStrategyParallelIdentity
	return CheckpointFingerprint(config, inputs)
}

func TestParallelGenerationRunnerPersistsSuccessfulBatchesAndResumesOnlyMissing(t *testing.T) {
	config := &store.ResolvedAIGenerationConfig{ProfileID: "profile-a", ModelID: "model-a"}
	batches := runnerBatches("1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "13", "14", "15")
	ports := &workflowFakePorts{generateErr: errors.New("batch 14 failed"), generateErrAfter: 13}
	runner := generationRunner{ports: ports}

	_, _, _, err := runner.GenerateParallelIdentityWithCheckpoint(context.Background(), GenerationRequest{Config: config, NovelID: "novel-a", UpToEpisodeIndex: "15", Batches: batches}, GenerationSeed{})
	if !errors.Is(err, ports.generateErr) {
		t.Fatalf("first run error = %v, want %v", err, ports.generateErr)
	}
	if got := len(ports.checkpoint.ParallelBatchResults); got != 13 {
		t.Fatalf("persisted parallel batches = %d, want 13", got)
	}
	if got := len(ports.parallelBatchCalls); got != 13 {
		t.Fatalf("first run provider calls = %d, want 13", got)
	}

	ports.generateErr = nil
	_, _, _, err = runner.GenerateParallelIdentityWithCheckpoint(context.Background(), GenerationRequest{Config: config, NovelID: "novel-a", UpToEpisodeIndex: "15", Batches: batches}, GenerationSeed{})
	if err != nil {
		t.Fatalf("resumed run returned error: %v", err)
	}
	if got := ports.parallelBatchCalls[13:]; !reflect.DeepEqual(got, []int{14, 15}) {
		t.Fatalf("resumed provider batches = %v, want [14 15]", got)
	}
}

func TestParallelGenerationRunnerQuarantinesFingerprintMismatchBeforeProviderCall(t *testing.T) {
	config := &store.ResolvedAIGenerationConfig{ProfileID: "profile-a", ModelID: "model-a"}
	batches := runnerBatches("1")
	ports := &workflowFakePorts{checkpoint: checkpointstore.Checkpoint{
		SchemaVersion: CheckpointSchemaVersion, NovelID: "novel-a", UpToEpisodeIndex: "1",
		GenerationFingerprint: "stale", ParallelStrategy: GenerationStrategyParallelIdentity,
	}}
	_, _, _, err := (generationRunner{ports: ports}).GenerateParallelIdentityWithCheckpoint(context.Background(), GenerationRequest{Config: config, NovelID: "novel-a", UpToEpisodeIndex: "1", Batches: batches}, GenerationSeed{})
	if !checkpointstore.IsIncompatible(err) || !ports.checkpointQuarantined || len(ports.parallelBatchCalls) != 0 {
		t.Fatalf("mismatch should quarantine before provider call: err=%v quarantined=%v calls=%v", err, ports.checkpointQuarantined, ports.parallelBatchCalls)
	}
}

func TestParallelGenerationRunnerReturnsCheckpointSaveError(t *testing.T) {
	expected := errors.New("checkpoint write failed")
	ports := &workflowFakePorts{saveCheckpointErr: expected}
	_, _, _, err := (generationRunner{ports: ports}).GenerateParallelIdentityWithCheckpoint(context.Background(), GenerationRequest{Config: &store.ResolvedAIGenerationConfig{ModelID: "model-a"}, NovelID: "novel-a", UpToEpisodeIndex: "1", Batches: runnerBatches("1")}, GenerationSeed{})
	if !errors.Is(err, expected) || !reflect.DeepEqual(ports.parallelBatchCalls, []int{1}) {
		t.Fatalf("checkpoint save failure = %v, calls=%v", err, ports.parallelBatchCalls)
	}
}

func TestParallelGenerationRunnerQuarantinesStrategyMismatch(t *testing.T) {
	config := &store.ResolvedAIGenerationConfig{ModelID: "model-a"}
	batches := runnerBatches("1")
	ports := &workflowFakePorts{checkpoint: checkpointstore.Checkpoint{
		SchemaVersion: CheckpointSchemaVersion, NovelID: "novel-a", UpToEpisodeIndex: "1",
		GenerationFingerprint: parallelRunnerCheckpointFingerprint(config, "novel-a", nil, batches),
		ParallelStrategy:      GenerationStrategyDiscoveryParallelCorrection,
	}}
	_, _, _, err := (generationRunner{ports: ports}).GenerateParallelIdentityWithCheckpoint(context.Background(), GenerationRequest{Config: config, NovelID: "novel-a", UpToEpisodeIndex: "1", Batches: batches}, GenerationSeed{})
	if !checkpointstore.IsIncompatible(err) || !ports.checkpointQuarantined || ports.checkpointReason != "parallel strategy mismatch" {
		t.Fatalf("strategy mismatch = %v, quarantined=%v reason=%q", err, ports.checkpointQuarantined, ports.checkpointReason)
	}
}

func TestParallelGenerationRunnerReturnsErrorWhenStrategyMismatchQuarantineReturnsNil(t *testing.T) {
	config := &store.ResolvedAIGenerationConfig{ModelID: "model-a"}
	batches := runnerBatches("1")
	ports := &workflowFakePorts{
		checkpoint: checkpointstore.Checkpoint{
			SchemaVersion: CheckpointSchemaVersion, NovelID: "novel-a", UpToEpisodeIndex: "1",
			GenerationFingerprint: parallelRunnerCheckpointFingerprint(config, "novel-a", nil, batches),
			ParallelStrategy:      GenerationStrategyDiscoveryParallelCorrection,
		},
		quarantineReturnsNil: true,
	}
	_, _, _, err := (generationRunner{ports: ports}).GenerateParallelIdentityWithCheckpoint(context.Background(), GenerationRequest{Config: config, NovelID: "novel-a", UpToEpisodeIndex: "1", Batches: batches}, GenerationSeed{})
	if err == nil || !ports.checkpointQuarantined || len(ports.parallelBatchCalls) != 0 {
		t.Fatalf("nil quarantine error must fail closed: err=%v quarantined=%v calls=%v", err, ports.checkpointQuarantined, ports.parallelBatchCalls)
	}
}

func TestParallelGenerationRunnerQuarantinesRuntimeBatchMismatch(t *testing.T) {
	ports := &workflowFakePorts{parallelIncompatible: "parallel batch fingerprint mismatch"}
	_, _, _, err := (generationRunner{ports: ports}).GenerateParallelIdentityWithCheckpoint(context.Background(), GenerationRequest{Config: &store.ResolvedAIGenerationConfig{ModelID: "model-a"}, NovelID: "novel-a", UpToEpisodeIndex: "1", Batches: runnerBatches("1")}, GenerationSeed{})
	if !checkpointstore.IsIncompatible(err) || !ports.checkpointQuarantined || ports.checkpointReason != ports.parallelIncompatible {
		t.Fatalf("runtime mismatch = %v, quarantined=%v reason=%q", err, ports.checkpointQuarantined, ports.checkpointReason)
	}
}

func TestParallelGenerationRunnerReturnsAllocatorError(t *testing.T) {
	expected := errors.New("allocator failed")
	ports := &workflowFakePorts{allocatorErr: expected}
	_, _, _, err := (generationRunner{ports: ports}).GenerateParallelIdentityWithCheckpoint(context.Background(), GenerationRequest{NovelID: "novel-a", UpToEpisodeIndex: "1"}, GenerationSeed{})
	if !errors.Is(err, expected) || ports.parallelCalls != 0 {
		t.Fatalf("allocator failure = %v, parallel calls=%d", err, ports.parallelCalls)
	}
}

func TestGenerationRunnerResumesOnlyUnprocessedBatchesFromCheckpoint(t *testing.T) {
	config := &store.ResolvedAIGenerationConfig{ProfileID: "profile-a", ModelID: "model-a"}
	batches := runnerBatches("1", "2")
	ports := &workflowFakePorts{
		checkpoint: checkpointstore.Checkpoint{
			SchemaVersion:           CheckpointSchemaVersion,
			NovelID:                 "novel-a",
			UpToEpisodeIndex:        "2",
			GenerationFingerprint:   runnerCheckpointFingerprint(config, "novel-a", nil, batches),
			ProcessedEpisodeIndexes: []string{"1"},
			ProcessedBatchIndexes:   []int{1},
			Characters:              []characters.GeneratedCharacter{{CharacterID: "char_a", CanonicalName: "既存", CanonicalEpisodeIndex: "1"}},
		},
	}

	generated, _, usageRequests, err := NewWorkflow(ports).RunOpenRouterWithCheckpoint(context.Background(), GenerationRequest{Config: config, NovelID: "novel-a", UpToEpisodeIndex: "2", Batches: batches}, GenerationSeed{})
	if err != nil {
		t.Fatalf("RunOpenRouterWithCheckpoint returned error: %v", err)
	}
	if ports.generateCalls != 1 || len(usageRequests) != 1 {
		t.Fatalf("runner should call provider only for remaining batch: calls=%d usage=%+v", ports.generateCalls, usageRequests)
	}
	if len(generated) != 2 || !generatedContainsName(generated, "既存") {
		t.Fatalf("runner should keep checkpoint snapshot and append generated delta: %+v", generated)
	}
	if !ports.savedCheckpoint || len(ports.checkpoint.ProcessedBatchIndexes) != 2 {
		t.Fatalf("runner should update checkpoint after remaining batch: %+v", ports.checkpoint)
	}
}

func generatedContainsName(values []characters.GeneratedCharacter, name string) bool {
	for _, value := range values {
		if value.CanonicalName == name {
			return true
		}
	}
	return false
}

func TestGenerationRunnerQuarantinesMismatchedCheckpointWithoutProviderCall(t *testing.T) {
	config := &store.ResolvedAIGenerationConfig{ProfileID: "profile-a", ModelID: "model-a"}
	batches := runnerBatches("1")
	ports := &workflowFakePorts{
		checkpoint: checkpointstore.Checkpoint{
			SchemaVersion:           CheckpointSchemaVersion,
			NovelID:                 "novel-a",
			UpToEpisodeIndex:        "1",
			GenerationFingerprint:   "stale",
			ProcessedEpisodeIndexes: []string{"1"},
			ProcessedBatchIndexes:   []int{1},
			Characters:              []characters.GeneratedCharacter{{CanonicalName: "古い"}},
		},
	}

	generated, _, usageRequests, err := NewWorkflow(ports).RunOpenRouterWithCheckpoint(context.Background(), GenerationRequest{Config: config, NovelID: "novel-a", UpToEpisodeIndex: "1", Batches: batches}, GenerationSeed{})
	if !checkpointstore.IsIncompatible(err) {
		t.Fatalf("RunOpenRouterWithCheckpoint error = %v, want incompatible", err)
	}
	if ports.generateCalls != 0 || len(usageRequests) != 0 || len(generated) != 0 || !ports.checkpointQuarantined {
		t.Fatalf("mismatched checkpoint should stop before provider call: calls=%d usage=%+v generated=%+v quarantined=%v", ports.generateCalls, usageRequests, generated, ports.checkpointQuarantined)
	}
}

func TestGenerationRunnerQuarantinesCheckpointWhenPersistentSeedChanges(t *testing.T) {
	config := &store.ResolvedAIGenerationConfig{ProfileID: "profile-a", ModelID: "model-a"}
	batches := runnerBatches("2")
	oldSeed := []characters.GeneratedCharacter{{CharacterID: "char_old", CanonicalName: "古い人物", CanonicalEpisodeIndex: "1", FirstAppearanceEpisodeIndex: "1"}}
	newSeed := []characters.GeneratedCharacter{{CharacterID: "char_new", CanonicalName: "更新後の人物", CanonicalEpisodeIndex: "1", FirstAppearanceEpisodeIndex: "1"}}
	ports := &workflowFakePorts{
		checkpoint: checkpointstore.Checkpoint{
			SchemaVersion:           CheckpointSchemaVersion,
			NovelID:                 "novel-a",
			UpToEpisodeIndex:        "2",
			GenerationFingerprint:   runnerCheckpointFingerprint(config, "novel-a", oldSeed, batches),
			ProcessedEpisodeIndexes: []string{"2"},
			ProcessedBatchIndexes:   []int{1},
			Characters:              oldSeed,
		},
	}

	generated, _, _, err := NewWorkflow(ports).RunOpenRouterWithCheckpoint(context.Background(), GenerationRequest{Config: config, NovelID: "novel-a", UpToEpisodeIndex: "2", Batches: batches}, GenerationSeed{Characters: newSeed})
	if !checkpointstore.IsIncompatible(err) || ports.generateCalls != 0 || len(generated) != 0 || !ports.checkpointQuarantined {
		t.Fatalf("changed seed must quarantine stale checkpoint before generation: calls=%d generated=%+v quarantined=%v err=%v", ports.generateCalls, generated, ports.checkpointQuarantined, err)
	}
}

func TestGenerationRunnerKeepsCompletedCheckpointWhenLaterBatchFails(t *testing.T) {
	config := &store.ResolvedAIGenerationConfig{ProfileID: "profile-a", ModelID: "model-a"}
	ports := &workflowFakePorts{
		generateErr:      errors.New("provider failed"),
		generateErrAfter: 1,
	}

	_, _, usageRequests, err := NewWorkflow(ports).RunOpenRouterWithCheckpoint(context.Background(), GenerationRequest{Config: config, NovelID: "novel-a", UpToEpisodeIndex: "2", Batches: runnerBatches("1", "2")}, GenerationSeed{})
	if err == nil {
		t.Fatal("RunOpenRouterWithCheckpoint should return provider error")
	}
	if len(usageRequests) != 2 {
		t.Fatalf("runner should preserve all attempted batch usage on failure: %+v", usageRequests)
	}
	if !ports.savedCheckpoint || len(ports.checkpoint.ProcessedBatchIndexes) != 1 || ports.checkpoint.ProcessedBatchIndexes[0] != 1 {
		t.Fatalf("runner should keep checkpoint through last completed batch: %+v", ports.checkpoint)
	}
}

func TestGenerationRunnerPreviewDoesNotSaveCheckpointAndEmitsProgress(t *testing.T) {
	config := &store.ResolvedAIGenerationConfig{ProfileID: "profile-a", ModelID: "model-a"}
	ports := &workflowFakePorts{}
	progress := []BatchProgress{}

	_, _, usageRequests, err := NewWorkflow(ports).RunOpenRouterPreview(context.Background(), GenerationRequest{Config: config, NovelID: "novel-a", UpToEpisodeIndex: "1", Batches: runnerBatches("1"), ProgressSink: func(value BatchProgress) {
		progress = append(progress, value)
	}}, GenerationSeed{})
	if err != nil {
		t.Fatalf("RunOpenRouterPreview returned error: %v", err)
	}
	if ports.savedCheckpoint {
		t.Fatalf("preview runner should not save checkpoint: %+v", ports.checkpoint)
	}
	if len(usageRequests) != 1 {
		t.Fatalf("preview runner should collect usage: %+v", usageRequests)
	}
	if len(progress) != 2 || progress[0].Phase != "start" || progress[1].Phase != "complete" {
		t.Fatalf("progress should be start then complete: %+v", progress)
	}
}

func TestGenerationRunnerAggregatesLogicalBatchTimingAcrossRuntimeFragments(t *testing.T) {
	batch := core.Batch{
		BatchIndex:     1,
		BatchCount:     1,
		EpisodeIndexes: []string{"1", "2"},
		Chunks: []core.Chunk{
			{EpisodeIndex: "1", Text: "本文1"},
			{EpisodeIndex: "2", Text: "本文2"},
		},
	}
	results := []BatchResult{
		{
			Delta: core.Delta{
				NewCharacters: []characters.GeneratedCharacter{{CanonicalName: "アリス", CanonicalEpisodeIndex: "1", FirstAppearanceEpisodeIndex: "1"}},
				Terms:         []terms.GeneratedTerm{{Term: "魔導院", DescriptionHistory: []terms.HistoryVersion{{EpisodeIndex: "1", Text: "王都にある。"}}}},
			},
			Usage: ai.UsageRequest{Kind: "extraction_batch", TotalTokens: 10},
		},
		{
			Delta: core.Delta{
				NewCharacters: []characters.GeneratedCharacter{{CanonicalName: "ボブ", CanonicalEpisodeIndex: "2", FirstAppearanceEpisodeIndex: "2"}},
				Terms:         []terms.GeneratedTerm{{Term: "白銀騎士団", DescriptionHistory: []terms.HistoryVersion{{EpisodeIndex: "2", Text: "騎士団。"}}}},
			},
			Usage: ai.UsageRequest{Kind: "extraction_batch", TotalTokens: 12},
		},
	}
	for _, preview := range []bool{false, true} {
		name := "checkpoint"
		if preview {
			name = "preview"
		}
		t.Run(name, func(t *testing.T) {
			ports := &workflowFakePorts{runtimeBatchChunkLimit: 1, generateBatchResults: results}
			progress := []BatchProgress{}
			var err error
			if preview {
				_, _, _, err = NewWorkflow(ports).RunOpenRouterPreview(context.Background(), GenerationRequest{Config: &store.ResolvedAIGenerationConfig{}, NovelID: "novel-a", UpToEpisodeIndex: "2", Batches: []core.Batch{batch}, ProgressSink: func(value BatchProgress) {
					progress = append(progress, value)
				}}, GenerationSeed{})
			} else {
				_, _, _, err = NewWorkflow(ports).RunOpenRouterWithCheckpoint(context.Background(), GenerationRequest{Config: &store.ResolvedAIGenerationConfig{}, NovelID: "novel-a", UpToEpisodeIndex: "2", Batches: []core.Batch{batch}, ProgressSink: func(value BatchProgress) {
					if value.Phase != "" {
						progress = append(progress, value)
					}
				}}, GenerationSeed{})
			}
			if err != nil {
				t.Fatalf("runner returned error: %v", err)
			}
			if len(progress) != 3 || progress[0].Phase != "start" || progress[1].Phase != "start" || progress[2].Phase != "complete" {
				t.Fatalf("progress phases = %+v, want start,start,complete", progress)
			}
			complete := progress[2]
			if len(complete.Batch.Chunks) != 2 || len(complete.Batch.EpisodeIndexes) != 2 || complete.GeneratedCharacterCount != 2 || complete.GeneratedTermCount != 2 || complete.MergedCharacterCount != 2 || complete.MergedTermCount != 2 {
				t.Fatalf("logical batch timing was not aggregated: %+v", complete)
			}
		})
	}
}

func TestGenerationRunnerStoresMergeProposalAsTimedIdentityEvent(t *testing.T) {
	seed := []characters.GeneratedCharacter{
		{CharacterID: "char_black", CanonicalName: "黒騎士", CanonicalEpisodeIndex: "1", FirstAppearanceEpisodeIndex: "1"},
		{CharacterID: "char_alice", CanonicalName: "アリス", CanonicalEpisodeIndex: "2", FirstAppearanceEpisodeIndex: "2"},
	}
	ports := &workflowFakePorts{generateBatchResults: []BatchResult{{
		Delta: core.Delta{MergeProposals: []core.MergeProposal{{SourceCharacterID: "char_black", TargetCharacterID: "char_alice", Confidence: 1}}},
		Usage: ai.UsageRequest{Kind: "extraction_batch", TotalTokens: 10},
	}}}
	batch := core.Batch{BatchIndex: 1, BatchCount: 1, EpisodeIndexes: []string{"20"}, Chunks: []core.Chunk{{EpisodeIndex: "20", Text: "黒騎士の正体はアリス。"}}}
	generated, state, _, err := NewWorkflow(ports).RunOpenRouterWithCheckpoint(context.Background(), GenerationRequest{Config: &store.ResolvedAIGenerationConfig{}, NovelID: "novel-a", UpToEpisodeIndex: "20", Batches: []core.Batch{batch}}, GenerationSeed{Characters: seed})
	if err != nil {
		t.Fatalf("RunOpenRouterWithCheckpoint returned error: %v", err)
	}
	if len(generated) != 1 || len(state.PersistenceCharacters) != 2 || len(state.IdentityMergeEvents) != 1 || state.IdentityMergeEvents[0].EffectiveEpisodeIndex != "20" {
		t.Fatalf("timed identity state = generated:%+v state:%+v", generated, state)
	}
	if len(ports.checkpoint.Characters) != 2 || len(ports.checkpoint.IdentityMergeEvents) != 1 {
		t.Fatalf("checkpoint did not preserve raw identities and merge event: %+v", ports.checkpoint)
	}
}

func TestGenerationRunnerReturnsAllocatorAndPlanningErrors(t *testing.T) {
	config := &store.ResolvedAIGenerationConfig{ProfileID: "profile-a", ModelID: "model-a"}
	if _, _, _, err := NewWorkflow(&workflowFakePorts{allocatorErr: errors.New("allocator failed")}).RunOpenRouterWithCheckpoint(context.Background(), GenerationRequest{Config: config, NovelID: "novel-a", UpToEpisodeIndex: "1", Batches: runnerBatches("1")}, GenerationSeed{}); err == nil {
		t.Fatal("checkpoint runner should return allocator errors")
	}
	if _, _, _, err := NewWorkflow(&workflowFakePorts{planErr: errors.New("planning failed")}).RunOpenRouterPreview(context.Background(), GenerationRequest{Config: config, NovelID: "novel-a", UpToEpisodeIndex: "1", Batches: runnerBatches("1")}, GenerationSeed{}); err == nil {
		t.Fatal("preview runner should return planning errors")
	}
}

func TestGenerationRunnerSmallHelpers(t *testing.T) {
	if allEpisodeIndexesProcessed(nil, []string{"1"}) {
		t.Fatal("empty episode indexes should not be treated as processed")
	}
	if allEpisodeIndexesProcessed([]string{"1"}, nil) {
		t.Fatal("empty processed indexes should not cover a batch")
	}
	if allEpisodeIndexesProcessed([]string{"1", "2"}, []string{"1"}) {
		t.Fatal("partial processed indexes should not cover a batch")
	}
	if !allEpisodeIndexesProcessed([]string{"1", "2"}, []string{"2", "1"}) {
		t.Fatal("processed indexes should cover all batch episodes independent of order")
	}
	if values := appendUniqueInt([]int{1}, 1); len(values) != 1 {
		t.Fatalf("appendUniqueInt should not append duplicates: %+v", values)
	}
	if values := mergeStringSets([]string{"1"}, []string{"", "1", "2"}); len(values) != 2 || values[1] != "2" {
		t.Fatalf("mergeStringSets should skip blanks and duplicates: %+v", values)
	}
	checkpoint := NormalizeCheckpoint(checkpointstore.Checkpoint{})
	if checkpoint.Characters == nil || checkpoint.PendingUnresolvedMentions == nil || checkpoint.IssuedCharacterIDs == nil || checkpoint.RetiredCharacterIDs == nil || checkpoint.IdentityMergeEvents == nil {
		t.Fatalf("NormalizeCheckpoint should initialize slices: %+v", checkpoint)
	}
	if fingerprint := CheckpointFingerprint(&store.ResolvedAIGenerationConfig{SystemPrompt: testString("prompt")}, func() {}); fingerprint == "" {
		t.Fatal("CheckpointFingerprint should fall back to a stable hash for unmarshalable extra")
	}
}

func TestWorkflowNilRunnerEntryPointsReturnEmptyResults(t *testing.T) {
	if generated, state, usage, err := (*Workflow)(nil).RunOpenRouterWithCheckpoint(context.Background(), GenerationRequest{NovelID: "novel-a", UpToEpisodeIndex: "1"}, GenerationSeed{}); err != nil || generated != nil || len(state.UnresolvedMentions) != 0 || usage != nil {
		t.Fatalf("nil checkpoint runner result = generated:%+v state:%+v usage:%+v err:%v", generated, state, usage, err)
	}
	if generated, state, usage, err := (*Workflow)(nil).RunOpenRouterPreview(context.Background(), GenerationRequest{NovelID: "novel-a", UpToEpisodeIndex: "1"}, GenerationSeed{}); err != nil || generated != nil || len(state.UnresolvedMentions) != 0 || usage != nil {
		t.Fatalf("nil preview runner result = generated:%+v state:%+v usage:%+v err:%v", generated, state, usage, err)
	}
}

func testString(value string) *string {
	return &value
}

func TestReorderedCheckpointResumesAndRejectsChangedTOC(t *testing.T) {
	const first, middle, last = "9223372036854775808", "10", "2"
	for _, strategy := range []string{GenerationStrategySerial, GenerationStrategyParallelIdentity} {
		t.Run(strategy, func(t *testing.T) {
			batches := runnerBatches(first, middle, last)
			order := episodeorder.FromIDs([]string{first, middle, last})
			for i := range batches {
				batches[i].TOCPositions = order
			}
			config := &store.ResolvedAIGenerationConfig{ProfileID: "fixture", ModelID: "fixture-model"}
			generationErr := errors.New("interrupted after first batch")
			ports := &workflowFakePorts{generateErr: generationErr, generateErrAfter: 1}
			runner := generationRunner{ports: ports}
			run := func(batches []core.Batch) error {
				if strategy == GenerationStrategyParallelIdentity {
					_, _, _, err := runner.GenerateParallelIdentityWithCheckpoint(t.Context(), GenerationRequest{Config: config, NovelID: "fixture", UpToEpisodeIndex: last, Batches: batches}, GenerationSeed{})
					return err
				}
				_, _, _, err := runner.GenerateWithCheckpoint(t.Context(), GenerationRequest{Config: config, NovelID: "fixture", UpToEpisodeIndex: last, Batches: batches}, GenerationSeed{})
				return err
			}
			if err := run(batches); !errors.Is(err, generationErr) {
				t.Fatalf("expected interrupted generation, got %v", err)
			}
			saved := ports.checkpoint
			ports.generateErr = nil
			ports.generateCalls = 0
			ports.parallelBatchCalls = nil
			if err := run(batches); err != nil {
				t.Fatalf("resume: %v", err)
			}
			if strategy == GenerationStrategyParallelIdentity {
				if !reflect.DeepEqual(ports.parallelBatchCalls, []int{2, 3}) {
					t.Fatalf("parallel replayed saved batches: %v", ports.parallelBatchCalls)
				}
			} else if ports.generateCalls != 2 {
				t.Fatalf("serial replayed saved batches: %d calls", ports.generateCalls)
			}
			ports.checkpoint = saved
			ports.generateCalls = 0
			ports.parallelBatchCalls = nil
			newOrder := episodeorder.FromIDs([]string{middle, first, last})
			for i := range batches {
				batches[i].TOCPositions = newOrder
			}
			if err := run(batches); !checkpointstore.IsIncompatible(err) || !ports.checkpointQuarantined ||
				ports.generateCalls != 0 || len(ports.parallelBatchCalls) != 0 {
				t.Fatalf("changed TOC reused a checkpoint or called the provider: %v", err)
			}
		})
	}
}

func TestParallelGenerationRunnerResumesWhenFallbackModelsChange(t *testing.T) {
	config := &store.ResolvedAIGenerationConfig{ProfileID: "profile-a", ModelID: "model-a"}
	batches := runnerBatches("1", "2")
	ports := &workflowFakePorts{generateErr: errors.New("unrecoverable batch"), generateErrAfter: 1}
	runner := generationRunner{ports: ports}
	run := func() error {
		_, _, _, err := runner.GenerateParallelIdentityWithCheckpoint(context.Background(), GenerationRequest{Config: config, NovelID: "novel-a", UpToEpisodeIndex: "2", Batches: batches}, GenerationSeed{})
		return err
	}
	if err := run(); !errors.Is(err, ports.generateErr) || len(ports.checkpoint.ParallelBatchResults) != 1 {
		t.Fatalf("want one saved batch after first run: %v", err)
	}
	config.ExtractionFallbackModelID = "test/alternate-1"
	config.ExtractionFallbackModel2ID = "test/alternate-2"
	ports.generateErr = nil
	ports.parallelBatchCalls = nil
	if err := run(); err != nil || !reflect.DeepEqual(ports.parallelBatchCalls, []int{2}) {
		t.Fatalf("want only the missing batch after changing fallback models: calls=%v err=%v", ports.parallelBatchCalls, err)
	}
}
