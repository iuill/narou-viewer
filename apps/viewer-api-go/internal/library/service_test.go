package library

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/fetcher"
	"narou-viewer/apps/viewer-api-go/internal/fetchertest"
)

func TestServiceReadsNovelFetcherLibrary(t *testing.T) {
	rootDir, reader := setupLibraryFixture(t)
	service := NewServiceWithFetcher(rootDir, reader)
	ctx := context.Background()
	novelID := NovelID(Work{ID: 1, Site: "syosetu", SiteWorkID: "n1234ab"})

	list, err := service.ListNovels(ctx)
	if err != nil {
		t.Fatalf("ListNovels() error = %v", err)
	}
	if len(list.Novels) != 1 {
		t.Fatalf("ListNovels() returned %d novels, want 1", len(list.Novels))
	}
	novel := list.Novels[0]
	if novel.NovelID != novelID {
		t.Fatalf("NovelID = %q, want %q", novel.NovelID, novelID)
	}
	if work, ok, err := service.FindWork(novelID); err != nil || !ok || work.ID != 1 {
		t.Fatalf("FindWork should resolve canonical site novel ID: work=%+v ok=%v err=%v", work, ok, err)
	}
	legacyURLNovelID := encodeNovelID("url:https://ncode.syosetu.com/n1234ab/")
	if work, ok, err := service.FindWork(legacyURLNovelID); err != nil || ok || work.ID != 0 {
		t.Fatalf("FindWork should not accept pre-release URL-based novel IDs: work=%+v ok=%v err=%v", work, ok, err)
	}
	fetcherFallbackNovelID := encodeNovelID("novel-fetcher:1")
	if work, ok, err := service.FindWork(fetcherFallbackNovelID); err != nil || !ok || work.ID != 1 {
		t.Fatalf("FindWork should resolve fallback fetcher novel IDs: work=%+v ok=%v err=%v", work, ok, err)
	}
	if exists, err := service.NovelExists(novelID); err != nil || !exists {
		t.Fatalf("NovelExists should resolve canonical site novel ID: exists=%v err=%v", exists, err)
	}
	if exists, err := service.NovelExists(fetcherFallbackNovelID); err != nil || !exists {
		t.Fatalf("NovelExists should resolve fallback fetcher novel ID: exists=%v err=%v", exists, err)
	}
	for _, malformedNovelID := range []string{"not-base64", encodeNovelID("site:syosetu"), encodeNovelID("novel-fetcher:not-number")} {
		if work, ok, err := service.FindWork(malformedNovelID); err != nil || ok || work.ID != 0 {
			t.Fatalf("FindWork should reject malformed novel ID %q: work=%+v ok=%v err=%v", malformedNovelID, work, ok, err)
		}
		if exists, err := service.NovelExists(malformedNovelID); err != nil || exists {
			t.Fatalf("NovelExists should reject malformed novel ID %q: exists=%v err=%v", malformedNovelID, exists, err)
		}
	}
	if novel.Title != "API テスト作品" || novel.Author != "テスト作者" || novel.SiteName != "小説家になろう" {
		t.Fatalf("unexpected novel summary: %+v", novel)
	}
	if novel.TotalEpisodes != 2 || novel.SavedEpisodes != 1 {
		t.Fatalf("episode counts = total %d saved %d, want total 2 saved 1", novel.TotalEpisodes, novel.SavedEpisodes)
	}
	if novel.TocURL == nil || *novel.TocURL != "https://ncode.syosetu.com/n1234ab/" {
		t.Fatalf("TocURL = %v, want normalized source URL", novel.TocURL)
	}

	toc, err := service.GetToc(ctx, novelID)
	if err != nil {
		t.Fatalf("GetToc() error = %v", err)
	}
	if toc == nil {
		t.Fatal("GetToc() returned nil")
	}
	if toc.Story != "あらすじ" || len(toc.Episodes) != 2 {
		t.Fatalf("unexpected toc: %+v", toc)
	}
	if toc.Episodes[0].EpisodeIndex != "1" || toc.Episodes[0].BodyStatus != "complete" {
		t.Fatalf("first toc episode = %+v", toc.Episodes[0])
	}
	if toc.Episodes[0].UpdatedAt == nil || *toc.Episodes[0].UpdatedAt != "2026-06-01T00:00:00Z" {
		t.Fatalf("first toc episode UpdatedAt = %v, want published_at fallback", toc.Episodes[0].UpdatedAt)
	}
	if toc.Episodes[1].EpisodeIndex != "2" || toc.Episodes[1].BodyStatus != "pending" {
		t.Fatalf("second toc episode = %+v", toc.Episodes[1])
	}

	episode, err := service.GetEpisode(ctx, novelID, "1")
	if err != nil {
		t.Fatalf("GetEpisode() error = %v", err)
	}
	if episode == nil {
		t.Fatal("GetEpisode() returned nil")
	}
	if episode.NovelID != novelID || episode.EpisodeIndex != "1" || episode.Title != "本文タイトル" {
		t.Fatalf("unexpected episode identity: %+v", episode)
	}
	if episode.Chapter == nil || *episode.Chapter != "第一章" {
		t.Fatalf("Chapter = %v, want 第一章", episode.Chapter)
	}
	if episode.Subchapter == nil || *episode.Subchapter != "幕間" {
		t.Fatalf("Subchapter = %v, want 幕間", episode.Subchapter)
	}
	if episode.SourceURL == nil || *episode.SourceURL != "https://ncode.syosetu.com/n1234ab/1/" {
		t.Fatalf("SourceURL = %v, want episode source URL", episode.SourceURL)
	}
	if episode.PlainTextLength != len([]rune("前書きです\n本文です\n子テキスト\nHTML本文\n続き")) {
		t.Fatalf("PlainTextLength = %d", episode.PlainTextLength)
	}
	if !strings.Contains(episode.HTML, `<h1 class="reader-title">本文タイトル</h1>`) {
		t.Fatalf("episode HTML does not contain title: %s", episode.HTML)
	}
	if strings.Count(episode.HTML, "本文タイトル") != 1 || strings.Count(episode.HTML, "第一章") != 1 {
		t.Fatalf("episode HTML should not duplicate canonical meta/title blocks: %s", episode.HTML)
	}
	if !strings.Contains(episode.HTML, "reader-section-introduction") || !strings.Contains(episode.HTML, "reader-section-postscript") {
		t.Fatalf("episode HTML should preserve canonical content sections: %s", episode.HTML)
	}
	if !strings.Contains(episode.HTML, "/api/library/novels/"+novelID+"/assets/assets/episodes/1/pic.jpg") {
		t.Fatalf("episode HTML did not rewrite asset reference: %s", episode.HTML)
	}
	blocks := episode.ReaderDocument.Blocks
	if len(blocks) != 10 {
		t.Fatalf("unexpected reader document block count %d: %+v", len(blocks), episode.ReaderDocument)
	}
	if blocks[3].Type != "paragraph" || blocks[3].Section != "introduction" ||
		len(blocks[3].Inlines) != 1 || blocks[3].Inlines[0].Text != "前書きです" {
		t.Fatalf("unexpected introduction block: %+v", blocks[3])
	}
	if blocks[4].Type != "html" || blocks[4].Section != "body" ||
		!strings.Contains(blocks[4].HTML, "reader-section-separator") {
		t.Fatalf("expected section separator before body: %+v", blocks[4])
	}
	if blocks[5].Type != "paragraph" || blocks[5].Section != "body" || blocks[5].Inlines[0].Text != "本文です" {
		t.Fatalf("unexpected first body paragraph: %+v", blocks[5])
	}
	if blocks[6].Type != "paragraph" || blocks[6].Inlines[0].Text != "子テキスト" {
		t.Fatalf("unexpected second body paragraph: %+v", blocks[6])
	}
	if blocks[7].Type != "paragraph" || len(blocks[7].Inlines) != 3 ||
		blocks[7].Inlines[0].Text != "HTML本文" || blocks[7].Inlines[1].Type != "lineBreak" || blocks[7].Inlines[2].Text != "続き" {
		t.Fatalf("unexpected third body paragraph: %+v", blocks[7])
	}
	if blocks[8].Type != "html" || blocks[8].Section != "postscript" ||
		!strings.Contains(blocks[8].HTML, "reader-section-separator") {
		t.Fatalf("expected section separator before postscript: %+v", blocks[8])
	}
	if blocks[9].Type != "image" || blocks[9].Section != "postscript" ||
		!strings.Contains(blocks[9].Src, "/assets/assets/episodes/1/pic.jpg") {
		t.Fatalf("unexpected postscript image block: %+v", blocks[9])
	}
	if episode.ContentEtag != "sha256:episode-1" {
		t.Fatalf("ContentEtag = %q, want fetcher content hash", episode.ContentEtag)
	}

	missingEpisode, err := service.GetEpisode(ctx, novelID, "2")
	if err != nil {
		t.Fatalf("GetEpisode(pending) error = %v", err)
	}
	if missingEpisode != nil {
		t.Fatalf("GetEpisode(pending) = %+v, want nil", missingEpisode)
	}

	asset, err := service.GetAsset(ctx, novelID, "assets/episodes/1/pic.jpg")
	if err != nil {
		t.Fatalf("GetAsset() error = %v", err)
	}
	if asset == nil {
		t.Fatal("GetAsset() returned nil")
	}
	if asset.FilePath != filepath.Join(rootDir, "works/syosetu/n1234ab/assets/episodes/1/pic.jpg") {
		t.Fatalf("asset FilePath = %q", asset.FilePath)
	}
	if asset.MediaType != "image/jpeg" {
		t.Fatalf("asset MediaType = %q, want image/jpeg", asset.MediaType)
	}
	blockedAsset, err := service.GetAsset(ctx, novelID, "../library.sqlite")
	if err != nil {
		t.Fatalf("GetAsset(blocked) error = %v", err)
	}
	if blockedAsset != nil {
		t.Fatalf("GetAsset(blocked) = %+v, want nil", blockedAsset)
	}
	outsideAsset := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outsideAsset, []byte("secret"), 0o644); err != nil {
		t.Fatalf("write outside asset: %v", err)
	}
	symlinkAssetPath := filepath.Join(rootDir, "works/syosetu/n1234ab/assets/episodes/1/escape.txt")
	if err := os.Symlink(outsideAsset, symlinkAssetPath); err != nil {
		t.Skipf("symlink is not available: %v", err)
	}
	escapedAsset, err := service.GetAsset(ctx, novelID, "assets/episodes/1/escape.txt")
	if err != nil {
		t.Fatalf("GetAsset(symlink escape) error = %v", err)
	}
	if escapedAsset != nil {
		t.Fatalf("GetAsset(symlink escape) = %+v, want nil", escapedAsset)
	}
	status := service.RuntimeStatus(ctx)
	if status.Status != RuntimeStatusOK {
		t.Fatalf("RuntimeStatus.Status = %q, want ok: %+v", status.Status, status)
	}
	if len(status.Services) != 2 {
		t.Fatalf("RuntimeStatus.Services length = %d, want 2", len(status.Services))
	}
	if status.Services[1].ID != "library" || status.Services[1].Status != RuntimeStatusOK || status.Services[1].Summary != "1 作品" {
		t.Fatalf("library runtime status = %+v", status.Services[1])
	}
}

func TestServiceRejectsSymlinkEscapedWorkDirectoryAssets(t *testing.T) {
	rootDir, reader := setupLibraryFixture(t)
	outsideWorkRoot := filepath.Join(t.TempDir(), "outside-work")
	outsideWorkAssetDir := filepath.Join(outsideWorkRoot, "assets/episodes/1")
	if err := os.MkdirAll(outsideWorkAssetDir, 0o755); err != nil {
		t.Fatalf("mkdir outside work asset dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(outsideWorkAssetDir, "pic.jpg"), []byte("outside"), 0o644); err != nil {
		t.Fatalf("write outside work asset: %v", err)
	}
	workDirSymlink := filepath.Join(rootDir, "works/escaped-work")
	if err := os.Symlink(outsideWorkRoot, workDirSymlink); err != nil {
		t.Skipf("symlink is not available: %v", err)
	}
	reader.Works[0].Directory = "works/escaped-work"
	service := NewServiceWithFetcher(rootDir, reader)
	novelID := NovelID(Work{ID: 1, Site: "syosetu", SiteWorkID: "n1234ab"})
	escapedWorkAsset, err := service.GetAsset(context.Background(), novelID, "assets/episodes/1/pic.jpg")
	if err != nil {
		t.Fatalf("GetAsset(work dir symlink escape) error = %v", err)
	}
	if escapedWorkAsset != nil {
		t.Fatalf("GetAsset(work dir symlink escape) = %+v, want nil", escapedWorkAsset)
	}
}

func setupLibraryFixture(t *testing.T) (string, fetchertest.Library) {
	t.Helper()

	rootDir := t.TempDir()
	assetDir := filepath.Join(rootDir, "works/syosetu/n1234ab/assets/episodes/1")
	if err := os.MkdirAll(assetDir, 0o755); err != nil {
		t.Fatalf("MkdirAll(assetDir) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(assetDir, "pic.jpg"), []byte("jpg"), 0o644); err != nil {
		t.Fatalf("WriteFile(asset) error = %v", err)
	}

	canonical := CanonicalEpisode{
		SchemaVersion: 1,
		EpisodeID:     "1",
		SiteEpisodeID: "1",
		SourceURL:     "https://ncode.syosetu.com/n1234ab/1/",
		SortOrder:     1,
		DisplayIndex:  "1",
		Title:         "本文タイトル",
		Chapter:       "第一章",
		Subchapter:    "幕間",
		PublishedAt:   "2026-06-01T00:00:00Z",
		UpdatedAt:     "2026-06-02T00:00:00Z",
		FetchedAt:     time.Date(2026, 6, 2, 1, 0, 0, 0, time.UTC),
		Blocks: []BodyBlock{
			{Type: "meta", Text: "第一章"},
			{Type: "title", Text: "本文タイトル"},
			{Type: "paragraph", Section: "introduction", Text: "前書きです"},
			{Type: "paragraph", Section: "body", Text: "本文です"},
			{Type: "paragraph", Section: "body", Children: []BodyInline{{Type: "text", Text: "子テキスト"}}},
			{Type: "html", Section: "body", HTML: "<p>HTML本文<br>続き</p>"},
			{Type: "image", Section: "postscript", Src: "assets/episodes/1/pic.jpg", Alt: "挿絵", Width: 320, Height: 240},
		},
	}
	bytes, err := json.Marshal(canonical)
	if err != nil {
		t.Fatalf("json.Marshal(canonical) error = %v", err)
	}
	work := fetcher.LibraryWork{
		ID: 1, Site: "syosetu", SiteName: "小説家になろう", SiteWorkID: "n1234ab", SourceURL: "https://ncode.syosetu.com/n1234ab/",
		Title: "API テスト作品", Author: "テスト作者", Story: "あらすじ", Directory: "works/syosetu/n1234ab", FetchedAt: "2026-06-01T12:00:00Z",
		EpisodeLen: 2, SavedEpisodeLen: 1, ExpectedEpisodeLen: 2, FetchStatus: "complete",
	}
	first := fetcher.LibraryEpisode{EpisodeID: "1", SiteEpisodeID: "1", DisplayIndex: "1", SourceURL: canonical.SourceURL,
		Title: "目次タイトル", Chapter: "目次章", PublishedAt: canonical.PublishedAt, ContentHash: "sha256:episode-1", FetchedAt: "2026-06-02T01:00:00Z", BodyStatus: "complete"}
	second := fetcher.LibraryEpisode{EpisodeID: "2", SiteEpisodeID: "2", DisplayIndex: "2", Title: "未保存話", BodyStatus: "pending", PublishedAt: "2026-06-03T00:00:00Z"}
	return rootDir, fetchertest.Library{Works: []fetcher.LibraryWork{work}, Episodes: map[int][]fetcher.LibraryEpisode{1: {first, second}},
		Payloads: map[string]fetcher.LibraryEpisodeResponse{"1:1": {Work: work, Episode: first, Canonical: bytes}}}
}

func TestGetEpisodeUsesCanonicalBytesWhenContentHashIsMissing(t *testing.T) {
	root, reader := setupLibraryFixture(t)
	reader.Episodes[1][0].ContentHash = ""
	service := NewServiceWithFetcher(root, reader)
	id := NovelID(Work{ID: 1})
	episode, err := service.GetEpisode(t.Context(), id, "1")
	if err != nil || episode == nil {
		t.Fatalf("GetEpisode: %+v, %v", episode, err)
	}
	want := fmt.Sprintf("%x", sha256.Sum256(reader.Payloads["1:1"].Canonical))
	if episode.ContentEtag != want {
		t.Fatalf("ContentEtag = %q, want %q", episode.ContentEtag, want)
	}
}
