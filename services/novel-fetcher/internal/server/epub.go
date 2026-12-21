package server

import (
	"context"
	"crypto/rand"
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

func (a *App) handleEPUB(w http.ResponseWriter, r *http.Request) {
	if !a.importMu.TryLock() {
		writeError(w, 409, "別の EPUB を処理中です")
		return
	}
	defer a.importMu.Unlock()
	dir := a.store.ImportDir()
	id := r.PathValue("id")
	preview := id == ""
	if preview {
		id = rand.Text()
	} else if !importName.MatchString(id) {
		writeError(w, 400, "不正な取り込み ID です")
		return
	}
	path := filepath.Join(dir, id)
	if r.Method == http.MethodDelete {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			writeError(w, 500, "一時ファイルを削除できません")
			return
		}
		w.WriteHeader(204)
		return
	}
	var selection storage.EPUBSelection
	if preview {
		if os.MkdirAll(dir, 0700) != nil {
			writeError(w, 500, "一時領域を作成できません")
			return
		}
		out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			writeError(w, 500, "一時ファイルを作成できません")
			return
		}
		_, err = io.Copy(out, http.MaxBytesReader(w, r.Body, epub.MaxUpload))
		closeErr := out.Close()
		if err != nil || closeErr != nil {
			os.Remove(path)
			var limit *http.MaxBytesError
			if errors.As(err, &limit) {
				writeError(w, 413, "EPUB が 200 MiB を超えています")
			} else {
				writeError(w, 500, "EPUB を保存できません")
			}
			return
		}
	} else if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&selection) != nil {
		writeError(w, 400, "入力が不正です")
		return
	}
	keep := !preview
	defer func() {
		if !keep {
			os.Remove(path)
		}
	}()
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
	if preview {
		volumes, err := a.store.Volumes()
		if err != nil {
			writeError(w, 500, "巻を読み込めません")
			return
		}
		keep = true
		writeJSON(w, 200, map[string]any{"importId": id, "book": book, "volumes": volumes})
		return
	}
	key, err := a.store.CommitEPUB(r.Context(), file, book, selection)
	switch err {
	case nil:
		keep = false
		writeJSON(w, 200, map[string]string{"siteWorkId": key})
	case storage.ErrDuplicateEPUB, storage.ErrChangedEPUB:
		writeError(w, 409, err.Error())
	case storage.ErrInvalidEPUB:
		writeError(w, 400, err.Error())
	default:
		writeError(w, 500, "巻を保存できませんでした")
	}
}
