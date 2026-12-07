package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/application/storyknowledge"
	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/terms"

	_ "modernc.org/sqlite"
)

// The prototype stores the existing projections at one exact boundary, not
// canonical history. The benchmark keeps it out of the application's state and
// separates its build cost from indexed reads in fresh processes.
var errProjectionScope = errors.New("SQLite projection does not match work, boundary, and TOC order")

func projectionScope(novelID, boundary string, toc []library.TocEpisodeSummary) string {
	ids := make([]string, 0, len(toc)+2)
	ids = append(ids, novelID, boundary)
	for _, episode := range toc {
		ids = append(ids, episode.EpisodeIndex)
	}
	raw, _ := json.Marshal(ids)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func openProjection(path string, readOnly bool) (*sql.DB, error) {
	dsn := (&url.URL{Scheme: "file", Path: path}).String()
	if readOnly {
		dsn += "?mode=ro"
	}
	db, err := sql.Open("sqlite", dsn)
	if err == nil {
		db.SetMaxOpenConns(1)
	}
	return db, err
}

func writeSQLiteProjection(ctx context.Context, db *sql.DB, scope string, people []characters.Character, words []terms.Term) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `
		CREATE TABLE projection_scope (scope TEXT PRIMARY KEY);
		CREATE TABLE people (rank INTEGER PRIMARY KEY, category TEXT NOT NULL, payload BLOB NOT NULL);
		CREATE INDEX people_in_category ON people (category, rank);
		CREATE TABLE names (name TEXT NOT NULL, rank INTEGER NOT NULL, PRIMARY KEY (name, rank)) WITHOUT ROWID;
		CREATE TABLE words (rank INTEGER PRIMARY KEY, category TEXT NOT NULL, payload BLOB NOT NULL);
		CREATE INDEX words_in_category ON words (category, rank);
	`)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO projection_scope VALUES (?)", scope); err != nil {
		return err
	}
	putPerson, err := tx.PrepareContext(ctx, "INSERT INTO people VALUES (?, ?, ?)")
	if err != nil {
		return err
	}
	defer putPerson.Close()
	putName, err := tx.PrepareContext(ctx, "INSERT OR IGNORE INTO names VALUES (?, ?)")
	if err != nil {
		return err
	}
	defer putName.Close()
	putWord, err := tx.PrepareContext(ctx, "INSERT INTO words VALUES (?, ?, ?)")
	if err != nil {
		return err
	}
	defer putWord.Close()
	for rank, person := range people {
		category := ""
		if value, ok := person.Importance.(map[string]any); ok {
			category, _ = value["category"].(string)
		}
		data, err := json.Marshal(person)
		if err != nil {
			return err
		}
		if _, err := putPerson.ExecContext(ctx, rank, category, data); err != nil {
			return err
		}
		for _, name := range characters.VisibleLookupNames(person) {
			if normalized := characters.NormalizeLookupName(name); normalized != "" {
				if _, err := putName.ExecContext(ctx, normalized, rank); err != nil {
					return err
				}
			}
		}
	}
	for rank, word := range words {
		data, err := json.Marshal(word)
		if err != nil {
			return err
		}
		if _, err := putWord.ExecContext(ctx, rank, word.Category, data); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func readSQLiteProjection(ctx context.Context, db *sql.DB, expectedScope, mode, filter string, limit int) ([]json.RawMessage, error) {
	var storedScope string
	if err := db.QueryRowContext(ctx, "SELECT scope FROM projection_scope").Scan(&storedScope); err != nil {
		return nil, err
	}
	if storedScope != expectedScope {
		return nil, errProjectionScope
	}
	var query string
	args := []any{limit}
	switch mode {
	case "characters":
		query = "SELECT payload FROM people ORDER BY rank LIMIT ?"
		if filter != "" {
			query = "SELECT payload FROM people WHERE category = ? ORDER BY rank LIMIT ?"
			args = []any{filter, limit}
		}
	case "terms":
		query = "SELECT payload FROM words ORDER BY rank LIMIT ?"
		if filter != "" {
			query = "SELECT payload FROM words WHERE category = ? ORDER BY rank LIMIT ?"
			args = []any{filter, limit}
		}
	case "name":
		query = "SELECT people.payload FROM names JOIN people ON people.rank = names.rank WHERE names.name = ? ORDER BY names.rank LIMIT ?"
		args = []any{characters.NormalizeLookupName(filter), limit}
	default:
		return nil, fmt.Errorf("unknown projection query: %s", mode)
	}
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	results := make([]json.RawMessage, 0, limit)
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		results = append(results, json.RawMessage(data))
	}
	return results, rows.Err()
}

func BenchmarkExtractionSQLiteProjection(b *testing.B) {
	for _, size := range []int{2000, 5000} {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			list := make([]library.TocEpisodeSummary, size)
			for i := range list {
				list[i].EpisodeIndex = strconv.Itoa(i + 1)
			}
			boundary := strconv.Itoa(size)
			scope := projectionScope(extractionListNovelID, boundary, list)
			fixtures := func(b *testing.B) func(string) {
				b.Helper()
				dataDir := b.TempDir()
				extractionListFixture(b, dataDir, size)
				return func(path string) {
					b.Helper()
					dir := filepath.Join(dataDir, "state")
					people, ok, err := storyknowledge.CharactersAt(dir, extractionListNovelID, list, boundary)
					if err != nil || !ok || people.Status != "ready" {
						b.Fatalf("characters: %v %v %s", err, ok, people.Status)
					}
					words, err := storyknowledge.TermsAt(dir, extractionListNovelID, list, boundary)
					if err != nil || words.Status != "ready" {
						b.Fatalf("terms: %v %s", err, words.Status)
					}
					db, err := openProjection(path, false)
					if err != nil {
						b.Fatal(err)
					}
					defer db.Close()
					if err := writeSQLiteProjection(b.Context(), db, scope, people.Characters, words.Terms); err != nil {
						b.Fatal(err)
					}
				}
			}
			dir := os.Getenv("EXTRACTION_LIST_BENCH_INDEX_DIR")
			persist := dir != ""
			if !persist {
				dir = b.TempDir()
			}
			index := filepath.Join(dir, fmt.Sprintf("extraction-projection-%d.sqlite", size))
			b.Run("build", func(b *testing.B) {
				build := fixtures(b)
				b.ReportAllocs()
				for b.Loop() {
					if err := os.Remove(index); err != nil && !errors.Is(err, os.ErrNotExist) {
						b.Fatal(err)
					}
					build(index)
				}
				if info, err := os.Stat(index); err == nil {
					b.ReportMetric(float64(info.Size()), "file-B")
				}
			})
			for _, mode := range []string{"characters", "terms", "name"} {
				b.Run(mode, func(b *testing.B) {
					if _, err := os.Stat(index); errors.Is(err, os.ErrNotExist) && !persist {
						fixtures(b)(index)
					}
					db, err := openProjection(index, true)
					if err != nil {
						b.Fatal(err)
					}
					defer db.Close()
					limit, want, filter := 50, 50, ""
					if mode == "name" {
						limit, want, filter = 20, 1, fmt.Sprintf("合成人物%05d", size*2710/2000-1)
					}
					b.ReportAllocs()
					for b.Loop() {
						rows, err := readSQLiteProjection(b.Context(), db, scope, mode, filter, limit)
						if err != nil || len(rows) != want {
							b.Fatalf("projection read: %d, %v", len(rows), err)
						}
						// Include response serialization, like the YAML benchmark.
						if _, err := json.Marshal(rows); err != nil {
							b.Fatal(err)
						}
					}
				})
			}
		})
	}
}

func TestSQLiteProjectionKeepsYAMLResultsAndRejectsOtherBoundaries(t *testing.T) {
	const id = "synthetic"
	ctx := t.Context()
	dir := t.TempDir()
	toc := []library.TocEpisodeSummary{{EpisodeIndex: "20"}, {EpisodeIndex: "10"}}
	order := episodeorder.FromIDs([]string{"20", "10"})
	err := characters.SaveGeneratedSummaryWithOptions(dir, id, "10", []characters.GeneratedCharacter{
		{CharacterID: "char_one", CanonicalName: "合成人物", CanonicalEpisodeIndex: "20", FirstAppearanceEpisodeIndex: "20",
			Aliases: []characters.GeneratedTextVersion{{Text: "案内人", EpisodeIndex: "20"}, {Text: "王女", EpisodeIndex: "10"}}},
	}, []characters.HeuristicEpisode{
		{EpisodeIndex: "20", ContentEtag: "one"}, {EpisodeIndex: "10", ContentEtag: "two"},
	}, characters.SaveGeneratedSummaryOptions{TOCPositions: order})
	if err != nil {
		t.Fatal(err)
	}
	// Cover a term whose category and description change at the later boundary.
	err = terms.SaveGeneratedTerms(dir, id, "10", []terms.GeneratedTerm{{
		Term:               "合成の広場",
		CategoryHistory:    []terms.CategoryVersion{{EpisodeIndex: "20", Category: terms.CategoryPlace}, {EpisodeIndex: "10", Category: terms.CategoryOrganization}},
		DescriptionHistory: []terms.HistoryVersion{{EpisodeIndex: "20", Text: "広場。"}, {EpisodeIndex: "10", Text: "組織の通称。"}},
	}}, nil, order)
	if err != nil {
		t.Fatal(err)
	}
	for _, boundary := range []string{"20", "10"} {
		t.Run(boundary, func(t *testing.T) {
			yamlPeople, ok, err := storyknowledge.CharactersAt(dir, id, toc, boundary)
			if err != nil || !ok || yamlPeople.Status != "ready" {
				t.Fatalf("expected a committed YAML snapshot: %+v %v", yamlPeople, err)
			}
			yamlWords, err := storyknowledge.TermsAt(dir, id, toc, boundary)
			if err != nil || yamlWords.Status != "ready" {
				t.Fatalf("expected committed YAML terms: %+v %v", yamlWords, err)
			}
			db, err := openProjection(filepath.Join(t.TempDir(), "work.sqlite"), false)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			scope := projectionScope(id, boundary, toc)
			if err := writeSQLiteProjection(ctx, db, scope, yamlPeople.Characters, yamlWords.Terms); err != nil {
				t.Fatal(err)
			}
			name := "王女"
			indexed, err := readSQLiteProjection(ctx, db, scope, "name", name, 20)
			wantCount := 0
			if boundary == "10" {
				wantCount = 1
			}
			if err != nil || len(indexed) != wantCount {
				t.Fatalf("alias lookup at %s: %v %v", boundary, indexed, err)
			}
			wantPeople, _ := json.Marshal(yamlPeople.Characters)
			gotPeople, err := readSQLiteProjection(ctx, db, scope, "characters", "", 50)
			gotPeopleJSON, _ := json.Marshal(gotPeople)
			if err != nil || !bytes.Equal(wantPeople, gotPeopleJSON) {
				t.Fatalf("differing character projections: %s / %s (%v)", wantPeople, gotPeopleJSON, err)
			}
			wantWords, _ := json.Marshal(yamlWords.Terms)
			gotWords, err := readSQLiteProjection(ctx, db, scope, "terms", yamlWords.Terms[0].Category, 50)
			gotWordsJSON, _ := json.Marshal(gotWords)
			if err != nil || !bytes.Equal(wantWords, gotWordsJSON) {
				t.Fatalf("differing term projections: %s / %s (%v)", wantWords, gotWordsJSON, err)
			}

			for _, wrong := range []string{
				projectionScope(id, "other-boundary", toc),
				projectionScope(id, boundary, []library.TocEpisodeSummary{toc[1], toc[0]}),
				projectionScope("other-work", boundary, toc),
			} {
				if _, err := readSQLiteProjection(ctx, db, wrong, "name", name, 20); !errors.Is(err, errProjectionScope) {
					t.Fatalf("mismatched projection accepted: %v", err)
				}
			}
		})
	}
}
