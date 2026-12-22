package characters

import (
	"database/sql"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
	"strings"
)

func episodeWithin(value string, upToEpisodeIndex string) bool {
	return value != "" && compareEpisodeIndex(value, upToEpisodeIndex) <= 0
}

func buildEpisodePositionMap(episodeIndexes []string) map[string]int {
	return episodeorder.FromIDs(episodeIndexes)
}

func totalEpisodesConsidered(_ []string, upToEpisodeIndex string, episodePositionMap map[string]int) int {
	return episodePosition(upToEpisodeIndex, episodePositionMap)
}

func textValuePtr(value *textVersion, upToEpisodeIndex string) *string {
	if value == nil || value.Text == "" || !episodeWithin(value.EpisodeIndex, upToEpisodeIndex) {
		return nil
	}
	return &value.Text
}

func LoadGeneratedCharactersBeforeEpisode(stateDir string, novelID string, fromEpisodeIndex string) ([]GeneratedCharacter, *string, bool, error) {
	fromEpisodeIndex = strings.TrimSpace(fromEpisodeIndex)
	if fromEpisodeIndex == "" {
		return LoadGeneratedCharacters(stateDir, novelID)
	}
	doc, ok, err := loadCharacterEventsDocument(stateDir, novelID)
	if err != nil || !ok {
		if err != nil {
			return nil, nil, false, err
		}
		if doc.ProcessedUpToEpisodeIndex == nil && len(doc.Characters) == 0 {
			return nil, nil, false, nil
		}
	}
	truncated := truncateCharacterEventRecordsBeforeEpisode(doc.Characters, fromEpisodeIndex, nil)
	processed := previousProcessedEpisodeIndex(doc.ProcessedUpToEpisodeIndex, fromEpisodeIndex, nil)
	if processed != nil {
		truncated = mergeIdentityCharacterEventRecordsAtBoundary(truncated, doc.IdentityMergeEvents, *processed, nil)
	}
	return eventRecordsToGeneratedCharacters(truncated), processed, true, nil
}

func readProfiles(tx *sql.Tx) (profilesDocument, bool, error) {
	kind := extractiondb.Profiles
	frontier, ok, err := extractiondb.ReadFrontier(tx, kind)
	if err != nil || !ok {
		return profilesDocument{}, ok, err
	}
	merges, err := readMerges(tx, kind)
	if err != nil {
		return profilesDocument{}, false, err
	}
	profiles, err := readProfileDetails(tx, nil)
	return profilesDocument{profilesHeader: profilesHeader{ProcessedUpToEpisodeIndex: frontier, IdentityMergeEvents: merges}, Characters: profiles}, err == nil, err
}
