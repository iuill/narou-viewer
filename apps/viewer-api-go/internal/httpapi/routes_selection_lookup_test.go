package httpapi

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
	"narou-viewer/apps/viewer-api-go/internal/fetcher"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

func TestSelectionLookupUsesVisibleNamesAndTermHistory(t *testing.T) {
	data := t.TempDir()
	state := filepath.Join(data, "state")
	f := extractionListFetcher{
		work: fetcher.LibraryWork{ID: 1, Site: "syosetu", SiteWorkID: "n1234", Title: "合成"},
		episodes: []fetcher.LibraryEpisode{
			{EpisodeID: "20", SiteEpisodeID: "20", DisplayIndex: "20", SortOrder: 0, BodyStatus: "complete"},
			{EpisodeID: "3", SiteEpisodeID: "3", DisplayIndex: "3", SortOrder: 1, BodyStatus: "complete"},
		},
	}
	if err := extractiondb.Update(state, extractionListNovelID, func(tx *sql.Tx) error {
		err := characters.SaveGeneratedSummaryTx(tx, extractionListNovelID, "3", []characters.GeneratedCharacter{
			{CharacterID: "source", CanonicalName: "旅人", CanonicalEpisodeIndex: "20", FirstAppearanceEpisodeIndex: "20",
				Aliases: []characters.GeneratedTextVersion{{Text: "ＬＵＮＡ", EpisodeIndex: "20"}}},
			{CharacterID: "target", CanonicalName: "隊長", CanonicalEpisodeIndex: "20", FirstAppearanceEpisodeIndex: "20", SummaryHistory: []characters.GeneratedHistoryVersion{{Text: "第2話で判明した人物情報。", EpisodeIndex: "3"}}},
			{CharacterID: "future", CanonicalName: "別人", CanonicalEpisodeIndex: "20", FirstAppearanceEpisodeIndex: "20",
				Aliases: []characters.GeneratedTextVersion{{Text: "Luna", EpisodeIndex: "3"}}},
		}, []characters.HeuristicEpisode{{EpisodeIndex: "20"}, {EpisodeIndex: "3"}}, characters.SaveGeneratedSummaryOptions{
			TOCPositions:        map[string]int{"20": 1, "3": 2},
			IdentityMergeEvents: []characters.GeneratedIdentityMergeEvent{{SourceCharacterID: "source", TargetCharacterID: "target", EffectiveEpisodeIndex: "3"}},
		})
		if err != nil {
			return err
		}
		return terms.SaveGeneratedTermsTx(tx, "3", []terms.GeneratedTerm{{Term: "Luna", DescriptionFacts: []terms.HistoryVersion{
			{EpisodeIndex: "20", Text: "合成の地名。"},
			{EpisodeIndex: "3", Text: "第2話で判明した用語情報。"},
		}}, {Term: "別語", DescriptionHistory: []terms.HistoryVersion{{EpisodeIndex: "20", Text: "無関係な用語。"}}}}, nil, nil)
	}); err != nil {
		t.Fatal(err)
	}
	request := func(boundary string) (int, selectionLookupResponse) {
		t.Helper()
		s := &Server{dataDir: data, library: library.NewServiceWithFetcher(data, f)}
		res := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/selection-lookup", strings.NewReader(`{"text":"　Ｌｕｎａ　","upToEpisodeIndex":"`+boundary+`"}`))
		req.Header.Set("Content-Type", "application/json")
		s.handleReaderSubroute(res, req, extractionListNovelID, "selection-lookup")
		var result selectionLookupResponse
		if res.Code == http.StatusOK {
			if err := json.Unmarshal(res.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if res.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("lookup response is cacheable")
			}
		}
		return res.Code, result
	}
	code, early := request("20")
	if code != 200 || len(early.Characters) != 1 || early.Characters[0].CharacterID != "source" || early.Characters[0].Importance != nil || len(early.Terms) != 1 || early.Terms[0].Description != "合成の地名。" {
		t.Fatalf("unexpected early lookup: %d %+v", code, early)
	}
	code, late := request("3")
	if code != 200 || len(late.Characters) != 2 || len(late.Terms) != 1 || !strings.Contains(late.Terms[0].Description, "第2話") {
		t.Fatalf("unexpected late lookup: %d %+v", code, late)
	}
	if late.Characters[0].CharacterID == "source" || late.Characters[1].CharacterID == "source" {
		t.Fatalf("merged source still visible: %+v", late.Characters)
	}
	f.episodes[0], f.episodes[1] = f.episodes[1], f.episodes[0]
	f.episodes[0].SortOrder = 0
	f.episodes[1].SortOrder = 1
	code, changed := request("3")
	if code != 200 || len(changed.Characters) != 0 || len(changed.Terms) != 0 {
		t.Fatalf("changed TOC exposed stale results: %d %+v", code, changed)
	}
	if code, _ := request("999"); code != http.StatusBadRequest {
		t.Fatalf("unknown boundary: %d", code)
	}
}

func TestSelectionLookupErrorsAndMissingData(t *testing.T) {
	data := t.TempDir()
	state := filepath.Join(data, "state")
	f := extractionListFetcher{work: fetcher.LibraryWork{ID: 1, Site: "syosetu", SiteWorkID: "n1234"}, episodes: []fetcher.LibraryEpisode{{EpisodeID: "1", DisplayIndex: "1"}}}
	server := &Server{dataDir: data, library: library.NewServiceWithFetcher(data, f)}
	body := `{"text":"合成","upToEpisodeIndex":"1"}`
	request := func(s *Server, id, method, payload string, want int, contains string) {
		t.Helper()
		req := httptest.NewRequest(method, "/selection-lookup", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		s.handleReaderSubroute(res, req, id, "selection-lookup")
		if res.Code != want || !strings.Contains(res.Body.String(), contains) {
			t.Fatalf("status=%d, wanted %d and %q: %s", res.Code, want, contains, res.Body)
		}
	}
	for _, input := range []string{`{"text":`, `{"text":"　","upToEpisodeIndex":"1"}`, `{"text":"合成","upToEpisodeIndex":"x"}`, `{"text":"` + strings.Repeat("霧", 101) + `","upToEpisodeIndex":"1"}`} {
		request(server, extractionListNovelID, http.MethodPost, input, 400, "")
	}
	request(server, extractionListNovelID, http.MethodGet, "", 405, "")
	request(server, "nonexistent", http.MethodPost, body, 404, "")
	request(&Server{}, extractionListNovelID, http.MethodPost, body, 404, "")
	request(server, extractionListNovelID, http.MethodPost, body, 200, `"characters":[],"terms":[]`)
	if err := extractiondb.EnsureStateDir(state); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", extractiondb.Path(state, extractionListNovelID))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := os.MkdirAll(filepath.Join(state, extractiondb.Profiles), 0o700); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(state, extractiondb.Profiles, extractionListNovelID+".yaml")
	if err := os.WriteFile(legacy, []byte("synthetic"), 0o600); err != nil {
		t.Fatal(err)
	}
	request(server, extractionListNovelID, http.MethodPost, body, 409, "EXTRACTION_LEGACY_YAML")
	if err := os.Remove(legacy); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("PRAGMA user_version=99"); err != nil {
		t.Fatal(err)
	}
	request(server, extractionListNovelID, http.MethodPost, body, 500, "Selection lookup could not be completed.")
	if _, err = db.Exec("PRAGMA user_version=3"); err != nil {
		t.Fatal(err)
	}
	request(server, extractionListNovelID, http.MethodPost, body, 500, "Selection lookup could not be completed.")
}
