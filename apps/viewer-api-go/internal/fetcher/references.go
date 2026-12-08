package fetcher

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

type EpisodeReference struct {
	ID        string `json:"id"`
	SourceURL string `json:"sourceUrl"`
}

func episodeReferencesPath(workID int, episodeID string) string {
	return fmt.Sprintf("/api/v1/works/%d/episodes/%s/references", workID, url.PathEscape(episodeID))
}

func (c *Client) GetEpisodeReferences(ctx context.Context, workID int, episodeID string) ([]EpisodeReference, error) {
	return getJSON[[]EpisodeReference](c, ctx, episodeReferencesPath(workID, episodeID))
}

func (c *Client) GetEpisodeReferenceImage(ctx context.Context, workID int, episodeID, referenceID string, maxBytes int64) ([]byte, error) {
	return requestRawLimited(c, ctx, http.MethodGet, episodeReferencesPath(workID, episodeID)+"/"+url.PathEscape(referenceID), nil, maxBytes)
}
