package worldmap

import (
	"context"
	"crypto/rand"
	"errors"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/application/airuntime"
	"narou-viewer/apps/viewer-api-go/internal/fsatomic"
	"narou-viewer/apps/viewer-api-go/internal/memos"
	"narou-viewer/apps/viewer-api-go/internal/novelstate"
)

const sessionRetention = 30 * 24 * time.Hour

var (
	ErrImageModel = errors.New("AI 生成設定で画像生成モデルを設定してください。")
	ErrImageCount = errors.New("画像は一度に1〜4枚、1セッションで最大40枚まで生成できます。")
	candidateID   = regexp.MustCompile(`^image_[A-Z2-7]{26}$`)
)

type imageBatch struct {
	count, version int
	model          ai.OpenRouterConfig
}

func (b imageBatch) validate() error {
	if b.count < 1 || b.count > 4 {
		return ErrImageCount
	}
	if b.model.ModelID == "" {
		return ErrImageModel
	}
	return nil
}

func isRunning(status string) bool {
	return status == specRunning || status == promptRunning || status == imagesRunning
}

func closePending(doc *Session, status string) {
	for i := range doc.Candidates {
		if doc.Candidates[i].Status == "pending" {
			doc.Candidates[i].Status = status
		}
	}
}

func (s *Service) Active(novelID string) bool {
	_, active := s.active.Load(novelID)
	return active
}

func (s *Service) registerWorker(ctx context.Context, doc Session) context.Context {
	ctx, cancel := context.WithCancel(ctx)
	s.workers.Store(doc.ID, cancel)
	s.active.Store(doc.NovelID, doc.ID)
	return ctx
}

func (s *Service) releaseWorker(doc Session) {
	if cancel, found := s.workers.LoadAndDelete(doc.ID); found {
		cancel.(context.CancelFunc)()
	}
	s.active.CompareAndDelete(doc.NovelID, doc.ID)
}

func (s *Service) expired(doc Session) bool {
	active, _ := s.active.Load(doc.NovelID)
	return active != doc.ID && !doc.UpdatedAt.IsZero() && time.Since(doc.UpdatedAt) >= sessionRetention
}

func (s *Service) removeExpired(doc Session) error {
	if err := os.RemoveAll(filepath.Dir(sessionPath(s.stateDir, doc.NovelID, doc.ID))); err != nil {
		return err
	}
	return os.ErrNotExist
}

func (s *Service) StartImages(workerCtx context.Context, novelID, id string, count, version int) (Session, error) {
	config, err := s.assistant.ResolveConfig()
	if err != nil {
		return Session{}, err
	}
	if config == nil {
		return Session{}, ErrImageModel
	}
	batch := imageBatch{count: count, version: version, model: airuntime.ImageConfig(config)}
	if err := batch.validate(); err != nil {
		return Session{}, err
	}
	var doc Session
	var ctx context.Context
	err = novelstate.WithLock(novelID, func() error {
		if _, active := s.active.Load(novelID); active {
			return ErrBusy
		}
		var err error
		doc, err = readSession(s.stateDir, novelID, id)
		if err != nil {
			return err
		}
		if s.expired(doc) {
			return s.removeExpired(doc)
		}
		closePending(&doc, interrupted)
		if err := queueImages(&doc, batch); err != nil {
			return err
		}
		if err := writeSession(s.stateDir, doc); err != nil {
			return err
		}
		ctx = s.registerWorker(workerCtx, doc)
		return nil
	})
	if err == nil {
		go func() {
			defer s.releaseWorker(doc)
			s.runImages(ctx, doc, batch)
		}()
	}
	return doc, err
}

func queueImages(doc *Session, batch imageBatch) error {
	if len(doc.Candidates)+batch.count > 40 {
		return ErrImageCount
	}
	if batch.version < 1 || batch.version > len(doc.Prompts) {
		return ErrBusy
	}
	now := time.Now().UTC()
	doc.Status, doc.Error, doc.UpdatedAt = imagesRunning, "", now
	for range batch.count {
		doc.Candidates = append(doc.Candidates, Candidate{ID: "image_" + rand.Text(), Status: "pending",
			ModelID: batch.model.ModelID, PromptVersion: batch.version, CreatedAt: now})
	}
	return nil
}

func (s *Service) runImages(ctx context.Context, doc Session, batch imageBatch) {
	for _, candidate := range doc.Candidates[len(doc.Candidates)-batch.count:] {
		if ctx.Err() != nil {
			return
		}
		started := time.Now()
		image, err := ai.GenerateOpenRouterImage(ctx, batch.model, doc.Prompts[batch.version-1].Text, "")
		if !s.finishImage(doc, candidate, started, image, err) {
			return
		}
	}
}

func (s *Service) finishImage(doc Session, candidate Candidate, started time.Time, image ai.GeneratedImage, generationErr error) bool {
	stopped := false
	err := novelstate.WithLock(doc.NovelID, func() error {
		current, err := readSession(s.stateDir, doc.NovelID, doc.ID)
		if err != nil {
			return err
		}
		index := slices.IndexFunc(current.Candidates, func(item Candidate) bool { return item.ID == candidate.ID })
		if index < 0 {
			return os.ErrNotExist
		}
		stopped = current.Status != imagesRunning
		doc.ModelID = candidate.ModelID
		usage := stageUsage(doc, ai.FeatureWorldMapImage, started, image.Usage, 0)
		usage.RunID = candidate.ID
		usage.Status = failed
		usage.RequestCount = 1
		if generationErr == nil {
			usage.Status = "completed"
		}
		if err := ai.SaveUsageRun(s.usageDB, usage); err != nil {
			log.Print("world map image usage: save failed")
		}
		if stopped {
			return nil
		}
		current.Candidates[index].Status = failed
		if generationErr == nil {
			path := candidatePath(s.stateDir, current, candidate.ID)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				return err
			}
			if err := fsatomic.WriteFile(path, image.Bytes, 0o600); err != nil {
				return err
			}
			current.Candidates[index].MIME = image.MIME
			current.Candidates[index].Status = ready
		}
		current.UpdatedAt = time.Now().UTC()
		if !slices.ContainsFunc(current.Candidates, func(item Candidate) bool { return item.Status == "pending" }) {
			current.Status = ready
			if !slices.ContainsFunc(current.Candidates, func(item Candidate) bool { return item.Status == ready }) {
				current.Status, current.Error = failed, "地図画像を生成できませんでした。"
			}
		}
		return writeSession(s.stateDir, current)
	})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Print("world map image: state save failed")
	}
	return err == nil && !stopped
}

func candidatePath(stateDir string, doc Session, id string) string {
	return filepath.Join(filepath.Dir(sessionPath(stateDir, doc.NovelID, doc.ID)), "candidates", id)
}

func (s *Service) Cancel(novelID, id string) (Session, error) {
	var doc Session
	err := novelstate.WithLock(novelID, func() error {
		var err error
		doc, err = readSession(s.stateDir, novelID, id)
		if err != nil {
			return err
		}
		cancel, active := s.workers.Load(id)
		if !active || !isRunning(doc.Status) {
			return ErrBusy
		}
		doc.Status, doc.Error, doc.UpdatedAt = canceled, "", time.Now().UTC()
		closePending(&doc, canceled)
		if err := writeSession(s.stateDir, doc); err != nil {
			return err
		}
		cancel.(context.CancelFunc)()
		return nil
	})
	return doc, err
}

func (s *Service) Delete(novelID, id string) error {
	return novelstate.WithLock(novelID, func() error {
		doc, err := readSession(s.stateDir, novelID, id)
		if err != nil {
			return err
		}
		if active, _ := s.active.Load(novelID); active == id {
			return ErrBusy
		}
		return os.RemoveAll(filepath.Dir(sessionPath(s.stateDir, doc.NovelID, id)))
	})
}

// RunRetention removes expired artifacts under each work's state lock.
func (s *Service) RunRetention(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if err := s.pruneExpired(ctx); err != nil && ctx.Err() == nil {
			log.Print("world map sessions: retention check failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) pruneExpired(ctx context.Context) error {
	entries, err := os.ReadDir(filepath.Join(s.stateDir, "world_map_sessions"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var failures error
	for _, dir := range entries {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if dir.IsDir() && memos.ValidNovelID(dir.Name()) {
			_, err := s.List(dir.Name())
			failures = errors.Join(failures, err)
		}
	}
	return failures
}
