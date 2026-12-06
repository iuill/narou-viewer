package illustration

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/memos"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

type testLibrary struct{ loaded []string }

func (*testLibrary) GetToc(_ context.Context, novel string) (*library.TocResponse, error) {
	return &library.TocResponse{NovelID: novel, Episodes: []library.TocEpisodeSummary{
		{EpisodeIndex: "4"}, {EpisodeIndex: "5"}, {EpisodeIndex: "7"}, {EpisodeIndex: "10"}, {EpisodeIndex: "12"},
	}}, nil
}

func (l *testLibrary) GetEpisode(_ context.Context, novel, episode string) (*library.EpisodeResponse, error) {
	l.loaded = append(l.loaded, episode)
	return &library.EpisodeResponse{NovelID: novel, EpisodeIndex: episode, ReaderDocument: library.ReaderDocument{
		Blocks: []library.ReaderBlock{{Type: "paragraph", Section: "body", Inlines: []library.ReaderInline{
			{Type: "text", Text: "青い外套を着た。場面" + episode},
		}}},
	}}, nil
}

func TestIllustrationTwoStagesAndMemoLifecycle(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	lib := &testLibrary{}
	s := &Service{library: lib, dir: dir, usageDB: filepath.Join(dir, "ai_usage.sqlite")}
	s.resolve = func() (*store.ResolvedAIGenerationConfig, error) {
		return &store.ResolvedAIGenerationConfig{APIKey: "mock-key", ModelID: "text-model", ImageModel: "image-model"}, nil
	}
	s.chat = func(_ context.Context, config ai.OpenRouterConfig, messages []ai.ChatMessage) (ai.ChatResult, error) {
		var excerpts []excerpt
		err := json.Unmarshal([]byte(messages[1].Content.(string)), &excerpts)
		if err != nil || len(excerpts) != 3 || excerpts[0].Episode != "5" || excerpts[1].Current || !excerpts[2].Current ||
			config.ModelID != "text-model" {
			t.Fatalf("unexpected excerpt scope: %#v, %v", excerpts, err)
		}
		return ai.ChatResult{Answer: `{"scene":"門","sceneEvidence":"場面10","prompt":"門の前に立つ","characters":[{"name":"旅人","appearance":"青い外套","evidence":"青い外套を着た。"},{"name":"門番","appearance":"赤髪","evidence":"作り話"}]}`}, nil
	}
	imageCalls := 0
	s.image = func(_ context.Context, config ai.OpenRouterConfig, prompt string) (ai.GeneratedImage, error) {
		imageCalls++
		if config.ModelID != "image-model" || !strings.Contains(prompt, "紺の外套") ||
			strings.Contains(prompt, "青い外套") || strings.Contains(prompt, "赤髪") {
			t.Fatalf("wrong image input: %q", prompt)
		}
		return ai.GeneratedImage{Bytes: []byte("\x89PNG\r\n\x1a\nsynthetic")}, nil
	}
	plan, err := s.Prepare(ctx, "novel", "10")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(lib.loaded, []string{"5", "7", "10"}) || imageCalls != 0 ||
		plan.Characters[0].Evidence == "" || plan.Characters[1].Evidence != "" {
		t.Fatalf("unexpected draft: %#v, loaded %v", plan, lib.loaded)
	}
	plan.Characters[0].Appearance, plan.Characters[1].Appearance = "紺の外套", ""
	saved, err := s.Generate(ctx, "novel", "10", plan)
	if err != nil || saved.AssetID == "" || imageCalls != 1 {
		t.Fatalf("generate: %#v, %v, calls %d", saved, err, imageCalls)
	}
	if _, err = s.Generate(ctx, "novel", "10", plan); !errors.Is(err, ErrExists) || imageCalls != 1 {
		t.Fatalf("duplicate generation: %v, calls %d", err, imageCalls)
	}

	db, err := memos.Open(dir, "novel")
	if err != nil {
		t.Fatal(err)
	}
	items := db.Memos()
	if len(items) != 1 || !strings.Contains(items[0].Body, "memo-asset:"+saved.AssetID) ||
		items[0].Source.Kind != "episode_illustration" || *items[0].Source.EpisodeIndex != 10 {
		t.Fatalf("unexpected memos: %#v", items)
	}
	if current, err := s.Current(ctx, "novel", "10"); err != nil || current != saved {
		t.Fatalf("current: %#v, %v", current, err)
	}
	if current, err := s.Current(ctx, "novel", "12"); err != nil || current.AssetID != "" {
		t.Fatalf("unrelated episode: %#v, %v", current, err)
	}
	if err := db.Save([]memos.Memo{}); err != nil {
		t.Fatal(err)
	}
	if current, err := s.Current(ctx, "novel", "10"); err != nil || current.AssetID != "" {
		t.Fatalf("deleted memo still visible: %#v, %v", current, err)
	}
}

func TestPlanRejectsSceneFromPreviousEpisode(t *testing.T) {
	_, err := parsePlan(`{"scene":"前の話","sceneEvidence":"船が出た","prompt":"出港"}`,
		[]excerpt{{Text: []string{"船が出た"}}, {Current: true, Text: []string{"城に着いた"}}})
	if !errors.Is(err, ErrPlan) {
		t.Fatalf("expected invalid plan, got %v", err)
	}
}

func TestExcerptPartsKeepsBothEndsWithoutSplittingRunes(t *testing.T) {
	if got := excerptParts("雨夜と城門", 4); !slices.Equal(got, []string{"雨夜", "城門"}) {
		t.Fatalf("unexpected excerpts: %v", got)
	}
}

func TestPrepareAndGenerateRejectConcurrentCalls(t *testing.T) {
	s := &Service{}
	s.active.Store("fixture", true)
	if _, err := s.Prepare(t.Context(), "fixture", "1"); !errors.Is(err, ErrBusy) {
		t.Fatalf("concurrent plan: %v", err)
	}
	if _, err := s.Generate(t.Context(), "fixture", "1", Plan{Scene: "門", Prompt: "石の門"}); !errors.Is(err, ErrBusy) {
		t.Fatalf("concurrent image: %v", err)
	}
}

func TestPlanAcceptsSceneTypographyDifferencesButNotEmptyOrPriorEvidence(t *testing.T) {
	excerpts := []excerpt{
		{Text: []string{"船《ふね》が出た。"}},
		{Current: true, Text: []string{"旅人は、剣《つるぎ》を抜いた。"}},
	}
	for _, test := range []struct {
		name, evidence string
		wantValid      bool
	}{
		{"plain quote", "旅人は剣を抜いた", true},
		{"spaces and different ruby", "旅人は 剣《けん》を\n抜いた！", true},
		{"previous episode", "船が出た", false},
		{"not present", "剣を置いた", false},
		{"empty after normalization", " 《つるぎ》、。", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			answer, err := json.Marshal(map[string]any{
				"scene": "門前の旅人", "prompt": "旅人が門の前に立つ", "sceneEvidence": test.evidence,
				"characters": []Character{{Name: "旅人", Evidence: "剣を抜いた"}},
			})
			if err != nil {
				t.Fatal(err)
			}
			plan, err := parsePlan(string(answer), excerpts)
			if (err == nil) != test.wantValid {
				t.Fatalf("parsePlan error = %v, want valid %v", err, test.wantValid)
			}
			if test.wantValid && plan.Characters[0].Evidence != "" {
				t.Fatal("character evidence should still require a verbatim match")
			}
		})
	}
}
