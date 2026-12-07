// Package testfixture preserves the synthetic read benchmark’s fixed row distribution.
// The seed SQL is also used by the browser E2E setup, not by production.
package testfixture

import (
	"database/sql"
	_ "embed"
	"encoding/json"

	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
)

//go:embed seed.sql
var seedSQL string

//go:embed apply_lookup_names.sql
var applyLookupNamesSQL string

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
