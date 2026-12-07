// Package testfixture is used only by synthetic tests to preserve their
// readable fixture literals. It is not included in the application.
package testfixture

import (
	"database/sql"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/extractiondb"

	"gopkg.in/yaml.v3"
)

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
		return extractiondb.Replace(tx, kind, doc, rows)
	}); err != nil {
		t.Fatal(err)
	}
}
