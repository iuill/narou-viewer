// Package extractiontest provides synthetic setup helpers used only by tests.
package extractiontest

import (
	"database/sql"
	"os"
	"path/filepath"

	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

// EnsureLegacyDirs creates directories for tests of the retired YAML layout.
func EnsureLegacyDirs(stateDir string) error {
	for _, kind := range []string{extractiondb.Profiles, extractiondb.Events} {
		if err := os.MkdirAll(filepath.Join(stateDir, kind), 0o755); err != nil {
			return err
		}
	}
	return nil
}

func SaveGeneratedSummary(dir, id, boundary string, generated []characters.GeneratedCharacter) error {
	return extractiondb.Update(dir, id, func(tx *sql.Tx) error {
		return characters.SaveGeneratedSummaryTx(tx, id, boundary, generated, nil, characters.SaveGeneratedSummaryOptions{})
	})
}

func SaveHeuristicSummary(dir, id, boundary string, episodes []characters.HeuristicEpisode) error {
	return extractiondb.Update(dir, id, func(tx *sql.Tx) error {
		return characters.SaveHeuristicSummaryTx(tx, id, boundary, episodes)
	})
}

func SaveGeneratedTerms(dir, id, boundary string, generated []terms.GeneratedTerm, from *string, order episodeorder.Order) error {
	return extractiondb.Update(dir, id, func(tx *sql.Tx) error {
		return terms.SaveGeneratedTermsTx(tx, boundary, generated, from, order)
	})
}

func SaveGeneratedSummaryWithEpisodes(dir, id, boundary string, generated []characters.GeneratedCharacter, episodes []characters.HeuristicEpisode, unresolved ...[]characters.GeneratedUnresolvedMention) error {
	var options characters.SaveGeneratedSummaryOptions
	if len(unresolved) > 0 {
		options.SetUnresolvedMentions = true
		options.UnresolvedMentions = unresolved[0]
	}
	return extractiondb.Update(dir, id, func(tx *sql.Tx) error {
		return characters.SaveGeneratedSummaryTx(tx, id, boundary, generated, episodes, options)
	})
}
