package characters

import (
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
)

func TestOrderedCharacterHistoryAndReplacement(t *testing.T) {
	const first, middle, last = "9223372036854775808", "10", "2"
	ids := []string{first, middle, last}
	order := episodeorder.FromIDs(ids)
	dir := t.TempDir()
	episodes := []HeuristicEpisode{
		{EpisodeIndex: first, ContentEtag: "first"},
		{EpisodeIndex: middle, ContentEtag: "middle"},
		{EpisodeIndex: last, ContentEtag: "last"},
	}
	values := []GeneratedCharacter{
		{
			CharacterID: "char_fixture_a", CanonicalName: "未来の別名", CanonicalEpisodeIndex: last, FirstAppearanceEpisodeIndex: first,
			NameHistory: []GeneratedTextVersion{{Text: "旅人", EpisodeIndex: first}, {Text: "案内人", EpisodeIndex: middle}},
			SummaryHistory: []GeneratedHistoryVersion{
				{Text: "導入の記録", EpisodeIndex: first}, {Text: "中盤の記録", EpisodeIndex: middle}, {Text: "終盤の記録", EpisodeIndex: last},
			},
		},
		{CharacterID: "char_fixture_b", CanonicalName: "終盤の人物", CanonicalEpisodeIndex: last, FirstAppearanceEpisodeIndex: last},
	}
	if err := SaveGeneratedSummaryWithOptions(dir, "fixture", last, values, episodes, SaveGeneratedSummaryOptions{TOCPositions: order}); err != nil {
		t.Fatal(err)
	}
	summary, found, err := LoadSummaryForEpisodes(dir, "fixture", middle, ids)
	if err != nil || !found || summary.Status != "ready" || len(summary.Characters) != 1 {
		t.Fatalf("wrong scope: %+v %v", summary, err)
	}
	got := summary.Characters[0]
	if got.CanonicalName != "案内人" || got.Summary == nil || *got.Summary != "中盤の記録" {
		t.Fatalf("wrong history projection: %+v", got)
	}
	seed, _, processed, _, err := LoadGeneratedCharacterStateBeforeEpisode(dir, "fixture", middle, order)
	if err != nil || processed == nil || *processed != first || len(seed) != 1 || seed[0].CanonicalName != "旅人" {
		t.Fatalf("expected predecessor and seed to use the TOC: %+v %v %v", seed, processed, err)
	}
	unavailable, _, err := LoadSummaryForEpisodes(dir, "fixture", middle, ids[:2])
	if err != nil || unavailable.Status != "not_generated" || len(unavailable.Characters) != 0 {
		t.Fatalf("a missing committed boundary must hide old histories: %+v %v", unavailable, err)
	}
}
