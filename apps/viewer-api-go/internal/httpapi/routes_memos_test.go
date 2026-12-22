package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/memos"
	"narou-viewer/apps/viewer-api-go/internal/store"
	"narou-viewer/apps/viewer-api-go/internal/viewerfixture"
)

func TestMemoRoutesVersionsOrderAndAssets(t *testing.T) {
	dataDir := viewerfixture.New(t)
	stateStore := store.New(dataDir)
	if err := stateStore.Initialize(); err != nil {
		t.Fatal(err)
	}
	handler := newTestServerWithLibraryAndStore(dataDir, library.NewService(filepath.Join(dataDir, "novel-fetcher")), stateStore)
	novels := requestJSON(t, handler, http.MethodGet, "/api/library/novels", nil, http.StatusOK)
	novelID := novels["novels"].([]any)[0].(map[string]any)["novelId"].(string)
	prefix := "/api/library/novels/" + novelID
	memoPath := prefix + "/memos"
	assetPath := prefix + "/memo-assets"
	serve := func(method, path, contentType string, body io.Reader) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, body)
		req.Header.Set("Content-Type", contentType)
		setTestAPIContractHeaders(req)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}
	upload := func(data []byte) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		file, err := form.CreateFormFile("file", "synthetic.png")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(data); err != nil {
			t.Fatal(err)
		}
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		return serve(http.MethodPost, assetPath, form.FormDataContentType(), &body)
	}
	requestJSON(t, handler, http.MethodGet, "/api/library/novels/invalid.id/memos", nil, http.StatusNotFound)
	requestJSON(t, handler, http.MethodGet, "/api/library/novels/missing/memos", nil, http.StatusNotFound)
	requestJSON(t, handler, http.MethodGet, memoPath+"/nested/missing", nil, http.StatusNotFound)
	requestJSON(t, handler, http.MethodGet, assetPath+"/nested/missing", nil, http.StatusNotFound)
	requestJSON(t, handler, http.MethodPut, memoPath, map[string]any{}, http.StatusMethodNotAllowed)
	requestJSON(t, handler, http.MethodGet, memoPath+"/order", nil, http.StatusMethodNotAllowed)
	requestJSON(t, handler, http.MethodGet, memoPath+"/missing", nil, http.StatusMethodNotAllowed)
	requestJSON(t, handler, http.MethodGet, assetPath, nil, http.StatusMethodNotAllowed)
	requestJSON(t, handler, http.MethodPost, assetPath, map[string]any{}, http.StatusUnsupportedMediaType)
	requestJSON(t, handler, http.MethodPost, memoPath, map[string]any{
		"source": map[string]any{"kind": "unsupported", "episodeIndex": 1},
	}, http.StatusUnprocessableEntity)

	for _, path := range []string{memoPath, memoPath + "/order"} {
		method := http.MethodPost
		if strings.HasSuffix(path, "/order") {
			method = http.MethodPut
		}
		if res := serve(method, path, "application/json", strings.NewReader("{")); res.Code != http.StatusBadRequest {
			t.Fatalf("malformed JSON response: %d %s", res.Code, res.Body)
		}
	}
	if res := serve(http.MethodPost, assetPath, "multipart/form-data; boundary=missing", strings.NewReader("incomplete")); res.Code != http.StatusBadRequest {
		t.Fatalf("malformed multipart response: %d %s", res.Code, res.Body)
	}

	unsupported := upload([]byte("<svg/>"))
	if unsupported.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("SVG response: %d %s", unsupported.Code, unsupported.Body)
	}
	large := upload(make([]byte, memos.MaxAssetBytes+1))
	if large.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize response: %d %s", large.Code, large.Body)
	}
	png := []byte("\x89PNG\r\n\x1a\n")
	image := upload(png)
	var asset struct{ AssetID string }
	if image.Code != http.StatusCreated || json.Unmarshal(image.Body.Bytes(), &asset) != nil || !strings.HasSuffix(asset.AssetID, ".png") {
		t.Fatalf("upload response: %d %s", image.Code, image.Body)
	}
	imageURL := assetPath + "/" + asset.AssetID
	requestJSON(t, handler, http.MethodPost, imageURL, map[string]any{}, http.StatusMethodNotAllowed)
	fetched := serve(http.MethodGet, imageURL, "", nil)
	if fetched.Code != http.StatusOK || !bytes.Equal(fetched.Body.Bytes(), png) ||
		fetched.Header().Get("Content-Type") != "image/png" ||
		fetched.Header().Get("X-Content-Type-Options") != "nosniff" ||
		fetched.Header().Get("ETag") != `"`+strings.TrimSuffix(asset.AssetID, ".png")+`"` {
		t.Fatalf("asset response: %d %v", fetched.Code, fetched.Header())
	}
	requestJSON(t, handler, http.MethodGet, assetPath+"/invalid.png", nil, http.StatusNotFound)

	first := requestJSON(t, handler, http.MethodPost, memoPath, map[string]any{
		"title": "図", "body": "![](memo-asset:" + asset.AssetID + ")",
	}, http.StatusCreated)["id"].(string)
	second := requestJSON(t, handler, http.MethodPost, memoPath, map[string]any{"title": "説明"}, http.StatusCreated)["id"].(string)
	order := serve(http.MethodPut, memoPath+"/order", "application/json", strings.NewReader(`{"memoIds":["`+second+`","`+first+`"]}`))
	if order.Code != http.StatusNoContent {
		t.Fatalf("reorder response: %d %s", order.Code, order.Body)
	}
	requestJSON(t, handler, http.MethodPut, memoPath+"/order", map[string]any{
		"memoIds": []string{first, first},
	}, http.StatusConflict)
	list := requestJSON(t, handler, http.MethodGet, memoPath, nil, http.StatusOK)
	if list["memoCount"] != float64(2) || list["assetCount"] != float64(1) || list["memos"].([]any)[0].(map[string]any)["id"] != second {
		t.Fatalf("list response: %v", list)
	}

	entry := memoPath + "/" + first
	requestJSON(t, handler, http.MethodPut, entry, map[string]any{"title": "missing version"}, http.StatusBadRequest)
	requestJSON(t, handler, http.MethodPut, entry, map[string]any{"expectedVersion": 1, "title": strings.Repeat("a", memos.MaxTitleBytes+1)}, http.StatusUnprocessableEntity)
	update := requestJSON(t, handler, http.MethodPut, entry, map[string]any{"expectedVersion": 1, "title": "更新"}, http.StatusOK)
	if update["version"] != float64(2) {
		t.Fatalf("updated memo: %v", update)
	}
	conflict := requestJSON(t, handler, http.MethodDelete, entry, map[string]any{"expectedVersion": 1}, http.StatusConflict)
	current := conflict["details"].(map[string]any)["current"].(map[string]any)
	if current["title"] != "更新" || current["version"] != float64(2) {
		t.Fatalf("conflict response: %v", conflict)
	}
	removed := serve(http.MethodDelete, entry, "application/json", strings.NewReader(`{"expectedVersion":2}`))
	if removed.Code != http.StatusNoContent {
		t.Fatalf("delete response: %d %s", removed.Code, removed.Body)
	}
	requestJSON(t, handler, http.MethodPut, entry, map[string]any{"expectedVersion": 2}, http.StatusNotFound)
}

func TestMemoSourceEpisodeID(t *testing.T) {
	dir := viewerfixture.New(t)
	state := store.New(dir)
	if err := state.Initialize(); err != nil {
		t.Fatal(err)
	}
	handler := newTestServerWithLibraryAndStore(dir, library.NewService(filepath.Join(dir, "novel-fetcher")), state)
	novel := library.NovelID(library.Work{ID: 1, Site: "syosetu", SiteWorkID: "n1234"})
	path := "/api/library/novels/" + novel + "/memos"
	for _, test := range []struct{ input, want string }{
		{`"9223372036854775808"`, "9223372036854775808"},
		{`42`, "42"},
		{`"0042"`, "0042"},
		{`-1`, ""},
		{`1.5`, ""},
		{`null`, ""},
	} {
		t.Run(test.input, func(t *testing.T) {
			status := http.StatusCreated
			if test.want == "" {
				status = http.StatusUnprocessableEntity
			}
			response := requestJSONRaw(t, handler, http.MethodPost, path,
				`{"source":{"kind":"episode_asset","episodeIndex":`+test.input+`}}`, status)
			if test.want != "" {
				if source := response["source"].(map[string]any); source["episodeIndex"] != test.want {
					t.Fatalf("source episode ID = %v, want %q", source["episodeIndex"], test.want)
				}
			}
		})
	}
}

func TestMemoEpisodeImageCopy(t *testing.T) {
	dataDir := viewerfixture.New(t)
	libraryRoot := filepath.Join(dataDir, "novel-fetcher")
	workRoot := filepath.Join(libraryRoot, "works", "syosetu", "n1234")
	episodeBody := filepath.Join(workRoot, "episodes", "1.json")
	asset := filepath.Join(workRoot, "assets", "episodes", "1", "fixture image.png")
	png := "\x89PNG\r\n\x1a\n"
	writeHTTPFixtureFile(t, asset, png)
	body, err := os.ReadFile(episodeBody)
	if err != nil {
		t.Fatal(err)
	}
	writeHTTPFixtureFile(t, episodeBody, strings.Replace(string(body),
		`"blocks": [`, `"blocks": [{"type":"image","section":"body","src":"../assets/episodes/1/fixture image.png"},`, 1))

	stateStore := store.New(dataDir)
	if err := stateStore.Initialize(); err != nil {
		t.Fatal(err)
	}
	handler := newTestServerWithLibraryAndStore(dataDir, library.NewService(libraryRoot), stateStore)
	novelID := library.NovelID(library.Work{ID: 1, Site: "syosetu", SiteWorkID: "n1234"})
	path := "/api/library/novels/" + novelID + "/memo-assets"
	source := "/api/library/novels/" + novelID + "/assets/assets/episodes/1/"
	for _, test := range []struct {
		index, url string
		status     int
	}{
		{"", source + "fixture%20image.png", http.StatusBadRequest},
		{"2", source + "fixture%20image.png", http.StatusNotFound},
		{"1", "https://example.org/fixture.png", http.StatusNotFound},
		{"1", source + "pic.jpg", http.StatusNotFound},
		{"1", source + "../1/fixture%20image.png", http.StatusNotFound},
	} {
		requestJSON(t, handler, http.MethodPost, path+"/from-episode-asset", map[string]any{
			"episodeIndex": test.index, "imageUrl": test.url,
		}, test.status)
	}
	copied := requestJSON(t, handler, http.MethodPost, path+"/from-episode-asset", map[string]any{
		"episodeIndex": "1", "imageUrl": source + "fixture%20image.png",
	}, http.StatusCreated)
	if err := os.Remove(asset); err != nil {
		t.Fatal(err)
	}
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, path+"/"+copied["assetId"].(string), nil))
	if res.Code != http.StatusOK || res.Body.String() != png {
		t.Fatalf("copy after removing original: %d %q", res.Code, res.Body.String())
	}
}

func TestMemoVisibilityUpdates(t *testing.T) {
	dir := viewerfixture.New(t)
	state := store.New(dir)
	if err := state.Initialize(); err != nil {
		t.Fatal(err)
	}
	handler := newTestServerWithLibraryAndStore(dir, library.NewService(filepath.Join(dir, "novel-fetcher")), state)
	path := "/api/library/novels/" + library.NovelID(library.Work{ID: 1, Site: "syosetu", SiteWorkID: "n1234"}) + "/memos"
	for _, bad := range []any{"", "-2", 5, "abc", strings.Repeat("1", 65)} {
		requestJSON(t, handler, http.MethodPost, path, map[string]any{"visibleFromEpisodeIndex": bad}, 422)
	}
	const field = "visibleFromEpisodeIndex"
	const episode = "9223372036854775808"
	created := requestJSON(t, handler, http.MethodPost, path, map[string]any{field: episode}, 201)
	entry := path + "/" + created["id"].(string)
	updated := requestJSON(t, handler, http.MethodPut, entry, map[string]any{"title": "編集", "expectedVersion": 1}, 200)
	if created[field] != episode || updated[field] != episode {
		t.Fatal(updated)
	}
	changed := requestJSON(t, handler, http.MethodPut, entry, map[string]any{field: "2", "expectedVersion": 2}, 200)
	if changed[field] != "2" {
		t.Fatal(changed)
	}
	cleared := requestJSON(t, handler, http.MethodPut, entry, map[string]any{field: nil, "expectedVersion": 3}, 200)
	if _, ok := cleared[field]; ok {
		t.Fatal(cleared)
	}
}
