package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"slices"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/library"
)

type epubCommit struct {
	SiteWorkID string   `json:"siteWorkId"`
	Series     string   `json:"series"`
	Title      string   `json:"title"`
	Label      string   `json:"label"`
	Date       string   `json:"date"`
	Order      []int    `json:"order"`
	Position   int      `json:"position"`
	Kinds      []string `json:"kinds"`
	Confirm    bool     `json:"confirm"`
}

var epubID = regexp.MustCompile("^[A-Za-z0-9]{26}$")

func (s *Server) previewEPUB(w http.ResponseWriter, r *http.Request) {
	// Receiving a large EPUB can take longer than the default 30 s.
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(180 * time.Second))
	s.proxyEPUB(w, r, "", io.LimitReader(r.Body, (200<<20)+1))
}

func (s *Server) cancelEPUB(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !epubID.MatchString(id) {
		writeError(w, 400, "取り込み ID が不正です")
		return
	}
	s.proxyEPUB(w, r, "/"+id, nil)
}

func (s *Server) commitEPUB(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !epubID.MatchString(id) {
		writeError(w, 400, "取り込み ID が不正です")
		return
	}
	var c epubCommit
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&c) != nil || c.Position < 1 || c.Position > len(c.Order)+1 {
		writeError(w, 400, "入力を確認してください")
		return
	}
	if c.Position <= len(c.Order) {
		s.epubMu.Lock()
		defer s.epubMu.Unlock()
		if !s.allowInsertion(w, r, c) {
			return
		}
	}
	payload, _ := json.Marshal(c)
	s.proxyEPUB(w, r, "/"+id+"/commit", bytes.NewReader(payload))
}

func (s *Server) proxyEPUB(w http.ResponseWriter, r *http.Request, path string, body io.Reader) {
	// Allow time to relay even a sidecar timeout response.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(190 * time.Second))
	resp, err := s.fetcherClient.EPUB(r.Context(), r.Method, path, body)
	if err != nil {
		writeError(w, 502, "取得サービスに接続できません")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		var data struct{ Error struct{ Message string } }
		if json.NewDecoder(resp.Body).Decode(&data) != nil || data.Error.Message == "" {
			data.Error.Message = "EPUB を処理できません"
		}
		writeError(w, resp.StatusCode, data.Error.Message)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, resp.Body)
}

func (s *Server) allowInsertion(w http.ResponseWriter, r *http.Request, c epubCommit) bool {
	novel := library.NovelID(library.Work{Site: "epub", SiteWorkID: c.SiteWorkID})
	toc, err := s.library.GetToc(r.Context(), novel)
	if err != nil || toc == nil {
		writeError(w, 409, "シリーズを確認できません")
		return false
	}
	var ids []int
	for _, v := range toc.Volumes {
		ids = append(ids, v.ID)
	}
	if !slices.Equal(ids, c.Order) {
		writeError(w, 409, "巻順が変わりました。再度プレビューしてください")
		return false
	}
	jobs, err := s.extractionJobQueue.List(r.Context(), novel)
	if err != nil {
		writeError(w, 409, "抽出状態を確認できません")
		return false
	}
	message := ""
	for _, job := range jobs.Jobs {
		switch job.Status {
		case "queued", "running", "pausing":
			writeError(w, 409, "抽出中は巻を挿入できません")
			return false
		case "paused", "interrupted":
			message = "停止中の抽出を再開できなくなる場合があります。"
		}
	}
	_, _, last, _, err := characters.LoadGeneratedCharacterState(s.stateDir(), novel)
	if err != nil {
		writeError(w, 409, "抽出済み範囲を確認できません")
		return false
	}
	if last != nil {
		for _, e := range toc.Episodes {
			if e.VolumeID == ids[c.Position-1] {
				message += "「" + toc.Volumes[c.Position-1].Heading + "」以降の抽出済み部分は再抽出が必要です。再抽出には料金がかかる場合があります。"
				break
			}
			if e.EpisodeIndex == *last {
				break
			}
		}
	}
	if message != "" && !c.Confirm {
		writeAPIError(w, 409, "EPUB_CONFIRM", message+"この位置に挿入しますか？", nil)
		return false
	}
	return true
}
