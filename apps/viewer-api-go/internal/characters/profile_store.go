package characters

import (
	"errors"
	"path/filepath"
	"sort"
	"strings"

	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/novelstate"
	"narou-viewer/apps/viewer-api-go/internal/state/schemaguard"
)

func LoadSummary(stateDir string, novelID string, upToEpisodeIndex string) (SummaryResponse, bool, error) {
	return LoadSummaryForEpisodes(stateDir, novelID, upToEpisodeIndex, nil)
}

func LoadSummaryForEpisodes(stateDir string, novelID string, upToEpisodeIndex string, episodeIndexes []string) (SummaryResponse, bool, error) {
	order := episodeorder.FromIDs(episodeIndexes)
	doc, ok, err := loadReadableProfiles(stateDir, novelID, upToEpisodeIndex, order, true)
	if err != nil || !ok {
		return SummaryResponse{}, false, err
	}
	processed, err := committedProfileFrontier(stateDir, novelID, doc.ProcessedUpToEpisodeIndex, episodeIndexes, order)
	if err != nil {
		return SummaryResponse{}, false, err
	}
	status := "ready"
	visibilityBoundary := upToEpisodeIndex
	if processed == nil || !order.Contains(upToEpisodeIndex) {
		status = "not_generated"
	} else if order.Before(*processed, upToEpisodeIndex) {
		status = "partial"
		visibilityBoundary = *processed
	}
	characters := []Character{}
	if status == "ready" || status == "partial" {
		profiles := doc.Characters
		if len(doc.IdentityMergeEvents) > 0 {
			records := mergeIdentityCharacterEventRecordsAtBoundary(profilesToEventRecords(doc.Characters), doc.IdentityMergeEvents, visibilityBoundary, order)
			profiles = eventRecordsToProfiles(records)
		}
		visibleProfiles := []characterProfile{}
		for _, profile := range profiles {
			if !order.Within(profile.FirstAppearanceEpisodeIndex, visibilityBoundary) {
				continue
			}
			visibleProfiles = append(visibleProfiles, profile)
		}
		importanceByCharacterID := buildImportanceClassifications(visibleProfiles, episodeIndexes, visibilityBoundary)
		for _, profile := range visibleProfiles {
			character := profile.toCharacter(visibilityBoundary, importanceByCharacterID[profile.CharacterID], order)
			if character.CanonicalName != "" {
				characters = append(characters, character)
			}
		}
		sort.SliceStable(characters, func(i, j int) bool {
			leftOrder := importanceOrder(characters[i].Importance)
			rightOrder := importanceOrder(characters[j].Importance)
			if leftOrder != rightOrder {
				return leftOrder < rightOrder
			}
			episodeDiff := order.Compare(characters[i].FirstAppearanceEpisodeIndex, characters[j].FirstAppearanceEpisodeIndex)
			if episodeDiff != 0 {
				return episodeDiff < 0
			}
			return characters[i].CanonicalName < characters[j].CanonicalName
		})
	}
	return SummaryResponse{
		Status:                    status,
		NovelID:                   novelID,
		UpToEpisodeIndex:          upToEpisodeIndex,
		ProcessedUpToEpisodeIndex: processed,
		Characters:                characters,
	}, true, nil
}

// LoadCommittedFrontierForEpisodes applies the same profile recovery and TOC
// boundary as the character list without retaining or projecting any characters.
func LoadCommittedFrontierForEpisodes(stateDir, novelID, upToEpisodeIndex string, episodeIndexes []string) (string, error) {
	order := episodeorder.FromIDs(episodeIndexes)
	doc, ok, err := loadReadableProfiles(stateDir, novelID, upToEpisodeIndex, order, false)
	if err != nil || !ok {
		return "", err
	}
	frontier, err := committedProfileFrontier(stateDir, novelID, doc.ProcessedUpToEpisodeIndex, episodeIndexes, order)
	if err != nil || frontier == nil {
		return "", err
	}
	return *frontier, nil
}

func committedProfileFrontier(stateDir, novelID string, processed *string, episodeIndexes []string, order episodeorder.Order) (*string, error) {
	if processed == nil || order == nil {
		return processed, nil
	}
	prefix, err := LoadCommittedTOC(stateDir, novelID, *processed, episodeIndexes, order)
	if err != nil && !errors.Is(err, episodeorder.ErrStateBoundary) {
		return nil, err
	}
	if prefix.Through == "" {
		return nil, nil
	}
	return &prefix.Through, nil
}

func loadReadableProfiles(stateDir, novelID, boundary string, order episodeorder.Order, keepRecords bool) (profilesDocument, bool, error) {
	path := filepath.Join(stateDir, "character_profiles", novelID+".yaml")
	var doc profilesDocument
	ok, _, err := readCharacterProfiles(path, &doc, keepRecords)
	if err != nil {
		if _, isGuardError := schemaguard.AsGuardError(err); !isGuardError {
			return profilesDocument{}, false, err
		}
		materialized, materializeErr := MaterializeGeneratedSummary(stateDir, novelID)
		if materializeErr != nil || !materialized {
			return profilesDocument{}, false, materializeErr
		}
		ok, _, err = readCharacterProfiles(path, &doc, keepRecords)
		if err != nil {
			return profilesDocument{}, false, err
		}
	}
	if shouldMaterializeGeneratedSummary(stateDir, novelID, boundary, ok, doc.profilesHeader, order) {
		materialized, err := MaterializeGeneratedSummary(stateDir, novelID)
		if err != nil {
			return profilesDocument{}, false, err
		}
		if materialized {
			ok, _, err = readCharacterProfiles(path, &doc, keepRecords)
			if err != nil {
				return profilesDocument{}, false, err
			}
		}
	}
	return doc, ok, nil
}

func shouldMaterializeGeneratedSummary(stateDir string, novelID string, upToEpisodeIndex string, profileExists bool, profile profilesHeader, order episodeorder.Order) bool {
	if !profileExists || profile.ProcessedUpToEpisodeIndex == nil {
		return true
	}
	if order.Within(upToEpisodeIndex, *profile.ProcessedUpToEpisodeIndex) {
		return false
	}
	events, ok, err := loadCharacterEventsMetadata(stateDir, novelID)
	if err != nil || !ok || events.ProcessedUpToEpisodeIndex == nil {
		return false
	}
	return order.Within(*profile.ProcessedUpToEpisodeIndex, *events.ProcessedUpToEpisodeIndex)
}

func SaveHeuristicSummary(stateDir string, novelID string, processedUpToEpisodeIndex string, episodes []HeuristicEpisode) error {
	return novelstate.WithLock(novelID, func() error {
		path := filepath.Join(stateDir, "character_profiles", novelID+".yaml")
		if err := prepareCharacterProfileForWrite(path); err != nil {
			return err
		}
		return writeCharacterYAMLAtomic(path, profilesHeader{
			SchemaVersion:             characterProfilesSchemaVersion,
			NovelID:                   novelID,
			ProcessedUpToEpisodeIndex: &processedUpToEpisodeIndex,
		}, buildHeuristicProfiles(novelID, processedUpToEpisodeIndex, episodes))
	})
}

func SaveGeneratedSummary(stateDir string, novelID string, processedUpToEpisodeIndex string, generated []GeneratedCharacter) error {
	return SaveGeneratedSummaryWithEpisodes(stateDir, novelID, processedUpToEpisodeIndex, generated, nil)
}

func SaveGeneratedSummaryWithEpisodes(stateDir string, novelID string, processedUpToEpisodeIndex string, generated []GeneratedCharacter, episodes []HeuristicEpisode, unresolvedMentions ...[]GeneratedUnresolvedMention) error {
	options := SaveGeneratedSummaryOptions{}
	if len(unresolvedMentions) > 0 {
		options.UnresolvedMentions = unresolvedMentions[0]
		options.SetUnresolvedMentions = true
	}
	return SaveGeneratedSummaryWithOptions(stateDir, novelID, processedUpToEpisodeIndex, generated, episodes, options)
}

func SaveGeneratedSummaryWithOptions(stateDir string, novelID string, processedUpToEpisodeIndex string, generated []GeneratedCharacter, episodes []HeuristicEpisode, options SaveGeneratedSummaryOptions) error {
	return novelstate.WithLock(novelID, func() error {
		assigned, eventsDoc, err := assignGeneratedCharacterIDs(stateDir, novelID, processedUpToEpisodeIndex, generated)
		if err != nil {
			return err
		}
		replaceFromEpisodeIndex := strings.TrimSpace(options.ReplaceFromEpisodeIndex)
		if replaceFromEpisodeIndex != "" {
			truncateGeneratedEvents(&eventsDoc, replaceFromEpisodeIndex, options.TOCPositions)
		}
		applyGeneratedCharacterIDState(&eventsDoc, novelID, options)
		eventsDoc.Characters = mergeRetiredCharacterEventRecords(eventsDoc.Characters, eventsDoc.RetiredCharacterIDs)
		profiles := generatedCharactersToProfiles(novelID, processedUpToEpisodeIndex, assigned)
		applyGeneratedImportanceMetrics(profiles, episodes)
		existingEventRecords := eventsDoc.Characters
		eventsDoc.Characters = generatedCharactersToEventRecordsWithExisting(profiles, assigned, processedUpToEpisodeIndex, existingEventRecords)
		eventsDoc.Characters = preserveIdentityMergeSourceRecords(eventsDoc.Characters, eventsDoc.IdentityMergeEvents, existingEventRecords)
		if options.SetUnresolvedMentions {
			eventsDoc.UnresolvedMentions = unresolvedMentionsToEventRecords(options.UnresolvedMentions)
		}
		eventsDoc.EpisodeEtags = mergeEpisodeEtags(eventsDoc.EpisodeEtags, episodes, options.TOCPositions)
		return writeGeneratedEventsAndProfiles(stateDir, novelID, eventsDoc)
	})
}

func truncateGeneratedEvents(doc *characterEventsDocument, cutoff string, order episodeorder.Order) {
	doc.Characters = truncateCharacterEventRecordsBeforeEpisode(doc.Characters, cutoff, order)
	doc.IdentityMergeEvents = truncateIdentityMergeEventsBeforeEpisode(doc.IdentityMergeEvents, cutoff, order)
	doc.UnresolvedMentions = truncateUnresolvedMentionsBeforeEpisode(doc.UnresolvedMentions, cutoff, order)
	doc.EpisodeEtags = truncateEpisodeEtagsBeforeEpisode(doc.EpisodeEtags, cutoff, order)
}

// TrimGeneratedTail prunes existing records directly, without rebuilding facts
// and mentions from generated characters or reassigning their IDs.
func TrimGeneratedTail(stateDir, novelID, boundary, cutoff string, order episodeorder.Order) error {
	return novelstate.WithLock(novelID, func() error {
		doc, ok, err := loadCharacterEventsDocument(stateDir, novelID)
		if err != nil {
			return err
		}
		if !ok {
			return episodeorder.ErrStateBoundary
		}
		truncateGeneratedEvents(&doc, cutoff, order)
		doc.ProcessedUpToEpisodeIndex = &boundary
		return writeGeneratedEventsAndProfiles(stateDir, novelID, doc)
	})
}

func writeGeneratedEventsAndProfiles(stateDir, novelID string, eventsDoc characterEventsDocument) error {
	profilePath := filepath.Join(stateDir, "character_profiles", novelID+".yaml")
	if err := prepareCharacterProfileForWrite(profilePath); err != nil {
		return err
	}
	if err := writeCharacterYAMLAtomic(filepath.Join(stateDir, "character_events", novelID+".yaml"), eventsDoc.characterEventsHeader, eventsDoc.Characters); err != nil {
		return err
	}
	return writeProfilesFromEvents(profilePath, novelID, eventsDoc)
}

func writeProfilesFromEvents(path string, novelID string, doc characterEventsDocument) error {
	return writeCharacterYAMLAtomic(path, profilesHeader{
		SchemaVersion:             characterProfilesSchemaVersion,
		NovelID:                   novelID,
		ProcessedUpToEpisodeIndex: doc.ProcessedUpToEpisodeIndex,
		IdentityMergeEvents:       doc.IdentityMergeEvents,
	}, eventRecordsToProfiles(doc.Characters))
}

func MaterializeGeneratedSummary(stateDir string, novelID string) (bool, error) {
	materialized := false
	err := novelstate.WithLock(novelID, func() error {
		profilePath := filepath.Join(stateDir, "character_profiles", novelID+".yaml")
		if err := prepareCharacterProfileForWrite(profilePath); err != nil {
			return err
		}
		doc, ok, err := loadCharacterEventsDocument(stateDir, novelID)
		if err != nil || !ok || doc.ProcessedUpToEpisodeIndex == nil {
			return err
		}
		if err := writeProfilesFromEvents(profilePath, novelID, doc); err != nil {
			return err
		}
		materialized = true
		return nil
	})
	return materialized, err
}

func LoadGeneratedCharacters(stateDir string, novelID string) ([]GeneratedCharacter, *string, bool, error) {
	doc, ok, err := loadCharacterEventsDocument(stateDir, novelID)
	if err != nil || !ok {
		if err != nil {
			return nil, nil, false, err
		}
		// A legacy profile can still be materialized through the migration path.
		if doc.ProcessedUpToEpisodeIndex == nil && len(doc.Characters) == 0 {
			return nil, nil, false, nil
		}
	}
	records := doc.Characters
	if doc.ProcessedUpToEpisodeIndex != nil {
		records = mergeIdentityCharacterEventRecordsAtBoundary(records, doc.IdentityMergeEvents, *doc.ProcessedUpToEpisodeIndex, nil)
	}
	return eventRecordsToGeneratedCharacters(records), doc.ProcessedUpToEpisodeIndex, doc.ProcessedUpToEpisodeIndex != nil || len(doc.Characters) > 0, nil
}

func LoadGeneratedCharacterState(stateDir string, novelID string) ([]GeneratedCharacter, []GeneratedIdentityMergeEvent, *string, bool, error) {
	doc, ok, err := loadCharacterEventsDocument(stateDir, novelID)
	if err != nil || !ok {
		if err != nil {
			return nil, nil, nil, false, err
		}
		if doc.ProcessedUpToEpisodeIndex == nil && len(doc.Characters) == 0 {
			return nil, nil, nil, false, nil
		}
	}
	return eventRecordsToGeneratedCharacters(doc.Characters), generatedIdentityMergeEvents(doc.IdentityMergeEvents), doc.ProcessedUpToEpisodeIndex, doc.ProcessedUpToEpisodeIndex != nil || len(doc.Characters) > 0, nil
}

func LoadGeneratedCharactersBeforeEpisode(stateDir string, novelID string, fromEpisodeIndex string) ([]GeneratedCharacter, *string, bool, error) {
	fromEpisodeIndex = strings.TrimSpace(fromEpisodeIndex)
	if fromEpisodeIndex == "" {
		return LoadGeneratedCharacters(stateDir, novelID)
	}
	doc, ok, err := loadCharacterEventsDocument(stateDir, novelID)
	if err != nil || !ok {
		if err != nil {
			return nil, nil, false, err
		}
		if doc.ProcessedUpToEpisodeIndex == nil && len(doc.Characters) == 0 {
			return nil, nil, false, nil
		}
	}
	truncated := truncateCharacterEventRecordsBeforeEpisode(doc.Characters, fromEpisodeIndex, nil)
	processed := previousProcessedEpisodeIndex(doc.ProcessedUpToEpisodeIndex, fromEpisodeIndex, nil)
	if processed != nil {
		truncated = mergeIdentityCharacterEventRecordsAtBoundary(truncated, doc.IdentityMergeEvents, *processed, nil)
	}
	return eventRecordsToGeneratedCharacters(truncated), processed, true, nil
}

func LoadGeneratedCharacterStateBeforeEpisode(stateDir string, novelID string, fromEpisodeIndex string, order episodeorder.Order) ([]GeneratedCharacter, []GeneratedIdentityMergeEvent, *string, bool, error) {
	fromEpisodeIndex = strings.TrimSpace(fromEpisodeIndex)
	if fromEpisodeIndex == "" {
		return LoadGeneratedCharacterState(stateDir, novelID)
	}
	doc, ok, err := loadCharacterEventsDocument(stateDir, novelID)
	if err != nil || !ok {
		if err != nil {
			return nil, nil, nil, false, err
		}
		if doc.ProcessedUpToEpisodeIndex == nil && len(doc.Characters) == 0 {
			return nil, nil, nil, false, nil
		}
	}
	truncated := truncateCharacterEventRecordsBeforeEpisode(doc.Characters, fromEpisodeIndex, order)
	processed := previousProcessedEpisodeIndex(doc.ProcessedUpToEpisodeIndex, fromEpisodeIndex, order)
	events := truncateIdentityMergeEventsBeforeEpisode(doc.IdentityMergeEvents, fromEpisodeIndex, order)
	return eventRecordsToGeneratedCharacters(truncated), generatedIdentityMergeEvents(events), processed, true, nil
}

func generatedIdentityMergeEvents(values []identityMergeEvent) []GeneratedIdentityMergeEvent {
	result := make([]GeneratedIdentityMergeEvent, 0, len(values))
	for _, value := range normalizeIdentityMergeEvents(values) {
		result = append(result, GeneratedIdentityMergeEvent{
			SourceCharacterID:     value.SourceCharacterID,
			TargetCharacterID:     value.TargetCharacterID,
			EffectiveEpisodeIndex: value.EffectiveEpisodeIndex,
		})
	}
	return result
}
