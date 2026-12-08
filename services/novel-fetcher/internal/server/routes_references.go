package server

import (
	"errors"
	"net/http"

	"narou-viewer/services/novel-fetcher/internal/model"
	"narou-viewer/services/novel-fetcher/internal/sites"
	"narou-viewer/services/novel-fetcher/internal/storage"
)

func (a *App) handleEpisodeReferences(w http.ResponseWriter, r *http.Request) {
	work, ok := a.resolveWork(w, r)
	if !ok {
		return
	}
	references := []sites.EpisodeReference{}
	if work.Site == model.SiteKakuyomu && a.references != nil {
		episode, found, err := a.store.FindEpisode(work.ID, r.PathValue("episodeID"))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not read saved episode")
			return
		}
		if !found {
			writeError(w, http.StatusNotFound, "episode was not found")
			return
		}
		if episode.BodyStatus == storage.BodyStatusComplete && episode.BodyPath != "" {
			canonical, err := a.store.ReadCanonicalEpisode(episode)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "could not read saved episode")
				return
			}
			references = sites.KakuyomuReferences(canonical)
		}
	}
	referenceID := r.PathValue("referenceID")
	if referenceID == "" {
		writeJSON(w, http.StatusOK, references)
		return
	}
	for _, reference := range references {
		if reference.ID != referenceID {
			continue
		}
		image, err := a.references.FetchImage(r.Context(), reference, work.Author)
		switch {
		case errors.Is(err, sites.ErrReferenceImageNotFound):
			writeError(w, http.StatusNotFound, "reference image was not found")
		case err != nil:
			writeError(w, http.StatusBadGateway, "could not fetch reference image")
		default:
			w.Header().Set("Content-Type", image.ContentType)
			w.Header().Set("X-Content-Type-Options", "nosniff")
			_, _ = w.Write(image.Bytes)
		}
		return
	}
	writeError(w, http.StatusNotFound, "reference was not found")
}
