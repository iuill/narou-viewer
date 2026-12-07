// Package storyknowledge reads extraction results within a reader's TOC boundary.
package storyknowledge

import (
	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

func CharactersAt(stateDir, novelID string, toc []library.TocEpisodeSummary, boundary string) (characters.SummaryResponse, bool, error) {
	return characters.LoadSummaryForEpisodes(stateDir, novelID, boundary, episodeIndexes(toc))
}

func TermsAt(stateDir, novelID string, toc []library.TocEpisodeSummary, boundary string) (terms.TermsResponse, error) {
	ids := episodeIndexes(toc)
	// Terms cannot be ahead of the committed character frontier.
	summary, _, err := characters.LoadSummaryForEpisodes(stateDir, novelID, boundary, ids)
	if err != nil {
		return terms.TermsResponse{}, err
	}
	frontier := ""
	if summary.ProcessedUpToEpisodeIndex != nil {
		frontier = *summary.ProcessedUpToEpisodeIndex
	}
	return terms.BuildResponse(stateDir, novelID, boundary, frontier, episodeorder.FromIDs(ids))
}

func episodeIndexes(toc []library.TocEpisodeSummary) []string {
	ids := make([]string, 0, len(toc))
	for _, item := range toc {
		ids = append(ids, item.EpisodeIndex)
	}
	return ids
}
