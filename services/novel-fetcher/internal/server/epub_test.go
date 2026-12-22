package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"narou-viewer/services/novel-fetcher/internal/storage"
)

func TestEPUBImport(t *testing.T) {
	store, err := storage.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	app := New(Options{Store: store})
	h := app.Handler()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for path, data := range map[string]string{
		"mimetype":               "application/epub+zip",
		"META-INF/container.xml": `<container><rootfiles><rootfile full-path="book.opf"/></rootfiles></container>`,
		"book.opf":               `<package><metadata><title>試験</title></metadata><manifest><item id="a" href="a.xhtml"/></manifest><spine><itemref idref="a"/></spine></package>`,
		"a.xhtml":                `<html><body><p>プレビューには含めない合成の本文です。動作確認用です。</p></body></html>`,
	} {
		f, err := w.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	send := func(method, path, data string, status int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v2/epub-imports"+path, strings.NewReader(data))
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != status {
			t.Fatalf("%s: %d %s", path, res.Code, res.Body.String())
		}
		return res.Body.String()
	}
	preview := func() string {
		data := send("POST", "", buf.String(), 200)
		var result struct{ ImportID string }
		if json.Unmarshal([]byte(data), &result) != nil || result.ImportID == "" || strings.Contains(data, "合成の本文") {
			t.Fatal("invalid preview")
		}
		return "/" + result.ImportID
	}
	send("POST", "", "broken", 422)
	send("DELETE", "/bad", "", 400)
	cancel := preview()
	send("DELETE", cancel, "", 204)
	commit := `{"title":"一巻","series":"試験","kinds":["body"],"position":1}`
	send("POST", cancel+"/commit", commit, 404)
	stale := preview() + "/commit"
	path := preview() + "/commit"
	send("POST", path, "bad", 400)
	send("POST", path, "{}", 400)
	send("POST", path, commit, 200)
	send("POST", path, commit, 404)
	send("POST", stale, commit, 409)
	var duplicate struct {
		ImportID              string
		ReplacementVolumeID   int
		ChapterMappingChanged bool
	}
	if json.Unmarshal([]byte(send("POST", "", buf.String(), 200)), &duplicate) != nil || duplicate.ImportID == "" {
		t.Fatal("duplicate preview")
	}
	var listing struct{ Volumes []storage.Volume }
	if json.Unmarshal([]byte(send("GET", "/volumes", "", 200)), &listing) != nil || len(listing.Volumes) != 1 {
		t.Fatal("volume list")
	}
	v := listing.Volumes[0]
	if duplicate.ReplacementVolumeID != v.ID || duplicate.ChapterMappingChanged {
		t.Fatal("wrong replacement target")
	}
	send("POST", "/"+duplicate.ImportID+"/commit", commit, 409)
	if _, err = store.DB().Exec("UPDATE episodes SET title='旧章題' WHERE volume_id=?", v.ID); err != nil {
		t.Fatal(err)
	}
	if json.Unmarshal([]byte(send("POST", "", buf.String(), 200)), &duplicate) != nil || !duplicate.ChapterMappingChanged || duplicate.ReplacementVolumeID != v.ID {
		t.Fatal("missing chapter warning")
	}
	change, _ := json.Marshal(storage.VolumeChange{SiteWorkID: v.SiteWorkID, Series: v.Series, OriginalSeries: v.Series, Order: []int{v.ID}, Volumes: []storage.VolumeEdit{{ID: v.ID, Revision: v.Revision, Title: "改題"}}})
	send("POST", "/volumes", "bad", 400)
	send("POST", "/volumes", string(change), 200)
	send("POST", "/volumes", string(change), 409)
	app.importMu.Lock()
	send("POST", "", "", 409)
	app.importMu.Unlock()
}

func TestImportExpiry(t *testing.T) {
	store, err := storage.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	app := New(Options{Store: store})
	dir := store.ImportDir()
	if err = os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	id := "abcdefghijklmnopqrstuvwxyz"
	path := filepath.Join(dir, id)
	if err = os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-25 * time.Hour)
	if err = os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/v2/epub-imports/"+id+"/commit", strings.NewReader("{}"))
	res := httptest.NewRecorder()
	app.Handler().ServeHTTP(res, req)
	if res.Code != 410 {
		t.Fatal(res.Code)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	app.expireImports(ctx)
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("expired book not removed")
	}
}
