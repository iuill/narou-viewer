package characters

import (
	"database/sql"
	"reflect"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb/testfixture"
)

func TestRankedProfileAggregationMatchesGoAcrossMergeAndTOCOrder(t *testing.T) {
	dir := t.TempDir()
	const id = "synthetic"
	ids := []string{"20", "3", "11"}
	order := episodeorder.FromIDs(ids)
	profile := func(id, first string, mentions ...episodeMentionDoc) characterProfile {
		return characterProfile{
			CharacterID: id, FirstAppearanceEpisodeIndex: first,
			CanonicalName:     textVersion{Text: id, EpisodeIndex: first},
			SummaryHistory:    []historyVersion{{EpisodeIndex: first, Text: "合成の概要"}},
			ImportanceMetrics: &importanceMetricsDoc{EpisodeMentions: mentions},
		}
	}
	profiles := []characterProfile{
		profile("source", "20", episodeMentionDoc{EpisodeIndex: "20", Count: 8}, episodeMentionDoc{EpisodeIndex: "3", Count: 3}),
		profile("target", "3", episodeMentionDoc{EpisodeIndex: "3", Count: 4}, episodeMentionDoc{EpisodeIndex: "11", Count: 6}),
		profile("unrelated", "20", episodeMentionDoc{EpisodeIndex: "20", Count: 7}, episodeMentionDoc{EpisodeIndex: "11", Count: 9}),
		profile("no-mentions", "20"),
		profile("future", "11", episodeMentionDoc{EpisodeIndex: "11", Count: 2}),
	}
	merges := []identityMergeEvent{{SourceCharacterID: "source", TargetCharacterID: "target", EffectiveEpisodeIndex: "3"}}
	if err := extractiondb.Update(dir, id, func(tx *sql.Tx) error {
		return replaceProfiles(tx, profilesHeader{IdentityMergeEvents: merges}, profiles)
	}); err != nil {
		t.Fatal(err)
	}
	for _, boundary := range ids {
		t.Run(boundary, func(t *testing.T) {
			if err := extractiondb.Snapshot(dir, id, func(tx *sql.Tx) error {
				_, got, err := readRankedProfiles(tx, ids, boundary, order)
				if err != nil {
					return err
				}
				// Reference path: reconstruct the full set before aggregating mentions in Go.
				reference := eventRecordsToProfiles(mergeIdentityCharacterEventRecordsAtBoundary(profilesToEventRecords(profiles), merges, boundary, order))
				visible := []characterProfile{}
				for _, p := range reference {
					if order.Within(p.FirstAppearanceEpisodeIndex, boundary) {
						visible = append(visible, p)
					}
				}
				want := buildImportanceClassifications(visible, ids, boundary)
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("SQLite aggregation: %+v; Go reference: %+v", got, want)
				}
				_, pageRank, _, err := rankProfiles(tx, ids, boundary, order, true)
				if err != nil {
					return err
				}
				if !reflect.DeepEqual(pageRank, want) {
					t.Fatalf("lightweight ranking: %+v; Go reference: %+v", pageRank, want)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestListRankingUsesEpisodeIndexes(t *testing.T) {
	const prefix = `["20","3"]`
	testfixture.ExplainUsesCoveringIndex(t, listMentionTotalsSQL, "character_mentions_by_episode", prefix, extractiondb.Profiles)
	testfixture.ExplainUsesCoveringIndex(t, listSummaryCountsSQL, "character_summary_by_episode", prefix, extractiondb.Profiles)
}
