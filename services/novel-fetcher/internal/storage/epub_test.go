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
	c.Date = "invalid"
	save("a", ErrInvalidEPUB)
	c.Date = ""
	c.Kinds[1] = "unknown"
	save("a", ErrInvalidEPUB)
	c.Kinds[1] = "afterword"
	c.SiteWorkID = save("a", nil)
	save("a", ErrDuplicateEPUB)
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
	if err = s.RemoveWork(work.ID, true); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Volumes(); err != nil || len(got) != 0 {
		t.Fatal("cascade", err)
	}
}
