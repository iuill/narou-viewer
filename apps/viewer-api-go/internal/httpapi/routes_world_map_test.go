package httpapi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/application/worldmap"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

func TestWorldMapBoundaryAndRoutes(t *testing.T) {
	dir := newHTTPAPITestData(t)
	state := store.New(dir)
	if err := state.Initialize(); err != nil {
		t.Fatal(err)
	}
	handler := newTestServerWithLibraryAndStore(dir, library.NewService(filepath.Join(dir, "novel-fetcher")), state)
	id := library.NovelID(library.Work{ID: 1, Site: "syosetu", SiteWorkID: "n1234"})
	path := "/api/library/novels/" + id + "/world-maps"
	preview := requestJSON(t, handler, http.MethodGet, path+"/preview?currentEpisodeIndex=1&spoilerBoundaryEpisodeIndex=1", nil, 200)
	if preview["boundaryEpisodeIndex"] != "1" || preview["boundaryEpisodeNumber"] != float64(1) {
		t.Fatalf("preview: %+v", preview)
	}
	requestJSON(t, handler, http.MethodGet, path+"/preview?currentEpisodeIndex=1", nil, 422)
	requestJSON(t, handler, http.MethodGet, path+"/sessions", nil, 200)
	requestJSON(t, handler, http.MethodGet, path+"/sessions/missing", nil, 404)
	requestJSON(t, handler, http.MethodPut, path+"/sessions/missing/prompt", map[string]any{"prompt": "edited", "expectedVersion": 1}, 404)
	requestJSON(t, handler, http.MethodPut, path+"/sessions/missing/prompt", map[string]any{"prompt": "", "expectedVersion": 1}, 422)
	requestJSON(t, handler, http.MethodPost, path+"/sessions", map[string]any{"mode": "full"}, 400)
	requestJSON(t, handler, http.MethodPost, path+"/sessions", map[string]any{"mode": "prompt_only", "stylePreset": "atlas"}, 503)
	requestJSON(t, handler, http.MethodGet, path+"/unknown", nil, 404)
	requestJSON(t, handler, http.MethodPost, path+"/preview", map[string]any{}, 405)
	requestJSON(t, handler, http.MethodPost, path+"/sessions/missing", map[string]any{}, 405)
	requestJSON(t, handler, http.MethodGet, path+"/sessions/missing/prompt", nil, 405)
	requestJSON(t, handler, http.MethodPut, path+"/sessions", map[string]any{}, 405)
}

func TestWorldMapErrorResponses(t *testing.T) {
	for _, test := range []struct {
		err    error
		status int
	}{
		{nil, 202}, {os.ErrNotExist, 404}, {worldmap.ErrBusy, 409}, {worldmap.ErrBoundary, 422},
		{worldmap.ErrUnavailable, 503}, {errors.New("internal"), 500},
	} {
		res := httptest.NewRecorder()
		writeWorldMapResult(res, 202, nil, test.err)
		if res.Code != test.status {
			t.Fatalf("%v: %d != %d", test.err, res.Code, test.status)
		}
	}
}
