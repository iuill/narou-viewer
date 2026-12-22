package characters

import (
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"strconv"
)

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
