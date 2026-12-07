package worldmap

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/memos"
	"narou-viewer/apps/viewer-api-go/internal/state/schemaguard"
	"narou-viewer/apps/viewer-api-go/internal/state/yamlfile"

	"gopkg.in/yaml.v3"
)

const (
	specRunning   = "spec_running"
	promptRunning = "prompt_running"
	promptReady   = "prompt_ready"
	imagesRunning = "images_running"
	ready         = "ready"
	canceled      = "canceled"
	interrupted   = "interrupted"
	failed        = "failed"
)

type PromptVersion struct {
	Version int    `json:"version" yaml:"version"`
	Text    string `json:"text" yaml:"text"`
}

func (p PromptVersion) MarshalYAML() (any, error) {
	// Keep this YAML representation in sync with persisted fields added to PromptVersion.
	return struct {
		Version int       `yaml:"version"`
		Text    yaml.Node `yaml:"text"`
	}{Version: p.Version, Text: yamlfile.TextNode(p.Text)}, nil
}

type Candidate struct {
	ID            string    `json:"candidateId" yaml:"candidate_id"`
	Status        string    `json:"status" yaml:"status"`
	ModelID       string    `json:"modelId" yaml:"model_id"`
	PromptVersion int       `json:"promptVersion" yaml:"prompt_version"`
	MIME          string    `json:"-" yaml:"mime,omitempty"`
	CreatedAt     time.Time `json:"createdAt" yaml:"created_at"`
}

type Session struct {
	SchemaVersion  int             `json:"-" yaml:"schema_version"`
	ID             string          `json:"sessionId" yaml:"session_id"`
	NovelID        string          `json:"novelId" yaml:"novel_id"`
	Boundary       string          `json:"boundaryEpisodeIndex" yaml:"boundary_episode_index"`
	BoundaryNumber int             `json:"boundaryEpisodeNumber" yaml:"boundary_episode_number"`
	Status         string          `json:"status" yaml:"status"`
	StylePreset    string          `json:"stylePreset" yaml:"style_preset"`
	ModelID        string          `json:"modelId" yaml:"model_id"`
	CreatedAt      time.Time       `json:"createdAt" yaml:"created_at"`
	UpdatedAt      time.Time       `json:"updatedAt" yaml:"updated_at"`
	Spec           *Spec           `json:"spec,omitempty" yaml:"spec,omitempty"`
	Prompts        []PromptVersion `json:"prompts" yaml:"prompts"`
	Candidates     []Candidate     `json:"candidates,omitempty" yaml:"candidates,omitempty"`
	Error          string          `json:"error,omitempty" yaml:"error,omitempty"`
}

var schema = schemaguard.Contract{
	ID: "VA-WORLD-MAP-SESSIONS", Path: "world_map_sessions/*/*/session.yaml",
	Current: 2, ReadableLegacy: []int{1}, MissingPolicy: schemaguard.MissingReject,
}
var sessionID = regexp.MustCompile(`^map_[A-Z2-7]{26}$`)

func sessionRoot(stateDir, novelID string) string {
	return filepath.Join(stateDir, "world_map_sessions", novelID)
}

func sessionPath(stateDir, novelID, id string) string {
	return filepath.Join(sessionRoot(stateDir, novelID), id, "session.yaml")
}

func readSession(stateDir, novelID, id string) (Session, error) {
	var doc Session
	if !memos.ValidNovelID(novelID) || !sessionID.MatchString(id) {
		return doc, os.ErrNotExist
	}
	if _, err := yamlfile.ReadGuarded(sessionPath(stateDir, novelID, id), schema, &doc); err != nil {
		return doc, err
	}
	if doc.ID != id || doc.NovelID != novelID {
		return doc, errors.New("world map session ID mismatch")
	}
	return doc, nil
}

func writeSession(stateDir string, doc Session) error {
	if len(doc.Candidates) > 0 {
		doc.SchemaVersion = schema.Current
	}
	return yamlfile.WriteAtomicMode(sessionPath(stateDir, doc.NovelID, doc.ID), doc, 0o600)
}

func listSessions(stateDir, novelID string) ([]Session, error) {
	return readSessions(stateDir, novelID, nil)
}

func readSessions(stateDir, novelID string, onUnreadable func(sessionID string)) ([]Session, error) {
	docs := []Session{}
	if !memos.ValidNovelID(novelID) {
		return nil, os.ErrNotExist
	}
	items, err := os.ReadDir(sessionRoot(stateDir, novelID))
	if errors.Is(err, os.ErrNotExist) {
		return docs, nil
	}
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if !item.IsDir() || !sessionID.MatchString(item.Name()) {
			continue
		}
		doc, err := readSession(stateDir, novelID, item.Name())
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			if onUnreadable != nil {
				onUnreadable(item.Name())
				continue
			}
			return nil, err
		}
		docs = append(docs, doc)
	}
	sort.Slice(docs, func(i, j int) bool { return docs[i].CreatedAt.After(docs[j].CreatedAt) })
	return docs, nil
}

func PreflightPrune(stateDir, novelID string) error {
	_, err := listSessions(stateDir, novelID)
	return err
}

// Prune runs under the novel lock together with the other private state.
func Prune(stateDir, novelID string) error {
	if err := PreflightPrune(stateDir, novelID); err != nil {
		return err
	}
	return os.RemoveAll(sessionRoot(stateDir, novelID))
}
