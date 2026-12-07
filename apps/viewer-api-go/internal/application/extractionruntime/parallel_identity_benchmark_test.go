package extractionruntime

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

// BenchmarkParallelIdentityReduce exercises only name resolution and correction.
// The loopback provider has no inference delay and matches exact names as an
// oracle for the fixture, so these timings measure local overhead, not LLM quality.
func BenchmarkParallelIdentityReduce(b *testing.B) {
	b.Setenv("EXTRACTION_PARALLEL_MAX_REDUCE_ITEMS", "")
	b.Setenv("EXTRACTION_PARALLEL_MAX_REDUCE_TOKENS", "")
	b.Setenv("VIEWER_EXTRACTION_TIMING_LOG", "")
	// Oversized groups can log once per group on each iteration.
	writer := log.Writer()
	log.SetOutput(io.Discard)
	b.Cleanup(func() { log.SetOutput(writer) })

	for _, size := range []int{100, 200, 500, 2000, 5000} {
		b.Run(fmt.Sprintf("identity/pairs/%d", size), func(b *testing.B) {
			benchmarkIdentityResolution(b, makeReduceBenchmarkCandidates(size, size/2, false))
		})
		b.Run(fmt.Sprintf("identity/twenty_names/%d", size), func(b *testing.B) {
			benchmarkIdentityResolution(b, makeReduceBenchmarkCandidates(size, 20, false))
		})
		b.Run(fmt.Sprintf("correction/%d", size), func(b *testing.B) {
			benchmarkIdentityCorrection(b, size)
		})
	}
	b.Run("identity/twenty_names_long_cards/2000", func(b *testing.B) {
		benchmarkIdentityResolution(b, makeReduceBenchmarkCandidates(2000, 20, true))
	})
}

func makeReduceBenchmarkCandidates(size int, names int, longCards bool) []parallelIdentityCandidate {
	candidates := make([]parallelIdentityCandidate, size)
	for i := range candidates {
		group := i % names
		id, episode := fmt.Sprintf("candidate-%d", i+1), strconv.Itoa(i+1)
		name := fmt.Sprintf("星庭の旅人%04d", group)
		summary := "星庭の回廊で灯りを点検した。"
		if longCards {
			summary = strings.Repeat(summary, 24)
		}
		candidates[i] = parallelIdentityCandidate{
			LocalID: id, Source: "extracted", BatchIndex: i + 1,
			Character: characters.GeneratedCharacter{
				CanonicalName: name, CanonicalEpisodeIndex: episode, FirstAppearanceEpisodeIndex: episode,
				Aliases:        []characters.GeneratedTextVersion{{Text: fmt.Sprintf("灯守%04d", group), EpisodeIndex: episode}},
				SummaryHistory: []characters.GeneratedHistoryVersion{{Text: summary, EpisodeIndex: episode}},
			},
		}
	}
	return candidates
}

func benchmarkIdentityResolution(b *testing.B, candidates []parallelIdentityCandidate) {
	runtime, config, calls := newReduceBenchmarkRuntime(b)
	var tokens, grouped int
	for b.Loop() {
		clusters, usage, err := runtime.resolveParallelIdentityClusters(b.Context(), config, "synthetic-reduce", strconv.Itoa(len(candidates)), candidates, nil, nil)
		if err != nil {
			b.Fatal(err)
		}
		for _, cluster := range clusters {
			if len(cluster.LocalIDs) > 1 {
				grouped += len(cluster.LocalIDs)
			}
		}
		tokens += usage.InputTokens
	}
	b.ReportMetric(float64(calls.Load())/float64(b.N), "chat-calls/op")
	b.ReportMetric(float64(tokens)/float64(b.N), "est-input-tokens/op")
	b.ReportMetric(float64(grouped)/float64(b.N), "grouped-candidates/op")
}

func benchmarkIdentityCorrection(b *testing.B, size int) {
	runtime, config, calls := newReduceBenchmarkRuntime(b)
	input := make([]characters.GeneratedCharacter, size)
	for i, candidate := range makeReduceBenchmarkCandidates(size, size, false) {
		input[i] = candidate.Character
		input[i].CharacterID = candidate.LocalID
	}
	var tokens int
	for b.Loop() {
		corrected, usage, err := runtime.correctParallelIdentityCharacters(b.Context(), config, "synthetic-reduce", strconv.Itoa(size), input, nil)
		if err != nil {
			b.Fatal(err)
		}
		if len(corrected) != size {
			b.Fatalf("corrected %d characters, want %d", len(corrected), size)
		}
		tokens += usage.InputTokens
	}
	b.ReportMetric(float64(calls.Load())/float64(b.N), "chat-calls/op")
	b.ReportMetric(float64(tokens)/float64(b.N), "est-input-tokens/op")
}

func newReduceBenchmarkRuntime(b testing.TB) (*Runtime, *store.ResolvedAIGenerationConfig, *atomic.Int64) {
	b.Helper()
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/chat/completions" {
			http.NotFound(w, r)
			return
		}
		calls.Add(1)
		var request struct {
			Messages []struct{ Content string }
		}
		type card struct{ LocalID, CharacterID, CanonicalName string }
		var prompt struct{ Candidates, Characters []card }
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Messages) != 2 ||
			json.Unmarshal([]byte(request.Messages[1].Content), &prompt) != nil {
			http.Error(w, "invalid benchmark request", http.StatusBadRequest)
			return
		}
		var answer any
		if len(prompt.Candidates) > 0 {
			order := []string{}
			byName := map[string][]string{}
			for _, candidate := range prompt.Candidates {
				if _, seen := byName[candidate.CanonicalName]; !seen {
					order = append(order, candidate.CanonicalName)
				}
				byName[candidate.CanonicalName] = append(byName[candidate.CanonicalName], candidate.LocalID)
			}
			clusters := []parallelIdentityCluster{}
			for _, name := range order {
				if ids := byName[name]; len(ids) > 1 {
					clusters = append(clusters, parallelIdentityCluster{LocalIDs: ids, CanonicalName: name, Confidence: 1, Reason: "synthetic exact match"})
				}
			}
			answer = map[string]any{"clusters": clusters}
		} else {
			keep := true
			corrections := make([]parallelIdentityCorrection, 0, len(prompt.Characters))
			for _, character := range prompt.Characters {
				corrections = append(corrections, parallelIdentityCorrection{
					CharacterID: character.CharacterID, CanonicalName: character.CanonicalName,
					Aliases: []string{}, Keep: &keep, Reason: "synthetic unchanged",
				})
			}
			answer = map[string]any{"characters": corrections}
		}
		content, err := json.Marshal(answer)
		if err != nil {
			http.Error(w, "invalid benchmark response", http.StatusInternalServerError)
			return
		}
		// With no provider usage the runtime reports its own input-token estimate.
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": string(content)}}},
		})
	}))
	b.Cleanup(server.Close)
	b.Setenv("OPENROUTER_API_BASE_URL", server.URL)
	return NewRuntime(RuntimeDependencies{}), &store.ResolvedAIGenerationConfig{APIKey: "sk-test", ModelID: "synthetic/reduce"}, &calls
}
