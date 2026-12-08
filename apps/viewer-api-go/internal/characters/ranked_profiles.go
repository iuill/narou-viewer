package characters

import (
	"database/sql"
	"encoding/json"
	"errors"

	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
)

const listMentionTotalsSQL = `WITH scope AS MATERIALIZED (SELECT value AS episode_id, key+1 AS position FROM json_each(?))
 SELECT m.character_ordinal,COUNT(*),SUM(m.count),MAX(scope.position)
 FROM scope CROSS JOIN character_mentions m
 WHERE m.kind=? AND m.episode_id=scope.episode_id
 GROUP BY m.character_ordinal`

const listSummaryCountsSQL = `WITH scope AS MATERIALIZED (SELECT value AS episode_id FROM json_each(?))
 SELECT v.character_ordinal,COUNT(*) FROM scope CROSS JOIN character_versions v
 WHERE v.kind=? AND v.field='summary' AND v.episode_id=scope.episode_id
 GROUP BY v.character_ordinal`

type mentionTotals struct{ count, mentions, last int }

type rankedProfiles struct {
	profiles     []characterProfile
	ordinals     map[string]int
	importance   map[string]any
	mergedOwners map[string][]int
	mergeEvents  []identityMergeEvent
}

// Normally rank from the derived index. Raw rows remain authoritative when the
// index is missing or malformed, or the visible merge graph is cyclic.
func rankProfiles(tx *sql.Tx, boundary string, order episodeorder.Order) (rankedProfiles, error) {
	index, err := readRankingIndex(tx)
	if err == nil && index != nil {
		var ranked rankedProfiles
		ranked, err = rankIndexedProfiles(tx, index, boundary, order)
		if err == nil {
			return ranked, nil
		}
	}
	if err != nil && !errors.Is(err, errRankingIndex) {
		return rankedProfiles{}, err
	}
	return rankProfileRows(tx, boundary, order)
}

func rankProfileRows(tx *sql.Tx, boundary string, order episodeorder.Order) (rankedProfiles, error) {
	kind := extractiondb.Profiles
	// Pass the verified TOC prefix as query parameters, not a numeric range.
	prefix, err := json.Marshal(order.Through(boundary))
	if err != nil {
		return rankedProfiles{}, err
	}
	scope := string(prefix)

	merges, err := readMerges(tx, kind)
	if err != nil {
		return rankedProfiles{}, err
	}
	active := map[string]bool{}
	var mergeIDs []string
	for _, event := range merges {
		if order.Within(event.EffectiveEpisodeIndex, boundary) {
			for _, id := range []string{event.SourceCharacterID, event.TargetCharacterID} {
				if !active[id] {
					active[id] = true
					mergeIDs = append(mergeIDs, id)
				}
			}
		}
	}
	rows, err := readRankingProfiles(tx, scope)
	if err != nil {
		return rankedProfiles{}, err
	}
	ranked := rankedProfiles{ordinals: make(map[string]int, len(rows))}
	for _, row := range rows {
		if !active[row.record.CharacterID] {
			ranked.ordinals[row.record.CharacterID] = row.ordinal
			ranked.profiles = append(ranked.profiles, row.profile())
		}
	}
	if len(mergeIDs) > 0 {
		owners, err := readProfileOrdinals(tx, mergeIDs)
		if err != nil {
			return rankedProfiles{}, err
		}
		affected, err := readProfileDetails(tx, owners)
		if err != nil {
			return rankedProfiles{}, err
		}
		for _, profile := range projectMergedProfiles(affected, merges, boundary, order) {
			if order.Within(profile.FirstAppearanceEpisodeIndex, boundary) {
				ranked.profiles = append(ranked.profiles, profile)
			}
		}
	}

	aggregates := map[int]mentionTotals{}
	err = extractiondb.Rows(tx, listMentionTotalsSQL, func(rows *sql.Rows) error {
		var ordinal int
		var total mentionTotals
		if err := rows.Scan(&ordinal, &total.count, &total.mentions, &total.last); err != nil {
			return err
		}
		aggregates[ordinal] = total
		return nil
	}, scope, kind)
	if err != nil {
		return rankedProfiles{}, err
	}
	summaryCounts := map[int]int{}
	err = extractiondb.Rows(tx, listSummaryCountsSQL, func(rows *sql.Rows) error {
		var ordinal, count int
		if err := rows.Scan(&ordinal, &count); err != nil {
			return err
		}
		summaryCounts[ordinal] = count
		return nil
	}, scope, kind)
	if err != nil {
		return rankedProfiles{}, err
	}

	total := order[boundary]
	snapshots := make([]importanceSnapshot, 0, len(ranked.profiles))
	for _, profile := range ranked.profiles {
		if active[profile.CharacterID] {
			if snapshot, ok := buildImportanceSnapshot(profile, boundary, order, total); ok {
				snapshots = append(snapshots, snapshot)
			}
			continue
		}
		first := order[profile.FirstAppearanceEpisodeIndex]
		ordinal := ranked.ordinals[profile.CharacterID]
		stats := aggregates[ordinal]
		if stats.count == 0 {
			stats.count, stats.mentions = 1, 1
		}
		snapshots = append(snapshots, scoreImportance(profile, total, first, stats.count, stats.mentions, max(first, stats.last), summaryCounts[ordinal]))
	}
	ranked.importance = classifyImportance(snapshots)
	return ranked, nil
}

func (r rankedProfiles) project(tx *sql.Tx, selected []characterProfile, boundary string, order episodeorder.Order) ([]Character, error) {
	owners := make([]int, 0, len(selected))
	for _, profile := range selected {
		if ordinal, ok := r.ordinals[profile.CharacterID]; ok {
			owners = append(owners, ordinal)
		}
	}
	details := map[string]characterProfile{}
	if len(owners) > 0 {
		rows, err := readCharacterRows(tx, extractiondb.Profiles, owners, false)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			details[row.record.CharacterID] = row.profile()
		}
	}
	var mergedOwners []int
	for _, profile := range selected {
		mergedOwners = append(mergedOwners, r.mergedOwners[profile.CharacterID]...)
	}
	if len(mergedOwners) > 0 {
		rows, err := readCharacterRows(tx, extractiondb.Profiles, mergedOwners, false)
		if err != nil {
			return nil, err
		}
		profiles := make([]characterProfile, 0, len(rows))
		for _, row := range rows {
			profiles = append(profiles, row.profile())
		}
		for _, profile := range projectMergedProfiles(profiles, r.mergeEvents, boundary, order) {
			details[profile.CharacterID] = profile
		}
	}
	result := make([]Character, 0, len(selected))
	for _, profile := range selected {
		if detail, ok := details[profile.CharacterID]; ok {
			profile = detail
		}
		character := profile.toCharacter(boundary, r.importance[profile.CharacterID], order)
		if character.CanonicalName != "" {
			result = append(result, character)
		}
	}
	return result, nil
}
