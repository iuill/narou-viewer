package checkpointstore

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/fsatomic"
	"narou-viewer/apps/viewer-api-go/internal/state/filequarantine"
	"narou-viewer/apps/viewer-api-go/internal/state/safefile"
	"narou-viewer/apps/viewer-api-go/internal/state/schemaguard"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

const SchemaVersion = 5

var SchemaContract = schemaguard.Contract{
	ID:            "VA-EXTRACTION-CHECKPOINT",
	Path:          "extraction_jobs/checkpoints/*.json",
	Current:       SchemaVersion,
	MissingPolicy: schemaguard.MissingReject,
}

type IncompatibleError struct {
	Path            string
	QuarantinedPath string
	Reason          string
	Err             error
}

func (e *IncompatibleError) Error() string {
	message := fmt.Sprintf("extraction checkpoint is incompatible and was quarantined: %s", e.Path)
	if e.Reason != "" {
		message += ": " + e.Reason
	}
	return message
}

func (e *IncompatibleError) Unwrap() error {
	return e.Err
}

func IsIncompatible(err error) bool {
	var incompatible *IncompatibleError
	return errors.As(err, &incompatible)
}

type Checkpoint struct {
	SchemaVersion             int                                      `json:"schemaVersion"`
	NovelID                   string                                   `json:"novelId"`
	UpToEpisodeIndex          string                                   `json:"upToEpisodeIndex"`
	GenerationFingerprint     string                                   `json:"generationFingerprint,omitempty"`
	ProcessedEpisodeIndexes   []string                                 `json:"processedEpisodeIndexes"`
	ProcessedBatchIndexes     []int                                    `json:"processedBatchIndexes,omitempty"`
	Characters                []characters.GeneratedCharacter          `json:"characters"`
	Terms                     []terms.GeneratedTerm                    `json:"terms"`
	PendingUnresolvedMentions []characters.GeneratedUnresolvedMention  `json:"pendingUnresolvedMentions,omitempty"`
	IssuedCharacterIDs        []string                                 `json:"issuedCharacterIds,omitempty"`
	RetiredCharacterIDs       []characters.GeneratedRetiredCharacterID `json:"retiredCharacterIds,omitempty"`
	IdentityMergeEvents       []characters.GeneratedIdentityMergeEvent `json:"identityMergeEvents,omitempty"`
	NextCharacterOrdinal      int                                      `json:"nextCharacterOrdinal,omitempty"`
	ParallelStrategy          string                                   `json:"parallelStrategy,omitempty"`
	ParallelBatchResults      []ParallelBatchResult                    `json:"parallelBatchResults,omitempty"`
	UpdatedAt                 string                                   `json:"updatedAt"`
}

type ParallelBatchResult struct {
	Stage            string                  `json:"stage"`
	BatchIndex       int                     `json:"batchIndex"`
	BatchFingerprint string                  `json:"batchFingerprint"`
	EpisodeIndexes   []string                `json:"episodeIndexes"`
	Delta            ParallelCheckpointDelta `json:"delta"`
	CompletedAt      string                  `json:"completedAt"`
}

type ParallelCheckpointDelta struct {
	NewCharacters      []characters.GeneratedCharacter `json:"newCharacters,omitempty"`
	CharacterUpdates   []characters.GeneratedCharacter `json:"characterUpdates,omitempty"`
	MergeProposals     []ParallelMergeProposal         `json:"mergeProposals,omitempty"`
	UnresolvedMentions []ParallelUnresolvedMention     `json:"unresolvedMentions,omitempty"`
	Terms              []terms.GeneratedTerm           `json:"terms,omitempty"`
}

type ParallelMergeProposal struct {
	SourceCharacterID     string  `json:"sourceCharacterId"`
	TargetCharacterID     string  `json:"targetCharacterId"`
	Confidence            float64 `json:"confidence"`
	Reason                string  `json:"reason"`
	EffectiveEpisodeIndex string  `json:"effectiveEpisodeIndex,omitempty"`
}

type ParallelUnresolvedMention struct {
	Mention      string `json:"mention"`
	EpisodeIndex string `json:"episodeIndex"`
	Reason       string `json:"reason"`
}

type FileStore struct {
	stateDir string
}

func NewFileStore(stateDir string) FileStore {
	return FileStore{stateDir: stateDir}
}

func (s FileStore) Path(novelID string, upToEpisodeIndex string) string {
	sum := sha1.Sum([]byte(novelID + "\x00" + upToEpisodeIndex))
	name := "extraction-" + hex.EncodeToString(sum[:]) + ".json"
	return filepath.Join(s.stateDir, "extraction_jobs", "checkpoints", name)
}

func (s FileStore) Load(novelID string, upToEpisodeIndex string) (Checkpoint, error) {
	path := s.Path(novelID, upToEpisodeIndex)
	checkpoint, err := readCheckpointFile(path)
	found := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Checkpoint{}, err
	}
	batches, err := parallelBatchPaths(path)
	if err != nil {
		return Checkpoint{}, err
	}
	for _, batchPath := range batches {
		shard, err := readCheckpointFile(batchPath)
		if err != nil {
			// Do not report an absent checkpoint if a discovered shard disappears.
			if errors.Is(err, os.ErrNotExist) {
				return Checkpoint{}, malformedParallelBatch()
			}
			return Checkpoint{}, fmt.Errorf("read parallel checkpoint shard %s: %w", batchPath, err)
		}
		if len(shard.ParallelBatchResults) != 1 || shard.ParallelStrategy == "" || shard.GenerationFingerprint == "" ||
			shard.NovelID != novelID || shard.UpToEpisodeIndex != upToEpisodeIndex ||
			batchPath != parallelBatchPath(path, shard.ParallelBatchResults[0].BatchIndex) {
			return Checkpoint{}, malformedParallelBatch()
		}
		result := shard.ParallelBatchResults[0]
		if !found {
			checkpoint = shard
			checkpoint.ParallelBatchResults = nil
			found = true
		}
		if shard.ParallelStrategy != checkpoint.ParallelStrategy || shard.GenerationFingerprint != checkpoint.GenerationFingerprint ||
			shard.NovelID != checkpoint.NovelID || shard.UpToEpisodeIndex != checkpoint.UpToEpisodeIndex {
			return Checkpoint{}, malformedParallelBatch()
		}
		if shard.UpdatedAt > checkpoint.UpdatedAt {
			checkpoint.UpdatedAt = shard.UpdatedAt
		}
		checkpoint.ParallelBatchResults = append(checkpoint.ParallelBatchResults, result)
	}
	if !found {
		return Checkpoint{}, os.ErrNotExist
	}
	return checkpoint, nil
}

func malformedParallelBatch() error {
	_, err := schemaguard.Malformed(SchemaContract, errors.New("inconsistent parallel checkpoint shard"))
	return err
}

func readCheckpointFile(path string) (Checkpoint, error) {
	raw, err := safefile.ReadRegular(path, safefile.MaxCanonicalStateBytes)
	if err != nil {
		return Checkpoint{}, err
	}
	if _, err := schemaguard.CheckJSON(raw, SchemaContract); err != nil {
		return Checkpoint{}, err
	}
	var checkpoint Checkpoint
	if err := json.Unmarshal(raw, &checkpoint); err != nil {
		_, malformedErr := schemaguard.Malformed(SchemaContract, err)
		return Checkpoint{}, malformedErr
	}
	return checkpoint, nil
}

func parallelBatchPaths(path string) ([]string, error) {
	dir := filepath.Dir(path)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	prefix := strings.TrimSuffix(filepath.Base(path), ".json") + "-batch-"
	var paths []string
	for _, entry := range entries {
		if name := entry.Name(); strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".json") {
			paths = append(paths, filepath.Join(dir, name))
		}
	}
	return paths, nil
}

func parallelBatchPath(path string, index int) string {
	return strings.TrimSuffix(path, ".json") + fmt.Sprintf("-batch-%09d.json", index)
}

// SaveParallelBatch writes only the new delta. Each shard carries the target
// and fingerprint so recovery and pruning never depend on a separate manifest.
func (s FileStore) SaveParallelBatch(novelID, upToEpisodeIndex, fingerprint, strategy string, result ParallelBatchResult) error {
	if fingerprint == "" || strategy == "" || result.BatchIndex < 1 || result.Stage == "" {
		return malformedParallelBatch()
	}
	checkpoint := Checkpoint{
		SchemaVersion: SchemaVersion, NovelID: novelID, UpToEpisodeIndex: upToEpisodeIndex,
		GenerationFingerprint: fingerprint, ParallelStrategy: strategy,
		ParallelBatchResults: []ParallelBatchResult{result}, UpdatedAt: result.CompletedAt,
	}
	path := parallelBatchPath(s.Path(novelID, upToEpisodeIndex), result.BatchIndex)
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("parallel checkpoint batch %d already exists", result.BatchIndex)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(checkpoint)
	if err != nil {
		return err
	}
	return fsatomic.WriteFile(path, raw, 0o600)
}

func (s FileStore) Save(novelID string, upToEpisodeIndex string, checkpoint Checkpoint) error {
	path := s.Path(novelID, upToEpisodeIndex)
	if _, err := os.Stat(path); err == nil {
		if _, err := readCheckpointFile(path); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	checkpoint.SchemaVersion = SchemaVersion
	checkpoint.NovelID = novelID
	checkpoint.UpToEpisodeIndex = upToEpisodeIndex
	raw, err := json.MarshalIndent(checkpoint, "", "  ")
	if err != nil {
		return err
	}
	return fsatomic.WriteFile(path, raw, 0o600)
}

func (s FileStore) Quarantine(novelID string, upToEpisodeIndex string, reason string, cause error) error {
	path := s.Path(novelID, upToEpisodeIndex)
	paths, err := checkpointPaths(path)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return os.ErrNotExist
	}
	var quarantinedPath string
	for _, current := range paths {
		moved, err := filequarantine.Move(current, "unsupported")
		if err != nil {
			return err
		}
		if quarantinedPath == "" {
			quarantinedPath = moved
		}
	}
	return &IncompatibleError{
		Path:            path,
		QuarantinedPath: quarantinedPath,
		Reason:          reason,
		Err:             cause,
	}
}

func (s FileStore) Delete(novelID string, upToEpisodeIndex string) error {
	paths, err := checkpointPaths(s.Path(novelID, upToEpisodeIndex))
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return os.ErrNotExist
	}
	for _, path := range paths {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (s FileStore) Exists(novelID string, upToEpisodeIndex string) bool {
	path := s.Path(novelID, upToEpisodeIndex)
	if _, err := os.Lstat(path); err == nil {
		return true
	}
	paths, err := parallelBatchPaths(path)
	return err == nil && len(paths) > 0
}

func checkpointPaths(path string) ([]string, error) {
	batches, err := parallelBatchPaths(path)
	if err != nil {
		return nil, err
	}
	if _, err := os.Lstat(path); err == nil {
		return append([]string{path}, batches...), nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return batches, nil
}
