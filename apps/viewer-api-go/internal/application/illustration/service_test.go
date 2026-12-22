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
	loaded     []string
	texts      map[string]string
	tocIndexes []string
}

func (l *testLibrary) GetToc(_ context.Context, novel string) (*library.TocResponse, error) {
	indexes := l.tocIndexes
	if indexes == nil {
		indexes = []string{"4", "5", "7", "10", "12"}
	}
	toc := &library.TocResponse{NovelID: novel}
	for _, index := range indexes {
		toc.Episodes = append(toc.Episodes, library.TocEpisodeSummary{EpisodeIndex: index})
	}
	return toc, nil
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
		items[0].Source == nil || items[0].Source.Kind != "episode_illustration" || items[0].VisibleFromEpisodeIndex != "10" ||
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

func TestPaidGenerationChecksSeparateIllustrationLimit(t *testing.T) {
	db, err := memos.Open(t.TempDir(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	items := make([]memos.Memo, memos.MaxMemos)
	if err = db.Save(items); err != nil {
		t.Fatal(err)
	}
	if err = checkSlot(db, "1", Plan{}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < memos.MaxIllustrations; i++ {
		items = append(items, memos.Memo{Source: &memos.Source{Kind: recapSourceKind}})
	}
	if err = db.Save(items); err != nil {
		t.Fatal(err)
	}
	for _, recap := range []bool{false, true} {
		if !errors.Is(checkTargetSlot(db, "1", Plan{}, recap), ErrMemoLimit) {
			t.Fatal("paid request must stop before generation")
		}
	}
}

func TestRecapUsesPreviousEpisodeOnlyAndSavesSeparately(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	lib := &testLibrary{texts: map[string]string{"7": "旅人は港に着いた。", "10": "続きの展開"}}
	s := &Service{library: lib, dir: dir, usageDB: filepath.Join(dir, "ai_usage.sqlite")}
	s.resolve = func() (*store.ResolvedAIGenerationConfig, error) {
		return &store.ResolvedAIGenerationConfig{APIKey: "mock-key", ModelID: "text-model", ImageModel: "image-model"}, nil
	}
	var answer string
	s.chat = func(_ context.Context, _ ai.OpenRouterConfig, messages []ai.ChatMessage) (ai.ChatResult, error) {
		var excerpts []excerpt
		if err := json.Unmarshal([]byte(messages[1].Content.(string)), &excerpts); err != nil ||
			len(messages) != 2 || len(excerpts) != 1 || !excerpts[0].Current || excerpts[0].Episode != "7" ||
			!slices.Equal(excerpts[0].Text, []string{"旅人は港に着いた。"}) {
			t.Fatalf("recap excerpt scope: %#v, %v", excerpts, err)
		}
		return ai.ChatResult{Answer: answer}, nil
	}
	s.search = func(context.Context, readerassistant.Context, string, int, int, int) map[string]any {
		t.Fatal("recap must not look up earlier character information")
		return nil
	}
	imageCalls := 0
	changeTOC := false
	s.image = func(_ context.Context, _ ai.OpenRouterConfig, prompt, _ string) (ai.GeneratedImage, error) {
		imageCalls++
		if changeTOC {
			lib.tocIndexes = []string{"4", "5", "10", "12"}
		}
		if !strings.Contains(prompt, "墨の濃淡") || strings.Contains(prompt, "旅の目的地") {
			t.Fatalf("unexpected image prompt: %q", prompt)
		}
		return ai.GeneratedImage{Bytes: []byte("\x89PNG\r\n\x1a\nsynthetic")}, nil
	}

	if _, err := s.PrepareRecap(ctx, "novel", "4"); !errors.Is(err, ErrNoPrevious) || len(lib.loaded) != 0 {
		t.Fatalf("first episode: %v, loaded %v", err, lib.loaded)
	}
	answer = `{"scene":"港","sceneEvidence":"続きの展開","prompt":"桟橋を描く","summary":"旅の目的地に着いた。","characters":[]}`
	if _, err := s.PrepareRecap(ctx, "novel", "10"); !errors.Is(err, ErrPlan) {
		t.Fatalf("scene from displayed episode was accepted: %v", err)
	}
	answer = `{"scene":"港","sceneEvidence":"旅人は港に着いた。","prompt":"桟橋を描く","characters":[]}`
	if _, err := s.PrepareRecap(ctx, "novel", "10"); !errors.Is(err, ErrPlan) {
		t.Fatalf("recap without a summary was accepted: %v", err)
	}
	answer = `{"scene":"港","sceneEvidence":"旅人は港に着いた。","prompt":"桟橋を描く","summary":"旅の目的地に着いた。","characters":[{"name":"旅人","appearance":"外套"}]}`
	longSummary := strings.Repeat("あ", 301)
	withSummary := strings.Replace(answer, "旅の目的地に着いた。", longSummary, 1)
	reusableAnswer := answer
	answer = withSummary
	if overlong, err := s.PrepareRecap(ctx, "novel", "10"); err != nil ||
		overlong.Summary != strings.Repeat("あ", 299)+"…" || !validRecapSummary(overlong.Summary) {
		t.Fatalf("overlong summary: %#v, %v", overlong, err)
	}
	answer = reusableAnswer
	plan, err := s.PrepareRecap(ctx, "novel", "10")
	if err != nil || plan.Summary != "旅の目的地に着いた。" || plan.SourceEpisodeIndex != "7" ||
		!slices.Equal(lib.loaded, []string{"7", "7", "7", "7"}) || imageCalls != 0 {
		t.Fatalf("recap plan: %#v, %v, loaded %v, image calls %d", plan, err, lib.loaded, imageCalls)
	}
	if saved, err := s.Recap(ctx, "novel", "10"); err != nil || saved.AssetID != "" {
		t.Fatalf("draft must not be saved: %#v, %v", saved, err)
	}
	request := ImageRequest{Plan: plan, StylePreset: "sumi_ink"}
	if _, err := s.GenerateRecap(ctx, "novel", "12", request); !errors.Is(err, ErrRecapSourceChanged) || imageCalls != 0 {
		t.Fatalf("draft for a different preceding episode accepted: %v", err)
	}
	saved, err := s.GenerateRecap(ctx, "novel", "10", request)
	if err != nil || saved.AssetID == "" || saved.Summary != plan.Summary || imageCalls != 1 {
		t.Fatalf("saved recap: %#v, %v, image calls %d", saved, err, imageCalls)
	}
	if _, err := s.GenerateRecap(ctx, "novel", "10", request); !errors.Is(err, ErrRecapExists) || imageCalls != 1 {
		t.Fatalf("duplicate generation: %v, image calls %d", err, imageCalls)
	}
	if loaded, err := s.Recap(ctx, "novel", "10"); err != nil || loaded != saved {
		t.Fatalf("recap reload: %#v, %v", loaded, err)
	}
	for _, episode := range []string{"7", "10"} {
		if gallery, err := s.Current(ctx, "novel", episode); err != nil || gallery.AssetID != "" {
			t.Fatalf("recap leaked into the regular gallery for %s: %#v, %v", episode, gallery, err)
		}
	}
	if err := s.withMemoStore("novel", func(db *memos.Store) error {
		items := db.Memos()
		if len(items) != 1 || items[0].VisibleFromEpisodeIndex != "7" || items[0].Source.Kind != recapSourceKind || *items[0].Source.EpisodeIndex != "7" {
			t.Fatalf("unexpected saved memo: %#v", items)
		}
		revised := slices.Clone(items)
		revised[0].Body = "画像なし"
		return db.Save(revised)
	}); err != nil {
		t.Fatal(err)
	}
	if loaded, err := s.Recap(ctx, "novel", "10"); err != nil || loaded.AssetID != "" {
		t.Fatalf("recap with a removed image: %#v, %v", loaded, err)
	}
	changeTOC = true
	if _, err := s.GenerateRecap(ctx, "novel", "10", request); !errors.Is(err, ErrRecapSaveTargetChanged) || imageCalls != 2 {
		t.Fatalf("TOC change during image generation: %v, calls %d", err, imageCalls)
	}
	lib.tocIndexes = nil
	if loaded, err := s.Recap(ctx, "novel", "10"); err != nil || loaded.AssetID != "" {
		t.Fatalf("image was saved despite a changed target: %#v, %v", loaded, err)
	}

	lib.texts["7"] = " "
	if _, err := s.PrepareRecap(ctx, "novel", "10"); !errors.Is(err, ErrPreviousText) {
		t.Fatalf("empty preceding text: %v", err)
	}
}

func TestNewIllustrationStylesOnlyChangeDrawingStyle(t *testing.T) {
	for preset, distinctive := range map[string]string{
		"sumi_ink": "筆のかすれ", "american_comic": "大胆な遠近感", "oil_painting": "厚みのある筆致",
	} {
		style, ok := illustrationStyles[preset]
		prompt := imagePrompt(Plan{Prompt: "石造りの門"}, style)
		for _, expected := range []string{distinctive, "石造りの門", "舞台、時代、建築、服装、人物の容姿は場面と人物の指定に従う"} {
			if !ok || !strings.Contains(prompt, expected) {
				t.Errorf("%s: missing %q in %q", preset, expected, prompt)
			}
		}
	}
}

type paragraphLibrary struct{ testLibrary }

func (l *paragraphLibrary) GetEpisode(ctx context.Context, novel, episode string) (*library.EpisodeResponse, error) {
	body, err := l.testLibrary.GetEpisode(ctx, novel, episode)
	body.ReaderDocument.Blocks = append([]library.ReaderBlock{
		{Type: "title"},
		{Type: "paragraph", Section: "introduction", Inlines: []library.ReaderInline{{Type: "text", Text: "前書き"}}},
		{Type: "html", Section: "body", HTML: "<hr>"},
	}, body.ReaderDocument.Blocks...)
	body.ReaderDocument.Blocks = append(body.ReaderDocument.Blocks,
		library.ReaderBlock{Type: "paragraph", Section: "body", Inlines: []library.ReaderInline{
			{Type: "text", Text: "庭"}, {Type: "lineBreak"}, {Type: "lineBreak"},
			{Type: "link", Children: []library.ReaderInline{{Type: "ruby", Text: "門を開いた"}, {Type: "lineBreak"}, {Type: "text", Text: "未読の続き"}}},
		}},
		library.ReaderBlock{Type: "paragraph", Section: "body", Inlines: []library.ReaderInline{{Type: "text", Text: "未読の結末"}}},
		library.ReaderBlock{Type: "paragraph", Section: "body"}, library.ReaderBlock{Type: "image", Section: "body"})
	return body, err
}

func TestParagraphBoundaryAndPersistence(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s := &Service{library: &paragraphLibrary{}, dir: dir, usageDB: filepath.Join(dir, "ai_usage.sqlite")}
	s.resolve = func() (*store.ResolvedAIGenerationConfig, error) {
		return &store.ResolvedAIGenerationConfig{APIKey: "mock", ModelID: "text", ImageModel: "image"}, nil
	}
	calls := 0
	s.chat = func(_ context.Context, _ ai.OpenRouterConfig, messages []ai.ChatMessage) (ai.ChatResult, error) {
		calls++
		text := messages[1].Content.(string)
		if !strings.Contains(text, "場面4") || strings.Contains(text, "前書き") || strings.Contains(text, "未読") || strings.Contains(text, "門を開いた") != (calls == 1) || len(messages) != 2 {
			t.Fatalf("wrong scope: %v", messages)
		}
		return ai.ChatResult{Answer: `{"scene":"門","sceneEvidence":"門を開いた","prompt":"門","position":{"afterBlock":99}}`}, nil
	}
	imageCalls := 0
	s.image = func(context.Context, ai.OpenRouterConfig, string, string) (ai.GeneratedImage, error) {
		imageCalls++
		return ai.GeneratedImage{Bytes: []byte("\x89PNG\r\n\x1a\nsynthetic")}, nil
	}
	body, _ := s.library.GetEpisode(ctx, "novel", "4")
	edition := library.IllustrationContentETag(library.IllustrationParagraphs(body.ReaderDocument))
	for _, index := range []int{-1, 3, 4, 5} {
		if _, err := s.PrepareAt(ctx, "novel", "4", memos.IllustrationPosition{AfterBlock: index, ContentEtag: edition}); !errors.Is(err, ErrPosition) {
			t.Fatal(err)
		}
	}
	for _, br := range []int{-1, 2, 4} {
		if _, err := s.PrepareAt(ctx, "novel", "4", memos.IllustrationPosition{AfterBlock: 1, BeforeBreak: br, ContentEtag: edition}); !errors.Is(err, ErrPosition) {
			t.Fatal(br, err)
		}
	}
	pos := memos.IllustrationPosition{AfterBlock: 1, BeforeBreak: 3, ContentEtag: edition}
	plan, err := s.PrepareAt(ctx, "novel", "4", pos)
	if err != nil || plan.Position == nil || *plan.Position != pos {
		t.Fatal(plan, err)
	}
	plan.Position.ContentEtag = "stale"
	if _, err = s.Generate(ctx, "novel", "4", ImageRequest{Plan: plan}); !errors.Is(err, ErrPosition) || imageCalls != 0 {
		t.Fatal(err)
	}
	plan.Position.ContentEtag = edition
	if _, err = s.Generate(ctx, "novel", "4", ImageRequest{Plan: plan}); err != nil {
		t.Fatal(err)
	}
	gallery, err := s.Current(ctx, "novel", "4")
	if err != nil || len(gallery.Illustrations) != 1 || gallery.Illustrations[0].Position == nil || *gallery.Illustrations[0].Position != pos {
		t.Fatal(gallery, err)
	}
	pos.BeforeBreak = 1
	if _, err = s.PrepareAt(ctx, "novel", "4", pos); !errors.Is(err, ErrPlan) || calls != 2 {
		t.Fatal(err)
	}
}

func TestDuplicateSceneRequiresSameBodyVersion(t *testing.T) {
	plan := Plan{Scene: "門", SceneKey: "key", Position: &memos.IllustrationPosition{ContentEtag: "current"}}
	for _, source := range []*memos.Source{{Scene: "門"}, {SceneKey: "key"}} {
		saved := []memos.Memo{{Source: source}}
		if alreadyIllustrated(saved, plan) {
			t.Fatal("unpositioned scene blocked plan")
		}
		source.Position = &memos.IllustrationPosition{ContentEtag: "old"}
		if alreadyIllustrated(saved, plan) {
			t.Fatal("old scene blocked plan")
		}
		source.Position.ContentEtag = "current"
		if !alreadyIllustrated(saved, plan) {
			t.Fatal("missed duplicate")
		}
	}
}

func TestCoverOnlySendsExplicitPrompt(t *testing.T) {
	calls := 0
	s := &Service{usageDB: filepath.Join(t.TempDir(), "usage.sqlite"), resolve: func() (*store.ResolvedAIGenerationConfig, error) {
		return &store.ResolvedAIGenerationConfig{APIKey: "mock-key", ModelID: "text", ImageModel: "image"}, nil
	},
		image: func(_ context.Context, c ai.OpenRouterConfig, prompt, aspect string) (ai.GeneratedImage, error) {
			calls++
			if c.ModelID != "image" || prompt != coverComposition+"night sky" || !strings.Contains(prompt, "上部35%") || aspect != "2:3" {
				t.Fatal(prompt, aspect)
			}
			if calls > 1 {
				return ai.GeneratedImage{}, errors.New("failure")
			}
			return ai.GeneratedImage{Bytes: []byte("preview")}, nil
		}}
	if _, err := s.GenerateCover(t.Context(), "novel", " ", false); !errors.Is(err, ErrDraft) {
		t.Fatal(err)
	}
	s.active.Store("novel", true)
	if _, err := s.GenerateCover(t.Context(), "novel", "night sky", false); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	s.active.Delete("novel")
	result, err := s.GenerateCover(t.Context(), "novel", "night sky", false)
	if err != nil || string(result.Bytes) != "preview" || calls != 1 {
		t.Fatal(result, err)
	}
	if _, err := s.GenerateCover(t.Context(), "novel", "night sky", false); !errors.Is(err, ErrImage) || calls != 2 {
		t.Fatal(err, calls)
	}
	usage, ok, err := ai.LoadUsage(s.usageDB)
	if err != nil || !ok || usage.ByFeature[ai.FeaturePublicationCover].RunCount != 2 {
		t.Fatal(usage, err)
	}
}

func TestCoverOpening(t *testing.T) {
	lib := &testLibrary{tocIndexes: []string{"2", "4", "7", "8", "11", "12"}, texts: map[string]string{"2": strings.Repeat("風", 5000)}}
	s := &Service{library: lib, usageDB: filepath.Join(t.TempDir(), "usage.sqlite"), resolve: func() (*store.ResolvedAIGenerationConfig, error) {
		return &store.ResolvedAIGenerationConfig{APIKey: "mock-key", ModelID: "text", ImageModel: "image"}, nil
	}}
	preferences := ""
	s.chat = func(ctx context.Context, c ai.OpenRouterConfig, m []ai.ChatMessage) (ai.ChatResult, error) {
		if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 45*time.Second {
			t.Fatal("no time reserved for image generation")
		}
		var input struct {
			Episodes    [][]string `json:"episodes"`
			Preferences string     `json:"preferences"`
		}
		if err := json.Unmarshal([]byte(m[1].Content.(string)), &input); err != nil {
			t.Fatal(err)
		}
		if c.ModelID != "text" || input.Preferences != preferences || len(input.Episodes) != 5 ||
			strings.Count(strings.Join(input.Episodes[0], ""), "風") != 4000 ||
			!strings.Contains(strings.Join(input.Episodes[4], ""), "場面11") {
			t.Fatal("wrong opening scope")
		}
		return ai.ChatResult{Answer: "森の門"}, nil
	}
	images := 0
	s.image = func(_ context.Context, c ai.OpenRouterConfig, prompt, aspect string) (ai.GeneratedImage, error) {
		images++
		if !strings.HasPrefix(prompt, coverComposition+"森の門") || strings.Contains(prompt, "場面") || aspect != "2:3" ||
			(preferences == "" && strings.Contains(prompt, "追加指定")) || (preferences != "" && !strings.HasSuffix(prompt, preferences)) {
			t.Fatal(prompt)
		}
		return ai.GeneratedImage{}, nil
	}
	if _, err := s.GenerateCover(t.Context(), "novel", "", true); err != nil || !slices.Equal(lib.loaded, lib.tocIndexes[:5]) || images != 1 {
		t.Fatal(err, lib.loaded)
	}
	preferences = "アニメ風、明るめの配色"
	if _, err := s.GenerateCover(t.Context(), "novel", preferences, true); err != nil || images != 2 {
		t.Fatal(err, images)
	}
	s.chat = func(context.Context, ai.OpenRouterConfig, []ai.ChatMessage) (ai.ChatResult, error) {
		return ai.ChatResult{}, nil
	}
	if _, err := s.GenerateCover(t.Context(), "novel", "", true); !errors.Is(err, ErrPlan) || images != 2 {
		t.Fatal(err)
	}
	lib.tocIndexes = []string{}
	if _, err := s.GenerateCover(t.Context(), "novel", "", true); !errors.Is(err, ErrCoverText) || images != 2 {
		t.Fatal(err)
	}
}
