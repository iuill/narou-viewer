package terms

import (
	"database/sql"
	"encoding/json"

	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
	"narou-viewer/apps/viewer-api-go/internal/listpage"
)

type TermsPage struct {
	TermsResponse
	Page listpage.Info `json:"page"`
}

// PageTx reads one list page. The first query returns only identities and
// category labels, without reading any description text into Go.
func PageTx(tx *sql.Tx, novelID, boundary string, ids []string, request listpage.Request) (TermsPage, error) {
	result := TermsPage{Page: request.Window(0, 0)}
	frontier, err := characters.CommittedFrontier(tx, ids)
	if err != nil {
		return result, err
	}
	order := episodeorder.FromIDs(ids)
	result.TermsResponse, err = buildResponseTx(tx, novelID, boundary, frontier, nil, order, false, nil)
	if err != nil || result.ProcessedUpToEpisodeIndex == nil {
		return result, err
	}
	visible := minEpisode(boundary, *result.ProcessedUpToEpisodeIndex, order)
	scope, err := json.Marshal(order.Through(visible))
	if err != nil {
		return result, err
	}
	total := 0
	ordinals := []int{}
	err = extractiondb.Rows(tx, `WITH scope AS MATERIALIZED (SELECT value AS episode_id, key+1 AS position FROM json_each(?)),
 visible AS (
   SELECT v.term_ordinal,MIN(s.position) AS first_position FROM scope s JOIN term_versions v ON v.episode_id=s.episode_id
   WHERE v.field IN ('description','fact') GROUP BY v.term_ordinal
 )
 SELECT t.ordinal,
   (SELECT v.value FROM term_versions v JOIN scope s ON s.episode_id=v.episode_id
    WHERE v.term_ordinal=t.ordinal AND v.field='category' ORDER BY s.position DESC,v.ordinal DESC LIMIT 1)
 FROM visible JOIN terms t ON t.ordinal=visible.term_ordinal
 ORDER BY visible.first_position,t.name`, func(rows *sql.Rows) error {
		var ordinal int
		var category sql.NullString
		if err := rows.Scan(&ordinal, &category); err != nil {
			return err
		}
		total++
		if request.Includes(NormalizeCategory(category.String)) {
			ordinals = append(ordinals, ordinal)
		}
		return nil
	}, string(scope))
	if err != nil {
		return result, err
	}
	result.Page = request.Window(total, len(ordinals))
	selected, err := readTermRows(tx, nil, ordinals[result.Page.Offset:result.Page.End()])
	if err != nil {
		return result, err
	}
	result.Terms = ProjectTerms(selected, visible, order)
	return result, nil
}
