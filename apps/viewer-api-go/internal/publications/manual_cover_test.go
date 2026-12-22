package publications

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func testCover(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestManualCoverLifecycle(t *testing.T) {
	dir := t.TempDir()
	s := NewService(dir)
	const isbn = "9784040000008"
	original := Entry{ID: "original", Kind: KindNovel, ISBN13: isbn, Title: "test", CoverSource: openLibrary, ImageURL: coverURL(isbn), Warnings: []string{"open_library_lookup_failed"}}
	if _, err := s.repository.PutEntry("a", original); err != nil {
		t.Fatal(err)
	}
	n, err := s.SetManualCover("a", "original", "", testCover(t, 800, 1200), false)
	if err != nil {
		t.Fatal(err)
	}
	id := n.Entries[0].ManualCoverID
	if !validCoverID(id) {
		t.Fatal(id)
	}
	if _, err := s.SetDisplayCover("a", DisplayCoverInput{EntryID: "original"}); err != nil {
		t.Fatal(err)
	}
	s = NewService(dir)
	shown, err := s.Get("a")
	if err != nil || shown.DisplayCoverEntryID != "original" || shown.Entries[0].CoverSource != "手動登録" || len(shown.Entries[0].Warnings) != 0 {
		t.Fatal(shown, err)
	}
	if ids, err := s.CoverISBNs(); err != nil || len(ids) != 0 {
		t.Fatal(ids, err)
	}
	if _, err := s.RefreshCover(t.Context(), isbn); !errors.Is(err, ErrInvalidEntry) {
		t.Fatal(err)
	}
	for small, width := range map[bool]int{false: 768, true: 192} {
		data, err := s.ManualCover("a", id, small)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width != width || cfg.Height != width*3/2 {
			t.Fatal(cfg, err)
		}
	}
	for _, q := range [][2]string{{"b", id}, {"a", "../../publications.yaml"}} {
		if _, err := s.ManualCover(q[0], q[1], false); !errors.Is(err, ErrCoverMissing) {
			t.Fatal(err)
		}
	}
	if _, err := s.SetManualCover("a", "original", "", testCover(t, 40, 50), false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "publication_covers", id+".jpg")); !os.IsNotExist(err) {
		t.Fatal("old cover left behind")
	}
	t.Setenv("PUBLICATION_PROVIDER_OPEN_LIBRARY_ENABLED", "1")
	n, err = s.SetManualCover("a", "original", "", nil, true)
	if err != nil || n.Entries[0].ImageURL != original.ImageURL || n.Entries[0].ManualCoverID != "" || n.DisplayCoverEntryID != "original" {
		t.Fatal(n, err)
	}
	if files, err := os.ReadDir(s.repository.coverDir()); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}

func TestStandaloneManualCover(t *testing.T) {
	s := NewService(t.TempDir())
	data := testCover(t, 32, 48)
	for _, invalid := range [][]byte{nil, []byte("not an image"), data[:len(data)/2], make([]byte, MaxManualCoverBytes+1)} {
		if _, err := s.SetManualCover("a", "", KindNovel, invalid, false); !errors.Is(err, ErrInvalidCover) {
			t.Fatal(err)
		}
	}
	if _, err := s.SetManualCover("a", "", "invalid", data, false); !errors.Is(err, ErrInvalidKind) {
		t.Fatal(err)
	}
	if _, err := s.SetManualCover("a", "missing", KindComic, data, false); !errors.Is(err, ErrInvalidEntry) {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := s.SetManualCover("a", "", KindComic, data, false); err != nil {
			t.Fatal(err)
		}
	}
	n, err := s.Get("a")
	if err != nil || len(n.Entries) != 2 || n.Entries[0].ID == n.Entries[1].ID {
		t.Fatal(n, err)
	}
	e := n.Entries[0]
	if _, err := s.PutEntry(t.Context(), "a", e.ID, EntryInput{Mode: OverrideModeDisabled}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ManualCover("a", e.ManualCoverID, false); !errors.Is(err, ErrCoverMissing) {
		t.Fatal(err)
	}
	n, err = s.PutEntry(t.Context(), "a", e.ID, EntryInput{Mode: OverrideModeVisible})
	if err != nil || n.Entries[0].Status != EntryStatusManual {
		t.Fatal(n, err)
	}
	n, err = s.SetManualCover("a", e.ID, "", nil, true)
	if err != nil || len(n.Entries) != 1 {
		t.Fatal(n, err)
	}
	if _, err := s.repository.PruneNovel("a"); err != nil {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(s.repository.coverDir()); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}
