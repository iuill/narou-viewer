package library

import (
	"context"
	"errors"
	"strings"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/fetcher"
	"narou-viewer/apps/viewer-api-go/internal/fetchertest"
)

func TestLibraryHelpersNormalizeAndRender(t *testing.T) {
	if id := NovelID(Work{ID: 42}); id == "" {
		t.Fatal("NovelID without source URL should use fallback id")
	}
	if got := normalizeTocURL("https://ncode.syosetu.com/n1234"); got != "https://ncode.syosetu.com/n1234/" {
		t.Fatalf("unexpected syosetu toc URL: %q", got)
	}
	if got := normalizeTocURL("https://kakuyomu.jp/works/123/"); got != "https://kakuyomu.jp/works/123/" {
		t.Fatalf("unexpected kakuyomu toc URL: %q", got)
	}
	if got := NovelID(Work{ID: 1, Site: "KAKUYOMU", SiteWorkID: "123"}); got != NovelID(Work{ID: 2, Site: "kakuyomu", SiteWorkID: "123"}) {
		t.Fatalf("novel ID should be stable across fetcher work IDs and site case: %q", got)
	}
	if got := normalizeExternalURL("://bad"); got != "://bad" {
		t.Fatalf("parse-error URL should remain unchanged, got %q", got)
	}
	if got := normalizeAssetPath("/assets/episodes/1/pic.png"); got != "assets/episodes/1/pic.png" {
		t.Fatalf("unexpected asset path: %q", got)
	}
	if got := normalizeAssetPath("../secret"); got != "" {
		t.Fatalf("unsafe asset path should be blank, got %q", got)
	}
	if got := derefString(nil); got != "" {
		t.Fatalf("nil string pointer should deref to blank, got %q", got)
	}
	value := "x"
	if got := derefString(&value); got != "x" {
		t.Fatalf("unexpected deref value: %q", got)
	}
	if got := firstNonEmpty("", " ", "value"); got != "value" {
		t.Fatalf("unexpected firstNonEmpty: %q", got)
	}
	if got := firstNonEmpty("", " "); got != "" {
		t.Fatalf("all blank firstNonEmpty should be blank, got %q", got)
	}

	image := renderImage(BodyBlock{Src: "pic.png", Alt: "alt", Width: 10, Height: 20})
	if !strings.Contains(image, `src="pic.png"`) || !strings.Contains(image, `width="10"`) {
		t.Fatalf("unexpected rendered image: %s", image)
	}
	if got := renderImage(BodyBlock{}); got != "" {
		t.Fatalf("image without src should be blank, got %q", got)
	}
	rewritten := rewriteAssetRefs(`<img src="assets/episodes/1/pic.png">`, "novel")
	if !strings.Contains(rewritten, "/api/library/novels/novel/assets/assets/episodes/1/pic.png") {
		t.Fatalf("asset refs were not rewritten: %s", rewritten)
	}
	if got := rewriteAssetRefs(`<p>no image</p>`, "novel"); got != `<p>no image</p>` {
		t.Fatalf("non-image HTML should remain unchanged, got %q", got)
	}
	if got := rewriteAssetURL("https://example.test/pic.png", "novel"); got != "https://example.test/pic.png" {
		t.Fatalf("external asset URL should remain unchanged, got %q", got)
	}
	if got := rewriteAssetURL("../secret", "novel"); got != "../secret" {
		t.Fatalf("unsafe relative asset URL should remain unchanged, got %q", got)
	}
}

func TestServiceReturnsNilForMissingAndInvalidEpisodeDocuments(t *testing.T) {
	rootDir, reader := setupLibraryFixture(t)
	service := NewServiceWithFetcher(rootDir, reader)
	novelID := NovelID(Work{ID: 1, Site: "syosetu", SiteWorkID: "n1234ab"})
	if toc, err := service.GetToc(context.Background(), "missing"); err != nil || toc != nil {
		t.Fatalf("missing toc should be nil without error, toc=%+v err=%v", toc, err)
	}
	if episode, err := service.GetEpisode(context.Background(), "missing", "1"); err != nil || episode != nil {
		t.Fatalf("missing novel episode should be nil without error, episode=%+v err=%v", episode, err)
	}
	if episode, err := service.GetEpisode(context.Background(), novelID, "missing"); err != nil || episode != nil {
		t.Fatalf("missing episode should be nil without error, episode=%+v err=%v", episode, err)
	}

	payload := reader.Payloads["1:1"]
	delete(reader.Payloads, "1:1")
	if body, err := service.GetEpisode(t.Context(), novelID, "1"); err != nil || body != nil {
		t.Fatalf("missing body: %+v, %v", body, err)
	}
	payload.Canonical = []byte("{")
	reader.Payloads["1:1"] = payload
	if _, err := service.GetEpisode(context.Background(), novelID, "1"); err == nil {
		t.Fatal("bad episode json should return error")
	}
}

func TestLibraryServiceWithEmptyFetcher(t *testing.T) {
	service := NewServiceWithFetcher(t.TempDir(), fetchertest.Library{})
	if status := service.RuntimeStatus(t.Context()); status.Status != RuntimeStatusWarn {
		t.Fatalf("empty library should warn: %+v", status)
	}
	if list, err := service.ListNovels(context.Background()); err != nil || len(list.Novels) != 0 {
		t.Fatalf("empty library ListNovels should be empty, list=%+v err=%v", list, err)
	}
	if toc, err := service.GetToc(context.Background(), "missing"); err != nil || toc != nil {
		t.Fatalf("empty library GetToc should return nil, toc=%+v err=%v", toc, err)
	}
	if episode, err := service.GetEpisode(context.Background(), "missing", "1"); err != nil || episode != nil {
		t.Fatalf("empty library GetEpisode should return nil, episode=%+v err=%v", episode, err)
	}
	if asset, err := service.GetAsset(context.Background(), "missing", "assets/pic.png"); err != nil || asset != nil {
		t.Fatalf("empty library GetAsset should return nil, asset=%+v err=%v", asset, err)
	}
	if _, found, err := service.FindEpisode(1, "1"); err != nil || found {
		t.Fatalf("empty library FindEpisode should not find anything, found=%v err=%v", found, err)
	}
	if episodes, err := service.listEpisodes(t.Context(), 1); err != nil || len(episodes) != 0 {
		t.Fatalf("empty library ListEpisodes should be empty, episodes=%+v err=%v", episodes, err)
	}
}

func TestLibraryServiceErrorAndAssetBranches(t *testing.T) {
	rootDir, reader := setupLibraryFixture(t)
	service := NewServiceWithFetcher(rootDir, reader)
	novelID := NovelID(Work{ID: 1, Site: "syosetu", SiteWorkID: "n1234ab"})
	if asset, err := service.GetAsset(context.Background(), novelID, "not-assets/pic.jpg"); err != nil || asset != nil {
		t.Fatalf("non asset path should return nil, asset=%+v err=%v", asset, err)
	}
	if asset, err := service.GetAsset(context.Background(), novelID, "assets/episodes/1"); err != nil || asset != nil {
		t.Fatalf("asset directory should return nil, asset=%+v err=%v", asset, err)
	}
	unavailable := errors.New("sidecar unavailable")
	badService := NewServiceWithFetcher(rootDir, fetchertest.Library{ListWorksErr: unavailable})
	if _, err := badService.ListWorksContext(t.Context()); !errors.Is(err, unavailable) {
		t.Fatalf("ListWorksContext error: %v", err)
	}
	if status := badService.RuntimeStatus(t.Context()); status.Status != RuntimeStatusError {
		t.Fatalf("unavailable library should report error: %+v", status)
	}
}

func TestListNovelsSortsAndUsesSummaryFallbacks(t *testing.T) {
	rootDir, reader := setupLibraryFixture(t)
	reader.Works = append(reader.Works, fetcher.LibraryWork{ID: 2, Site: "kakuyomu", SiteWorkID: "k1", FetchedAt: "2026-06-03T12:00:00Z"})
	service := NewServiceWithFetcher(rootDir, reader)
	list, err := service.ListNovels(context.Background())
	if err != nil {
		t.Fatalf("ListNovels returned error: %v", err)
	}
	if len(list.Novels) != 2 {
		t.Fatalf("expected two novels, got %+v", list)
	}
	if list.Novels[0].FetcherWorkID != "2" || list.Novels[0].Title != "Work 2" || list.Novels[0].SiteName != "novel-fetcher" {
		t.Fatalf("fallback summary was not used for newest work: %+v", list.Novels[0])
	}
}

func TestServiceWithoutReaderReturnsEmptyLibrary(t *testing.T) {
	for _, service := range []*Service{nil, {}} {
		if works, err := service.ListWorksContext(t.Context()); err != nil || len(works) != 0 {
			t.Fatalf("works: %+v, %v", works, err)
		}
		if episodes, err := service.ListEpisodeIndices(t.Context(), 1); err != nil || len(episodes) != 0 {
			t.Fatalf("episodes: %+v, %v", episodes, err)
		}
		if tocs, err := service.GetTocsByFetcherWorkIDs(t.Context(), []string{"1"}); err != nil || len(tocs) != 0 {
			t.Fatalf("TOCs: %+v, %v", tocs, err)
		}
	}
}
