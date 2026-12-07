// Package extractiondb owns the per-work SQLite storage for committed extraction.
package extractiondb

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

const (
	readBusyTimeoutMS  = 5000
	writeBusyTimeoutMS = 30000

	Events   = "character_events"
	Profiles = "character_profiles"
	Terms    = "term_profiles"
)

//go:embed schema.sql
var schemaSQL string

var ErrLegacy = errors.New("旧形式の人物・用語データがあります。「生成データをクリア」してから再生成してください。")

func validID(id string) bool {
	return id != "" && strings.TrimSpace(id) == id && id != "." && id != ".." && !strings.ContainsAny(id, "/\\\x00")
}

func EnsureStateDir(dir string) error {
	return os.MkdirAll(filepath.Join(dir, "extraction_results"), 0700)
}

func Path(dir, id string) string {
	return filepath.Join(dir, "extraction_results", id+".sqlite")
}

func Legacy(dir, id string) (bool, error) {
	if !validID(id) {
		return false, errors.New("invalid extraction work ID")
	}
	for _, name := range []string{Events, Profiles, Terms} {
		_, err := os.Lstat(filepath.Join(dir, name, id+".yaml"))
		if err == nil {
			return true, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
	}
	return false, nil
}

func CheckLegacy(dir, id string) error {
	has, err := Legacy(dir, id)
	if has {
		return ErrLegacy
	}
	return err
}

func open(dir, id string, create bool) (*sql.DB, error) {
	if !validID(id) {
		return nil, errors.New("invalid extraction work ID")
	}
	path := Path(dir, id)
	info, err := os.Lstat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if info != nil && !info.Mode().IsRegular() {
		return nil, errors.New("extraction database is not a regular file")
	}
	if !create && info == nil {
		return nil, nil
	}
	if info == nil {
		if err := EnsureStateDir(dir); err != nil {
			return nil, err
		}
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
		if err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		if err == nil {
			if err := file.Close(); err != nil {
				return nil, err
			}
		}
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	// Open existing DB files without creating them. SQLite can roll
	// back a hot journal left by an interrupted writer before reading.
	busyTimeout := readBusyTimeoutMS
	if create {
		// A rollback-journal commit may need to wait for list readers. Give
		// paid generation more time to save, without extending reader waits.
		busyTimeout = writeBusyTimeoutMS
	}
	dsn := (&url.URL{Scheme: "file", Path: absolute}).String() + fmt.Sprintf("?mode=rw&_pragma=busy_timeout(%d)", busyTimeout)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// Snapshot runs all reads against the same committed database transaction.
// The callback receives a nil transaction if no extraction has been saved yet.
func Snapshot(dir, id string, fn func(*sql.Tx) error) error {
	if err := CheckLegacy(dir, id); err != nil {
		return err
	}
	return read(dir, id, fn)
}

func read(dir, id string, fn func(*sql.Tx) error) error {
	db, err := open(dir, id, false)
	if err != nil {
		return err
	}
	if db == nil {
		return fn(nil)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := schema(tx, false); err != nil {
		return err
	}
	return fn(tx)
}

// Update must be called with the work mutation lock held. All three result
// sets can be updated in the same transaction before exposing the new frontier.
func Update(dir, id string, fn func(*sql.Tx) error) error {
	if err := CheckLegacy(dir, id); err != nil {
		return err
	}
	db, err := open(dir, id, true)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := schema(tx, true); err != nil {
		return err
	}
	var journalMode string
	if err := tx.QueryRow("PRAGMA journal_mode=DELETE").Scan(&journalMode); err != nil {
		return err
	}
	if journalMode != "delete" {
		return fmt.Errorf("unsupported extraction SQLite journal mode %q", journalMode)
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func schema(tx *sql.Tx, init bool) error {
	var v, tables int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	if v == 1 {
		if err := tx.QueryRow("SELECT count(*) FROM sqlite_schema WHERE type='table' AND name IN ('documents','records')").Scan(&tables); err != nil {
			return err
		}
		if tables != 2 {
			return errors.New("extraction SQLite schema is incomplete")
		}
		return nil
	}
	if v != 0 {
		return fmt.Errorf("unsupported extraction SQLite schema version %d", v)
	}
	if err := tx.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name NOT LIKE 'sqlite_%'").Scan(&tables); err != nil {
		return err
	}
	if tables != 0 {
		return errors.New("unversioned extraction database has existing objects")
	}
	if !init {
		return nil
	}
	_, err := tx.Exec(schemaSQL)
	return err
}

func Read[H, T any](tx *sql.Tx, kind string, keep bool) (header H, records []T, ok bool, err error) {
	if tx == nil {
		return
	}
	var version int
	if err = tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version == 0 {
		return
	}
	var metadata []byte
	err = tx.QueryRow("SELECT metadata FROM documents WHERE kind=?", kind).Scan(&metadata)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
		return
	}
	if err != nil {
		return
	}
	if err = json.Unmarshal(metadata, &header); err != nil {
		return
	}
	if !keep {
		ok = true
		return
	}
	rows, err := tx.Query("SELECT payload FROM records WHERE kind=? ORDER BY ordinal", kind)
	if err != nil {
		return header, nil, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var value T
		if err := rows.Scan(&raw); err != nil {
			return header, nil, false, err
		}
		if err := json.Unmarshal(raw, &value); err != nil {
			return header, nil, false, err
		}
		records = append(records, value)
	}
	return header, records, true, rows.Err()
}

func Replace[H, T any](tx *sql.Tx, kind string, header H, records []T) error {
	raw, err := json.Marshal(header)
	if err != nil {
		return err
	}
	if _, err := tx.Exec("INSERT INTO documents VALUES (?, ?) ON CONFLICT(kind) DO UPDATE SET metadata=excluded.metadata", kind, raw); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM records WHERE kind=?", kind); err != nil {
		return err
	}
	stmt, err := tx.Prepare("INSERT INTO records VALUES (?, ?, ?)")
	if err != nil {
		return err
	}
	defer stmt.Close()
	for i := range records {
		raw, err := json.Marshal(records[i])
		if err != nil {
			return err
		}
		if _, err := stmt.Exec(kind, i, raw); err != nil {
			return err
		}
	}
	return nil
}

// Preflight validates the database before explicit deletion. Legacy documents
// are not decoded, including during clear.
func Preflight(dir, id string) error {
	return read(dir, id, func(tx *sql.Tx) error { return nil })
}

func Copy(dir, target, id string) error {
	if err := Snapshot(dir, id, func(tx *sql.Tx) error { return nil }); err != nil {
		return err
	}
	db, err := open(dir, id, false)
	if err != nil || db == nil {
		return err
	}
	defer db.Close()
	part := Path(target, id)
	if err := os.MkdirAll(filepath.Dir(part), 0o700); err != nil {
		return err
	}
	_, err = db.Exec("VACUUM INTO ?", part)
	return err
}

func Kinds(dir, id string) (result map[string]bool, err error) {
	result = map[string]bool{}
	err = read(dir, id, func(tx *sql.Tx) error {
		if tx == nil {
			return nil
		}
		var version int
		if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version == 0 {
			return err
		}
		rows, err := tx.Query("SELECT kind FROM documents")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var kind string
			if err := rows.Scan(&kind); err != nil {
				return err
			}
			result[kind] = true
		}
		return rows.Err()
	})
	return
}
