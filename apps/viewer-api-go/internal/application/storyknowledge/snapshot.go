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
	return termsAt(stateDir, novelID, boundary, ids, true)
}

// PreviewTermsAt checks the same snapshot frontier without decoding term rows.
func PreviewTermsAt(stateDir, novelID string, toc []library.TocEpisodeSummary, boundary string) (terms.TermsResponse, error) {
	return termsAt(stateDir, novelID, boundary, episodeIndexes(toc), false)
}

func termsAt(stateDir, novelID, boundary string, ids []string, includeRecords bool) (result terms.TermsResponse, err error) {
	err = extractiondb.Snapshot(stateDir, novelID, func(tx *sql.Tx) error {
		var readErr error
		result, readErr = terms.BuildResponseTx(tx, novelID, boundary, ids, includeRecords)
		return readErr
	})
	return
}

// LookupAt reads the two kinds of selection matches in one committed snapshot.
func LookupAt(stateDir, novelID string, toc []library.TocEpisodeSummary, boundary, name string) (people characters.SummaryResponse, words terms.TermsResponse, err error) {
	ids := episodeIndexes(toc)
	err = extractiondb.Snapshot(stateDir, novelID, func(tx *sql.Tx) error {
		frontier, lookupErr := characters.CommittedFrontier(tx, ids)
		if lookupErr != nil {
			return lookupErr
		}
		order := episodeorder.FromIDs(ids)
		people, lookupErr = characters.LookupTx(tx, novelID, boundary, frontier, order, name)
		if lookupErr != nil {
			return lookupErr
		}
		words, lookupErr = terms.LookupTx(tx, novelID, boundary, frontier, order, name)
		return lookupErr
	})
	return
}

func LookupCharacterAt(stateDir, novelID string, toc []library.TocEpisodeSummary, boundary, name string) (result characters.SummaryResponse, err error) {
	err = extractiondb.Snapshot(stateDir, novelID, func(tx *sql.Tx) error {
		ids := episodeIndexes(toc)
		frontier, lookupErr := characters.CommittedFrontier(tx, ids)
		if lookupErr != nil {
			return lookupErr
		}
		result, lookupErr = characters.LookupTx(tx, novelID, boundary, frontier, episodeorder.FromIDs(ids), name)
		return lookupErr
	})
	return
}

func LookupTermAt(stateDir, novelID string, toc []library.TocEpisodeSummary, boundary, name string) (result terms.TermsResponse, err error) {
	err = extractiondb.Snapshot(stateDir, novelID, func(tx *sql.Tx) error {
		ids := episodeIndexes(toc)
		frontier, lookupErr := characters.CommittedFrontier(tx, ids)
		if lookupErr != nil {
			return lookupErr
		}
		result, lookupErr = terms.LookupTx(tx, novelID, boundary, frontier, episodeorder.FromIDs(ids), name)
		return lookupErr
	})
	return
}

func episodeIndexes(toc []library.TocEpisodeSummary) []string {
	ids := make([]string, 0, len(toc))
	for _, item := range toc {
		ids = append(ids, item.EpisodeIndex)
	}
	return ids
}
