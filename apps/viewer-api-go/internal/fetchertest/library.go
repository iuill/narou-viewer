// Package fetchertest provides synthetic responses for the library API.
package fetchertest

import (
	"context"
	"fmt"

	"narou-viewer/apps/viewer-api-go/internal/fetcher"
)

type Library struct {
	Works        []fetcher.LibraryWork
	Episodes     map[int][]fetcher.LibraryEpisode
	Payloads     map[string]fetcher.LibraryEpisodeResponse
	ListWorksErr error
}

func (f Library) ListLibraryWorks(context.Context) ([]fetcher.LibraryWork, error) {
	return f.Works, f.ListWorksErr
}

func (f Library) GetLibraryToc(_ context.Context, workID int) (fetcher.LibraryWork, []fetcher.LibraryEpisode, error) {
	for _, work := range f.Works {
		if work.ID == workID {
			return work, f.Episodes[workID], nil
		}
	}
	return fetcher.LibraryWork{}, nil, &fetcher.HTTPError{StatusCode: 404}
}

func (f Library) GetLibraryEpisode(_ context.Context, workID int, episodeID string) (fetcher.LibraryEpisodeResponse, error) {
	payload, ok := f.Payloads[fmt.Sprintf("%d:%s", workID, episodeID)]
	if !ok {
		return fetcher.LibraryEpisodeResponse{}, &fetcher.HTTPError{StatusCode: 404}
	}
	return payload, nil
}

func (f Library) ListLibraryTocs(_ context.Context, workIDs []int) (map[int][]fetcher.LibraryEpisode, error) {
	result := make(map[int][]fetcher.LibraryEpisode, len(workIDs))
	for _, workID := range workIDs {
		if episodes, ok := f.Episodes[workID]; ok {
			result[workID] = episodes
		}
	}
	return result, nil
}
