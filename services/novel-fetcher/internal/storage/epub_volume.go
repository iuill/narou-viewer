package storage

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"narou-viewer/services/novel-fetcher/internal/model"
)

func volumeHeading(label, title string) string {
	if label != "" {
		return label + " ・ " + title
	}
	return title
}

// Validate the existing directory before using it for cleanup.
func volumeSuffix(tx *sql.Tx, work int, dir string, id, revision int) (string, error) {
	var source string
	err := tx.QueryRow("SELECT source_path FROM volumes WHERE work_id=? AND id=? AND revision=?", work, id, revision).Scan(&source)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrChangedEPUB
	}
	if err != nil {
		return "", err
	}
	suffix := filepath.Base(filepath.Dir(source))
	if !strings.HasPrefix(suffix, strconv.Itoa(id)+"-") || filepath.Dir(source) != dir+"/volumes/"+suffix || !filepath.IsLocal(dir) {
		return "", ErrInvalidEPUB
	}
	return suffix, nil
}

type VolumeChange struct {
	SiteWorkID string `json:"siteWorkId"`
	VolumeID   int    `json:"volumeId"`
	Revision   int    `json:"revision"`
	Order      []int  `json:"order"`
	Position   int    `json:"position"`
	Label      string `json:"label"`
	Title      string `json:"title"`
	Date       string `json:"date"`
	Delete     bool   `json:"delete"`
}

func (s *Store) ChangeVolume(ctx context.Context, c VolumeChange) error {
	i := slices.Index(c.Order, c.VolumeID)
	if i < 0 || c.Position < 1 || c.Position > len(c.Order) || c.Delete && len(c.Order) == 1 {
		return ErrInvalidEPUB
	}
	if !c.Delete {
		if strings.TrimSpace(c.Title) == "" || len(c.Title)+len(c.Label) > 4096 {
			return ErrInvalidEPUB
		}
		if _, err := time.Parse(time.DateOnly, c.Date); c.Date != "" && err != nil {
			return ErrInvalidEPUB
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var work int
	var dir string
	if err = tx.QueryRow("SELECT id,directory FROM works WHERE site='epub' AND site_work_id=?", c.SiteWorkID).Scan(&work, &dir); err != nil {
		return ErrChangedEPUB
	}
	if err = ensureOrder(tx, work, c.Order); err != nil {
		return err
	}
	suffix, err := volumeSuffix(tx, work, dir, c.VolumeID, c.Revision)
	if err != nil {
		return err
	}
	order := slices.Delete(slices.Clone(c.Order), i, i+1)
	if c.Delete {
		if _, err = tx.Exec("DELETE FROM episodes WHERE volume_id=?", c.VolumeID); err != nil {
			return err
		}
		if _, err = tx.Exec("DELETE FROM volumes WHERE id=?", c.VolumeID); err != nil {
			return err
		}
	} else {
		order = slices.Insert(order, c.Position-1, c.VolumeID)
		if _, err = tx.Exec("UPDATE volumes SET title=?,label=?,released_on=?,revision=revision+1 WHERE id=?", c.Title, c.Label, c.Date, c.VolumeID); err != nil {
			return err
		}
		if _, err = tx.Exec("UPDATE episodes SET chapter=?,published_at=? WHERE volume_id=?", volumeHeading(c.Label, c.Title), c.Date, c.VolumeID); err != nil {
			return err
		}
	}
	for pos, id := range order {
		if _, err = tx.Exec("UPDATE volumes SET position=? WHERE id=?", pos+1, id); err != nil {
			return err
		}
	}
	if err = finishVolumeUpdate(tx, work, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if c.Delete {
		for _, p := range []string{"volumes", "assets/volumes"} {
			os.RemoveAll(filepath.Join(s.rootDir, dir, p, suffix))
		}
	}
	return nil
}

type oldEpisode struct{ path, stamp, kind string }

func readOldEpisodes(tx *sql.Tx, id int) (map[string]oldEpisode, error) {
	rows, err := tx.Query("SELECT episode_id,body_path,fetched_at,kind FROM episodes WHERE volume_id=?", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	old := map[string]oldEpisode{}
	for rows.Next() {
		var index string
		var e oldEpisode
		if err = rows.Scan(&index, &e.path, &e.stamp, &e.kind); err != nil {
			return nil, err
		}
		old[index] = e
	}
	return old, rows.Err()
}

// New source and body paths are immutable. Images use content-addressed names.
// Only remove obsolete files after the database publishes the new revision.
type volumeFiles struct {
	root, files, assets string
	fresh, done         bool
	keep                map[string]bool
	created             []string
}

func newVolumeFiles(root, files, assets string) *volumeFiles {
	return &volumeFiles{root: root, files: files, assets: assets, keep: map[string]bool{}}
}

func (v *volumeFiles) prepare(fresh bool) error {
	v.fresh = fresh
	for _, path := range []string{v.files, v.assets} {
		if err := os.MkdirAll(filepath.Join(v.root, path), 0700); err != nil {
			return err
		}
	}
	return nil
}

func (v *volumeFiles) link(src, path string) error {
	if err := os.Link(src, filepath.Join(v.root, path)); err != nil {
		return err
	}
	v.keep[path] = true
	v.created = append(v.created, path)
	return nil
}

func (v *volumeFiles) write(path string, data []byte, reuse bool) error {
	v.keep[path] = true
	f, err := os.OpenFile(filepath.Join(v.root, path), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if reuse && errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	v.created = append(v.created, path)
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

func (v *volumeFiles) unchangedBody(old oldEpisode, dir string, doc model.CanonicalEpisode) []byte {
	if filepath.Dir(old.path) != dir+"/"+v.files {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(v.root, v.files, filepath.Base(old.path)))
	if err != nil {
		return nil
	}
	doc.FetchedAt, err = time.Parse(time.RFC3339Nano, old.stamp)
	if err != nil {
		return nil
	}
	expected, err := json.Marshal(doc)
	if err != nil || !bytes.Equal(data, expected) {
		return nil
	}
	return data
}

func (v *volumeFiles) rollback() {
	if v.done {
		return
	}
	if v.fresh {
		for _, path := range []string{v.files, v.assets} {
			os.RemoveAll(filepath.Join(v.root, path))
		}
		return
	}
	for _, path := range v.created {
		os.Remove(filepath.Join(v.root, path))
	}
}

func (v *volumeFiles) complete() {
	v.done = true
	if v.fresh {
		return
	}
	for _, dir := range []string{v.files, v.assets} {
		entries, _ := os.ReadDir(filepath.Join(v.root, dir))
		for _, entry := range entries {
			path := dir + "/" + entry.Name()
			if !v.keep[path] && !entry.IsDir() {
				os.Remove(filepath.Join(v.root, path))
			}
		}
	}
}
