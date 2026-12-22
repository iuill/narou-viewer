package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/library"
)

type epubVolumeEdit struct {
	ID       int    `json:"id"`
	Revision int    `json:"revision"`
	Label    string `json:"label"`
	Title    string `json:"title"`
	Date     string `json:"date"`
}

type epubCommit struct {
	SourceName     string           `json:"sourceName"`
	OriginalSeries string           `json:"originalSeries"`
	Volumes        []epubVolumeEdit `json:"volumes,omitempty"`

	VolumeID   int      `json:"volumeId"`
	Revision   int      `json:"revision"`
	Delete     bool     `json:"delete"`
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
	if c.Volumes != nil || c.Delete || c.VolumeID != 0 && (c.Position > len(c.Order) || c.Order[c.Position-1] != c.VolumeID) {
		writeError(w, 400, "差し替える巻を確認してください")
		return
	}
	if c.Position <= len(c.Order) {
		s.epubMu.Lock()
		defer s.epubMu.Unlock()
		if !s.allowVolumeChange(w, r, c, c.VolumeID != 0) {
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

func (s *Server) listVolumes(w http.ResponseWriter, r *http.Request) {
	s.proxyEPUB(w, r, "/volumes", nil)
}
func (s *Server) changeVolume(w http.ResponseWriter, r *http.Request) {
	var c epubCommit
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&c) != nil || !validVolumeChange(c) {
		writeError(w, 400, "対象の巻を確認してください。最後の一巻は作品ごと削除してください")
		return
	}
	s.epubMu.Lock()
	defer s.epubMu.Unlock()
	if !s.allowVolumeChange(w, r, c, false) {
		return
	}
	payload, _ := json.Marshal(c)
	s.proxyEPUB(w, r, "/volumes", bytes.NewReader(payload))
}
func validVolumeChange(c epubCommit) bool {
	if c.Volumes != nil {
		return len(c.Volumes) > 0 && len(c.Volumes) == len(c.Order) && c.VolumeID == 0 && !c.Delete
	}
	if c.VolumeID <= 0 || c.Position < 1 || c.Position > len(c.Order) || !slices.Contains(c.Order, c.VolumeID) || c.Delete && len(c.Order) == 1 {
		return false
	}
	return true
}

func (s *Server) allowVolumeChange(w http.ResponseWriter, r *http.Request, c epubCommit, replace bool) bool {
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
	// Metadata-only edits preserve episode order, bodies and extraction hashes.
	if c.Volumes != nil && slices.EqualFunc(ids, c.Volumes, func(id int, v epubVolumeEdit) bool { return id == v.ID }) {
		return true
	}
	if c.VolumeID != 0 && !replace && !c.Delete && ids[c.Position-1] == c.VolumeID {
		return true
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
			writeError(w, 409, "抽出中は巻を変更できません")
			return false
		case "paused", "interrupted":
			message = "停止中の抽出を再開できなくなる場合があります。"
		}
	}
	if c.VolumeID != 0 || c.Volumes != nil {
		switch {
		case replace:
			message += "巻を差し替えると元のファイルは削除されます。章数や題名が変わると読書位置・栞・メモがずれる場合があります。"
		case c.Delete:
			message += "元の EPUB・本文・画像を削除します。この巻の読書位置・栞・メモから本文を開けなくなります。"
		default:
			message += "巻順を変更すると、未読の章が既読範囲に入る場合があります。"
		}
		if !c.Confirm {
			writeAPIError(w, 409, "EPUB_CONFIRM", message+"変更箇所以降の再抽出が必要になる場合があります。再抽出には料金がかかることがあります。", nil)
			return false
		}
		return true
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

// A single batch lookup for all EPUB covers. A missing cover must never block reading.
func (s *Server) addEPUBCovers(ctx context.Context, novels []library.NovelSummary) {
	if !slices.ContainsFunc(novels, func(n library.NovelSummary) bool { return n.Site == "epub" && n.PublicationCoverImageURL == "" }) {
		return
	}
	resp, err := s.fetcherClient.EPUB(ctx, "GET", "/volumes", nil)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	var result struct {
		Volumes []struct {
			ID, WorkID int
			Cover      string
		}
	}
	if resp.StatusCode != 200 || json.NewDecoder(resp.Body).Decode(&result) != nil {
		return
	}
	for i := range novels {
		n := &novels[i]
		if n.Site != "epub" || n.PublicationCoverImageURL != "" {
			continue
		}
		var wanted int
		if n.LastReadEpisodeIndex != nil {
			index, _ := strconv.Atoi(*n.LastReadEpisodeIndex)
			wanted = index / 10000
		}
		first := true
		for _, v := range result.Volumes {
			if strconv.Itoa(v.WorkID) != n.FetcherWorkID {
				continue
			}
			if (first || wanted == v.ID) && strings.HasPrefix(v.Cover, "assets/volumes/") && !strings.Contains(v.Cover, "..") {
				n.PublicationCoverImageURL = "/api/library/novels/" + n.NovelID + "/assets/" + v.Cover
			}
			first = false
			if wanted == 0 || wanted == v.ID {
				break
			}
		}
	}
}
