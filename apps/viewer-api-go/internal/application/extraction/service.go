package extraction

import (
	"context"
	"reflect"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/store"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

type Library interface {
	GetToc(ctx context.Context, novelID string) (*library.TocResponse, error)
}

type SummaryRepository interface {
	LoadForEpisodes(stateDir string, novelID string, upToEpisodeIndex string, episodeIndexes []string) (characters.SummaryResponse, bool, error)
}

type filesystemSummaryRepository struct{}

func (filesystemSummaryRepository) LoadForEpisodes(stateDir string, novelID string, upToEpisodeIndex string, episodeIndexes []string) (characters.SummaryResponse, bool, error) {
	return characters.LoadSummaryForEpisodes(stateDir, novelID, upToEpisodeIndex, episodeIndexes)
}

type Service struct {
	stateDir   string
	library    Library
	settings   SettingsProvider
	generator  Generator
	repository SummaryRepository
}

func NewService(stateDir string, library Library, settings SettingsProvider, generator Generator) *Service {
	return &Service{
		stateDir:   stateDir,
		library:    library,
		settings:   normalizeSettingsProvider(settings),
		generator:  generator,
		repository: filesystemSummaryRepository{},
	}
}

func normalizeSettingsProvider(settings SettingsProvider) SettingsProvider {
	if settings == nil {
		return nil
	}
	value := reflect.ValueOf(settings)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		if value.IsNil() {
			return nil
		}
	}
	return settings
}

func (s *Service) WithSummaryRepository(repository SummaryRepository) *Service {
	if repository != nil {
		s.repository = repository
	}
	return s
}

func (s *Service) Result(ctx context.Context, novelID string, upToEpisodeIndex string, options RequestOptions) (Result, error) {
	novelTitle, episodeIndexes := s.tocContext(ctx, novelID)
	profile, generationMode, resolvedProfile, err := s.resolveGenerationContext(options)
	if err != nil {
		return Result{}, err
	}
	var reasoning *ai.OpenRouterReasoningRequest
	if resolvedProfile != nil {
		resolved, resolveErr := ai.ResolveOpenRouterReasoningRequest(ai.OpenRouterConfig{
			ReasoningEffort:   resolvedProfile.ReasoningEffort,
			RequireParameters: resolvedProfile.RequireParameters,
		})
		if resolveErr != nil {
			return Result{}, resolveErr
		}
		reasoning = &resolved
	}

	summary, projectedTerms, err := s.resolveSummary(ctx, novelID, upToEpisodeIndex, episodeIndexes, resolvedProfile, options)
	if err != nil {
		return Result{}, err
	}

	return Result{
		NovelID:                   summary.NovelID,
		NovelTitle:                novelTitle,
		UpToEpisodeIndex:          summary.UpToEpisodeIndex,
		ProcessedUpToEpisodeIndex: summary.ProcessedUpToEpisodeIndex,
		ProfileID:                 profileID(profile),
		ProfileLabel:              profileLabel(profile),
		GenerationMode:            generationMode,
		GenerationStrategy:        NormalizeGenerationStrategy(options.GenerationStrategy),
		ModelID:                   profileModelID(profile),
		Reasoning:                 reasoning,
		Characters:                summary.Characters,
		Terms:                     projectedTerms,
	}, nil
}

func (s *Service) tocContext(ctx context.Context, novelID string) (string, []string) {
	if s == nil || s.library == nil {
		return "", nil
	}
	toc, err := s.library.GetToc(ctx, novelID)
	if err != nil || toc == nil {
		return "", nil
	}
	return toc.Title, episodeIndexesFromToc(toc.Episodes)
}

func (s *Service) resolveGenerationContext(options RequestOptions) (*ai.Profile, string, *store.ResolvedAIGenerationConfig, error) {
	var profile *ai.Profile
	generationMode := "heuristic"
	if s != nil && s.settings != nil {
		settings, err := s.settings.GetAIGenerationSettings()
		if err != nil {
			return nil, "", nil, err
		}
		profile = resolveActiveAIProfile(settings)
		if settings.EffectiveGenerationMode != "" {
			generationMode = settings.EffectiveGenerationMode
		}
	}
	var resolvedProfile *store.ResolvedAIGenerationConfig
	if options.ProfileResolution {
		resolvedProfile = options.ResolvedConfig
		if resolvedProfile != nil {
			generationMode = "openrouter"
			profile = &ai.Profile{
				ID:       resolvedProfile.ProfileID,
				Label:    resolvedProfile.ProfileLabel,
				Provider: "openrouter",
				ModelID:  &resolvedProfile.ModelID,
			}
		}
	}
	return profile, generationMode, resolvedProfile, nil
}

func (s *Service) resolveSummary(ctx context.Context, novelID string, upToEpisodeIndex string, episodeIndexes []string, resolvedProfile *store.ResolvedAIGenerationConfig, options RequestOptions) (characters.SummaryResponse, []terms.Term, error) {
	if s == nil || s.repository == nil {
		return emptyReadySummary(novelID, upToEpisodeIndex), []terms.Term{}, nil
	}
	if options.PreviewOnly {
		loaded, ok, err := s.repository.LoadForEpisodes(s.stateDir, novelID, upToEpisodeIndex, episodeIndexes)
		if err != nil {
			return characters.SummaryResponse{}, nil, err
		}
		if ok && loaded.Status == "ready" && !options.ProfileResolution {
			projected, err := s.loadProjectedTerms(novelID, upToEpisodeIndex, loaded.ProcessedUpToEpisodeIndex, episodeIndexes)
			return loaded, projected, err
		}
		if s.generator == nil {
			return emptyReadySummary(novelID, upToEpisodeIndex), []terms.Term{}, nil
		}
		unlock := s.generator.LockTarget(novelID, upToEpisodeIndex)
		defer unlock()
		preview, err := s.generator.GeneratePreview(ctx, novelID, upToEpisodeIndex, resolvedProfile, options.GenerationStrategy, options.BatchProgressSink, episodeIndexes, options.SummaryInputs)
		return characters.SummaryResponse{Status: "ready", NovelID: preview.NovelID, UpToEpisodeIndex: preview.UpToEpisodeIndex, ProcessedUpToEpisodeIndex: preview.ProcessedUpToEpisodeIndex, Characters: preview.Characters}, preview.Terms, err
	}

	loaded, ok, err := s.repository.LoadForEpisodes(s.stateDir, novelID, upToEpisodeIndex, episodeIndexes)
	if err != nil {
		return characters.SummaryResponse{}, nil, err
	}
	if ok && loaded.Status == "ready" && !options.ProfileResolution {
		projected, err := s.loadProjectedTerms(novelID, upToEpisodeIndex, loaded.ProcessedUpToEpisodeIndex, episodeIndexes)
		return loaded, projected, err
	}
	if s.generator != nil {
		if _, err := s.generator.GenerateAndSave(ctx, novelID, upToEpisodeIndex, resolvedProfile, options.GenerationStrategy, options.BatchProgressSink); err != nil {
			return characters.SummaryResponse{}, nil, err
		}
	}
	loaded, ok, err = s.repository.LoadForEpisodes(s.stateDir, novelID, upToEpisodeIndex, episodeIndexes)
	if err != nil {
		return characters.SummaryResponse{}, nil, err
	}
	if ok {
		projected, err := s.loadProjectedTerms(novelID, upToEpisodeIndex, loaded.ProcessedUpToEpisodeIndex, episodeIndexes)
		return loaded, projected, err
	}
	return emptyReadySummary(novelID, upToEpisodeIndex), []terms.Term{}, nil
}

func (s *Service) loadProjectedTerms(novelID string, upToEpisodeIndex string, committedFrontier *string, episodeIndexes []string) ([]terms.Term, error) {
	if s == nil || committedFrontier == nil {
		return []terms.Term{}, nil
	}
	response, err := terms.BuildResponse(s.stateDir, novelID, upToEpisodeIndex, *committedFrontier, episodeorder.FromIDs(episodeIndexes))
	if err != nil {
		return nil, err
	}
	return response.Terms, nil
}

func emptyReadySummary(novelID string, upToEpisodeIndex string) characters.SummaryResponse {
	return characters.SummaryResponse{
		Status:                    "ready",
		NovelID:                   novelID,
		UpToEpisodeIndex:          upToEpisodeIndex,
		ProcessedUpToEpisodeIndex: &upToEpisodeIndex,
		Characters:                []characters.Character{},
	}
}

func episodeIndexesFromToc(episodes []library.TocEpisodeSummary) []string {
	values := make([]string, 0, len(episodes))
	for _, episode := range episodes {
		values = append(values, episode.EpisodeIndex)
	}
	return values
}

func resolveActiveAIProfile(settings ai.SettingsResponse) *ai.Profile {
	profiles := settings.Settings.Profiles
	if settings.Settings.SelectedProfileID != nil {
		for i := range profiles {
			if profiles[i].ID == *settings.Settings.SelectedProfileID {
				return &profiles[i]
			}
		}
	}
	if len(profiles) == 0 {
		return nil
	}
	return &profiles[0]
}

func profileID(profile *ai.Profile) *string {
	if profile == nil {
		return nil
	}
	return &profile.ID
}

func profileLabel(profile *ai.Profile) *string {
	if profile == nil {
		return nil
	}
	return &profile.Label
}

func profileModelID(profile *ai.Profile) *string {
	if profile == nil {
		return nil
	}
	return profile.ModelID
}
