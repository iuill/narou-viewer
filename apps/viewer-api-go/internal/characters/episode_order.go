package characters

import (
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"strconv"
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

func episodePosition(episodeIndex string, episodePositionMap map[string]int) int {
	if episodePositionMap != nil {
		return episodePositionMap[episodeIndex]
	}
	parsed, err := strconv.Atoi(episodeIndex)
	if err != nil || parsed <= 0 {
		return 0
	}
	return parsed
}

func compareEpisodeIndex(left, right string) int {
	return episodeorder.Numeric(left, right)
}
