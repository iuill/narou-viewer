package extractionruntime

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/application/airuntime"
	appextraction "narou-viewer/apps/viewer-api-go/internal/application/extraction"
	"narou-viewer/apps/viewer-api-go/internal/characters"
	core "narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/extractiontest"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/store"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

func TestRuntimeHelperCoverage(t *testing.T) {
	if got := FormatTimingFields("stage", "test", "count", 2); got != "stage=test count=2" {
		t.Fatalf("FormatTimingFields = %q", got)
	}

	tokens := airuntime.EstimateChatMessagesTokenCount([]ai.ChatMessage{
		{Role: "system", Content: "alpha beta"},
		{Role: "user", Content: "gamma"},
	})
	if tokens <= 0 {
		t.Fatalf("airuntime.EstimateChatMessagesTokenCount = %d", tokens)
	}

	inline := core.RenderInlineTokens([]library.ReaderInline{
		{Type: "text", Text: "アリス"},
		{Type: "ruby", Text: "姫", Ruby: "ひめ"},
		{Type: "link", Children: []library.ReaderInline{{Type: "text", Text: "登場"}}},
	})
	if inline != "アリス姫登場" {
		t.Fatalf("core.RenderInlineTokens = %q", inline)
	}
}

func TestExtractionTimingLogEnvironmentFallback(t *testing.T) {
	t.Setenv("VIEWER_EXTRACTION_TIMING_LOG", "1")
	if !extractionTimingLogEnabled() {
		t.Fatal("legacy timing setting should remain readable")
	}
	t.Setenv("VIEWER_EXTRACTION_TIMING_LOG", "0")
	if extractionTimingLogEnabled() {
		t.Fatal("new timing setting should take precedence")
	}
}

func TestRuntimeUsesInjectedExtractionLogger(t *testing.T) {
	called := false
	runtime := NewRuntime(RuntimeDependencies{Logger: func(stage string, _ time.Time, fields ...any) {
		called = stage == "test" && len(fields) == 2
	}})
	runtime.log("test", time.Now(), "count", 1)
	if !called {
		t.Fatal("runtime should delegate timing events to the injected logger")
	}
}

func TestExtractionOpenRouterResponseFormatRequiresStrictTerms(t *testing.T) {
	format := extractionOpenRouterResponseFormat()
	jsonSchema := format["json_schema"].(map[string]any)
	schema := jsonSchema["schema"].(map[string]any)
	required := schema["required"].([]any)
	foundTerms := false
	for _, value := range required {
		if value == "terms" {
			foundTerms = true
		}
	}
	if !foundTerms {
		t.Fatalf("root response schema must require terms: %+v", required)
	}
	properties := schema["properties"].(map[string]any)
	mergeProposal := properties["mergeProposals"].(map[string]any)["items"].(map[string]any)
	confidence := mergeProposal["properties"].(map[string]any)["confidence"].(map[string]any)
	if confidence["minimum"] != 0 || confidence["maximum"] != 1 {
		t.Fatalf("merge proposal confidence must be constrained to a probability: %+v", confidence)
	}
	termItems := properties["terms"].(map[string]any)["items"].(map[string]any)
	termProperties := termItems["properties"].(map[string]any)
	reading := termProperties["reading"].(map[string]any)
	if len(reading["anyOf"].([]any)) != 2 {
		t.Fatalf("term reading must support an explicit null: %+v", reading)
	}
	descriptions := termProperties["descriptionHistory"].(map[string]any)
	if descriptions["minItems"] != 1 {
		t.Fatalf("term descriptionHistory must require at least one snapshot: %+v", descriptions)
	}
	category := termProperties["category"].(map[string]any)
	categoryValue := category["properties"].(map[string]any)["value"].(map[string]any)
	if values := categoryValue["enum"].([]any); len(values) != 7 || values[6] != "other" {
		t.Fatalf("term category enum is incomplete: %+v", values)
	}
}

func TestExtractionOpenRouterResponseFormatRestrictsEpisodeIndexesToCurrentBatch(t *testing.T) {
	first := "16818093084122790426"
	second := "16818093084191348892"
	format := extractionOpenRouterResponseFormat(first, second, first, "")
	jsonSchema := format["json_schema"].(map[string]any)
	schema := jsonSchema["schema"].(map[string]any)
	episodeIndexSchema := schema["$defs"].(map[string]any)["episodeIndex"].(map[string]any)
	values := episodeIndexSchema["enum"].([]any)
	if len(values) != 2 || values[0] != first || values[1] != second {
		t.Fatalf("episode index schema must enumerate the current batch without duplicates: %+v", episodeIndexSchema)
	}
	processed := schema["properties"].(map[string]any)["processedUpToEpisodeIndex"].(map[string]any)
	if processed["$ref"] != "#/$defs/episodeIndex" {
		t.Fatalf("processed episode index must use the current-batch definition: %+v", processed)
	}
}

func TestRuntimeGeneratedStateHelpers(t *testing.T) {
	stateDir := t.TempDir()
	runtime := NewRuntime(RuntimeDependencies{StateDir: stateDir})
	if path := runtime.CheckpointPath("novel-1", "2"); path == "" {
		t.Fatal("CheckpointPath should return a path")
	}

	if err := extractiontest.SaveGeneratedSummaryWithEpisodes(stateDir, "novel-1", "3", []characters.GeneratedCharacter{{
		CanonicalName:               "アリス",
		CanonicalEpisodeIndex:       "1",
		FirstAppearanceEpisodeIndex: "1",
	}}, []characters.HeuristicEpisode{{EpisodeIndex: "1", Text: "アリスがいた。"}}); err != nil {
		t.Fatalf("SaveGeneratedSummaryWithEpisodes returned error: %v", err)
	}
	seed, identityMergeEvents, processed, ok, err := runtime.LoadGeneratedCharactersBeforeEpisode("novel-1", "2", nil)
	if err != nil || !ok || processed == nil || len(seed) != 1 {
		t.Fatalf("LoadGeneratedCharactersBeforeEpisode seed=%+v processed=%v ok=%v err=%v", seed, processed, ok, err)
	}
	if len(identityMergeEvents) != 0 {
		t.Fatalf("unexpected identity merge events: %+v", identityMergeEvents)
	}
	if err := extractiontest.SaveGeneratedTerms(stateDir, "novel-1", "3", []terms.GeneratedTerm{{
		Term:               "聖剣",
		DescriptionHistory: []terms.HistoryVersion{{Text: "王家の剣。", EpisodeIndex: "1"}},
	}}, nil, nil); err != nil {
		t.Fatalf("SaveGeneratedTerms returned error: %v", err)
	}
	termSeed, termProcessed, termOK, err := runtime.LoadGeneratedTermsBeforeEpisode("novel-1", "2", nil)
	if err != nil || !termOK || termProcessed == nil || *termProcessed != "3" || len(termSeed) != 1 {
		t.Fatalf("LoadGeneratedTermsBeforeEpisode seed=%+v processed=%v ok=%v err=%v", termSeed, termProcessed, termOK, err)
	}

	pending := filterGeneratedUnresolvedMentionsBeforeEpisode([]characters.GeneratedUnresolvedMention{
		{Mention: "前", EpisodeIndex: "1"},
		{Mention: "後", EpisodeIndex: "3"},
		{Mention: "空"},
	}, "2", nil)
	if len(pending) != 1 || pending[0].Mention != "前" {
		t.Fatalf("filtered pending = %+v", pending)
	}

	earliest := earliestGeneratedEpisodeDigest([]characters.GeneratedEpisodeDigest{
		{EpisodeIndex: "5"},
		{EpisodeIndex: "2"},
		{EpisodeIndex: "9"},
	}, "5")
	if earliest != "2" {
		t.Fatalf("earliestGeneratedEpisodeDigest = %q", earliest)
	}
}

type termCandidateTOCLibrary struct {
	toc []library.TocEpisodeSummary
}

func (f termCandidateTOCLibrary) GetToc(context.Context, string) (*library.TocResponse, error) {
	return &library.TocResponse{Episodes: f.toc}, nil
}

func (termCandidateTOCLibrary) GetEpisode(_ context.Context, _ string, index string) (*library.EpisodeResponse, error) {
	return &library.EpisodeResponse{EpisodeIndex: index, HTML: "<p>合成本文。</p>"}, nil
}

func (termCandidateTOCLibrary) FindWork(string) (library.Work, bool, error) {
	return library.Work{}, false, nil
}

func TestKnownTermsKeepTOCOrderThroughBatchAndModelReferences(t *testing.T) {
	t.Setenv("EXTRACTION_MAX_BATCH_TOKENS", "1000")
	const first, current = "9223372036854775808", "9223372036854775809"
	runtime := NewRuntime(RuntimeDependencies{Library: termCandidateTOCLibrary{toc: []library.TocEpisodeSummary{
		{EpisodeIndex: first}, {EpisodeIndex: "10"}, {EpisodeIndex: "2"}, {EpisodeIndex: current},
	}}})
	inputs, err := runtime.LoadInputs(t.Context(), "fixture", current, 1000, 1000, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	config := &store.ResolvedAIGenerationConfig{}
	inputs = runtime.RebatchInputs(t.Context(), inputs, config, 1000, nil)
	if len(inputs.Batches) != 1 || len(inputs.Batches[0].Chunks) != 4 {
		t.Fatalf("unexpected fixture inputs: %+v", inputs)
	}
	batch := core.RuntimeBatch(inputs.Batches[0], inputs.Batches[0].Chunks[3:])
	known := []terms.GeneratedTerm{
		{Term: "古い用語", DescriptionFacts: []terms.HistoryVersion{{EpisodeIndex: first, Text: "初期の事実。"}}},
		{Term: "新しい用語", DescriptionHistory: []terms.HistoryVersion{{EpisodeIndex: "10", Text: "過去の説明。"}, {EpisodeIndex: "2", Text: "新しい説明。"}}},
	}
	request := prepareExtractionRequest(config, "fixture", current, nil, known, batch, nil)
	var prompt struct {
		KnownTerms []struct {
			Term, LatestDescription, LatestEpisodeIndex string
		}
	}
	if err := json.Unmarshal([]byte(request.Messages[1].Content.(string)), &prompt); err != nil {
		t.Fatal(err)
	}
	if len(prompt.KnownTerms) != 2 || prompt.KnownTerms[0].Term != "新しい用語" || prompt.KnownTerms[0].LatestEpisodeIndex != "2" ||
		prompt.KnownTerms[0].LatestDescription != "新しい説明。" || prompt.KnownTerms[1].Term != "古い用語" ||
		request.ModelToActualEpisodeIndex["ep1"] != current {
		t.Fatalf("unexpected prompt or model reference mapping: %+v, %+v", prompt, request.ModelToActualEpisodeIndex)
	}
}

func TestLoadInputsRespectsLargeNumericEpisodeBoundary(t *testing.T) {
	const earlier, boundary, afterBoundary = "9000000000000000000", "10000000000000000000", "90000000000000000000"
	runtime := NewRuntime(RuntimeDependencies{Library: termCandidateTOCLibrary{toc: []library.TocEpisodeSummary{
		{EpisodeIndex: earlier}, {EpisodeIndex: boundary}, {EpisodeIndex: afterBoundary},
	}}})
	inputs, err := runtime.LoadInputs(t.Context(), "fixture", boundary, 1000, 1000, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(inputs.Episodes) != 2 || inputs.Episodes[0].EpisodeIndex != earlier || inputs.Episodes[1].EpisodeIndex != boundary {
		t.Fatalf("expected episodes up to the numeric boundary, got %+v", inputs.Episodes)
	}
	var counts []core.StageProgress
	remaining, err := runtime.LoadInputs(t.Context(), "fixture", boundary, 1000, 1000, earlier, func(progress appextraction.BatchProgress) {
		if progress.Stage != "loadingEpisodes" || progress.StageProgress == nil || progress.TargetEpisodeNumber != 2 {
			t.Fatalf("unexpected progress: %+v", progress)
		}
		counts = append(counts, *progress.StageProgress)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining.Episodes) != 1 || remaining.Episodes[0].EpisodeIndex != boundary {
		t.Fatalf("incremental extraction did not honor the numeric lower boundary: %+v", remaining.Episodes)
	}
	if len(counts) != 2 || counts[0] != (core.StageProgress{Completed: 0, Total: 1}) || counts[1] != (core.StageProgress{Completed: 1, Total: 1}) {
		t.Fatalf("progress should only count the incremental range: %+v", counts)
	}
}

func TestRebatchProgressStartsAfterModelInfoLookup(t *testing.T) {
	const modelID = "fixture/model-for-batch-progress"
	var modelResponseSent atomic.Bool
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" || r.URL.Query().Get("q") != modelID {
			t.Errorf("unexpected model info request: %s", r.URL)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		modelResponseSent.Store(true)
		_, _ = w.Write([]byte(`{"data":[{"id":"fixture/model-for-batch-progress","context_length":10000}]}`))
	}))
	defer provider.Close()
	t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)
	t.Setenv("EXTRACTION_MAX_BATCH_TOKENS", "")
	inputs := appextraction.Inputs{Batches: []core.Batch{{Chunks: []core.Chunk{{EpisodeIndex: "1", Text: "合成本文。"}}}}}
	var counts []core.StageProgress
	rebatchExtractionInputs(t.Context(), inputs, &store.ResolvedAIGenerationConfig{ModelID: modelID}, 1000, func(progress appextraction.BatchProgress) {
		if !modelResponseSent.Load() {
			t.Fatal("chunk counts must not be reported while looking up the model budget")
		}
		if progress.Stage != "planningBatches" || progress.StageProgress == nil {
			t.Fatalf("unexpected progress: %+v", progress)
		}
		counts = append(counts, *progress.StageProgress)
	})
	if !slices.Equal(counts, []core.StageProgress{{Completed: 0, Total: 1}, {Completed: 1, Total: 1}}) {
		t.Fatalf("unexpected chunk counts after model lookup: %+v", counts)
	}
}

func TestRebatchProgressCountsChunksAndThrottlesUpdates(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var counts []core.StageProgress
		report := stageCounter(func(progress appextraction.BatchProgress) {
			if progress.Stage != "planningBatches" {
				t.Fatalf("unexpected stage: %q", progress.Stage)
			}
			counts = append(counts, *progress.StageProgress)
		}, "planningBatches", 5)
		chunks := make([]core.Chunk, 5)
		batches := core.CreateBatchesWithBudgetProgress(chunks, core.BatchBudget{}, func(completed int) {
			if completed == 3 {
				time.Sleep(time.Second)
			}
			report(completed)
		})
		if len(batches) != 1 || !slices.Equal(counts, []core.StageProgress{{Completed: 0, Total: 5}, {Completed: 3, Total: 5}, {Completed: 5, Total: 5}}) {
			t.Fatalf("unexpected batches or progress: %d, %+v", len(batches), counts)
		}
	})
}

func TestLoadedTOCPositionsSurviveRebuildingEmptyBatches(t *testing.T) {
	runtime := NewRuntime(RuntimeDependencies{Library: termCandidateTOCLibrary{toc: []library.TocEpisodeSummary{
		{EpisodeIndex: "1"}, {EpisodeIndex: "2"},
	}}})
	inputs, err := runtime.LoadInputs(t.Context(), "fixture", "2", 1000, 1000, "2", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(inputs.Batches) != 0 {
		t.Fatalf("expected no batches after the last processed episode: %+v", inputs.Batches)
	}
	batches := core.CreateBatches([]core.Chunk{{EpisodeIndex: "2", Text: "合成本文。"}}, 1000)
	rebuilt := inputs.WithBatches(batches)
	if got := rebuilt.Batches[0].TOCPositions; got["1"] != 1 || got["2"] != 2 {
		t.Fatalf("lost the TOC after rebuilding batches: %+v", got)
	}
}

func TestGeneratedExtractionPreviewKeepsExistingEventMentions(t *testing.T) {
	stateDir := t.TempDir()
	if err := extractiontest.SaveGeneratedSummaryWithEpisodes(stateDir, "novel-preview", "2", []characters.GeneratedCharacter{{
		CharacterID:                 "char_alice",
		CanonicalName:               "アリス",
		CanonicalEpisodeIndex:       "1",
		FirstAppearanceEpisodeIndex: "1",
		Aliases:                     []characters.GeneratedTextVersion{{Text: "アリス", EpisodeIndex: "1"}},
	}}, []characters.HeuristicEpisode{
		{EpisodeIndex: "1", Text: "アリスは走った。"},
		{EpisodeIndex: "2", Text: "アリスは笑った。"},
	}); err != nil {
		t.Fatalf("seed SaveGeneratedSummaryWithEpisodes returned error: %v", err)
	}
	runtime := NewRuntime(RuntimeDependencies{StateDir: stateDir})
	summary, err := runtime.BuildGeneratedPreview("novel-preview", "3", []characters.GeneratedCharacter{{
		CharacterID:                 "char_alice",
		CanonicalName:               "アリス",
		CanonicalEpisodeIndex:       "1",
		FirstAppearanceEpisodeIndex: "1",
		Aliases:                     []characters.GeneratedTextVersion{{Text: "アリス", EpisodeIndex: "1"}},
	}}, []characters.HeuristicEpisode{
		{EpisodeIndex: "3", Text: "アリスは扉を開けた。"},
	}, []string{"1", "2", "3"}, characters.SaveGeneratedSummaryOptions{})
	if err != nil {
		t.Fatalf("BuildGeneratedPreview returned error: %v", err)
	}
	if len(summary.Characters) != 1 {
		t.Fatalf("preview should include the existing character: %+v", summary)
	}
	saved, err := runtime.LoadRequiredPreview("novel-preview", "3", []string{"1", "2", "3"})
	if err != nil || saved.ProcessedUpToEpisodeIndex == nil || *saved.ProcessedUpToEpisodeIndex != "2" {
		t.Fatalf("preview changed committed extraction: %+v, %v", saved, err)
	}
	importance, ok := summary.Characters[0].Importance.(map[string]any)
	if !ok || importance["category"] != "main" {
		t.Fatalf("preview should classify using previous and new mentions: %+v", summary.Characters[0].Importance)
	}
}

func TestLoadRequiredPreviewRejectsMissingSummary(t *testing.T) {
	runtime := NewRuntime(RuntimeDependencies{StateDir: t.TempDir()})
	if _, err := runtime.LoadRequiredPreview("novel-1", "1", nil); err == nil {
		t.Fatal("LoadRequiredPreview should fail when the summary is missing")
	}
}

func TestExtractionTargetLockSerializesSameTarget(t *testing.T) {
	runtime := NewRuntime(RuntimeDependencies{})
	unlockFirst := runtime.LockTarget("novel-1", "1")

	acquiredSameTarget := make(chan struct{})
	releaseSameTarget := make(chan struct{})
	go func() {
		unlock := runtime.LockTarget("novel-1", "1")
		close(acquiredSameTarget)
		<-releaseSameTarget
		unlock()
	}()

	select {
	case <-acquiredSameTarget:
		t.Fatal("same target lock should wait for the first holder")
	case <-time.After(20 * time.Millisecond):
	}

	unlockOther := runtime.LockTarget("novel-1", "2")
	unlockOther()

	unlockFirst()
	select {
	case <-acquiredSameTarget:
	case <-time.After(time.Second):
		t.Fatal("same target lock did not unblock after release")
	}
	close(releaseSameTarget)
}

func TestExtractionTargetLockCleansUp(t *testing.T) {
	runtime := NewRuntime(RuntimeDependencies{})

	unlock := runtime.LockTarget("novel-1", "1")
	if runtime.ActiveLockCount() != 1 {
		t.Fatalf("target lock should be tracked while held: %d", runtime.ActiveLockCount())
	}
	unlock()
	if runtime.ActiveLockCount() != 0 {
		t.Fatalf("target lock should be removed after release: %d", runtime.ActiveLockCount())
	}
}
