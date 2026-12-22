package httpapi

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/application/worldmap"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/state/yamlfile"
	"narou-viewer/apps/viewer-api-go/internal/store"
	"narou-viewer/apps/viewer-api-go/internal/viewerfixture"
)

func TestWorldMapBoundaryAndRoutes(t *testing.T) {
	dir := viewerfixture.New(t)
	const secondEpisodeID = "987654321012345"
	reader := viewerfixture.Reader("1", secondEpisodeID)
	state := store.New(dir)
	if err := state.Initialize(); err != nil {
		t.Fatal(err)
	}
	handler := newTestServerWithLibraryAndStore(dir, library.NewServiceWithFetcher(filepath.Join(dir, "novel-fetcher"), reader), state)
	id := library.NovelID(library.Work{ID: 1, Site: "syosetu", SiteWorkID: "n1234"})
	path := "/api/library/novels/" + id + "/world-maps"
	preview := requestJSON(t, handler, http.MethodGet, path+"/preview?currentEpisodeIndex=1&spoilerBoundaryEpisodeIndex=1", nil, 200)
	if preview["boundaryEpisodeIndex"] != "1" || preview["boundaryEpisodeNumber"] != float64(1) {
		t.Fatalf("preview: %+v", preview)
	}
	requestJSON(t, handler, http.MethodGet, path+"/preview?currentEpisodeIndex=1", nil, 400)
	requestJSON(t, handler, http.MethodGet, path+"/preview?currentEpisodeIndex=1&spoilerBoundaryEpisodeIndex="+secondEpisodeID, nil, 422)
	requestJSON(t, handler, http.MethodGet, path+"/preview?currentEpisodeIndex="+secondEpisodeID+"&spoilerBoundaryEpisodeIndex=1", nil, 200)
	requestJSON(t, handler, http.MethodGet, path+"/sessions", nil, 200)
	requestJSON(t, handler, http.MethodGet, path+"/sessions/missing", nil, 404)
	requestJSON(t, handler, http.MethodPut, path+"/sessions/missing/prompt", map[string]any{"prompt": "edited", "expectedVersion": 1}, 404)
	requestJSON(t, handler, http.MethodPut, path+"/sessions/missing/prompt", map[string]any{"prompt": "", "expectedVersion": 1}, 422)
	requestJSON(t, handler, http.MethodPost, path+"/sessions", map[string]any{"mode": "full", "currentEpisodeIndex": "1", "spoilerBoundaryEpisodeIndex": "1"}, 400)
	requestJSON(t, handler, http.MethodPost, path+"/sessions", map[string]any{"mode": "prompt_only", "stylePreset": "atlas", "currentEpisodeIndex": "1"}, 400)
	requestJSON(t, handler, http.MethodPost, path+"/sessions", map[string]any{"mode": "prompt_only", "stylePreset": "atlas", "currentEpisodeIndex": "1", "spoilerBoundaryEpisodeIndex": "1"}, 503)
	requestJSON(t, handler, http.MethodGet, path+"/unknown", nil, 404)
	requestJSON(t, handler, http.MethodPost, path+"/preview", map[string]any{}, 405)
	requestJSON(t, handler, http.MethodPost, path+"/sessions/missing", map[string]any{}, 405)
	requestJSON(t, handler, http.MethodGet, path+"/sessions/missing/prompt", nil, 405)
	requestJSON(t, handler, http.MethodPut, path+"/sessions", map[string]any{}, 405)
	requestJSON(t, handler, http.MethodGet, path+"/sessions/missing/cancel", nil, 405)
	requestJSON(t, handler, http.MethodPost, path+"/sessions/missing/cancel", map[string]any{}, 404)
	requestJSON(t, handler, http.MethodGet, path+"/sessions/missing/candidates", nil, 405)
	requestJSON(t, handler, http.MethodPost, path+"/sessions/missing/candidates", map[string]any{"count": 2, "promptVersion": 1}, 503)
	requestJSON(t, handler, http.MethodDelete, path+"/sessions/missing", nil, 404)

	sessionID := "map_" + strings.Repeat("A", 26)
	imageID := "image_" + strings.Repeat("B", 26)
	root := filepath.Join(dir, "state", "world_map_sessions", id, sessionID)
	imagePath := path + "/sessions/" + sessionID + "/candidates/" + imageID
	doc := worldmap.Session{SchemaVersion: 2, ID: sessionID, NovelID: id, Boundary: "1", BoundaryNumber: 1,
		Status: "ready", Error: "合成の履歴メッセージ", UpdatedAt: time.Now(), Candidates: []worldmap.Candidate{
			{ID: imageID, Status: "ready", MIME: "image/png", ModelID: "fixture/images", CreatedAt: time.Now()},
		}}
	if err := yamlfile.WriteAtomicMode(filepath.Join(root, "session.yaml"), doc, 0o600); err != nil {
		t.Fatal(err)
	}
	server := handler.(*Server)
	if err := ai.SaveUsageRun(server.aiUsageDBPath(), ai.UsageRun{
		RunID: "illustration-fixture", Feature: ai.FeatureEpisodeIllustrationImage, Status: "failed",
		NovelID: &id, CurrentEpisodeIndex: stringPointer(secondEpisodeID), StartedAt: ai.NowISO(), FinishedAt: ai.NowISO(),
	}); err != nil {
		t.Fatal(err)
	}
	brokenDir := filepath.Join(dir, "state", "world_map_sessions", id, "map_"+strings.Repeat("C", 26))
	if err := os.Mkdir(brokenDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(brokenDir, "session.yaml"), []byte("invalid YAML: ["), 0o600); err != nil {
		t.Fatal(err)
	}
	jobs := requestJSON(t, handler, http.MethodGet, "/api/ai-generation/jobs", nil, 200)
	statusByKind := map[string]any{}
	for _, row := range jobs["jobs"].([]any) {
		job := row.(map[string]any)
		statusByKind[job["kind"].(string)] = job["status"]
		if job["kind"] == "illustration" && job["targetEpisodeNumber"] != float64(2) {
			t.Fatalf("illustration history should use the TOC number: %+v", job)
		}
	}
	if len(jobs["jobs"].([]any)) != 3 || statusByKind["world_map"] != "completed" || statusByKind["extraction"] != "completed" ||
		statusByKind["illustration"] != "failed" {
		t.Fatalf("expected mixed AI processing history, got %+v", jobs)
	}
	if err := os.RemoveAll(brokenDir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(server.aiUsageDBPath(), []byte("not sqlite"), 0o600); err != nil {
		t.Fatal(err)
	}
	jobs = requestJSON(t, handler, http.MethodGet, "/api/ai-generation/jobs", nil, 200)
	remaining := map[string]bool{}
	for _, row := range jobs["jobs"].([]any) {
		remaining[row.(map[string]any)["kind"].(string)] = true
	}
	if len(jobs["jobs"].([]any)) != 2 || !remaining["world_map"] || !remaining["extraction"] {
		t.Fatalf("the unavailable usage store should not hide other history: %+v", jobs)
	}

	var fixture bytes.Buffer
	if err := png.Encode(&fixture, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "candidates"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "candidates", imageID), fixture.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	requestJSON(t, handler, http.MethodPost, imagePath+"/image", map[string]any{}, 405)
	requestJSON(t, handler, http.MethodGet, imagePath+"/adopt", nil, 405)
	requestJSON(t, handler, http.MethodGet, imagePath+"/unknown", nil, 404)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, imagePath+"/image", nil))
	if res.Code != 200 || res.Header().Get("Content-Type") != "image/png" || !bytes.Equal(res.Body.Bytes(), fixture.Bytes()) {
		t.Fatalf("invalid image response %d", res.Code)
	}
	created := requestJSON(t, handler, http.MethodPost, imagePath+"/adopt", map[string]any{}, 200)
	updated := requestJSON(t, handler, http.MethodPost, imagePath+"/adopt", map[string]any{"memoId": created["id"], "expectedVersion": 1}, 200)
	if updated["version"] != float64(2) {
		t.Fatalf("memo version %+v", updated)
	}
	requestJSON(t, handler, http.MethodPost, imagePath+"/adopt", map[string]any{"memoId": created["id"], "expectedVersion": 1}, 409)
	requestRaw(t, handler, http.MethodDelete, path+"/sessions/"+sessionID, nil, 204)
	requestJSON(t, handler, http.MethodGet, imagePath+"/image", nil, 404)
	requestJSON(t, handler, http.MethodPost, imagePath+"/adopt", map[string]any{}, 404)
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
