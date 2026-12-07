// Package testfixture is used only by synthetic tests to preserve their
// readable fixture literals. It is not included in the application.
package testfixture

import (
	"database/sql"
	"strings"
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
		for i, row := range rows {
			rows[i] = keys(row)
		}
		return extractiondb.Replace(tx, kind, keys(doc), rows)
	}); err != nil {
		t.Fatal(err)
	}
}

func keys(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, x := range v {
			out[strings.ReplaceAll(k, "_", "")] = keys(x)
		}
		return out
	case []any:
		for i, x := range v {
			v[i] = keys(x)
		}
	}
	return value
}
