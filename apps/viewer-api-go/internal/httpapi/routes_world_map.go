package httpapi

import (
	"errors"
	"net/http"
	"os"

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
		result, err := s.worldMap.Preview(r.Context(), novelID, worldmap.Request{
			Current: query.Get("currentEpisodeIndex"), Boundary: query.Get("spoilerBoundaryEpisodeIndex"),
		})
		writeWorldMapResult(w, http.StatusOK, result, err)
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
			if input.Mode != "prompt_only" {
				writeError(w, http.StatusBadRequest, "mode must be prompt_only.")
				return
			}
			result, err := s.worldMap.Start(r.Context(), s.ctx, novelID, input)
			writeWorldMapResult(w, http.StatusAccepted, result, err)
		default:
			methodOnly(w, r, http.MethodGet, http.MethodPost)
		}
	case len(parts) == 2 && parts[0] == "sessions":
		if !methodOnly(w, r, http.MethodGet) {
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
	case errors.Is(err, worldmap.ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, worldmap.ErrBusy):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, worldmap.ErrBoundary), errors.Is(err, worldmap.ErrStyle), errors.Is(err, worldmap.ErrTerms), errors.Is(err, worldmap.ErrPrompt):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		writeResult(w, nil, err)
	}
}
