package httpapi

import (
	"errors"
	"net/http"
	"os"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/application/worldmap"
)

func (s *Server) handleWorldMap(w http.ResponseWriter, r *http.Request, novelID string, parts []string) {
	w.Header().Set("Cache-Control", "no-store")
	switch {
	case len(parts) == 1 && parts[0] == "preview":
		if !methodOnly(w, r, http.MethodGet) {
			return
		}
		query := r.URL.Query()
		input := worldmap.Request{Current: query.Get("currentEpisodeIndex"), Boundary: query.Get("spoilerBoundaryEpisodeIndex")}
		// Older reader tabs relied on the server to choose the previous episode.
		if !query.Has("spoilerBoundaryEpisodeIndex") && isDigits(input.Current) {
			writeError(w, http.StatusBadRequest, "地図の参照範囲が指定されていません。ページを再読み込みしてから、もう一度地図を開いてください。")
			return
		}
		if !validReadingIndexes(w, input.Current, input.Boundary) {
			return
		}
		result, err := s.worldMap.Preview(r.Context(), novelID, input)
		writeWorldMapResult(w, http.StatusOK, result, err)
	case len(parts) == 1 && parts[0] == "image-pricing":
		if methodOnly(w, r, http.MethodGet) {
			writeJSON(w, http.StatusOK, s.worldMap.ImagePricing(r.Context()))
		}
	case len(parts) == 1 && parts[0] == "sessions":
		switch r.Method {
		case http.MethodGet:
			result, err := s.worldMap.List(novelID)
			writeWorldMapResult(w, http.StatusOK, map[string]any{"sessions": result}, err)
		case http.MethodPost:
			r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
			input, ok := decodeJSONOrBadRequest[worldmap.Request](w, r)
			if !ok {
				return
			}
			if !validReadingIndexes(w, input.Current, input.Boundary) {
				return
			}
			if input.Mode != "prompt_only" && input.Mode != "full" || input.Mode == "full" && (input.CandidateCount < 1 || input.CandidateCount > 4) {
				writeError(w, http.StatusBadRequest, "mode must be prompt_only or full. Full requires candidateCount from 1 to 4.")
				return
			}
			result, err := s.worldMap.Start(r.Context(), s.ctx, novelID, input)
			writeWorldMapResult(w, http.StatusAccepted, result, err)
		default:
			methodOnly(w, r, http.MethodGet, http.MethodPost)
		}
	case len(parts) == 2 && parts[0] == "sessions":
		if r.Method == http.MethodDelete {
			if err := s.worldMap.Delete(novelID, parts[1]); err != nil {
				writeWorldMapResult(w, http.StatusNoContent, nil, err)
			} else {
				w.WriteHeader(http.StatusNoContent)
			}
			return
		}
		if !methodOnly(w, r, http.MethodGet, http.MethodDelete) {
			return
		}
		result, err := s.worldMap.Get(novelID, parts[1])
		writeWorldMapResult(w, http.StatusOK, result, err)
	case len(parts) == 3 && parts[0] == "sessions" && parts[2] == "prompt":
		if !methodOnly(w, r, http.MethodPut) {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
		input, ok := decodeJSONOrBadRequest[struct {
			Text            string `json:"prompt"`
			ExpectedVersion int    `json:"expectedVersion"`
		}](w, r)
		if !ok {
			return
		}
		result, err := s.worldMap.EditPrompt(novelID, parts[1], input.Text, input.ExpectedVersion)
		writeWorldMapResult(w, http.StatusOK, result, err)
	case len(parts) == 3 && parts[0] == "sessions" && parts[2] == "cancel":
		if methodOnly(w, r, http.MethodPost) {
			session, err := s.worldMap.Cancel(novelID, parts[1])
			writeWorldMapResult(w, http.StatusOK, session, err)
		}
	case len(parts) == 3 && parts[0] == "sessions" && parts[2] == "candidates":
		if methodOnly(w, r, http.MethodPost) {
			r.Body = http.MaxBytesReader(w, r.Body, 4096)
			input, ok := decodeJSONOrBadRequest[struct {
				Count   int `json:"count"`
				Version int `json:"promptVersion"`
			}](w, r)
			if ok {
				session, err := s.worldMap.StartImages(s.ctx, novelID, parts[1], input.Count, input.Version)
				writeWorldMapResult(w, http.StatusAccepted, session, err)
			}
		}
	case len(parts) == 5 && parts[0] == "sessions" && parts[2] == "candidates":
		s.handleWorldMapCandidate(w, r, novelID, parts[1], parts[3], parts[4])
	default:
		writeError(w, http.StatusNotFound, "Not found.")
	}
}

func (s *Server) handleWorldMapCandidate(w http.ResponseWriter, r *http.Request, novelID, id, candidate, action string) {
	switch action {
	case "image":
		if !methodOnly(w, r, http.MethodGet) {
			return
		}
		file, mime, err := s.worldMap.OpenImage(novelID, id, candidate)
		if err != nil {
			writeWorldMapResult(w, http.StatusOK, nil, err)
			return
		}
		defer file.Close()
		w.Header().Set("Content-Type", mime)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(w, r, candidate, time.Time{}, file)
	case "adopt":
		if !methodOnly(w, r, http.MethodPost) {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		input, ok := decodeJSONOrBadRequest[worldmap.Adoption](w, r)
		if !ok {
			return
		}
		memo, err := s.worldMap.Adopt(r.Context(), novelID, id, candidate, input)
		var conflict *worldmap.MemoConflict
		if errors.As(err, &conflict) {
			writeAPIError(w, http.StatusConflict, "MEMO_VERSION_CONFLICT", conflict.Error(), map[string]any{"current": conflict.Current})
			return
		}
		writeWorldMapResult(w, http.StatusOK, memo, err)
	default:
		writeError(w, http.StatusNotFound, "Not found.")
	}
}

func writeWorldMapResult(w http.ResponseWriter, status int, value any, err error) {
	switch {
	case err == nil:
		writeJSON(w, status, value)
	case errors.Is(err, os.ErrNotExist):
		writeError(w, http.StatusNotFound, "作品または生成セッションが見つかりません。")
	case errors.Is(err, worldmap.ErrUnavailable), errors.Is(err, worldmap.ErrImageModel):
		writeError(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, worldmap.ErrBusy):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, worldmap.ErrBoundary), errors.Is(err, worldmap.ErrStyle), errors.Is(err, worldmap.ErrTerms), errors.Is(err, worldmap.ErrPrompt), errors.Is(err, worldmap.ErrImageCount), errors.Is(err, worldmap.ErrMemoLimit):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		writeResult(w, nil, err)
	}
}
