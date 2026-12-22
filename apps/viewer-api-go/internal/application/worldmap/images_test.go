package worldmap

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/application/readerassistant"
	"narou-viewer/apps/viewer-api-go/internal/memos"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

func TestImageBatchPartialSuccessAndAdoptionSurvivesDeletion(t *testing.T) {
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/images" {
			t.Errorf("unexpected route %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if requests.Add(1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		var input map[string]any
		_ = json.NewDecoder(r.Body).Decode(&input)
		if input["prompt"] != "合成の港を描く" || input["model"] != "fixture/images" || input["n"] != float64(1) {
			t.Error("unexpected image request")
		}
		if _, exists := input["aspect_ratio"]; exists {
			t.Error("map generation should leave the aspect ratio up to the model")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data":  []any{map[string]string{"b64_json": base64.StdEncoding.EncodeToString(pngBytes.Bytes()), "media_type": "image/png"}},
			"usage": map[string]any{"cost": 0.01},
		})
	}))
	defer provider.Close()
	t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)

	dir := t.TempDir()
	const episode = "9223372036854775808"
	library := &fixtureLibrary{firstEpisode: episode}
	assistant := readerassistant.NewService(readerassistant.Dependencies{Library: library, StateDir: dir,
		Settings: fixtureSettings{&store.ResolvedAIGenerationConfig{APIKey: "test", ModelID: "fixture/text", ImageModel: "fixture/images"}}})
	usageDB := filepath.Join(dir, "usage.sqlite")
	service := NewService(library, assistant, dir, usageDB)
	doc := Session{SchemaVersion: 1, ID: "map_" + strings.Repeat("C", 26), NovelID: "fixture",
		Status: promptReady, Boundary: episode, BoundaryNumber: 1, UpdatedAt: time.Now(),
		Prompts: []PromptVersion{{Version: 1, Text: "合成の港を描く"}},
		Spec:    &Spec{Regions: []Region{{Name: "北の山地"}}, Places: []Place{{Name: "合成の港"}}}}
	if err := writeSession(dir, doc); err != nil {
		t.Fatal(err)
	}
	if _, err := service.StartImages(t.Context(), doc.NovelID, doc.ID, 2, 1); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); ; {
		current, err := service.Get(doc.NovelID, doc.ID)
		if err != nil {
			t.Fatal(err)
		}
		if current.Status == ready && !hasActiveWorker(service, doc.NovelID) {
			doc = current
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("image batch stalled: %+v", current)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if requests.Load() != 2 || doc.Candidates[0].Status != failed || doc.Candidates[1].Status != ready {
		t.Fatalf("expected one success and one failure: %+v", doc.Candidates)
	}
	candidate := doc.Candidates[1]
	run, found, err := ai.LoadUsageRun(usageDB, candidate.ID)
	if err != nil || !found || run.TotalCost != 0.01 || run.HasSnapshot {
		t.Fatalf("invalid usage record: %+v %v %v", run, found, err)
	}
	file, mime, err := service.OpenImage(doc.NovelID, doc.ID, candidate.ID)
	if err != nil || mime != "image/png" {
		t.Fatalf("candidate image: %q %v", mime, err)
	}
	file.Close()
	memo, err := service.Adopt(t.Context(), doc.NovelID, doc.ID, candidate.ID, Adoption{IncludePlaces: true})
	if err != nil || memo.Source == nil || memo.Source.Kind != "world_map" || memo.VisibleFromEpisodeIndex != doc.Boundary ||
		!strings.Contains(memo.Body, "北の山地") || !strings.Contains(memo.Body, "合成の港") {
		t.Fatalf("adoption: %+v %v", memo, err)
	}
	if _, err := service.Adopt(t.Context(), doc.NovelID, doc.ID, candidate.ID, Adoption{MemoID: memo.ID}); err == nil {
		t.Fatal("memo edit without a matching version was accepted")
	}
	if err := service.Delete(doc.NovelID, doc.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.OpenImage(doc.NovelID, doc.ID, candidate.ID); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("candidate still exists: %v", err)
	}
	db, err := memos.Open(dir, doc.NovelID)
	if err != nil || len(db.Memos()) != 1 {
		t.Fatalf("memo was removed: %v", err)
	}
	source := db.Memos()[0].Source
	if source == nil || source.EpisodeIndex == nil || *source.EpisodeIndex != episode || source.BoundaryEpisodeNumber != 1 {
		t.Fatalf("unexpected saved map source: %+v", source)
	}
	_, reference, _ := strings.Cut(db.Memos()[0].Body, "memo-asset:")
	assetID, _, _ := strings.Cut(reference, ")")
	asset, err := db.OpenAsset(assetID)
	if err != nil {
		t.Fatal(err)
	}
	defer asset.Close()
	data, err := io.ReadAll(asset)
	if err != nil || !bytes.Equal(data, pngBytes.Bytes()) {
		t.Fatal("memo asset differs from the selected candidate")
	}
}

func TestInterruptedImageBatchIsNotResumed(t *testing.T) {
	dir := t.TempDir()
	doc := Session{SchemaVersion: 2, ID: "map_" + strings.Repeat("D", 26), NovelID: "fixture",
		Status: imagesRunning, UpdatedAt: time.Now(), Candidates: []Candidate{{Status: "pending"}}}
	if err := writeSession(dir, doc); err != nil {
		t.Fatal(err)
	}
	service := NewService(nil, nil, dir, "")
	current, err := service.Get(doc.NovelID, doc.ID)
	if err != nil || current.Status != interrupted || current.Candidates[0].Status != interrupted {
		t.Fatalf("unexpected state after restart: %+v %v", current, err)
	}
	doc.UpdatedAt = time.Now().Add(-31 * 24 * time.Hour)
	if err := writeSession(dir, doc); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Get(doc.NovelID, doc.ID); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expired session was returned: %v", err)
	}
	if err := writeSession(dir, doc); err != nil {
		t.Fatal(err)
	}
	if err := service.pruneExpired(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(sessionPath(dir, doc.NovelID, doc.ID)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expired session still exists: %v", err)
	}
}

func hasActiveWorker(service *Service, novelID string) bool {
	_, active := service.active.Load(novelID)
	return active
}

func TestCancelStopsTheCurrentBatchAndPreventsFurtherRequests(t *testing.T) {
	entered := make(chan struct{}, 1)
	var requests atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, _ = io.Copy(io.Discard, r.Body)
		entered <- struct{}{}
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
			t.Error("request was not canceled")
		}
	}))
	defer provider.Close()
	t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)
	dir := t.TempDir()
	lib := &fixtureLibrary{}
	assistant := readerassistant.NewService(readerassistant.Dependencies{Library: lib, StateDir: dir,
		Settings: fixtureSettings{&store.ResolvedAIGenerationConfig{APIKey: "test", ModelID: "fixture/text", ImageModel: "fixture/images"}}})
	s := NewService(lib, assistant, dir, filepath.Join(dir, "usage.sqlite"))
	doc := Session{SchemaVersion: 1, ID: "map_" + strings.Repeat("E", 26), NovelID: "fixture", Status: promptReady, UpdatedAt: time.Now(),
		Prompts: []PromptVersion{{Version: 1, Text: "合成の地図"}}}
	if err := writeSession(dir, doc); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Cancel(doc.NovelID, doc.ID); !errors.Is(err, ErrBusy) {
		t.Fatalf("cancel inactive: %v", err)
	}
	if _, err := s.StartImages(t.Context(), doc.NovelID, doc.ID, 5, 1); !errors.Is(err, ErrImageCount) {
		t.Fatalf("invalid count: %v", err)
	}
	if _, err := s.StartImages(t.Context(), doc.NovelID, doc.ID, 2, 2); !errors.Is(err, ErrBusy) {
		t.Fatalf("missing prompt version: %v", err)
	}
	if _, err := s.StartImages(t.Context(), doc.NovelID, doc.ID, 2, 1); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("image request did not start")
	}
	if _, err := s.StartImages(t.Context(), doc.NovelID, doc.ID, 1, 1); !errors.Is(err, ErrBusy) {
		t.Fatalf("duplicate worker: %v", err)
	}
	if err := s.Delete(doc.NovelID, doc.ID); !errors.Is(err, ErrBusy) {
		t.Fatalf("deleted active session: %v", err)
	}
	stopped, err := s.Cancel(doc.NovelID, doc.ID)
	if err != nil || stopped.Status != canceled || stopped.Candidates[0].Status != canceled || stopped.Candidates[1].Status != canceled {
		t.Fatalf("cancel %+v %v", stopped, err)
	}
	for deadline := time.Now().Add(5 * time.Second); hasActiveWorker(s, doc.NovelID); {
		if time.Now().After(deadline) {
			t.Fatal("worker did not stop")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if requests.Load() != 1 {
		t.Fatalf("unexpected extra request: %d", requests.Load())
	}
}

func TestImageQueueRejectsSessionLimitAndMissingModel(t *testing.T) {
	doc := Session{Prompts: []PromptVersion{{Version: 1, Text: "合成の地図"}}, Candidates: make([]Candidate, 39)}
	if err := queueImages(&doc, imageBatch{count: 2, version: 1}); !errors.Is(err, ErrImageCount) {
		t.Fatalf("session limit: %v", err)
	}
	if err := (imageBatch{count: 1}).validate(); !errors.Is(err, ErrImageModel) {
		t.Fatalf("missing model: %v", err)
	}
}
