package httpapi

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/memos"
	"narou-viewer/apps/viewer-api-go/internal/novelstate"
)

type memoInput struct {
	VisibleFromEpisodeIndex json.RawMessage  `json:"visibleFromEpisodeIndex"`
	Title                   string           `json:"title"`
	Body                    string           `json:"body"`
	ExpectedVersion         *int             `json:"expectedVersion"`
	Source                  *memoSourceInput `json:"source"`
}

// Accept numeric IDs from older clients without decoding them through a float.
type memoSourceInput struct {
	memos.Source
	EpisodeIndex json.RawMessage `json:"episodeIndex"`
}

func (input *memoSourceInput) memoSource() (*memos.Source, bool) {
	if input == nil {
		return nil, true
	}
	var episode string
	if err := json.Unmarshal(input.EpisodeIndex, &episode); err != nil {
		episode = string(input.EpisodeIndex)
	}
	if (input.Kind != "episode_asset" && input.Kind != "world_map") || !isDigits(episode) {
		return nil, false
	}
	source := input.Source
	source.EpisodeIndex = &episode
	return &source, true
}

func (s *Server) handleMemoRoute(w http.ResponseWriter, r *http.Request, novelID string, parts []string) {
	if !memos.ValidNovelID(novelID) || s.library == nil {
		writeError(w, http.StatusNotFound, "Novel not found.")
		return
	}
	var data []byte
	var file *os.File
	assetRoute := parts[0] == "memo-assets"
	copyEpisodeAsset := assetRoute && len(parts) == 2 && parts[1] == "from-episode-asset"
	if copyEpisodeAsset {
		if !methodOnly(w, r, http.MethodPost) {
			return
		}
		var ok bool
		data, ok = s.readEpisodeMemoAsset(w, r, novelID)
		if !ok {
			return
		}
	} else if assetRoute && len(parts) == 1 && r.Method == http.MethodPost {
		var ok bool
		data, ok = readMemoAsset(w, r)
		if !ok {
			return
		}
	}
	err := novelstate.WithLock(novelID, func() error {
		work, found, err := s.library.FindWork(novelID)
		if err != nil {
			return err
		}
		if !found || library.NovelID(work) != novelID {
			writeError(w, http.StatusNotFound, "Novel not found.")
			return nil
		}
		db, err := memos.Open(s.stateDir(), novelID)
		if err != nil {
			return err
		}
		if assetRoute {
			if copyEpisodeAsset {
				return saveMemoAsset(w, db, data)
			}
			file, err = handleMemoAssets(w, r, db, parts[1:], data)
			return err
		}
		w.Header().Set("Cache-Control", "no-store")
		return handleMemos(w, r, db, parts[1:])
	})
	if err != nil {
		writeResult(w, nil, err)
	}
	if file != nil {
		defer file.Close()
		serveMemoAsset(w, r, parts[1], file)
	}
}

func handleMemos(w http.ResponseWriter, r *http.Request, db *memos.Store, parts []string) error {
	items := slices.Clone(db.Memos())
	switch {
	case len(parts) == 0 && r.Method == http.MethodGet:
		count, err := db.AssetCount()
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, map[string]any{"memos": items, "memoCount": len(items), "assetCount": count})
		return nil
	case len(parts) == 1 && parts[0] == "order":
		if methodOnly(w, r, http.MethodPut) {
			return reorderMemos(w, r, db)
		}
		return nil
	case len(parts) == 0:
		if !methodOnly(w, r, http.MethodPost) {
			return nil
		}
	case len(parts) == 1 && parts[0] != "":
		if !methodOnly(w, r, http.MethodPut, http.MethodDelete) {
			return nil
		}
	default:
		writeError(w, http.StatusNotFound, "Not found.")
		return nil
	}

	r.Body = http.MaxBytesReader(w, r.Body, 8*memos.MaxBodyBytes)
	input, ok := decodeJSONOrBadRequest[memoInput](w, r)
	if !ok {
		return nil
	}
	now := time.Now().UTC()
	var memo memos.Memo
	status := http.StatusOK
	if len(parts) == 1 {
		if input.ExpectedVersion == nil || *input.ExpectedVersion < 1 {
			writeError(w, http.StatusBadRequest, "expectedVersion is required.")
			return nil
		}
		index := memos.MemoIndex(items, parts[0])
		if index < 0 {
			writeError(w, http.StatusNotFound, "Memo not found.")
			return nil
		}
		memo = items[index]
		if memo.Version != *input.ExpectedVersion {
			writeAPIError(w, http.StatusConflict, "MEMO_VERSION_CONFLICT", "Memo has changed.", map[string]any{"current": memo})
			return nil
		}
		if r.Method == http.MethodDelete {
			if err := saveMemos(db, slices.Delete(items, index, index+1), now); err != nil {
				return err
			}
			w.WriteHeader(http.StatusNoContent)
			return nil
		}
	} else {
		if db.MemoLimitReached() {
			writeError(w, http.StatusUnprocessableEntity, "通常の作品メモは1作品につき200件までです。")
			return nil
		}
		source, valid := input.Source.memoSource()
		if !valid {
			writeError(w, http.StatusUnprocessableEntity, "Invalid memo source.")
			return nil
		}
		memo = memos.Memo{ID: "memo_" + rand.Text(), CreatedAt: now, Source: source}
		status = http.StatusCreated
	}
	if len(input.Title) > memos.MaxTitleBytes || len(input.Body) > memos.MaxBodyBytes {
		writeError(w, http.StatusUnprocessableEntity, "Memo title or body is too large.")
		return nil
	}
	// An older client that omits the field must preserve a saved boundary.
	if raw := input.VisibleFromEpisodeIndex; raw != nil {
		var index *string
		if json.Unmarshal(raw, &index) != nil || (index != nil && (!isDigits(*index) || len(*index) > 64)) {
			writeError(w, http.StatusUnprocessableEntity, "Invalid visibleFromEpisodeIndex.")
			return nil
		}
		memo.VisibleFromEpisodeIndex = ""
		if index != nil {
			memo.VisibleFromEpisodeIndex = *index
		}
	}
	memo.Title, memo.Body = input.Title, input.Body
	memo.UpdatedAt = now
	memo.Version++
	if status == http.StatusCreated {
		items = append(items, memo)
	} else {
		items[memos.MemoIndex(items, memo.ID)] = memo
	}
	if err := saveMemos(db, items, now); err != nil {
		return err
	}
	writeJSON(w, status, memo)
	return nil
}

func reorderMemos(w http.ResponseWriter, r *http.Request, db *memos.Store) error {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	input, ok := decodeJSONOrBadRequest[struct {
		IDs []string `json:"memoIds"`
	}](w, r)
	if !ok {
		return nil
	}
	items := db.Memos()
	remaining := make(map[string]memos.Memo, len(items))
	for _, item := range items {
		remaining[item.ID] = item
	}
	ordered := make([]memos.Memo, 0, len(items))
	for _, id := range input.IDs {
		item, found := remaining[id]
		if !found {
			break
		}
		ordered = append(ordered, item)
		delete(remaining, id)
	}
	if len(ordered) != len(items) || len(input.IDs) != len(items) {
		writeError(w, http.StatusConflict, "Memo order must contain each current memo once.")
		return nil
	}
	if err := saveMemos(db, ordered, time.Now()); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func saveMemos(db *memos.Store, items []memos.Memo, now time.Time) error {
	if err := db.Save(items); err != nil {
		return err
	}
	if err := db.CollectOrphans(now); err != nil {
		log.Printf("collect memo images: %v", err)
	}
	return nil
}

func handleMemoAssets(w http.ResponseWriter, r *http.Request, db *memos.Store, parts []string, data []byte) (*os.File, error) {
	if len(parts) == 1 {
		if !methodOnly(w, r, http.MethodGet, http.MethodHead) {
			return nil, nil
		}
		id := parts[0]
		file, err := db.OpenAsset(id)
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, "Memo image not found.")
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return file, nil
	}
	if len(parts) != 0 {
		writeError(w, http.StatusNotFound, "Not found.")
		return nil, nil
	}
	if !methodOnly(w, r, http.MethodPost) {
		return nil, nil
	}
	return nil, saveMemoAsset(w, db, data)
}

func saveMemoAsset(w http.ResponseWriter, db *memos.Store, data []byte) error {
	id, err := db.PutAsset(data, time.Now())
	if errors.Is(err, memos.ErrAssetType) {
		writeError(w, http.StatusUnsupportedMediaType, "Only PNG, JPEG, WebP and GIF images are supported.")
		return nil
	}
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, map[string]string{"assetId": id})
	return nil
}

func serveMemoAsset(w http.ResponseWriter, r *http.Request, id string, file *os.File) {
	w.Header().Set("Content-Type", memos.AssetMIME(id))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	w.Header().Set("ETag", `"`+strings.SplitN(id, ".", 2)[0]+`"`)
	http.ServeContent(w, r, id, time.Time{}, file)
}

func readMemoAsset(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, memos.MaxAssetBytes+(64<<10))
	reader, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusUnsupportedMediaType, "Expected multipart image upload.")
		return nil, false
	}
	part, err := reader.NextPart()
	if err != nil || part.FormName() != "file" || part.FileName() == "" {
		writeError(w, http.StatusBadRequest, "Expected a file part.")
		return nil, false
	}
	data, err := io.ReadAll(io.LimitReader(part, memos.MaxAssetBytes+1))
	var tooLarge *http.MaxBytesError
	if len(data) > memos.MaxAssetBytes || errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "Memo image is too large.")
		return nil, false
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "Could not read image upload.")
		return nil, false
	}
	return data, true
}

func (s *Server) readEpisodeMemoAsset(w http.ResponseWriter, r *http.Request, novelID string) ([]byte, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	input, ok := decodeJSONOrBadRequest[struct {
		EpisodeIndex string `json:"episodeIndex"`
		ImageURL     string `json:"imageUrl"`
	}](w, r)
	if !ok {
		return nil, false
	}
	if !isDigits(input.EpisodeIndex) || input.ImageURL == "" {
		writeError(w, http.StatusBadRequest, "episodeIndex and imageUrl are required.")
		return nil, false
	}
	asset, err := s.library.GetEpisodeAsset(r.Context(), novelID, input.EpisodeIndex, input.ImageURL)
	if err != nil {
		writeResult(w, nil, err)
		return nil, false
	}
	if asset == nil {
		writeError(w, http.StatusNotFound, "Episode image not found.")
		return nil, false
	}
	file, err := os.Open(asset.FilePath)
	if errors.Is(err, os.ErrNotExist) {
		writeError(w, http.StatusNotFound, "Episode image not found.")
		return nil, false
	}
	if err != nil {
		writeResult(w, nil, err)
		return nil, false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, memos.MaxAssetBytes+1))
	if err != nil {
		writeResult(w, nil, err)
		return nil, false
	}
	if len(data) > memos.MaxAssetBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "Memo image is too large.")
		return nil, false
	}
	return data, true
}
