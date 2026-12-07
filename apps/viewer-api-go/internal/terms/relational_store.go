package terms

import (
	"database/sql"
	"encoding/json"

	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
)

func replaceTerms(tx *sql.Tx, boundary string, terms []GeneratedTerm) error {
	kind := extractiondb.Terms
	if _, err := tx.Exec("DELETE FROM terms"); err != nil {
		return err
	}
	if err := extractiondb.ReplaceFrontier(tx, kind, &boundary); err != nil {
		return err
	}
	w := extractiondb.Writer{Tx: tx}
	defer w.Close()
	for id, t := range terms {
		if err := w.Exec("INSERT INTO terms VALUES(?,?,?)", id, t.Term, extractiondb.LookupName(t.Term)); err != nil {
			return err
		}
		for i, v := range t.ReadingHistory {
			if err := w.Exec("INSERT INTO term_versions VALUES(?,?,?,?,?)", id, "reading", i, v.EpisodeIndex, v.Text); err != nil {
				return err
			}
		}
		for i, v := range t.CategoryHistory {
			if err := w.Exec("INSERT INTO term_versions VALUES(?,?,?,?,?)", id, "category", i, v.EpisodeIndex, v.Category); err != nil {
				return err
			}
		}
		for i, v := range t.DescriptionHistory {
			if err := w.Exec("INSERT INTO term_versions VALUES(?,?,?,?,?)", id, "description", i, v.EpisodeIndex, v.Text); err != nil {
				return err
			}
		}
		for i, v := range t.DescriptionFacts {
			if err := w.Exec("INSERT INTO term_versions VALUES(?,?,?,?,?)", id, "fact", i, v.EpisodeIndex, v.Text); err != nil {
				return err
			}
		}
	}
	return nil
}

const lookupTermNamesSQL = "SELECT ordinal,name FROM terms WHERE lookup_name=? ORDER BY ordinal"

func readTerms(tx *sql.Tx, name *string) ([]GeneratedTerm, error) {
	return readTermRows(tx, name, nil)
}

func readTermRows(tx *sql.Tx, name *string, ordinals []int) ([]GeneratedTerm, error) {
	var arg []any
	query := "SELECT ordinal,name FROM terms ORDER BY ordinal"
	if name != nil {
		query = lookupTermNamesSQL
		arg = append(arg, *name)
	}
	if ordinals != nil {
		if len(ordinals) == 0 {
			return nil, nil
		}
		encoded, err := json.Marshal(ordinals)
		if err != nil {
			return nil, err
		}
		query = "SELECT ordinal,name FROM terms WHERE ordinal IN (SELECT value FROM json_each(?)) ORDER BY ordinal"
		arg = []any{string(encoded)}
	}
	var result []GeneratedTerm
	positions := map[int]int{}
	err := extractiondb.Rows(tx, query, func(rows *sql.Rows) error {
		var id int
		var v GeneratedTerm
		if err := rows.Scan(&id, &v.Term); err != nil {
			return err
		}
		positions[id] = len(result)
		result = append(result, v)
		return nil
	}, arg...)
	if err != nil || len(result) == 0 {
		return result, err
	}
	query = "SELECT term_ordinal,field,episode_id,value FROM term_versions"
	if name != nil {
		query += " WHERE term_ordinal IN (SELECT ordinal FROM terms WHERE lookup_name=?)"
	}
	if ordinals != nil {
		query += " WHERE term_ordinal IN (SELECT value FROM json_each(?))"
	}
	err = extractiondb.Rows(tx, query+" ORDER BY term_ordinal,field,ordinal", func(rows *sql.Rows) error {
		var id int
		var field, episode, text string
		if err := rows.Scan(&id, &field, &episode, &text); err != nil {
			return err
		}
		v := &result[positions[id]]
		switch field {
		case "reading":
			v.ReadingHistory = append(v.ReadingHistory, TextVersion{Text: text, EpisodeIndex: episode})
		case "category":
			v.CategoryHistory = append(v.CategoryHistory, CategoryVersion{Category: text, EpisodeIndex: episode})
		case "description":
			v.DescriptionHistory = append(v.DescriptionHistory, HistoryVersion{Text: text, EpisodeIndex: episode})
		case "fact":
			v.DescriptionFacts = append(v.DescriptionFacts, HistoryVersion{Text: text, EpisodeIndex: episode})
		}
		return nil
	}, arg...)
	return result, err
}
