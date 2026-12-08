package httpapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/fetcher"
	"narou-viewer/apps/viewer-api-go/internal/library"
)

func TestEpisodeReferenceRoutesUseLibraryEpisodeAndServeOnlyRaster(t *testing.T) {
	const references = "/api/v1/works/12/episodes/2/references"
	sidecar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body string
		switch r.URL.Path {
		case "/api/v1/works":
			body = `{"works":[{"id":12,"site":"kakuyomu","site_work_id":"100"},{"id":13,"site":"syosetu","site_work_id":"n1234ab"}]}`
		case "/api/v1/works/12/toc":
			body = `{"id":12,"episodes":[{"episode_id":"2","display_index":"200"}]}`
		case references:
			body = `[{"id":"300","sourceUrl":"https://kakuyomu.jp/users/synthetic/news/300"}]`
		case references + "/300":
			body = "GIF89a"
		case references + "/301":
			body = "<svg></svg>"
		default:
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, body)
	}))
	defer sidecar.Close()
	tmp := t.TempDir()
	client := fetcher.NewClient(sidecar.URL)
	handler := NewServerWithDependencies(ServerDependencies{
		DataDir: tmp, Library: library.NewServiceWithFetcher(filepath.Join(tmp, "novel-fetcher"), client), FetcherClient: client,
	})
	kakuyomu := library.NovelID(library.Work{Site: "kakuyomu", SiteWorkID: "100"})
	syosetu := library.NovelID(library.Work{Site: "syosetu", SiteWorkID: "n1234ab"})
	base := "/api/library/novels/" + kakuyomu + "/episodes/"
	for _, tc := range []struct {
		name, path, body, contentType string
		status                        int
	}{
		{"candidate list", base + "200/references", `[{"id":"300","sourceUrl":"https://kakuyomu.jp/users/synthetic/news/300"}]` + "\n", "", 200},
		{"raster image", base + "200/references/300", "GIF89a", "image/gif", 200},
		{"non-raster bytes", base + "200/references/301", "", "", 502},
		{"unknown candidate", base + "200/references/999", "", "", 404},
		{"unknown episode", base + "999/references", "", "", 404},
		{"non-numeric candidate", base + "200/references/anything", "", "", 404},
		{"unsupported site", "/api/library/novels/" + syosetu + "/episodes/1/references", "[]\n", "", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if response.Code != tc.status || (tc.body != "" && response.Body.String() != tc.body) ||
				(tc.contentType != "" && response.Header().Get("Content-Type") != tc.contentType) {
				t.Fatalf("response = %d %s %q", response.Code, response.Header().Get("Content-Type"), response.Body.String())
			}
		})
	}
}
