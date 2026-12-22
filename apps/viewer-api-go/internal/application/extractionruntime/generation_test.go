package extractionruntime

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	appextraction "narou-viewer/apps/viewer-api-go/internal/application/extraction"
	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	extractdomain "narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/extraction/checkpointstore"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
	"narou-viewer/apps/viewer-api-go/internal/extractiontest"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/store"
	"narou-viewer/apps/viewer-api-go/internal/terms"
	"narou-viewer/apps/viewer-api-go/internal/viewerfixture"
)

func TestRuntimeErrors(t *testing.T) {
	server := NewRuntime(RuntimeDependencies{StateDir: t.TempDir()})

	if err := server.RecordUsage(ai.UsageRun{}); err != nil {
		t.Fatalf("nil store usage recorder should be a no-op: %v", err)
	}

	blockedServer := NewRuntime(RuntimeDependencies{StateDir: t.TempDir()})
	blockedPath := blockedServer.CheckpointPath("novel-1", "1")
	if err := os.MkdirAll(filepath.Dir(blockedPath), 0o755); err != nil {
		t.Fatalf("mkdir blocked checkpoint dir: %v", err)
	}
	if err := os.Mkdir(blockedPath, 0o755); err != nil {
		t.Fatalf("mkdir checkpoint path blocker: %v", err)
	}
	if err := blockedServer.SaveCheckpoint("novel-1", "1", checkpointstore.Checkpoint{
		SchemaVersion:    appextraction.CheckpointSchemaVersion,
		NovelID:          "novel-1",
		UpToEpisodeIndex: "1",
	}); err == nil {
		t.Fatal("SaveCheckpoint should fail when target path is a directory")
	}

	dataDir := viewerfixture.New(t)
	libraryService := viewerfixture.Library(dataDir)
	withLibrary := NewRuntime(RuntimeDependencies{StateDir: filepath.Join(dataDir, "state"), Library: libraryService})
	novels, err := libraryService.ListNovels(context.Background())
	if err != nil || len(novels.Novels) != 1 {
		t.Fatalf("list fixture novels: novels=%+v err=%v", novels, err)
	}

	if title := withLibrary.NovelTitle(context.Background(), novels.Novels[0].NovelID); title == nil || *title != "Fixture Novel" {
		t.Fatalf("NovelTitle should resolve fixture title: %v", title)
	}
	if title := withLibrary.NovelTitle(context.Background(), "missing"); title != nil {
		t.Fatalf("NovelTitle should return nil for missing novels: %v", title)
	}
	generationInputs, err := withLibrary.LoadInputs(context.Background(), novels.Novels[0].NovelID, "1", 10, 10, "", nil)
	if err != nil || len(generationInputs.Episodes) != 1 || generationInputs.Episodes[0].EpisodeIndex != "1" || len(generationInputs.Batches) == 0 {
		t.Fatalf("strict summary inputs should load fixture body: inputs=%+v err=%v", generationInputs, err)
	}
	if _, err := withLibrary.LoadInputs(context.Background(), "missing", "1", 10, 10, "", nil); err == nil {
		t.Fatal("strict summary inputs should reject missing novels")
	}
	if inputs, err := (&Runtime{}).LoadInputs(context.Background(), "novel-1", "1", 10, 10, "", nil); err != nil || len(inputs.Episodes) != 0 || len(inputs.Batches) != 0 {
		t.Fatalf("nil-library strict summary inputs should be empty without error: inputs=%+v err=%v", inputs, err)
	}

}
func TestGenerateAndSaveExtractionDirectBranches(t *testing.T) {
	dataDir := viewerfixture.New(t)
	stateStore := store.New(dataDir)
	if err := stateStore.Initialize(); err != nil {
		t.Fatalf("initialize store: %v", err)
	}
	server := NewRuntime(RuntimeDependencies{StateDir: filepath.Join(dataDir, "state"), UsageDBPath: filepath.Join(dataDir, "state", "ai_usage.sqlite"), Library: viewerfixture.Library(dataDir), Settings: stateStore})
	novelID := library.NovelID(library.Work{ID: 1, Site: "syosetu", SiteWorkID: "n1234"})

	preview, err := server.PreparePreview(context.Background(), novelID, "1", nil)
	if err != nil {
		t.Fatalf("PreparePreview returned error: %v", err)
	}
	if indexes := preview.Preview.Batches[0].EpisodeIndexes; len(indexes) != 1 || indexes[0] != "1" || len(preview.Preview.Batches) != 1 {
		t.Fatalf("unexpected prompt preview: %+v", preview)
	}
	emptyPreview, err := (&Runtime{}).PreparePreview(context.Background(), novelID, "1", nil)
	if err != nil {
		t.Fatalf("nil-library PreparePreview returned error: %v", err)
	}
	if len(emptyPreview.Preview.Batches) != 0 {
		t.Fatalf("nil-library prompt preview should be empty: %+v", emptyPreview)
	}

	if _, err := server.GenerateAndSave(context.Background(), novelID, "1", nil, "", nil); err != nil {
		t.Fatalf("heuristic generateAndSaveExtraction returned error: %v", err)
	}
	heuristic, ok, err := characters.LoadSummaryForEpisodes(server.stateDir, novelID, "1", []string{"1"})
	if err != nil || !ok || heuristic.Status != "ready" {
		t.Fatalf("heuristic summary should be readable: ok=%v summary=%+v err=%v", ok, heuristic, err)
	}
	heuristicPreview, err := server.GeneratePreview(context.Background(), novelID, "1", nil, "", nil, []string{"1"}, nil)
	if err != nil || heuristicPreview.ProcessedUpToEpisodeIndex == nil {
		t.Fatalf("heuristic preview should be built without touching state profiles: preview=%+v err=%v", heuristicPreview, err)
	}

	if _, err := stateStore.PutAIGenerationPreferredMode("llm"); err != nil {
		t.Fatalf("PutAIGenerationPreferredMode returned error: %v", err)
	}
	if _, err := server.GenerateAndSave(context.Background(), novelID, "1", nil, "", nil); err == nil {
		t.Fatal("disabled generateAndSaveExtraction should fail")
	}
	if _, err := server.GeneratePreview(context.Background(), novelID, "1", nil, "", nil, []string{"1"}, nil); err == nil {
		t.Fatal("disabled generateExtractionPreview should fail")
	}
	afterDisabled, ok, err := characters.LoadSummaryForEpisodes(server.stateDir, novelID, "1", []string{"1"})
	if err != nil || !ok || afterDisabled.Status != heuristic.Status || len(afterDisabled.Characters) != len(heuristic.Characters) {
		t.Fatalf("disabled summary should leave existing summary unchanged: ok=%v summary=%+v err=%v", ok, afterDisabled, err)
	}
}
func TestGenerateAndSaveExtractionPreservesOpenRouterTokenUsage(t *testing.T) {
	t.Setenv("AI_GENERATION_SETTINGS_MASTER_PASSPHRASE", "test-passphrase")
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": testExtractionResponseContent("アリス", "OpenRouter summary")}}},
			"usage":   map[string]any{"prompt_tokens": 21, "completion_tokens": 8, "total_tokens": 29, "cost": 0.125},
		})
	}))
	defer provider.Close()
	t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)

	dataDir := viewerfixture.New(t)
	if err := os.Remove(filepath.Join(dataDir, "state", "ai_usage.sqlite")); err != nil {
		t.Fatalf("remove ai usage fixture: %v", err)
	}
	stateStore := store.New(dataDir)
	if err := stateStore.Initialize(); err != nil {
		t.Fatalf("initialize store: %v", err)
	}
	modelID := "openrouter/auto"
	if _, err := stateStore.PutAIGenerationSettings(store.AIGenerationSettingsUpdate{
		PreferredMode: testStringPtr("llm"),
		SharedProviders: &store.AISharedProvidersInput{
			OpenRouter: store.AIProviderCredentialInput{APIKey: testStringPtr("sk-summary-secret"), APIKeySet: true},
		},
		ProfilesSet: true,
		Profiles: []store.AIProfileInput{{
			ID:          "default",
			Label:       "Default",
			Provider:    "openrouter",
			Credentials: store.AIProfileCredentialsInput{Source: "shared"},
			ModelID:     &modelID,
		}},
	}); err != nil {
		t.Fatalf("put AI settings: %v", err)
	}
	server := NewRuntime(RuntimeDependencies{StateDir: filepath.Join(dataDir, "state"), UsageDBPath: filepath.Join(dataDir, "state", "ai_usage.sqlite"), Library: viewerfixture.Library(dataDir), Settings: stateStore})
	novelID := library.NovelID(library.Work{ID: 1, Site: "syosetu", SiteWorkID: "n1234"})
	_ = os.Remove(extractiondb.Path(filepath.Join(dataDir, "state"), novelID))

	if _, err := server.GenerateAndSave(context.Background(), novelID, "1", nil, "", nil); err != nil {
		t.Fatalf("generateAndSaveExtraction returned error: %v", err)
	}
	usage, ok, err := ai.LoadUsage(server.usageDBPath)
	if err != nil || !ok || len(usage.Runs) != 1 {
		t.Fatalf("usage run should be saved: ok=%v usage=%+v err=%v", ok, usage, err)
	}
	run := usage.Runs[0]
	if run.InputTokens != 21 || run.OutputTokens != 8 || run.TotalTokens != 29 {
		t.Fatalf("usage run should preserve provider token counts: %+v", run)
	}
	detail, ok, err := ai.LoadUsageRun(server.usageDBPath, run.RunID)
	if err != nil || !ok {
		t.Fatalf("usage run detail should be readable: ok=%v run=%+v err=%v", ok, run, err)
	}
	if detail.TotalCost != 0.125 || detail.RequestCount != 1 || len(detail.Requests) != 1 || detail.Requests[0].InputTokens != 21 || detail.Requests[0].OutputTokens != 8 || detail.Requests[0].TotalTokens != 29 {
		t.Fatalf("usage request should preserve provider token counts: run=%+v detail=%+v", run, detail)
	}
}
func extractionGenerationFingerprint(config *store.ResolvedAIGenerationConfig, novelID string, seed []characters.GeneratedCharacter, seedTerms []terms.GeneratedTerm, batches []extractdomain.Batch, unresolved []characters.GeneratedUnresolvedMention) string {
	allocator := characters.NewGeneratedCharacterIDAllocator(novelID, seed)
	inputs := appextraction.CheckpointGenerationInputs(seed, seedTerms, batches, unresolved, allocator)
	return appextraction.CheckpointFingerprint(config, inputs)
}
func TestExtractionBatchBudgetUsesModelContext(t *testing.T) {
	if got := extractdomain.TokensFromChars(0); got != 0 {
		t.Fatalf("zero chars should map to zero tokens, got %d", got)
	}
	if got := extractdomain.TokensFromChars(5); got != 5 {
		t.Fatalf("character token estimate should be conservative for Japanese text, got %d", got)
	}
	nilBudget := resolveExtractionBatchBudget(context.Background(), nil, 12001)
	if nilBudget.MaxTextChars != 12001 || nilBudget.MaxTextTokens != 12001 {
		t.Fatalf("nil config should use fallback char and token budget: %+v", nilBudget)
	}
	placeholderBudget := resolveExtractionBatchBudget(context.Background(), &store.ResolvedAIGenerationConfig{
		APIKey:  "sk-test-budget",
		ModelID: "openrouter/budget-model",
	}, 12000)
	if placeholderBudget.MaxTextChars != 12000 || placeholderBudget.MaxTextTokens != 12000 {
		t.Fatalf("placeholder credentials should keep fallback budget: %+v", placeholderBudget)
	}

	modelID := "openrouter/budget-model"
	smallModelID := "openrouter/small-budget-model"
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			t.Fatalf("unexpected model metadata request: path=%s query=%s", r.URL.Path, r.URL.RawQuery)
		}
		switch r.URL.Query().Get("q") {
		case modelID:
			_, _ = w.Write([]byte(`{
				"data": [{
					"id": "openrouter/budget-model",
					"context_length": 128000,
					"top_provider": {
						"context_length": 128000,
						"max_completion_tokens": 16000
					}
				}]
			}`))
		case smallModelID:
			_, _ = w.Write([]byte(`{
				"data": [{
					"id": "openrouter/small-budget-model",
					"context_length": 2600,
					"top_provider": {
						"context_length": 2600
					}
				}]
			}`))
		default:
			t.Fatalf("unexpected model metadata query: %s", r.URL.RawQuery)
		}
	}))
	defer provider.Close()
	t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)

	config := &store.ResolvedAIGenerationConfig{APIKey: "dummy-openrouter-key-realish-budget", ModelID: modelID}
	budget := resolveExtractionBatchBudget(context.Background(), config, 12000)
	if budget.MaxTextTokens <= extractdomain.TokensFromChars(12000) || budget.MaxTextChars != 0 {
		t.Fatalf("model context should expand token batch budget: %+v", budget)
	}

	smallBudget := resolveExtractionBatchBudget(context.Background(), &store.ResolvedAIGenerationConfig{
		APIKey:  "dummy-openrouter-key-realish-small-budget",
		ModelID: smallModelID,
	}, 12000)
	if smallBudget.MaxTextChars != 12000 || smallBudget.MaxTextTokens != 12000 {
		t.Fatalf("too-small model context should keep fallback budget: %+v", smallBudget)
	}

	t.Setenv("EXTRACTION_MAX_BATCH_TOKENS", "1234")
	budget = resolveExtractionBatchBudget(context.Background(), config, 12000)
	if budget.MaxTextTokens != 1234 || budget.MaxTextChars != 0 {
		t.Fatalf("explicit token budget should win: %+v", budget)
	}
}
func TestExtractionRuntimeBatchesAccountForKnownCharacters(t *testing.T) {
	knownCharacters := []characters.GeneratedCharacter{{
		CanonicalName: "既知人物",
		Summary:       testStringPtr(strings.Repeat("既知情報", 220)),
	}}
	batch := extractdomain.Batch{
		BatchIndex:     1,
		BatchCount:     1,
		EpisodeIndexes: []string{"1", "2"},
		Chunks: []extractdomain.Chunk{
			{EpisodeIndex: "1", Title: "第一話", Text: strings.Repeat("前半", 40)},
			{EpisodeIndex: "2", Title: "第二話", Text: strings.Repeat("後半", 40)},
		},
	}
	config := &store.ResolvedAIGenerationConfig{APIKey: "dummy-openrouter-key-realish-known", ModelID: "openrouter/known-character-context"}
	single := extractdomain.RuntimeBatch(batch, []extractdomain.Chunk{batch.Chunks[0]})
	singleTokens := prepareExtractionRequest(&store.ResolvedAIGenerationConfig{}, "novel-1", "2", knownCharacters, nil, single, nil).PromptTokens
	contextLength := singleTokens + extractionMinimumCompletionTokens + 320
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(fmt.Sprintf(`{
			"data": [{
				"id": "openrouter/known-character-context",
				"context_length": %d,
				"top_provider": {
					"context_length": %d,
					"max_completion_tokens": 2048
				}
			}]
		}`, contextLength, contextLength)))
	}))
	defer provider.Close()
	t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)

	runtimeBatches, err := planTestBatches(context.Background(), config, "novel-1", "2", knownCharacters, batch)
	if err != nil {
		t.Fatalf("extractionRuntimeBatches returned error: %v", err)
	}
	if len(runtimeBatches) != 2 || len(runtimeBatches[0].Chunks) != 1 || len(runtimeBatches[1].Chunks) != 1 {
		t.Fatalf("known characters should force a too-large later batch to split: %+v", runtimeBatches)
	}
}
func TestNextExtractionRuntimeBatchReturnsRemainingWhenCandidateOverflows(t *testing.T) {
	batch := extractdomain.Batch{
		BatchIndex:     1,
		BatchCount:     1,
		EpisodeIndexes: []string{"1", "2"},
		Chunks: []extractdomain.Chunk{
			{EpisodeIndex: "1", Title: "第一話", Text: strings.Repeat("前半", 80)},
			{EpisodeIndex: "2", Title: "第二話", Text: strings.Repeat("後半", 1000)},
		},
	}
	single := extractdomain.RuntimeBatch(batch, []extractdomain.Chunk{batch.Chunks[0]})
	singleTokens := prepareExtractionRequest(&store.ResolvedAIGenerationConfig{}, "novel-1", "2", nil, nil, single, nil).PromptTokens
	modelID := "openrouter/next-runtime-context"
	contextLength := singleTokens + extractionMinimumCompletionTokens + 1000
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(fmt.Sprintf(`{
			"data": [{
				"id": %q,
				"context_length": %d,
				"top_provider": {
					"context_length": %d,
					"max_completion_tokens": 2048
				}
			}]
		}`, modelID, contextLength, contextLength)))
	}))
	defer provider.Close()
	t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)

	runtimeBatch, remaining, err := (&Runtime{}).nextRuntimeBatch(context.Background(), &store.ResolvedAIGenerationConfig{
		APIKey:  "dummy-openrouter-key-realish-next-runtime",
		ModelID: modelID,
	}, "novel-1", "2", nil, nil, batch, batch.Chunks, nil)
	if err != nil {
		t.Fatalf("nextRuntimeBatch returned error: %v", err)
	}
	if len(runtimeBatch.Chunks) != 1 || runtimeBatch.Chunks[0].EpisodeIndex != "1" {
		t.Fatalf("first fitting chunk should be returned: %+v", runtimeBatch)
	}
	if len(remaining) != 1 || remaining[0].EpisodeIndex != "2" {
		t.Fatalf("overflowing chunk should remain for the next request: %+v", remaining)
	}
}
func TestNextExtractionRuntimeBatchSplitsOversizedFirstChunk(t *testing.T) {
	chunk := extractdomain.Chunk{EpisodeIndex: "1", Title: "第一話", Text: strings.Repeat("長文", 220)}
	trailing := extractdomain.Chunk{EpisodeIndex: "2", Title: "第二話", Text: "続き"}
	batch := extractdomain.Batch{
		BatchIndex:     1,
		BatchCount:     1,
		EpisodeIndexes: []string{"1", "2"},
		Chunks:         []extractdomain.Chunk{chunk, trailing},
	}
	half := chunk
	half.Text = string([]rune(chunk.Text)[:len([]rune(chunk.Text))/2])
	halfBatch := extractdomain.RuntimeBatch(batch, []extractdomain.Chunk{half})
	halfTokens := prepareExtractionRequest(&store.ResolvedAIGenerationConfig{}, "novel-1", "2", nil, nil, halfBatch, nil).PromptTokens
	modelID := "openrouter/next-runtime-split-context"
	contextLength := halfTokens + extractionMinimumCompletionTokens + 320
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(fmt.Sprintf(`{
			"data": [{
				"id": %q,
				"context_length": %d,
				"top_provider": {
					"context_length": %d,
					"max_completion_tokens": 2048
				}
			}]
		}`, modelID, contextLength, contextLength)))
	}))
	defer provider.Close()
	t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)

	runtimeBatch, remaining, err := (&Runtime{}).nextRuntimeBatch(context.Background(), &store.ResolvedAIGenerationConfig{
		APIKey:  "dummy-openrouter-key-realish-next-runtime-split",
		ModelID: modelID,
	}, "novel-1", "2", nil, nil, batch, batch.Chunks, nil)
	if err != nil {
		t.Fatalf("nextRuntimeBatch returned error: %v", err)
	}
	if len(runtimeBatch.Chunks) != 1 || runtimeBatch.Chunks[0].EpisodeIndex != "1" || runtimeBatch.Chunks[0].Text == chunk.Text {
		t.Fatalf("oversized first chunk should be split before sending: %+v", runtimeBatch)
	}
	if len(remaining) < 2 || remaining[len(remaining)-1].EpisodeIndex != "2" {
		t.Fatalf("split remainder and trailing chunks should remain: %+v", remaining)
	}
}
func TestExtractionRuntimeBatchesSmallBranches(t *testing.T) {
	emptyBatch := extractdomain.Batch{BatchIndex: 1, BatchCount: 1}
	emptyResult, err := planTestBatches(context.Background(), nil, "novel-1", "1", nil, emptyBatch)
	if err != nil || len(emptyResult) != 1 {
		t.Fatalf("empty runtime batch should pass through: result=%+v err=%v", emptyResult, err)
	}
	batch := extractdomain.Batch{
		BatchIndex:     1,
		BatchCount:     1,
		EpisodeIndexes: []string{"1"},
		Chunks:         []extractdomain.Chunk{{EpisodeIndex: "1", Title: "第一話", Text: "あ"}},
	}
	nilConfigResult, err := planTestBatches(context.Background(), nil, "novel-1", "1", nil, batch)
	if err != nil || len(nilConfigResult) != 1 {
		t.Fatalf("nil config runtime batch should pass through: result=%+v err=%v", nilConfigResult, err)
	}

	modelID := "openrouter/tiny-single-chunk-context"
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(fmt.Sprintf(`{
			"data": [{
				"id": %q,
				"context_length": 32,
				"top_provider": {
					"context_length": 32,
					"max_completion_tokens": 16
				}
			}]
		}`, modelID)))
	}))
	defer provider.Close()
	t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)
	_, err = planTestBatches(context.Background(), &store.ResolvedAIGenerationConfig{
		APIKey:  "dummy-openrouter-key-realish-tiny-single",
		ModelID: modelID,
	}, "novel-1", "1", nil, batch)
	if err == nil || !strings.Contains(err.Error(), "cannot fit in model context") {
		t.Fatalf("unsplittable single-rune chunk should return a clear error, got %v", err)
	}
}
func TestExtractionRuntimeBatchesSplitOversizedSingleChunk(t *testing.T) {
	chunk := extractdomain.Chunk{EpisodeIndex: "1", Title: "第一話", Text: strings.Repeat("長文", 220)}
	batch := extractdomain.Batch{
		BatchIndex:     1,
		BatchCount:     1,
		EpisodeIndexes: []string{"1"},
		Chunks:         []extractdomain.Chunk{chunk},
	}
	half := chunk
	half.Text = string([]rune(chunk.Text)[:len([]rune(chunk.Text))/2])
	halfBatch := extractdomain.RuntimeBatch(batch, []extractdomain.Chunk{half})
	halfTokens := prepareExtractionRequest(&store.ResolvedAIGenerationConfig{}, "novel-1", "1", nil, nil, halfBatch, nil).PromptTokens
	contextLength := halfTokens + extractionMinimumCompletionTokens + 320
	modelID := "openrouter/single-chunk-context"
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(fmt.Sprintf(`{
			"data": [{
				"id": %q,
				"context_length": %d,
				"top_provider": {
					"context_length": %d,
					"max_completion_tokens": 2048
				}
			}]
		}`, modelID, contextLength, contextLength)))
	}))
	defer provider.Close()
	t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)

	runtimeBatches, err := planTestBatches(context.Background(), &store.ResolvedAIGenerationConfig{
		APIKey:  "dummy-openrouter-key-realish-single-chunk",
		ModelID: modelID,
	}, "novel-1", "1", nil, batch)
	if err != nil {
		t.Fatalf("extractionRuntimeBatches returned error: %v", err)
	}
	if len(runtimeBatches) < 2 {
		t.Fatalf("oversized single chunk should be split into smaller runtime batches: %+v", runtimeBatches)
	}
}
func TestRebatchExtractionInputsUsesResolvedBudget(t *testing.T) {
	inputs := appextraction.Inputs{
		Batches: []extractdomain.Batch{{
			BatchIndex:     1,
			BatchCount:     1,
			EpisodeIndexes: []string{"1", "2", "3"},
			Chunks: []extractdomain.Chunk{
				{EpisodeIndex: "1", Title: "第一話", Text: "１２３４５６７８"},
				{EpisodeIndex: "2", Title: "第二話", Text: "１２３４５６７８"},
				{EpisodeIndex: "3", Title: "第三話", Text: "１２３４５６７８"},
			},
		}},
	}
	t.Setenv("EXTRACTION_MAX_BATCH_TOKENS", "90")
	rebatched := (&Runtime{}).RebatchInputs(context.Background(), inputs, &store.ResolvedAIGenerationConfig{
		APIKey:  "dummy-openrouter-key-realish-rebatch",
		ModelID: "openrouter/rebatch-model",
	}, 12000, nil)
	if len(rebatched.Batches) != 2 || len(rebatched.Batches[0].Chunks) != 2 || rebatched.Batches[0].BatchCount != 2 {
		t.Fatalf("rebatch should rebuild batch indexes from token budget: %+v", rebatched.Batches)
	}
}
func TestOpenRouterExtractionUsesModelMaxCompletionTokens(t *testing.T) {
	chatRequests := 0
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/models":
			_, _ = w.Write([]byte(`{
				"data": [{
					"id": "openrouter/test-model",
					"context_length": 128000,
					"top_provider": {
						"context_length": 128000,
						"max_completion_tokens": 16384
					}
				}]
			}`))
		case "/chat/completions":
			chatRequests++
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode OpenRouter request: %v", err)
			}
			if body["max_tokens"] != float64(16384) {
				t.Fatalf("character summary should use model max completion tokens: %+v", body)
			}
			_, _ = w.Write([]byte(`{
				"choices": [{"message": {"content": "{\"processedUpToEpisodeIndex\":\"1\",\"newCharacters\":[{\"canonicalName\":{\"text\":\"アリス\",\"episodeIndex\":\"1\"},\"fullName\":null,\"fullNameHistory\":[],\"gender\":null,\"genderHistory\":[],\"firstAppearanceEpisodeIndex\":\"1\",\"aliases\":[],\"appearanceHistory\":[],\"personalityHistory\":[],\"summaryHistory\":[{\"text\":\"人物\",\"episodeIndex\":\"1\"}]}],\"characterUpdates\":[],\"mergeProposals\":[],\"unresolvedMentions\":[],\"terms\":[]}"}}],
				"usage": {"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15}
			}`))
		default:
			t.Fatalf("unexpected OpenRouter path: %s", r.URL.Path)
		}
	}))
	defer provider.Close()
	t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)

	server := NewRuntime(RuntimeDependencies{StateDir: t.TempDir()})
	config := &store.ResolvedAIGenerationConfig{APIKey: "dummy-openrouter-key-realish-summary", ModelID: "openrouter/test-model"}
	batch := extractdomain.Batch{
		BatchIndex:     1,
		BatchCount:     1,
		EpisodeIndexes: []string{"1"},
		Chunks:         []extractdomain.Chunk{{EpisodeIndex: "1", Title: "一話", Text: "アリスが現れた。"}},
	}
	if _, err := server.GenerateBatch(context.Background(), appextraction.GenerationRequest{Config: config, NovelID: "novel-1", UpToEpisodeIndex: "1"}, appextraction.GenerationSeed{}, batch); err != nil {
		t.Fatalf("generateOpenRouterExtractionBatch returned error: %v", err)
	}
	if chatRequests != 1 {
		t.Fatalf("expected one chat request, got %d", chatRequests)
	}
}
func TestOpenRouterExtractionUsesDeltaCandidatesAndStableIDMerges(t *testing.T) {
	modelID := "openrouter/character-delta-candidates"
	chatRequests := 0
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/models":
			_, _ = w.Write([]byte(fmt.Sprintf(`{
				"data": [{
					"id": %q,
					"context_length": 128000,
					"top_provider": {
						"context_length": 128000,
						"max_completion_tokens": 4096
					}
				}]
			}`, modelID)))
		case "/chat/completions":
			chatRequests++
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode OpenRouter request: %v", err)
			}
			messages := body["messages"].([]any)
			userContent := messages[1].(map[string]any)["content"].(string)
			var prompt map[string]any
			if err := json.Unmarshal([]byte(userContent), &prompt); err != nil {
				t.Fatalf("decode prompt JSON: %v", err)
			}
			if _, exists := prompt["knownCharacters"]; exists {
				t.Fatalf("delta prompt should not send full knownCharacters payload: %+v", prompt)
			}
			episodes := prompt["episodes"].([]any)
			if len(episodes) != 1 || episodes[0].(map[string]any)["episodeIndex"] != "ep1" {
				t.Fatalf("prompt should contain only the requested runtime episode: %+v", episodes)
			}
			candidates := prompt["candidateCharacters"].([]any)
			if len(candidates) != 1 {
				t.Fatalf("prompt should send compact relevant candidates: %+v", prompt)
			}
			candidate := candidates[0].(map[string]any)
			if candidate["characterId"] != "char_seed" || candidate["displayName"] != "アリス" {
				t.Fatalf("candidate card should preserve stable id and display name: %+v", candidate)
			}
			_, _ = w.Write([]byte(`{
				"choices": [{"message": {"content": "{\"processedUpToEpisodeIndex\":\"2\",\"newCharacters\":[{\"canonicalName\":{\"text\":\"クレア\",\"episodeIndex\":\"2\"},\"fullName\":null,\"fullNameHistory\":[],\"gender\":null,\"genderHistory\":[],\"firstAppearanceEpisodeIndex\":\"2\",\"aliases\":[{\"text\":\"クレア\",\"episodeIndex\":\"2\"}],\"appearanceHistory\":[],\"personalityHistory\":[],\"summaryHistory\":[{\"episodeIndex\":\"2\",\"text\":\"新たに同行する。\"}]}],\"characterUpdates\":[{\"characterId\":\"char_seed\",\"canonicalName\":null,\"fullName\":null,\"fullNameHistory\":[],\"gender\":null,\"genderHistory\":[],\"firstAppearanceEpisodeIndex\":null,\"aliases\":[{\"text\":\"アリス\",\"episodeIndex\":\"2\"}],\"appearanceHistory\":[],\"personalityHistory\":[],\"summaryHistory\":[{\"episodeIndex\":\"2\",\"text\":\"クレアを案内する。\"}]}],\"mergeProposals\":[],\"unresolvedMentions\":[],\"terms\":[]}"}}],
				"usage": {"prompt_tokens": 20, "completion_tokens": 6, "total_tokens": 26}
			}`))
		default:
			t.Fatalf("unexpected OpenRouter path: %s", r.URL.Path)
		}
	}))
	defer provider.Close()
	t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)

	server := NewRuntime(RuntimeDependencies{StateDir: t.TempDir()})
	config := &store.ResolvedAIGenerationConfig{APIKey: "dummy-openrouter-key-realish-delta", ModelID: modelID}
	seed := []characters.GeneratedCharacter{{
		CharacterID:                 "char_seed",
		CanonicalName:               "アリス",
		CanonicalEpisodeIndex:       "1",
		FirstAppearanceEpisodeIndex: "1",
		Aliases:                     []characters.GeneratedTextVersion{{Text: "アリス", EpisodeIndex: "1"}},
		SummaryHistory:              []characters.GeneratedHistoryVersion{{EpisodeIndex: "1", Text: "旅の案内役。"}},
	}}
	batches := []extractdomain.Batch{{
		BatchIndex:     1,
		BatchCount:     1,
		EpisodeIndexes: []string{"2"},
		Chunks:         []extractdomain.Chunk{{EpisodeIndex: "2", Title: "二話", Text: "アリスはクレアを案内した。"}},
	}}
	generated, _, usageRequests, err := server.Workflow().RunOpenRouterPreview(context.Background(), appextraction.GenerationRequest{Config: config, NovelID: "novel-1", UpToEpisodeIndex: "2", Batches: batches}, appextraction.GenerationSeed{Characters: seed})
	if err != nil {
		t.Fatalf("generateOpenRouterExtraction returned error: %v", err)
	}
	if chatRequests != 1 || len(usageRequests) != 1 || usageRequests[0].InputTokens != 20 || usageRequests[0].OutputTokens != 6 {
		t.Fatalf("delta generation should make one tracked request: calls=%d usage=%+v", chatRequests, usageRequests)
	}
	if len(generated) != 2 {
		t.Fatalf("delta generation should merge seed and new characters: %+v", generated)
	}
	if generated[0].CharacterID != "char_seed" || generated[0].CanonicalName != "アリス" || len(generated[0].SummaryHistory) != 2 {
		t.Fatalf("character update should merge into the stable seed id: %+v", generated[0])
	}
	if generated[1].CanonicalName != "クレア" || generated[1].CharacterID == "" || generated[1].CharacterID == "char_seed" {
		t.Fatalf("new character should receive a separate stable id: %+v", generated[1])
	}
}
func TestExtractionGenerationSeedFiltersAlreadyProcessedEpisodes(t *testing.T) {
	dataDir := t.TempDir()
	server := NewRuntime(RuntimeDependencies{StateDir: filepath.Join(dataDir, "state")})
	if err := extractiontest.SaveGeneratedSummary(server.stateDir, "novel-1", "2", []characters.GeneratedCharacter{{
		CharacterID:                 "char_existing",
		CanonicalName:               "アリス",
		CanonicalEpisodeIndex:       "1",
		FirstAppearanceEpisodeIndex: "1",
		SummaryHistory:              []characters.GeneratedHistoryVersion{{EpisodeIndex: "2", Text: "既存生成済み。"}},
	}}); err != nil {
		t.Fatalf("save existing generated summary: %v", err)
	}
	if err := extractiontest.SaveGeneratedTerms(server.stateDir, "novel-1", "2", []terms.GeneratedTerm{}, nil, nil); err != nil {
		t.Fatalf("save existing generated terms: %v", err)
	}
	seed, _, processed, ok, err := server.LoadGenerationSeed("novel-1", "4")
	if err != nil || !ok || processed == nil || *processed != "2" || len(seed) != 1 || seed[0].CharacterID != "char_existing" {
		t.Fatalf("LoadGenerationSeed should return reusable seed: ok=%v processed=%v seed=%+v err=%v", ok, processed, seed, err)
	}
	coveredSeed, _, processed, ok, err := server.LoadGenerationSeed("novel-1", "1")
	if err != nil || !ok || processed == nil || *processed != "2" || len(coveredSeed) != 1 {
		t.Fatalf("generation seed beyond request should cover earlier requests: ok=%v processed=%v seed=%+v err=%v", ok, processed, coveredSeed, err)
	}

}
func TestExtractionPreviewReusesCoveredGeneratedSummaryWithoutOpenRouter(t *testing.T) {
	t.Setenv("AI_GENERATION_SETTINGS_MASTER_PASSPHRASE", "test-passphrase")
	providerCalls := 0
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerCalls++
		t.Fatalf("OpenRouter should not be called for an already covered character summary: %s", r.URL.Path)
	}))
	defer provider.Close()
	t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)

	dataDir := viewerfixture.New(t)
	reader := viewerfixture.Reader("1", "2")
	novelID := library.NovelID(library.Work{ID: 1, Site: "syosetu", SiteWorkID: "n1234"})
	stateStore := store.New(dataDir)
	if err := stateStore.Initialize(); err != nil {
		t.Fatalf("initialize store: %v", err)
	}
	modelID := "openrouter/covered-summary"
	if _, err := stateStore.PutAIGenerationSettings(store.AIGenerationSettingsUpdate{
		PreferredMode: testStringPtr("llm"),
		SharedProviders: &store.AISharedProvidersInput{
			OpenRouter: store.AIProviderCredentialInput{APIKey: testStringPtr("sk-summary-secret"), APIKeySet: true},
		},
		ProfilesSet: true,
		Profiles: []store.AIProfileInput{{
			ID:          "default",
			Label:       "Default",
			Provider:    "openrouter",
			Credentials: store.AIProfileCredentialsInput{Source: "shared"},
			ModelID:     &modelID,
		}},
	}); err != nil {
		t.Fatalf("put AI settings: %v", err)
	}
	server := NewRuntime(RuntimeDependencies{StateDir: filepath.Join(dataDir, "state"), UsageDBPath: filepath.Join(dataDir, "state", "ai_usage.sqlite"), Library: library.NewServiceWithFetcher(filepath.Join(dataDir, "novel-fetcher"), reader), Settings: stateStore})
	toc, err := server.library.GetToc(t.Context(), novelID)
	if err != nil || toc == nil || len(toc.Episodes) != 2 {
		t.Fatalf("load fixture TOC: %+v, %v", toc, err)
	}
	if err := extractiontest.SaveGeneratedSummaryWithEpisodes(server.stateDir, novelID, "2", []characters.GeneratedCharacter{{
		CharacterID:                 "char_existing",
		CanonicalName:               "アリス",
		CanonicalEpisodeIndex:       "1",
		FirstAppearanceEpisodeIndex: "1",
		SummaryHistory:              []characters.GeneratedHistoryVersion{{EpisodeIndex: "1", Text: "既存生成済み。"}},
	}}, []characters.HeuristicEpisode{
		{EpisodeIndex: "1", ContentEtag: toc.Episodes[0].ContentEtag},
		{EpisodeIndex: "2", ContentEtag: toc.Episodes[1].ContentEtag},
	}); err != nil {
		t.Fatalf("save existing generated summary: %v", err)
	}
	if err := extractiontest.SaveGeneratedTerms(server.stateDir, novelID, "2", []terms.GeneratedTerm{}, nil, nil); err != nil {
		t.Fatalf("save existing generated terms: %v", err)
	}
	preloaded := appextraction.Inputs{
		Episodes: []characters.HeuristicEpisode{{EpisodeIndex: "1", Text: "一話"}},
		Batches: []extractdomain.Batch{{
			BatchIndex:     1,
			BatchCount:     1,
			EpisodeIndexes: []string{"1"},
			Chunks:         []extractdomain.Chunk{{EpisodeIndex: "1", Title: "一話", Text: "アリスがいた。"}},
		}},
	}
	summary, err := server.GeneratePreview(context.Background(), novelID, "1", nil, "", nil, []string{"1", "2"}, &preloaded)
	if err != nil {
		t.Fatalf("covered preview should load existing summary: %v", err)
	}
	if providerCalls != 0 || len(summary.Characters) != 1 || summary.Characters[0].CharacterID != "char_existing" {
		t.Fatalf("covered preview should reuse stored summary without OpenRouter: calls=%d summary=%+v", providerCalls, summary)
	}
}
func TestOpenRouterExtractionCheckpointResume(t *testing.T) {
	failEpisodeTwo := true
	requestedEpisodes := []string{}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode OpenRouter request: %v", err)
		}
		messages := body["messages"].([]any)
		userContent := messages[1].(map[string]any)["content"].(string)
		var prompt map[string]any
		if err := json.Unmarshal([]byte(userContent), &prompt); err != nil {
			t.Fatalf("decode prompt JSON: %v", err)
		}
		promptEpisodes := prompt["episodes"].([]any)
		episodeTitle := promptEpisodes[0].(map[string]any)["title"].(string)
		if episodeTitle == "一話" {
			requestedEpisodes = append(requestedEpisodes, "1")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []any{map[string]any{"message": map[string]any{"content": testExtractionResponseContent("アリス", "一話の人物")}}},
				"usage":   map[string]any{"prompt_tokens": 10, "completion_tokens": 3, "total_tokens": 13},
			})
			return
		}
		requestedEpisodes = append(requestedEpisodes, "2")
		if failEpisodeTwo {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":{"message":"temporary failure"}}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": testExtractionResponseContent("ボブ", "二話の人物")}}},
			"usage":   map[string]any{"prompt_tokens": 12, "completion_tokens": 4, "total_tokens": 16},
		})
	}))
	defer provider.Close()
	t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)
	t.Setenv("EXTRACTION_MAX_BATCH_CHARS", "1")

	server := NewRuntime(RuntimeDependencies{StateDir: t.TempDir()})
	config := &store.ResolvedAIGenerationConfig{APIKey: "sk-summary-secret", ModelID: "openrouter/auto"}
	episodes := []extractdomain.EpisodeInput{
		{EpisodeIndex: "1", Title: "一話", ReaderDocument: library.ReaderDocument{Blocks: []library.ReaderBlock{{Type: "paragraph", Inlines: []library.ReaderInline{{Type: "text", Text: "アリスは出発した。"}}}}}},
		{EpisodeIndex: "2", Title: "二話", ReaderDocument: library.ReaderDocument{Blocks: []library.ReaderBlock{{Type: "paragraph", Inlines: []library.ReaderInline{{Type: "text", Text: "ボブが合流した。"}}}}}},
	}
	maxChunkChars, maxBatchChars := extractdomain.Limits()
	var chunks []extractdomain.Chunk
	for _, episode := range episodes {
		chunks = append(chunks, extractdomain.CreateChunksFromText(episode, extractdomain.ExtractEpisodeText(episode), maxChunkChars)...)
	}
	batches := createExtractionBatches(chunks, maxBatchChars)
	progressEvents := []appextraction.BatchProgress{}
	progressSink := func(progress appextraction.BatchProgress) {
		if progress.Phase != "" {
			progressEvents = append(progressEvents, progress)
		}
	}
	if _, _, usageRequests, err := server.Workflow().RunOpenRouterWithCheckpoint(context.Background(), appextraction.GenerationRequest{Config: config, NovelID: "novel-1", UpToEpisodeIndex: "2", Batches: batches, ProgressSink: progressSink}, appextraction.GenerationSeed{}); err == nil {
		t.Fatal("first checkpointed generation should fail on the second episode")
	} else if len(usageRequests) != 1 {
		t.Fatalf("failed checkpointed generation should preserve completed batch usage: %+v", usageRequests)
	}
	if len(progressEvents) != 3 || progressEvents[0].Phase != "start" || progressEvents[1].Phase != "complete" || progressEvents[2].Phase != "start" {
		t.Fatalf("checkpointed generation should emit per-batch start/complete progress: %+v", progressEvents)
	}
	checkpoint, err := server.LoadCheckpoint("novel-1", "2")
	if err != nil {
		t.Fatalf("load checkpoint: %v", err)
	}
	if len(checkpoint.ProcessedEpisodeIndexes) != 1 || checkpoint.ProcessedEpisodeIndexes[0] != "1" || len(checkpoint.Characters) != 1 {
		t.Fatalf("checkpoint should preserve completed first episode: %+v", checkpoint)
	}

	failEpisodeTwo = false
	requestedEpisodes = []string{}
	progressEvents = []appextraction.BatchProgress{}
	generated, _, usageRequests, err := server.Workflow().RunOpenRouterWithCheckpoint(context.Background(), appextraction.GenerationRequest{Config: config, NovelID: "novel-1", UpToEpisodeIndex: "2", Batches: batches, ProgressSink: progressSink}, appextraction.GenerationSeed{})
	if err != nil {
		t.Fatalf("resumed checkpointed generation returned error: %v", err)
	}
	if len(generated) != 2 || generated[0].CanonicalName != "アリス" || generated[1].CanonicalName != "ボブ" {
		t.Fatalf("resumed generation should merge checkpointed and new characters: %+v", generated)
	}
	if len(requestedEpisodes) != 1 || requestedEpisodes[0] != "2" {
		t.Fatalf("resumed generation should only request remaining episodes: %+v", requestedEpisodes)
	}
	if len(usageRequests) != 1 || usageRequests[0].OutputTokens == 0 || usageRequests[0].TotalTokens == 0 {
		t.Fatalf("resumed generation should retain provider token usage for requested batches: %+v", usageRequests)
	}
	if !server.CheckpointExists("novel-1", "2") {
		t.Fatal("checkpoint should remain until generated profiles are durably saved")
	}
	info, err := os.Stat(server.CheckpointPath("novel-1", "2"))
	if err != nil {
		t.Fatalf("stat checkpoint: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("checkpoint should be owner-only, mode=%#o", info.Mode().Perm())
	}
}
func TestOpenRouterExtractionCheckpointSnapshotIsAuthoritative(t *testing.T) {
	server := NewRuntime(RuntimeDependencies{StateDir: t.TempDir()})
	config := &store.ResolvedAIGenerationConfig{APIKey: "sk-summary-secret", ModelID: "openrouter/auto"}
	seed := []characters.GeneratedCharacter{
		{CharacterID: "char_a", CanonicalName: "アリス", CanonicalEpisodeIndex: "1", FirstAppearanceEpisodeIndex: "1"},
		{CharacterID: "char_b", CanonicalName: "ボブ", CanonicalEpisodeIndex: "1", FirstAppearanceEpisodeIndex: "1"},
	}
	batches := []extractdomain.Batch{{
		BatchIndex:     1,
		BatchCount:     1,
		EpisodeIndexes: []string{"1"},
		Chunks:         []extractdomain.Chunk{{EpisodeIndex: "1", Title: "一話", Text: "アリスだけが残る。"}},
	}}
	if err := server.SaveCheckpoint("novel-1", "1", checkpointstore.Checkpoint{
		SchemaVersion:             appextraction.CheckpointSchemaVersion,
		NovelID:                   "novel-1",
		UpToEpisodeIndex:          "1",
		GenerationFingerprint:     extractionGenerationFingerprint(config, "novel-1", seed, nil, batches, nil),
		ProcessedEpisodeIndexes:   []string{"1"},
		ProcessedBatchIndexes:     []int{1},
		Characters:                []characters.GeneratedCharacter{{CharacterID: "char_a", CanonicalName: "アリス", CanonicalEpisodeIndex: "1", FirstAppearanceEpisodeIndex: "1"}},
		PendingUnresolvedMentions: []characters.GeneratedUnresolvedMention{{Mention: "黒衣の男", EpisodeIndex: "1"}},
	}); err != nil {
		t.Fatalf("save checkpoint: %v", err)
	}
	generated, generationState, usageRequests, err := server.Workflow().RunOpenRouterWithCheckpoint(context.Background(), appextraction.GenerationRequest{Config: config, NovelID: "novel-1", UpToEpisodeIndex: "1", Batches: batches}, appextraction.GenerationSeed{Characters: seed})
	if err != nil {
		t.Fatalf("checkpoint generation returned error: %v", err)
	}
	if len(usageRequests) != 0 || len(generated) != 1 || generated[0].CharacterID != "char_a" {
		t.Fatalf("checkpoint snapshot should be authoritative and skip processed batch: generated=%+v usage=%+v", generated, usageRequests)
	}
	if len(generationState.UnresolvedMentions) != 1 || generationState.UnresolvedMentions[0].Mention != "黒衣の男" {
		t.Fatalf("checkpoint should preserve pending unresolved mentions: %+v", generationState.UnresolvedMentions)
	}
}
func TestOpenRouterExtractionCheckpointRejectsGenerationInputMismatch(t *testing.T) {
	requests := 0
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": testExtractionResponseContent("新モデル", "新しい設定で生成")}}},
			"usage":   map[string]any{"prompt_tokens": 9, "completion_tokens": 5, "total_tokens": 14},
		})
	}))
	defer provider.Close()
	t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)

	server := NewRuntime(RuntimeDependencies{StateDir: t.TempDir()})
	oldConfig := &store.ResolvedAIGenerationConfig{APIKey: "sk-summary-secret", ModelID: "openrouter/old", SystemPrompt: testStringPtr("old prompt")}
	newConfig := &store.ResolvedAIGenerationConfig{APIKey: "sk-summary-secret", ModelID: "openrouter/new", SystemPrompt: testStringPtr("new prompt")}
	batches := []extractdomain.Batch{{
		BatchIndex:     1,
		BatchCount:     1,
		EpisodeIndexes: []string{"1"},
		Chunks:         []extractdomain.Chunk{{EpisodeIndex: "1", Title: "一話", Text: "新モデルが登場した。"}},
	}}
	if err := server.SaveCheckpoint("novel-1", "1", checkpointstore.Checkpoint{
		SchemaVersion:           appextraction.CheckpointSchemaVersion,
		NovelID:                 "novel-1",
		UpToEpisodeIndex:        "1",
		GenerationFingerprint:   extractionGenerationFingerprint(oldConfig, "novel-1", nil, nil, batches, nil),
		ProcessedEpisodeIndexes: []string{"1"},
		ProcessedBatchIndexes:   []int{1},
		Characters:              []characters.GeneratedCharacter{{CanonicalName: "旧モデル"}},
	}); err != nil {
		t.Fatalf("save stale checkpoint: %v", err)
	}

	generated, _, usageRequests, err := server.Workflow().RunOpenRouterWithCheckpoint(context.Background(), appextraction.GenerationRequest{Config: newConfig, NovelID: "novel-1", UpToEpisodeIndex: "1", Batches: batches}, appextraction.GenerationSeed{})
	if !checkpointstore.IsIncompatible(err) {
		t.Fatalf("generation with mismatched checkpoint error = %v, want incompatible", err)
	}
	if requests != 0 || len(generated) != 0 || len(usageRequests) != 0 {
		t.Fatalf("mismatched checkpoint should stop before provider request: requests=%d generated=%+v usage=%+v", requests, generated, usageRequests)
	}
	quarantined, globErr := filepath.Glob(server.CheckpointPath("novel-1", "1") + ".unsupported-*")
	if globErr != nil || len(quarantined) != 1 {
		t.Fatalf("quarantined checkpoints = %v, err=%v", quarantined, globErr)
	}
}
func TestOpenRouterExtractionLibraryCheckpointRejectsBatchInputMismatch(t *testing.T) {
	providerCalls := 0
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerCalls++
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": testExtractionResponseContent("新本文", "現在の本文で生成")}}},
			"usage":   map[string]any{"prompt_tokens": 9, "completion_tokens": 5, "total_tokens": 14},
		})
	}))
	defer provider.Close()
	t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)

	dataDir := viewerfixture.New(t)
	libraryService := viewerfixture.Library(dataDir)
	server := NewRuntime(RuntimeDependencies{StateDir: filepath.Join(dataDir, "state"), Library: libraryService})
	novels, err := libraryService.ListNovels(context.Background())
	if err != nil || len(novels.Novels) != 1 {
		t.Fatalf("list fixture novels: novels=%+v err=%v", novels, err)
	}
	novelID := novels.Novels[0].NovelID
	config := &store.ResolvedAIGenerationConfig{APIKey: "sk-summary-secret", ModelID: "openrouter/current"}
	maxChunkChars, maxBatchChars := extractdomain.Limits()
	inputs, err := server.LoadInputs(context.Background(), novelID, "1", maxChunkChars, maxBatchChars, "", nil)
	if err != nil {
		t.Fatalf("load fixture character summary inputs: %v", err)
	}
	if err := server.SaveCheckpoint(novelID, "1", checkpointstore.Checkpoint{
		SchemaVersion:           appextraction.CheckpointSchemaVersion,
		NovelID:                 novelID,
		UpToEpisodeIndex:        "1",
		GenerationFingerprint:   appextraction.CheckpointFingerprint(config, map[string]int{"maxChunkChars": maxChunkChars, "maxBatchChars": maxBatchChars}),
		ProcessedEpisodeIndexes: []string{"1"},
		ProcessedBatchIndexes:   []int{1},
		Characters:              []characters.GeneratedCharacter{{CanonicalName: "旧本文"}},
	}); err != nil {
		t.Fatalf("save stale library checkpoint: %v", err)
	}

	generated, _, usageRequests, err := server.Workflow().RunOpenRouterWithCheckpoint(context.Background(), appextraction.GenerationRequest{Config: config, NovelID: novelID, UpToEpisodeIndex: "1", Batches: inputs.Batches}, appextraction.GenerationSeed{})
	if !checkpointstore.IsIncompatible(err) {
		t.Fatalf("library checkpoint generation error = %v, want incompatible", err)
	}
	if providerCalls != 0 || len(generated) != 0 || len(usageRequests) != 0 {
		t.Fatalf("library checkpoint mismatch should stop before provider call: calls=%d generated=%+v usage=%+v", providerCalls, generated, usageRequests)
	}
}
func testExtractionResponseContent(name string, summary string) string {
	payload := map[string]any{
		"processedUpToEpisodeIndex": "ep1",
		"newCharacters": []any{map[string]any{
			"canonicalName":               map[string]any{"text": name, "episodeIndex": "ep1"},
			"fullName":                    nil,
			"fullNameHistory":             []any{},
			"gender":                      nil,
			"genderHistory":               []any{},
			"firstAppearanceEpisodeIndex": "ep1",
			"aliases":                     []any{},
			"appearanceHistory":           []any{},
			"personalityHistory":          []any{},
			"summaryHistory":              []any{map[string]any{"text": summary, "episodeIndex": "ep1"}},
		}},
		"characterUpdates":   []any{},
		"mergeProposals":     []any{},
		"unresolvedMentions": []any{},
		"terms":              []any{},
	}
	raw, _ := json.Marshal(payload)
	return string(raw)
}
func testStringPtr(value string) *string {
	return &value
}
func planTestBatches(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID, boundary string, known []characters.GeneratedCharacter, batch extractdomain.Batch) ([]extractdomain.Batch, error) {
	runtime := NewRuntime(RuntimeDependencies{})
	var batches []extractdomain.Batch
	remaining := batch.Chunks
	for {
		next, rest, err := runtime.PlanRuntimeBatch(ctx, appextraction.GenerationRequest{Config: config, NovelID: novelID, UpToEpisodeIndex: boundary}, appextraction.GenerationSeed{Characters: known}, batch, remaining)
		if err != nil {
			return nil, err
		}
		batches = append(batches, next)
		if len(rest) == 0 {
			return batches, nil
		}
		remaining = rest
	}
}

func TestPendingCutoff(t *testing.T) {
	stateDir := t.TempDir()
	server := NewRuntime(RuntimeDependencies{StateDir: stateDir})
	if err := extractiontest.SaveGeneratedSummaryWithEpisodes(server.stateDir, "novel-unresolved-cutoff", "12", nil, nil, []characters.GeneratedUnresolvedMention{
		{Mention: "残る影", EpisodeIndex: "10"},
		{Mention: "消える影", EpisodeIndex: "12"},
	}); err != nil {
		t.Fatalf("SaveGeneratedSummaryWithEpisodes unresolved returned error: %v", err)
	}
	pending, err := server.LoadPendingUnresolved("novel-unresolved-cutoff", "12", episodeorder.FromIDs([]string{"10", "12"}))
	if err != nil || len(pending) != 1 || pending[0].Mention != "残る影" {
		t.Fatalf("pending unresolved should be truncated before reprocess cutoff: pending=%+v err=%v", pending, err)
	}
	allPending, err := server.LoadPendingUnresolved("novel-unresolved-cutoff", "", nil)
	if err != nil || len(allPending) != 2 {
		t.Fatalf("blank reprocess cutoff should keep all pending unresolved mentions: pending=%+v err=%v", allPending, err)
	}
}
