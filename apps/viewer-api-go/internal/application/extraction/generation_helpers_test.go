package extraction

import (
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/characters"
	extractdomain "narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/store"

	_ "modernc.org/sqlite"
)

func TestResolvedProfileFields(t *testing.T) {
	config := &store.ResolvedAIGenerationConfig{
		ProfileID:    "profile-1",
		ProfileLabel: "Profile One",
		ModelID:      "openrouter/model-1",
	}
	if got := resolvedProfileID(config); got == nil || *got != "profile-1" {
		t.Fatalf("resolvedProfileID should expose configured profile id: %+v", got)
	}
	if got := resolvedProfileLabel(config); got == nil || *got != "Profile One" {
		t.Fatalf("resolvedProfileLabel should expose configured profile label: %+v", got)
	}
	if got := resolvedModelID(config); got == nil || *got != "openrouter/model-1" {
		t.Fatalf("resolvedModelID should expose configured model id: %+v", got)
	}
	emptyConfig := &store.ResolvedAIGenerationConfig{ProfileID: " ", ProfileLabel: " ", ModelID: " "}
	if resolvedProfileID(nil) != nil || resolvedProfileID(emptyConfig) != nil {
		t.Fatal("resolvedProfileID should omit missing profile ids")
	}
	if resolvedProfileLabel(nil) != nil || resolvedProfileLabel(emptyConfig) != nil {
		t.Fatal("resolvedProfileLabel should omit missing profile labels")
	}
	if resolvedModelID(nil) != nil || resolvedModelID(emptyConfig) != nil {
		t.Fatal("resolvedModelID should omit missing model ids")
	}

}
func TestExtractionInputsFilterFromEpisode(t *testing.T) {
	inputs := Inputs{
		Episodes: []characters.HeuristicEpisode{
			{EpisodeIndex: "1", Text: "一話"},
			{EpisodeIndex: "2", Text: "二話"},
			{EpisodeIndex: "3", Text: "三話"},
		},
		Batches: []extractdomain.Batch{{
			BatchIndex:     1,
			BatchCount:     1,
			EpisodeIndexes: []string{"1", "2", "3"},
			Chunks: []extractdomain.Chunk{
				{EpisodeIndex: "1", Text: "一話"},
				{EpisodeIndex: "2", Text: "二話"},
				{EpisodeIndex: "3", Text: "三話"},
			},
		}},
	}
	filtered := filterInputsFrom(inputs, "2")
	if len(filtered.Episodes) != 2 || filtered.Episodes[0].EpisodeIndex != "2" || len(filtered.Batches) != 1 || len(filtered.Batches[0].Chunks) != 2 {
		t.Fatalf("inputs should keep episodes from the reprocess boundary: %+v", filtered)
	}
	if blank := filterInputsFrom(inputs, " "); len(blank.Episodes) != 3 {
		t.Fatalf("blank reprocess boundary should keep all inputs: %+v", blank)
	}

}
func TestExtractionUsageTokenHelpers(t *testing.T) {
	episodes := []characters.HeuristicEpisode{
		{EpisodeIndex: "1", Text: "alpha beta"},
		{EpisodeIndex: "2", Text: "gamma"},
	}
	if got := heuristicEpisodeIndexes(episodes); len(got) != 2 || got[0] != "1" || got[1] != "2" {
		t.Fatalf("unexpected heuristic episode indexes: %+v", got)
	}

	batches := []extractdomain.Batch{
		{Chunks: []extractdomain.Chunk{{Text: "one two"}, {Text: "three"}}},
		{Chunks: []extractdomain.Chunk{{Text: "four"}}},
	}
	requests := batchUsageRequests(batches)
	if len(requests) != 2 || requests[0].RequestIndex != 0 || requests[1].RequestIndex != 1 {
		t.Fatalf("unexpected usage requests: %+v", requests)
	}
	if got := usageRequestsInputTokens(requests); got <= 0 {
		t.Fatalf("usage input tokens should be estimated: %+v", requests)
	}

	requests = append(requests, ai.UsageRequest{InputTokens: 3, OutputTokens: 4}, ai.UsageRequest{InputTokens: 1, OutputTokens: 2, TotalTokens: 20})
	if got := usageRequestsOutputTokens(requests); got != 6 {
		t.Fatalf("unexpected usage output token total: %d", got)
	}
	if got := usageRequestsTotalTokens(requests); got <= 20 {
		t.Fatalf("usage total tokens should include estimated and explicit totals: %d", got)
	}
}
func TestExtractionBatchUsageRequestsUseBatchCount(t *testing.T) {
	requests := batchUsageRequests([]extractdomain.Batch{
		{BatchIndex: 1, Chunks: []extractdomain.Chunk{{Text: "あいうえ"}, {Text: "かき"}}},
		{BatchIndex: 2, Chunks: []extractdomain.Chunk{{Text: "さしすせそ"}}},
	})
	if len(requests) != 2 || requests[0].RequestIndex != 0 || requests[1].RequestIndex != 1 {
		t.Fatalf("usage requests should follow batches, got %+v", requests)
	}
	if requests[0].InputTokens != extractdomain.TokensFromChars(len([]rune("あいうえ")))+extractdomain.TokensFromChars(len([]rune("かき"))) || requests[1].InputTokens != extractdomain.TokensFromChars(len([]rune("さしすせそ"))) {
		t.Fatalf("usage request tokens should be summed by batch chunks: %+v", requests)
	}
}
func TestGenerationHelpers(t *testing.T) {
	if got := appendUniqueInt([]int{1}, 1); len(got) != 1 || got[0] != 1 {
		t.Fatalf("appendUniqueInt should not duplicate existing values: %+v", got)
	}
	if got := mergeStringSets([]string{"1"}, []string{"", "1", "2"}); len(got) != 2 || got[1] != "2" {
		t.Fatalf("mergeStringSets should skip blanks and duplicates: %+v", got)
	}
	if fingerprint := CheckpointFingerprint(nil, func() {}); fingerprint == "" {
		t.Fatal("CheckpointFingerprint should return a stable fallback hash")
	}

	if allEpisodeIndexesProcessed(nil, []string{"1"}) || allEpisodeIndexesProcessed([]string{"1"}, nil) || allEpisodeIndexesProcessed([]string{"1", "2"}, []string{"1"}) {
		t.Fatal("allEpisodeIndexesProcessed should reject empty or incomplete processed sets")
	}
	if !allEpisodeIndexesProcessed([]string{"1", "2"}, []string{"2", "1"}) {
		t.Fatal("allEpisodeIndexesProcessed should accept complete processed sets regardless of order")
	}

}
func TestExtractionCheckpointFingerprintCompatibility(t *testing.T) {
	config := &store.ResolvedAIGenerationConfig{
		ProfileID:         "default",
		ModelID:           "openrouter/test-model",
		ProviderOrder:     []string{"anthropic", "openai"},
		AllowFallbacks:    true,
		RequireParameters: true,
		SystemPrompt:      testStringPtr("抽出ルール"),
	}
	batches := []extractdomain.Batch{
		{
			BatchIndex:     1,
			BatchCount:     2,
			EpisodeIndexes: []string{"1"},
			Chunks: []extractdomain.Chunk{
				{EpisodeIndex: "1", Title: "第一話", Text: "アリスが村を出る。"},
				{EpisodeIndex: "1", Title: "第一話", Text: "ボブが見送る。"},
			},
		},
		{
			BatchIndex:     2,
			BatchCount:     2,
			EpisodeIndexes: []string{"2"},
			Chunks: []extractdomain.Chunk{
				{EpisodeIndex: "2", Title: "第二話", Text: "アリスが森でボブと再会する。"},
			},
		},
	}
	fingerprint := CheckpointFingerprint(config, CheckpointBatchInputs(batches))
	if fingerprint != "76b40f87eebc8e6cc6e09eaaf412f18ba24007b3" {
		t.Fatalf("checkpoint fingerprint should remain compatible, got %s", fingerprint)
	}
	batches[0].BatchCount = 99
	if changed := CheckpointFingerprint(config, CheckpointBatchInputs(batches)); changed != fingerprint {
		t.Fatalf("checkpoint fingerprint should ignore batch count: before=%s after=%s", fingerprint, changed)
	}
}
func testStringPtr(value string) *string {
	return &value
}
func TestFilterProcessedEpisodes(t *testing.T) {
	inputs := Inputs{
		Episodes: []characters.HeuristicEpisode{
			{EpisodeIndex: "1", Text: "一話"},
			{EpisodeIndex: "2", Text: "二話"},
			{EpisodeIndex: "3", Text: "三話"},
		},
		Batches: []extractdomain.Batch{{
			BatchIndex:     1,
			BatchCount:     1,
			EpisodeIndexes: []string{"1", "2", "3"},
			Chunks: []extractdomain.Chunk{
				{EpisodeIndex: "1", Title: "一話", Text: "一話"},
				{EpisodeIndex: "2", Title: "二話", Text: "二話"},
				{EpisodeIndex: "3", Title: "三話", Text: "三話"},
			},
		}},
	}
	filtered := filterInputsAfter(inputs, "2")
	if len(filtered.Episodes) != 1 || filtered.Episodes[0].EpisodeIndex != "3" || len(filtered.Batches) != 1 || len(filtered.Batches[0].Chunks) != 1 || filtered.Batches[0].Chunks[0].EpisodeIndex != "3" {
		t.Fatalf("filter should keep only episodes after processed index: %+v", filtered)
	}

}

func TestExtractionBatchUsageRequestsMatchMaterializedBatches(t *testing.T) {
	materialized := extractdomain.CreateBatches([]extractdomain.Chunk{{EpisodeIndex: "1", Text: "本文"}}, 100)
	plannedRequests := batchUsageRequests(materialized)

	if len(materialized) == 0 {
		t.Fatalf("summary inputs should include fixture episodes and batches: batches=%+v", materialized)
	}
	for index, batch := range materialized {
		if batch.BatchIndex != index+1 {
			t.Fatalf("batch index should be sequential: %+v", materialized)
		}
		if batch.BatchCount != len(materialized) {
			t.Fatalf("batch count should be the materialized total: %+v", materialized)
		}
	}
	if len(plannedRequests) != len(materialized) {
		t.Fatalf("usage requests should match materialized batches: requests=%+v materialized=%+v", plannedRequests, materialized)
	}
	for index, request := range plannedRequests {
		if request.RequestIndex != index || request.Kind != "extraction_batch" {
			t.Fatalf("usage request should identify the materialized batch: %+v", plannedRequests)
		}
		expectedInputTokens := 0
		for _, chunk := range materialized[index].Chunks {
			expectedInputTokens += extractdomain.TokensFromChars(len([]rune(chunk.Text)))
		}
		if request.InputTokens != expectedInputTokens || request.TotalTokens != expectedInputTokens {
			t.Fatalf("usage request tokens should be derived from batch chunks: request=%+v batch=%+v", request, materialized[index])
		}
	}
	if total := usageRequestsTotalTokens([]ai.UsageRequest{{InputTokens: 2, OutputTokens: 3}}); total != 5 {
		t.Fatalf("usageRequestsTotalTokens should fall back to input + output, got %d", total)
	}
}
