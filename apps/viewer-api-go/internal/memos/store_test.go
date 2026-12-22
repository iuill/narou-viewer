package memos

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSavePreservesLeadingWhitespace(t *testing.T) {
	root := t.TempDir()
	db, err := Open(root, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	memos := []Memo{
		{ID: "memo_image", Title: "\nTest memo", Body: "\n\n![](memo-asset:fixture.png)\n\n"},
		{ID: "memo_tab", Body: "\ta\nb"},
	}
	if err := db.Save(memos); err != nil {
		t.Fatal(err)
	}

	db, err = Open(root, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	items := db.Memos()
	if len(items) != len(memos) {
		t.Fatalf("reopened %d memos, want %d", len(items), len(memos))
	}
	for i, want := range memos {
		if got := items[i]; got.ID != want.ID || got.Title != want.Title || got.Body != want.Body {
			t.Errorf("reopened memo = %#v, want %#v", got, want)
		}
	}
}

func TestLegacyNumericSourceEpisodeIDs(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "novel_memos")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "fixture.yaml")
	if err := os.WriteFile(path, []byte(`schema_version: 1
novel_id: fixture
memos:
  - id: illustration
    source: {kind: episode_illustration, episode_index: 42}
  - id: map
    source: {kind: world_map, episode_index: 9223372036854775807, boundary_episode_number: 1}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := Open(root, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"42", "9223372036854775807"} {
		if source := db.Memos()[i].Source; source == nil || source.EpisodeIndex == nil || *source.EpisodeIndex != want {
			t.Fatalf("memo %d did not retain legacy episode ID %s: %+v", i, want, source)
		}
	}
	if err := db.Save(db.Memos()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "schema_version: 3\n") ||
		!strings.Contains(string(data), `episode_index: "42"`) || !strings.Contains(string(data), `episode_index: "9223372036854775807"`) {
		t.Fatalf("expected episode IDs to be saved as strings: %s", data)
	}
}

func TestAssetLifecycle(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	db, err := Open(root, "fixture")
	if err != nil {
		t.Fatal(err)
	}

	png := []byte("\x89PNG\r\n\x1a\n")
	kept, err := db.PutAsset(png, now)
	if err != nil {
		t.Fatal(err)
	}
	unused, err := db.PutAsset(append(png, 1), now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.PutAsset([]byte("<svg/>"), now); !errors.Is(err, ErrAssetType) {
		t.Fatalf("SVG upload error = %v", err)
	}
	if _, err := db.PutAsset(make([]byte, MaxAssetBytes+1), now); err == nil {
		t.Fatal("oversized upload succeeded")
	}
	if err := db.Save([]Memo{{ID: "memo_test", Body: "![](memo-asset:" + kept + ")", Version: 1}}); err != nil {
		t.Fatal(err)
	}

	// A repeated upload of the same bytes renews the editing grace period.
	touched := now.Add(23 * time.Hour)
	if id, err := db.PutAsset(append(png, 1), touched); err != nil || id != unused {
		t.Fatalf("repeat upload: id=%q err=%v", id, err)
	}
	if err := CollectAllOrphans(root, now.Add(25*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if count, err := db.AssetCount(); err != nil || count != 2 {
		t.Fatalf("asset count during grace period: %d (%v)", count, err)
	}
	if err := CollectAllOrphans(root, touched.Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(db.assets, unused)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unreferenced asset stat: %v", err)
	}
	if _, err := os.Stat(filepath.Join(db.assets, kept)); err != nil {
		t.Fatalf("referenced asset stat: %v", err)
	}
	reopened, err := Open(root, "fixture")
	if err != nil || len(reopened.Memos()) != 1 || reopened.Memos()[0].Version != 1 {
		t.Fatalf("open saved memo: %v (%v)", reopened, err)
	}
	if err := reopened.Prune(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{db.path, db.assets} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("pruned path %q: %v", path, err)
		}
	}
}

func TestAssetMIMEUsesDetectedFormat(t *testing.T) {
	db, err := Open(t.TempDir(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		magic string
		mime  string
	}{
		{"\xff\xd8\xff", "image/jpeg"},
		{"GIF89a", "image/gif"},
		{"RIFF\x00\x00\x00\x00WEBPVP8 ", "image/webp"},
	} {
		id, err := db.PutAsset([]byte(test.magic), time.Now())
		if err != nil || AssetMIME(id) != test.mime {
			t.Fatalf("asset format %s: id=%q err=%v", test.mime, id, err)
		}
	}
}

func TestUnknownMemoSchemaRefusesOrphanCollection(t *testing.T) {
	root := t.TempDir()
	db, err := Open(root, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	id, err := db.PutAsset([]byte("\x89PNG\r\n\x1a\n"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Save(nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(db.path, []byte("schema_version: 99\nnovel_id: fixture\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(root, "fixture"); err == nil {
		t.Fatal("unknown memo schema accepted")
	}
	if err := CollectAllOrphans(root, time.Now().Add(48*time.Hour)); err == nil {
		t.Fatal("orphan collection accepted an unknown memo schema")
	}
	if _, err := os.Stat(filepath.Join(db.assets, id)); err != nil {
		t.Fatalf("image should survive rejected collection: %v", err)
	}
}

func TestRemovingLastReferenceRenewsAssetGracePeriod(t *testing.T) {
	stateDir := t.TempDir()
	db, err := Open(stateDir, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	id, err := db.PutAsset([]byte("\x89PNG\r\n\x1a\n"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Save([]Memo{{ID: "first", Body: "![](memo-asset:" + id + ")"}}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(db.assets, id)
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if err := db.Save([]Memo{{ID: "first"}}); err != nil {
		t.Fatal(err)
	}
	// Reopen as startup GC would, so retention must survive a restart.
	if err := CollectAllOrphans(stateDir, time.Now()); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("image removed immediately after last reference: %v", err)
	}
	if err := CollectAllOrphans(stateDir, info.ModTime().Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expired asset: %v", err)
	}
}

func TestV2MemoVisibilityAndSeparateLimits(t *testing.T) {
	root := t.TempDir()
	db, err := Open(root, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Dir(db.path), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(db.path, []byte("schema_version: 2\nnovel_id: fixture\nmemos:\n  - id: original\n    source: {kind: episode_asset, episode_index: \"12\"}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	db, err = Open(root, "fixture")
	if err != nil || db.Memos()[0].VisibleFromEpisodeIndex != "" {
		t.Fatal(err)
	}
	items := db.Memos()
	items[0].VisibleFromEpisodeIndex = "0042"
	if err = db.Save(items); err != nil {
		t.Fatal(err)
	}
	db, err = Open(root, "fixture")
	if err != nil || db.Memos()[0].VisibleFromEpisodeIndex != "0042" || *db.Memos()[0].Source.EpisodeIndex != "12" {
		t.Fatal(err)
	}
	db.doc.Memos = make([]Memo, MaxMemos)
	if !db.MemoLimitReached() || db.IllustrationCount() != 0 {
		t.Fatal("ordinary limit")
	}
	db.doc.Memos[0].Source = &Source{Kind: "episode_recap"}
	db.doc.Memos = append(db.doc.Memos, Memo{Source: &Source{Kind: "episode_illustration"}})
	if db.MemoLimitReached() || db.IllustrationCount() != 2 {
		t.Fatal("image slots")
	}
	db.doc.Memos = append(db.doc.Memos, Memo{Source: &Source{Kind: "world_map"}})
	if !db.MemoLimitReached() {
		t.Fatal("map must count as ordinary")
	}
}
