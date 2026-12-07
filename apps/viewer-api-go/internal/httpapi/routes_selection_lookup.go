package httpapi

import (
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"unicode/utf8"

	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

type selectionLookupResponse struct {
	Characters []characters.Character `json:"characters"`
	Terms      []terms.Term           `json:"terms"`
}

func writeObsoleteExtractionError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, extractiondb.ErrLegacy):
		writeAPIError(w, http.StatusConflict, "EXTRACTION_LEGACY_YAML", err.Error(), nil)
	case errors.Is(err, extractiondb.ErrOldSQLite):
		writeAPIError(w, http.StatusConflict, "EXTRACTION_OBSOLETE_SQLITE", err.Error(), nil)
	default:
		return false
	}
	return true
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
	name := extractiondb.LookupName(request.Text)
	if !isDigits(request.Boundary) || name == "" || utf8.RuneCountInString(request.Text) > 100 {
		writeError(w, http.StatusBadRequest, "Text must contain 1–100 characters and upToEpisodeIndex must be an episode ID.")
		return
	}
	if s.library == nil {
		writeError(w, http.StatusNotFound, "Novel not found.")
		return
	}
	toc, err := s.library.GetToc(r.Context(), novelID)
	if err != nil {
		writeLibraryLookupError(w, r, novelID, request.Boundary, err)
		return
	}
	if toc == nil {
		writeError(w, http.StatusNotFound, "Novel not found.")
		return
	}
	ids := episodeIndexesFromToc(toc.Episodes)
	if !slices.Contains(ids, request.Boundary) {
		writeError(w, http.StatusBadRequest, "upToEpisodeIndex is out of range.")
		return
	}
	var result selectionLookupResponse
	err = extractiondb.Snapshot(s.stateDir(), novelID, func(tx *sql.Tx) error {
		var err error
		result.Characters, err = characters.LookupTx(tx, request.Boundary, ids, name)
		if err != nil {
			return err
		}
		found, err := terms.LookupTx(tx, novelID, request.Boundary, ids, name)
		result.Terms = found.Terms
		return err
	})
	if writeObsoleteExtractionError(w, err) {
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Selection lookup could not be completed.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, result)
}
