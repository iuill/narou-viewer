package illustration

import (
	"context"
	"encoding/json"
	"errors"
	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/extractiontest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/application/readerassistant"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/memos"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

type testLibrary struct {
	loaded []string
	texts  map[string]string
}

func (*testLibrary) GetToc(_ context.Context, novel string) (*library.TocResponse, error) {
	return &library.TocResponse{NovelID: novel, Episodes: []library.TocEpisodeSummary{
		{EpisodeIndex: "4"}, {EpisodeIndex: "5"}, {EpisodeIndex: "7"}, {EpisodeIndex: "10"}, {EpisodeIndex: "12"},
	}}, nil
}

func (l *testLibrary) GetEpisode(_ context.Context, novel, episode string) (*library.EpisodeResponse, error) {
	l.loaded = append(l.loaded, episode)
	text := l.texts[episode]
	if text == "" {
		text = "青い外套を着た。場面" + episode
	}
	return &library.EpisodeResponse{NovelID: novel, EpisodeIndex: episode, ReaderDocument: library.ReaderDocument{
		Blocks: []library.ReaderBlock{{Type: "paragraph", Section: "body", Inlines: []library.ReaderInline{
			{Type: "text", Text: text},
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
	s.image = func(_ context.Context, config ai.OpenRouterConfig, prompt, aspectRatio string) (ai.GeneratedImage, error) {
		imageCalls++
		if config.ModelID != "image-model" || aspectRatio != "3:4" || !strings.Contains(prompt, "縦長") ||
			!strings.Contains(prompt, "日本のライトノベルの挿絵") || !strings.Contains(prompt, "紺の外套") ||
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
	saved, err := s.Generate(ctx, "novel", "10", ImageRequest{Plan: plan})
	if err != nil || saved.AssetID == "" || imageCalls != 1 {
		t.Fatalf("generate: %#v, %v, calls %d", saved, err, imageCalls)
	}
	if _, err = s.Generate(ctx, "novel", "10", ImageRequest{Plan: plan}); !errors.Is(err, ErrExists) || imageCalls != 1 {
		t.Fatalf("duplicate generation: %v, calls %d", err, imageCalls)
	}

	db, err := memos.Open(dir, "novel")
	if err != nil {
		t.Fatal(err)
	}
	items := db.Memos()
	if len(items) != 1 || !strings.Contains(items[0].Body, "memo-asset:"+saved.AssetID) ||
		items[0].Source == nil || items[0].Source.Kind != "episode_illustration" ||
		items[0].Source.EpisodeIndex == nil || *items[0].Source.EpisodeIndex != "10" {
		t.Fatalf("unexpected memos: %#v", items)
	}
	memoPath := filepath.Join(dir, "novel_memos", "novel.yaml")
	memoYAML, err := os.ReadFile(memoPath)
	if err != nil {
		t.Fatal(err)
	}
	const stringID = `episode_index: "10"`
	if !strings.Contains(string(memoYAML), stringID) {
		t.Fatalf("expected string episode ID in saved memo: %s", memoYAML)
	}
	legacyYAML := strings.NewReplacer("schema_version: 2", "schema_version: 1", stringID, "episode_index: 10").Replace(string(memoYAML))
	if err := os.WriteFile(memoPath, []byte(legacyYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	if current, err := s.Current(ctx, "novel", "10"); err != nil || len(current.Illustrations) != 1 || current.Illustrations[0] != saved {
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
	if _, err := s.Generate(t.Context(), "fixture", "1", ImageRequest{Plan: Plan{Scene: "門", Prompt: "石の門"}}); !errors.Is(err, ErrBusy) {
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

func TestAppearanceEnrichmentUsesScopedProfileAndOlderBodyWithoutChangingScene(t *testing.T) {
	for _, mode := range []string{"extract", "profile-only", "invented evidence", "empty after normalization", "low budget", "unavailable", "without profile"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			lib := &testLibrary{texts: map[string]string{
				"4":  "案内人は灰色の髪《かみ》を結んだ。道中。",
				"10": "リオは青い外套を着て門に立った。場面10。",
				"12": "将来リオは白髪になった。",
			}}
			if mode != "without profile" {
				if err := extractiontest.SaveGeneratedSummary(dir, "novel", "12", []characters.GeneratedCharacter{{
					CharacterID: "rio", CanonicalName: "リオ", CanonicalEpisodeIndex: "5", FirstAppearanceEpisodeIndex: "4",
					Aliases:           []characters.GeneratedTextVersion{{Text: "案内人", EpisodeIndex: "4"}},
					AppearanceHistory: []characters.GeneratedHistoryVersion{{Text: "茶色の瞳。", EpisodeIndex: "4"}, {Text: "白髪になった。", EpisodeIndex: "12"}},
				}}); err != nil {
					t.Fatal(err)
				}
			} else {
				lib.texts["4"] = "リオは灰色の髪を結んだ。"
			}
			s := New(lib, readerassistant.NewService(readerassistant.Dependencies{Library: lib, StateDir: dir}), dir, filepath.Join(dir, "usage.sqlite"))
			s.resolve = func() (*store.ResolvedAIGenerationConfig, error) {
				return &store.ResolvedAIGenerationConfig{APIKey: "mock-key", ModelID: "text-model", ImageModel: "image-model"}, nil
			}
			calls := 0
			s.chat = func(_ context.Context, _ ai.OpenRouterConfig, messages []ai.ChatMessage) (ai.ChatResult, error) {
				calls++
				payload := messages[1].Content.(string)
				if calls == 1 {
					if strings.Contains(payload, "灰色") || strings.Contains(payload, "白髪") {
						t.Fatal("old and future appearances must not participate in choosing the scene")
					}
					return ai.ChatResult{Answer: `{"scene":"門","sceneEvidence":"場面10","prompt":"門の前に立つ","characters":[{"name":"リオ","appearance":"青い外套","evidence":"青い外套を着て","profileAppearance":"捏造","evidenceEpisodeNumber":90}]}`}, nil
				}
				var candidates []appearanceCandidate
				if err := json.Unmarshal([]byte(payload), &candidates); err != nil || len(candidates) != 1 || len(candidates[0].OlderPassages) != 1 ||
					!strings.Contains(candidates[0].OlderPassages[0].Text, "灰色の髪") || strings.Contains(payload, "白髪") {
					t.Fatalf("unexpected supplemental data: %#v, %v", candidates, err)
				}
				wantProfile := "茶色の瞳。"
				if mode == "without profile" {
					wantProfile = ""
				}
				if candidates[0].ProfileAppearance != wantProfile || candidates[0].Evidence != "青い外套を着て" {
					t.Fatalf("unexpected appearance sources: %#v", candidates[0])
				}
				switch mode {
				case "unavailable":
					return ai.ChatResult{}, errors.New("provider unavailable")
				case "invented evidence":
					return ai.ChatResult{Answer: `{"characters":[{"name":"リオ","appearance":"架空の描写","evidence":"書かれていない"}]}`}, nil
				case "empty after normalization":
					return ai.ChatResult{Answer: `{"characters":[{"name":"リオ","appearance":"架空の描写","evidence":"、 《かみ》！"}]}`}, nil
				case "profile-only":
					return ai.ChatResult{Answer: `{"characters":[{"name":"リオ","appearance":"茶色の瞳、青い外套","evidence":""}]}`}, nil
				}
				return ai.ChatResult{Answer: `{"scene":"改変","characters":[{"name":"リオ","appearance":"灰色の髪、青い外套","evidence":"灰色の髪 を結んだ！","evidenceEpisodeNumber":90}]}`}, nil
			}
			ctx := t.Context()
			wantCalls := 2
			if mode == "low budget" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
				defer cancel()
				wantCalls = 1
			}
			plan, err := s.Prepare(ctx, "novel", "10")
			if err != nil || calls != wantCalls || plan.Scene != "門" || plan.Prompt != "門の前に立つ" || slices.Contains(lib.loaded, "12") {
				t.Fatalf("unexpected plan: %#v, calls %d, loaded %v, %v", plan, calls, lib.loaded, err)
			}
			char := plan.Characters[0]
			switch mode {
			case "unavailable", "invented evidence", "empty after normalization", "low budget":
				if char.Appearance != "青い外套" || char.EvidenceEpisodeNumber != 0 || char.ProfileAppearance != "茶色の瞳。" {
					t.Fatalf("first draft was not preserved: %#v", char)
				}
			case "profile-only":
				if char.Appearance != "茶色の瞳、青い外套" || char.Evidence != "青い外套を着て" || char.EvidenceEpisodeNumber != 0 {
					t.Fatalf("profile appearance did not preserve current evidence: %#v", char)
				}
			default:
				if char.Appearance != "灰色の髪、青い外套" || char.EvidenceEpisodeNumber != 1 || char.Evidence != "灰色の髪 を結んだ！" {
					t.Fatalf("older episode appearance missing: %#v", char)
				}
			}
		})
	}
}

func TestAppearanceProfileLookupUsesOnlyUniqueVisibleNames(t *testing.T) {
	dir := t.TempDir()
	if err := extractiontest.SaveGeneratedSummary(dir, "novel", "12", []characters.GeneratedCharacter{
		{CharacterID: "rio", CanonicalName: "リオ", CanonicalEpisodeIndex: "4", FirstAppearanceEpisodeIndex: "4",
			FullNameHistory:   []characters.GeneratedTextVersion{{Text: "Rio Alba", EpisodeIndex: "5"}},
			Aliases:           []characters.GeneratedTextVersion{{Text: "Lia", EpisodeIndex: "4"}, {Text: "案内人", EpisodeIndex: "4"}, {Text: "灯台守", EpisodeIndex: "12"}},
			AppearanceHistory: []characters.GeneratedHistoryVersion{{Text: "茶色の瞳", EpisodeIndex: "4"}, {Text: "白髪", EpisodeIndex: "12"}}},
		{CharacterID: "other", CanonicalName: "ユノ", CanonicalEpisodeIndex: "5", FirstAppearanceEpisodeIndex: "5",
			Aliases:           []characters.GeneratedTextVersion{{Text: "案内人", EpisodeIndex: "5"}},
			AppearanceHistory: []characters.GeneratedHistoryVersion{{Text: "青い瞳", EpisodeIndex: "5"}}},
	}); err != nil {
		t.Fatal(err)
	}
	lib := &testLibrary{}
	toc, _ := lib.GetToc(t.Context(), "novel")
	s := &Service{library: lib, dir: dir}
	subjects := []Character{
		{Name: "リオ"}, {Name: "ＲＩＯ　ＡＬＢＡ"}, {Name: "　lIA　"},
		{Name: "案内人"}, {Name: "灯台守"}, {Name: "Rio"},
	}
	got := s.findAppearancePassages(t.Context(), "novel", "10", toc.Episodes[:4], 0, subjects)
	if len(got) != 3 {
		t.Fatalf("only a unique visible name can supply an appearance: %+v", got)
	}
	for i, match := range got {
		if match.Name != subjects[i].Name || match.ProfileAppearance != "茶色の瞳" {
			t.Fatalf("unexpected appearance for %q: %+v", subjects[i].Name, match)
		}
	}
}
