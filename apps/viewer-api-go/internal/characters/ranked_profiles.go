package characters

import (
	"database/sql"
	"encoding/json"

	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
)

type mentionTotals struct{ count, mentions, last int }

func readRankedProfiles(tx *sql.Tx, ids []string, boundary string, order episodeorder.Order) ([]characterProfile, map[string]any, error) {
	kind := extractiondb.Profiles
	merges, err := readMerges(tx, kind)
	if err != nil {
		return nil, nil, err
	}
	active := map[string]bool{}
	for _, event := range merges {
		if order.Within(event.EffectiveEpisodeIndex, boundary) {
			active[event.SourceCharacterID] = true
			active[event.TargetCharacterID] = true
		}
	}
	stored, err := readCharacterRows(tx, kind, nil, order == nil)
	if err != nil {
		return nil, nil, err
	}
	var profiles, affected []characterProfile
	ordinalByID := map[string]int{}
	for _, v := range stored {
		if !active[v.record.CharacterID] && !order.Within(v.record.FirstAppearanceEpisodeIndex, boundary) {
			continue
		}
		p := v.profile()
		if active[p.CharacterID] {
			if order != nil {
				err = extractiondb.Rows(tx, "SELECT episode_id,count FROM character_mentions WHERE kind=? AND character_ordinal=? ORDER BY ordinal", func(rows *sql.Rows) error {
					var m episodeMentionDoc
					if err := rows.Scan(&m.EpisodeIndex, &m.Count); err != nil {
						return err
					}
					if p.ImportanceMetrics == nil {
						p.ImportanceMetrics = &importanceMetricsDoc{}
					}
					p.ImportanceMetrics.EpisodeMentions = append(p.ImportanceMetrics.EpisodeMentions, m)
					return nil
				}, kind, v.ordinal)
				if err != nil {
					return nil, nil, err
				}
			}
			affected = append(affected, p)
		} else {
			ordinalByID[p.CharacterID] = v.ordinal
			profiles = append(profiles, p)
		}
	}
	if len(affected) > 0 {
		for _, p := range projectMergedProfiles(affected, merges, boundary, order) {
			if order.Within(p.FirstAppearanceEpisodeIndex, boundary) {
				profiles = append(profiles, p)
			}
		}
	}
	if order == nil {
		return profiles, buildImportanceClassifications(profiles, ids, boundary), nil
	}
	var aggregates = map[int]mentionTotals{}
	// Pass the verified TOC prefix as a single parameter, not a numeric range.
	// This JSON carries only the query's episode IDs, never stored history.
	prefix, err := json.Marshal(order.Through(boundary))
	if err != nil {
		return nil, nil, err
	}
	err = extractiondb.Rows(tx, `WITH scope AS MATERIALIZED (SELECT value AS episode_id, key+1 AS position FROM json_each(?))
 SELECT m.character_ordinal,COUNT(*),SUM(m.count),MAX(scope.position)
 FROM character_mentions m CROSS JOIN scope
 WHERE m.kind=? AND m.episode_id=scope.episode_id
 GROUP BY m.character_ordinal`, func(rows *sql.Rows) error {
		var ordinal int
		var total mentionTotals
		if err := rows.Scan(&ordinal, &total.count, &total.mentions, &total.last); err != nil {
			return err
		}
		aggregates[ordinal] = total
		return nil
	}, string(prefix), kind)
	if err != nil {
		return nil, nil, err
	}
	total := totalEpisodesConsidered(ids, boundary, order)
	snapshots := make([]importanceSnapshot, 0, len(profiles))
	for _, p := range profiles {
		if active[p.CharacterID] {
			if snapshot, ok := buildImportanceSnapshot(p, boundary, order, total); ok {
				snapshots = append(snapshots, snapshot)
			}
			continue
		}
		first := order[p.FirstAppearanceEpisodeIndex]
		if first <= 0 || total <= 0 {
			continue
		}
		stats := aggregates[ordinalByID[p.CharacterID]]
		if stats.count == 0 {
			stats.count, stats.mentions = 1, 1
		}
		summaryCount := 0
		for _, v := range p.SummaryHistory {
			if order.Within(v.EpisodeIndex, boundary) {
				summaryCount++
			}
		}
		snapshots = append(snapshots, scoreImportance(p, total, first, stats.count, stats.mentions, max(first, stats.last), summaryCount))
	}
	return profiles, classifyImportance(snapshots), nil
}
