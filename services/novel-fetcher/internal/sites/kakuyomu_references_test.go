package sites

import (
	"context"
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
			<p><a href="/users/synthetic/news/5#image">別の資料</a></p>
			<p>https://kakuyomu.jp/users/synthetic/news/6</p>
			<p><a href="/users/synthetic/news/7">上限外</a></p>`},
	}}
	want := []EpisodeReference{
		{ID: "4", SourceURL: "https://kakuyomu.jp/users/synthetic/news/4"},
		{ID: "5", SourceURL: "https://kakuyomu.jp/users/synthetic/news/5"},
		{ID: "6", SourceURL: "https://kakuyomu.jp/users/synthetic/news/6"},
	}
	if got := KakuyomuReferences(episode); !reflect.DeepEqual(got, want) {
		t.Fatalf("references = %+v, want %+v", got, want)
	}
	if got := KakuyomuReferences(model.CanonicalEpisode{Blocks: []model.BodyBlock{{Type: "html", Section: "body", HTML: "<hr>"}}}); len(got) != 0 {
		t.Fatalf("empty references = %+v", got)
	}
}

const syntheticNote = `<img src="https://cdn-static.kakuyomu.jp/image/Avatar">
<a class="ReadableUserNewsEntryBody_imageLink__fixture"><img src="https://cdn-static.kakuyomu.jp/image/Fixture"></a>`

func TestKakuyomuReferenceImageUsesOnlySupportedAttachment(t *testing.T) {
	for _, tc := range []struct{ name, html, want string }{
		{"attachment", syntheticNote, "https://cdn-static.kakuyomu.jp/image/Fixture"},
		{"no attachment", strings.Split(syntheticNote, "<a class")[0], ""},
		{"other host", strings.Replace(syntheticNote, "cdn-static.kakuyomu.jp/image/Fixture", "example.test/image/Fixture", 1), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := kakuyomuReferenceImageURL(tc.html); got != tc.want {
				t.Fatalf("image URL = %q, want %q", got, tc.want)
			}
		})
	}
}

type referenceFixtureFetcher struct {
	urls     []string
	policies []fetcher.FetchPolicy
	bytes    []byte
}

func (f *referenceFixtureFetcher) FetchText(_ context.Context, url string, policy fetcher.FetchPolicy) (string, error) {
	f.urls = append(f.urls, url)
	f.policies = append(f.policies, policy)
	return syntheticNote, nil
}

func (f *referenceFixtureFetcher) FetchBytes(_ context.Context, url string, policy fetcher.FetchPolicy) (fetcher.BinaryResponse, error) {
	f.urls = append(f.urls, url)
	f.policies = append(f.policies, policy)
	return fetcher.BinaryResponse{Bytes: f.bytes, ContentType: "text/plain"}, nil
}

func TestKakuyomuReferenceFetchChecksImageBytes(t *testing.T) {
	reference := EpisodeReference{ID: "123", SourceURL: "https://kakuyomu.jp/users/synthetic/news/123"}
	httpFetcher := &referenceFixtureFetcher{bytes: []byte("GIF89a")}
	resolver := &KakuyomuReferenceFetcher{httpFetcher: httpFetcher}
	image, err := resolver.FetchImage(context.Background(), reference)
	if err != nil || image.ContentType != "image/gif" || len(httpFetcher.urls) != 2 {
		t.Fatalf("image = %v, requests = %v, err = %v", image, httpFetcher.urls, err)
	}
	for _, policy := range httpFetcher.policies {
		if !policy.DisallowRedirects {
			t.Fatal("reference request allowed redirects")
		}
	}
	httpFetcher.bytes = []byte("<svg></svg>")
	if _, err := resolver.FetchImage(context.Background(), reference); err == nil {
		t.Fatal("accepted non-raster content")
	}
}
