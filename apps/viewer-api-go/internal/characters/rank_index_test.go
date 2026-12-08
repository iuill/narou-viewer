package characters

import (
	"database/sql"
	"reflect"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
	"narou-viewer/apps/viewer-api-go/internal/listpage"
)

func TestIndexedCharacterPagesMatchRowsAcrossMergeChainAndTOC(t *testing.T) {
	for _, mentions := range []string{"present", "none", "future-only"} {
		t.Run(mentions, func(t *testing.T) {
			testIndexedCharacterPagesMatchRows(t, mentions)
		})
	}
}

func testIndexedCharacterPagesMatchRows(t *testing.T, mentions string) {
	t.Helper()
	dir := t.TempDir()
	const id = "synthetic"
	ids := []string{"20", "3", "11", "9", "40"}
	frontier := "9"
	record := func(id, name, first string, mentions []characterMention) characterEventRecord {
		return characterEventRecord{
			CharacterID: id, FirstAppearanceEpisodeIndex: first,
			CanonicalName: textVersion{Text: name, EpisodeIndex: first},
			Aliases:       []textVersion{{Text: "alias-" + id, EpisodeIndex: first}},
			Facts: []characterFact{
				{Kind: summaryFact, EpisodeIndex: "3", Text: "shared summary"},
				{Kind: summaryFact, EpisodeIndex: "9", Text: "late summary"},
				{Kind: appearanceFact, EpisodeIndex: "11", Text: "new appearance"},
			},
			Mentions: mentions,
		}
	}
	m := func(id string, count int) characterMention {
		return characterMention{EpisodeIndex: id, Count: count, Text: "synthetic"}
	}
	sourceMentions := []characterMention{m("20", 3), m("3", 4), m("9", 7)}
	switch mentions {
	case "none":
		sourceMentions = nil
	case "future-only":
		sourceMentions = []characterMention{m("9", 7)}
	}
	merges := []identityMergeEvent{
		{SourceCharacterID: "a", TargetCharacterID: "b", EffectiveEpisodeIndex: "3"},
		{SourceCharacterID: "b", TargetCharacterID: "c", EffectiveEpisodeIndex: "11"},
	}
	events := characterEventsDocument{
		characterEventsHeader: characterEventsHeader{
			ProcessedUpToEpisodeIndex: &frontier,
			IdentityMergeEvents:       merges,
			EpisodeEtags:              []episodeEtag{{EpisodeIndex: "20"}, {EpisodeIndex: "3"}, {EpisodeIndex: "11"}, {EpisodeIndex: "9"}},
		},
		Characters: []characterEventRecord{
			record("a", "same", "20", sourceMentions),
			record("b", "same", "3", []characterMention{m("20", 6), m("3", 8), m("11", 1)}),
			record("c", "different", "11", []characterMention{m("3", 5), m("11", 2), m("40", 8)}),
			record("solo", "solo", "20", []characterMention{m("20", 1), m("9", 2)}),
		},
	}
	if err := extractiondb.Update(dir, id, func(tx *sql.Tx) error {
		return writeGeneratedEventsAndProfiles(tx, events)
	}); err != nil {
		t.Fatal(err)
	}
	if err := extractiondb.Update(dir, id, func(tx *sql.Tx) error {
		index, err := readRankingIndex(tx)
		if err != nil || index == nil {
			t.Fatalf("published ranking index = %v, err=%v", index, err)
		}
		type input struct {
			toc      []string
			boundary string
			page     listpage.Request
		}
		var inputs []input
		for _, boundary := range ids {
			inputs = append(inputs, input{ids, boundary, listpage.Request{Limit: 10}})
			inputs = append(inputs, input{ids, boundary, listpage.Request{Limit: 1, Offset: 1}})
			inputs = append(inputs, input{ids, boundary, listpage.Request{Limit: 10, Categories: []string{"regular", "main"}}})
		}
		// A reordered suffix may not reveal the later merge or appearance.
		inputs = append(inputs, input{[]string{"20", "3", "9", "11", "40"}, "9", listpage.Request{Limit: 10}})
		indexed := make([]SummaryPage, len(inputs))
		for i, in := range inputs {
			page, err := PageTx(tx, id, in.boundary, in.toc, in.page)
			if err != nil {
				t.Fatal(err)
			}
			indexed[i] = page
		}
		for i, expect := range []struct {
			boundary string
			count    int
		}{{"20", 2}, {"3", 2}, {"11", 2}} {
			page := indexed[3*i]
			if page.UpToEpisodeIndex != expect.boundary || page.Page.TotalCount != expect.count {
				t.Fatalf("boundary %s: got %+v", expect.boundary, page)
			}
		}
		partial := indexed[len(indexed)-1]
		if partial.Status != "partial" || partial.ProcessedUpToEpisodeIndex == nil || *partial.ProcessedUpToEpisodeIndex != "3" {
			t.Fatalf("reordered suffix not clipped: %+v", partial)
		}
		if _, err := tx.Exec("DELETE FROM character_rank_index"); err != nil {
			return err
		}
		for i, in := range inputs {
			fallback, err := PageTx(tx, id, in.boundary, in.toc, in.page)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(indexed[i], fallback) {
				t.Fatalf("boundary=%s toc=%v page=%+v\nindexed=%+v\nrows=%+v", in.boundary, in.toc, in.page, indexed[i], fallback)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestRankingIndexRejectsTruncatedPayload(t *testing.T) {
	index := rankingIndex{episodeIDs: []string{"3"}, payload: []byte{1, 0}}
	_, _, err := index.totals([]indexedRankOwner{{visible: true}}, episodeorder.FromIDs(index.episodeIDs), 1)
	if err != errRankingIndex {
		t.Fatalf("truncated payload error = %v", err)
	}
}

func TestRankingIndexFallsBackToProfilesOnCorruption(t *testing.T) {
	for _, test := range []struct {
		name      string
		change    string
		wantError bool
	}{
		{"invalid episode ids", "UPDATE character_rank_index SET episode_ids='['", false},
		{"null episode ids", "UPDATE character_rank_index SET episode_ids='null'", false},
		{"truncated payload", "UPDATE character_rank_index SET payload=x'01'", false},
		{"ordinals do not match", "DELETE FROM character_names; UPDATE character_records SET ordinal=3 WHERE character_id='a'", false},
		{"SQLite error", "DROP TABLE character_rank_index", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			boundary := "1"
			order := episodeorder.FromIDs([]string{boundary})
			if err := extractiondb.Update(t.TempDir(), "synthetic", func(tx *sql.Tx) error {
				if err := replaceProfiles(tx, profilesHeader{ProcessedUpToEpisodeIndex: &boundary}, []characterProfile{testRankingProfile("a")}); err != nil {
					return err
				}
				if _, err := tx.Exec(test.change); err != nil {
					return err
				}
				got, err := rankProfiles(tx, boundary, order)
				if test.wantError {
					if err == nil {
						t.Fatal("expected SQLite error to be propagated")
					}
					return nil
				}
				if err != nil {
					return err
				}
				want, err := rankProfileRows(tx, boundary, order)
				if err != nil {
					return err
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("fallback ranking = %+v, want %+v", got, want)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRankingIndexFallsBackOnCyclicMergeInTOCOrder(t *testing.T) {
	// Numeric order accepts a→b, then a→c, then b→a. In TOC order
	// a→b supersedes a→c, so a and b form a cycle.
	events := []identityMergeEvent{
		{SourceCharacterID: "a", TargetCharacterID: "b", EffectiveEpisodeIndex: "1"},
		{SourceCharacterID: "a", TargetCharacterID: "c", EffectiveEpisodeIndex: "2"},
		{SourceCharacterID: "b", TargetCharacterID: "a", EffectiveEpisodeIndex: "3"},
	}
	boundary := "3"
	order := episodeorder.FromIDs([]string{"2", "1", "3"})
	err := extractiondb.Update(t.TempDir(), "synthetic", func(tx *sql.Tx) error {
		if err := replaceProfiles(tx, profilesHeader{ProcessedUpToEpisodeIndex: &boundary, IdentityMergeEvents: events}, []characterProfile{
			testRankingProfile("a"), testRankingProfile("b"), testRankingProfile("c"),
		}); err != nil {
			return err
		}
		ranked, err := rankProfiles(tx, boundary, order)
		if err != nil {
			return err
		}
		if ranked.mergedOwners != nil || len(ranked.profiles) == 0 {
			t.Fatalf("expected the row-based ranking for a cycle, got %+v", ranked)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func testRankingProfile(id string) characterProfile {
	return characterProfile{
		CharacterID: id, FirstAppearanceEpisodeIndex: "1",
		CanonicalName: textVersion{Text: id, EpisodeIndex: "1"},
	}
}
