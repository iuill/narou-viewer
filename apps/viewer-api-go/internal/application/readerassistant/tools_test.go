package readerassistant

import (
	"context"
	"errors"
	"fmt"
	"narou-viewer/apps/viewer-api-go/internal/application/airuntime"
	"narou-viewer/apps/viewer-api-go/internal/application/readertools"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	extractdomain "narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/library"

	_ "modernc.org/sqlite"
)

func TestDocumentAndHistory(t *testing.T) {
	document := library.ReaderDocument{
		Blocks: []library.ReaderBlock{
			{Type: "heading", Inlines: []library.ReaderInline{{Type: "text", Text: " first "}}},
			{Type: "paragraph", Inlines: []library.ReaderInline{{Type: "text", Text: " second "}}},
			{Section: "postscript", PlainText: "ignored"},
		},
	}
	if got := readertools.BodyText(document); got != "first\nsecond" {
		t.Fatalf("readertools.BodyText should join heading and paragraph text, got %q", got)
	}

	if got := readertools.TruncateRunes("abcdef", 3); got != "abc" {
		t.Fatalf("readertools.TruncateRunes should cut by rune count, got %q", got)
	}
	if got := readertools.TruncateRunes("abcdef", 0); got != "" {
		t.Fatalf("readertools.TruncateRunes with non-positive limit should return empty text, got %q", got)
	}
	if extractdomain.CompareEpisodeString("10", "2") <= 0 || extractdomain.CompareEpisodeString("same", "same") != 0 || extractdomain.CompareEpisodeString("alpha", "beta") >= 0 {
		t.Fatal("extractdomain.CompareEpisodeString should compare numeric values first and fallback to lexical order")
	}

	history := NormalizeHistory([]any{
		map[string]any{"role": "system", "text": "ignored"},
		map[string]any{"role": "user", "text": " 質問 "},
		map[string]any{"role": "assistant", "text": strings.Repeat("a", 700)},
		"bad",
	})
	if len(history) != 2 || history[0]["text"] != "質問" || len([]rune(history[1]["text"])) != 600 {
		t.Fatalf("reader assistant history should trim, filter, and truncate: %+v", history)
	}
	longHistory := []any{}
	for index := 0; index < 10; index++ {
		longHistory = append(longHistory, map[string]any{"role": "user", "text": fmt.Sprintf("質問%d", index)})
	}
	latestHistory := NormalizeHistory(longHistory)
	if len(latestHistory) != 8 || latestHistory[0]["text"] != "質問2" || latestHistory[7]["text"] != "質問9" {
		t.Fatalf("reader assistant history should keep the latest 8 messages: %+v", latestHistory)
	}
	if len(NormalizeHistory("bad")) != 0 {
		t.Fatal("malformed history should be ignored")
	}

	if snippet := readertools.SnippetAround("0123456789abcdef", 8, 2, 6); snippet != "56789a" {
		t.Fatalf("unexpected snippet: %q", snippet)
	}
	if snippet := readertools.SnippetAround("short", 99, 10, 4); snippet != "rt" {
		t.Fatalf("readertools.SnippetAround should clamp oversized positions, got %q", snippet)
	}
	japaneseText := strings.Repeat("あ", 100) + "ボブ"
	bytePosition := strings.Index(strings.ToLower(japaneseText), "ボブ")
	runePosition := readertools.RuneOffsetForByteIndex(strings.ToLower(japaneseText), bytePosition)
	japaneseSnippet := readertools.SnippetAround(japaneseText, runePosition, len([]rune("ボブ")), 20)
	if !strings.Contains(japaneseSnippet, "ボブ") {
		t.Fatalf("multi-byte snippet should include the match without panicking: %q", japaneseSnippet)
	}
	if offset := readertools.RuneOffsetForByteIndex("abc", -1); offset != 0 {
		t.Fatalf("readertools.RuneOffsetForByteIndex should clamp negative byte indexes, got %d", offset)
	}
	if firstNonEmptyString("", " value ") != " value " {
		t.Fatal("firstNonEmptyString should return first non-empty value")
	}
	if firstNonEmptyString("", "") != "" {
		t.Fatal("firstNonEmptyString should return empty when no values are present")
	}
	if elapsedMsBetweenISO("bad", ai.NowISO()) != 0 || ai.EstimateTokenCount("") != 0 {
		t.Fatal("reader assistant helper fallbacks should be stable")
	}
	usageRequests := readerAssistantUsageRequests([]map[string]any{{"name": "search_episodes"}}, 3, 4)
	if len(usageRequests) != 2 || usageRequests[0].Kind != "tool_call" || usageRequests[1].Kind != "final_answer" || usageRequests[1].TotalTokens != 7 {
		t.Fatalf("unexpected usage request summary: %+v", usageRequests)
	}

}
func TestReaderAssistantUsageRecorderBranches(t *testing.T) {
	server := NewService(nil, filepath.Join(t.TempDir(), "usage.sqlite"))
	if err := server.recordReaderAssistantUsage(readerAssistantUsageInput{
		RunID:                        "failed-reader-run",
		Status:                       "failed",
		NovelID:                      "novel-1",
		NovelTitle:                   "",
		CurrentEpisodeIndex:          "1",
		CurrentEpisodeNumber:         6,
		SpoilerBoundaryEpisodeIndex:  "5",
		SpoilerBoundaryEpisodeNumber: 5,
		CurrentPosition:              42,
		Message:                      "hello",
		GenerationMode:               "remote",
		ToolRequests:                 []map[string]any{{"name": "load_episode_range", "arguments": map[string]any{"startEpisodeNumber": 1, "endEpisodeNumber": 5}}},
		ToolResults:                  []map[string]any{{"name": "load_episode_range", "result": map[string]any{"summary": strings.Repeat("長", 1200), "startEpisodeNumber": 1, "endEpisodeNumber": 5}}},
		RecentPreviousEpisodeCount:   5,
		ErrorMessage:                 "provider failed",
	}); err != nil {
		t.Fatalf("recordReaderAssistantUsage returned error: %v", err)
	}
	usage, ok, err := ai.LoadUsageRun(server.usageDBPath, "failed-reader-run")
	if err != nil || !ok {
		t.Fatalf("failed reader usage should be readable: ok=%v usage=%+v err=%v", ok, usage, err)
	}
	if usage.Status != "failed" || usage.ErrorMessage == nil || usage.ToolCallCount != 1 || usage.ToolResultCount != 1 || len(usage.Requests) != 2 {
		t.Fatalf("unexpected failed reader usage: %+v", usage)
	}
	snapshot, ok := usage.Snapshot.(map[string]any)
	if !ok {
		t.Fatalf("reader usage snapshot should be a metadata object: %#v", usage.Snapshot)
	}
	readingContext, ok := snapshot["readingContext"].(map[string]any)
	if !ok || readingContext["currentPosition"] != float64(42) || readingContext["recentPreviousEpisodeCount"] != float64(5) {
		t.Fatalf("reader usage snapshot should persist debug reading context: %#v", snapshot)
	}
	recentRange, ok := readingContext["recentPreviousRange"].(map[string]any)
	if !ok || recentRange["startEpisodeNumber"] != float64(1) || recentRange["endEpisodeNumber"] != float64(5) {
		t.Fatalf("reader usage snapshot should persist recent previous range: %#v", readingContext)
	}
	toolRequests, ok := snapshot["toolRequests"].([]any)
	if !ok || len(toolRequests) != 1 {
		t.Fatalf("reader usage snapshot should persist sanitized tool requests: %#v", snapshot)
	}
	toolResults, ok := snapshot["toolResults"].([]any)
	if !ok || len(toolResults) != 1 {
		t.Fatalf("reader usage snapshot should persist sanitized tool results: %#v", snapshot)
	}
	firstToolResult := toolResults[0].(map[string]any)["result"].(map[string]any)
	if len([]rune(firstToolResult["summary"].(string))) != 1000 || firstToolResult["startEpisodeNumber"] != float64(1) {
		t.Fatalf("reader usage snapshot should truncate large tool result text while preserving range metadata: %#v", firstToolResult)
	}
	recentRangeCases := []struct {
		name        string
		endNumber   int
		count       int
		wantStart   int
		wantEnd     int
		wantMissing bool
	}{
		{name: "excluded current", endNumber: 5, count: 5, wantStart: 1, wantEnd: 5},
		{name: "included current", endNumber: 6, count: 5, wantStart: 2, wantEnd: 6},
		{name: "first episode", endNumber: 1, count: 5, wantStart: 1, wantEnd: 1},
		{name: "missing boundary", endNumber: 0, count: 5, wantMissing: true},
		{name: "missing count", endNumber: 6, count: 0, wantMissing: true},
	}
	for _, tc := range recentRangeCases {
		t.Run("usage recent range "+tc.name, func(t *testing.T) {
			recentRange := readerAssistantUsageRecentPreviousRange(tc.endNumber, tc.count)
			if tc.wantMissing {
				if recentRange != nil {
					t.Fatalf("recent range should be absent: %+v", recentRange)
				}
				return
			}
			if recentRange["startEpisodeNumber"] != tc.wantStart || recentRange["endEpisodeNumber"] != tc.wantEnd {
				t.Fatalf("recent range = %+v, want %d..%d", recentRange, tc.wantStart, tc.wantEnd)
			}
		})
	}
	sanitizedList := sanitizeReaderAssistantSnapshotValue([]any{"ok", strings.Repeat("あ", 1200)}).([]any)
	if sanitizedList[0] != "ok" || len([]rune(sanitizedList[1].(string))) != 1000 {
		t.Fatalf("snapshot sanitizer should handle generic arrays and truncate strings: %#v", sanitizedList)
	}
	conversation, ok := snapshot["conversation"].(map[string]any)
	if !ok || conversation["message"] != nil || conversation["answer"] != nil || conversation["messageChars"] == nil {
		t.Fatalf("reader usage snapshot should persist only conversation metadata: %#v", snapshot)
	}
}
func TestReaderAssistantTokenEstimateIncludesTools(t *testing.T) {
	assistantContext := readertools.Context{
		NovelID:             "novel-1",
		NovelTitle:          "長い物語",
		CurrentEpisodeIndex: "1",
		CurrentEpisodeRef:   map[string]any{"episodeIndex": "1", "title": "第一話"},
		Message:             "ここまでの人物関係を確認したい。" + strings.Repeat("あ", 160),
	}
	messages := []ai.ChatMessage{
		{Role: "system", Content: buildReaderAssistantInstructions(assistantContext)},
		{Role: "user", Content: buildReaderAssistantInput(assistantContext)},
	}
	tools := readertools.Definitions()
	messagesOnly := airuntime.EstimateChatMessagesTokenCount(messages)
	withTools := airuntime.EstimateOpenRouterChatRequestTokens(messages, tools, nil)
	if withTools <= messagesOnly {
		t.Fatalf("tools schema should increase prompt estimate: messages=%d withTools=%d", messagesOnly, withTools)
	}

	modelID := "openrouter/reader-tools-context-model"
	contextLength := messagesOnly + 320
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/models":
			_, _ = w.Write([]byte(fmt.Sprintf(`{
				"data": [{
					"id": %q,
					"context_length": %d,
					"top_provider": {
						"context_length": %d,
						"max_completion_tokens": 1024
					}
				}]
			}`, modelID, contextLength, contextLength)))
		case "/chat/completions":
			t.Fatal("chat request should not be sent when tools push the prompt over context")
		default:
			t.Fatalf("unexpected OpenRouter path: %s", r.URL.Path)
		}
	}))
	defer provider.Close()
	t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)

	_, _, _, err := NewService(readertools.NewService(readertools.Dependencies{}), "").runReaderAssistantAgentLoop(context.Background(), assistantContext, ai.OpenRouterConfig{
		APIKey:  "dummy-openrouter-key-realish-reader-tools",
		ModelID: modelID,
	}, nil)
	if !errors.Is(err, readertools.ErrContextTooLarge) {
		t.Fatalf("reader assistant should reject prompts that overflow after adding tools, got %v", err)
	}
}
func TestPromptScope(t *testing.T) {
	contextInfo := readertools.Context{}
	if note := readerAssistantRecentPreviousScopeNote(readertools.Context{
		CurrentEpisodeIndex:          "6",
		CurrentEpisodeNumber:         6,
		SpoilerBoundaryEpisodeIndex:  "5",
		SpoilerBoundaryEpisodeNumber: 5,
		TocEpisodes:                  nil,
		RecentPreviousEpisodeCount:   5,
	}); !strings.Contains(note, "第1話〜第5話") || !strings.Contains(note, "第5話より先は要約対象に含めない") {
		t.Fatalf("recent previous scope note should give concrete boundaries: %s", note)
	}

	contextInfo.History = []map[string]string{{"role": "user", "text": "前の質問"}}
	if input := buildReaderAssistantInput(contextInfo); !strings.Contains(input, "直近の会話履歴") {
		t.Fatalf("agent input should include history: %s", input)
	}
	contextInfo.CurrentEpisodeNumber = 0
	instructions := buildReaderAssistantInstructions(contextInfo)
	if !strings.Contains(instructions, "実際に開いている現在話: 第1話") {
		t.Fatalf("instructions should fall back to episode 1 label: %s", instructions)
	}
	if !strings.Contains(instructions, "lookup_character") || !strings.Contains(instructions, "lookup_term") || !strings.Contains(instructions, "search_full_text") {
		t.Fatalf("instructions should guide concrete term fallback search: %s", instructions)
	}
}
