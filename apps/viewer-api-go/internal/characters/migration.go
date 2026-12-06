package characters

import "strings"

func migrateLegacyProfilesToEvents(novelID string, profiles profilesDocument) characterEventsDocument {
	doc := emptyCharacterEventsDocument(novelID)
	doc.ProcessedUpToEpisodeIndex = profiles.ProcessedUpToEpisodeIndex
	doc.IdentityMergeEvents = append([]identityMergeEvent{}, profiles.IdentityMergeEvents...)
	doc.Characters = profilesToEventRecords(profiles.Characters)
	used := map[string]bool{}
	for _, record := range doc.Characters {
		if strings.TrimSpace(record.CharacterID) != "" {
			used[record.CharacterID] = true
		}
	}
	advanceNextStableCharacterOrdinal(novelID, &doc.NextCharacterOrdinal, used)
	return doc
}
