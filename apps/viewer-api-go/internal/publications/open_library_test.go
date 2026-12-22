package publications

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type coverTransport func(*http.Request) (*http.Response, error)

func (f coverTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestOpenLibraryCover(t *testing.T) {
	t.Setenv("PUBLICATION_PROVIDER_NDL_ENABLED", "0")
	t.Setenv("PUBLICATION_PROVIDER_OPEN_LIBRARY_ENABLED", "")
	t.Setenv("PUBLICATION_PROVIDER_GOOGLE_BOOKS_ENABLED", "1")
	const isbn = "9784040000008"
	s := NewService(t.TempDir())
	var calls atomic.Int32
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 10, 15)), nil); err != nil {
		t.Fatal(err)
	}
	s.covers.client.Transport = coverTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://covers.openlibrary.org/b/isbn/"+isbn+"-M.jpg?default=false" || r.Header.Get("User-Agent") == "" {
			t.Errorf("bad request %s", r.URL)
		}
		calls.Add(1)
		return &http.Response{StatusCode: 200, Header: http.Header{"Cache-Control": {"public, max-age=300"}}, Body: io.NopCloser(bytes.NewReader(b.Bytes()))}, nil
	})
	ctx := context.Background()
	if _, err := s.RegisteredCover(ctx, "book", isbn); !errors.Is(err, ErrCoverMissing) {
		t.Fatal(err)
	}
	in := EntryInput{Kind: KindNovel, Mode: OverrideModeISBN, ISBN13: isbn}
	n, err := s.CreateEntryWithGoogleBooksAPIKeyResolver(ctx, "book", in, func() (string, error) { t.Fatal("unexpected Google lookup"); return "", nil })
	if err != nil || len(n.Entries) != 1 || n.Entries[0].CoverSource != "Open Library" || n.Entries[0].ImageURL != coverURL(isbn) || calls.Load() != 1 {
		t.Fatalf("%+v %v", n, err)
	}
	got, err := s.Get("book")
	if err != nil || got.Entries[0].ImageURL != "/api/library/novels/book/publications/cover?isbn="+isbn {
		t.Fatalf("%+v %v", got, err)
	}
	cover, err := s.RegisteredCover(ctx, "book", isbn)
	if err != nil || !bytes.Equal(cover.Data, b.Bytes()) || calls.Load() != 1 {
		t.Fatal("cache miss", err)
	}
	s.covers.mu.Lock()
	s.covers.entries[isbn] = Cover{Expires: time.Now().Add(-time.Second)}
	s.covers.mu.Unlock()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := s.RegisteredCover(ctx, "book", isbn); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if calls.Load() != 2 {
		t.Fatal(calls.Load())
	}
	if _, err := s.PutEntry(ctx, "book", n.Entries[0].ID, EntryInput{Mode: OverrideModeDisabled}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RegisteredCover(ctx, "book", isbn); !errors.Is(err, ErrCoverMissing) {
		t.Fatal(err)
	}
	t.Setenv("PUBLICATION_PROVIDER_OPEN_LIBRARY_ENABLED", "0")
	if ForDisplay(n).Entries[0].ImageURL != "" {
		t.Fatal("provider disabled")
	}
}

func TestOpenLibraryFailure(t *testing.T) {
	t.Setenv("PUBLICATION_PROVIDER_NDL_ENABLED", "0")
	t.Setenv("PUBLICATION_PROVIDER_OPEN_LIBRARY_ENABLED", "1")
	t.Setenv("PUBLICATION_PROVIDER_GOOGLE_BOOKS_ENABLED", "")
	for _, status := range []int{404, 200, 503} {
		s := NewService(t.TempDir())
		calls := 0
		s.covers.client.Transport = coverTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("invalid"))}, nil
		})
		in := EntryInput{Kind: KindComic, Mode: OverrideModeISBN, ISBN13: "9784040000008"}
		for range 2 {
			n, err := s.CreateEntry(context.Background(), "book", in)
			want := "open_library_lookup_failed"
			if status == 404 {
				want = "open_library_cover_missing"
			}
			if err != nil || len(n.Entries) != 1 || n.Entries[0].ImageURL != "" || len(n.Entries[0].Warnings) != 1 || n.Entries[0].Warnings[0] != want {
				t.Fatalf("%+v %v", n, err)
			}
		}
		if (status == 404 && calls != 1) || (status != 404 && calls != 2) {
			t.Fatal(calls)
		}
	}
	old := NovelPublications{Entries: []Entry{{ImageURL: "legacy", CoverSource: "Google Books"}}}
	if got := ForDisplay(old).Entries[0]; got.ImageURL != "" || !containsString(got.Warnings, "google_books_cover_disabled") || old.Entries[0].ImageURL != "legacy" {
		t.Fatal("legacy URL leaked or overwritten")
	}
}

func TestCoverExpiryAndRedirects(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	for _, cc := range []string{"", "private, max-age=60", "public, no-store, max-age=60", "public, no-cache, max-age=60", "public, max-age=wrong", "public, max-age=5, max-age=60", "max-age=3600", "public, s-maxage=60, max-age=3600"} {
		if coverExpiry(http.Header{"Cache-Control": {cc}}, now).After(now) {
			t.Error(cc)
		}
	}
	h := http.Header{"Cache-Control": {"public, max-age=60"}, "Date": {now.Add(-20 * time.Second).Format(http.TimeFormat)}, "Age": {"10"}}
	if !coverExpiry(h, now).Equal(now.Add(40 * time.Second)) {
		t.Fatal("date")
	}
	h.Set("Age", "50")
	if !coverExpiry(h, now).Equal(now.Add(10 * time.Second)) {
		t.Fatal("age")
	}
	h.Set("Expires", now.Add(time.Minute).Format(http.TimeFormat))
	if !coverExpiry(h, now).Equal(now.Add(10 * time.Second)) {
		t.Fatal("max-age takes precedence")
	}
	h.Set("Cache-Control", "public")
	if !coverExpiry(h, now).Equal(now.Add(30 * time.Second)) {
		t.Fatal("Expires with Date and Age")
	}
	h.Set("Cache-Control", "public, max-age=0")
	if !coverExpiry(h, now).IsZero() {
		t.Fatal("explicit max-age=0")
	}
	h.Set("Cache-Control", "public")
	h.Set("Age", "invalid")
	if !coverExpiry(h, now).IsZero() {
		t.Fatal("invalid age")
	}
	for raw, allowed := range map[string]bool{"https://ia123.us.archive.org/example": true, "https://covers.openlibrary.org/test": true, "https://archive.org.evil.test/": false, "http://archive.org/": false, "https://user@archive.org/": false, "https://archive.org:8000/": false} {
		u, _ := url.Parse(raw)
		if (checkCoverRedirect(&http.Request{URL: u}, nil) == nil) != allowed {
			t.Error(raw)
		}
	}
}

func TestRefreshPreservesSelectionAndMissing(t *testing.T) {
	t.Setenv("PUBLICATION_PROVIDER_OPEN_LIBRARY_ENABLED", "1")
	s := NewService(t.TempDir())
	const isbn = "9784040000008"
	old := Entry{ID: "orig", Title: "title", ISBN13: isbn, Kind: KindNovel, ImageURL: "legacy", CoverSource: "Google Books", Warnings: []string{"ndl_lookup_failed", "google_books_lookup_failed"}}
	for _, id := range []string{"a", "b", "hidden"} {
		entry := old
		if id == "hidden" {
			entry.Status = EntryStatusDisabled
		}
		if _, err := s.repository.PutEntry(id, entry); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.SetDisplayCover("a", DisplayCoverInput{EntryID: "orig"}); err != nil {
		t.Fatal(err)
	}
	ids, err := s.CoverISBNs()
	if err != nil || len(ids) != 1 || ids[0] != isbn {
		t.Fatal(ids, err)
	}
	if _, err := s.RefreshCover(t.Context(), "unknown"); !errors.Is(err, ErrInvalidEntry) {
		t.Fatal(err)
	}
	hit := Cover{Expires: time.Now().Add(time.Minute)}
	s.covers.entries[isbn] = hit
	if _, err := s.RefreshCover(t.Context(), isbn); !errors.Is(err, ErrCoverMissing) {
		t.Fatal(err)
	}
	got, _ := s.repository.Get("a")
	if got.Entries[0].ImageURL != "legacy" {
		t.Fatal("erased original")
	}
	hit.Data = []byte("cached")
	s.covers.entries[isbn] = hit
	if count, err := s.RefreshCover(t.Context(), isbn); err != nil || count != 2 {
		t.Fatal(count, err)
	}
	got, _ = s.repository.Get("a")
	e := got.Entries[0]
	if got.DisplayCoverEntryID != "orig" || e.Title != "title" || e.ImageURL != coverURL(isbn) || len(e.Warnings) != 1 || e.Warnings[0] != "ndl_lookup_failed" {
		t.Fatal(got)
	}
	got, _ = s.repository.Get("hidden")
	if got.Entries[0].ImageURL != "legacy" {
		t.Fatal("changed disabled")
	}
}
