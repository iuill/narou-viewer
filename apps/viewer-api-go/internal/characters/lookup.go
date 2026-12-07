package characters

import (
	"database/sql"
	"slices"
	"sort"

	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
)

// LookupTx uses the index only for candidates. A historical indexed spelling
// is not a match unless the projected character still exposes that spelling.
func LookupTx(tx *sql.Tx, novelID, boundary string, ids []string, name string) (SummaryResponse, error) {
	result := SummaryResponse{Status: "not_generated", NovelID: novelID, UpToEpisodeIndex: boundary, Characters: []Character{}}
	kind := extractiondb.Profiles
	h, ok, err := extractiondb.ReadHeader(tx, kind)
	if err != nil || !ok {
		return result, err
	}
	order := episodeorder.FromIDs(ids)
	frontier, err := committedProfileFrontier(tx, h.Frontier, ids, order)
	if err != nil || frontier == nil || !order.Contains(boundary) {
		return result, err
	}
	result.ProcessedUpToEpisodeIndex = frontier
	result.Status = "ready"
	if order.Before(*frontier, boundary) {
		result.Status = "partial"
		boundary = *frontier
	}
	matches := map[string]bool{}
	err = extractiondb.Rows(tx, `SELECT r.character_id,n.episode_id FROM character_names n
 JOIN character_records r ON r.kind=n.kind AND r.ordinal=n.owner
 WHERE n.kind=? AND n.lookup_name=? AND n.role NOT IN ('gender','gender_history')`, func(rows *sql.Rows) error {
		var id, ep string
		if err := rows.Scan(&id, &ep); err != nil {
			return err
		}
		if order.Within(ep, boundary) {
			matches[id] = true
		}
		return nil
	}, kind, name)
	if err != nil || len(matches) == 0 {
		return result, err
	}
	merges, err := readMerges(tx, kind)
	if err != nil {
		return SummaryResponse{}, err
	}
	// Load both sides of every relevant merge, including transitive relatives.
	// A different ID can carry the matching visible alias after a merge.
	adjacent := map[string][]string{}
	for _, merge := range merges {
		if order.Within(merge.EffectiveEpisodeIndex, boundary) {
			adjacent[merge.SourceCharacterID] = append(adjacent[merge.SourceCharacterID], merge.TargetCharacterID)
			adjacent[merge.TargetCharacterID] = append(adjacent[merge.TargetCharacterID], merge.SourceCharacterID)
		}
	}
	queue := make([]string, 0, len(matches))
	for id := range matches {
		queue = append(queue, id)
	}
	for i := 0; i < len(queue); i++ {
		for _, related := range adjacent[queue[i]] {
			if !matches[related] {
				matches[related] = true
				queue = append(queue, related)
			}
		}
	}
	var owners []int
	for _, id := range queue {
		err = extractiondb.Rows(tx, "SELECT ordinal FROM character_records WHERE kind=? AND character_id=?", func(rows *sql.Rows) error {
			var owner int
			if err := rows.Scan(&owner); err != nil {
				return err
			}
			owners = append(owners, owner)
			return nil
		}, kind, id)
		if err != nil {
			return SummaryResponse{}, err
		}
	}
	slices.Sort(owners)
	if len(owners) == 0 {
		return result, nil
	}
	doc, _, err := readProfileDetails(tx, h, merges, owners)
	if err != nil {
		return SummaryResponse{}, err
	}
	profiles := projectMergedProfiles(doc.Characters, merges, boundary, order)
	for _, p := range profiles {
		if !order.Within(p.FirstAppearanceEpisodeIndex, boundary) {
			continue
		}
		c := p.toCharacter(boundary, nil, order)
		if c.CanonicalName != "" && slices.ContainsFunc(VisibleLookupNames(c), func(value string) bool { return extractiondb.LookupName(value) == name }) {
			result.Characters = append(result.Characters, c)
		}
	}
	sort.SliceStable(result.Characters, func(i, j int) bool {
		if diff := order.Compare(result.Characters[i].FirstAppearanceEpisodeIndex, result.Characters[j].FirstAppearanceEpisodeIndex); diff != 0 {
			return diff < 0
		}
		return result.Characters[i].CanonicalName < result.Characters[j].CanonicalName
	})
	return result, nil
}

func projectMergedProfiles(profiles []characterProfile, merges []identityMergeEvent, boundary string, order episodeorder.Order) []characterProfile {
	if len(merges) == 0 {
		return profiles
	}
	// Mutate only the connected components affected by a visible identity event.
	active := map[string]bool{}
	for _, m := range merges {
		if order.Within(m.EffectiveEpisodeIndex, boundary) {
			active[m.SourceCharacterID] = true
			active[m.TargetCharacterID] = true
		}
	}
	if len(active) == 0 {
		return profiles
	}
	affected := make([]characterProfile, 0, len(active))
	result := make([]characterProfile, 0, len(profiles))
	for _, p := range profiles {
		if active[p.CharacterID] {
			affected = append(affected, p)
		} else {
			result = append(result, p)
		}
	}
	return append(result, eventRecordsToProfiles(mergeIdentityCharacterEventRecordsAtBoundary(profilesToEventRecords(affected), merges, boundary, order))...)
}
