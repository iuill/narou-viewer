package characters

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// Benchmark the dense case that amplifies the YAML emitter's live heap:
// every synthetic character has a mention in every episode.
func BenchmarkSaveGeneratedSummaryDenseLongWork(b *testing.B) {
	const characterCount = 100
	generated := make([]GeneratedCharacter, characterCount)
	names := make([]string, characterCount)
	for i := range generated {
		names[i] = fmt.Sprintf("架空人物%03d番", i)
		generated[i] = GeneratedCharacter{
			CanonicalName:               names[i],
			CanonicalEpisodeIndex:       "1",
			FirstAppearanceEpisodeIndex: "1",
		}
	}
	body := strings.Join(names, "、")
	for _, episodeCount := range []int{2100, 5000} {
		b.Run(strconv.Itoa(episodeCount), func(b *testing.B) {
			episodes := make([]HeuristicEpisode, episodeCount)
			for i := range episodes {
				episodes[i] = HeuristicEpisode{EpisodeIndex: strconv.Itoa(i + 1), Text: body, ContentEtag: "synthetic"}
			}
			dir := b.TempDir()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				novelID := "synthetic-" + strconv.Itoa(i)
				if err := SaveGeneratedSummaryWithOptions(dir, novelID, strconv.Itoa(episodeCount), generated, episodes, SaveGeneratedSummaryOptions{}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
