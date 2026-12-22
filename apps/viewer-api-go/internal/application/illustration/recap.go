package illustration

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/memos"
)

const (
	recapSourceKind      = "episode_recap"
	recapSummaryMaxRunes = 300
)

func validRecapSummary(summary string) bool {
	return summary != "" && utf8.RuneCountInString(summary) <= recapSummaryMaxRunes
}

func normalizeRecapSummary(summary string) string {
	summary = strings.TrimSpace(summary)
	if runes := []rune(summary); len(runes) > recapSummaryMaxRunes {
		return strings.TrimSpace(string(runes[:recapSummaryMaxRunes-1])) + "…"
	}
	return summary
}

// Resolve the source by TOC order, never by subtracting from an episode ID.
func (s *Service) targetScope(ctx context.Context, novel, episode string, recap bool) ([]library.TocEpisodeSummary, int, error) {
	scope, number, err := s.episodeScope(ctx, novel, episode)
	if err != nil || !recap {
		return scope, number, err
	}
	if number < 2 {
		return nil, 0, ErrNoPrevious
	}
	return scope[:number-1], number - 1, nil
}

func savedRecap(items []memos.Memo, episode string) Image {
	for _, item := range items {
		source := item.Source
		if source != nil && source.Kind == recapSourceKind && source.EpisodeIndex != nil &&
			*source.EpisodeIndex == episode && memos.AssetMIME(source.AssetID) != "" &&
			strings.Contains(item.Body, "](memo-asset:"+source.AssetID+")") {
			return imageFromMemo(item)
		}
	}
	return Image{}
}

func checkTargetSlot(db *memos.Store, episode string, plan Plan, recap bool) error {
	if !recap {
		return checkSlot(db, episode, plan)
	}
	if savedRecap(db.Memos(), episode).AssetID != "" {
		return ErrRecapExists
	}
	if db.IllustrationCount() >= memos.MaxIllustrations {
		return ErrMemoLimit
	}
	return nil
}

func (s *Service) Recap(ctx context.Context, novel, episode string) (Image, error) {
	scope, _, err := s.targetScope(ctx, novel, episode, true)
	if errors.Is(err, ErrNoPrevious) {
		return Image{}, nil
	}
	if err != nil {
		return Image{}, err
	}
	var result Image
	err = s.withMemoStore(novel, func(db *memos.Store) error {
		result = savedRecap(db.Memos(), scope[len(scope)-1].EpisodeIndex)
		return nil
	})
	return result, err
}
