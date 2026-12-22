package terms

import (
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
)

func BuildScopedResponse(stateDir, novelID, requestedBoundary, committedFrontier string, allowed map[string]bool, order episodeorder.Order) (TermsResponse, error) {
	return buildResponse(stateDir, novelID, requestedBoundary, committedFrontier, allowed, order)
}
