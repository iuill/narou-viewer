package httpapi

import (
	"net/http"
	"slices"
	"strconv"

	"narou-viewer/apps/viewer-api-go/internal/application/storyknowledge"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/listpage"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

const storyGuidePageSize = 50

func (s *Server) handleStoryGuideList(w http.ResponseWriter, r *http.Request, novelID string, people bool) {
	query := r.URL.Query()
	boundary := query.Get("upToEpisodeIndex")
	if !isDigits(boundary) {
		writeError(w, http.StatusBadRequest, "upToEpisodeIndex is required and must be a non-negative integer string.")
		return
	}
	request := listpage.Request{Limit: storyGuidePageSize}
	if page := query.Get("page"); page != "" {
		n, err := strconv.ParseUint(page, 10, 31)
		if err != nil || n == 0 || n > 1_000_000 {
			writeError(w, http.StatusBadRequest, "page must be a positive page number.")
			return
		}
		request.Offset = (int(n) - 1) * storyGuidePageSize
	}
	if category := query.Get("category"); category != "" && category != "all" {
		valid := terms.NormalizeCategory(category) == category
		if people {
			valid = slices.Contains([]string{"main", "regular", "semi-regular"}, category)
		}
		if !valid {
			writeError(w, http.StatusBadRequest, "category is invalid.")
			return
		}
		request.Categories = []string{category}
	}
	scope, ok := s.guideScope(w, r, novelID, boundary)
	if !ok {
		return
	}
	var err error
	var response any
	if people {
		response, err = storyknowledge.CharacterPageAt(s.stateDir(), novelID, scope.BoundaryIndex(), scope.TOC.Episodes, request)
	} else {
		response, err = storyknowledge.TermPageAt(s.stateDir(), novelID, scope.BoundaryIndex(), scope.TOC.Episodes, request)
	}
	if writeLegacyExtractionError(w, err) {
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Story guide list could not be read.")
		return
	}
	writeJSON(w, http.StatusOK, response)
}

// Guide queries have one explicit upper bound and no separate current episode.
func (s *Server) guideScope(w http.ResponseWriter, r *http.Request, novelID, boundary string) (library.ReadingScope, bool) {
	toc := s.readingTOC(w, r, novelID, boundary)
	if toc == nil {
		return library.ReadingScope{}, false
	}
	scope, err := toc.ReadingScope(boundary, boundary)
	if err != nil {
		writeError(w, http.StatusBadRequest, "upToEpisodeIndex is out of range.")
		return library.ReadingScope{}, false
	}
	return scope, true
}
