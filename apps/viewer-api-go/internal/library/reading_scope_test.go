package library

import "testing"

func TestReadingScopeUsesExactTOCOrder(t *testing.T) {
	toc := &TocResponse{Episodes: []TocEpisodeSummary{{EpisodeIndex: "9223372036854775808"}, {EpisodeIndex: "3"}, {EpisodeIndex: "1"}}}
	scope, err := toc.ReadingScope("1", "3")
	if err != nil || scope.CurrentNumber != 3 || scope.CurrentIndex() != "1" || scope.BoundaryNumber != 2 || scope.BoundaryIndex() != "3" || len(scope.AllowedEpisodes()) != 2 || cap(scope.AllowedEpisodes()) != 2 {
		t.Fatalf("unexpected scope: %+v, %v", scope, err)
	}
	for _, tc := range []struct {
		current, boundary string
		want              error
	}{
		{"1", "1", nil},
		{"3", "9223372036854775808", nil},
		{"3", "1", ErrFutureBoundary},
		{"1", "", ErrReadingBoundary},
		{"1", "03", ErrReadingBoundary},
		{"", "3", ErrCurrentEpisode},
		{"4", "3", ErrCurrentEpisode},
	} {
		if _, err := toc.ReadingScope(tc.current, tc.boundary); err != tc.want {
			t.Errorf("%q..%q: got %v, want %v", tc.current, tc.boundary, err, tc.want)
		}
	}
	toc.Episodes = append(toc.Episodes, TocEpisodeSummary{EpisodeIndex: "3"})
	if _, err := toc.ReadingScope("1", "3"); err != ErrReadingBoundary {
		t.Fatalf("ambiguous boundary: %v", err)
	}
}
