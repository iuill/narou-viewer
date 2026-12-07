// Package extractiondb owns the per-work SQLite storage for committed extraction.
package extractiondb

import (
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/text/unicode/norm"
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

var ErrOldSQLite = errors.New("旧形式の人物・用語 SQLite データがあります。「生成データをクリア」してから再生成してください。")

var ErrLegacy = errors.New("旧形式の人物・用語データがあります。「生成データをクリア」してから再生成してください。")

// IsObsolete reports a recognized old format that may be explicitly cleared.
func IsObsolete(err error) bool { return errors.Is(err, ErrLegacy) || errors.Is(err, ErrOldSQLite) }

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
	dsn := (&url.URL{Scheme: "file", Path: absolute}).String() + fmt.Sprintf("?mode=rw&_pragma=foreign_keys(1)&_pragma=busy_timeout(%d)", busyTimeout)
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
	return read(dir, id, false, fn)
}

func read(dir, id string, allowObsolete bool, fn func(*sql.Tx) error) error {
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
	if err := schema(tx, false); err != nil && !(allowObsolete && errors.Is(err, ErrOldSQLite)) {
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
			return errors.New("obsolete extraction SQLite schema is incomplete")
		}
		return ErrOldSQLite
	}
	if v == 2 {
		if err := tx.QueryRow("SELECT count(*) FROM sqlite_schema WHERE type='table' AND name IN ('result_sets','character_records','character_names','character_versions','character_mentions','character_merges','retired_characters','unresolved_mentions','unresolved_candidates','extracted_episodes','terms','term_versions')").Scan(&tables); err != nil {
			return err
		}
		if tables != 12 {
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

type Header struct {
	NovelID              string
	SchemaVersion        int
	Frontier             *string
	NextCharacterOrdinal int
}

func ReadHeader(tx *sql.Tx, kind string) (h Header, ok bool, err error) {
	if tx == nil {
		return
	}
	var version int
	if err = tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version == 0 {
		return
	}
	err = tx.QueryRow("SELECT novel_id,schema_version,frontier,next_character_ordinal FROM result_sets WHERE kind=?", kind).
		Scan(&h.NovelID, &h.SchemaVersion, &h.Frontier, &h.NextCharacterOrdinal)
	if errors.Is(err, sql.ErrNoRows) {
		return h, false, nil
	}
	return h, err == nil, err
}

// ReplaceHeader removes the previous result set and its dependent rows inside
// the caller's publication transaction.
func ReplaceHeader(tx *sql.Tx, kind string, h Header) error {
	if _, err := tx.Exec("DELETE FROM result_sets WHERE kind=?", kind); err != nil {
		return err
	}
	_, err := tx.Exec("INSERT INTO result_sets VALUES(?,?,?,?,?)", kind, h.NovelID, h.SchemaVersion, h.Frontier, h.NextCharacterOrdinal)
	return err
}

func LookupName(text string) string {
	return strings.ToLower(strings.TrimSpace(norm.NFKC.String(text)))
}

func Rows(tx *sql.Tx, query string, scan func(*sql.Rows) error, args ...any) error {
	rows, err := tx.Query(query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// Preflight validates the database before explicit deletion. Legacy documents
// are not decoded, including during clear.
func Preflight(dir, id string) error {
	return read(dir, id, true, func(*sql.Tx) error { return nil })
}

// CheckFormat rejects obsolete and unsupported formats before scheduling extraction.
func CheckFormat(dir, id string) error {
	return Snapshot(dir, id, func(*sql.Tx) error { return nil })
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
	err = read(dir, id, true, func(tx *sql.Tx) error {
		if tx == nil {
			return nil
		}
		var version int
		if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version == 0 {
			return err
		}
		query := "SELECT kind FROM result_sets"
		if version == 1 {
			query = "SELECT kind FROM documents"
		}
		rows, err := tx.Query(query)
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

// Writer prepares each statement once per result set replacement.
type Writer struct {
	Tx         *sql.Tx
	statements map[string]*sql.Stmt
}

func (w *Writer) Exec(query string, args ...any) error {
	if w.statements == nil {
		w.statements = map[string]*sql.Stmt{}
	}
	stmt := w.statements[query]
	if stmt == nil {
		var err error
		stmt, err = w.Tx.Prepare(query)
		if err != nil {
			return err
		}
		w.statements[query] = stmt
	}
	_, err := stmt.Exec(args...)
	return err
}

func (w *Writer) Close() {
	for _, stmt := range w.statements {
		_ = stmt.Close()
	}
}
