// Package storyknowledge reads extraction results within a reader's TOC boundary.
package storyknowledge

import (
	"database/sql"
	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

func CharactersAt(stateDir, novelID string, toc []library.TocEpisodeSummary, boundary string) (characters.SummaryResponse, bool, error) {
	return characters.LoadSummaryForEpisodes(stateDir, novelID, boundary, episodeIndexes(toc))
}

func TermsAt(stateDir, novelID string, toc []library.TocEpisodeSummary, boundary string) (terms.TermsResponse, error) {
	return TermsForEpisodes(stateDir, novelID, boundary, episodeIndexes(toc))
}

func TermsForEpisodes(stateDir, novelID, boundary string, ids []string) (result terms.TermsResponse, err error) {
	err = extractiondb.Snapshot(stateDir, novelID, func(tx *sql.Tx) error {
		var readErr error
		result, readErr = terms.BuildResponseTx(tx, novelID, boundary, ids)
		return readErr
	})
	return
}

// PreviewTermsThrough returns the verified TOC position without reading term
// histories. Generation must load and validate the actual snapshot separately.
func PreviewTermsThrough(stateDir, novelID string, toc []library.TocEpisodeSummary) (int, error) {
	termFrontier, err := terms.PreviewGeneratedTermsFrontier(stateDir, novelID)
	if err != nil || termFrontier == "" {
		return 0, err
	}
	ids := episodeIndexes(toc)
	order := episodeorder.FromIDs(ids)
	commit, err := characters.PreviewCommittedTOC(stateDir, novelID, ids, order)
	if err != nil || commit.Through == "" {
		return 0, err
	}
	if order.Contains(termFrontier) {
		return min(order[termFrontier], order[commit.Through]), nil
	}
	if commit.SavedOrder != nil && commit.SavedOrder.Within(commit.Through, termFrontier) {
		return order[commit.Through], nil
	}
	return 0, nil
}

func episodeIndexes(toc []library.TocEpisodeSummary) []string {
	ids := make([]string, 0, len(toc))
	for _, item := range toc {
		ids = append(ids, item.EpisodeIndex)
	}
	return ids
}
