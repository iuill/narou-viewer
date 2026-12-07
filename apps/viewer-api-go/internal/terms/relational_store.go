package terms

import (
	"database/sql"

	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
)

func replaceTerms(tx *sql.Tx, boundary string, terms []GeneratedTerm) error {
	kind := extractiondb.Terms
	if err := extractiondb.ReplaceHeader(tx, kind, extractiondb.Header{Frontier: &boundary}); err != nil {
		return err
	}
	w := extractiondb.Writer{Tx: tx}
	defer w.Close()
	for id, t := range terms {
		if err := w.Exec("INSERT INTO terms VALUES(?,?,?,?)", kind, id, t.Term, extractiondb.LookupName(t.Term)); err != nil {
			return err
		}
		for i, v := range t.ReadingHistory {
			if err := w.Exec("INSERT INTO term_versions VALUES(?,?,?,?,?,?)", kind, id, "reading", i, v.EpisodeIndex, v.Text); err != nil {
				return err
			}
		}
		for i, v := range t.CategoryHistory {
			if err := w.Exec("INSERT INTO term_versions VALUES(?,?,?,?,?,?)", kind, id, "category", i, v.EpisodeIndex, v.Category); err != nil {
				return err
			}
		}
		for i, v := range t.DescriptionHistory {
			if err := w.Exec("INSERT INTO term_versions VALUES(?,?,?,?,?,?)", kind, id, "description", i, v.EpisodeIndex, v.Text); err != nil {
				return err
			}
		}
		for i, v := range t.DescriptionFacts {
			if err := w.Exec("INSERT INTO term_versions VALUES(?,?,?,?,?,?)", kind, id, "fact", i, v.EpisodeIndex, v.Text); err != nil {
				return err
			}
		}
	}
	return nil
}

func readTerms(tx *sql.Tx, name *string) ([]GeneratedTerm, error) {
	const kind = extractiondb.Terms
	arg := []any{kind}
	query := "SELECT ordinal,name FROM terms WHERE kind=?"
	if name != nil {
		query += " AND lookup_name=?"
		arg = append(arg, *name)
	}
	var result []GeneratedTerm
	positions := map[int]int{}
	err := extractiondb.Rows(tx, query+" ORDER BY ordinal", func(rows *sql.Rows) error {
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
	query = "SELECT term_ordinal,field,episode_id,value FROM term_versions WHERE kind=?"
	if name != nil {
		query += " AND term_ordinal IN (SELECT ordinal FROM terms WHERE kind=? AND lookup_name=?)"
		arg = []any{kind, kind, *name}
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
