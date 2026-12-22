package httpapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/extractiontest"
	"narou-viewer/apps/viewer-api-go/internal/fetcher"
	"narou-viewer/apps/viewer-api-go/internal/library"
)

func TestEPUBInsertionGuard(t *testing.T) {
	const id = "abcdefghijklmnopqrstuvwxyz"
	const base = "/api/library/epub-imports"
	const path = base + "/" + id + "/commit"
	const work = `{"site":"epub","site_work_id":"test","id":1}`
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/works":
			fmt.Fprintf(w, `{"works":[%s]}`, work)
		case "/api/v1/works/1/toc":
			fmt.Fprint(w, `{"episodes":[{"volume_id":2,"episode_id":"20001","display_index":"20001","chapter":"一巻","kind":"body"}]}`)
		case "/api/v2/epub-imports/volumes":
			fmt.Fprint(w, `{"volumes":[{"id":2,"workId":1,"cover":"assets/volumes/2/cover.png"},{"id":3,"workId":1,"cover":"assets/volumes/3/cover.png"},{"id":4,"workId":1}]}`)
		case "/api/v2/epub-imports":
			fmt.Fprint(w, `{"importId":"test"}`)
		case "/api/v2/epub-imports/" + id + "/commit":
			fmt.Fprint(w, `{"siteWorkId":"test"}`)
		default:
			w.WriteHeader(422)
			fmt.Fprint(w, `{"error":{"message":"invalid"}}`)
		}
	}))
	defer backend.Close()
	dir := t.TempDir()
	client := fetcher.NewClient(backend.URL)
	h := NewServerWithDependencies(ServerDependencies{DataDir: dir, FetcherClient: client, Library: library.NewServiceWithFetcher(dir, client)})
	state := filepath.Join(dir, "state")
	novel := library.NovelID(library.Work{Site: "epub", SiteWorkID: "test"})
	requestJSON(t, h, "POST", base, nil, 200)
	requestJSON(t, h, "DELETE", base+"/bad", nil, 400)
	requestJSON(t, h, "DELETE", base+"/"+id, nil, 422)
	requestJSON(t, h, "POST", path, epubCommit{}, 400)
	selection := epubCommit{SiteWorkID: "test", Order: []int{1}, Position: 1}
	requestJSON(t, h, "POST", path, selection, 409)
	selection.Order = []int{2}
	requestJSON(t, h, "POST", path, selection, 200)
	if err := extractiontest.SaveGeneratedSummary(state, novel, "20001", nil); err != nil {
		t.Fatal(err)
	}
	if got := requestJSON(t, h, "POST", path, selection, 409); got["code"] != "EPUB_CONFIRM" {
		t.Fatal(got)
	}
	requestJSON(t, h, "GET", base+"/volumes", nil, 200)
	requestJSON(t, h, "POST", base+"/volumes", epubCommit{}, 400)
	change := selection
	change.VolumeID = 2
	requestJSON(t, h, "POST", base+"/volumes", change, 200)
	requestJSON(t, h, "POST", path, change, 409)
	change.Confirm = true
	requestJSON(t, h, "POST", path, change, 200)
	change.Delete = true
	requestJSON(t, h, "POST", path, change, 400)
	requestJSON(t, h, "POST", base+"/volumes", change, 400)
	last := "30001"
	novels := []library.NovelSummary{{Site: "epub", FetcherWorkID: "1"}, {Site: "epub", FetcherWorkID: "1", LastReadEpisodeIndex: &last}, {Site: "epub", FetcherWorkID: "1", PublicationCoverImageURL: "chosen"}}
	server := Server{fetcherClient: client}
	server.addEPUBCovers(t.Context(), novels)
	if !strings.Contains(novels[0].PublicationCoverImageURL, "2/cover") || !strings.Contains(novels[1].PublicationCoverImageURL, "3/cover") || novels[2].PublicationCoverImageURL != "chosen" {
		t.Fatal("cover choice")
	}
	for _, index := range []string{"40001", "50001"} {
		n := []library.NovelSummary{{Site: "epub", FetcherWorkID: "1", LastReadEpisodeIndex: &index}}
		server.addEPUBCovers(t.Context(), n)
		if !strings.Contains(n[0].PublicationCoverImageURL, "2/cover") {
			t.Fatal("first cover fallback", index)
		}
	}
	selection.Confirm = true
	requestJSON(t, h, "POST", path, selection, 200)
	if err := extraction.SaveJob(state, novel, extraction.Job{JobID: "test", RequestedUpToEpisodeIndex: "20001", Status: "queued", CreatedAt: "2026-01-01T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	requestJSON(t, h, "POST", path, selection, 409)
	change.Delete = false
	batch := epubCommit{SiteWorkID: "test", Series: "改名", Order: []int{2}, Volumes: []epubVolumeEdit{{ID: 2, Title: "新しい題名"}}}
	requestJSON(t, h, "POST", base+"/volumes", batch, 200)
	batch.Volumes[0].ID = 3
	requestJSON(t, h, "POST", base+"/volumes", batch, 409)
	change.Title = "新しい題名"
	requestJSON(t, h, "POST", base+"/volumes", change, 200)
	requestJSON(t, h, "POST", path, change, 409)
	selection.Position = 2
	requestJSON(t, h, "POST", path, selection, 200)
}

type epubDeadlineRecorder struct {
	*httptest.ResponseRecorder
	read, write time.Time
}

func (w *epubDeadlineRecorder) SetReadDeadline(d time.Time) error  { w.read = d; return nil }
func (w *epubDeadlineRecorder) SetWriteDeadline(d time.Time) error { w.write = d; return nil }

func TestEPUBUploadDeadlines(t *testing.T) {
	start := time.Now()
	w := &epubDeadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	s := &Server{}
	s.previewEPUB(w, httptest.NewRequest(http.MethodPost, "/api/library/epub-imports", nil))
	if w.read.Before(start.Add(3*time.Minute)) || !w.write.After(w.read) {
		t.Fatal("upload did not extend read and write deadlines")
	}
}
