package extractionruntime

import (
	"sort"
	"strings"

	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	core "narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

func mergeOverlappingParallelIdentityClusters(clusters []parallelIdentityCluster) []parallelIdentityCluster {
	if len(clusters) < 2 {
		return clusters
	}
	parent := make([]int, len(clusters))
	for index := range parent {
		parent[index] = index
	}
	var find func(int) int
	find = func(index int) int {
		if parent[index] != index {
			parent[index] = find(parent[index])
		}
		return parent[index]
	}
	union := func(a int, b int) {
		rootA := find(a)
		rootB := find(b)
		if rootA != rootB {
			parent[rootB] = rootA
		}
	}

	ownerByLocalID := map[string]int{}
	for index, cluster := range clusters {
		for _, localID := range cluster.LocalIDs {
			localID = strings.TrimSpace(localID)
			if localID == "" {
				continue
			}
			if owner, ok := ownerByLocalID[localID]; ok {
				union(owner, index)
			} else {
				ownerByLocalID[localID] = index
			}
		}
	}

	clusterIndexes := map[int][]int{}
	clusterOrder := []int{}
	for index := range clusters {
		root := find(index)
		if _, ok := clusterIndexes[root]; !ok {
			clusterOrder = append(clusterOrder, root)
		}
		clusterIndexes[root] = append(clusterIndexes[root], index)
	}

	merged := []parallelIdentityCluster{}
	for _, root := range clusterOrder {
		combined := parallelIdentityCluster{}
		seenLocalIDs := map[string]bool{}
		for _, index := range clusterIndexes[root] {
			cluster := clusters[index]
			for _, localID := range cluster.LocalIDs {
				localID = strings.TrimSpace(localID)
				if localID == "" || seenLocalIDs[localID] {
					continue
				}
				seenLocalIDs[localID] = true
				combined.LocalIDs = append(combined.LocalIDs, localID)
			}
			if combined.CanonicalName == "" {
				combined.CanonicalName = strings.TrimSpace(cluster.CanonicalName)
			}
			if cluster.Confidence > combined.Confidence {
				combined.Confidence = cluster.Confidence
			}
			if combined.Reason == "" {
				combined.Reason = strings.TrimSpace(cluster.Reason)
			}
		}
		if len(combined.LocalIDs) > 0 {
			merged = append(merged, combined)
		}
	}
	return merged
}

func parallelIdentityCandidateNameGroups(candidates []parallelIdentityCandidate, maxItems int) [][]parallelIdentityCandidate {
	if len(candidates) == 0 {
		return nil
	}
	if maxItems < 1 {
		maxItems = 1
	}
	parent := make([]int, len(candidates))
	for index := range parent {
		parent[index] = index
	}
	var find func(int) int
	find = func(index int) int {
		if parent[index] != index {
			parent[index] = find(parent[index])
		}
		return parent[index]
	}
	union := func(a int, b int) {
		rootA := find(a)
		rootB := find(b)
		if rootA != rootB {
			parent[rootB] = rootA
		}
	}

	ownerByName := map[string]int{}
	for index, candidate := range candidates {
		for _, key := range parallelIdentityCandidateNameKeys(candidate.Character) {
			if owner, ok := ownerByName[key]; ok {
				union(owner, index)
			} else {
				ownerByName[key] = index
			}
		}
	}

	groupIndexes := map[int][]int{}
	groupOrder := []int{}
	for index := range candidates {
		root := find(index)
		if _, ok := groupIndexes[root]; !ok {
			groupOrder = append(groupOrder, root)
		}
		groupIndexes[root] = append(groupIndexes[root], index)
	}

	groups := [][]parallelIdentityCandidate{}
	for _, root := range groupOrder {
		groups = append(groups, parallelIdentityCandidateComponentGroups(candidates, groupIndexes[root], maxItems)...)
	}
	return groups
}

func parallelIdentityCandidateComponentGroups(candidates []parallelIdentityCandidate, indexes []int, maxItems int) [][]parallelIdentityCandidate {
	if len(indexes) == 0 {
		return nil
	}
	if maxItems < 1 {
		maxItems = 1
	}
	if maxItems == 1 {
		groups := make([][]parallelIdentityCandidate, 0, len(indexes))
		for _, index := range indexes {
			groups = append(groups, []parallelIdentityCandidate{candidates[index]})
		}
		return groups
	}

	anchorIndex := indexes[0]
	for _, index := range indexes {
		if strings.TrimSpace(candidates[index].Character.CharacterID) != "" {
			anchorIndex = index
			break
		}
	}
	if len(indexes) <= maxItems {
		group := make([]parallelIdentityCandidate, 0, len(indexes))
		group = append(group, candidates[anchorIndex])
		for _, index := range indexes {
			if index != anchorIndex {
				group = append(group, candidates[index])
			}
		}
		return [][]parallelIdentityCandidate{group}
	}

	nonAnchorIndexes := make([]int, 0, len(indexes)-1)
	for _, index := range indexes {
		if index != anchorIndex {
			nonAnchorIndexes = append(nonAnchorIndexes, index)
		}
	}
	groups := [][]parallelIdentityCandidate{}
	capacity := maxItems - 1
	for start := 0; start < len(nonAnchorIndexes); start += capacity {
		end := start + capacity
		if end > len(nonAnchorIndexes) {
			end = len(nonAnchorIndexes)
		}
		group := make([]parallelIdentityCandidate, 0, 1+end-start)
		group = append(group, candidates[anchorIndex])
		for _, index := range nonAnchorIndexes[start:end] {
			group = append(group, candidates[index])
		}
		groups = append(groups, group)
	}
	return groups
}

func parallelIdentityCandidateNameKeys(character characters.GeneratedCharacter) []string {
	values := []string{character.CanonicalName}
	if character.FullName != nil {
		values = append(values, *character.FullName)
	}
	for _, fullName := range character.FullNameHistory {
		values = append(values, fullName.Text)
	}
	for _, alias := range character.Aliases {
		values = append(values, alias.Text)
	}
	keys := []string{}
	seen := map[string]bool{}
	for _, value := range values {
		key := normalizeParallelIdentityNameKey(value)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		keys = append(keys, key)
	}
	return keys
}

func normalizeParallelIdentityNameKey(value string) string {
	value = strings.Map(func(r rune) rune {
		if r == '　' || r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, strings.ToLower(strings.TrimSpace(value)))
	return value
}

func completeParallelIdentitySingletons(clusters []parallelIdentityCluster, candidates []parallelIdentityCandidate) []parallelIdentityCluster {
	allowed := map[string]bool{}
	for _, candidate := range candidates {
		localID := strings.TrimSpace(candidate.LocalID)
		if localID != "" {
			allowed[localID] = true
		}
	}

	known := map[string]bool{}
	result := []parallelIdentityCluster{}
	for _, cluster := range clusters {
		localIDs := []string{}
		for _, id := range normalizeParallelIdentityLocalIDs(cluster.LocalIDs) {
			if !allowed[id] || known[id] {
				continue
			}
			known[id] = true
			localIDs = append(localIDs, id)
		}
		if len(localIDs) == 0 {
			continue
		}
		cluster.LocalIDs = localIDs
		result = append(result, cluster)
	}
	for _, candidate := range candidates {
		localID := strings.TrimSpace(candidate.LocalID)
		if localID == "" || known[localID] {
			continue
		}
		result = append(result, parallelIdentityCluster{
			LocalIDs:      []string{localID},
			CanonicalName: candidate.Character.CanonicalName,
			Confidence:    1,
		})
	}
	return result
}

func normalizeParallelIdentityLocalIDs(values []string) []string {
	seen := map[string]bool{}
	result := []string{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

type parallelIdentityInitialState struct {
	TOCPositions          episodeorder.Order
	PersistenceCharacters []characters.GeneratedCharacter
	IdentityMergeEvents   []characters.GeneratedIdentityMergeEvent
}

func buildParallelIdentityGeneratedState(candidates []parallelIdentityCandidate, clusters []parallelIdentityCluster, proposals []core.MergeProposal, allocator *characters.GeneratedCharacterIDAllocator, effectiveEpisodeIndex string, initialStates ...parallelIdentityInitialState) ([]characters.GeneratedCharacter, []characters.GeneratedCharacter, []characters.GeneratedIdentityMergeEvent) {
	var order episodeorder.Order
	raw := []characters.GeneratedCharacter{}
	events := []characters.GeneratedIdentityMergeEvent{}
	if len(initialStates) > 0 {
		order = initialStates[0].TOCPositions
		raw = append(raw, initialStates[0].PersistenceCharacters...)
		events = append(events, initialStates[0].IdentityMergeEvents...)
	}
	rawIndexByStableID := map[string]int{}
	rawIndexByLocalID := map[string]int{}
	for index, character := range raw {
		if stableID := strings.TrimSpace(character.CharacterID); stableID != "" {
			rawIndexByStableID[stableID] = index
		}
	}
	for _, candidate := range candidates {
		stableID := strings.TrimSpace(candidate.Character.CharacterID)
		if stableID != "" {
			if index, ok := rawIndexByStableID[stableID]; ok {
				if candidate.Source != "seed" {
					persistenceCharacter := candidate.Character
					if candidate.HasPersistenceCharacter {
						persistenceCharacter = candidate.PersistenceCharacter
					}
					raw[index] = core.MergeGeneratedCharacter(raw[index], persistenceCharacter, order)
				}
				rawIndexByLocalID[candidate.LocalID] = index
				continue
			}
			rawIndexByStableID[stableID] = len(raw)
		}
		rawIndexByLocalID[candidate.LocalID] = len(raw)
		raw = append(raw, candidate.Character)
	}
	raw = allocator.Assign(raw)
	characterIDByLocalID := map[string]string{}
	for localID, index := range rawIndexByLocalID {
		if index >= 0 && index < len(raw) {
			characterIDByLocalID[localID] = raw[index].CharacterID
		}
	}
	proposalEvents := core.IdentityMergeEventsFromProposals(proposals, effectiveEpisodeIndex, raw)
	events = append(events, parallelIdentityClusterMergeEvents(clusters, characterIDByLocalID, raw, effectiveEpisodeIndex, proposalEvents, order)...)
	events = append(events, proposalEvents...)
	events = core.NormalizeGeneratedIdentityMergeEvents(events)
	generated := core.ApplyIdentityMergeEvents(raw, events, effectiveEpisodeIndex, order)
	return generated, raw, events
}

func parallelIdentityClusterMergeEvents(clusters []parallelIdentityCluster, characterIDByLocalID map[string]string, raw []characters.GeneratedCharacter, effectiveEpisodeIndex string, preferredEvents []characters.GeneratedIdentityMergeEvent, order episodeorder.Order) []characters.GeneratedIdentityMergeEvent {
	events := []characters.GeneratedIdentityMergeEvent{}
	byID := generatedCharacterMapByID(raw)
	preferredTargetsBySource := map[string][]string{}
	for _, event := range preferredEvents {
		preferredTargetsBySource[event.SourceCharacterID] = append(preferredTargetsBySource[event.SourceCharacterID], event.TargetCharacterID)
	}
	for _, cluster := range clusters {
		ids := []string{}
		seen := map[string]bool{}
		for _, localID := range cluster.LocalIDs {
			id := strings.TrimSpace(characterIDByLocalID[localID])
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			ids = append(ids, id)
		}
		if len(ids) < 2 {
			continue
		}
		targetID := parallelIdentityPreferredTargetID(ids, preferredTargetsBySource)
		if targetID == "" {
			targetID = parallelIdentityGeneratedRepresentativeID(byID, ids, order)
		}
		for _, sourceID := range ids {
			if sourceID != targetID {
				events = append(events, characters.GeneratedIdentityMergeEvent{SourceCharacterID: sourceID, TargetCharacterID: targetID, EffectiveEpisodeIndex: effectiveEpisodeIndex})
			}
		}
	}
	return events
}

func parallelIdentityPreferredTargetID(ids []string, targetsBySource map[string][]string) string {
	if len(targetsBySource) == 0 {
		return ""
	}
	allowed := map[string]bool{}
	for _, id := range ids {
		allowed[id] = true
	}
	mergedInto := map[string]string{}
	for _, id := range ids {
		for _, target := range targetsBySource[id] {
			if allowed[target] {
				mergedInto[id] = target
			}
		}
	}
	for _, id := range ids {
		if target := mergedInto[id]; target != "" && mergedInto[target] == "" {
			return target
		}
	}
	return ""
}

func parallelIdentityGeneratedRepresentativeID(byID map[string]characters.GeneratedCharacter, ids []string, order episodeorder.Order) string {
	if len(ids) == 0 {
		return ""
	}
	best := ids[0]
	for _, id := range ids[1:] {
		left, right := byID[id], byID[best]
		diff := order.Compare(firstNonEmptySummaryString(left.FirstAppearanceEpisodeIndex, left.CanonicalEpisodeIndex), firstNonEmptySummaryString(right.FirstAppearanceEpisodeIndex, right.CanonicalEpisodeIndex))
		if diff < 0 || (diff == 0 && id < best) {
			best = id
		}
	}
	return best
}

func applyParallelIdentityCurrentProjectionToPersistence(persistence []characters.GeneratedCharacter, before []characters.GeneratedCharacter, current []characters.GeneratedCharacter, events []characters.GeneratedIdentityMergeEvent, effectiveEpisodeIndex string, order episodeorder.Order) []characters.GeneratedCharacter {
	currentByID := generatedCharacterMapByID(current)
	removedCurrentIDs := map[string]bool{}
	for _, character := range before {
		if _, ok := currentByID[strings.TrimSpace(character.CharacterID)]; !ok {
			removedCurrentIDs[strings.TrimSpace(character.CharacterID)] = true
		}
	}
	mergedInto := map[string]string{}
	for _, event := range core.NormalizeGeneratedIdentityMergeEvents(events) {
		if order.Within(event.EffectiveEpisodeIndex, effectiveEpisodeIndex) {
			mergedInto[event.SourceCharacterID] = event.TargetCharacterID
		}
	}
	resolveTarget := func(id string) string {
		seen := map[string]bool{}
		for mergedInto[id] != "" && !seen[id] {
			seen[id] = true
			id = mergedInto[id]
		}
		return id
	}
	result := make([]characters.GeneratedCharacter, 0, len(persistence))
	for _, raw := range persistence {
		if removedCurrentIDs[resolveTarget(strings.TrimSpace(raw.CharacterID))] {
			continue
		}
		index := len(result)
		result = append(result, raw)
		projected, ok := currentByID[strings.TrimSpace(raw.CharacterID)]
		if !ok {
			continue
		}
		if name := strings.TrimSpace(projected.CanonicalName); name != "" {
			episodeIndex := generatedCharacterNameEpisodeIndex(raw, name, order)
			if episodeIndex == "" {
				episodeIndex = effectiveEpisodeIndex
			}
			result[index].CanonicalName = name
			result[index].CanonicalEpisodeIndex = episodeIndex
			result[index].NameHistory = mergeGeneratedTextVersionLists(append(result[index].NameHistory, characters.GeneratedTextVersion{Text: name, EpisodeIndex: episodeIndex}))
		}
		for _, alias := range projected.Aliases {
			name := strings.TrimSpace(alias.Text)
			if name != "" && generatedCharacterNameEpisodeIndex(raw, name, order) == "" {
				result[index].Aliases = mergeGeneratedTextVersionLists(append(result[index].Aliases, characters.GeneratedTextVersion{Text: name, EpisodeIndex: effectiveEpisodeIndex}))
			}
		}
	}
	return result
}

func extractionConfigWithModel(config *store.ResolvedAIGenerationConfig, modelID string) *store.ResolvedAIGenerationConfig {
	if config == nil {
		return nil
	}
	copied := *config
	if strings.TrimSpace(modelID) != "" {
		copied.ModelID = modelID
	}
	return &copied
}

func extractionNameDiscoveryConfig(config *store.ResolvedAIGenerationConfig) *store.ResolvedAIGenerationConfig {
	if config == nil {
		return nil
	}
	return extractionConfigWithModel(config, config.ExtractionNameDiscoveryModelID)
}

func extractionBatchPromptPayload(batch extractionBatch) map[string]any {
	chunks := make([]map[string]any, 0, len(batch.Chunks))
	for _, chunk := range batch.Chunks {
		chunks = append(chunks, map[string]any{
			"episodeIndex": chunk.EpisodeIndex,
			"title":        chunk.Title,
			"chunkIndex":   chunk.ChunkIndex,
			"chunkCount":   chunk.ChunkCount,
			"text":         truncateRunes(chunk.Text, 6000),
		})
	}
	return map[string]any{
		"batchIndex":     batch.BatchIndex,
		"batchCount":     batch.BatchCount,
		"episodeIndexes": batch.EpisodeIndexes,
		"chunks":         chunks,
	}
}
