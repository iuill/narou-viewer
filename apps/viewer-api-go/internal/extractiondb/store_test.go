package extractiondb

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBusyTimeoutDiffersForReadsAndSaves(t *testing.T) {
	dir := t.TempDir()
	assertTimeout := func(tx *sql.Tx, want int) error {
		t.Helper()
		var timeout int
		if err := tx.QueryRow("PRAGMA busy_timeout").Scan(&timeout); err != nil {
			return err
		}
		if timeout != want {
			t.Fatalf("busy_timeout = %d ms, want %d ms", timeout, want)
		}
		return nil
	}
	if err := Update(dir, "work", func(tx *sql.Tx) error { return assertTimeout(tx, 30000) }); err != nil {
		t.Fatal(err)
	}
	if err := Snapshot(dir, "work", func(tx *sql.Tx) error { return assertTimeout(tx, 5000) }); err != nil {
		t.Fatal(err)
	}
}

func TestCommitAndRollbackKeepTheSamePublication(t *testing.T) {
	dir := t.TempDir()
	novel := "work"
	abort := errors.New("cancel publication")
	update := func(boundary string, fail bool) error {
		return Update(dir, novel, func(tx *sql.Tx) error {
			if err := ReplaceHeader(tx, Terms, Header{Frontier: &boundary}); err != nil {
				return err
			}
			if fail {
				return abort
			}
			if err := ReplaceHeader(tx, Events, Header{Frontier: &boundary}); err != nil {
				return err
			}
			return ReplaceHeader(tx, Profiles, Header{Frontier: &boundary})
		})
	}
	if err := update("1", false); err != nil {
		t.Fatal(err)
	}
	if err := update("2", true); !errors.Is(err, abort) {
		t.Fatal(err)
	}
	if err := Snapshot(dir, novel, func(tx *sql.Tx) error {
		var mode string
		if err := tx.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "delete" {
			t.Fatalf("journal mode = %q, err = %v", mode, err)
		}
		for _, kind := range []string{Terms, Events, Profiles} {
			header, ok, err := ReadHeader(tx, kind)
			if err != nil || !ok || header.Frontier == nil || *header.Frontier != "1" {
				t.Fatalf("inconsistent %s: %+v %v %v", kind, header, ok, err)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	copyDir := t.TempDir()
	if err := Copy(dir, copyDir, novel); err != nil {
		t.Fatal(err)
	}
	kinds, err := Kinds(copyDir, novel)
	if err != nil || !kinds[Events] || !kinds[Profiles] || !kinds[Terms] {
		t.Fatalf("copy: %v %v", kinds, err)
	}
}

func TestLegacyAndFutureVersionBlockWrites(t *testing.T) {
	dir := t.TempDir()
	id := "work"
	legacy := filepath.Join(dir, Terms, id+".yaml")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
		t.Fatal(err)
	}
	const contents = "unparsed: ["
	if err := os.WriteFile(legacy, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	empty := func(*sql.Tx) error { t.Fatal("unexpected read or write"); return nil }
	for _, fn := range []func(string, string, func(*sql.Tx) error) error{Update, Snapshot} {
		if err := fn(dir, id, empty); !errors.Is(err, ErrLegacy) {
			t.Fatal(err)
		}
	}
	if raw, err := os.ReadFile(legacy); err != nil || string(raw) != contents {
		t.Fatalf("legacy was modified: %q %v", raw, err)
	}
	if _, err := os.Stat(Path(dir, id)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected DB: %v", err)
	}
	if err := os.Remove(legacy); err != nil {
		t.Fatal(err)
	}
	db, err := open(dir, id, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("PRAGMA user_version=5"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	for _, err := range []error{Update(dir, id, empty), Snapshot(dir, id, empty), Preflight(dir, id)} {
		if err == nil || !strings.Contains(err.Error(), "version 5") {
			t.Fatalf("future version accepted: %v", err)
		}
	}
}

func TestObsoleteSQLiteIsNotChangedAndCanBeExplicitlyCleared(t *testing.T) {
	dir := t.TempDir()
	id := "work"
	db, err := open(dir, id, true)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("CREATE TABLE documents(kind TEXT PRIMARY KEY, metadata BLOB); CREATE TABLE records(kind TEXT, ordinal INTEGER, payload BLOB); INSERT INTO documents VALUES ('character_profiles',x'00'); PRAGMA user_version=1")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	path := Path(dir, id)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	called := false
	callback := func(*sql.Tx) error { called = true; return nil }
	if err := Snapshot(dir, id, callback); !errors.Is(err, ErrOldSQLite) {
		t.Fatal(err)
	}
	if err := Update(dir, id, callback); !errors.Is(err, ErrOldSQLite) {
		t.Fatal(err)
	}
	if called {
		t.Fatal("obsolete DB reached application callback")
	}
	if err := Preflight(dir, id); err != nil {
		t.Fatal(err)
	}
	kinds, err := Kinds(dir, id)
	if err != nil || !kinds[Profiles] {
		t.Fatalf("%v %v", kinds, err)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(before) != string(after) {
		t.Fatalf("obsolete DB was modified: %v", err)
	}
}
