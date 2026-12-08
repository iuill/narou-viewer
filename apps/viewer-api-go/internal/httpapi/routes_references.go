package httpapi

import (
	"net/http"

	"narou-viewer/apps/viewer-api-go/internal/fetcher"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/memos"
)

func (s *Server) handleEpisodeReferences(w http.ResponseWriter, r *http.Request, novelID string, parts []string) {
	if !methodOnly(w, r, http.MethodGet) {
		return
	}
	if len(parts) > 3 || !isDigits(parts[0]) || (len(parts) == 3 && !isDigits(parts[2])) {
		writeError(w, http.StatusNotFound, "Reference not found.")
		return
	}
	work, found, err := s.library.FindWork(novelID)
	if err != nil {
		writeResult(w, nil, err)
		return
	}
	if !found || library.NovelID(work) != novelID {
		writeError(w, http.StatusNotFound, "Novel not found.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if work.Site != "kakuyomu" {
		if len(parts) == 2 {
			writeJSON(w, http.StatusOK, []fetcher.EpisodeReference{})
		} else {
			writeError(w, http.StatusNotFound, "Episode reference not found.")
		}
		return
	}
	episode, found, err := s.library.FindEpisode(work.ID, parts[0])
	if err != nil {
		writeResult(w, nil, err)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "Episode reference not found.")
		return
	}
	if len(parts) == 2 {
		references, err := s.fetcherClient.GetEpisodeReferences(r.Context(), work.ID, episode.EpisodeID)
		if err != nil {
			writeFetcherError(w, err, "Could not read episode references.")
			return
		}
		writeJSON(w, http.StatusOK, references)
		return
	}
	data, err := s.fetcherClient.GetEpisodeReferenceImage(r.Context(), work.ID, episode.EpisodeID, parts[2], memos.MaxAssetBytes)
	if err != nil {
		writeFetcherError(w, err, "Could not read episode reference image.")
		return
	}
	mediaType := http.DetectContentType(data)
	switch mediaType {
	case "image/png", "image/jpeg", "image/webp", "image/gif":
	default:
		writeError(w, http.StatusBadGateway, "Invalid episode reference image.")
		return
	}
	w.Header().Set("Content-Type", mediaType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=300")
	_, _ = w.Write(data)
}
