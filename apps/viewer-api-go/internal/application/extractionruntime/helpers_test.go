package extractionruntime

import (
	"strings"

	"narou-viewer/apps/viewer-api-go/internal/characters"
	core "narou-viewer/apps/viewer-api-go/internal/extraction"
)

func FormatTimingFields(fields ...any) string {
	return formatTimingFields(fields...)
}

func earliestGeneratedEpisodeDigest(digests []characters.GeneratedEpisodeDigest, processedEpisodeIndex string) string {
	earliest := ""
	for _, digest := range digests {
		episodeIndex := strings.TrimSpace(digest.EpisodeIndex)
		if episodeIndex == "" || compareEpisodeString(episodeIndex, processedEpisodeIndex) > 0 {
			continue
		}
		if earliest == "" || compareEpisodeString(episodeIndex, earliest) < 0 {
			earliest = episodeIndex
		}
	}
	return earliest
}

func compareEpisodeString(left string, right string) int {
	return core.CompareEpisodeString(left, right)
}
