package viewerfixture

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/extractiontest"
	"narou-viewer/apps/viewer-api-go/internal/fetcher"
	"narou-viewer/apps/viewer-api-go/internal/fetchertest"
	"narou-viewer/apps/viewer-api-go/internal/library"

	_ "modernc.org/sqlite"
)

func New(t *testing.T) string {
	t.Helper()
	dataDir := t.TempDir()
	libraryRoot := filepath.Join(dataDir, "novel-fetcher")
	if err := os.MkdirAll(filepath.Join(libraryRoot, "works", "syosetu", "n1234", "episodes"), 0o755); err != nil {
		t.Fatalf("mkdir library fixture: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(libraryRoot, "works", "syosetu", "n1234", "assets", "episodes", "1"), 0o755); err != nil {
		t.Fatalf("mkdir asset fixture: %v", err)
	}
	stateDir := filepath.Join(dataDir, "state")
	if err := os.MkdirAll(filepath.Join(stateDir, "character_profiles"), 0o755); err != nil {
		t.Fatalf("mkdir character profile fixture: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(stateDir, "extraction_jobs"), 0o755); err != nil {
		t.Fatalf("mkdir character job fixture: %v", err)
	}
	writeHTTPFixtureFile(t, filepath.Join(libraryRoot, "works", "syosetu", "n1234", "episodes", "1.json"), episodeBody("1", 0))
	writeHTTPFixtureFile(t, filepath.Join(libraryRoot, "works", "syosetu", "n1234", "assets", "episodes", "1", "pic.jpg"), "jpg")
	novelID := library.NovelID(library.Work{ID: 1, Site: "syosetu", SiteWorkID: "n1234"})
	if err := extractiontest.SaveGeneratedSummary(stateDir, novelID, "1", []characters.GeneratedCharacter{{
		CharacterID: "alice", CanonicalName: "アリス", CanonicalEpisodeIndex: "1", FirstAppearanceEpisodeIndex: "1",
		SummaryHistory: []characters.GeneratedHistoryVersion{{Text: "テスト人物。", EpisodeIndex: "1"}},
	}}); err != nil {
		t.Fatal(err)
	}
	writeHTTPFixtureFile(t, filepath.Join(stateDir, "extraction_jobs", "job-1.yaml"), `
schema_version: 2
revision: 1
job_id: job-1
novel_id: `+novelID+`
requested_up_to_episode_index: "1"
profile_id: default
profile_label: Default
generation_mode: heuristic
model_id: null
status: completed
created_at: 2026-01-01T00:00:00Z
started_at: 2026-01-01T00:00:01Z
finished_at: 2026-01-01T00:00:02Z
error_message: null
`)
	SeedUsage(t, filepath.Join(stateDir, "ai_usage.sqlite"))
	return dataDir
}
func SeedUsage(t *testing.T, dbPath string) {
	t.Helper()
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open ai usage sqlite: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(`
		CREATE TABLE ai_usage_runs (
			run_id TEXT PRIMARY KEY,
			feature TEXT NOT NULL,
			workflow_name TEXT NOT NULL,
			status TEXT NOT NULL,
			started_at TEXT NOT NULL,
			finished_at TEXT NOT NULL,
			elapsed_ms INTEGER NOT NULL,
			novel_id TEXT,
			novel_title TEXT,
			current_episode_index TEXT,
			model_id TEXT,
			profile_id TEXT,
			profile_label TEXT,
			generation_mode TEXT NOT NULL,
			answer_chars INTEGER NOT NULL,
			request_count INTEGER NOT NULL,
			input_tokens INTEGER NOT NULL,
			output_tokens INTEGER NOT NULL,
			total_tokens INTEGER NOT NULL,
			cached_input_tokens INTEGER NOT NULL,
			reasoning_output_tokens INTEGER NOT NULL,
			total_cost REAL NOT NULL,
			tool_call_count INTEGER NOT NULL,
			tool_result_count INTEGER NOT NULL,
			error_message TEXT
		);
		CREATE TABLE ai_usage_requests (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			run_id TEXT NOT NULL,
			request_index INTEGER NOT NULL,
			kind TEXT NOT NULL,
			parent_request_index INTEGER,
			tool_names TEXT NOT NULL,
			tool_summaries TEXT NOT NULL,
			input_tokens INTEGER NOT NULL,
			output_tokens INTEGER NOT NULL,
			total_tokens INTEGER NOT NULL,
			cached_input_tokens INTEGER NOT NULL,
			reasoning_output_tokens INTEGER NOT NULL,
			cost REAL NOT NULL
		);
		CREATE TABLE ai_usage_run_snapshots (
			run_id TEXT PRIMARY KEY,
			snapshot_json TEXT NOT NULL
		);
		INSERT INTO ai_usage_runs (
			run_id, feature, workflow_name, status, started_at, finished_at, elapsed_ms,
			novel_id, novel_title, current_episode_index, model_id, profile_id, profile_label,
			generation_mode, answer_chars, request_count, input_tokens, output_tokens, total_tokens,
			cached_input_tokens, reasoning_output_tokens, total_cost, tool_call_count, tool_result_count,
			error_message
		) VALUES ('run-http', 'extraction', 'Extraction', 'completed', '2026-01-01T00:00:00Z', '2026-01-01T00:00:01Z', 1000, 'n0000aa', 'Novel', '1', 'openrouter/auto', 'default', 'Default', 'openrouter', 10, 1, 1, 2, 3, 0, 0, 0.01, 0, 0, NULL);
		INSERT INTO ai_usage_requests (
			run_id, request_index, kind, parent_request_index, tool_names, tool_summaries,
			input_tokens, output_tokens, total_tokens, cached_input_tokens, reasoning_output_tokens, cost
		) VALUES ('run-http', 1, 'chat', NULL, '[]', '[]', 1, 2, 3, 0, 0, 0.01);
		INSERT INTO ai_usage_run_snapshots (run_id, snapshot_json)
		VALUES ('run-http', '{"runId":"run-http","schemaVersion":1}');
	`); err != nil {
		t.Fatalf("seed ai usage sqlite: %v", err)
	}
}
func writeHTTPFixtureFile(t *testing.T, path string, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write fixture file: %v", err)
	}
}

func episodeBody(id string, position int) string {
	return fmt.Sprintf(`{
		"schema_version": 1,
		"episode_id": %[1]q,
		"site_episode_id": %[1]q,
		"source_url": "https://ncode.syosetu.com/n1234/%[1]s/",
		"sort_order": %[2]d,
		"display_index": %[1]q,
		"title": "Episode %[3]d",
		"chapter": "Chapter",
		"subchapter": "",
		"published_at": "2026-01-01T00:00:00Z",
		"updated_at": "2026-01-02T00:00:00Z",
		"blocks": [{"type":"paragraph","section":"body","text":"本文です。"}],
		"fetched_at": "2026-01-02T00:00:00Z"
	}`, id, position, position+1)
}

func Library(dataDir string) *library.Service {
	return library.NewServiceWithFetcher(filepath.Join(dataDir, "novel-fetcher"), Reader())
}

func Reader(episodeIDs ...string) fetchertest.Library {
	if len(episodeIDs) == 0 {
		episodeIDs = []string{"1"}
	}
	count := len(episodeIDs)
	work := fetcher.LibraryWork{
		ID: 1, Site: "syosetu", SiteName: "小説家になろう", SiteWorkID: "n1234", SourceURL: "https://ncode.syosetu.com/n1234/",
		Title: "Fixture Novel", Author: "Author", Story: "Story", Directory: "works/syosetu/n1234", FetchedAt: "2026-01-01T00:00:00Z",
		FetchStatus: "complete", EpisodeLen: count, SavedEpisodeLen: count, ExpectedEpisodeLen: count,
	}
	reader := fetchertest.Library{
		Works:    []fetcher.LibraryWork{work},
		Episodes: make(map[int][]fetcher.LibraryEpisode),
		Payloads: make(map[string]fetcher.LibraryEpisodeResponse),
	}
	for i, id := range episodeIDs {
		episode := fetcher.LibraryEpisode{
			EpisodeID: id, SiteEpisodeID: id, DisplayIndex: id, SortOrder: i,
			SourceURL: work.SourceURL + id + "/", Title: fmt.Sprintf("Episode %d", i+1), Chapter: "Chapter",
			PublishedAt: work.FetchedAt, UpdatedAt: "2026-01-02T00:00:00Z", FetchedAt: "2026-01-02T00:00:00Z",
			ContentHash: fmt.Sprintf("hash-%d", i+1), BodyStatus: "complete",
		}
		reader.Episodes[1] = append(reader.Episodes[1], episode)
		reader.Payloads["1:"+id] = fetcher.LibraryEpisodeResponse{Work: work, Episode: episode, Canonical: []byte(episodeBody(id, i))}
	}
	return reader
}
