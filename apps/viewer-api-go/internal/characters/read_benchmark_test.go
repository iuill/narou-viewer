package characters

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
)

// BenchmarkLongCharacterReads uses synthetic data shaped like a long work with
// frequent per-episode mentions. Run each subtest in a separate test process
// to compare peak RSS as well as the Go allocation metrics.
func BenchmarkLongCharacterReads(b *testing.B) {
	const novel = "synthetic"
	const characterCount = 2794
	stateDir := b.TempDir()
	ids := make([]string, 1991)
	digests := make([]episodeEtag, len(ids))
	for i := range ids {
		ids[i] = fmt.Sprintf("%019d", i+1)
		digests[i] = episodeEtag{EpisodeIndex: ids[i], ContentEtag: "synthetic-etag"}
	}
	boundary := ids[len(ids)-1]
	profiles := make([]characterProfile, characterCount)
	events := make([]characterEventRecord, characterCount)
	for i := range profiles {
		id := fmt.Sprintf("char-%05d", i+1)
		name := fmt.Sprintf("合成人物%05d", i+1)
		canonical := textVersion{Text: name, EpisodeIndex: ids[0]}
		metrics := make([]episodeMentionDoc, 245)
		mentions := make([]characterMention, len(metrics))
		for j := range metrics {
			episode := ids[(j+i)%len(ids)]
			metrics[j] = episodeMentionDoc{EpisodeIndex: episode, Count: 2}
			mentions[j] = characterMention{Text: name, EpisodeIndex: episode, Count: 2}
		}
		profiles[i] = characterProfile{
			CharacterID: id, CanonicalName: canonical, FirstAppearanceEpisodeIndex: ids[0],
			ImportanceMetrics: &importanceMetricsDoc{EpisodeMentions: metrics},
		}
		events[i] = characterEventRecord{CharacterID: id, CanonicalName: canonical, FirstAppearanceEpisodeIndex: ids[0], Mentions: mentions}
	}
	profilePath := filepath.Join(stateDir, "character_profiles", novel+".yaml")
	if err := writeCharacterYAMLAtomic(profilePath, profilesHeader{
		SchemaVersion: characterProfilesSchemaVersion, NovelID: novel, ProcessedUpToEpisodeIndex: &boundary,
	}, profiles); err != nil {
		b.Fatal(err)
	}
	eventPath := filepath.Join(stateDir, "character_events", novel+".yaml")
	if err := writeCharacterYAMLAtomic(eventPath, characterEventsHeader{
		SchemaVersion: characterEventsSchemaVersion, NovelID: novel, ProcessedUpToEpisodeIndex: &boundary, EpisodeEtags: digests,
	}, events); err != nil {
		b.Fatal(err)
	}
	summary := func() error {
		result, ok, err := LoadSummaryForEpisodes(stateDir, novel, boundary, ids)
		if err != nil || !ok || len(result.Characters) != characterCount {
			return fmt.Errorf("summary: ok=%t, characters=%d, err=%v", ok, len(result.Characters), err)
		}
		return nil
	}
	frontier := func() error {
		got, err := LoadCommittedFrontierForEpisodes(stateDir, novel, boundary, ids)
		if err != nil || got != boundary {
			return fmt.Errorf("frontier: got=%q, err=%v", got, err)
		}
		return nil
	}
	for _, check := range []struct {
		name string
		run  func() error
	}{
		{"characters", summary},
		{"frontier", frontier},
		{"concurrent", func() error {
			var wg sync.WaitGroup
			var summaryErr error
			wg.Go(func() { summaryErr = summary() })
			frontierErr := frontier()
			wg.Wait()
			if summaryErr != nil {
				return summaryErr
			}
			return frontierErr
		}},
	} {
		b.Run(check.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := check.run(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
