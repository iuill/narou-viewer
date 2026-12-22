package readerassistant

import (
	"context"
	"errors"
	"fmt"
	"narou-viewer/apps/viewer-api-go/internal/extractiontest"
	"strconv"
	"strings"
	"testing"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/ai/snapshotcontracttest"
	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

func TestNormalizeHistoryKeepsLatestValidTurns(t *testing.T) {
	raw := []any{}
	for i := 0; i < 14; i++ {
		raw = append(raw, map[string]any{"role": "user", "text": " message "})
	}
	raw = append(raw,
		map[string]any{"role": "system", "text": "ignored"},
		map[string]any{"role": "assistant", "text": 10},
		map[string]any{"role": "assistant", "text": " answer "},
	)

	history := NormalizeHistory(raw)
	if len(history) != 8 {
		t.Fatalf("history should keep latest 8 valid messages, got %d", len(history))
	}
	if history[len(history)-1]["role"] != "assistant" || history[len(history)-1]["text"] != "answer" {
		t.Fatalf("history should trim and keep the latest assistant turn: %+v", history[len(history)-1])
	}
}

func TestUsageRequestsIncludeToolCallsAndFinalAnswer(t *testing.T) {
	requests := readerAssistantUsageRequests([]map[string]any{{"name": "search_episodes"}}, 3, 4)
	if len(requests) != 2 {
		t.Fatalf("usage requests length = %d", len(requests))
	}
	if requests[0].Kind != "tool_call" || requests[0].ToolNames[0] != "search_episodes" {
		t.Fatalf("tool request was not recorded: %+v", requests[0])
	}
	if requests[1].Kind != "final_answer" || requests[1].InputTokens != 3 || requests[1].OutputTokens != 4 || requests[1].TotalTokens != 7 {
		t.Fatalf("final answer token usage was not recorded: %+v", requests[1])
	}
}

func TestReaderAssistantUsageSnapshotContract(t *testing.T) {
	longUserQuery := strings.Repeat("質問", 700)
	longBodyExcerpt := strings.Repeat("本文", 700)
	input := readerAssistantUsageInput{
		NovelID:             "synthetic-novel",
		NovelTitle:          "合成作品",
		Message:             longUserQuery,
		Answer:              "回答",
		GenerationMode:      "openrouter",
		ToolRequests:        []map[string]any{{"name": "search_full_text", "arguments": map[string]any{"query": longUserQuery}}},
		ToolResults:         []map[string]any{{"name": "search_full_text", "result": map[string]any{"excerpt": longBodyExcerpt}}},
		ErrorMessage:        "provider failure detail is stored outside the snapshot",
		CurrentEpisodeIndex: "1",
	}
	snapshot := readerAssistantUsageSnapshot(input, readerAssistantUsageRequests(input.ToolRequests, 1, 2))
	snapshotcontracttest.AssertSafeProducerSnapshot(t, snapshot, 1000)
	if _, exists := snapshot["errorMessage"]; exists {
		t.Fatal("provider error_message must remain outside the producer snapshot")
	}
	toolRequests := snapshot["toolRequests"].([]any)
	query := toolRequests[0].(map[string]any)["arguments"].(map[string]any)["query"].(string)
	toolResults := snapshot["toolResults"].([]any)
	excerpt := toolResults[0].(map[string]any)["result"].(map[string]any)["excerpt"].(string)
	if len([]rune(query)) != 1000 || len([]rune(excerpt)) != 1000 {
		t.Fatalf("bounded tool I/O contract changed: query=%d excerpt=%d", len([]rune(query)), len([]rune(excerpt)))
	}
}

func TestNilServiceRespondsUnavailable(t *testing.T) {
	var service *Service
	_, err := service.Respond(t.Context(), Request{}, nil)
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("nil service should be unavailable, got %v", err)
	}
}

func TestEstimateOpenRouterChatRequestTokensIncludesToolSchema(t *testing.T) {
	messages := []ai.ChatMessage{{Role: "user", Content: "本文"}}
	messageOnly := estimateOpenRouterChatRequestTokens(messages, nil, nil)
	withToolSchema := estimateOpenRouterChatRequestTokens(messages, readerAssistantToolDefinitions(), nil)
	if withToolSchema <= messageOnly {
		t.Fatalf("tool schema should increase the prompt estimate: messageOnly=%d withToolSchema=%d", messageOnly, withToolSchema)
	}
}

func TestCharacterSnapshotReturnsPartialDataAtProcessedFrontier(t *testing.T) {
	stateDir := t.TempDir()
	const novelID = "novel-characters"
	if err := extractiontest.SaveGeneratedSummary(stateDir, novelID, "2", []characters.GeneratedCharacter{{
		CanonicalName:               "アリス",
		CanonicalEpisodeIndex:       "1",
		FirstAppearanceEpisodeIndex: "1",
	}}); err != nil {
		t.Fatalf("save character snapshot: %v", err)
	}
	tocEpisodes := []library.TocEpisodeSummary{
		{EpisodeIndex: "1", Title: "第一話"},
		{EpisodeIndex: "2", Title: "第二話"},
		{EpisodeIndex: "3", Title: "第三話"},
	}
	result := NewService(Dependencies{StateDir: stateDir}).listCharactersResult(novelID, "3", tocEpisodes)
	if result["status"] != "partial" || result["totalCount"] != 1 || result["fallbackTool"] != "search_full_text" {
		t.Fatalf("character snapshot beyond the processed frontier should return partial data: %+v", result)
	}
}

func TestCharacterSnapshotSearchesOnlyBoundaryVisibleNames(t *testing.T) {
	stateDir := t.TempDir()
	const novelID = "fixture-lookup"
	if err := extractiontest.SaveGeneratedSummary(stateDir, novelID, "2", []characters.GeneratedCharacter{
		{CharacterID: "char_a", CanonicalName: "アリス", CanonicalEpisodeIndex: "1", FirstAppearanceEpisodeIndex: "1",
			FullNameHistory: []characters.GeneratedTextVersion{{Text: "Alice Luna", EpisodeIndex: "1"}},
			Aliases:         []characters.GeneratedTextVersion{{Text: "案内人", EpisodeIndex: "1"}, {Text: "ＬＵＮＡ", EpisodeIndex: "1"}, {Text: "王女", EpisodeIndex: "2"}}},
		{CharacterID: "char_b", CanonicalName: "べス", CanonicalEpisodeIndex: "1", FirstAppearanceEpisodeIndex: "1",
			Aliases: []characters.GeneratedTextVersion{{Text: "案内人", EpisodeIndex: "1"}}},
	}); err != nil {
		t.Fatal(err)
	}
	service := NewService(Dependencies{StateDir: stateDir})
	context := readerAssistantContext{
		NovelID: novelID, CurrentEpisodeIndex: "2", SpoilerBoundaryEpisodeIndex: "1",
		TocEpisodes: []library.TocEpisodeSummary{{EpisodeIndex: "1"}, {EpisodeIndex: "2"}},
	}
	lookup := func(raw string) readerAssistantToolResult {
		return service.executeReaderAssistantTool(t.Context(), context, "lookup_character", raw)
	}
	for _, input := range []string{`{"name":null}`, `{}`, `{"name":1}`, `{"name":"　"}`, `{"name":"アリス","upToEpisodeIndex":"2"}`, `{"name":"` + strings.Repeat("霧", 121) + `"}`} {
		if invalid := lookup(input); invalid.Name != "tool_recovery" {
			t.Fatalf("invalid lookup accepted: %+v", invalid)
		}
	}
	if invalid := service.executeReaderAssistantTool(t.Context(), context, "list_characters", `{"name":"アリス"}`); invalid.Name != "tool_recovery" {
		t.Fatalf("list accepted a name: %+v", invalid)
	}
	if result := lookup(`{"name":"王女"}`).Result; result["matchStatus"] != "not_found" || result["fallbackTool"] != "search_full_text" {
		t.Fatalf("future alias leaked or fallback missing: %+v", result)
	}
	if result := lookup(`{"name":" 案内人 "}`).Result; result["matchStatus"] != "ambiguous" || result["totalCount"] != 2 {
		t.Fatalf("ambiguous names must preserve both characters: %+v", result)
	}
	if result := lookup(`{"name":" luna "}`).Result; result["matchStatus"] != "found" || result["returnedCount"] != 1 {
		t.Fatalf("full-width lookup not normalized: %+v", result)
	}
	if result := lookup(`{"name":" ＡＬＩＣＥ　ＬＵＮＡ "}`).Result; result["matchStatus"] != "found" || result["returnedCount"] != 1 {
		t.Fatalf("visible full name not matched: %+v", result)
	}
	context.SpoilerBoundaryEpisodeIndex = "2"
	if result := lookup(`{"name":"王女"}`).Result; result["matchStatus"] != "found" || result["totalCount"] != 1 {
		t.Fatalf("revealed alias is not searchable: %+v", result)
	}
}

func TestTermSnapshotRespectsCurrentEpisodeAndCharacterCommitFrontier(t *testing.T) {
	stateDir := t.TempDir()
	const novelID = "novel-terms"
	if err := extractiontest.SaveGeneratedSummary(stateDir, novelID, "2", nil); err != nil {
		t.Fatalf("save character commit frontier: %v", err)
	}
	if err := extractiontest.SaveGeneratedTerms(stateDir, novelID, "3", []terms.GeneratedTerm{
		{
			Term:            "聖剣",
			ReadingHistory:  []terms.TextVersion{{Text: "せいけん", EpisodeIndex: "1"}},
			CategoryHistory: []terms.CategoryVersion{{Category: terms.CategoryItem, EpisodeIndex: "1"}},
			DescriptionHistory: []terms.HistoryVersion{
				{Text: "古い剣。", EpisodeIndex: "1"},
				{Text: "王家の聖剣。", EpisodeIndex: "3"},
			},
		},
		{
			Term:               "王都",
			CategoryHistory:    []terms.CategoryVersion{{Category: terms.CategoryPlace, EpisodeIndex: "3"}},
			DescriptionHistory: []terms.HistoryVersion{{Text: "王国の首都。", EpisodeIndex: "3"}},
		},
	}, nil, nil); err != nil {
		t.Fatalf("save generated terms: %v", err)
	}
	tocEpisodes := []library.TocEpisodeSummary{
		{EpisodeIndex: "1", Title: "第一話"},
		{EpisodeIndex: "2", Title: "第二話"},
		{EpisodeIndex: "3", Title: "第三話"},
	}
	service := NewService(Dependencies{StateDir: stateDir})

	ready := service.listTermsResult(novelID, "2", tocEpisodes)
	if ready["status"] != "ready" || ready["totalCount"] != 1 {
		t.Fatalf("term snapshot at committed frontier should be ready: %+v", ready)
	}
	items := ready["terms"].([]map[string]any)
	if len(items) != 1 || items[0]["term"] != "聖剣" || items[0]["description"] != "古い剣。" || items[0]["category"] != terms.CategoryItem {
		t.Fatalf("term snapshot should project only visible versions: %+v", items)
	}

	partial := service.listTermsResult(novelID, "3", tocEpisodes)
	if partial["status"] != "partial" || partial["totalCount"] != 1 || partial["fallbackTool"] != "search_full_text" {
		t.Fatalf("term snapshot beyond character frontier should hide uncommitted terms and suggest fallback: %+v", partial)
	}

	missing := service.listTermsResult("missing", "2", tocEpisodes)
	if missing["status"] != "not_generated" || missing["totalCount"] != 0 || missing["fallbackTool"] != "search_full_text" {
		t.Fatalf("missing term snapshot should be recoverable: %+v", missing)
	}
}

func TestReaderAssistantExposesTermSnapshotTool(t *testing.T) {
	found := false
	for _, tool := range readerAssistantToolDefinitions() {
		if tool.Function.Name == "list_terms" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("list_terms tool definition is missing")
	}
	if message := readerAssistantToolResultMessage("list_terms"); message != "用語情報を確認しました。" {
		t.Fatalf("unexpected term snapshot result message: %s", message)
	}
}

func TestTermSnapshotReportsReadyResultTruncation(t *testing.T) {
	stateDir := t.TempDir()
	const novelID = "novel-many-terms"
	if err := extractiontest.SaveGeneratedSummary(stateDir, novelID, "1", nil); err != nil {
		t.Fatalf("save character commit frontier: %v", err)
	}
	generated := make([]terms.GeneratedTerm, 0, 31)
	for index := 0; index < 31; index++ {
		generated = append(generated, terms.GeneratedTerm{
			Term:               fmt.Sprintf("用語%02d", index+1),
			DescriptionHistory: []terms.HistoryVersion{{Text: "説明。", EpisodeIndex: "1"}},
		})
	}
	if err := extractiontest.SaveGeneratedTerms(stateDir, novelID, "1", generated, nil, nil); err != nil {
		t.Fatalf("save generated terms: %v", err)
	}

	result := NewService(Dependencies{StateDir: stateDir}).listTermsResult(novelID, "1", []library.TocEpisodeSummary{{EpisodeIndex: "1", Title: "第一話"}})
	items := result["terms"].([]map[string]any)
	if result["status"] != "ready" || result["totalCount"] != 31 || len(items) != 30 || result["truncated"] != true {
		t.Fatalf("ready term snapshot should report truncation: %+v", result)
	}
	if result["fallbackTool"] != "lookup_term" || result["fallbackHint"] == "" {
		t.Fatalf("truncated term snapshot should explain how to search omitted terms: %+v", result)
	}
}

func TestSearchFullTextResultUsesPersistentTextCache(t *testing.T) {
	fakeLibrary := newReaderAssistantCountingLibrary(3, 0)
	service := NewService(Dependencies{Library: fakeLibrary, StateDir: t.TempDir()})
	contextInfo := readerAssistantBenchmarkContext(3)

	first := service.searchFullTextResult(t.Context(), contextInfo, "needle", 1, 3, 10)
	if fakeLibrary.callCount() != 3 {
		t.Fatalf("first search should fetch each episode, calls=%d", fakeLibrary.callCount())
	}
	firstMetadata := first["metadata"].(map[string]any)
	if firstMetadata["cacheMissCount"] != 3 || firstMetadata["cacheHitCount"] != 0 || firstMetadata["failedEpisodeCount"] != 0 {
		t.Fatalf("first search metadata should expose cold-cache misses: %+v", firstMetadata)
	}

	contextInfo.HitRegistry = NewHitRegistry()
	second := service.searchFullTextResult(t.Context(), contextInfo, "needle", 1, 3, 10)
	if fakeLibrary.callCount() != 3 {
		t.Fatalf("second search should use persistent cache without fetching again, calls=%d", fakeLibrary.callCount())
	}
	secondMetadata := second["metadata"].(map[string]any)
	if secondMetadata["cacheHitCount"] != 3 || secondMetadata["cacheMissCount"] != 0 || secondMetadata["loadedEpisodeCount"] != 3 {
		t.Fatalf("second search metadata should expose warm-cache hits: %+v", secondMetadata)
	}
	if second["candidateCount"].(int) == 0 {
		t.Fatalf("warm-cache search should keep matching behavior: %+v", second)
	}
}

func TestSearchFullTextResultRefetchesChangedEtagAndReportsFailures(t *testing.T) {
	fakeLibrary := newReaderAssistantCountingLibrary(3, 0)
	service := NewService(Dependencies{Library: fakeLibrary, StateDir: t.TempDir()})
	contextInfo := readerAssistantBenchmarkContext(3)

	service.searchFullTextResult(t.Context(), contextInfo, "needle", 1, 3, 10)
	fakeLibrary.episodes["2"] = readerAssistantTestEpisode("2", "etag-2b", "updated needle body")
	delete(fakeLibrary.episodes, "3")
	contextInfo = readerAssistantBenchmarkContext(3)
	contextInfo.TocEpisodes[1].ContentEtag = "etag-2b"
	contextInfo.TocEpisodes[2].ContentEtag = "etag-3b"

	result := service.searchFullTextResult(t.Context(), contextInfo, "needle", 1, 3, 10)
	if fakeLibrary.calls["2"] != 2 {
		t.Fatalf("changed ETag episode should be fetched again, calls=%v", fakeLibrary.calls)
	}
	metadata := result["metadata"].(map[string]any)
	if metadata["cacheHitCount"] != 1 || metadata["cacheMissCount"] != 2 || metadata["failedEpisodeCount"] != 1 {
		t.Fatalf("metadata should expose partial cache hits and failed episodes: %+v", metadata)
	}
}

func TestSearchFullTextResultDoesNotSaveWhenTocEtagIsEmpty(t *testing.T) {
	fakeLibrary := newReaderAssistantCountingLibrary(1, 0)
	service := NewService(Dependencies{Library: fakeLibrary, StateDir: t.TempDir()})
	contextInfo := readerAssistantBenchmarkContext(1)
	contextInfo.TocEpisodes[0].ContentEtag = ""

	service.searchFullTextResult(t.Context(), contextInfo, "needle", 1, 1, 10)
	contextInfo.HitRegistry = NewHitRegistry()
	result := service.searchFullTextResult(t.Context(), contextInfo, "needle", 1, 1, 10)
	if fakeLibrary.callCount() != 2 {
		t.Fatalf("empty TOC ETag should not create a reusable persistent cache row, calls=%d", fakeLibrary.callCount())
	}
	metadata := result["metadata"].(map[string]any)
	if metadata["cacheDisabledCount"] != 1 || metadata["cacheHitCount"] != 0 {
		t.Fatalf("empty TOC ETag should be reported as cache disabled: %+v", metadata)
	}
}

func BenchmarkSearchFullTextResultCache(b *testing.B) {
	const episodeCount = 80
	for _, tc := range []struct {
		name     string
		stateDir string
		prewarm  bool
	}{
		{name: "cache_disabled_fetch_each_episode"},
		{name: "warm_persistent_cache", stateDir: b.TempDir(), prewarm: true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			fakeLibrary := newReaderAssistantCountingLibrary(episodeCount, 250*time.Microsecond)
			service := NewService(Dependencies{Library: fakeLibrary, StateDir: tc.stateDir})
			if tc.prewarm {
				service.searchFullTextResult(context.Background(), readerAssistantBenchmarkContext(episodeCount), "needle", 1, episodeCount, 20)
				fakeLibrary.resetCalls()
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				result := service.searchFullTextResult(context.Background(), readerAssistantBenchmarkContext(episodeCount), "needle", 1, episodeCount, 20)
				if result["candidateCount"].(int) == 0 {
					b.Fatal("expected full-text candidates")
				}
			}
			b.ReportMetric(float64(fakeLibrary.callCount())/float64(b.N), "fetches/op")
		})
	}
}

type readerAssistantCountingLibrary struct {
	episodes map[string]*library.EpisodeResponse
	calls    map[string]int
	delay    time.Duration
}

func newReaderAssistantCountingLibrary(episodeCount int, delay time.Duration) *readerAssistantCountingLibrary {
	episodes := map[string]*library.EpisodeResponse{}
	for i := 1; i <= episodeCount; i++ {
		index := strconv.Itoa(i)
		text := fmt.Sprintf("episode %03d needle %s", i, strings.Repeat("body ", 16))
		episodes[index] = readerAssistantTestEpisode(index, "etag-"+index, text)
	}
	return &readerAssistantCountingLibrary{episodes: episodes, calls: map[string]int{}, delay: delay}
}

func (l *readerAssistantCountingLibrary) GetToc(context.Context, string) (*library.TocResponse, error) {
	return nil, nil
}

func (l *readerAssistantCountingLibrary) GetEpisode(_ context.Context, _ string, episodeIndex string) (*library.EpisodeResponse, error) {
	if l.delay > 0 {
		time.Sleep(l.delay)
	}
	l.calls[episodeIndex]++
	episode := l.episodes[episodeIndex]
	if episode == nil {
		return nil, nil
	}
	copied := *episode
	return &copied, nil
}

func (l *readerAssistantCountingLibrary) callCount() int {
	total := 0
	for _, count := range l.calls {
		total += count
	}
	return total
}

func (l *readerAssistantCountingLibrary) resetCalls() {
	l.calls = map[string]int{}
}

func readerAssistantBenchmarkContext(episodeCount int) Context {
	episodes := make([]library.TocEpisodeSummary, 0, episodeCount)
	for i := 1; i <= episodeCount; i++ {
		index := strconv.Itoa(i)
		episodes = append(episodes, library.TocEpisodeSummary{
			EpisodeIndex: index,
			Title:        "Episode " + index,
			ContentEtag:  "etag-" + index,
		})
	}
	return Context{
		NovelID:              "novel-1",
		CurrentEpisodeIndex:  strconv.Itoa(episodeCount),
		CurrentEpisodeNumber: episodeCount,
		TocEpisodes:          episodes,
		HitRegistry:          NewHitRegistry(),
	}
}

func readerAssistantTestEpisode(index string, contentEtag string, text string) *library.EpisodeResponse {
	return &library.EpisodeResponse{
		NovelID:      "novel-1",
		EpisodeIndex: index,
		Title:        "Episode " + index,
		ContentEtag:  contentEtag,
		ReaderDocument: library.ReaderDocument{Blocks: []library.ReaderBlock{{
			Type:    "paragraph",
			Section: "body",
			Inlines: []library.ReaderInline{{Type: "text", Text: text}},
		}}},
	}
}

func TestListCharactersCountsOnlyVisibleProfilesAndExposesTruncation(t *testing.T) {
	stateDir := t.TempDir()
	novelID := "fixture-list"
	generated := make([]characters.GeneratedCharacter, 0, 22)
	for i := 1; i <= 22; i++ {
		start := "1"
		if i == 22 {
			start = "2"
		}
		generated = append(generated, characters.GeneratedCharacter{CanonicalName: fmt.Sprintf("合成人物%02d", i), CanonicalEpisodeIndex: start, FirstAppearanceEpisodeIndex: start})
	}
	if err := extractiontest.SaveGeneratedSummary(stateDir, novelID, "2", generated); err != nil {
		t.Fatal(err)
	}
	service := NewService(Dependencies{StateDir: stateDir})
	toc := []library.TocEpisodeSummary{{EpisodeIndex: "1"}, {EpisodeIndex: "2"}, {EpisodeIndex: "3"}}
	early := service.listCharactersResult(novelID, "1", toc)
	if early["status"] != "ready" || early["totalCount"] != 21 || early["returnedCount"] != 20 || early["truncated"] != true || early["fallbackTool"] != "lookup_character" {
		t.Fatalf("unexpected early list metadata: %+v", early)
	}
	later := service.listCharactersResult(novelID, "3", toc)
	if later["status"] != "partial" || later["totalCount"] != 22 || later["returnedCount"] != 20 || later["truncated"] != true || *later["processedUpToEpisodeIndex"].(*string) != "2" {
		t.Fatalf("truncation and partial generation must be independent: %+v", later)
	}
	hint, _ := later["fallbackHint"].(string)
	if later["fallbackTool"] != "search_full_text" || !strings.Contains(hint, "未処理の既読範囲") || !strings.Contains(hint, "lookup_character") {
		t.Fatalf("partial truncated list must explain both paths: %+v", later)
	}
	scope := readerAssistantContext{NovelID: novelID, CurrentEpisodeIndex: "1", TocEpisodes: toc}
	lookup := service.executeReaderAssistantTool(t.Context(), scope, "lookup_character", `{"name":"合成人物21"}`).Result
	if lookup["matchStatus"] != "found" || lookup["totalCount"] != 1 || lookup["returnedCount"] != 1 || lookup["truncated"] != false {
		t.Fatalf("lookup must find a person outside the first page: %+v", lookup)
	}
}

func TestLookupTermCombinesNormalizedMatchingWithGeneratedBoundary(t *testing.T) {
	stateDir := t.TempDir()
	novelID := "fixture-term-lookup"
	if err := extractiontest.SaveGeneratedSummary(stateDir, novelID, "2", nil); err != nil {
		t.Fatal(err)
	}
	generated := []terms.GeneratedTerm{
		{Term: "ＬＵＮＡ", ReadingHistory: []terms.TextVersion{{Text: "るな", EpisodeIndex: "1"}}, DescriptionHistory: []terms.HistoryVersion{{Text: "公開される説明", EpisodeIndex: "1"}, {Text: "未生成の話の説明", EpisodeIndex: "3"}}},
		{Term: "Luna", DescriptionHistory: []terms.HistoryVersion{{Text: "別の用語", EpisodeIndex: "2"}}},
		{Term: "未来語", DescriptionHistory: []terms.HistoryVersion{{Text: "生成境界より後ろ", EpisodeIndex: "3"}}},
	}
	if err := extractiontest.SaveGeneratedTerms(stateDir, novelID, "3", generated, nil, nil); err != nil {
		t.Fatal(err)
	}
	service := NewService(Dependencies{StateDir: stateDir})
	scope := readerAssistantContext{NovelID: novelID, CurrentEpisodeIndex: "3", SpoilerBoundaryEpisodeIndex: "1", TocEpisodes: []library.TocEpisodeSummary{{EpisodeIndex: "1"}, {EpisodeIndex: "2"}, {EpisodeIndex: "3"}}}
	lookup := func(text string) map[string]any {
		return service.executeReaderAssistantTool(t.Context(), scope, "lookup_term", mustJSON(map[string]string{"name": text})).Result
	}
	early := lookup("　lUna　")
	if early["status"] != "ready" || early["matchStatus"] != "found" || early["returnedCount"] != 1 || early["terms"].([]map[string]any)[0]["description"] != "公開される説明" {
		t.Fatalf("unexpected early term lookup: %+v", early)
	}
	if got := lookup("るな"); got["matchStatus"] != "not_found" {
		t.Fatalf("lookup matched reading: %+v", got)
	}
	scope.SpoilerBoundaryEpisodeIndex = "3"
	if got := lookup("luna"); got["status"] != "partial" || got["matchStatus"] != "ambiguous" || got["totalCount"] != 2 || got["fallbackTool"] != "search_full_text" {
		t.Fatalf("unexpected partial term lookup: %+v", got)
	}
	if got := lookup("未来語"); got["status"] != "partial" || got["matchStatus"] != "not_found" || got["returnedCount"] != 0 {
		t.Fatalf("term beyond committed boundary exposed: %+v", got)
	}
	scope.NovelID = "missing"
	if got := lookup("luna"); got["status"] != "not_generated" || got["matchStatus"] != nil || got["truncated"] != false {
		t.Fatalf("missing extraction incorrectly treated as a miss: %+v", got)
	}
}

func TestKnowledgeToolDefinitionsSeparateListAndLookup(t *testing.T) {
	names := map[string]ai.ToolFunction{}
	for _, tool := range readerAssistantToolDefinitions() {
		names[tool.Function.Name] = tool.Function
	}
	for _, old := range []string{"get_character_snapshot", "get_term_snapshot"} {
		if _, ok := names[old]; ok {
			t.Fatalf("old tool advertised: %s", old)
		}
	}
	for _, name := range []string{"list_characters", "list_terms", "lookup_character", "lookup_term"} {
		fn, ok := names[name]
		if !ok || fn.Description == "" {
			t.Fatalf("missing tool or description: %s", name)
		}
		schema := fn.Parameters.(map[string]any)
		props := schema["properties"].(map[string]any)
		if strings.HasPrefix(name, "lookup_") {
			if required, ok := schema["required"].([]string); !ok || len(required) != 1 || required[0] != "name" || len(props) != 1 {
				t.Fatalf("lookup must take only required name: %s %+v", name, schema)
			}
		} else if len(props) != 0 || !strings.Contains(fn.Description, "totalCount") || !strings.Contains(fn.Description, "truncated") {
			t.Fatalf("list description or arguments invalid: %s %+v", name, fn)
		}
	}
}

func TestVolumeRangesRespectBoundary(t *testing.T) {
	first, second, future := "上巻", "中巻", "先の巻"
	episodes := []library.TocEpisodeSummary{{VolumeID: 4, Chapter: &first}, {VolumeID: 1, Chapter: &second}, {VolumeID: 1, Chapter: &second}, {VolumeID: 2, Chapter: &future}}
	input := buildReaderAssistantInput(readerAssistantContext{TocEpisodes: episodes, SpoilerBoundaryEpisodeNumber: 2})
	if !strings.Contains(input, "上巻") || !strings.Contains(input, "中巻") || !strings.Contains(input, "第2話〜第2話") || strings.Contains(input, "先の巻") {
		t.Fatal(input)
	}
}
