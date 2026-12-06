package extractionruntime

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	appextraction "narou-viewer/apps/viewer-api-go/internal/application/extraction"
	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/store"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

type orderedFixtureLibrary struct {
	termCandidateTOCLibrary
}

func (f *orderedFixtureLibrary) GetEpisode(_ context.Context, _ string, id string) (*library.EpisodeResponse, error) {
	for _, entry := range f.toc {
		if entry.EpisodeIndex == id {
			return &library.EpisodeResponse{
				EpisodeIndex: id, Title: entry.Title, HTML: "<p>合成本文。</p>", ContentEtag: entry.ContentEtag,
			}, nil
		}
	}
	return nil, nil
}

func TestReorderedExtractionWorkflow(t *testing.T) {
	const first, middle, last = "9223372036854775808", "10", "2"
	for _, strategy := range []string{appextraction.GenerationStrategySerial, appextraction.GenerationStrategyParallelIdentity} {
		t.Run(strategy, func(t *testing.T) {
			var mu sync.Mutex
			var sent []string
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/chat/completions" {
					w.WriteHeader(http.StatusNotFound) // default model budget
					return
				}
				var request struct {
					Messages []struct{ Content string }
				}
				var prompt struct {
					Episodes []struct{ EpisodeIndex, Title string }
				}
				if json.NewDecoder(r.Body).Decode(&request) != nil || len(request.Messages) < 2 ||
					json.Unmarshal([]byte(request.Messages[1].Content), &prompt) != nil || len(prompt.Episodes) == 0 {
					t.Error("missing extraction batch")
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				versions := []map[string]string{}
				mu.Lock()
				for _, episode := range prompt.Episodes {
					sent = append(sent, episode.Title)
					versions = append(versions, map[string]string{"text": "記録：" + episode.Title, "episodeIndex": episode.EpisodeIndex})
				}
				mu.Unlock()
				content, _ := json.Marshal(map[string]any{
					"newCharacters": []any{}, "characterUpdates": []any{}, "mergeProposals": []any{}, "unresolvedMentions": []any{},
					"terms": []any{map[string]any{"term": "合成用語", "reading": nil,
						"category": map[string]string{"value": "item", "episodeIndex": prompt.Episodes[0].EpisodeIndex}, "descriptionHistory": versions}},
				})
				_ = json.NewEncoder(w).Encode(map[string]any{
					"choices": []any{map[string]any{"message": map[string]string{"content": string(content)}}},
					"usage":   map[string]int{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15},
				})
			}))
			defer provider.Close()
			t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)
			t.Setenv("EXTRACTION_MAX_BATCH_TOKENS", "1000")
			t.Setenv("EXTRACTION_LLM_START_INTERVAL_MS", "0")
			fixture := &orderedFixtureLibrary{termCandidateTOCLibrary{toc: []library.TocEpisodeSummary{
				{EpisodeIndex: first, Title: "導入", ContentEtag: "first"}, {EpisodeIndex: middle, Title: "中盤", ContentEtag: "middle"}, {EpisodeIndex: last, Title: "終盤", ContentEtag: "last"},
			}}}
			dir := t.TempDir()
			config := &store.ResolvedAIGenerationConfig{APIKey: "synthetic", ModelID: "fixture-model", ExtractionParallelConcurrency: 1}
			r := NewRuntime(RuntimeDependencies{Library: fixture, StateDir: dir, Settings: fakeExecutionSettings{
				response: ai.SettingsResponse{EffectiveGenerationMode: "openrouter"}, config: config,
			}})
			run := func(boundary string, expected ...string) {
				t.Helper()
				if _, err := r.GenerateAndSave(t.Context(), "fixture", boundary, nil, strategy, nil); err != nil {
					t.Fatal(err)
				}
				mu.Lock()
				defer mu.Unlock()
				if !slices.Equal(sent, expected) {
					t.Fatalf("provider received %v, want %v", sent, expected)
				}
				sent = nil
			}
			ids := []string{first, middle, last}
			order := episodeorder.FromIDs(ids)
			run(middle, "導入", "中盤")
			partial, err := terms.BuildResponse(dir, "fixture", last, middle, order)
			if err != nil || partial.Status != "partial" || len(partial.Terms) != 1 || strings.Contains(partial.Terms[0].Description, "終盤") {
				t.Fatalf("unexpected partial result: %+v %v", partial, err)
			}
			run(last, "終盤")
			run(middle) // Already covered, even though the saved episode ID is numerically smaller.
			earlier, err := terms.BuildResponse(dir, "fixture", first, last, order)
			if err != nil || earlier.Status != "ready" || len(earlier.Terms) != 1 || earlier.Terms[0].Description != "記録：導入" {
				t.Fatalf("first episode projection exposed later terms: %+v %v", earlier, err)
			}
			fixture.toc[1].ContentEtag = "middle-updated"
			run(last, "中盤", "終盤")
			fixture.toc[0], fixture.toc[1] = fixture.toc[1], fixture.toc[0]
			if _, err := r.GenerateAndSave(t.Context(), "fixture", last, nil, strategy, nil); !errors.Is(err, episodeorder.ErrChanged) {
				t.Fatalf("expected changed TOC to stop extraction: %v", err)
			}
			mu.Lock()
			defer mu.Unlock()
			if len(sent) != 0 {
				t.Fatalf("changed TOC reached provider: %v", sent)
			}
			summary, _, err := characters.LoadSummaryForEpisodes(dir, "fixture", last, []string{middle, first, last})
			if err != nil || summary.Status != "not_generated" || summary.ProcessedUpToEpisodeIndex != nil {
				t.Fatalf("changed TOC exposed an old frontier: %+v %v", summary, err)
			}
		})
	}
}
