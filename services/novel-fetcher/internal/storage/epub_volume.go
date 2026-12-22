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

type VolumeEdit struct {
	ID       int    `json:"id"`
	Revision int    `json:"revision"`
	Label    string `json:"label"`
	Title    string `json:"title"`
	Date     string `json:"date"`
}

func (v VolumeEdit) valid() bool {
	if strings.TrimSpace(v.Title) == "" || len(v.Title)+len(v.Label) > 4096 {
		return false
	}
	_, err := time.Parse(time.DateOnly, v.Date)
	return v.Date == "" || err == nil
}

func (v VolumeEdit) save(tx *sql.Tx) error {
	if _, err := tx.Exec("UPDATE volumes SET title=?,label=?,released_on=?,revision=revision+1 WHERE id=?", v.Title, v.Label, v.Date, v.ID); err != nil {
		return err
	}
	_, err := tx.Exec("UPDATE episodes SET chapter=?,published_at=? WHERE volume_id=?", volumeHeading(v.Label, v.Title), v.Date, v.ID)
	return err
}

type VolumeChange struct {
	Series         string       `json:"series"`
	OriginalSeries string       `json:"originalSeries"`
	Volumes        []VolumeEdit `json:"volumes,omitempty"`

	SiteWorkID string `json:"siteWorkId"`
	VolumeID   int    `json:"volumeId"`
	Revision   int    `json:"revision"`
	Order      []int  `json:"order"`
	Delete     bool   `json:"delete"`
}

func (s *Store) ChangeVolume(ctx context.Context, c VolumeChange) error {
	if c.Volumes != nil {
		return s.editSeries(ctx, c)
	}
	i := slices.Index(c.Order, c.VolumeID)
	if !c.Delete || i < 0 || len(c.Order) < 2 {
		return ErrInvalidEPUB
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
	if _, err = tx.Exec("DELETE FROM episodes WHERE volume_id=?", c.VolumeID); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM volumes WHERE id=?", c.VolumeID); err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE volumes SET position=position-1 WHERE work_id=? AND position>?", work, i+1); err != nil {
		return err
	}
	if err = finishVolumeUpdate(tx, work, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	for _, p := range []string{"volumes", "assets/volumes"} {
		os.RemoveAll(filepath.Join(s.rootDir, dir, p, suffix))
	}
	return nil
}

// Verify the entire snapshot before committing a series edit, including the
// revisions of volumes moved across other volumes by a drag operation.
func (s *Store) editSeries(ctx context.Context, c VolumeChange) error {
	name := strings.TrimSpace(c.Series)
	if name == "" || len(name) > 4096 || len(c.Volumes) == 0 || len(c.Order) != len(c.Volumes) || c.Delete || c.VolumeID != 0 {
		return ErrInvalidEPUB
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var work int
	if err = tx.QueryRow("SELECT id FROM works WHERE site='epub' AND site_work_id=? AND title=?", c.SiteWorkID, c.OriginalSeries).Scan(&work); err != nil {
		return ErrChangedEPUB
	}
	if err = ensureOrder(tx, work, c.Order); err != nil {
		return err
	}
	remaining := make(map[int]bool, len(c.Order))
	for _, id := range c.Order {
		remaining[id] = true
	}
	for pos, v := range c.Volumes {
		if !remaining[v.ID] || !v.valid() {
			return ErrInvalidEPUB
		}
		delete(remaining, v.ID)
		var title, label, date string
		if err = tx.QueryRow("SELECT title,label,released_on FROM volumes WHERE id=? AND work_id=? AND revision=?", v.ID, work, v.Revision).Scan(&title, &label, &date); err != nil {
			return ErrChangedEPUB
		}
		if title != v.Title || label != v.Label || date != v.Date {
			if err = v.save(tx); err != nil {
				return err
			}
		}
		if c.Order[pos] != v.ID {
			if _, err = tx.Exec("UPDATE volumes SET position=? WHERE id=?", pos+1, v.ID); err != nil {
				return err
			}
		}
	}
	if _, err = tx.Exec("UPDATE works SET title=? WHERE id=?", name, work); err != nil {
		return err
	}
	if err = finishVolumeUpdate(tx, work, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return err
	}
	return tx.Commit()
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
		if err := mkdirSynced(filepath.Join(v.root, path), 0700); err != nil {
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
	return syncDir(filepath.Dir(filepath.Join(v.root, path)))
}

func (v *volumeFiles) write(path string, data []byte, reuse bool) error {
	v.keep[path] = true
	target := filepath.Join(v.root, path)
	// Publish only a complete, synced file. Link preserves exclusive creation.
	err := writeAtomic(target, 0600, func(tmp, dst string) error {
		if err := os.Link(tmp, dst); err != nil {
			return err
		}
		v.created = append(v.created, path)
		return os.Remove(tmp)
	}, func(f *os.File) error { _, err := f.Write(data); return err })
	if reuse && errors.Is(err, os.ErrExist) {
		info, statErr := os.Lstat(target)
		if statErr != nil {
			return statErr
		}
		if !info.Mode().IsRegular() || info.Size() != int64(len(data)) {
			return errors.New("invalid existing EPUB asset")
		}
		existing, readErr := os.ReadFile(target)
		if readErr != nil {
			return readErr
		}
		if !bytes.Equal(existing, data) {
			return errors.New("existing EPUB asset content mismatch")
		}
		return nil
	}
	return err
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
