package characters

import (
	"database/sql"
	"reflect"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
	"narou-viewer/apps/viewer-api-go/internal/listpage"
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
	if err := extractiondb.Snapshot(dir, "fixture", func(tx *sql.Tx) error {
		page, err := PageTx(tx, "fixture", middle, ids, listpage.Request{Limit: 1})
		if err != nil {
			return err
		}
		if page.Page.TotalCount != 1 || !reflect.DeepEqual(page.SummaryResponse, summary) {
			t.Fatalf("page and full preview must share the same TOC projection: %+v vs %+v", page, summary)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	seed, _, processed, _, err := LoadGeneratedCharacterStateBeforeEpisode(dir, "fixture", middle, order)
	if err != nil || processed == nil || *processed != first || len(seed) != 1 || seed[0].CanonicalName != "旅人" {
		t.Fatalf("expected predecessor and seed to use the TOC: %+v %v %v", seed, processed, err)
	}
	trimmed, _, err := LoadSummaryForEpisodes(dir, "fixture", middle, ids[:2])
	if err != nil || trimmed.Status != "ready" || len(trimmed.Characters) != 1 || trimmed.ProcessedUpToEpisodeIndex == nil || *trimmed.ProcessedUpToEpisodeIndex != middle {
		t.Fatalf("missing committed boundary should retain the matching prefix: %+v %v", trimmed, err)
	}
	swapped, _, err := LoadSummaryForEpisodes(dir, "fixture", middle, []string{first, last, middle})
	if err != nil || swapped.Status != "partial" || len(swapped.Characters) != 1 || swapped.Characters[0].CanonicalName != "旅人" || swapped.Characters[0].Summary == nil || *swapped.Characters[0].Summary != "導入の記録" {
		t.Fatalf("changed suffix must not leak names or facts: %+v %v", swapped, err)
	}
	frontier, err := loadCommittedFrontierForEpisodes(dir, "fixture", []string{first, last, middle})
	if err != nil || frontier != first {
		t.Fatalf("frontier-only read must also hide the changed suffix: %q %v", frontier, err)
	}
	if err := TrimGeneratedTail(dir, "fixture", middle, last, order); err != nil {
		t.Fatal(err)
	}
	events, _, err := loadCharacterEventsDocument(dir, "fixture")
	if err != nil || len(events.Characters) != 1 || len(events.EpisodeEtags) != 2 || len(events.Characters[0].Facts) != 2 {
		t.Fatalf("trim should remove deleted records without touching the prefix: %+v %v", events, err)
	}
}
