package characters

import (
	"database/sql"
	"errors"
	"sort"
	"strings"

	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
	"narou-viewer/apps/viewer-api-go/internal/novelstate"
)

func LoadSummary(stateDir string, novelID string, upToEpisodeIndex string) (SummaryResponse, bool, error) {
	return LoadSummaryForEpisodes(stateDir, novelID, upToEpisodeIndex, nil)
}

func LoadSummaryForEpisodes(stateDir string, novelID string, upToEpisodeIndex string, episodeIndexes []string) (SummaryResponse, bool, error) {
	var result SummaryResponse
	var found bool
	err := extractiondb.Snapshot(stateDir, novelID, func(tx *sql.Tx) error {
		var err error
		result, found, err = loadSummary(tx, novelID, upToEpisodeIndex, episodeIndexes)
		return err
	})
	return result, found, err
}

func loadSummary(tx *sql.Tx, novelID, upToEpisodeIndex string, episodeIndexes []string) (SummaryResponse, bool, error) {
	order := episodeorder.FromIDs(episodeIndexes)
	header, records, ok, err := extractiondb.Read[profilesHeader, characterProfile](tx, extractiondb.Profiles, true)
	if err != nil || !ok {
		return SummaryResponse{}, false, err
	}
	doc := profilesDocument{profilesHeader: header, Characters: records}
	processed, err := committedProfileFrontier(tx, doc.ProcessedUpToEpisodeIndex, episodeIndexes, order)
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

func LoadCommittedFrontierForEpisodes(stateDir, novelID, _ string, episodeIndexes []string) (string, error) {
	var frontier string
	err := extractiondb.Snapshot(stateDir, novelID, func(tx *sql.Tx) error {
		var err error
		frontier, err = CommittedFrontier(tx, episodeIndexes)
		return err
	})
	return frontier, err
}

func CommittedFrontier(tx *sql.Tx, ids []string) (string, error) {
	header, _, ok, err := extractiondb.Read[profilesHeader, characterProfile](tx, extractiondb.Profiles, false)
	if err != nil || !ok {
		return "", err
	}
	frontier, err := committedProfileFrontier(tx, header.ProcessedUpToEpisodeIndex, ids, episodeorder.FromIDs(ids))
	if err != nil || frontier == nil {
		return "", err
	}
	return *frontier, nil
}

func PreviewCommittedTOC(stateDir, novelID string, episodeIndexes []string, order episodeorder.Order) (CommittedTOC, error) {
	var result CommittedTOC
	err := extractiondb.Snapshot(stateDir, novelID, func(tx *sql.Tx) error {
		header, _, ok, err := extractiondb.Read[profilesHeader, characterProfile](tx, extractiondb.Profiles, false)
		if err != nil || !ok || header.ProcessedUpToEpisodeIndex == nil {
			return err
		}
		events, _, err := readCharacterEventsTx(tx, false)
		if err != nil {
			return err
		}
		result, err = committedTOC(events.characterEventsHeader, *header.ProcessedUpToEpisodeIndex, episodeIndexes, order)
		return err
	})
	return result, err
}

func committedProfileFrontier(tx *sql.Tx, processed *string, episodeIndexes []string, order episodeorder.Order) (*string, error) {
	if processed == nil || order == nil {
		return processed, nil
	}
	events, _, err := readCharacterEventsTx(tx, false)
	if err != nil {
		return nil, err
	}
	prefix, err := committedTOC(events.characterEventsHeader, *processed, episodeIndexes, order)
	if err != nil && !errors.Is(err, episodeorder.ErrStateBoundary) {
		return nil, err
	}
	if prefix.Through == "" {
		return nil, nil
	}
	return &prefix.Through, nil
}

func SaveHeuristicSummary(stateDir, novelID, boundary string, episodes []HeuristicEpisode) error {
	return novelstate.WithLock(novelID, func() error {
		return extractiondb.Update(stateDir, novelID, func(tx *sql.Tx) error {
			return SaveHeuristicSummaryTx(tx, novelID, boundary, episodes)
		})
	})
}

func SaveHeuristicSummaryTx(tx *sql.Tx, novelID, boundary string, episodes []HeuristicEpisode) error {
	return extractiondb.Replace(tx, extractiondb.Profiles, profilesHeader{
		SchemaVersion: characterProfilesSchemaVersion, NovelID: novelID, ProcessedUpToEpisodeIndex: &boundary,
	}, buildHeuristicProfiles(novelID, boundary, episodes))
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
		return extractiondb.Update(stateDir, novelID, func(tx *sql.Tx) error {
			return SaveGeneratedSummaryTx(tx, novelID, processedUpToEpisodeIndex, generated, episodes, options)
		})
	})
}

func SaveGeneratedSummaryTx(tx *sql.Tx, novelID, processedUpToEpisodeIndex string, generated []GeneratedCharacter, episodes []HeuristicEpisode, options SaveGeneratedSummaryOptions) error {
	assigned, eventsDoc, err := assignGeneratedCharacterIDs(tx, novelID, processedUpToEpisodeIndex, generated)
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
	return writeGeneratedEventsAndProfiles(tx, novelID, eventsDoc)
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
		return extractiondb.Update(stateDir, novelID, func(tx *sql.Tx) error {
			return TrimGeneratedTailTx(tx, novelID, boundary, cutoff, order)
		})
	})
}

func TrimGeneratedTailTx(tx *sql.Tx, novelID, boundary, cutoff string, order episodeorder.Order) error {
	doc, ok, err := readCharacterEventsTx(tx, true)
	if err != nil {
		return err
	}
	if !ok {
		return episodeorder.ErrStateBoundary
	}
	truncateGeneratedEvents(&doc, cutoff, order)
	doc.ProcessedUpToEpisodeIndex = &boundary
	return writeGeneratedEventsAndProfiles(tx, novelID, doc)
}

func writeGeneratedEventsAndProfiles(tx *sql.Tx, novelID string, eventsDoc characterEventsDocument) error {
	if err := extractiondb.Replace(tx, extractiondb.Events, eventsDoc.characterEventsHeader, eventsDoc.Characters); err != nil {
		return err
	}
	return writeProfilesFromEvents(tx, novelID, eventsDoc)
}

func writeProfilesFromEvents(tx *sql.Tx, novelID string, doc characterEventsDocument) error {
	return extractiondb.Replace(tx, extractiondb.Profiles, profilesHeader{
		SchemaVersion: characterProfilesSchemaVersion, NovelID: novelID,
		ProcessedUpToEpisodeIndex: doc.ProcessedUpToEpisodeIndex, IdentityMergeEvents: doc.IdentityMergeEvents,
	}, eventRecordsToProfiles(doc.Characters))
}

func MaterializeGeneratedSummary(stateDir string, novelID string) (bool, error) {
	// The SQLite commit already publishes the derived profile atomically.
	_, exists, err := loadCharacterEvents(stateDir, novelID, false)
	return exists, err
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
