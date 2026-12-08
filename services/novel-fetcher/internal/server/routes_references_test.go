package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"testing"

	"narou-viewer/services/novel-fetcher/internal/fetcher"
	"narou-viewer/services/novel-fetcher/internal/model"
	"narou-viewer/services/novel-fetcher/internal/sites"
	"narou-viewer/services/novel-fetcher/internal/storage"
)

type referenceRouteFetcher struct {
	err    error
	calls  []sites.EpisodeReference
	author string
}

func (f *referenceRouteFetcher) FetchImage(_ context.Context, ref sites.EpisodeReference, author string) (fetcher.BinaryResponse, error) {
	f.calls = append(f.calls, ref)
	f.author = author
	return fetcher.BinaryResponse{ContentType: "image/gif", Bytes: []byte("GIF89a")}, f.err
}

func TestReferenceRouteOnlyFetchesLinksFromRequestedEpisode(t *testing.T) {
	store, err := storage.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	work, err := saveWorkFully(t, store, model.Work{
		Site: model.SiteKakuyomu, SiteWorkID: "100", SourceURL: "https://kakuyomu.jp/works/100", Title: "合成作品", Author: "合成作者",
		Episodes: []model.Episode{
			{Index: "200", Title: "第一話", Element: model.EpisodeElement{DataType: "html", Body: `<p><a href="/users/synthetic/news/300">資料</a></p>`}},
			{Index: "201", Title: "第二話", Element: model.EpisodeElement{DataType: "html", Body: "<p>合成本文</p>"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	remote := &referenceRouteFetcher{}
	app := New(Options{Store: store, References: remote})
	base := fmt.Sprintf("/api/v1/works/%d/episodes/", work.ID)
	list := performRequest(app, http.MethodGet, base+"200/references", "")
	if list.Code != http.StatusOK || list.Body.String() != "[{\"id\":\"300\",\"sourceUrl\":\"https://kakuyomu.jp/users/synthetic/news/300\"}]\n" || len(remote.calls) != 0 {
		t.Fatalf("reference list = %d %s, outbound calls = %v", list.Code, list.Body, remote.calls)
	}
	wrong := performRequest(app, http.MethodGet, base+"201/references/300", "")
	if wrong.Code != http.StatusNotFound || len(remote.calls) != 0 {
		t.Fatalf("wrong episode = %d, outbound calls = %v", wrong.Code, remote.calls)
	}
	image := performRequest(app, http.MethodGet, base+"200/references/300", "")
	want := []sites.EpisodeReference{{ID: "300", SourceURL: "https://kakuyomu.jp/users/synthetic/news/300"}}
	if image.Code != http.StatusOK || image.Header().Get("Content-Type") != "image/gif" || image.Body.String() != "GIF89a" || !reflect.DeepEqual(remote.calls, want) || remote.author != "合成作者" {
		t.Fatalf("image = %d %s, outbound calls = %v", image.Code, image.Body, remote.calls)
	}

	remote.err = sites.ErrReferenceImageNotFound
	if got := performRequest(app, http.MethodGet, base+"200/references/300", ""); got.Code != http.StatusNotFound {
		t.Fatalf("unavailable attachment status = %d", got.Code)
	}
	remote.err = errors.New("synthetic upstream error")
	if got := performRequest(app, http.MethodGet, base+"200/references/300", ""); got.Code != http.StatusBadGateway {
		t.Fatalf("upstream error status = %d", got.Code)
	}
	if got := performRequest(app, http.MethodGet, base+"299/references", ""); got.Code != http.StatusNotFound {
		t.Fatalf("missing episode status = %d", got.Code)
	}
}
