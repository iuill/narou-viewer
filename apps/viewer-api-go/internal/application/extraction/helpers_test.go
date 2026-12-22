package extraction

import (
	core "narou-viewer/apps/viewer-api-go/internal/extraction"
	"strings"
)

func (s *Service) WithSummaryRepository(repository SummaryRepository) *Service {
	if repository != nil {
		s.repository = repository
	}
	return s
}

func compareEpisodeString(left string, right string) int {
	return core.CompareEpisodeString(strings.TrimSpace(left), strings.TrimSpace(right))
}
