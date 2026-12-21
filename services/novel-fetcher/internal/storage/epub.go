package storage

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"narou-viewer/services/novel-fetcher/internal/epub"
	"narou-viewer/services/novel-fetcher/internal/model"
)

type Volume struct {
	ID         int    `json:"id"`
	SiteWorkID string `json:"siteWorkId"`
	Series     string `json:"series"`
	Label      string `json:"label"`
	Title      string `json:"title"`
	Date       string `json:"date"`
}
type EPUBSelection struct {
	SiteWorkID string   `json:"siteWorkId"`
	Series     string   `json:"series"`
	Label      string   `json:"label"`
	Title      string   `json:"title"`
	Date       string   `json:"date"`
	Position   int      `json:"position"`
	Order      []int    `json:"order"`
	Kinds      []string `json:"kinds"`
}

var (
	ErrDuplicateEPUB = errors.New("この EPUB は取り込み済みです")
	ErrChangedEPUB   = errors.New("巻の順序が変わりました。もう一度プレビューしてください")
	ErrInvalidEPUB   = errors.New("書名、発売日、挿入位置、章の種別を確認してください")
)

func (s *Store) Volumes() ([]Volume, error) {
	rows, err := s.db.Query(`SELECT v.id,w.site_work_id,w.title,v.label,v.title,v.released_on FROM volumes v JOIN works w ON w.id=v.work_id ORDER BY w.id,v.position`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Volume{}
	for rows.Next() {
		var v Volume
		if err := rows.Scan(&v.ID, &v.SiteWorkID, &v.Series, &v.Label, &v.Title, &v.Date); err != nil {
			return nil, err
		}
		result = append(result, v)
	}
	return result, rows.Err()
}

func (s *Store) ImportDir() string { return filepath.Join(s.rootDir, "epub-imports") }

func (c EPUBSelection) valid(b *epub.Book) bool {
	if strings.TrimSpace(c.Title) == "" || (c.SiteWorkID == "" && strings.TrimSpace(c.Series) == "") || len(c.Title)+len(c.Series)+len(c.Label) > 4096 || len(c.Kinds) != len(b.Episodes) || c.Position < 1 || c.Position > len(c.Order)+1 {
		return false
	}
	if _, err := time.Parse(time.DateOnly, c.Date); c.Date != "" && err != nil {
		return false
	}
	count := 0
	for i, k := range c.Kinds {
		switch k {
		case "body":
			count += b.Episodes[i].Characters
		case "skip", "frontmatter", "afterword":
		default:
			return false
		}
	}
	return count >= 20
}

func (s *Store) HasEPUB(hash string) (bool, error) {
	var found bool
	err := s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM volumes WHERE source_sha256=?)", hash).Scan(&found)
	return found, err
}

func ensureOrder(tx *sql.Tx, work int, expected []int) error {
	rows, err := tx.Query("SELECT id FROM volumes WHERE work_id=? ORDER BY position", work)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !slices.Equal(ids, expected) {
		return ErrChangedEPUB
	}
	return nil
}

// CommitEPUB publishes rows only after all referenced files have been written.
// Existing episodes only change sort_order. Their JSON and content hashes stay intact.
func (s *Store) CommitEPUB(ctx context.Context, f *os.File, b *epub.Book, c EPUBSelection) (string, error) {
	if !c.valid(b) {
		return "", ErrInvalidEPUB
	}
	digest := sha256.New()
	if _, err := io.Copy(digest, f); err != nil {
		return "", err
	}
	hash := hex.EncodeToString(digest.Sum(nil))
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var duplicate bool
	if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM volumes WHERE source_sha256=?)", hash).Scan(&duplicate); err != nil {
		return "", err
	}
	if duplicate {
		return "", ErrDuplicateEPUB
	}
	now := time.Now().UTC()
	stamp := now.Format(time.RFC3339Nano)
	key := c.SiteWorkID
	var work int
	var dir string
	if key == "" {
		key = rand.Text()
		dir = "works/epub/" + key
		err = tx.QueryRow(`INSERT INTO works(site,site_name,site_work_id,source_url,title,author,story,directory,fetched_at) VALUES('epub','EPUB',?,'',?,?,'',?,?) RETURNING id`, key, strings.TrimSpace(c.Series), b.Author, dir, stamp).Scan(&work)
	} else {
		err = tx.QueryRow("SELECT id,directory FROM works WHERE site='epub' AND site_work_id=?", key).Scan(&work, &dir)
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrChangedEPUB
		}
	}
	if err != nil {
		return "", err
	}
	if err = ensureOrder(tx, work, c.Order); err != nil {
		return "", err
	}
	if _, err = tx.Exec("UPDATE volumes SET position=position+1 WHERE work_id=? AND position>=?", work, c.Position); err != nil {
		return "", err
	}
	var id int
	err = tx.QueryRow(`INSERT INTO volumes(work_id,position,label,title,released_on,source_identifier,source_sha256,source_path,split_version,imported_at) VALUES(?,?,?,?,?,?,?,'',1,?) RETURNING id`, work, c.Position, c.Label, c.Title, c.Date, b.Identifier, hash, stamp).Scan(&id)
	if err != nil {
		return "", err
	}
	root := filepath.Join(s.rootDir, dir)
	// A random directory also isolates orphan files from an interrupted, rolled-back import.
	suffix := strconv.Itoa(id) + "-" + rand.Text()
	files := "volumes/" + suffix
	assets := "assets/volumes/" + suffix
	committed := false
	defer func() {
		if !committed {
			for _, p := range []string{files, assets} {
				os.RemoveAll(filepath.Join(root, p))
			}
		}
	}()
	for _, p := range []string{files, assets} {
		if err = os.MkdirAll(filepath.Join(root, p), 0700); err != nil {
			return "", err
		}
	}
	source := files + "/source.epub"
	if err = os.Link(f.Name(), filepath.Join(root, source)); err != nil {
		return "", err
	}
	if _, err = tx.Exec("UPDATE volumes SET source_path=? WHERE id=?", dir+"/"+source, id); err != nil {
		return "", err
	}
	for name, data := range b.Images {
		if err = os.WriteFile(filepath.Join(root, assets, name), data, 0600); err != nil {
			return "", err
		}
	}
	chapter := c.Title
	if c.Label != "" {
		chapter = c.Label + " ・ " + chapter
	}
	for i, ep := range b.Episodes {
		if c.Kinds[i] == "skip" {
			continue
		}
		if err = ctx.Err(); err != nil {
			return "", err
		}
		index := strconv.Itoa(id*10000 + i + 1)
		body := strings.ReplaceAll(ep.HTML, `<img src="`, `<img src="`+assets+"/")
		doc := model.CanonicalEpisode{SchemaVersion: canonicalEpisodeSchemaVersion, EpisodeID: index, SiteEpisodeID: index, DisplayIndex: index, Title: ep.Title, FetchedAt: now, Blocks: []model.BodyBlock{{Type: "title", Text: ep.Title}, {Type: "html", Section: "body", HTML: body}}}
		data, err := json.Marshal(doc)
		if err != nil {
			return "", err
		}
		path := files + "/" + index + ".json"
		if err = os.WriteFile(filepath.Join(root, path), data, 0600); err != nil {
			return "", err
		}
		_, err = tx.Exec(`INSERT INTO episodes(work_id,volume_id,kind,episode_id,site_episode_id,sort_order,display_index,title,chapter,subchapter,published_at,updated_at,body_path,raw_path,content_hash,fetched_at)
 VALUES(?,?,?,?,?,0,?,?,?,'',?,'',?,'',?,?)`, work, id, c.Kinds[i], index, index, index, ep.Title, chapter, c.Date, dir+"/"+path, fmt.Sprintf("%x", sha256.Sum256(data)), stamp)
		if err != nil {
			return "", err
		}
	}
	_, err = tx.Exec(`WITH ordered AS MATERIALIZED (SELECT e.episode_id,row_number() OVER (ORDER BY v.position,CAST(e.episode_id AS INTEGER)) AS n FROM episodes e JOIN volumes v ON e.volume_id=v.id WHERE e.work_id=?)
 UPDATE episodes SET sort_order=ordered.n FROM ordered WHERE episodes.work_id=? AND episodes.episode_id=ordered.episode_id`, work, work)
	if err != nil {
		return "", err
	}
	_, err = tx.Exec("UPDATE works SET fetched_at=?,updated_at=?,expected_episode_count=(SELECT count(*) FROM episodes WHERE work_id=?) WHERE id=?", stamp, stamp, work, work)
	if err != nil {
		return "", err
	}
	if err = tx.Commit(); err != nil {
		return "", err
	}
	committed = true
	return key, nil
}
