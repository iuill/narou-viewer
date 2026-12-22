package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"narou-viewer/services/novel-fetcher/internal/epub"
	"narou-viewer/services/novel-fetcher/internal/storage"
)

var importName = regexp.MustCompile("^[A-Za-z0-9]{26}$")

func (a *App) expireImports(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	dir := a.store.ImportDir()
	for {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if !importName.MatchString(e.Name()) {
				continue
			}
			if info, err := e.Info(); err == nil && time.Since(info.ModTime()) >= 24*time.Hour {
				os.Remove(filepath.Join(dir, e.Name()))
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a *App) withImportLock(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.importMu.TryLock() {
			writeError(w, 409, "別の EPUB を処理中です")
			return
		}
		defer a.importMu.Unlock()
		if id := r.PathValue("id"); id != "" && !importName.MatchString(id) {
			writeError(w, 400, "不正な取り込み ID です")
			return
		}
		next(w, r)
	}
}

func (a *App) cancelEPUB(w http.ResponseWriter, r *http.Request) {
	path := filepath.Join(a.store.ImportDir(), r.PathValue("id"))
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		writeError(w, 500, "一時ファイルを削除できません")
		return
	}
	w.WriteHeader(204)
}

func (a *App) previewEPUB(w http.ResponseWriter, r *http.Request) {
	dir := a.store.ImportDir()
	id := rand.Text()
	path := filepath.Join(dir, id)
	if os.MkdirAll(dir, 0700) != nil {
		writeError(w, 500, "一時領域を作成できません")
		return
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		writeError(w, 500, "一時ファイルを作成できません")
		return
	}
	keep := false
	defer func() {
		file.Close()
		if !keep {
			os.Remove(path)
		}
	}()
	digest := sha256.New()
	size, err := io.Copy(io.MultiWriter(file, digest), http.MaxBytesReader(w, r.Body, epub.MaxUpload))
	if err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			writeError(w, 413, "EPUB が 200 MiB を超えています")
		} else {
			writeError(w, 500, "EPUB を保存できません")
		}
		return
	}
	book, err := epub.Preview(file, size)
	if err != nil {
		writeError(w, 422, err.Error())
		return
	}
	replacement, mappingChanged, err := a.store.EPUBReplacement(hex.EncodeToString(digest.Sum(nil)), book)
	if err != nil {
		writeError(w, 500, "取り込み履歴を確認できません")
		return
	}
	volumes, err := a.store.Volumes()
	if err != nil {
		writeError(w, 500, "巻を読み込めません")
		return
	}
	keep = true
	writeJSON(w, 200, map[string]any{"importId": id, "replacementVolumeId": replacement, "chapterMappingChanged": mappingChanged, "book": book, "volumes": volumes})
}

func (a *App) listVolumes(w http.ResponseWriter, r *http.Request) {
	volumes, err := a.store.Volumes()
	if err != nil {
		writeError(w, 500, "巻を読み込めません")
		return
	}
	writeJSON(w, 200, map[string]any{"volumes": volumes})
}

func (a *App) changeVolume(w http.ResponseWriter, r *http.Request) {
	var c storage.VolumeChange
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&c) != nil {
		writeError(w, 400, "入力が不正です")
		return
	}
	writeVolumeResult(w, c.SiteWorkID, a.store.ChangeVolume(r.Context(), c))
}

func (a *App) commitEPUB(w http.ResponseWriter, r *http.Request) {
	path := filepath.Join(a.store.ImportDir(), r.PathValue("id"))
	var selection storage.EPUBSelection
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&selection) != nil {
		writeError(w, 400, "入力が不正です")
		return
	}
	file, err := os.Open(path)
	if err != nil {
		writeError(w, 404, "もう一度 EPUB を選択してください")
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || time.Since(info.ModTime()) >= 24*time.Hour {
		writeError(w, 410, "プレビューの有効期限が切れました")
		return
	}
	book, err := epub.Parse(file, info.Size())
	if err != nil {
		writeError(w, 422, err.Error())
		return
	}
	key, err := a.store.CommitEPUB(r.Context(), file, book, selection)
	if err == nil {
		os.Remove(path)
	}
	writeVolumeResult(w, key, err)
}

func writeVolumeResult(w http.ResponseWriter, key string, err error) {
	switch err {
	case nil:
		writeJSON(w, 200, map[string]string{"siteWorkId": key})
	case storage.ErrDuplicateEPUB, storage.ErrChangedEPUB:
		writeError(w, 409, err.Error())
	case storage.ErrInvalidEPUB:
		writeError(w, 400, err.Error())
	default:
		writeError(w, 500, "巻を保存できませんでした")
	}
}
