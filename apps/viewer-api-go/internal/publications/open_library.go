package publications

import (
	"bytes"
	"context"
	"errors"
	"image/jpeg"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const openLibrary = "Open Library"
const maxCoverBytes = 256 << 10

func OpenLibraryEnabled() bool {
	value := strings.TrimSpace(os.Getenv("PUBLICATION_PROVIDER_OPEN_LIBRARY_ENABLED"))
	return value != "0" && !strings.EqualFold(value, "false")
}

func coverURL(isbn string) string {
	return "https://covers.openlibrary.org/b/isbn/" + isbn + "-M.jpg?default=false"
}

// ForDisplay never changes persisted provider URLs or the selected entry.
func ForDisplay(n NovelPublications) NovelPublications {
	n.Entries = append([]Entry{}, n.Entries...)
	for i := range n.Entries {
		e := &n.Entries[i]
		if validCoverID(e.ManualCoverID) {
			showManualCover(n.NovelID, e)
			continue
		}
		switch e.CoverSource {
		case "Google Books":
			if !GoogleBooksEnabled() && e.ImageURL != "" {
				e.Warnings = append(slices.Clone(e.Warnings), "google_books_cover_disabled")
				e.ImageURL = ""
			}
		case openLibrary:
			e.ImageURL = ""
			if OpenLibraryEnabled() && eligibleCover(*e) {
				e.ImageURL = "/api/library/novels/" + url.PathEscape(n.NovelID) + "/publications/cover?isbn=" + e.ISBN13
			}
		}
	}
	n.DisplayCoverEntryID = normalizeDisplayCoverEntryID(n.DisplayCoverEntryID, n.Entries)
	return n
}

var ErrCoverMissing = errors.New("cover missing")
var errCoverFetch = errors.New("cover unavailable")

type Cover struct {
	Data    []byte
	Expires time.Time
}

func (s *Service) RegisteredCover(ctx context.Context, novelID, isbn string) (Cover, error) {
	if !OpenLibraryEnabled() || isbn == "" || NormalizeISBN13(isbn) != isbn {
		return Cover{}, ErrCoverMissing
	}
	n, err := s.repository.Get(novelID)
	if err != nil {
		return Cover{}, err
	}
	for _, e := range n.Entries {
		if e.ISBN13 == isbn && eligibleCover(e) && e.CoverSource == openLibrary && e.ImageURL == coverURL(isbn) {
			return s.covers.get(ctx, isbn)
		}
	}
	return Cover{}, ErrCoverMissing
}

type coverCache struct {
	client   *http.Client
	mu       sync.Mutex
	entries  map[string]Cover
	pending  map[string]chan struct{}
	requests []time.Time
}

func newCoverCache() *coverCache {
	return &coverCache{
		client:  &http.Client{Timeout: 8 * time.Second, CheckRedirect: checkCoverRedirect},
		entries: make(map[string]Cover), pending: make(map[string]chan struct{}),
	}
}

func checkCoverRedirect(req *http.Request, via []*http.Request) error {
	u := req.URL
	if len(via) > 4 || u.Scheme != "https" || u.User != nil || u.Port() != "" || !(u.Host == "covers.openlibrary.org" || u.Host == "archive.org" || strings.HasSuffix(u.Host, ".archive.org")) {
		return http.ErrUseLastResponse
	}
	return nil
}

func (c *coverCache) get(ctx context.Context, isbn string) (Cover, error) {
	for {
		c.mu.Lock()
		now := time.Now()
		if hit, ok := c.entries[isbn]; ok && hit.Expires.After(now) {
			c.mu.Unlock()
			if hit.Data == nil {
				return Cover{}, ErrCoverMissing
			}
			return hit, nil
		}
		if done := c.pending[isbn]; done != nil {
			c.mu.Unlock()
			select {
			case <-ctx.Done():
				return Cover{}, ctx.Err()
			case <-done:
				continue
			}
		}
		// Leave headroom under the Covers API's per-IP ISBN quota.
		for len(c.requests) > 0 && now.Sub(c.requests[0]) >= 5*time.Minute {
			c.requests = c.requests[1:]
		}
		if len(c.requests) >= 90 {
			c.mu.Unlock()
			return Cover{}, errCoverFetch
		}
		c.requests = append(c.requests, now)
		done := make(chan struct{})
		c.pending[isbn] = done
		c.mu.Unlock()

		cover, err := c.fetch(ctx, isbn)
		c.mu.Lock()
		if cover.Expires.After(time.Now()) && len(c.entries) < 128 {
			c.entries[isbn] = cover
			expires := cover.Expires
			time.AfterFunc(time.Until(expires), func() {
				c.mu.Lock()
				defer c.mu.Unlock()
				if c.entries[isbn].Expires == expires {
					delete(c.entries, isbn)
				}
			})
		}
		delete(c.pending, isbn)
		close(done)
		c.mu.Unlock()
		return cover, err
	}
}

func (c *coverCache) fetch(ctx context.Context, isbn string) (Cover, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, coverURL(isbn), nil)
	if err != nil {
		return Cover{}, err
	}
	req.Header.Set("User-Agent", "narou-viewer (https://github.com/iuill/narou-viewer)")
	start := time.Now()
	res, err := c.client.Do(req)
	if err != nil {
		return Cover{}, err
	}
	defer res.Body.Close()
	expires := coverExpiry(res.Header, start)
	if res.StatusCode == http.StatusNotFound {
		limit := start.Add(10 * time.Minute)
		// Missing ISBNs commonly have no freshness headers. Never override explicit restrictions.
		if len(res.Header.Values("Cache-Control")) == 0 && len(res.Header.Values("Expires")) == 0 && res.Header.Get("Vary") == "" && res.Header.Get("Age") == "" {
			expires = limit
		}
		return Cover{Expires: minExpiry(expires, limit)}, ErrCoverMissing
	}
	if res.StatusCode != http.StatusOK || res.ContentLength > maxCoverBytes {
		return Cover{}, errCoverFetch
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxCoverBytes+1))
	if err != nil || len(data) > maxCoverBytes {
		return Cover{}, errCoverFetch
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 2 || cfg.Height < 2 || cfg.Width > 1024 || cfg.Height > 1024 {
		return Cover{}, errCoverFetch
	}
	if _, err := jpeg.Decode(bytes.NewReader(data)); err != nil {
		return Cover{}, errCoverFetch
	}
	return Cover{Data: data, Expires: expires}, nil
}

func minExpiry(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// Only retain explicitly public responses with a known lifetime.
func coverExpiry(h http.Header, start time.Time) time.Time {
	var public bool
	seconds := int64(-1)
	for _, part := range strings.Split(strings.ToLower(strings.Join(h.Values("Cache-Control"), ",")), ",") {
		key, value, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch strings.TrimSpace(key) {
		case "no-store", "no-cache", "private", "s-maxage":
			return time.Time{}
		case "public":
			public = true
		case "max-age":
			n, err := strconv.ParseUint(strings.TrimSpace(value), 10, 32)
			if err != nil || seconds != -1 {
				return time.Time{}
			}
			seconds = int64(n)
		}
	}
	if !public || seconds == 0 || h.Get("Vary") == "*" {
		return time.Time{}
	}
	age := uint64(0)
	if raw := h.Get("Age"); raw != "" {
		var err error
		age, err = strconv.ParseUint(raw, 10, 32)
		if err != nil {
			return time.Time{}
		}
	}
	ttl := time.Duration(seconds) * time.Second
	date := start
	if d := h.Get("Date"); d != "" {
		var err error
		date, err = http.ParseTime(d)
		if err != nil {
			return time.Time{}
		}
	}
	if seconds < 0 {
		until, err := http.ParseTime(h.Get("Expires"))
		if err != nil {
			return time.Time{}
		}
		ttl = until.Sub(date)
		if ttl <= 0 {
			return time.Time{}
		}
	}
	expires := minExpiry(start.Add(ttl-time.Duration(age)*time.Second), date.Add(ttl))
	return minExpiry(expires, start.Add(3*time.Hour))
}
