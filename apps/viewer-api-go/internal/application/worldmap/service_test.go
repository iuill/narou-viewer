package worldmap

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/application/readerassistant"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb/testfixture"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

type fixtureLibrary struct {
	mu           sync.Mutex
	loads        []string
	firstEpisode string
}

func (f *fixtureLibrary) GetToc(_ context.Context, id string) (*library.TocResponse, error) {
	if id != "fixture" {
		return nil, nil
	}
	first := f.firstEpisode
	if first == "" {
		first = "1"
	}
	return &library.TocResponse{NovelSummary: library.NovelSummary{NovelID: id}, Episodes: []library.TocEpisodeSummary{
		{EpisodeIndex: first, Title: "第1話", BodyStatus: "complete", ContentEtag: "one"},
		{EpisodeIndex: "3", Title: "第2話", BodyStatus: "complete", ContentEtag: "three"},
		{EpisodeIndex: "2", Title: "未来の題名", BodyStatus: "complete", ContentEtag: "two"},
	}}, nil
}

func (f *fixtureLibrary) GetEpisode(_ context.Context, id, index string) (*library.EpisodeResponse, error) {
	f.mu.Lock()
	f.loads = append(f.loads, index)
	f.mu.Unlock()
	body := "北の山を越えると合成の港がある。"
	if index == "2" {
		body = "北の山には境界外限定地名がある。"
	}
	return &library.EpisodeResponse{NovelID: id, EpisodeIndex: index, ContentEtag: index, ReaderDocument: library.ReaderDocument{
		Blocks: []library.ReaderBlock{{Type: "paragraph", Section: "body", Inlines: []library.ReaderInline{{Type: "text", Text: body}}}},
	}}, nil
}

type fixtureSettings struct {
	config *store.ResolvedAIGenerationConfig
}

func TestPreviewReadsOnlyExtractionHeaders(t *testing.T) {
	dir := t.TempDir()
	write := func(folder, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(dir, folder), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, folder, "fixture.yaml"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	head := "schema_version: 1\nnovel_id: fixture\nprocessed_up_to_episode_index: '3'\n"
	testfixture.Write(t, dir, "fixture", extractiondb.Profiles, head+"characters: []\n")
	testfixture.Write(t, dir, "fixture", extractiondb.Events, head+"episode_etags:\n- episode_index: '1'\n- episode_index: '3'\ncharacters: []\n")
	testfixture.Write(t, dir, "fixture", extractiondb.Terms, head+"terms: []\n")
	lib := &fixtureLibrary{}
	assistant := readerassistant.NewService(readerassistant.Dependencies{Library: lib, Settings: fixtureSettings{
		&store.ResolvedAIGenerationConfig{APIKey: "test", ModelID: "fixture/text", ImageModel: "fixture/images"},
	}})
	s := NewService(lib, assistant, dir, "")
	input := Request{Current: "2"}
	preview, err := s.Preview(t.Context(), "fixture", input)
	if err != nil || !preview.TermsReady || preview.TermsProcessedThrough != 2 || preview.ImageModel != "fixture/images" {
		t.Fatalf("preview read an extraction payload or pricing: %+v, %v", preview, err)
	}
	prepared, err := s.prepare(t.Context(), "fixture", input)
	if err != nil || prepared.TermsReady != preview.TermsReady || prepared.TermsProcessedThrough != preview.TermsProcessedThrough {
		t.Fatalf("preview and generation disagree about committed terms: %+v %+v %v", preview, prepared, err)
	}
	if err := extractiondb.Update(dir, "fixture", func(tx *sql.Tx) error {
		_, err := tx.Exec("ALTER TABLE terms RENAME COLUMN name TO broken_name")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	preview, err = s.Preview(t.Context(), "fixture", input)
	if err != nil || !preview.TermsReady {
		t.Fatalf("preview must not decode term rows: %+v %v", preview, err)
	}
	if _, err := s.prepare(t.Context(), "fixture", input); err == nil {
		t.Fatal("generation should still validate the full extraction records")
	}
	input.SearchOnly = true
	if prepared, err := s.prepare(t.Context(), "fixture", input); err != nil || prepared.Boundary != "3" || len(prepared.terms) > 0 {
		t.Fatalf("search-only should not read extraction data: %+v, %v", prepared, err)
	}
	lib.firstEpisode = "7"
	preview, err = s.Preview(t.Context(), "fixture", input)
	if err != nil || preview.TermsReady || preview.TermsProcessedThrough != 0 {
		t.Fatalf("preview should not trust a mismatched TOC prefix: %+v, %v", preview, err)
	}
	write("term_profiles", "unknown format\n")
	preview, err = s.Preview(t.Context(), "fixture", input)
	if err != nil || preview.TermsReady || preview.TermsStatusUnknown || preview.ImageModel == "" {
		t.Fatalf("legacy YAML has no usable terms and should not block search-only: %+v, %v", preview, err)
	}
	if err := os.Remove(filepath.Join(dir, "term_profiles", "fixture.yaml")); err != nil {
		t.Fatal(err)
	}
	if err := extractiondb.Update(dir, "fixture", func(tx *sql.Tx) error {
		_, err := tx.Exec("ALTER TABLE result_sets RENAME COLUMN frontier TO broken_frontier")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	preview, err = s.Preview(t.Context(), "fixture", input)
	if err != nil || preview.TermsReady || !preview.TermsStatusUnknown {
		t.Fatalf("malformed current storage should be unknown: %+v, %v", preview, err)
	}
}

func (f fixtureSettings) ResolveActiveAIGenerationConfig() (*store.ResolvedAIGenerationConfig, error) {
	return f.config, nil
}

func TestPromptGenerationUsesFixedBoundaryAndRecordsUsageOnly(t *testing.T) {
	const goodSpec = `{"boundaryEpisodeIndex":"3","worldName":"","regions":[],"places":[{"name":"合成の港","kind":"city","region":"","note":"","evidenceEpisodes":[1]}],"relations":[],"factions":[],"uncertain":[]}`
	var calls int
	release := make(chan struct{})
	var once sync.Once
	defer once.Do(func() { close(release) })
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var input struct {
			Messages   []ai.ChatMessage    `json:"messages"`
			Tools      []ai.ToolDefinition `json:"tools"`
			Usage      map[string]bool     `json:"usage"`
			ToolChoice string              `json:"tool_choice"`
			MaxTokens  int                 `json:"max_tokens"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		payload, _ := json.Marshal(input.Messages)
		if strings.Contains(string(payload), "境界外限定地名") || strings.Contains(string(payload), "未来の題名") || strings.Contains(string(payload), "未確定の用語") {
			t.Error("outside-boundary information reached the provider")
		}
		if !input.Usage["include"] {
			t.Error("expected usage reporting")
		}
		calls++
		content := goodSpec
		var toolCalls []ai.ToolCall
		switch calls {
		case 1:
			if !strings.Contains(string(payload), "抽出済みの合成地名") {
				t.Error("saved terms were not included in the geography prompt")
			}
			if !strings.Contains(string(payload), "用語の候補（第1話までの抽出結果）") ||
				!strings.Contains(string(payload), "第1話より後、第2話までの地名や位置関係") ||
				!strings.Contains(string(payload), "search_full_text で本文を確認") {
				t.Error("the prompt must distinguish the extracted range from the newer episode to search")
			}
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
			if len(input.Tools) != 2 || input.Tools[0].Function.Name != "search_full_text" || input.Tools[1].Function.Name != "load_passages" {
				t.Error("unexpected tool set")
			}
			content = ""
			var tool ai.ToolCall
			tool.ID, tool.Type = "search", "function"
			tool.Function.Name = "search_full_text"
			tool.Function.Arguments = `{"query":"北の山"}`
			for i := 1; i <= worldMapToolLimit+1; i++ {
				tool.ID = "search-" + strconv.Itoa(i)
				toolCalls = append(toolCalls, tool)
			}
		case 2:
			if len(input.Tools) != 2 || input.ToolChoice != "none" || !strings.Contains(string(payload), "合成の港") {
				t.Error("expected a tool-disabled final turn with the bounded evidence and tool definitions")
			}
			var replies []ai.ChatMessage
			for _, message := range input.Messages {
				if message.Role == "tool" {
					replies = append(replies, message)
				}
			}
			if len(replies) != worldMapToolLimit+1 ||
				replies[len(replies)-1].ToolCallID != "search-21" ||
				!strings.Contains(replies[len(replies)-1].Content.(string), "上限に達しました") {
				t.Error("expected matching rejection for the last tool call")
			}
			content = strings.Replace(goodSpec, `"boundaryEpisodeIndex":"3"`, `"boundaryEpisodeIndex":"2"`, 1)
		case 3:
			if len(input.Tools) != 2 || input.ToolChoice != "none" {
				t.Error("repair must not run any tools")
			}
			if !strings.Contains(string(payload), "前回の検証エラー") ||
				!strings.Contains(string(payload), errSpecBoundary.Error()) ||
				!strings.Contains(string(payload), "合成の港") ||
				input.Messages[len(input.Messages)-2].Content != strings.Replace(goodSpec, `"boundaryEpisodeIndex":"3"`, `"boundaryEpisodeIndex":"2"`, 1) {
				t.Error("expected the invalid JSON and bounded tool evidence in the repair")
			}
		case 4:
			if len(input.Tools) != 0 || input.MaxTokens <= 2500 || !strings.Contains(string(payload), "古地図・羊皮紙風") {
				t.Error("prompt stage input is invalid")
			}
			content = "日本語ラベル「合成の港」を描く。"
		default:
			t.Error("unexpected generation request")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": content, "tool_calls": toolCalls}}},
			"usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15, "cost": 0.01}})
	}))
	defer provider.Close()
	t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)

	dir := t.TempDir()
	lib := &fixtureLibrary{}
	usageDB := filepath.Join(dir, "usage.sqlite")
	assistant := readerassistant.NewService(readerassistant.Dependencies{Library: lib, StateDir: dir,
		Settings: fixtureSettings{&store.ResolvedAIGenerationConfig{APIKey: "test", ModelID: "fixture/world-map"}}})
	s := NewService(lib, assistant, dir, usageDB)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	input := Request{Current: "2", Style: "parchment", Mode: "prompt_only"}
	preview, err := s.Preview(ctx, "fixture", input)
	if err != nil || preview.Boundary != "3" || preview.BoundaryNumber != 2 || preview.TermsReady {
		t.Fatalf("preview %+v %v", preview, err)
	}
	if _, err := s.Start(ctx, ctx, "fixture", input); !errors.Is(err, ErrTerms) {
		t.Fatalf("terms consent %v", err)
	}
	head := "processed_up_to_episode_index: '1'\n"
	testfixture.Write(t, dir, "fixture", extractiondb.Profiles, head+"characters: []\n")
	testfixture.Write(t, dir, "fixture", extractiondb.Terms, head+`terms:
- term: 抽出済みの合成地名
  category_history: [{episode_index: '1', category: place}]
  description_history: [{episode_index: '1', text: 既知の場所。}]
- term: 未確定の用語
  category_history: [{episode_index: '3', category: place}]
  description_history: [{episode_index: '3', text: 抽出境界より先の未確定履歴。}]
`)
	preview, err = s.Preview(ctx, "fixture", input)
	if err != nil || preview.TermsReady || preview.TermsProcessedThrough != 1 || preview.BoundaryNumber != 2 {
		t.Fatalf("expected a usable partial terms snapshot, got %+v %v", preview, err)
	}
	doc, err := s.Start(ctx, ctx, "fixture", input)
	if err != nil || doc.Status != specRunning {
		t.Fatalf("start %+v %v", doc, err)
	}
	if _, err := s.Start(ctx, ctx, "fixture", input); !errors.Is(err, ErrBusy) {
		t.Fatalf("concurrent generation %v", err)
	}
	once.Do(func() { close(release) })
	for {
		doc, err = s.Get("fixture", doc.ID)
		if err != nil {
			t.Fatal(err)
		}
		if doc.Status == promptReady {
			break
		}
		if doc.Status == failed || doc.Status == interrupted {
			t.Fatalf("terminal status %+v", doc)
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
	lib.mu.Lock()
	sawLatest := false
	for _, index := range lib.loads {
		sawLatest = sawLatest || index == "3"
		if index == "2" {
			t.Error("out-of-bound episode was read")
		}
	}
	lib.mu.Unlock()
	if !sawLatest {
		t.Error("text search did not reach the newer episode inside the map boundary")
	}
	for _, feature := range []string{"world_map_spec", "world_map_prompt"} {
		run, found, err := ai.LoadUsageRun(usageDB, doc.ID+"-"+feature)
		if err != nil || !found || run.HasSnapshot || run.Snapshot != nil || run.TotalCost <= 0 || run.TotalTokens <= 0 {
			t.Fatalf("usage record %+v %v %v", run, found, err)
		}
		if feature == "world_map_spec" && (run.ToolCallCount != worldMapToolLimit || run.TotalTokens != 45) {
			t.Fatalf("expected only executed tools and all three model responses: %+v", run)
		}
	}
	if _, err := s.EditPrompt("fixture", doc.ID, " ", 1); !errors.Is(err, ErrPrompt) {
		t.Fatalf("empty prompt: %v", err)
	}
	if _, err := s.EditPrompt("fixture", doc.ID, "編集", 0); !errors.Is(err, ErrBusy) {
		t.Fatalf("stale prompt: %v", err)
	}
	const editedPrompt = "\t編集\n二行目\n"
	edited, err := s.EditPrompt("fixture", doc.ID, editedPrompt, 1)
	if err != nil || len(edited.Prompts) != 2 || edited.Prompts[1].Text != editedPrompt {
		t.Fatalf("edit %+v %v", edited, err)
	}
	items, err := s.List("fixture")
	if err != nil || len(items) != 1 || items[0].Status != promptReady {
		t.Fatalf("list %+v %v", items, err)
	}
	if prompts := items[0].Prompts; len(prompts) != 2 || prompts[1].Text != editedPrompt {
		t.Fatalf("persisted prompts = %+v, want edited prompt %q", prompts, editedPrompt)
	}
	if err := Prune(dir, "fixture"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get("fixture", doc.ID); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pruned session: %v", err)
	}
}

func TestFullSessionTransitionsDirectlyFromPromptToImages(t *testing.T) {
	dir := t.TempDir()
	lib := &fixtureLibrary{}
	var fixture bytes.Buffer
	if err := png.Encode(&fixture, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	var calls int
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/images/models/fixture/images/endpoints":
			_, _ = w.Write([]byte(`{"endpoints":[{"pricing":[{"billable":"output_image","unit":"image","cost_usd":0.05}]}]}`))
		case r.Method == http.MethodGet:
			w.WriteHeader(http.StatusNotFound)
		case r.URL.Path == "/images":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString(fixture.Bytes())}}})
		default:
			calls++
			answer := `{"boundaryEpisodeIndex":"1","places":[{"name":"合成の港","kind":"city","evidenceEpisodes":[1]}]}`
			if calls == 2 {
				answer = "合成の港を描く"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": answer}}}})
		}
	}))
	defer provider.Close()
	t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)
	assistant := readerassistant.NewService(readerassistant.Dependencies{Library: lib, StateDir: dir, Settings: fixtureSettings{
		&store.ResolvedAIGenerationConfig{APIKey: "test", ModelID: "fixture/text", ImageModel: "fixture/images"},
	}})
	service := NewService(lib, assistant, dir, filepath.Join(dir, "usage.sqlite"))
	request := Request{Current: "3", Mode: "full", Style: "atlas", SearchOnly: true, CandidateCount: 1}
	pricing := service.ImagePricing(t.Context())
	if pricing.ImageModel != "fixture/images" || pricing.ImageCostMinUSD == nil || *pricing.ImageCostMinUSD != 0.05 {
		t.Fatalf("image pricing: %+v", pricing)
	}
	doc, err := service.Start(t.Context(), t.Context(), "fixture", request)
	if err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); ; {
		current, err := service.Get(doc.NovelID, doc.ID)
		if err != nil {
			t.Fatal(err)
		}
		switch current.Status {
		case ready:
			if len(current.Candidates) != 1 || current.Candidates[0].Status != ready {
				t.Fatalf("unexpected session: %+v", current)
			}
			return
		case promptReady, failed, interrupted:
			t.Fatalf("full generation ended early: %+v", current)
		}
		if time.Now().After(deadline) {
			t.Fatal("full generation did not complete")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestBoundaryAndSessionRecovery(t *testing.T) {
	dir := t.TempDir()
	lib := &fixtureLibrary{}
	s := NewService(lib, readerassistant.NewService(readerassistant.Dependencies{Library: lib, StateDir: dir}), dir, filepath.Join(dir, "usage.sqlite"))
	for _, input := range []Request{{Current: "1"}, {Current: "1", Boundary: "2"}, {Current: "unknown"}} {
		if _, err := s.Preview(t.Context(), "fixture", input); !errors.Is(err, ErrBoundary) {
			t.Fatalf("boundary %+v: %v", input, err)
		}
	}
	if _, err := s.Preview(t.Context(), "missing", Request{}); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unknown work: %v", err)
	}
	if _, err := s.Start(t.Context(), t.Context(), "fixture", Request{Style: "unknown"}); !errors.Is(err, ErrStyle) {
		t.Fatalf("unknown style: %v", err)
	}
	if _, err := s.Start(t.Context(), t.Context(), "fixture", Request{Current: "2", Style: "atlas", SearchOnly: true}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unconfigured AI: %v", err)
	}
	id := "map_" + strings.Repeat("A", 26)
	if err := writeSession(dir, Session{SchemaVersion: 1, ID: id, NovelID: "fixture", Status: specRunning}); err != nil {
		t.Fatal(err)
	}
	doc, err := s.Get("fixture", id)
	if err != nil || doc.Status != interrupted {
		t.Fatalf("recovered %+v %v", doc, err)
	}
	if _, err := s.Get("fixture", "../session.yaml"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid session ID: %v", err)
	}
	if err := writeSession(dir, Session{SchemaVersion: 99, ID: id, NovelID: "fixture"}); err != nil {
		t.Fatal(err)
	}
	if err := Prune(dir, "fixture"); err == nil {
		t.Fatal("unsupported schema was removed")
	}
}

func TestGenerationSkipsPromptAfterUnusableGeography(t *testing.T) {
	for _, test := range []struct {
		name, answer, notice string
		calls                int
	}{
		{"invalid JSON", "invalid JSON", "地理情報の生成に失敗しました。", 2},
		{"no places after filtering", `{"boundaryEpisodeIndex":"1","places":[{"name":"合成の未来の港","kind":"city","evidenceEpisodes":[2]}]}`, "確認できる地名がありませんでした。", 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			checkGenerationFailure(t, test.answer, test.notice, test.calls)
		})
	}
}

func checkGenerationFailure(t *testing.T, answer, notice string, expectedCalls int) {
	t.Helper()
	dir := t.TempDir()
	lib := &fixtureLibrary{}
	assistant := readerassistant.NewService(readerassistant.Dependencies{Library: lib, StateDir: dir})
	usageDB := filepath.Join(dir, "usage.sqlite")
	service := NewService(lib, assistant, dir, usageDB)
	id := "map_" + strings.Repeat("B", 26)
	doc := Session{SchemaVersion: 1, ID: id, NovelID: "fixture", Boundary: "1", BoundaryNumber: 1, ModelID: "fixture/bad-map", Status: specRunning}
	toc, err := lib.GetToc(t.Context(), doc.NovelID)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		calls++
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": answer}}}})
	}))
	defer provider.Close()
	t.Setenv("OPENROUTER_API_BASE_URL", provider.URL)
	model := ai.OpenRouterConfig{APIKey: "test", ModelID: doc.ModelID}
	scope := scope{episodes: toc.Episodes[:1]}
	if err := writeSession(dir, doc); err != nil {
		t.Fatal(err)
	}
	service.generate(t.Context(), doc, scope, styles["atlas"], model, imageBatch{})
	result, err := service.Get(doc.NovelID, id)
	if err != nil || result.Status != failed || result.Error != notice || len(result.Prompts) != 0 || calls != expectedCalls {
		t.Fatalf("failure: %+v, calls %d, error %v", result, calls, err)
	}
	run, found, err := ai.LoadUsageRun(usageDB, id+"-world_map_spec")
	if err != nil || !found || run.Status != "failed" || run.HasSnapshot {
		t.Fatalf("usage: %+v %v %v", run, found, err)
	}
	if err := Prune(dir, doc.NovelID); err != nil {
		t.Fatal(err)
	}
	if service.finishStage(doc, promptReady, "", stageUsage(doc, "world_map_prompt", time.Now(), ai.ChatResult{}, 0)) {
		t.Fatal("deleted session unexpectedly updated")
	}
}

func TestCanceledTextStagesKeepReportedUsage(t *testing.T) {
	for _, tt := range []struct {
		status, feature, nextStatus string
	}{
		{specRunning, "world_map_spec", promptRunning},
		{promptRunning, "world_map_prompt", promptReady},
	} {
		t.Run(tt.feature, func(t *testing.T) {
			stateDir := t.TempDir()
			usageDB := filepath.Join(stateDir, "usage.sqlite")
			service := NewService(nil, nil, stateDir, usageDB)
			doc := Session{SchemaVersion: schema.Current, ID: "map_" + strings.Repeat("A", 26),
				NovelID: "fixture", ModelID: "fixture/text", Status: tt.status}
			if err := writeSession(stateDir, doc); err != nil {
				t.Fatal(err)
			}
			ctx := service.registerWorker(t.Context(), doc)
			defer service.releaseWorker(doc)
			stopped, err := service.Cancel(doc.NovelID, doc.ID)
			if err != nil || stopped.Status != canceled || ctx.Err() != context.Canceled {
				t.Fatalf("cancel failed: %+v %v", stopped, err)
			}
			usage := stageUsage(doc, tt.feature, time.Now(), ai.ChatResult{
				InputTokens: 12, OutputTokens: 3, TotalTokens: 15, Cost: 0.024,
			}, 0)
			doc.Prompts = []PromptVersion{{Version: 1, Text: "停止後の応答"}}
			if service.finishStage(doc, tt.nextStatus, "", usage) {
				t.Fatal("a canceled worker can advance the session")
			}
			stored, err := service.Get(doc.NovelID, doc.ID)
			if err != nil || stored.Status != canceled || len(stored.Prompts) != 0 || !stored.UpdatedAt.Equal(stopped.UpdatedAt) {
				t.Fatalf("canceled session was overwritten: %+v %v", stored, err)
			}
			record, found, err := ai.LoadUsageRun(usageDB, usage.RunID)
			if err != nil || !found || record.Status != canceled || record.TotalTokens != 15 || record.TotalCost != 0.024 || record.HasSnapshot {
				t.Fatalf("unexpected canceled usage: %+v %v %v", record, found, err)
			}
		})
	}
}

func TestListForHistoryReadsOnlyRetainedSessions(t *testing.T) {
	dir := t.TempDir()
	service := NewService(nil, nil, dir, "")
	if rows, err := service.ListForHistory(context.Background()); err != nil || len(rows) != 0 {
		t.Fatalf("missing history = %+v, %v", rows, err)
	}
	now := time.Now().UTC()
	novel := "fixture"
	active := Session{SchemaVersion: 2, ID: "map_" + strings.Repeat("A", 26), NovelID: novel, Status: imagesRunning, UpdatedAt: now}
	expired := Session{SchemaVersion: 2, ID: "map_" + strings.Repeat("B", 26), NovelID: novel, Status: ready, UpdatedAt: now.Add(-sessionRetention - time.Hour)}
	for _, doc := range []Session{active, expired} {
		if err := writeSession(dir, doc); err != nil {
			t.Fatal(err)
		}
	}
	service.active.Store(novel, active.ID)
	rows, err := service.ListForHistory(context.Background())
	if err != nil || len(rows) != 1 || rows[0].Status != imagesRunning {
		t.Fatalf("retained history = %+v, %v", rows, err)
	}
	if _, err := os.Stat(sessionPath(dir, novel, expired.ID)); err != nil {
		t.Fatalf("history removed expired row: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := service.ListForHistory(ctx); err != context.Canceled {
		t.Fatalf("canceled history = %v", err)
	}
	broken := Session{SchemaVersion: 2, ID: "map_" + strings.Repeat("C", 26), NovelID: novel, UpdatedAt: now}
	if err := writeSession(dir, broken); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sessionPath(dir, novel, broken.ID), []byte("invalid YAML: ["), 0o600); err != nil {
		t.Fatal(err)
	}
	if rows, err := service.ListForHistory(context.Background()); err != nil || len(rows) != 1 || rows[0].ID != active.ID {
		t.Fatalf("history with a malformed session = %+v, %v", rows, err)
	}
	if _, err := listSessions(dir, novel); err == nil {
		t.Fatal("strict per-work listing accepted malformed session")
	}
}

func TestPreviewDistinguishesObsoleteSQLiteFromUnknownVersion(t *testing.T) {
	dir := t.TempDir()
	const id = "fixture"
	if err := extractiondb.EnsureStateDir(dir); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", extractiondb.Path(dir, id))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE documents(kind TEXT); CREATE TABLE records(kind TEXT); PRAGMA user_version=1"); err != nil {
		t.Fatal(err)
	}
	service := NewService(&fixtureLibrary{}, readerassistant.NewService(readerassistant.Dependencies{}), dir, "")
	input := Request{Current: "2"}
	preview, err := service.Preview(t.Context(), id, input)
	if err != nil || preview.TermsReady || preview.TermsStatusUnknown {
		t.Fatalf("recognized v1 should not be unknown: %+v %v", preview, err)
	}
	if _, err := db.Exec("PRAGMA user_version=3"); err != nil {
		t.Fatal(err)
	}
	preview, err = service.Preview(t.Context(), id, input)
	if err != nil || preview.TermsReady || !preview.TermsStatusUnknown {
		t.Fatalf("future version should remain unknown: %+v %v", preview, err)
	}
}
