package httpapi

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

func TestEpisodeIllustrationRoutesSaveOneMemoAndRemoveDisplay(t *testing.T) {
	dir := newHTTPAPITestData(t)
	state := store.New(dir)
	if err := state.Initialize(); err != nil {
		t.Fatal(err)
	}
	handler := newTestServerWithLibraryAndStore(dir, library.NewService(filepath.Join(dir, "novel-fetcher")), state)
	novel := library.NovelID(library.Work{ID: 1, Site: "syosetu", SiteWorkID: "n1234"})
	prefix := "/api/library/novels/" + novel
	path := prefix + "/episodes/1/illustration"
	requestJSON(t, handler, http.MethodGet, prefix+"/episodes/bad/illustration", nil, 404)
	requestJSON(t, handler, http.MethodGet, prefix+"/episodes/99/illustration", nil, 404)
	requestJSON(t, handler, http.MethodGet, path+"/unknown", nil, 404)
	requestJSON(t, handler, http.MethodGet, path+"/plan", nil, 405)
	requestJSON(t, handler, http.MethodDelete, path, map[string]any{}, 405)
	requestJSON(t, handler, http.MethodPost, path+"/plan", nil, 503)
	requestJSONRaw(t, handler, http.MethodPost, path, "{", 400)
	requestJSON(t, handler, http.MethodPost, path, map[string]any{}, 422)

	t.Setenv("AI_GENERATION_SETTINGS_MASTER_PASSPHRASE", "test-passphrase")
	if _, err := state.PutAIGenerationSettings(store.AIGenerationSettingsUpdate{
		PreferredMode: testStringPtr("llm"),
		SharedProviders: &store.AISharedProvidersInput{
			OpenRouter: store.AIProviderCredentialInput{APIKey: testStringPtr("mock-key"), APIKeySet: true},
		},
		ProfilesSet: true,
		Profiles: []store.AIProfileInput{{ID: "default", Label: "Default", Provider: "openrouter",
			Credentials: store.AIProfileCredentialsInput{Source: "shared"}, ModelID: testStringPtr("mock/text"),
			ImageModelSet: true, ImageModel: testStringPtr("mock/image")}},
	}); err != nil {
		t.Fatal(err)
	}

	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input map[string]any
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Errorf("decode upstream request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/chat/completions":
			messages := input["messages"].([]any)
			if input["model"] != "mock/text" || !strings.Contains(messages[1].(map[string]any)["content"].(string), "本文です。") {
				t.Error("planning did not send the expected fixture excerpt")
			}
			writeJSON(w, 200, map[string]any{"choices": []any{map[string]any{"message": map[string]string{
				"content": `{"scene":"静かな門","sceneEvidence":"本文です。","prompt":"石の門","characters":[{"name":"旅人","appearance":"青い外套"}]}`,
			}}}})
		case "/images":
			prompt, _ := input["prompt"].(string)
			if input["model"] != "mock/image" || input["n"] != float64(1) || strings.Contains(prompt, "本文です。") {
				t.Error("image generation did not use the expected model, count or data boundary")
			}
			if strings.Contains(prompt, "失敗する構図") {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			if !strings.Contains(prompt, "紺の外套") || strings.Contains(prompt, "青い外套") {
				t.Error("image generation did not use the confirmed appearance")
			}
			writeJSON(w, 200, map[string]any{"data": []any{map[string]string{"b64_json": base64.StdEncoding.EncodeToString(picture.Bytes())}}})
		default:
			t.Errorf("unexpected provider route %q", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer provider.Close()
	t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)

	if current := requestJSON(t, handler, http.MethodGet, path, nil, 200); len(current) != 0 {
		t.Fatalf("expected no saved illustration, got %v", current)
	}
	plan := requestJSON(t, handler, http.MethodPost, path+"/plan", nil, 200)
	characters := plan["characters"].([]any)
	characters[0].(map[string]any)["appearance"] = "紺の外套"
	testPrompt := plan["prompt"]
	plan["prompt"] = "失敗する構図"
	requestJSON(t, handler, http.MethodPost, path, plan, 502)
	if current := requestJSON(t, handler, http.MethodGet, path, nil, 200); len(current) != 0 {
		t.Fatal("failed image generation left an illustration")
	}

	plan["prompt"] = testPrompt
	result := requestJSON(t, handler, http.MethodPost, path, plan, 200)
	assetID := result["assetId"].(string)
	current := requestJSON(t, handler, http.MethodGet, path, nil, 200)
	if current["assetId"] != assetID {
		t.Fatalf("incorrect illustration lookup: %v", current)
	}
	requestJSON(t, handler, http.MethodPost, path, plan, 409)
	list := requestJSON(t, handler, http.MethodGet, prefix+"/memos", nil, 200)
	items := list["memos"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected one memo, got %d", len(items))
	}
	memo := items[0].(map[string]any)
	if !strings.Contains(memo["body"].(string), "memo-asset:"+assetID) {
		t.Fatal("memo does not reference the illustration")
	}
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, prefix+"/memo-assets/"+assetID, nil))
	if res.Code != 200 || !bytes.Equal(res.Body.Bytes(), picture.Bytes()) {
		t.Fatalf("memo asset missing: status %d", res.Code)
	}
	requestRaw(t, handler, http.MethodDelete, prefix+"/memos/"+memo["id"].(string), map[string]any{"expectedVersion": memo["version"]}, 204)
	if current := requestJSON(t, handler, http.MethodGet, path, nil, 200); len(current) != 0 {
		t.Fatal("deleted memo left an illustration in the reader")
	}
}
