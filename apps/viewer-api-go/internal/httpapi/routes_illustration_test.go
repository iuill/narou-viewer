package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/store"
	"narou-viewer/apps/viewer-api-go/internal/viewerfixture"
)

type illustrationDeadlineRecorder struct {
	*httptest.ResponseRecorder
	writeDeadline time.Time
}

func (r *illustrationDeadlineRecorder) SetWriteDeadline(deadline time.Time) error {
	r.writeDeadline = deadline
	return nil
}

func TestEpisodeIllustrationRoutesSaveDespiteDisconnectAndRemoveDisplay(t *testing.T) {
	const episode = "9223372036854775808"
	dir := viewerfixture.New(t)
	db, err := sql.Open("sqlite", filepath.Join(dir, "novel-fetcher", "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("UPDATE episodes SET episode_id = ?, site_episode_id = ?, display_index = ? WHERE work_id = 1", episode, episode, episode); err != nil {
		t.Fatal(err)
	}
	episodeFile := filepath.Join(dir, "novel-fetcher", "works", "syosetu", "n1234", "episodes", "1.json")
	body, err := os.ReadFile(episodeFile)
	if err != nil {
		t.Fatal(err)
	}
	writeHTTPFixtureFile(t, episodeFile, strings.NewReplacer(
		`"episode_id": "1"`, `"episode_id": "`+episode+`"`,
		`"site_episode_id": "1"`, `"site_episode_id": "`+episode+`"`,
		`"display_index": "1"`, `"display_index": "`+episode+`"`,
		"本文です。", "本文です。橋に着いた。",
	).Replace(string(body)))
	state := store.New(dir)
	if err := state.Initialize(); err != nil {
		t.Fatal(err)
	}
	handler := newTestServerWithLibraryAndStore(dir, library.NewService(filepath.Join(dir, "novel-fetcher")), state)
	novel := library.NovelID(library.Work{ID: 1, Site: "syosetu", SiteWorkID: "n1234"})
	prefix := "/api/library/novels/" + novel
	episodePath := prefix + "/episodes/" + episode
	document := requestJSON(t, handler, http.MethodGet, episodePath, nil, 200)
	if document["episodeIndex"] != episode {
		t.Fatalf("fixture episode ID = %v, want %s", document["episodeIndex"], episode)
	}
	path := episodePath + "/illustration"
	requestJSON(t, handler, http.MethodGet, prefix+"/episodes/bad/illustration", nil, 404)
	missing := prefix + "/episodes/9223372036854775809/illustration"
	requestJSON(t, handler, http.MethodGet, missing, nil, 404)
	requestJSON(t, handler, http.MethodPost, missing+"/plan", nil, 404)
	requestJSON(t, handler, http.MethodGet, path+"/unknown", nil, 404)
	requestJSON(t, handler, http.MethodGet, path+"/plan", nil, 405)
	if recap := requestJSON(t, handler, http.MethodGet, path+"/recap", nil, 200); len(recap) != 0 {
		t.Fatalf("first episode returned a recap: %v", recap)
	}
	requestJSON(t, handler, http.MethodGet, missing+"/recap", nil, 404)
	requestJSON(t, handler, http.MethodPost, path+"/recap/plan", nil, 422)
	requestJSON(t, handler, http.MethodGet, path+"/recap/plan", nil, 405)
	requestJSON(t, handler, http.MethodGet, path+"/recap/unknown", nil, 404)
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
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 3, 4))); err != nil {
		t.Fatal(err)
	}
	clientCtx, disconnect := context.WithCancel(t.Context())
	defer disconnect()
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
			answer := `{"scene":"静かな門","sceneEvidence":"本文です。","prompt":"石の門","characters":[{"name":"旅人","appearance":"青い外套"}]}`
			if len(messages) > 2 {
				if !strings.Contains(messages[2].(map[string]any)["content"].(string), "静かな門") {
					t.Error("saved scene name was not sent with the subsequent draft")
				}
				answer = `{"scene":"川の橋","sceneEvidence":"橋に着いた。","prompt":"橋の遠景","characters":[]}`
			}
			writeJSON(w, 200, map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": answer}}}})
		case "/images":
			prompt, _ := input["prompt"].(string)
			if input["model"] != "mock/image" || input["n"] != float64(1) || strings.Contains(prompt, "本文です。") {
				t.Error("image generation did not use the expected model, count or data boundary")
			}
			if input["aspect_ratio"] != "3:4" {
				t.Errorf("aspect_ratio = %v, want 3:4", input["aspect_ratio"])
			}
			if strings.Contains(prompt, "失敗する構図") {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			if strings.Contains(prompt, "橋の遠景") {
				writeJSON(w, 200, map[string]any{"data": []any{map[string]string{"b64_json": base64.StdEncoding.EncodeToString(picture.Bytes())}}})
				return
			}
			if !strings.Contains(prompt, "紺の外套") || !strings.Contains(prompt, "透明水彩") || !strings.Contains(prompt, "石の門") || strings.Contains(prompt, "青い外套") {
				t.Error("image generation did not use the confirmed appearance")
			}
			disconnect()
			select {
			case <-r.Context().Done():
				t.Error("browser disconnect canceled the upstream image request")
				return
			case <-time.After(50 * time.Millisecond):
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
	requestJSONRaw(t, handler, http.MethodPost, path+"/paragraph/plan", "{", 400)
	requestJSON(t, handler, http.MethodPost, path+"/paragraph/plan", map[string]any{"afterBlock": -1, "contentEtag": document["sourceContentEtag"]}, 422)
	index := -1
	for _, raw := range document["readerDocument"].(map[string]any)["blocks"].([]any) {
		block := raw.(map[string]any)
		if block["type"] == "paragraph" && block["section"] == "body" {
			index++
		}
	}
	input, err := json.Marshal(map[string]any{"afterBlock": index, "contentEtag": document["sourceContentEtag"]})
	if err != nil {
		t.Fatal(err)
	}
	reqPlan := httptest.NewRequest(http.MethodPost, path+"/paragraph/plan", bytes.NewReader(input))
	reqPlan.Header.Set("Content-Type", "application/json")
	reqPlan.Header.Set(apiContractVersionHeader, apiContractVersion)
	planResponse := &illustrationDeadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	handler.ServeHTTP(planResponse, reqPlan)
	var plan map[string]any
	if err := json.Unmarshal(planResponse.Body.Bytes(), &plan); err != nil || planResponse.Code != http.StatusOK {
		t.Fatalf("plan failed: status %d, decode error %v", planResponse.Code, err)
	}
	if remaining := time.Until(planResponse.writeDeadline); remaining <= illustrationPlanTimeout || remaining > streamingWriteDeadline {
		t.Fatalf("write deadline should cover the plan timeout: %v", remaining)
	}
	characters := plan["characters"].([]any)
	characters[0].(map[string]any)["appearance"] = "紺の外套"
	testPrompt := plan["prompt"]
	plan["prompt"] = "失敗する構図"
	requestJSON(t, handler, http.MethodPost, path, plan, 502)
	if current := requestJSON(t, handler, http.MethodGet, path, nil, 200); len(current) != 0 {
		t.Fatal("failed image generation left an illustration")
	}

	plan["prompt"] = testPrompt
	plan["stylePreset"] = "unsupported"
	requestJSON(t, handler, http.MethodPost, path, plan, 422)
	plan["stylePreset"] = "watercolor"
	payload, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(payload)).WithContext(clientCtx)
	req.Header.Set(apiContractVersionHeader, apiContractVersion)
	req.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	if clientCtx.Err() != context.Canceled || response.Code != http.StatusOK {
		t.Fatalf("generation did not finish after disconnect: %v, status %d", clientCtx.Err(), response.Code)
	}
	var result struct{ AssetID string }
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.AssetID == "" {
		t.Fatalf("missing generated asset: %v", err)
	}
	assetID := result.AssetID
	current := requestJSON(t, handler, http.MethodGet, path, nil, 200)
	position := current["illustrations"].([]any)[0].(map[string]any)["position"].(map[string]any)
	if position["contentEtag"] != document["sourceContentEtag"] || position["afterBlock"] != float64(index) {
		t.Fatal(position)
	}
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
	if source := memo["source"].(map[string]any); source["episodeIndex"] != episode {
		t.Fatalf("unexpected memo source: %v", source)
	}
	if !strings.Contains(memo["body"].(string), "memo-asset:"+assetID) {
		t.Fatal("memo does not reference the illustration")
	}
	firstScene := plan["scene"]
	plan["scene"] = "門の別名"
	requestJSON(t, handler, http.MethodPost, path, plan, 409)
	plan["scene"] = firstScene
	secondPlan := requestJSON(t, handler, http.MethodPost, path+"/plan", nil, 200)
	if secondPlan["scene"] != "川の橋" || secondPlan["sceneKey"] == plan["sceneKey"] {
		t.Fatalf("expected a different scene: %#v", secondPlan)
	}
	second := requestJSON(t, handler, http.MethodPost, path, secondPlan, 200)
	if second["memoId"] == memo["id"] {
		t.Fatal("new scene replaced the first memo")
	}
	gallery := requestJSON(t, handler, http.MethodGet, path, nil, 200)["illustrations"].([]any)
	if len(gallery) != 2 || gallery[0].(map[string]any)["memoId"] != memo["id"] || gallery[1].(map[string]any)["memoId"] != second["memoId"] {
		t.Fatalf("unexpected gallery: %#v", gallery)
	}
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, prefix+"/memo-assets/"+assetID, nil))
	if res.Code != 200 || !bytes.Equal(res.Body.Bytes(), picture.Bytes()) {
		t.Fatalf("memo asset missing: status %d", res.Code)
	}
	requestRaw(t, handler, http.MethodDelete, prefix+"/memos/"+memo["id"].(string), map[string]any{"expectedVersion": memo["version"]}, 204)
	remaining := requestJSON(t, handler, http.MethodGet, path, nil, 200)["illustrations"].([]any)
	if len(remaining) != 1 || remaining[0].(map[string]any)["memoId"] != second["memoId"] {
		t.Fatalf("deletion affected a different scene: %#v", remaining)
	}
	requestRaw(t, handler, http.MethodDelete, prefix+"/memos/"+second["memoId"].(string), map[string]any{"expectedVersion": 1}, 204)
	if current := requestJSON(t, handler, http.MethodGet, path, nil, 200); len(current) != 0 {
		t.Fatal("deleted memo left an illustration in the reader")
	}
}

func TestCoverPreviewTimeoutHints(t *testing.T) {
	dir := viewerfixture.New(t)
	state := store.New(dir)
	if err := state.Initialize(); err != nil {
		t.Fatal(err)
	}
	h := newTestServerWithLibraryAndStore(dir, library.NewService(filepath.Join(dir, "novel-fetcher")), state)
	id := library.NovelID(library.Work{ID: 1, Site: "syosetu", SiteWorkID: "n1234"})
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	for _, tc := range []struct{ body, hint string }{
		{`{"prompt":"空","useOpening":true}`, "オフにして背景の説明"},
		{`{"prompt":"空","useOpening":false}`, "速い画像生成モデル"},
	} {
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/library/novels/"+id+"/publications/cover-preview", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		setTestAPIContractHeaders(req)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusGatewayTimeout || !strings.Contains(w.Body.String(), tc.hint) {
			t.Fatalf("request %s: %d %s", tc.body, w.Code, w.Body.String())
		}
	}
}
