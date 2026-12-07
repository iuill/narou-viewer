// Package storyknowledge reads extraction results within a reader's TOC boundary.
package storyknowledge

import (
	"database/sql"
	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/listpage"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

// PreviewTermsAt checks the publication frontier without decoding term rows.
func PreviewTermsAt(stateDir, novelID string, toc []library.TocEpisodeSummary, boundary string) (result terms.TermsResponse, err error) {
	ids := episodeIndexes(toc)
	err = extractiondb.Snapshot(stateDir, novelID, func(tx *sql.Tx) error {
		var readErr error
		result, readErr = terms.PreviewTx(tx, novelID, boundary, ids)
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

// LookupCharactersAt resolves several exact names against the same snapshot.
func LookupCharactersAt(stateDir, novelID string, toc []library.TocEpisodeSummary, boundary string, names []string) (map[string][]characters.Character, error) {
	ids := episodeIndexes(toc)
	order := episodeorder.FromIDs(ids)
	result := map[string][]characters.Character{}
	err := extractiondb.Snapshot(stateDir, novelID, func(tx *sql.Tx) error {
		frontier, err := characters.CommittedFrontier(tx, ids)
		if err != nil {
			return err
		}
		for _, name := range names {
			key := extractiondb.LookupName(name)
			if _, ok := result[key]; ok || key == "" {
				continue
			}
			matches, err := characters.LookupTx(tx, novelID, boundary, frontier, order, name)
			if err != nil {
				return err
			}
			result[key] = matches.Characters
		}
		return nil
	})
	return result, err
}

func episodeIndexes(toc []library.TocEpisodeSummary) []string {
	ids := make([]string, 0, len(toc))
	for _, item := range toc {
		ids = append(ids, item.EpisodeIndex)
	}
	return ids
}

func CharacterPageAt(stateDir, novelID, boundary string, toc []library.TocEpisodeSummary, page listpage.Request) (result characters.SummaryPage, err error) {
	ids := episodeIndexes(toc)
	err = extractiondb.Snapshot(stateDir, novelID, func(tx *sql.Tx) error {
		var readErr error
		result, readErr = characters.PageTx(tx, novelID, boundary, ids, page)
		return readErr
	})
	return
}

func TermPageAt(stateDir, novelID, boundary string, toc []library.TocEpisodeSummary, page listpage.Request) (result terms.TermsPage, err error) {
	ids := episodeIndexes(toc)
	err = extractiondb.Snapshot(stateDir, novelID, func(tx *sql.Tx) error {
		var readErr error
		result, readErr = terms.PageTx(tx, novelID, boundary, ids, page)
		return readErr
	})
	return
}
