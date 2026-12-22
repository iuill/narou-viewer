package publications

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/gif"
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

func TestManualCoverOrientation(t *testing.T) {
	var b bytes.Buffer
	photo := image.NewGray(image.Rect(0, 0, 400, 200))
	for i := range photo.Pix {
		if i%400 < 200 {
			photo.Pix[i] = 255
		}
	}
	if err := jpeg.Encode(&b, photo, nil); err != nil {
		t.Fatal(err)
	}
	// APP1 with one little-endian TIFF tag, Orientation=6 (90 degrees clockwise).
	data := append([]byte{0xff, 0xd8, 0xff, 0xe1, 0, 34}, []byte("Exif\x00\x00II*\x00\x08\x00\x00\x00")...)
	data = append(data, 1, 0, 0x12, 1, 3, 0, 1, 0, 0, 0, 6, 0, 0, 0, 0, 0, 0, 0)
	data = append(data, b.Bytes()[2:]...)
	s := NewService(t.TempDir())
	n, err := s.SetManualCover("a", "", KindNovel, data, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, small := range []bool{false, true} {
		saved, err := s.ManualCover("a", n.Entries[0].ManualCoverID, small)
		if err != nil || bytes.Contains(saved, []byte("Exif")) {
			t.Fatal("unexpected metadata or missing image", err)
		}
		img, err := jpeg.Decode(bytes.NewReader(saved))
		if err != nil {
			t.Fatal(err)
		}
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		top, _, _, _ := img.At(w/2, h/4).RGBA()
		bottom, _, _, _ := img.At(w/2, 3*h/4).RGBA()
		if w*2 != h || top <= bottom {
			t.Fatalf("incorrect rotation: %v", img.Bounds())
		}
	}
}

func TestCoverGIFOffset(t *testing.T) {
	var b bytes.Buffer
	palette := color.Palette{color.Black, color.White}
	frame := image.NewPaletted(image.Rect(2, 3, 6, 8), palette)
	if err := gif.EncodeAll(&b, &gif.GIF{Image: []*image.Paletted{frame}, Delay: []int{0}, Config: image.Config{ColorModel: palette, Width: 8, Height: 10}}); err != nil {
		t.Fatal(err)
	}
	img, err := decodeCover(b.Bytes())
	if err != nil || img.Bounds() != image.Rect(0, 0, 8, 10) {
		t.Fatal("invalid logical screen", err)
	}
	_, _, _, outside := img.At(0, 0).RGBA()
	_, _, _, inside := img.At(2, 3).RGBA()
	if outside != 0 || inside == 0 {
		t.Fatal("frame offset lost")
	}
}

func TestManualCoverConflict(t *testing.T) {
	s := NewService(t.TempDir())
	for _, id := range []string{"a", "b"} {
		if _, err := s.repository.PutEntry("book", Entry{ID: id, Kind: KindNovel, Status: EntryStatusManual}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SetManualCover("book", id, "", testCover(t, 20, 30), false); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.repository.PutEntryDeleting("book", Entry{ID: "a", Kind: KindNovel}, "b"); !errors.Is(err, ErrManualCoverConflict) {
		t.Fatal(err)
	}
	n, err := s.Get("book")
	if err != nil || len(n.Entries) != 2 || !n.Entries[0].IsManualCover || !n.Entries[1].IsManualCover {
		t.Fatal("lost manual covers", err)
	}
}

func TestCoverOrientationSamples(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 3, 2))
	copy(src.Pix, "abcdef")
	for i, want := range []string{"abcdef", "cbafed", "fedcba", "defabc", "adbecf", "daebfc", "fcebda", "cfbead"} {
		view := orientedCover{src, i + 1}
		var got []byte
		for y := range view.Bounds().Dy() {
			for x := range view.Bounds().Dx() {
				got = append(got, view.At(x, y).(color.Gray).Y)
			}
		}
		if string(got) != want {
			t.Errorf("orientation %d: %q, want %q", i+1, got, want)
		}
	}
}

func TestCoverOrientationMetadata(t *testing.T) {
	data := []byte("\xff\xd8\xff\xe0\x00\x02\xff\xff\xe1\x00\x22Exif\x00\x00MM\x00*\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x08\x00\x00\x00\x00\x00\x00")
	if jpegOrientation(data) != 8 {
		t.Fatal("big-endian orientation not read")
	}
	for i := range data {
		if jpegOrientation(data[:i]) != 1 {
			t.Fatalf("accepted truncated segment at %d", i)
		}
	}
	for _, index := range []int{9, 10, 21, 25, 30, 34, 36} {
		bad := bytes.Clone(data)
		bad[index] = 0xff
		if jpegOrientation(bad) != 1 {
			t.Errorf("accepted malformed field at %d", index)
		}
	}
}
