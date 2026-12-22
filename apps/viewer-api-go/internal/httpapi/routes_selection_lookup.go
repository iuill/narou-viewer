package httpapi

import (
	"net/http"

	"unicode/utf8"

	"narou-viewer/apps/viewer-api-go/internal/application/storyknowledge"
	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

type selectionLookupResponse struct {
	Characters []characters.Character `json:"characters"`
	Terms      []terms.Term           `json:"terms"`
}

func (s *Server) handleSelectionLookup(w http.ResponseWriter, r *http.Request, novelID string) {
	if !methodOnly(w, r, http.MethodPost) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	request, ok := decodeJSONOrBadRequest[struct {
		Text     string `json:"text"`
		Boundary string `json:"upToEpisodeIndex"`
	}](w, r)
	if !ok {
		return
	}
	if !isDigits(request.Boundary) || extractiondb.LookupName(request.Text) == "" || utf8.RuneCountInString(request.Text) > 100 {
		writeError(w, http.StatusBadRequest, "Text must contain 1–100 characters and upToEpisodeIndex must be an episode ID.")
		return
	}
	scope, ok := s.guideScope(w, r, novelID, request.Boundary)
	if !ok {
		return
	}
	people, words, err := storyknowledge.LookupAt(s.stateDir(), novelID, scope.TOC.Episodes, scope.BoundaryIndex(), request.Text)
	if writeLegacyExtractionError(w, err) {
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Selection lookup could not be completed.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, selectionLookupResponse{Characters: people.Characters, Terms: words.Terms})
}
