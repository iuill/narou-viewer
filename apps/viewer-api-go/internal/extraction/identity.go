package extraction

import (
	"sort"
	"strings"

	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

func MergeGeneratedCharacters(existing []characters.GeneratedCharacter, incoming []characters.GeneratedCharacter, order episodeorder.Order) []characters.GeneratedCharacter {
	merged := append([]characters.GeneratedCharacter{}, existing...)
	for _, next := range incoming {
		next.Aliases = FilterGeneratedCharacterAliases(next)
		matched := []int{}
		for index, current := range merged {
			if generatedCharactersShareIdentity(current, next) {
				matched = append(matched, index)
			}
		}
		if len(matched) == 0 {
			merged = append(merged, next)
			continue
		}
		combined := merged[matched[0]]
		for _, index := range matched[1:] {
			combined = MergeGeneratedCharacter(combined, merged[index], order)
		}
		combined = MergeGeneratedCharacter(combined, next, order)
		for index := len(matched) - 1; index >= 0; index-- {
			remove := matched[index]
			merged = append(merged[:remove], merged[remove+1:]...)
		}
		merged = append(merged, combined)
	}
	SortGeneratedCharacters(merged)
	return merged
}

func ReuseGeneratedCharacterIDsFromRegistry(generated []characters.GeneratedCharacter, registry []characters.GeneratedCharacter, state GenerationState, upToEpisodeIndex string, order episodeorder.Order) ([]characters.GeneratedCharacter, GenerationState) {
	if len(generated) == 0 || len(registry) == 0 {
		return generated, state
	}
	identityFrequency := IdentityFrequency(registry)
	idsByKey := map[string]map[string]bool{}
	for _, item := range registry {
		id := strings.TrimSpace(item.CharacterID)
		if id == "" {
			continue
		}
		firstAppearance := FirstNonEmptyString(item.FirstAppearanceEpisodeIndex, item.CanonicalEpisodeIndex)
		if strings.TrimSpace(upToEpisodeIndex) != "" && firstAppearance != "" && order.Compare(firstAppearance, upToEpisodeIndex) > 0 {
			continue
		}
		for _, key := range generatedMergeIdentityKeys(item) {
			key = strings.ToLower(strings.TrimSpace(key))
			if !ExactCandidateKey(key, identityFrequency) {
				continue
			}
			if idsByKey[key] == nil {
				idsByKey[key] = map[string]bool{}
			}
			idsByKey[key][id] = true
		}
	}
	uniqueIDByKey := map[string]string{}
	for key, ids := range idsByKey {
		if len(ids) != 1 {
			continue
		}
		for id := range ids {
			uniqueIDByKey[key] = id
		}
	}
	if len(uniqueIDByKey) == 0 {
		return generated, state
	}
	result := append([]characters.GeneratedCharacter{}, generated...)
	targets := make([]string, len(result))
	idRemap := map[string]string{}
	claimCounts := map[string]int{}
	occupiedIDs := map[string]int{}
	for _, item := range result {
		if id := strings.TrimSpace(item.CharacterID); id != "" {
			occupiedIDs[id]++
		}
	}
	for index, item := range result {
		targetID := ""
		for _, key := range generatedMergeIdentityKeys(item) {
			key = strings.ToLower(strings.TrimSpace(key))
			if !ExactCandidateKey(key, identityFrequency) {
				continue
			}
			id := uniqueIDByKey[key]
			if id == "" {
				continue
			}
			if targetID != "" && targetID != id {
				targetID = ""
				break
			}
			targetID = id
		}
		targets[index] = targetID
		if targetID != "" && targetID != strings.TrimSpace(item.CharacterID) {
			claimCounts[targetID]++
		}
	}
	for index, item := range result {
		currentID := strings.TrimSpace(item.CharacterID)
		targetID := targets[index]
		if targetID == "" || targetID == currentID || claimCounts[targetID] != 1 || occupiedIDs[targetID] != 0 {
			continue
		}
		result[index].CharacterID = targetID
		if currentID != "" {
			idRemap[currentID] = targetID
			state.RetiredCharacterIDs = append(state.RetiredCharacterIDs, characters.GeneratedRetiredCharacterID{CharacterID: currentID, MergedInto: targetID})
		}
	}
	if len(idRemap) > 0 {
		for index := range state.PersistenceCharacters {
			if targetID := idRemap[strings.TrimSpace(state.PersistenceCharacters[index].CharacterID)]; targetID != "" {
				state.PersistenceCharacters[index].CharacterID = targetID
			}
		}
		state.PersistenceCharacters = MergeGeneratedCharactersByID(state.PersistenceCharacters, order)
		for index := range state.IdentityMergeEvents {
			if targetID := idRemap[strings.TrimSpace(state.IdentityMergeEvents[index].SourceCharacterID)]; targetID != "" {
				state.IdentityMergeEvents[index].SourceCharacterID = targetID
			}
			if targetID := idRemap[strings.TrimSpace(state.IdentityMergeEvents[index].TargetCharacterID)]; targetID != "" {
				state.IdentityMergeEvents[index].TargetCharacterID = targetID
			}
		}
		state.IdentityMergeEvents = NormalizeGeneratedIdentityMergeEvents(state.IdentityMergeEvents)
		for index := range state.UnresolvedMentions {
			for candidateIndex, candidateID := range state.UnresolvedMentions[index].CandidateIDs {
				if targetID := idRemap[strings.TrimSpace(candidateID)]; targetID != "" {
					state.UnresolvedMentions[index].CandidateIDs[candidateIndex] = targetID
				}
			}
			state.UnresolvedMentions[index].CandidateIDs = NormalizeSummaryStringList(state.UnresolvedMentions[index].CandidateIDs)
		}
	}
	result = MergeGeneratedCharactersByID(result, order)
	state.RetiredCharacterIDs = NormalizeGeneratedRetiredCharacterIDs(state.RetiredCharacterIDs)
	return result, state
}

func MergeGeneratedCharactersByID(values []characters.GeneratedCharacter, tocOrder episodeorder.Order) []characters.GeneratedCharacter {
	byID := map[string]characters.GeneratedCharacter{}
	withoutID := []characters.GeneratedCharacter{}
	order := []string{}
	for _, value := range values {
		id := strings.TrimSpace(value.CharacterID)
		if id == "" {
			withoutID = append(withoutID, value)
			continue
		}
		if existing, ok := byID[id]; ok {
			byID[id] = MergeGeneratedCharacter(existing, value, tocOrder)
			continue
		}
		byID[id] = value
		order = append(order, id)
	}
	result := make([]characters.GeneratedCharacter, 0, len(withoutID)+len(byID))
	result = append(result, withoutID...)
	for _, id := range order {
		result = append(result, byID[id])
	}
	SortGeneratedCharacters(result)
	return result
}

func NormalizeGeneratedRetiredCharacterIDs(values []characters.GeneratedRetiredCharacterID) []characters.GeneratedRetiredCharacterID {
	byID := map[string]characters.GeneratedRetiredCharacterID{}
	for _, value := range values {
		id := strings.TrimSpace(value.CharacterID)
		if id == "" {
			continue
		}
		existing := byID[id]
		existing.CharacterID = id
		if mergedInto := strings.TrimSpace(value.MergedInto); mergedInto != "" {
			existing.MergedInto = mergedInto
		}
		byID[id] = existing
	}
	result := make([]characters.GeneratedRetiredCharacterID, 0, len(byID))
	for _, value := range byID {
		result = append(result, value)
	}
	sort.SliceStable(result, func(i, j int) bool {
		return result[i].CharacterID < result[j].CharacterID
	})
	return result
}

func ApplyDelta(novelID string, existing []characters.GeneratedCharacter, delta Delta, allocator *characters.GeneratedCharacterIDAllocator, order episodeorder.Order) ([]characters.GeneratedCharacter, int) {
	generated := append([]characters.GeneratedCharacter{}, existing...)
	changed := 0
	if len(delta.NewCharacters) > 0 {
		next := assignGeneratedCharactersForDelta(novelID, generated, MergeGeneratedCharacters(nil, delta.NewCharacters, order), allocator)
		for _, item := range next {
			before := len(generated)
			generated = MergeGeneratedCharacters(generated, []characters.GeneratedCharacter{item}, order)
			if len(generated) != before || strings.TrimSpace(item.CharacterID) != "" {
				changed++
			}
		}
	}
	for _, update := range delta.CharacterUpdates {
		if strings.TrimSpace(update.CharacterID) == "" {
			continue
		}
		index := GeneratedCharacterIndexByID(generated, update.CharacterID)
		if index < 0 {
			continue
		}
		generated[index] = MergeGeneratedCharacter(generated[index], update, order)
		changed++
	}
	generated, changed = ApplyMergeProposals(generated, delta.MergeProposals, changed, allocator, order)
	SortGeneratedCharacters(generated)
	return generated, changed
}

func ApplyDeltaWithoutMergeProposals(novelID string, existing []characters.GeneratedCharacter, delta Delta, allocator *characters.GeneratedCharacterIDAllocator, order episodeorder.Order) ([]characters.GeneratedCharacter, int) {
	delta.MergeProposals = nil
	return ApplyDelta(novelID, existing, delta, allocator, order)
}

func IdentityMergeEventsFromProposals(proposals []MergeProposal, effectiveEpisodeIndex string, generated []characters.GeneratedCharacter) []characters.GeneratedIdentityMergeEvent {
	knownIDs := map[string]bool{}
	for _, character := range generated {
		if id := strings.TrimSpace(character.CharacterID); id != "" {
			knownIDs[id] = true
		}
	}
	result := []characters.GeneratedIdentityMergeEvent{}
	for _, proposal := range proposals {
		sourceID := strings.TrimSpace(proposal.SourceCharacterID)
		targetID := strings.TrimSpace(proposal.TargetCharacterID)
		episodeIndex := FirstNonEmptyString(proposal.EffectiveEpisodeIndex, effectiveEpisodeIndex)
		if !IsAutoApplicableMergeConfidence(proposal.Confidence) || sourceID == "" || targetID == "" || sourceID == targetID || episodeIndex == "" || !knownIDs[sourceID] || !knownIDs[targetID] {
			continue
		}
		result = append(result, characters.GeneratedIdentityMergeEvent{SourceCharacterID: sourceID, TargetCharacterID: targetID, EffectiveEpisodeIndex: episodeIndex})
	}
	return NormalizeGeneratedIdentityMergeEvents(result)
}

func NormalizeGeneratedIdentityMergeEvents(values []characters.GeneratedIdentityMergeEvent) []characters.GeneratedIdentityMergeEvent {
	return characters.NormalizeGeneratedIdentityMergeEvents(values)
}

func orderIdentityEvents(events []characters.GeneratedIdentityMergeEvent, order episodeorder.Order) []characters.GeneratedIdentityMergeEvent {
	events = NormalizeGeneratedIdentityMergeEvents(events)
	if order != nil {
		sort.SliceStable(events, func(i, j int) bool {
			return order.Before(events[i].EffectiveEpisodeIndex, events[j].EffectiveEpisodeIndex)
		})
	}
	return events
}

func ApplyIdentityMergeEvents(generated []characters.GeneratedCharacter, events []characters.GeneratedIdentityMergeEvent, boundary string, order episodeorder.Order) []characters.GeneratedCharacter {
	mergedInto := map[string]string{}
	for _, event := range orderIdentityEvents(events, order) {
		if !order.Within(event.EffectiveEpisodeIndex, boundary) {
			continue
		}
		mergedInto[event.SourceCharacterID] = event.TargetCharacterID
	}
	resolveTarget := func(sourceID string) string {
		seen := map[string]bool{sourceID: true}
		targetID := mergedInto[sourceID]
		for targetID != "" {
			if seen[targetID] {
				return ""
			}
			seen[targetID] = true
			next := mergedInto[targetID]
			if next == "" {
				return targetID
			}
			targetID = next
		}
		return ""
	}
	byID := generatedCharacterMapByID(generated)
	ids := make([]string, 0, len(generated))
	for _, character := range generated {
		if id := strings.TrimSpace(character.CharacterID); id != "" {
			ids = append(ids, id)
		}
	}
	sources := sortedStringKeysFromMap(mergedInto)
	for _, sourceID := range sources {
		targetID := resolveTarget(sourceID)
		source, sourceOK := byID[sourceID]
		target, targetOK := byID[targetID]
		if !sourceOK || !targetOK || sourceID == targetID {
			continue
		}
		merged := MergeGeneratedCharacter(target, source, order)
		merged.CharacterID = targetID
		byID[targetID] = merged
		delete(byID, sourceID)
	}
	result := make([]characters.GeneratedCharacter, 0, len(byID))
	for _, id := range ids {
		if character, ok := byID[id]; ok {
			result = append(result, character)
		}
	}
	SortGeneratedCharacters(result)
	return result
}

func ApplyIdentityMergeEventsToUnresolvedMentions(values []characters.GeneratedUnresolvedMention, events []characters.GeneratedIdentityMergeEvent, boundary string, order episodeorder.Order) []characters.GeneratedUnresolvedMention {
	mergedInto := map[string]string{}
	for _, event := range orderIdentityEvents(events, order) {
		if order.Within(event.EffectiveEpisodeIndex, boundary) {
			mergedInto[event.SourceCharacterID] = event.TargetCharacterID
		}
	}
	resolveTarget := func(characterID string) string {
		seen := map[string]bool{}
		for mergedInto[characterID] != "" && !seen[characterID] {
			seen[characterID] = true
			characterID = mergedInto[characterID]
		}
		return characterID
	}
	result := make([]characters.GeneratedUnresolvedMention, len(values))
	for index, value := range values {
		result[index] = value
		result[index].CandidateIDs = append([]string{}, value.CandidateIDs...)
		for candidateIndex, candidateID := range result[index].CandidateIDs {
			result[index].CandidateIDs[candidateIndex] = resolveTarget(strings.TrimSpace(candidateID))
		}
		result[index].CandidateIDs = NormalizeSummaryStringList(result[index].CandidateIDs)
	}
	return result
}

func FilterResolvedGeneratedUnresolvedMentionsWithIdentityEvents(values []characters.GeneratedUnresolvedMention, events []characters.GeneratedIdentityMergeEvent, boundary string, generated []characters.GeneratedCharacter, order episodeorder.Order) []characters.GeneratedUnresolvedMention {
	result := make([]characters.GeneratedUnresolvedMention, 0, len(values))
	for _, value := range values {
		projected := ApplyIdentityMergeEventsToUnresolvedMentions([]characters.GeneratedUnresolvedMention{value}, events, boundary, order)
		if len(FilterResolvedGeneratedUnresolvedMentions(projected, generated)) > 0 {
			result = append(result, value)
		}
	}
	return result
}

func generatedCharacterMapByID(values []characters.GeneratedCharacter) map[string]characters.GeneratedCharacter {
	result := map[string]characters.GeneratedCharacter{}
	for _, value := range values {
		if id := strings.TrimSpace(value.CharacterID); id != "" {
			result[id] = value
		}
	}
	return result
}

func sortedStringKeysFromMap(values map[string]string) []string {
	result := make([]string, 0, len(values))
	for key := range values {
		result = append(result, key)
	}
	sort.Strings(result)
	return result
}

func CharacterNameSet(generated []characters.GeneratedCharacter) map[string]bool {
	result := map[string]bool{}
	for _, character := range generated {
		for _, value := range []string{character.CanonicalName, valueOrEmptyString(character.FullName)} {
			if value = strings.TrimSpace(value); value != "" {
				result[value] = true
			}
		}
		for _, versions := range [][]characters.GeneratedTextVersion{character.NameHistory, character.FullNameHistory, character.Aliases} {
			for _, version := range versions {
				if value := strings.TrimSpace(version.Text); value != "" {
					result[value] = true
				}
			}
		}
	}
	return result
}

func FilterAndMergeTermDeltas(existing []terms.GeneratedTerm, incoming []terms.GeneratedTerm, generatedCharacters []characters.GeneratedCharacter) []terms.GeneratedTerm {
	names := CharacterNameSet(generatedCharacters)
	merged := terms.ApplyTermDelta(existing, incoming)
	filtered := make([]terms.GeneratedTerm, 0, len(merged))
	for _, term := range merged {
		if !names[strings.TrimSpace(term.Term)] {
			filtered = append(filtered, term)
		}
	}
	return filtered
}

func FilterAndMergeParallelTermFacts(existing []terms.GeneratedTerm, incoming []terms.GeneratedTerm, generatedCharacters []characters.GeneratedCharacter) []terms.GeneratedTerm {
	names := CharacterNameSet(generatedCharacters)
	merged := terms.ApplyParallelTermFacts(existing, incoming)
	filtered := make([]terms.GeneratedTerm, 0, len(merged))
	for _, term := range merged {
		if !names[strings.TrimSpace(term.Term)] {
			filtered = append(filtered, term)
		}
	}
	return filtered
}

func valueOrEmptyString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func assignGeneratedCharactersForDelta(novelID string, existing []characters.GeneratedCharacter, incoming []characters.GeneratedCharacter, allocator *characters.GeneratedCharacterIDAllocator) []characters.GeneratedCharacter {
	if allocator != nil {
		return allocator.Assign(incoming)
	}
	return characters.AssignGeneratedCharacterIDs(novelID, existing, incoming)
}

func ApplyMergeProposals(generated []characters.GeneratedCharacter, proposals []MergeProposal, changed int, allocator *characters.GeneratedCharacterIDAllocator, order episodeorder.Order) ([]characters.GeneratedCharacter, int) {
	if len(proposals) == 0 || len(generated) < 2 {
		return generated, changed
	}
	indexByID := map[string]int{}
	for index, item := range generated {
		if strings.TrimSpace(item.CharacterID) != "" {
			indexByID[item.CharacterID] = index
		}
	}
	parent := map[string]string{}
	var find func(string) string
	find = func(value string) string {
		if parent[value] == "" {
			parent[value] = value
			return value
		}
		if parent[value] != value {
			parent[value] = find(parent[value])
		}
		return parent[value]
	}
	union := func(left, right string) {
		leftRoot := find(left)
		rightRoot := find(right)
		if leftRoot != rightRoot {
			parent[rightRoot] = leftRoot
		}
	}
	for _, proposal := range proposals {
		if !IsAutoApplicableMergeConfidence(proposal.Confidence) {
			continue
		}
		source := strings.TrimSpace(proposal.SourceCharacterID)
		target := strings.TrimSpace(proposal.TargetCharacterID)
		if source == "" || target == "" || source == target {
			continue
		}
		if _, ok := indexByID[source]; !ok {
			continue
		}
		if _, ok := indexByID[target]; !ok {
			continue
		}
		union(source, target)
	}
	components := map[string][]string{}
	for id := range parent {
		root := find(id)
		components[root] = append(components[root], id)
	}
	removeIDs := map[string]bool{}
	for _, ids := range components {
		if len(ids) < 2 {
			continue
		}
		sort.Strings(ids)
		representativeID := MergeRepresentativeID(generated, indexByID, ids, order)
		representativeIndex := indexByID[representativeID]
		merged := generated[representativeIndex]
		for _, id := range ids {
			if id == representativeID {
				continue
			}
			source := generated[indexByID[id]]
			source.CharacterID = representativeID
			merged = MergeGeneratedCharacter(merged, source, order)
			removeIDs[id] = true
			if allocator != nil {
				allocator.Retire(id, representativeID)
			}
			changed++
		}
		generated[representativeIndex] = merged
	}
	if len(removeIDs) == 0 {
		return generated, changed
	}
	result := make([]characters.GeneratedCharacter, 0, len(generated)-len(removeIDs))
	for _, item := range generated {
		if removeIDs[item.CharacterID] {
			continue
		}
		result = append(result, item)
	}
	return result, changed
}

func MergeRepresentativeID(generated []characters.GeneratedCharacter, indexByID map[string]int, ids []string, order episodeorder.Order) string {
	best := ids[0]
	for _, id := range ids[1:] {
		left := generated[indexByID[id]]
		right := generated[indexByID[best]]
		diff := order.Compare(FirstNonEmptyString(left.FirstAppearanceEpisodeIndex, left.CanonicalEpisodeIndex), FirstNonEmptyString(right.FirstAppearanceEpisodeIndex, right.CanonicalEpisodeIndex))
		if diff < 0 || (diff == 0 && id < best) {
			best = id
		}
	}
	return best
}

func MergeGeneratedUnresolvedMentions(existing []characters.GeneratedUnresolvedMention, incoming []UnresolvedMention) []characters.GeneratedUnresolvedMention {
	result := append([]characters.GeneratedUnresolvedMention{}, existing...)
	seen := map[string]bool{}
	for _, value := range result {
		key := strings.TrimSpace(value.EpisodeIndex) + "\x00" + strings.TrimSpace(value.Mention)
		if key != "\x00" {
			seen[key] = true
		}
	}
	for _, value := range incoming {
		mention := strings.TrimSpace(value.Mention)
		episodeIndex := strings.TrimSpace(value.EpisodeIndex)
		if mention == "" || episodeIndex == "" {
			continue
		}
		key := episodeIndex + "\x00" + mention
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, characters.GeneratedUnresolvedMention{
			Mention:      mention,
			EpisodeIndex: episodeIndex,
			Reason:       strings.TrimSpace(value.Reason),
		})
	}
	sort.SliceStable(result, func(i, j int) bool {
		diff := CompareEpisodeString(result[i].EpisodeIndex, result[j].EpisodeIndex)
		if diff != 0 {
			return diff < 0
		}
		return result[i].Mention < result[j].Mention
	})
	return result
}

func FilterResolvedGeneratedUnresolvedMentions(values []characters.GeneratedUnresolvedMention, generated []characters.GeneratedCharacter) []characters.GeneratedUnresolvedMention {
	if len(values) == 0 || len(generated) == 0 {
		return values
	}
	idsByKey := map[string]map[string]bool{}
	for _, character := range generated {
		characterID := strings.TrimSpace(character.CharacterID)
		if characterID == "" {
			continue
		}
		for _, key := range GeneratedIdentityKeys(character) {
			key = strings.TrimSpace(key)
			if key != "" && !strings.HasPrefix(key, "id:") {
				if idsByKey[key] == nil {
					idsByKey[key] = map[string]bool{}
				}
				idsByKey[key][characterID] = true
			}
		}
	}
	result := []characters.GeneratedUnresolvedMention{}
	for _, value := range values {
		ids := idsByKey[strings.TrimSpace(value.Mention)]
		if len(ids) != 1 {
			result = append(result, value)
			continue
		}
		if len(value.CandidateIDs) > 0 {
			candidates := NormalizeSummaryStringList(value.CandidateIDs)
			if len(candidates) != 1 {
				result = append(result, value)
				continue
			}
			matched := false
			for id := range ids {
				if candidates[0] != id {
					continue
				}
				matched = true
				break
			}
			if !matched {
				result = append(result, value)
			}
			continue
		}
	}
	return result
}
