package sites

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"narou-viewer/services/novel-fetcher/internal/fetcher"
	"narou-viewer/services/novel-fetcher/internal/model"
)

func TestKakuyomuReferencesOnlyTakesRecentSupportedLinks(t *testing.T) {
	episode := model.CanonicalEpisode{Blocks: []model.BodyBlock{
		{Type: "html", Section: "introduction", HTML: `<p><a href="/users/synthetic/news/1">preface</a></p>`},
		{Type: "html", Section: "body", HTML: `<p><a href="/users/synthetic/news/2">early</a></p>` +
			strings.Repeat("<p>本文</p>", 21) + `
			<p><a href="https://example.test/retail">宣伝</a></p>
			<p><a href="https://kakuyomu.jp.example.test/users/synthetic/news/3">別サイト</a></p>
			<p><a href="https://kakuyomu.jp/users/synthetic/news/4?ref=tracking">資料</a></p>
			<p><a href="/users/synthetic/news/4">同じ資料</a></p>
			<p><a href="/users/synthetic/news/5#image">別の資料</a></p>`},
	}}
	want := []EpisodeReference{
		{ID: "4", SourceURL: "https://kakuyomu.jp/users/synthetic/news/4"},
		{ID: "5", SourceURL: "https://kakuyomu.jp/users/synthetic/news/5"},
	}
	if got := KakuyomuReferences(episode); !reflect.DeepEqual(got, want) {
		t.Fatalf("references = %+v, want %+v", got, want)
	}
	if got := KakuyomuReferences(model.CanonicalEpisode{Blocks: []model.BodyBlock{{Type: "html", Section: "body", HTML: "<hr>"}}}); len(got) != 0 {
		t.Fatalf("empty references = %+v", got)
	}
}

const syntheticNote = `<h1><a href="/users/synthetic">合成作者</a></h1>
<img src="https://cdn-static.kakuyomu.jp/image/Avatar">
<a class="ReadableUserNewsEntryBody_imageLink__fixture"><img src="https://cdn-static.kakuyomu.jp/image/Fixture"></a>`

func TestKakuyomuReferenceImageUsesOnlyMatchingProfileAndAttachment(t *testing.T) {
	noteURL := "https://kakuyomu.jp/users/synthetic/news/123"
	for _, tc := range []struct{ name, html, author, want string }{
		{"attachment", syntheticNote, "別名／合成作者", "https://cdn-static.kakuyomu.jp/image/Fixture"},
		{"another author", syntheticNote, "別人", ""},
		{"no attachment", strings.Split(syntheticNote, "<a class")[0], "合成作者", ""},
		{"other host", strings.Replace(syntheticNote, "cdn-static.kakuyomu.jp/image/Fixture", "example.test/image/Fixture", 1), "合成作者", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := kakuyomuReferenceImageURL(tc.html, noteURL, tc.author); got != tc.want {
				t.Fatalf("image URL = %q, want %q", got, tc.want)
			}
		})
	}
}

type referenceFixtureFetcher struct {
	urls  []string
	bytes []byte
}

func (f *referenceFixtureFetcher) FetchText(_ context.Context, url string, _ fetcher.FetchPolicy) (string, error) {
	f.urls = append(f.urls, url)
	return syntheticNote, nil
}

func (f *referenceFixtureFetcher) FetchBytes(_ context.Context, url string, _ fetcher.FetchPolicy) (fetcher.BinaryResponse, error) {
	f.urls = append(f.urls, url)
	return fetcher.BinaryResponse{Bytes: f.bytes, ContentType: "text/plain"}, nil
}

func TestKakuyomuReferenceFetchChecksImageBytes(t *testing.T) {
	reference := EpisodeReference{ID: "123", SourceURL: "https://kakuyomu.jp/users/synthetic/news/123"}
	httpFetcher := &referenceFixtureFetcher{bytes: []byte("GIF89a")}
	resolver := &KakuyomuReferenceFetcher{httpFetcher: httpFetcher}
	image, err := resolver.FetchImage(context.Background(), reference, "合成作者")
	if err != nil || image.ContentType != "image/gif" || len(httpFetcher.urls) != 2 {
		t.Fatalf("image = %v, requests = %v, err = %v", image, httpFetcher.urls, err)
	}
	httpFetcher.urls = nil
	if _, err := resolver.FetchImage(context.Background(), reference, "別人"); !errors.Is(err, ErrReferenceImageNotFound) || len(httpFetcher.urls) != 1 {
		t.Fatalf("unmatched profile requests = %v, err = %v", httpFetcher.urls, err)
	}
	httpFetcher.bytes = []byte("<svg></svg>")
	if _, err := resolver.FetchImage(context.Background(), reference, "合成作者"); err == nil {
		t.Fatal("accepted non-raster content")
	}
}
