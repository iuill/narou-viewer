package storage

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"narou-viewer/services/novel-fetcher/internal/epub"
)

func TestEPUBVolumes(t *testing.T) {
	root := t.TempDir()
	s, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	book := &epub.Book{Author: "著者不明", Images: map[string][]byte{"a.jpg": {1}}, Episodes: []epub.Episode{{Title: "章", HTML: `<p>合成本文</p><img src="a.jpg">`, Characters: 25}, {Title: "あとがき"}, {Title: "奥付"}}}
	c := EPUBSelection{Series: "試験", Title: "単巻", Date: "2026-01-01", Position: 1, Kinds: []string{"body", "afterword", "skip"}}
	save := func(data string, want error) string {
		t.Helper()
		f, err := os.CreateTemp(root, "book")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err = f.WriteString(data); err != nil {
			t.Fatal(err)
		}
		f.Seek(0, 0)
		key, err := s.CommitEPUB(context.Background(), f, book, c)
		if err != want {
			t.Fatalf("save %s: %v, want %v", data, err, want)
		}
		return key
	}
	c.SourceName = "../invalid.epub"
	save("a", ErrInvalidEPUB)
	c.SourceName = "試験.epub"
	c.Date = "invalid"
	save("a", ErrInvalidEPUB)
	c.Date = ""
	c.Kinds[1] = "unknown"
	save("a", ErrInvalidEPUB)
	c.Kinds[1] = "afterword"
	c.SiteWorkID = save("a", nil)
	save("a", ErrDuplicateEPUB)
	var hash string
	if err := s.DB().QueryRow("SELECT source_sha256 FROM volumes").Scan(&hash); err != nil {
		t.Fatal(err)
	}
	preview := &epub.Book{Episodes: []epub.Episode{{Title: "章"}, {Title: "あと　がき"}, {Title: "奥付"}}}
	id, changed, err := s.EPUBReplacement(hash, preview)
	if err != nil || changed || id != 1 || preview.Episodes[0].Kind != "body" || preview.Episodes[1].Kind != "afterword" || preview.Episodes[2].Kind != "skip" {
		t.Fatal("same-file preview", id, preview, err)
	}
	for _, episodes := range [][]epub.Episode{
		{{Title: "部扉", Kind: "frontmatter"}, {Title: "章", Kind: "body"}, {Title: "第二章", Kind: "body"}, {Title: "奥付", Kind: "skip"}},
		{{Title: "章", Kind: "frontmatter"}},
	} {
		preview.Episodes = append([]epub.Episode(nil), episodes...)
		id, changed, err = s.EPUBReplacement(hash, preview)
		if err != nil || id != 1 || !changed || !reflect.DeepEqual(preview.Episodes, episodes) {
			t.Fatal("shifted chapters must keep parser defaults", id, preview, err)
		}
	}
	save("b", ErrChangedEPUB)
	c.Order = []int{1}
	c.Position = 2
	save("b", nil)
	work, ok, err := s.FindWorkBySiteKey("epub", c.SiteWorkID)
	if err != nil || !ok {
		t.Fatal("missing series", err)
	}
	before, err := s.ListEpisodes(work.ID)
	if err != nil || len(before) != 4 {
		t.Fatal("append", err)
	}
	c.Order = []int{1, 2}
	c.Label = "1.5"
	save("c", nil)
	after, err := s.ListEpisodes(work.ID)
	if err != nil || len(after) != 6 {
		t.Fatal("insert", err)
	}
	if after[2].EpisodeID != "30001" || after[4].EpisodeID != "20001" || after[3].Kind != "afterword" {
		t.Fatal("wrong order or kind")
	}
	for i, e := range after {
		if e.SortOrder != i+1 {
			t.Fatal("non-contiguous order")
		}
		if _, err = os.Stat(filepath.Join(root, e.BodyPath)); err != nil {
			t.Fatal(err)
		}
	}
	if before[0].ContentHash != after[0].ContentHash || before[2].ContentHash != after[4].ContentHash {
		t.Fatal("changed hash")
	}
	volumes, err := s.Volumes()
	if err != nil || len(volumes) != 3 || volumes[1].Label != "1.5" {
		t.Fatal("volumes", err)
	}
	if _, err = s.DB().Exec("CREATE TRIGGER fail BEFORE INSERT ON episodes BEGIN SELECT RAISE(ABORT,'test'); END"); err != nil {
		t.Fatal(err)
	}
	c.Order = []int{1, 3, 2}
	f, err := os.CreateTemp(root, "fail")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err = s.CommitEPUB(context.Background(), f, book, c); err == nil {
		t.Fatal("failed import accepted")
	}
	if got, err := s.Volumes(); err != nil || !reflect.DeepEqual(got, volumes) {
		t.Fatal("rollback", err)
	}
	for _, path := range []string{"volumes", "assets/volumes"} {
		if entries, err := os.ReadDir(filepath.Join(root, work.Directory, path)); err != nil || len(entries) != 3 {
			t.Fatal("orphan files", err)
		}
	}

	if _, err = s.DB().Exec("DROP TRIGGER fail"); err != nil {
		t.Fatal(err)
	}
	change := VolumeChange{SiteWorkID: c.SiteWorkID, Series: c.Series, OriginalSeries: c.Series, Order: c.Order, Volumes: []VolumeEdit{
		{ID: 3, Revision: 1, Title: "改題", Label: "前編"},
		{ID: 1, Revision: 1, Title: "単巻"},
		{ID: 2, Revision: 1, Title: "単巻"},
	}}
	update := func(want error) {
		t.Helper()
		if err := s.ChangeVolume(context.Background(), change); err != want {
			t.Fatalf("change: %v, want %v", err, want)
		}
	}
	change.Volumes[0].Date = "bad"
	update(ErrInvalidEPUB)
	change.Volumes[0].Date = ""
	change.Volumes[0].Title = ""
	update(ErrInvalidEPUB)
	change.Volumes[0].Title = "改題"
	update(nil)
	update(ErrChangedEPUB)
	change.Order = []int{3, 1, 2}
	update(ErrChangedEPUB)
	reordered, err := s.ListEpisodes(work.ID)
	if err != nil || reordered[0].Chapter != "前編 ・ 改題" || reordered[0].EpisodeID != "30001" || reordered[2].ContentHash != before[0].ContentHash {
		t.Fatal("reorder", err)
	}
	c.Order = change.Order
	c.Position = 1
	c.VolumeID = 3
	c.Revision = 1
	save("c", ErrChangedEPUB)
	save("a", ErrDuplicateEPUB)
	save("d", ErrChangedEPUB)
	c.Revision = 2
	book.Episodes[1].Title = "改訂後"
	book.Cover = "a.jpg"
	c.SourceName = "改訂.epub"
	save("d", nil)
	if rows, err := s.Volumes(); err != nil || rows[0].SourceName != "改訂.epub" {
		t.Fatal("replacement name", err)
	}
	replaced, err := s.ListEpisodes(work.ID)
	if err != nil || replaced[0].BodyPath != reordered[0].BodyPath || replaced[0].ContentHash != reordered[0].ContentHash || replaced[1].ContentHash == reordered[1].ContentHash || replaced[1].EpisodeID != reordered[1].EpisodeID {
		t.Fatal("replacement", err)
	}
	if _, err = os.Stat(filepath.Join(root, reordered[1].BodyPath)); !os.IsNotExist(err) {
		t.Fatal("old body retained")
	}
	c.Revision = 3
	book.Episodes[0].HTML = "<p>　再解析した合成本文</p>"
	save("d", nil)
	refreshed, err := s.ListEpisodes(work.ID)
	if err != nil || refreshed[0].EpisodeID != replaced[0].EpisodeID || refreshed[0].ContentHash == replaced[0].ContentHash || refreshed[1].ContentHash != replaced[1].ContentHash {
		t.Fatal("same-file replacement", err)
	}
	change = VolumeChange{SiteWorkID: c.SiteWorkID, Order: c.Order, VolumeID: 3, Revision: 4}
	update(ErrInvalidEPUB)
	change.Delete = true
	update(nil)
	if _, err = os.Stat(filepath.Dir(filepath.Join(root, replaced[0].BodyPath))); !os.IsNotExist(err) {
		t.Fatal("deleted volume retained")
	}
	remaining, err := s.ListEpisodes(work.ID)
	if err != nil || len(remaining) != 4 || remaining[0].SortOrder != 1 || remaining[0].ContentHash != before[0].ContentHash {
		t.Fatal("delete", err)
	}
	change.Order = []int{3}
	update(ErrInvalidEPUB)
	change = VolumeChange{SiteWorkID: c.SiteWorkID, Order: []int{1, 2}, Series: "改名", OriginalSeries: "試験", Volumes: []VolumeEdit{{ID: 2, Revision: 1, Title: "先頭"}, {ID: 1, Revision: 2, Title: "末尾"}}}
	update(ErrChangedEPUB)
	change.Volumes[1].ID = 2
	update(ErrInvalidEPUB)
	change.Volumes[1].ID = 1
	change.Volumes[1].Revision = 1
	change.Volumes[1].Date = "invalid"
	update(ErrInvalidEPUB)
	change.Volumes[1].Date = ""
	update(nil)
	rows, err := s.Volumes()
	if err != nil || rows[0].ID != 2 || rows[0].Title != "先頭" || rows[1].Revision != 2 || rows[1].Series != "改名" || rows[1].SourceName != "試験.epub" {
		t.Fatal("series edit", err)
	}
	change.Order = []int{2, 1}
	update(ErrChangedEPUB)
	change.OriginalSeries = "改名"
	change.Volumes[0].Revision = 2
	change.Volumes[1].Revision = 2
	update(nil)
	if err = s.RemoveWork(work.ID, true); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Volumes(); err != nil || len(got) != 0 {
		t.Fatal("cascade", err)
	}
}
