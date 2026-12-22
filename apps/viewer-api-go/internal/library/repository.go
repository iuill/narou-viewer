package library

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"narou-viewer/apps/viewer-api-go/internal/fetcher"
)

func (s *Service) ListWorksContext(ctx context.Context) ([]Work, error) {
	if s == nil || s.fetcherReader == nil {
		return []Work{}, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	works, err := s.fetcherReader.ListLibraryWorks(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]Work, 0, len(works))
	for _, work := range works {
		result = append(result, workFromFetcher(work))
	}
	return result, nil
}

func (s *Service) FindWork(novelID string) (Work, bool, error) {
	return s.findWork(context.Background(), novelID)
}

func (s *Service) FindWorksByNovelIDs(ctx context.Context, novelIDs []string) (map[string]Work, error) {
	matches := make(map[string]Work, len(novelIDs))
	if len(novelIDs) == 0 {
		return matches, nil
	}
	works, err := s.ListWorksContext(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[int]Work, len(works))
	bySite := make(map[string]Work, len(works))
	for _, work := range works {
		byID[work.ID] = work
		bySite[strings.ToLower(work.Site)+":"+work.SiteWorkID] = work
	}
	for _, novelID := range novelIDs {
		parsed := decodeNovelID(novelID)
		switch parsed.Kind {
		case novelIDPrefixSite:
			site, siteWorkID, valid := parseSiteNovelIDPayload(parsed.Value)
			if work, found := bySite[strings.ToLower(site)+":"+siteWorkID]; valid && found {
				matches[novelID] = work
			}
		case novelIDPrefixFetcher:
			workID, err := strconv.Atoi(parsed.Value)
			if work, found := byID[workID]; err == nil && workID > 0 && found {
				matches[novelID] = work
			}
		}
	}
	return matches, nil
}

func (s *Service) findWork(ctx context.Context, novelID string) (Work, bool, error) {
	parsed := decodeNovelID(novelID)
	switch parsed.Kind {
	case novelIDPrefixSite:
		site, siteWorkID, ok := parseSiteNovelIDPayload(parsed.Value)
		if !ok {
			return Work{}, false, nil
		}
		return s.findWorkBySiteWorkID(ctx, site, siteWorkID)
	case novelIDPrefixFetcher:
		id, err := strconv.Atoi(strings.TrimSpace(parsed.Value))
		if err != nil || id <= 0 {
			return Work{}, false, nil
		}
		return s.findWorkByID(ctx, id)
	default:
		return Work{}, false, nil
	}
}

func (s *Service) NovelExists(novelID string) (bool, error) {
	_, found, err := s.FindWork(novelID)
	return found, err
}

func (s *Service) EpisodeExists(ctx context.Context, novelID string, episodeIndex string) (bool, bool, error) {
	work, found, err := s.findWork(ctx, novelID)
	if err != nil || !found {
		return found, false, err
	}
	_, found, err = s.findEpisode(ctx, work.ID, episodeIndex)
	return true, found, err
}

func (s *Service) findWorkByID(ctx context.Context, workID int) (Work, bool, error) {
	works, err := s.ListWorksContext(ctx)
	if err != nil {
		return Work{}, false, err
	}
	for _, work := range works {
		if work.ID == workID {
			return work, true, nil
		}
	}
	return Work{}, false, nil
}

func (s *Service) findWorkBySiteWorkID(ctx context.Context, site string, siteWorkID string) (Work, bool, error) {
	works, err := s.ListWorksContext(ctx)
	if err != nil {
		return Work{}, false, err
	}
	for _, work := range works {
		if strings.EqualFold(work.Site, site) && work.SiteWorkID == siteWorkID {
			return work, true, nil
		}
	}
	return Work{}, false, nil
}

func (s *Service) ListEpisodeIndices(ctx context.Context, workID int) (map[string]bool, error) {
	episodes, err := s.listEpisodes(ctx, workID)
	if err != nil {
		return nil, err
	}
	indices := make(map[string]bool, len(episodes))
	for _, episode := range episodes {
		indices[episode.EpisodeID] = true
		indices[episode.DisplayIndex] = true
		indices[episode.SiteEpisodeID] = true
	}
	return indices, nil
}

func (s *Service) listEpisodes(ctx context.Context, workID int) ([]Episode, error) {
	if s == nil || s.fetcherReader == nil {
		return []Episode{}, nil
	}
	_, episodes, err := s.fetcherReader.GetLibraryToc(ctx, workID)
	if err != nil {
		if isFetcherNotFound(err) {
			return []Episode{}, nil
		}
		return nil, err
	}
	return episodesFromFetcher(workID, episodes), nil
}

func (s *Service) FindEpisode(workID int, episodeIndex string) (Episode, bool, error) {
	return s.findEpisode(context.Background(), workID, episodeIndex)
}

func (s *Service) findEpisode(ctx context.Context, workID int, episodeIndex string) (Episode, bool, error) {
	episodes, err := s.listEpisodes(ctx, workID)
	if err != nil {
		return Episode{}, false, err
	}
	for _, episode := range episodes {
		if episode.EpisodeID == episodeIndex || episode.DisplayIndex == episodeIndex || episode.SiteEpisodeID == episodeIndex {
			return episode, true, nil
		}
	}
	return Episode{}, false, nil
}

func workFromFetcher(work fetcher.LibraryWork) Work {
	return Work{
		ID:                  work.ID,
		Site:                work.Site,
		SiteName:            work.SiteName,
		SiteWorkID:          work.SiteWorkID,
		SourceURL:           work.SourceURL,
		Title:               work.Title,
		Author:              work.Author,
		Story:               work.Story,
		Directory:           work.Directory,
		FetchedAt:           work.FetchedAt,
		EpisodeLen:          work.EpisodeLen,
		SavedEpisodeLen:     work.SavedEpisodeLen,
		FetchStatus:         work.FetchStatus,
		LastFetchError:      work.LastFetchError,
		LastFailedEpisodeID: work.LastFailedEpisodeID,
		ResumeEpisodeID:     work.ResumeEpisodeID,
		ExpectedEpisodeLen:  work.ExpectedEpisodeLen,
	}
}

func episodeFromFetcher(workID int, episode fetcher.LibraryEpisode) Episode {
	return Episode{
		WorkID:         workID,
		EpisodeID:      episode.EpisodeID,
		SiteEpisodeID:  episode.SiteEpisodeID,
		SourceURL:      episode.SourceURL,
		SortOrder:      episode.SortOrder,
		DisplayIndex:   episode.DisplayIndex,
		Title:          episode.Title,
		Chapter:        episode.Chapter,
		Subchapter:     episode.Subchapter,
		PublishedAt:    episode.PublishedAt,
		UpdatedAt:      episode.UpdatedAt,
		ContentHash:    episode.ContentHash,
		FetchedAt:      episode.FetchedAt,
		BodyStatus:     episode.BodyStatus,
		LastFetchError: episode.LastFetchError,
		VolumeID:       episode.VolumeID,
		Kind:           episode.Kind,
	}
}

func isFetcherNotFound(err error) bool {
	var httpError *fetcher.HTTPError
	return errors.As(err, &httpError) && httpError.StatusCode == 404
}
