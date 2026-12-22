package readerassistant

import (
	"errors"
	"strings"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/ai/snapshotcontracttest"
	"narou-viewer/apps/viewer-api-go/internal/application/readertools"
	"narou-viewer/apps/viewer-api-go/internal/library"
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

func TestVolumeRangesRespectBoundary(t *testing.T) {
	first, second, future := "上巻", "中巻", "先の巻"
	episodes := []library.TocEpisodeSummary{{VolumeID: 4, Chapter: &first}, {VolumeID: 1, Chapter: &second}, {VolumeID: 1, Chapter: &second}, {VolumeID: 2, Chapter: &future}}
	input := buildReaderAssistantInput(readertools.Context{TocEpisodes: episodes, SpoilerBoundaryEpisodeNumber: 2})
	if !strings.Contains(input, "上巻") || !strings.Contains(input, "中巻") || !strings.Contains(input, "第2話〜第2話") || strings.Contains(input, "先の巻") {
		t.Fatal(input)
	}
}
