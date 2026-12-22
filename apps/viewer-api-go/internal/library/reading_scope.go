package library

import "errors"

var (
	ErrCurrentEpisode  = errors.New("current episode is not in the table of contents")
	ErrReadingBoundary = errors.New("reading boundary is not in the table of contents")
	ErrFutureBoundary  = errors.New("reading boundary is after the current episode")
)

// ReadingScope refers to one TOC snapshot. Positions are one-based and
// independent of the numeric values of episode IDs.
type ReadingScope struct {
	TOC            *TocResponse
	CurrentNumber  int
	BoundaryNumber int
}

func (s ReadingScope) CurrentIndex() string  { return s.TOC.Episodes[s.CurrentNumber-1].EpisodeIndex }
func (s ReadingScope) BoundaryIndex() string { return s.TOC.Episodes[s.BoundaryNumber-1].EpisodeIndex }
func (s ReadingScope) AllowedEpisodes() []TocEpisodeSummary {
	return s.TOC.Episodes[:s.BoundaryNumber:s.BoundaryNumber]
}

func (toc *TocResponse) ReadingScope(current, boundary string) (ReadingScope, error) {
	scope := ReadingScope{TOC: toc}
	for i, episode := range toc.Episodes {
		if current != "" && episode.EpisodeIndex == current {
			if scope.CurrentNumber != 0 {
				return ReadingScope{}, ErrCurrentEpisode
			}
			scope.CurrentNumber = i + 1
		}
		if boundary != "" && episode.EpisodeIndex == boundary {
			if scope.BoundaryNumber != 0 {
				return ReadingScope{}, ErrReadingBoundary
			}
			scope.BoundaryNumber = i + 1
		}
	}
	switch {
	case scope.CurrentNumber == 0:
		return ReadingScope{}, ErrCurrentEpisode
	case scope.BoundaryNumber == 0:
		return ReadingScope{}, ErrReadingBoundary
	case scope.BoundaryNumber > scope.CurrentNumber:
		return ReadingScope{}, ErrFutureBoundary
	}
	return scope, nil
}
