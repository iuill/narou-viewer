package httpapi

import (
	"errors"
	"net/http"

	"narou-viewer/apps/viewer-api-go/internal/state/jumphistory"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

func (s *Server) handleReaderJumpHistory(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case http.MethodGet:
		novelID := r.URL.Query().Get("novelId")
		if novelID == "" {
			writeError(w, http.StatusBadRequest, "novelId is required.")
			return
		}
		entries, err := s.stateStore.ListReaderJumpHistory(novelID)
		writeResult(w, map[string][]jumphistory.Entry{"entries": entries}, err)
	case http.MethodPost:
		body, ok := decodeObjectOrBadRequest(w, r)
		if !ok {
			return
		}
		novelID, _ := body["novelId"].(string)
		episodeIndex, validEpisode := normalizeRequiredEpisodeIndex(body, "episodeIndex")
		position, validPosition := store.NormalizePosition(body["position"])
		if novelID == "" || !validEpisode || !validPosition {
			writeError(w, http.StatusBadRequest, "novelId, episodeIndex and a non-negative position are required.")
			return
		}
		if s.library != nil {
			exists, err := s.library.NovelExists(novelID)
			if err != nil {
				writeResult(w, nil, err)
				return
			}
			if !exists {
				writeError(w, http.StatusNotFound, "Novel not found.")
				return
			}
		}
		err := s.stateStore.AppendReaderJumpHistory(novelID, jumphistory.Location{
			EpisodeIndex: episodeIndex, Position: position,
		})
		if errors.Is(err, store.ErrNovelStateDeleted) {
			writeError(w, http.StatusGone, "Novel has been deleted.")
			return
		}
		if err != nil {
			writeResult(w, nil, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		methodOnly(w, r, http.MethodGet, http.MethodPost)
	}
}
