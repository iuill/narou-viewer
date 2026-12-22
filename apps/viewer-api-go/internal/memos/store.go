package memos

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/fsatomic"
	"narou-viewer/apps/viewer-api-go/internal/novelstate"
	"narou-viewer/apps/viewer-api-go/internal/state/schemaguard"
	"narou-viewer/apps/viewer-api-go/internal/state/yamlfile"

	"gopkg.in/yaml.v3"
)

const (
	MaxAssetBytes    = 10 << 20
	MaxBodyBytes     = 100 << 10
	MaxTitleBytes    = 1024
	MaxMemos         = 200
	MaxIllustrations = 200
)

var schema = schemaguard.Contract{
	ID: "VA-NOVEL-MEMOS", Path: "novel_memos/*.yaml",
	Current: 3, ReadableLegacy: []int{1, 2}, MissingPolicy: schemaguard.MissingReject,
}

var (
	novelIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,240}$`)
	assetPattern   = regexp.MustCompile(`[a-f0-9]{64}\.(png|jpg|webp|gif)`)
)

type Memo struct {
	VisibleFromEpisodeIndex string    `json:"visibleFromEpisodeIndex,omitempty" yaml:"visible_from_episode_index,omitempty"`
	ID                      string    `json:"id" yaml:"id"`
	Title                   string    `json:"title" yaml:"title"`
	Body                    string    `json:"body" yaml:"body"`
	CreatedAt               time.Time `json:"createdAt" yaml:"created_at"`
	UpdatedAt               time.Time `json:"updatedAt" yaml:"updated_at"`
	Version                 int       `json:"version" yaml:"version"`
	Source                  *Source   `json:"source,omitempty" yaml:"source,omitempty"`
}

func (m Memo) MarshalYAML() (any, error) {
	type memoFields Memo
	fields := memoFields(m)
	// Node.Encode parses its own YAML output, which can lose leading line breaks.
	fields.Title, fields.Body = "", ""
	var node yaml.Node
	if err := node.Encode(fields); err != nil {
		return nil, err
	}
	for index := 0; index < len(node.Content); index += 2 {
		key, value := node.Content[index], node.Content[index+1]
		switch key.Value {
		case "title":
			*value = yamlfile.TextNode(m.Title)
		case "body":
			*value = yamlfile.TextNode(m.Body)
		}
	}
	return &node, nil
}

type IllustrationPosition struct {
	BeforeBreak int    `json:"beforeBreak,omitempty" yaml:"before_break,omitempty"` // 1-based, zero means end of block.
	AfterBlock  int    `json:"afterBlock" yaml:"after_block"`
	ContentEtag string `json:"contentEtag" yaml:"content_etag"`
}

type Source struct {
	Position              *IllustrationPosition `json:"position,omitempty" yaml:"position,omitempty"`
	Summary               string                `json:"summary,omitempty" yaml:"summary,omitempty"`
	Scene                 string                `json:"scene,omitempty" yaml:"scene,omitempty"`
	SceneKey              string                `json:"-" yaml:"scene_key,omitempty"`
	AssetID               string                `json:"assetId,omitempty" yaml:"asset_id,omitempty"`
	Kind                  string                `json:"kind" yaml:"kind"`
	EpisodeIndex          *string               `json:"episodeIndex" yaml:"episode_index"`
	BoundaryEpisodeNumber int                   `json:"boundaryEpisodeNumber,omitempty" yaml:"boundary_episode_number,omitempty"`
}

type document struct {
	SchemaVersion int    `yaml:"schema_version"`
	NovelID       string `yaml:"novel_id"`
	Memos         []Memo `yaml:"memos"`
}

// Store operations take place under the caller's novelstate lock.
type Store struct {
	path   string
	assets string
	doc    document
}

func ValidNovelID(id string) bool { return novelIDPattern.MatchString(id) }

func Open(stateDir, novelID string) (*Store, error) {
	if !ValidNovelID(novelID) {
		return nil, errors.New("invalid novel ID")
	}
	s := &Store{
		path:   filepath.Join(stateDir, "novel_memos", novelID+".yaml"),
		assets: filepath.Join(stateDir, "novel_memo_assets", novelID),
		doc:    document{SchemaVersion: schema.Current, NovelID: novelID, Memos: []Memo{}},
	}
	// yaml.v3 reads legacy integer scalars into the string field without converting them to machine integers.
	_, err := yamlfile.ReadGuarded(s.path, schema, &s.doc)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if s.doc.NovelID != novelID {
		return nil, errors.New("memo document novel ID mismatch")
	}
	if s.doc.Memos == nil {
		s.doc.Memos = []Memo{}
	}
	return s, nil
}

func (s *Store) Memos() []Memo { return s.doc.Memos }

// Count by immutable provenance, even if an image link is edited out later.
func (s *Store) IllustrationCount() int {
	count := 0
	for _, item := range s.doc.Memos {
		if source := item.Source; source != nil && (source.Kind == "episode_illustration" || source.Kind == "episode_recap") {
			count++
		}
	}
	return count
}

func (s *Store) MemoLimitReached() bool {
	return len(s.doc.Memos)-s.IllustrationCount() >= MaxMemos
}

func (s *Store) Save(memos []Memo) error {
	previous := referencedAssets(s.doc.Memos)
	for id := range referencedAssets(memos) {
		delete(previous, id)
	}
	// Renew the grace period before publishing the document without these references.
	now := time.Now()
	for id := range previous {
		if err := os.Chtimes(filepath.Join(s.assets, id), now, now); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	next := s.doc
	next.SchemaVersion = schema.Current
	next.Memos = memos
	data, err := yaml.Marshal(next)
	if err != nil {
		return err
	}
	if err := ensureDir(filepath.Dir(s.path)); err != nil {
		return err
	}
	if err := fsatomic.WriteFile(s.path, data, 0o600); err != nil {
		return err
	}
	s.doc = next
	return nil
}

func ensureDir(path string) error {
	if err := os.MkdirAll(path, 0o700); err != nil {
		return err
	}
	return fsatomic.SyncParentDir(path)
}

func AssetMIME(id string) string {
	if assetPattern.FindString(id) != id || id == "" {
		return ""
	}
	switch filepath.Ext(id) {
	case ".png":
		return "image/png"
	case ".jpg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	default:
		return "image/gif"
	}
}

var ErrAssetType = errors.New("unsupported memo image format")

func (s *Store) PutAsset(data []byte, now time.Time) (string, error) {
	if len(data) > MaxAssetBytes {
		return "", errors.New("memo image exceeds size limit")
	}
	var ext string
	switch http.DetectContentType(data) {
	case "image/png":
		ext = "png"
	case "image/jpeg":
		ext = "jpg"
	case "image/webp":
		ext = "webp"
	case "image/gif":
		ext = "gif"
	default:
		return "", ErrAssetType
	}
	id := fmt.Sprintf("%x.%s", sha256.Sum256(data), ext)
	if err := ensureDir(filepath.Dir(s.assets)); err != nil {
		return "", err
	}
	if err := ensureDir(s.assets); err != nil {
		return "", err
	}
	path := filepath.Join(s.assets, id)
	if err := os.Chtimes(path, now, now); err == nil {
		return id, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return id, fsatomic.WriteFile(path, data, 0o600)
}

func (s *Store) OpenAsset(id string) (*os.File, error) {
	if AssetMIME(id) == "" {
		return nil, os.ErrNotExist
	}
	return os.Open(filepath.Join(s.assets, id))
}

func (s *Store) AssetCount() (int, error) {
	entries, err := s.assetEntries()
	return len(entries), err
}

func (s *Store) assetEntries() ([]os.DirEntry, error) {
	entries, err := os.ReadDir(s.assets)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return slices.DeleteFunc(entries, func(entry os.DirEntry) bool {
		return !entry.Type().IsRegular() || AssetMIME(entry.Name()) == ""
	}), err
}

func referencedAssets(memos []Memo) map[string]bool {
	// Keep literal IDs anywhere in a memo, including Markdown reference definitions.
	referenced := map[string]bool{}
	for _, memo := range memos {
		for _, id := range assetPattern.FindAllString(memo.Body, -1) {
			referenced[id] = true
		}
	}
	return referenced
}

func (s *Store) CollectOrphans(now time.Time) error {
	referenced := referencedAssets(s.doc.Memos)
	entries, err := s.assetEntries()
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if referenced[entry.Name()] {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if now.Sub(info.ModTime()) >= 24*time.Hour {
			if err := os.Remove(filepath.Join(s.assets, entry.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

func CollectAllOrphans(stateDir string, now time.Time) error {
	entries, err := os.ReadDir(filepath.Join(stateDir, "novel_memo_assets"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var result error
	for _, entry := range entries {
		id := entry.Name()
		if !entry.IsDir() || !ValidNovelID(id) {
			continue
		}
		result = errors.Join(result, novelstate.WithLock(id, func() error {
			s, err := Open(stateDir, id)
			if err != nil {
				return err
			}
			return s.CollectOrphans(now)
		}))
	}
	return result
}

func (s *Store) Prune() error {
	// Keep the memo document intact if asset cleanup cannot complete.
	if err := os.RemoveAll(s.assets); err != nil {
		return err
	}
	if err := os.Remove(s.path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return fsatomic.SyncParentDir(s.path)
}

func MemoIndex(memos []Memo, id string) int {
	return slices.IndexFunc(memos, func(memo Memo) bool { return memo.ID == strings.TrimSpace(id) })
}
