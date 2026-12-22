package publications

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/disintegration/imaging"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"narou-viewer/apps/viewer-api-go/internal/fsatomic"
)

const MaxManualCoverBytes = 8 << 20

var ErrManualCoverConflict = errors.New("manual covers would conflict")
var ErrInvalidCover = errors.New("invalid cover image")

// Limit decoded memory before allocating pixels. Re-encoding drops metadata.
func decodeCover(data []byte) (image.Image, error) {
	if len(data) > MaxManualCoverBytes {
		return nil, ErrInvalidCover
	}
	// imaging also registers BMP and TIFF. Keep the upload format allowlist.
	if !bytes.HasPrefix(data, []byte("\xff\xd8")) && !bytes.HasPrefix(data, []byte("\x89PNG")) && !bytes.HasPrefix(data, []byte("GIF")) && !bytes.HasPrefix(data, []byte("RIFF")) {
		return nil, ErrInvalidCover
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 16384 || cfg.Height > 16384 || cfg.Width*cfg.Height > 16_000_000 {
		return nil, ErrInvalidCover
	}
	if format == "jpeg" {
		src, err := imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
		if err != nil {
			return nil, ErrInvalidCover
		}
		return src, nil
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err == nil && format == "gif" && src.Bounds() != image.Rect(0, 0, cfg.Width, cfg.Height) {
		// Decode only the first frame and preserve its offset on the logical screen.
		canvas := image.NewRGBA(image.Rect(0, 0, cfg.Width, cfg.Height))
		draw.Draw(canvas, src.Bounds(), src, src.Bounds().Min, draw.Src)
		return canvas, nil
	}
	if err != nil || src.Bounds().Dx() != cfg.Width || src.Bounds().Dy() != cfg.Height {
		return nil, ErrInvalidCover
	}
	return src, nil
}

func resizeCover(src image.Image, width, height int) ([]byte, error) {
	cfg := src.Bounds().Size()
	scale := min(1.0, float64(width)/float64(cfg.X), float64(height)/float64(cfg.Y))
	dst := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(cfg.X)*scale)), max(1, int(float64(cfg.Y)*scale))))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	var b bytes.Buffer
	if err := jpeg.Encode(&b, dst, &jpeg.Options{Quality: 88}); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func validCoverID(id string) bool {
	if len(id) != 64 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func (r *Repository) coverDir() string {
	return filepath.Join(filepath.Dir(r.path), "publication_covers")
}

func (s *Service) ManualCover(novelID, id string, small bool) ([]byte, error) {
	if !validCoverID(id) {
		return nil, ErrCoverMissing
	}
	r := s.repository
	r.mu.Lock()
	defer r.mu.Unlock()
	doc, err := r.readLocked()
	if err != nil {
		return nil, err
	}
	for _, entry := range findNovel(doc, novelID).Entries {
		if entry.ManualCoverID == id && entry.Status != EntryStatusDisabled {
			root, err := os.OpenRoot(filepath.Dir(r.path))
			if err != nil {
				return nil, err
			}
			defer root.Close()
			name := id + ".jpg"
			if small {
				name = id + ".thumb.jpg"
			}
			return root.ReadFile(filepath.Join("publication_covers", name))
		}
	}
	return nil, ErrCoverMissing
}

func (s *Service) SetManualCover(novelID, entryID string, kind Kind, data []byte, remove bool) (NovelPublications, error) {
	var full, thumb []byte
	if !remove {
		src, err := decodeCover(data)
		if err != nil {
			return NovelPublications{}, err
		}
		full, err = resizeCover(src, 768, 1152)
		if err != nil {
			return NovelPublications{}, err
		}
		thumb, err = resizeCover(src, 192, 288)
		if err != nil {
			return NovelPublications{}, err
		}
	}
	r := s.repository
	r.mu.Lock()
	defer r.mu.Unlock()
	doc, err := r.readLocked()
	if err != nil {
		return NovelPublications{}, err
	}
	n := normalizeNovelPublications(findNovel(doc, novelID), novelID)
	entry, found := findEntry(n.Entries, entryID)
	if entryID == "" && !remove {
		if normalizeKind(kind) == "" {
			return NovelPublications{}, ErrInvalidKind
		}
		entry = Entry{ID: "manual-" + string(kind), Kind: kind, Status: EntryStatusManual, Override: OverrideModeNone}
		seen := map[string]bool{}
		for _, current := range n.Entries {
			seen[current.ID] = true
		}
		if seen[entry.ID] {
			entry.ID = uniqueEntryID(entry.ID, seen)
		}
	} else if !found || entry.Status == EntryStatusDisabled {
		return NovelPublications{}, ErrInvalidEntry
	}
	if remove {
		if entry.ManualCoverID == "" {
			return NovelPublications{}, ErrInvalidEntry
		}
		if entry.ISBN13 == "" && entry.ImageURL == "" {
			return r.deleteEntryLocked(doc, novelID, entry.ID)
		}
		entry.ManualCoverID = ""
	} else {
		entry.ManualCoverID = fmt.Sprintf("%x", sha256.Sum256(append([]byte(novelID+"\x00"+entry.ID+"\x00"), full...)))
		dir := r.coverDir()
		if err := os.MkdirAll(dir, 0700); err != nil {
			return NovelPublications{}, err
		}
		if st, err := os.Lstat(dir); err != nil || !st.IsDir() {
			return NovelPublications{}, errors.New("invalid cover directory")
		}
		if err := fsatomic.WriteFile(filepath.Join(dir, entry.ManualCoverID+".jpg"), full, 0600); err != nil {
			return NovelPublications{}, err
		}
		if err := fsatomic.WriteFile(filepath.Join(dir, entry.ManualCoverID+".thumb.jpg"), thumb, 0600); err != nil {
			return NovelPublications{}, err
		}
	}
	entry.UpdatedAt = s.now().UTC().Format(time.RFC3339)
	return r.putEntryLocked(doc, novelID, entry, "")
}

// Only remove files after a successful atomic YAML commit.
func (r *Repository) removeOldCovers(before, after []Entry) {
	for _, e := range before {
		id := e.ManualCoverID
		if !validCoverID(id) || slices.ContainsFunc(after, func(a Entry) bool { return a.ManualCoverID == id }) {
			continue
		}
		root, err := os.OpenRoot(filepath.Dir(r.path))
		if err != nil {
			return
		}
		_ = root.Remove(filepath.Join("publication_covers", id+".jpg"))
		_ = root.Remove(filepath.Join("publication_covers", id+".thumb.jpg"))
		root.Close()
	}
}

func showManualCover(novelID string, e *Entry) {
	e.ImageURL = "/api/library/novels/" + url.PathEscape(novelID) + "/publications/manual-cover?id=" + e.ManualCoverID
	e.IsManualCover = true
	e.CoverSource = "手動登録"
	e.CoverSourceURL = ""
	e.Warnings = slices.DeleteFunc(slices.Clone(e.Warnings), func(w string) bool {
		return w == "open_library_cover_missing" || w == "open_library_lookup_failed" || w == "google_books_cover_missing" || w == "google_books_api_key_missing" || w == "google_books_lookup_failed"
	})
}

func (e Entry) ListCoverURL() string {
	if validCoverID(e.ManualCoverID) && e.ImageURL != "" {
		return e.ImageURL + "&size=thumbnail"
	}
	return e.ImageURL
}
