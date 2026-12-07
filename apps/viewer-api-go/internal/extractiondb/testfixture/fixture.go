// Package testfixture is used only by synthetic tests to preserve their
// readable fixture literals. It is not included in the application.
package testfixture

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/extractiondb"

	"gopkg.in/yaml.v3"
)

//go:embed seed.sql
var seedSQL string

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
	_, err = tx.Exec("DROP TABLE fixture_input")
	return err
}
