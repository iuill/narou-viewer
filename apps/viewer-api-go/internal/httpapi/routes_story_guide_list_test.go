package httpapi

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
	"narou-viewer/apps/viewer-api-go/internal/fetcher"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/listpage"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

func TestStoryGuidePagesFilterAndCountBeforeReadingDetails(t *testing.T) {
	dir := t.TempDir()
	novel := extractionListNovelID
	f := extractionListFetcher{
		work:     fetcher.LibraryWork{ID: 1, Site: "syosetu", SiteWorkID: "n1234"},
		episodes: []fetcher.LibraryEpisode{{EpisodeID: "20", DisplayIndex: "20"}, {EpisodeID: "3", DisplayIndex: "3", SortOrder: 1}, {EpisodeID: "11", DisplayIndex: "11", SortOrder: 2}},
	}
	if err := extractiondb.Update(filepath.Join(dir, "state"), novel, func(tx *sql.Tx) error {
		order := episodeorder.FromIDs([]string{"20", "3", "11"})
		episodes := []characters.HeuristicEpisode{
			{EpisodeIndex: "20", ContentEtag: "synthetic-20"}, {EpisodeIndex: "3", ContentEtag: "synthetic-3"}, {EpisodeIndex: "11", ContentEtag: "synthetic-11"},
		}
		var people []characters.GeneratedCharacter
		var words []terms.GeneratedTerm
		for i := range 54 {
			start := "20"
			if i == 53 {
				start = "11"
			}
			people = append(people, characters.GeneratedCharacter{
				CharacterID: fmt.Sprintf("char%02d", i), FirstAppearanceEpisodeIndex: start,
				CanonicalName: fmt.Sprintf("人物%02d", i), CanonicalEpisodeIndex: start,
				SummaryHistory: []characters.GeneratedHistoryVersion{{Text: fmt.Sprintf("説明%02d", i), EpisodeIndex: start}, {Text: "未読の人物詳細", EpisodeIndex: "11"}},
			})
			categories := []terms.CategoryVersion{{Category: terms.CategoryPlace, EpisodeIndex: start}}
			if i%2 == 1 && i < 53 {
				categories = append(categories, terms.CategoryVersion{Category: terms.CategoryItem, EpisodeIndex: "3"})
			}
			words = append(words, terms.GeneratedTerm{
				Term: fmt.Sprintf("用語%02d", i), CategoryHistory: categories,
				DescriptionFacts: []terms.HistoryVersion{{Text: fmt.Sprintf("用語詳細%02d", i), EpisodeIndex: start}, {Text: "未読の用語詳細", EpisodeIndex: "11"}},
			})
		}
		if err := characters.SaveGeneratedSummaryTx(tx, novel, "11", people, episodes, characters.SaveGeneratedSummaryOptions{TOCPositions: order}); err != nil {
			return err
		}
		return terms.SaveGeneratedTermsTx(tx, "11", words, nil, order)
	}); err != nil {
		t.Fatal(err)
	}
	server := &Server{dataDir: dir, library: library.NewServiceWithFetcher(dir, f)}
	request := func(people bool, query string, want int) []byte {
		t.Helper()
		res := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/?upToEpisodeIndex=3"+query, nil)
		server.handleStoryGuideList(res, req, novel, people)
		if res.Code != want {
			t.Fatalf("response %d, wanted %d: %s", res.Code, want, res.Body)
		}
		return res.Body.Bytes()
	}
	var cast characters.SummaryPage
	if err := json.Unmarshal(request(true, "", 200), &cast); err != nil {
		t.Fatal(err)
	}
	if len(cast.Characters) != 50 || cast.Page != (listpage.Info{TotalCount: 53, FilteredCount: 53, Limit: 50}) {
		t.Fatalf("characters first page %d, %+v", len(cast.Characters), cast.Page)
	}
	if err := json.Unmarshal(request(true, "&page=99", 200), &cast); err != nil {
		t.Fatal(err)
	}
	if len(cast.Characters) != 3 || cast.Characters[0].CharacterID != "char50" || cast.Characters[0].Summary == nil || *cast.Characters[0].Summary != "説明50" || cast.Page.Offset != 50 {
		t.Fatalf("characters last page %+v", cast)
	}
	if err := json.Unmarshal(request(true, "&category=main", 200), &cast); err != nil {
		t.Fatal(err)
	}
	if len(cast.Characters) != 0 || cast.Page.TotalCount != 53 || cast.Page.FilteredCount != 0 {
		t.Fatalf("characters category %+v", cast)
	}
	var words terms.TermsPage
	if err := json.Unmarshal(request(false, "&category=place", 200), &words); err != nil {
		t.Fatal(err)
	}
	if len(words.Terms) != 27 || words.Page.TotalCount != 53 || words.Page.FilteredCount != 27 || words.Terms[1].Term != "用語02" || words.Terms[1].Description != "用語詳細02" {
		t.Fatalf("terms category %+v", words)
	}
	if err := json.Unmarshal(request(false, "&page=2", 200), &words); err != nil {
		t.Fatal(err)
	}
	if len(words.Terms) != 3 || words.Page.Offset != 50 || words.Terms[2].Term != "用語52" {
		t.Fatalf("terms last page %+v", words)
	}
	request(true, "&page=0", 400)
	request(false, "&category=invalid", 400)
}
