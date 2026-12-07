// Package testfixture is used only by synthetic tests to preserve their
// readable fixture literals. It is not included in the application.
package testfixture

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"strings"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/extractiondb"

	"gopkg.in/yaml.v3"
)

//go:embed seed.sql
var seedSQL string

//go:embed apply_lookup_names.sql
var applyLookupNamesSQL string

func Write(t testing.TB, dir, id, kind, data string) {
	t.Helper()
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(data), &doc); err != nil {
		t.Fatal(err)
	}
	key := "characters"
	if kind == extractiondb.Terms {
		key = "terms"
	}
	var rows []any
	if value, ok := doc[key].([]any); ok {
		rows = value
	}
	delete(doc, key)
	if err := extractiondb.Update(dir, id, func(tx *sql.Tx) error {
		return Insert(tx, kind, doc, rows)
	}); err != nil {
		t.Fatal(err)
	}
}

// Insert seeds an empty result kind from synthetic fixture literals.
func Insert(tx *sql.Tx, kind string, header, rows any) error {
	h, err := json.Marshal(header)
	if err != nil {
		return err
	}
	r, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	if _, err = tx.Exec("CREATE TEMP TABLE fixture_input(kind,header,records)"); err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO fixture_input VALUES(?,?,?)", kind, string(h), string(r)); err != nil {
		return err
	}
	if _, err = tx.Exec(seedSQL); err != nil {
		return err
	}
	names := map[string]string{}
	err = extractiondb.Rows(tx, "SELECT value FROM character_names WHERE kind=? UNION SELECT name FROM terms WHERE ?='term_profiles'", func(rows *sql.Rows) error {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		names[name] = extractiondb.LookupName(name)
		return nil
	}, kind, kind)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(names)
	if err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO fixture_lookup_names SELECT key,value FROM json_each(?)", string(encoded)); err != nil {
		return err
	}
	_, err = tx.Exec(applyLookupNamesSQL)
	return err
}

// ExplainUsesCoveringIndex checks the application query using the runtime SQLite
// driver and a newly initialized database, without relying on ANALYZE statistics.
func ExplainUsesCoveringIndex(t *testing.T, query, index string, args ...any) {
	t.Helper()
	var detail []string
	err := extractiondb.Update(t.TempDir(), "synthetic", func(tx *sql.Tx) error {
		return extractiondb.Rows(tx, "EXPLAIN QUERY PLAN "+query, func(rows *sql.Rows) error {
			var id, parent, unused int
			var text string
			if err := rows.Scan(&id, &parent, &unused, &text); err != nil {
				return err
			}
			detail = append(detail, text)
			return nil
		}, args...)
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range detail {
		if strings.Contains(line, "USING COVERING INDEX "+index+" (") {
			return
		}
	}
	t.Fatalf("expected covering index %s, got %v", index, detail)
}
