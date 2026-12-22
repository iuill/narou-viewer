package readertools

import (
	"context"
	"errors"
	"fmt"
	"narou-viewer/apps/viewer-api-go/internal/application/airuntime"
	"narou-viewer/apps/viewer-api-go/internal/extractiontest"
	"narou-viewer/apps/viewer-api-go/internal/viewerfixture"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/store"

	_ "modernc.org/sqlite"
)

func TestReaderAssistantToolContextUsesBoundaryTools(t *testing.T) {
	dataDir := viewerfixture.New(t)
	stateStore := store.New(dataDir)
	if err := stateStore.Initialize(); err != nil {
		t.Fatalf("initialize store: %v", err)
	}
	if err := extractiontest.EnsureLegacyDirs(filepath.Join(dataDir, "state")); err != nil {
		t.Fatalf("initialize character state dirs: %v", err)
	}
	server := NewService(Dependencies{StateDir: filepath.Join(dataDir, "state"), Library: library.NewService(filepath.Join(dataDir, "novel-fetcher")), Settings: stateStore})
	novelID := library.NovelID(library.Work{ID: 1, Site: "syosetu", SiteWorkID: "n1234"})
	toc, err := server.Library.GetToc(context.Background(), novelID)
	if err != nil || toc == nil || len(toc.Episodes) < 1 {
		t.Fatalf("fixture should include episodes: toc=%+v err=%v", toc, err)
	}
	current, err := server.Library.GetEpisode(context.Background(), novelID, toc.Episodes[0].EpisodeIndex)
	if err != nil || current == nil {
		t.Fatalf("load current fixture episode: episode=%+v err=%v", current, err)
	}
	previous := server.previousEpisodeResult(t.Context(), novelID, toc.Title, current.EpisodeIndex, toc.Episodes)
	if previous["status"] != "not_available" {
		t.Fatalf("previous=%v", previous)
	}
	search := server.searchEpisodesResultInRange(t.Context(), novelID, "本文", toc.Episodes, 1, 1)
	if len(search["matches"].([]map[string]any)) == 0 {
		t.Fatalf("search=%v", search)
	}
	if EpisodeNumberByIndex(toc.Episodes, "missing") != 0 {
		t.Fatal("unknown episode")
	}
	fakeSixEpisodeToc := []library.TocEpisodeSummary{
		{EpisodeIndex: "1", Title: "Episode 1"},
		{EpisodeIndex: "2", Title: "Episode 2"},
		{EpisodeIndex: "3", Title: "Episode 3"},
		{EpisodeIndex: "4", Title: "Episode 4"},
		{EpisodeIndex: "5", Title: "Episode 5"},
		{EpisodeIndex: "6", Title: "Episode 6"},
	}
	recentStart, recentEnd, err := resolveReaderAssistantEpisodeRange(Context{
		CurrentEpisodeIndex:          "6",
		CurrentEpisodeNumber:         6,
		SpoilerBoundaryEpisodeIndex:  "5",
		SpoilerBoundaryEpisodeNumber: 5,
		TocEpisodes:                  fakeSixEpisodeToc,
		RecentPreviousEpisodeCount:   RecentPreviousEpisodeCount("直近5話の流れを要約して"),
	}, map[string]any{})
	if err != nil || recentStart != 1 || recentEnd != 5 {
		t.Fatalf("recent previous range should exclude current episode: start=%d end=%d err=%v", recentStart, recentEnd, err)
	}
	inclusiveStart, inclusiveEnd, err := resolveReaderAssistantEpisodeRange(Context{
		CurrentEpisodeIndex:          "6",
		CurrentEpisodeNumber:         6,
		SpoilerBoundaryEpisodeIndex:  "6",
		SpoilerBoundaryEpisodeNumber: 6,
		TocEpisodes:                  fakeSixEpisodeToc,
		RecentPreviousEpisodeCount:   RecentPreviousEpisodeCount("直近5話の流れを要約して"),
	}, map[string]any{})
	if err != nil || inclusiveStart != 2 || inclusiveEnd != 6 {
		t.Fatalf("current-inclusive recent range should end at current episode: start=%d end=%d err=%v", inclusiveStart, inclusiveEnd, err)
	}
	explicitStart, explicitEnd, err := resolveReaderAssistantEpisodeRange(Context{
		CurrentEpisodeIndex:          "6",
		CurrentEpisodeNumber:         6,
		SpoilerBoundaryEpisodeIndex:  "6",
		SpoilerBoundaryEpisodeNumber: 6,
		TocEpisodes:                  fakeSixEpisodeToc,
		RecentPreviousEpisodeCount:   RecentPreviousEpisodeCount("直近5話の流れを要約して"),
	}, map[string]any{"startEpisodeNumber": 1, "endEpisodeNumber": 6})
	if err != nil || explicitStart != 1 || explicitEnd != 6 {
		t.Fatalf("explicit tool range should not be overridden by recent previous intent: start=%d end=%d err=%v", explicitStart, explicitEnd, err)
	}
	parsedEpisodeNumber, err := readerAssistantEpisodeNumberArg(" 4 ", 1, 6)
	if err != nil || parsedEpisodeNumber != 4 {
		t.Fatalf("episode number string should parse: number=%d err=%v", parsedEpisodeNumber, err)
	}
	floatEpisodeNumber, err := readerAssistantEpisodeNumberArg(float64(5), 1, 6)
	if err != nil || floatEpisodeNumber != 5 {
		t.Fatalf("episode number float should parse when integral: number=%d err=%v", floatEpisodeNumber, err)
	}
	if _, err := readerAssistantEpisodeNumberArg(float64(5.5), 1, 6); err == nil {
		t.Fatal("fractional episode number should be rejected")
	}
	if !readerAssistantEpisodeVisible(Context{CurrentEpisodeIndex: "6", TocEpisodes: fakeSixEpisodeToc}, "5") {
		t.Fatal("episode before current index should be visible")
	}
	boundedContext := Context{
		CurrentEpisodeIndex:          "6",
		CurrentEpisodeNumber:         6,
		SpoilerBoundaryEpisodeIndex:  "5",
		SpoilerBoundaryEpisodeNumber: 5,
		CurrentEpisodeRef:            map[string]any{"episodeIndex": "6", "title": "Episode 6"},
		CurrentExcerpt:               "boundary hidden excerpt",
		TocEpisodes:                  fakeSixEpisodeToc,
	}
	if readerAssistantEpisodeVisible(boundedContext, "6") || !readerAssistantEpisodeVisible(boundedContext, "5") {
		t.Fatal("visibility should use the spoiler boundary independently from the current episode")
	}
	boundedCurrentResult := server.ExecuteTool(context.Background(), boundedContext, "get_current_episode", `{}`)
	if boundedCurrentResult.Name != "get_current_episode" ||
		boundedCurrentResult.Result["excerpt"] != "" ||
		boundedCurrentResult.Result["currentEpisode"].(map[string]any)["episodeIndex"] != "6" {
		t.Fatalf("current episode outside the boundary should return metadata without an excerpt: %+v", boundedCurrentResult)
	}
	if readerAssistantEpisodeVisible(Context{CurrentEpisodeIndex: "6", TocEpisodes: fakeSixEpisodeToc}, "missing") {
		t.Fatal("missing episode should not be visible")
	}
	if message := ToolResultMessage("load_episode_range"); message != "既読範囲の本文を確認しました。" {
		t.Fatalf("tool result message should be formal completion text: %s", message)
	}
	fakeTwoEpisodeToc := []library.TocEpisodeSummary{
		{EpisodeIndex: toc.Episodes[0].EpisodeIndex, Title: "Episode 1"},
		{EpisodeIndex: "2", Title: "Episode 2"},
	}
	previousReady := server.previousEpisodeResult(context.Background(), novelID, toc.Title, "2", fakeTwoEpisodeToc)
	if previousReady["status"] != "ready" {
		t.Fatalf("synthetic second episode should load first episode as previous: %+v", previousReady)
	}
	if (&Service{}).loadEpisodeRangeResult(context.Background(), novelID, toc.Title, fakeTwoEpisodeToc, 1, 2) != nil {
		t.Fatal("nil-library range load should be unavailable")
	}
	if episodeReference(nil) != nil {
		t.Fatal("nil episode reference should stay nil")
	}
	if episode, err := (&Service{}).Episode(context.Background(), novelID, "1"); err != nil || episode != nil {
		t.Fatalf("nil-library episode loader should return nil without error: episode=%+v err=%v", episode, err)
	}
	emptySnapshot := NewService(Dependencies{StateDir: t.TempDir()}).ExecuteTool(t.Context(), Context{NovelID: "missing", CurrentEpisodeIndex: "1"}, "list_characters", `{}`).Result
	if emptySnapshot["status"] != "not_generated" {
		t.Fatalf("missing character snapshot should be not_generated: %+v", emptySnapshot)
	}
	if config, err := (&Service{}).ResolveConfig(); err != nil || config != nil {
		t.Fatalf("nil-store reader config should be empty: config=%+v err=%v", config, err)
	}
}

func TestReaderAssistantToolExecutionBranches(t *testing.T) {
	dataDir := viewerfixture.New(t)
	stateStore := store.New(dataDir)
	if err := stateStore.Initialize(); err != nil {
		t.Fatalf("initialize store: %v", err)
	}
	server := NewService(Dependencies{StateDir: filepath.Join(dataDir, "state"), Library: library.NewService(filepath.Join(dataDir, "novel-fetcher")), Settings: stateStore})
	novelID := library.NovelID(library.Work{ID: 1, Site: "syosetu", SiteWorkID: "n1234"})
	toc, err := server.Library.GetToc(context.Background(), novelID)
	if err != nil || toc == nil || len(toc.Episodes) == 0 {
		t.Fatalf("load toc: toc=%+v err=%v", toc, err)
	}
	current, err := server.Library.GetEpisode(context.Background(), novelID, toc.Episodes[0].EpisodeIndex)
	if err != nil || current == nil {
		t.Fatalf("load current episode: episode=%+v err=%v", current, err)
	}
	contextInfo := Context{
		NovelID:                    novelID,
		NovelTitle:                 toc.Title,
		CurrentEpisodeIndex:        current.EpisodeIndex,
		CurrentEpisodeNumber:       1,
		CurrentEpisodeRef:          episodeReference(current),
		CurrentExcerpt:             BodyText(current.ReaderDocument),
		CurrentPosition:            0,
		Message:                    "直近1話",
		TocEpisodes:                toc.Episodes,
		RecentPreviousEpisodeCount: 1,
		HitRegistry:                NewHitRegistry(),
	}

	currentResult := server.ExecuteTool(context.Background(), contextInfo, "get_current_episode", `{}`)
	if currentResult.Result["excerpt"] == "" {
		t.Fatalf("current-inclusive requests should expose the current excerpt: %+v", currentResult)
	}
	rangeResult := server.ExecuteTool(context.Background(), contextInfo, "load_episode_range", `{"startEpisodeNumber":1,"endEpisodeNumber":1}`)
	if rangeResult.Name != "load_episode_range" || rangeResult.Result["episodeCount"].(int) == 0 {
		t.Fatalf("load_episode_range should load fixture episode: %+v", rangeResult)
	}
	summaryResult := server.ExecuteTool(context.Background(), contextInfo, "load_episode_range", `{"startEpisodeNumber":1,"endEpisodeNumber":1,"output":"summary","summaryPurpose":"plot","summaryFocus":"流れ"}`)
	if summaryResult.Name != "load_episode_range" || summaryResult.Result["generatedBy"] != "local" {
		t.Fatalf("summary range should use local summarizer result: %+v", summaryResult)
	}
	if summaryResult.Result["summaryPurpose"] != "plot" || summaryResult.Result["summaryFocus"] != "流れ" {
		t.Fatalf("summary range should preserve requested log fields: %+v", summaryResult)
	}
	rangeRecovery := readerAssistantToolRecovery("load_episode_range", fmtEpisodeRangeError(readerAssistantMaxEpisodeRangeCount))
	if !strings.Contains(rangeRecovery.Result["guidance"].(string), "第1〜20話") || !strings.Contains(rangeRecovery.Result["guidance"].(string), "第21〜30話") {
		t.Fatalf("range recovery guidance should suggest concrete split ranges: %+v", rangeRecovery)
	}
	searchResult := server.ExecuteTool(context.Background(), contextInfo, "search_episodes", `{"query":"本文","startEpisodeNumber":1,"endEpisodeNumber":1}`)
	if searchResult.Name != "search_episodes" || len(searchResult.Result["matches"].([]map[string]any)) == 0 {
		t.Fatalf("search_episodes should find fixture text: %+v", searchResult)
	}
	fullTextResult := server.ExecuteTool(context.Background(), contextInfo, "search_full_text", `{"query":"本文","maxResults":10}`)
	fullTextMatches := fullTextResult.Result["matches"].([]map[string]any)
	if fullTextResult.Name != "search_full_text" || len(fullTextMatches) == 0 || fullTextMatches[0]["hitId"] == "" {
		t.Fatalf("search_full_text should return registered hits: %+v", fullTextResult)
	}
	if fullTextResult.Result["returnedCount"] != len(fullTextMatches) || fullTextResult.Result["candidateCount"].(int) < len(fullTextMatches) {
		t.Fatalf("search_full_text should expose result counts: %+v", fullTextResult)
	}
	if len(fullTextResult.Result["topMatches"].([]map[string]any)) == 0 {
		t.Fatalf("search_full_text should expose top matches: %+v", fullTextResult)
	}
	if metadata, ok := fullTextResult.Result["metadata"].(map[string]any); !ok || metadata["candidateCount"] != fullTextResult.Result["candidateCount"] {
		t.Fatalf("search_full_text should expose metadata counts: %+v", fullTextResult)
	}
	truncatedResult := server.ExecuteTool(context.Background(), contextInfo, "search_full_text", `{"query":"本文","maxResults":1}`)
	truncatedMatches := truncatedResult.Result["matches"].([]map[string]any)
	if truncatedResult.Result["returnedCount"] != len(truncatedMatches) || truncatedResult.Result["candidateCount"].(int) < len(truncatedMatches) {
		t.Fatalf("truncated search should expose consistent counts: %+v", truncatedResult)
	}
	if truncatedResult.Result["candidateCount"].(int) > 1 && truncatedResult.Result["truncated"] != true {
		t.Fatalf("truncated search should flag truncation: %+v", truncatedResult)
	}
	if truncatedResult.Result["candidateCount"].(int) > 1 && truncatedResult.Result["topMatchesTruncated"] != true {
		t.Fatalf("truncated search should flag top match truncation: %+v", truncatedResult)
	}
	passageResult := server.ExecuteTool(context.Background(), contextInfo, "load_passages", fmt.Sprintf(`{"hitIds":[%q],"contextChars":400}`, fullTextMatches[0]["hitId"]))
	if passageResult.Name != "load_passages" || len(passageResult.Result["passages"].([]map[string]any)) != 1 {
		t.Fatalf("load_passages should load hit context: %+v", passageResult)
	}
	passage := passageResult.Result["passages"].([]map[string]any)[0]
	passageRange := passage["range"].(map[string]any)
	passageStart := passageRange["start"].(int)
	passageEnd := passageRange["end"].(int)
	passagePosition := passage["position"].(int)
	passageText := passage["text"].(string)
	if passageStart > passagePosition || passageEnd <= passagePosition || !strings.Contains(passageText, "本文") {
		t.Fatalf("load_passages should return Japanese hit context with a covering range: %+v", passage)
	}
	missingPassage := server.ExecuteTool(context.Background(), contextInfo, "load_passages", `{"hitIds":["missing"],"contextChars":400}`)
	if missingPassage.Name != "tool_recovery" || missingPassage.Result["toolName"] != "load_passages" {
		t.Fatalf("missing hit should return tool recovery: %+v", missingPassage)
	}
	badFullText := server.ExecuteTool(context.Background(), contextInfo, "search_full_text", `{"query":"本文","maxResults":51}`)
	if badFullText.Name != "tool_recovery" || badFullText.Result["toolName"] != "search_full_text" {
		t.Fatalf("bad full text arguments should return tool recovery: %+v", badFullText)
	}
	longQuery := strings.Repeat("あ", readerAssistantMaxFullTextQueryRunes+1)
	badFullTextQuery := server.ExecuteTool(context.Background(), contextInfo, "search_full_text", fmt.Sprintf(`{"query":%q}`, longQuery))
	if badFullTextQuery.Name != "tool_recovery" || badFullTextQuery.Result["toolName"] != "search_full_text" {
		t.Fatalf("long full text query should return tool recovery: %+v", badFullTextQuery)
	}
	manyTermQuery := "one two three four five six seven"
	badFullTextTerms := server.ExecuteTool(context.Background(), contextInfo, "search_full_text", fmt.Sprintf(`{"query":%q}`, manyTermQuery))
	if badFullTextTerms.Name != "tool_recovery" || badFullTextTerms.Result["toolName"] != "search_full_text" {
		t.Fatalf("full text query with too many terms should return tool recovery: %+v", badFullTextTerms)
	}
	badPassages := server.ExecuteTool(context.Background(), contextInfo, "load_passages", `{"hitIds":[]}`)
	if badPassages.Name != "tool_recovery" || badPassages.Result["toolName"] != "load_passages" {
		t.Fatalf("bad passage arguments should return tool recovery: %+v", badPassages)
	}
	recovery := server.ExecuteTool(context.Background(), contextInfo, "load_episode", `{"episodeIndex":"999"}`)
	if recovery.Name != "tool_recovery" || recovery.Result["toolName"] != "load_episode" {
		t.Fatalf("out-of-bound load should return tool recovery: %+v", recovery)
	}
	badSearch := server.ExecuteTool(context.Background(), contextInfo, "search_episodes", `{}`)
	if badSearch.Name != "tool_recovery" {
		t.Fatalf("blank search should return tool recovery: %+v", badSearch)
	}
	if _, _, err := resolveReaderAssistantSearchRange(contextInfo, map[string]any{"startEpisodeNumber": 1, "endEpisodeNumber": 99}); err == nil {
		t.Fatal("search range beyond current episode should return an error")
	}
	if _, _, err := resolveReaderAssistantEpisodeRange(contextInfo, map[string]any{"startEpisodeNumber": 1.5}); err == nil {
		t.Fatal("fractional episode number should return an error")
	}
	if RecentPreviousEpisodeCount("現在話も含めて直近5話") != 0 {
		t.Fatal("current-inclusive recent request should not become previous-only")
	}
	if args := decodeToolArguments(`bad json`); len(args) != 0 {
		t.Fatalf("invalid tool arguments should decode to empty map: %+v", args)
	}
	if jsonText := mustJSON(make(chan int)); jsonText != "{}" {
		t.Fatalf("unmarshalable tool result should fall back to empty object: %s", jsonText)
	}
	previous := server.ExecuteTool(context.Background(), contextInfo, "get_previous_episode", `{}`)
	if previous.Name != "get_previous_episode" || previous.Result["status"] != "not_available" {
		t.Fatalf("first episode previous tool should be not_available: %+v", previous)
	}
	snapshot := server.ExecuteTool(context.Background(), contextInfo, "list_characters", `{}`)
	if snapshot.Name != "list_characters" || snapshot.Result["status"] == "" {
		t.Fatalf("character snapshot tool should return a status: %+v", snapshot)
	}
	if snapshot.Result["status"] == "not_generated" && snapshot.Result["fallbackTool"] != "search_full_text" {
		t.Fatalf("not_generated character snapshot should suggest full text fallback: %+v", snapshot)
	}
	termSnapshot := server.ExecuteTool(context.Background(), contextInfo, "list_terms", `{}`)
	if termSnapshot.Name != "list_terms" || termSnapshot.Result["status"] == "" {
		t.Fatalf("term snapshot tool should return a status: %+v", termSnapshot)
	}
	if termSnapshot.Result["status"] == "not_generated" && termSnapshot.Result["fallbackTool"] != "search_full_text" {
		t.Fatalf("not_generated term snapshot should suggest full text fallback: %+v", termSnapshot)
	}
	unsupported := server.ExecuteTool(context.Background(), contextInfo, "missing_tool", `{}`)
	if unsupported.Name != "tool_recovery" {
		t.Fatalf("unsupported tool should return recovery: %+v", unsupported)
	}
}
func TestReaderAssistantFullTextToolValidationBranches(t *testing.T) {
	contextInfo := Context{
		NovelID:              "novel-a",
		CurrentEpisodeIndex:  "2",
		CurrentEpisodeNumber: 2,
		TocEpisodes: []library.TocEpisodeSummary{
			{EpisodeIndex: "1", Title: "第一話"},
			{EpisodeIndex: "2", Title: "第二話"},
		},
		HitRegistry: NewHitRegistry(),
	}
	if start, end, err := resolveReaderAssistantFullTextSearchRange(contextInfo, map[string]any{}); err != nil || start != 1 || end != 2 {
		t.Fatalf("default full text range = %d..%d err=%v", start, end, err)
	}
	if _, _, err := resolveReaderAssistantFullTextSearchRange(contextInfo, map[string]any{"endEpisodeNumber": 3}); err == nil {
		t.Fatal("full text range should reject spoiler boundary overflow")
	}
	if maxResults, err := readerAssistantMaxResultsArg(nil); err != nil || maxResults != readerAssistantDefaultFullTextResults {
		t.Fatalf("default maxResults = %d err=%v", maxResults, err)
	}
	if _, err := readerAssistantMaxResultsArg(float64(51)); err == nil {
		t.Fatal("maxResults should reject values above the limit")
	}
	if query, err := FullTextQueryArg("  alpha beta  "); err != nil || query != "alpha beta" {
		t.Fatalf("full text query normalization = %q err=%v", query, err)
	}
	if _, err := FullTextQueryArg(strings.Repeat("x", readerAssistantMaxFullTextQueryRunes+1)); err == nil {
		t.Fatal("full text query should reject long values")
	}
	if _, err := FullTextQueryArg("one two three four five six seven"); err == nil {
		t.Fatal("full text query should reject too many terms")
	}
	if contextChars, err := readerAssistantContextCharsArg("1200"); err != nil || contextChars != 1200 {
		t.Fatalf("contextChars string arg = %d err=%v", contextChars, err)
	}
	if _, err := readerAssistantContextCharsArg(float64(1.5)); err == nil {
		t.Fatal("contextChars should reject fractional numbers")
	}
	hitIDs, err := readerAssistantHitIDsArg([]any{"hit-1", "hit-1", "hit-2"})
	if err != nil || len(hitIDs) != 2 {
		t.Fatalf("hitIds should deduplicate non-empty values: ids=%+v err=%v", hitIDs, err)
	}
	if _, err := readerAssistantHitIDsArg([]any{"a", "b", "c", "d", "e", "f"}); err == nil {
		t.Fatal("hitIds should reject more than five ids")
	}
	terms := readerAssistantSearchTerms("alpha beta alpha")
	if len(terms) != 2 || terms[0] != "alpha" || terms[1] != "beta" {
		t.Fatalf("unexpected terms: %+v", terms)
	}
	limitedTerms := readerAssistantSearchTerms("one two three four five six seven")
	if len(limitedTerms) != readerAssistantMaxFullTextTerms {
		t.Fatalf("search terms should be capped: %+v", limitedTerms)
	}
	positions := readerAssistantFindQueryPositions("alpha beta alpha gamma", "alpha beta", terms, 3)
	if len(positions) == 0 || positions[0] != 0 {
		t.Fatalf("unexpected query positions: %+v", positions)
	}
	cooccurrencePositions := readerAssistantFindQueryPositions("alpha "+strings.Repeat("x", 300)+" beta alpha together.", "missing phrase", terms, 3)
	if len(cooccurrencePositions) != 3 || cooccurrencePositions[1] <= 0 {
		t.Fatalf("multi-term fallback should collect term candidates across the episode: %+v", cooccurrencePositions)
	}
	if isolatedPositions := readerAssistantFindQueryPositions("alpha "+strings.Repeat("x", 600)+" beta only there.", "missing phrase", terms, 3); len(isolatedPositions) != 2 {
		t.Fatalf("multi-term fallback should still keep recall for isolated term hits: %+v", isolatedPositions)
	}
	if score := readerAssistantTitleScore("alpha title", "alpha", terms); score <= 0 {
		t.Fatalf("title score should be positive: %f", score)
	}
	if score := readerAssistantFullTextScore("alpha beta gamma", 0, "alpha", terms, 0); score <= 1 {
		t.Fatalf("full text score should include exact match bonuses: %f", score)
	}
	if cooccurrenceScore, isolatedScore := readerAssistantFullTextScore("alpha beta gamma", 0, "missing", terms, 0), readerAssistantFullTextScore("alpha "+strings.Repeat("x", 600)+" beta", 0, "missing", terms, 0); cooccurrenceScore <= isolatedScore {
		t.Fatalf("co-occurring terms should score above isolated term hits: cooccurrence=%f isolated=%f", cooccurrenceScore, isolatedScore)
	}
	coverageCandidates := readerAssistantCoverageFullTextCandidates([]readerAssistantFullTextCandidate{
		{Episode: &library.EpisodeResponse{EpisodeIndex: "1"}, Number: 1, Position: 0, Score: 10},
		{Episode: &library.EpisodeResponse{EpisodeIndex: "2"}, Number: 2, Position: 0, Score: 9},
		{Episode: &library.EpisodeResponse{EpisodeIndex: "50"}, Number: 50, Position: 0, Score: 8},
		{Episode: &library.EpisodeResponse{EpisodeIndex: "100"}, Number: 100, Position: 0, Score: 7},
	}, []readerAssistantFullTextCandidate{
		{Episode: &library.EpisodeResponse{EpisodeIndex: "1"}, Number: 1, Position: 0, Score: 10},
	}, 4)
	if len(coverageCandidates) < 2 || coverageCandidates[0].Number == 1 {
		t.Fatalf("coverage candidates should add non-top hits across the range: %+v", coverageCandidates)
	}
	matchedEpisodeCount, firstMatchedEpisodeNumber, lastMatchedEpisodeNumber := readerAssistantFullTextDistribution(coverageCandidates)
	if matchedEpisodeCount == 0 || firstMatchedEpisodeNumber == nil || lastMatchedEpisodeNumber == nil {
		t.Fatalf("full text distribution should expose matched episode span")
	}
	if length := readerAssistantMatchLengthAt("alpha beta", 0, "alpha", terms); length != len([]rune("alpha")) {
		t.Fatalf("match length = %d", length)
	}
	if length := readerAssistantMatchLengthAt("beta alpha", 0, "missing", terms); length != len([]rune("beta")) {
		t.Fatalf("term fallback match length = %d", length)
	}
	if length := readerAssistantMatchLengthAt("gamma", 0, "missing", terms); length != 0 {
		t.Fatalf("missing match length = %d", length)
	}
	start, end := readerAssistantPassageRange("0123456789", 1, 2, 6)
	if start != 0 || end <= start {
		t.Fatalf("unexpected passage range near start: %d..%d", start, end)
	}
	start, end = readerAssistantPassageRange("0123456789", 20, 1, 6)
	if end != len([]rune("0123456789")) || start >= end {
		t.Fatalf("unexpected passage range past end: %d..%d", start, end)
	}
	if text := substringRunes("あいうえお", 1, 3); text != "いう" {
		t.Fatalf("substringRunes returned %q", text)
	}
	if text := substringRunes("abc", 5, 2); text != "" {
		t.Fatalf("out-of-range substringRunes returned %q", text)
	}
	if index := byteIndexForRuneOffset("あa", 1); index != len("あ") {
		t.Fatalf("byteIndexForRuneOffset returned %d", index)
	}
	if index := byteIndexForRuneOffset("abc", 99); index != -1 {
		t.Fatalf("missing byteIndexForRuneOffset returned %d", index)
	}
	if !intSliceContains([]int{1, 2}, 2) || intSliceContains([]int{1, 2}, 3) {
		t.Fatal("intSliceContains returned unexpected result")
	}
	if value := stringValue(testStringPtr("ok")); value != "ok" {
		t.Fatalf("stringValue returned %q", value)
	}
	if value := stringValue(nil); value != "" {
		t.Fatalf("nil stringValue returned %q", value)
	}
}
func TestReaderAssistantLoadPassagesRecoveryBranches(t *testing.T) {
	dataDir := viewerfixture.New(t)
	stateStore := store.New(dataDir)
	if err := stateStore.Initialize(); err != nil {
		t.Fatalf("initialize store: %v", err)
	}
	server := NewService(Dependencies{StateDir: filepath.Join(dataDir, "state"), Library: library.NewService(filepath.Join(dataDir, "novel-fetcher")), Settings: stateStore})
	novelID := library.NovelID(library.Work{ID: 1, Site: "syosetu", SiteWorkID: "n1234"})
	toc, err := server.Library.GetToc(context.Background(), novelID)
	if err != nil || toc == nil || len(toc.Episodes) == 0 {
		t.Fatalf("load toc: toc=%+v err=%v", toc, err)
	}
	current, err := server.Library.GetEpisode(context.Background(), novelID, toc.Episodes[0].EpisodeIndex)
	if err != nil || current == nil {
		t.Fatalf("load current episode: episode=%+v err=%v", current, err)
	}
	contextInfo := Context{
		NovelID:              novelID,
		NovelTitle:           toc.Title,
		CurrentEpisodeIndex:  current.EpisodeIndex,
		CurrentEpisodeNumber: 1,
		TocEpisodes:          toc.Episodes,
	}
	noSearch := server.loadPassagesResult(context.Background(), contextInfo, []string{"hit"}, 400)
	if noSearch.Name != "tool_recovery" {
		t.Fatalf("load_passages without registry should recover: %+v", noSearch)
	}

	contextInfo.HitRegistry = NewHitRegistry()
	contextInfo.HitRegistry.Hits["wrong-novel"] = readerAssistantSearchHit{
		NovelID:         "other",
		MaxEpisodeIndex: current.EpisodeIndex,
		EpisodeIndex:    current.EpisodeIndex,
		EpisodeNumber:   1,
		Title:           current.Title,
		Position:        0,
		ContentEtag:     current.ContentEtag,
	}
	wrongNovel := server.loadPassagesResult(context.Background(), contextInfo, []string{"wrong-novel"}, 400)
	if wrongNovel.Name != "tool_recovery" {
		t.Fatalf("wrong novel hit should recover: %+v", wrongNovel)
	}

	contextInfo.HitRegistry.Hits["changed"] = readerAssistantSearchHit{
		NovelID:         novelID,
		MaxEpisodeIndex: current.EpisodeIndex,
		EpisodeIndex:    current.EpisodeIndex,
		EpisodeNumber:   1,
		Title:           current.Title,
		Position:        0,
		ContentEtag:     "old-etag",
	}
	contentChanged := server.loadPassagesResult(context.Background(), contextInfo, []string{"changed"}, 400)
	if contentChanged.Name != "tool_recovery" {
		t.Fatalf("changed content hit should recover: %+v", contentChanged)
	}

	nilEpisode := (&Service{}).readerAssistantEpisodeText(context.Background(), "missing", "1", NewHitRegistry())
	if nilEpisode != nil {
		t.Fatalf("missing episode text should be nil: %+v", nilEpisode)
	}
	noMatches := server.SearchFullTextResult(context.Background(), Context{
		NovelID:              novelID,
		CurrentEpisodeIndex:  current.EpisodeIndex,
		CurrentEpisodeNumber: 1,
		TocEpisodes:          toc.Episodes,
	}, "zzzzzz-no-match", 1, 1, 5)
	if len(noMatches["matches"].([]map[string]any)) != 0 {
		t.Fatalf("unexpected full text matches: %+v", noMatches)
	}
}
func TestResolveOpenRouterMaxOutputTokensRejectsContextOverflow(t *testing.T) {
	modelID := "openrouter/context-overflow-model"
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" || r.URL.Query().Get("q") != modelID {
			t.Fatalf("unexpected model metadata request: path=%s query=%s", r.URL.Path, r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{
			"data": [{
				"id": "openrouter/context-overflow-model",
				"context_length": 1000,
				"top_provider": {
					"context_length": 1000,
					"max_completion_tokens": 500
				}
			}]
		}`))
	}))
	defer provider.Close()
	t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)

	if _, err := airuntime.ResolveOpenRouterMaxOutputTokens(context.Background(), "dummy-openrouter-key-realish-overflow", modelID, nil, 12000, 800, ErrContextTooLarge); !errors.Is(err, ErrContextTooLarge) {
		t.Fatalf("context overflow should be reported as a hard error, got %v", err)
	}
}

func TestOpenRouterTokenEstimateHelpersCoverStructuredPayloads(t *testing.T) {
	messages := []ai.ChatMessage{{
		Role:    "assistant",
		Content: map[string]any{"answer": "本文"},
		ToolCalls: []ai.ToolCall{{
			Function: ai.ToolCallFunction{Name: "load_episode", Arguments: `{"episodeIndex":"1"}`},
		}},
	}}
	messageTokens := airuntime.EstimateChatMessagesTokenCount(messages)
	if messageTokens <= 0 {
		t.Fatalf("structured messages should produce a positive estimate: %d", messageTokens)
	}
	withToolSchema := airuntime.EstimateOpenRouterChatRequestTokens(messages, Definitions(), nil)
	if withToolSchema <= messageTokens {
		t.Fatalf("serialized tool schema should increase estimate: messages=%d withTools=%d", messageTokens, withToolSchema)
	}
	fallbackTokens := airuntime.EstimateOpenRouterChatRequestTokens(messages, nil, map[string]any{"bad": func() {}})
	if fallbackTokens != messageTokens {
		t.Fatalf("unserializable request metadata should fall back to messages estimate: got=%d want=%d", fallbackTokens, messageTokens)
	}
}
func testStringPtr(value string) *string {
	return &value
}
