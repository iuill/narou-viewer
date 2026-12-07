package extractionruntime

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

func BenchmarkParallelBatchPlanning(b *testing.B) {
	b.Setenv("VIEWER_EXTRACTION_TIMING_LOG", "")
	for _, size := range []int{2000, 5000} {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			chunks := make([]extractionChunk, size)
			known := make([]characters.GeneratedCharacter, size/10)
			for i := range chunks {
				chunks[i] = extractionChunk{
					EpisodeIndex: strconv.Itoa(i + 1),
					Title:        "星庭の調査",
					Text:         strings.Repeat("星庭の回廊を調べ、古い灯りを見つけた。", 25),
				}
			}
			for i := range known {
				known[i] = characters.GeneratedCharacter{CanonicalName: fmt.Sprintf("旅人%04d", i), CanonicalEpisodeIndex: "1", FirstAppearanceEpisodeIndex: "1"}
			}
			batches := createExtractionBatches(chunks, 8000)
			runtime := NewRuntime(RuntimeDependencies{})
			config := &store.ResolvedAIGenerationConfig{ModelID: "synthetic/planning", APIKey: "sk-test"}
			frontier := strconv.Itoa(size)
			for b.Loop() {
				got, err := runtime.parallelIdentityRuntimeBatches(b.Context(), config, "synthetic-planning", frontier, known, nil, batches, nil)
				if err != nil || len(got) != len(batches) {
					b.Fatalf("batches=%d, want=%d, err=%v", len(got), len(batches), err)
				}
			}
		})
	}
}
