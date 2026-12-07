package characters

import (
	"database/sql"

	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
	"narou-viewer/apps/viewer-api-go/internal/novelstate"
)

func loadCommittedFrontierForEpisodes(stateDir, novelID string, episodeIndexes []string) (string, error) {
	var frontier string
	err := extractiondb.Snapshot(stateDir, novelID, func(tx *sql.Tx) error {
		var err error
		frontier, err = CommittedFrontier(tx, episodeIndexes)
		return err
	})
	return frontier, err
}

func SaveHeuristicSummary(stateDir, novelID, boundary string, episodes []HeuristicEpisode) error {
	return novelstate.WithLock(novelID, func() error {
		return extractiondb.Update(stateDir, novelID, func(tx *sql.Tx) error {
			return SaveHeuristicSummaryTx(tx, novelID, boundary, episodes)
		})
	})
}

func SaveGeneratedSummary(stateDir string, novelID string, processedUpToEpisodeIndex string, generated []GeneratedCharacter) error {
	return SaveGeneratedSummaryWithEpisodes(stateDir, novelID, processedUpToEpisodeIndex, generated, nil)
}

func SaveGeneratedSummaryWithEpisodes(stateDir string, novelID string, processedUpToEpisodeIndex string, generated []GeneratedCharacter, episodes []HeuristicEpisode, unresolvedMentions ...[]GeneratedUnresolvedMention) error {
	options := SaveGeneratedSummaryOptions{}
	if len(unresolvedMentions) > 0 {
		options.UnresolvedMentions = unresolvedMentions[0]
		options.SetUnresolvedMentions = true
	}
	return SaveGeneratedSummaryWithOptions(stateDir, novelID, processedUpToEpisodeIndex, generated, episodes, options)
}

func SaveGeneratedSummaryWithOptions(stateDir string, novelID string, processedUpToEpisodeIndex string, generated []GeneratedCharacter, episodes []HeuristicEpisode, options SaveGeneratedSummaryOptions) error {
	return novelstate.WithLock(novelID, func() error {
		return extractiondb.Update(stateDir, novelID, func(tx *sql.Tx) error {
			return SaveGeneratedSummaryTx(tx, novelID, processedUpToEpisodeIndex, generated, episodes, options)
		})
	})
}

// TrimGeneratedTail prunes existing records directly, without rebuilding facts
// and mentions from generated characters or reassigning their IDs.
func TrimGeneratedTail(stateDir, novelID, boundary, cutoff string, order episodeorder.Order) error {
	return novelstate.WithLock(novelID, func() error {
		return extractiondb.Update(stateDir, novelID, func(tx *sql.Tx) error {
			return TrimGeneratedTailTx(tx, novelID, boundary, cutoff, order)
		})
	})
}
