package jumphistory

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/state/schemaguard"
	"narou-viewer/apps/viewer-api-go/internal/state/yamlfile"
)

const limit = 10

var schemaContract = schemaguard.Contract{
	ID: "VA-JUMP-HISTORY", Path: "reader_jump_history.yaml", Current: 1,
	MissingPolicy: schemaguard.MissingReject,
}

type Location struct {
	EpisodeIndex string `json:"episodeIndex" yaml:"episode_index"`
	Position     int    `json:"position" yaml:"position"`
}

type Entry struct {
	Location  `yaml:",inline"`
	CreatedAt time.Time `json:"createdAt" yaml:"created_at"`
}

type Repository struct {
	path string
}

type document struct {
	SchemaVersion int                `yaml:"schema_version"`
	Novels        map[string][]Entry `yaml:"novels"`
}

// The state store serializes all reads and writes to this repository.
func NewRepository(stateDir string) *Repository {
	return &Repository{path: filepath.Join(stateDir, schemaContract.Path)}
}

func (r *Repository) read() (document, error) {
	var doc document
	_, err := yamlfile.ReadGuarded(r.path, schemaContract, &doc)
	if errors.Is(err, os.ErrNotExist) {
		return document{SchemaVersion: schemaContract.Current}, nil
	}
	return doc, err
}

func (r *Repository) List(novelID string) ([]Entry, error) {
	doc, err := r.read()
	if err != nil {
		return nil, err
	}
	return append([]Entry{}, doc.Novels[novelID]...), nil
}

func (r *Repository) Append(novelID string, location Location) error {
	doc, err := r.read()
	if err != nil {
		return err
	}
	if doc.Novels == nil {
		doc.Novels = make(map[string][]Entry)
	}
	history := doc.Novels[novelID]
	if len(history) > 0 && history[0].Location == location {
		return nil
	}
	entries := append([]Entry{{Location: location, CreatedAt: time.Now().UTC()}}, history...)
	doc.Novels[novelID] = entries[:min(len(entries), limit)]
	return yamlfile.WriteAtomic(r.path, doc)
}

func (r *Repository) Prune(novelID string) error {
	doc, err := r.read()
	if err != nil {
		return err
	}
	if _, exists := doc.Novels[novelID]; !exists {
		return nil
	}
	delete(doc.Novels, novelID)
	return yamlfile.WriteAtomic(r.path, doc)
}
