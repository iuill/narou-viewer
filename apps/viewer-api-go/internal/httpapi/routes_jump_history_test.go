package httpapi

import (
	"net/http"
	"net/url"
	"path/filepath"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/store"
	"narou-viewer/apps/viewer-api-go/internal/viewerfixture"
)

func TestReaderJumpHistoryPersistsLatestTenPerNovel(t *testing.T) {
	dataDir := viewerfixture.New(t)
	libraryService := library.NewService(filepath.Join(dataDir, "novel-fetcher"))
	state := store.New(dataDir)
	if err := state.Initialize(); err != nil {
		t.Fatal(err)
	}
	handler := newTestServerWithLibraryAndStore(dataDir, libraryService, state)
	novels := requestJSON(t, handler, http.MethodGet, "/api/library/novels", nil, http.StatusOK)["novels"].([]any)
	novelID := novels[0].(map[string]any)["novelId"].(string)
	const endpoint = "/api/reader/jump-history"
	novelPath := endpoint + "?novelId=" + url.QueryEscape(novelID)
	if entries := requestJSON(t, handler, http.MethodGet, novelPath, nil, http.StatusOK)["entries"].([]any); len(entries) != 0 {
		t.Fatalf("want initially empty, got %v", entries)
	}
	requestJSON(t, handler, http.MethodPost, endpoint, map[string]any{
		"novelId": novelID, "episodeIndex": "1", "position": -1,
	}, http.StatusBadRequest)
	for i := range 12 {
		requestRaw(t, handler, http.MethodPost, endpoint, map[string]any{
			"novelId": novelID, "episodeIndex": "1", "position": i,
		}, http.StatusNoContent)
	}

	// An identical consecutive location doesn't consume one of the remaining slots.
	requestRaw(t, handler, http.MethodPost, endpoint, map[string]any{
		"novelId": novelID, "episodeIndex": "1", "position": 11,
	}, http.StatusNoContent)

	// A separate store and HTTP client read the committed history.
	state = store.New(dataDir)
	handler = newTestServerWithLibraryAndStore(dataDir, libraryService, state)
	entries := requestJSON(t, handler, http.MethodGet, novelPath, nil, http.StatusOK)["entries"].([]any)
	if len(entries) != 10 {
		t.Fatalf("want 10 entries, got %v", entries)
	}
	for i, raw := range entries {
		entry := raw.(map[string]any)
		if entry["position"] != float64(11-i) || entry["episodeIndex"] != "1" || entry["createdAt"] == "" {
			t.Fatalf("unexpected entry at %d: %v", i, entry)
		}
	}
	if entries := requestJSON(t, handler, http.MethodGet, endpoint+"?novelId=another", nil, http.StatusOK)["entries"].([]any); len(entries) != 0 {
		t.Fatalf("history scoped to wrong novel: %v", entries)
	}
	if _, err := state.PruneNovelState(novelID); err != nil {
		t.Fatal(err)
	}
	if entries := requestJSON(t, handler, http.MethodGet, novelPath, nil, http.StatusOK)["entries"].([]any); len(entries) != 0 {
		t.Fatalf("history still present after prune: %v", entries)
	}
	requestJSON(t, handler, http.MethodPost, endpoint, map[string]any{
		"novelId": novelID, "episodeIndex": "1", "position": 0,
	}, http.StatusGone)
}
