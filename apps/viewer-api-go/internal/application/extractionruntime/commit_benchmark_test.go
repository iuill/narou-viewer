package extractionruntime

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	appextraction "narou-viewer/apps/viewer-api-go/internal/application/extraction"
	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

// BenchmarkCommitGenerated measures the final SQLite publication only. The
// fixture is synthetic and never opens an AI provider or fetcher connection.
func BenchmarkCommitGenerated(b *testing.B) {
	for _, episodeCount := range []int{2000, 5000} {
		b.Run(strconv.Itoa(episodeCount), func(b *testing.B) {
			boundary := strconv.Itoa(episodeCount)
			result := syntheticCommitResult(episodeCount)
			b.Run("initial", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					b.StopTimer()
					runtime := Runtime{stateDir: b.TempDir()}
					b.StartTimer()
					if err := runtime.CommitGenerated("synthetic", boundary, result); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run("replace", func(b *testing.B) {
				runtime := Runtime{stateDir: b.TempDir()}
				if err := runtime.CommitGenerated("synthetic", boundary, result); err != nil {
					b.Fatal(err)
				}
				b.ReportAllocs()
				for b.Loop() {
					if err := runtime.CommitGenerated("synthetic", boundary, result); err != nil {
						b.Fatal(err)
					}
				}
			})
		})
	}
}

func syntheticCommitResult(episodeCount int) appextraction.CommitResult {
	const charactersCount, termsCount = 389, 659
	ids := make([]string, episodeCount)
	episodes := make([]characters.HeuristicEpisode, episodeCount)
	for i := range ids {
		ids[i] = strconv.Itoa(i + 1)
	}
	cast := make([]characters.GeneratedCharacter, charactersCount)
	for i := range cast {
		name := fmt.Sprintf("合成人物%03d", i)
		debut := i % episodeCount
		cast[i] = characters.GeneratedCharacter{CharacterID: fmt.Sprintf("char-%03d", i), CanonicalName: name, CanonicalEpisodeIndex: ids[debut], FirstAppearanceEpisodeIndex: ids[debut]}
		for j := 0; j < 24; j++ {
			pos := min(debut+j*4, episodeCount-1)
			cast[i].SummaryHistory = append(cast[i].SummaryHistory, characters.GeneratedHistoryVersion{EpisodeIndex: ids[pos], Text: fmt.Sprintf("%sについての合成履歴%d。", name, j)})
		}
	}
	for i := range ids {
		var body strings.Builder
		body.WriteString("長編の保存計測用に作った合成本文。")
		for j := range 12 {
			fmt.Fprintf(&body, "%sが登場。", cast[(i*7+j)%charactersCount].CanonicalName)
		}
		episodes[i] = characters.HeuristicEpisode{EpisodeIndex: ids[i], Text: body.String(), ContentEtag: "synthetic"}
	}
	words := make([]terms.GeneratedTerm, termsCount)
	for i := range words {
		name := fmt.Sprintf("合成用語%03d", i)
		words[i].Term = name
		for j := range 24 {
			words[i].DescriptionFacts = append(words[i].DescriptionFacts, terms.HistoryVersion{EpisodeIndex: ids[i+j*4], Text: fmt.Sprintf("%sの合成事実%d。", name, j)})
		}
	}
	return appextraction.CommitResult{Characters: cast, Terms: words, Episodes: episodes, ReplaceTermsFrom: "1", Options: characters.SaveGeneratedSummaryOptions{TOCPositions: episodeorder.FromIDs(ids)}}
}
