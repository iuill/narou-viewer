package characters

import (
	"database/sql"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
)

func buildEpisodePositionMap(episodeIndexes []string) map[string]int {
	return episodeorder.FromIDs(episodeIndexes)
}

func totalEpisodesConsidered(_ []string, upToEpisodeIndex string, episodePositionMap map[string]int) int {
	return episodePosition(upToEpisodeIndex, episodePositionMap)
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
