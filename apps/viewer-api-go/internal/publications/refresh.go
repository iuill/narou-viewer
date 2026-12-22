package publications

import (
	"context"
	"slices"
	"strings"
	"time"
)

func setOpenLibraryCover(e *Entry) {
	e.ImageURL = coverURL(e.ISBN13)
	e.CoverSource = openLibrary
	e.CoverSourceURL = "https://openlibrary.org/isbn/" + e.ISBN13
	e.ProviderID = appendProviderID(e.ProviderID, "open_library")
	e.Warnings = slices.DeleteFunc(e.Warnings, func(w string) bool {
		return strings.HasPrefix(w, "open_library_") || strings.HasPrefix(w, "google_books_")
	})
}

func eligibleCover(e Entry) bool {
	return e.ManualCoverID == "" && e.Status != EntryStatusDisabled && e.ISBN13 != "" && NormalizeISBN13(e.ISBN13) == e.ISBN13
}

func (s *Service) CoverISBNs() ([]string, error) {
	r := s.repository
	r.mu.Lock()
	defer r.mu.Unlock()
	doc, err := r.readLocked()
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	ids := []string{}
	for _, n := range doc.Novels {
		for _, e := range n.Entries {
			if eligibleCover(e) && !seen[e.ISBN13] {
				ids = append(ids, e.ISBN13)
				seen[e.ISBN13] = true
			}
		}
	}
	return ids, nil
}

// Re-read after the network request so concurrent edits and deletions survive.
func (s *Service) RefreshCover(ctx context.Context, isbn string) (int, error) {
	if !OpenLibraryEnabled() {
		return 0, ErrInvalidEntry
	}
	ids, err := s.CoverISBNs()
	if err != nil {
		return 0, err
	}
	if !slices.Contains(ids, isbn) {
		return 0, ErrInvalidEntry
	}
	if _, err := s.covers.get(ctx, isbn); err != nil {
		return 0, err
	}
	r := s.repository
	r.mu.Lock()
	defer r.mu.Unlock()
	doc, err := r.readLocked()
	if err != nil {
		return 0, err
	}
	count := 0
	now := s.now().UTC().Format(time.RFC3339)
	for _, n := range doc.Novels {
		for i := range n.Entries {
			e := &n.Entries[i]
			if e.ISBN13 == isbn && eligibleCover(*e) {
				setOpenLibraryCover(e)
				e.CheckedAt = now
				e.UpdatedAt = now
				count++
			}
		}
	}
	if count == 0 {
		return 0, ErrInvalidEntry
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	return count, r.writeLocked(doc)
}
