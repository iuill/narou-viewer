package viewerfixture

import (
	"database/sql"
	"narou-viewer/apps/viewer-api-go/internal/extractiontest"
	"os"
	"path/filepath"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/characters"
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
	db, err := sql.Open("sqlite", filepath.Join(libraryRoot, "library.sqlite"))
	if err != nil {
		t.Fatalf("open library sqlite: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(`
		CREATE TABLE works (
			id INTEGER PRIMARY KEY,
			site TEXT NOT NULL,
			site_name TEXT NOT NULL,
			site_work_id TEXT NOT NULL,
			source_url TEXT NOT NULL,
			title TEXT NOT NULL,
			author TEXT NOT NULL,
			story TEXT NOT NULL,
			directory TEXT NOT NULL,
			fetched_at TEXT NOT NULL,
			fetch_status TEXT NOT NULL,
			last_fetch_error TEXT NOT NULL,
			last_failed_episode_id TEXT NOT NULL,
			resume_episode_id TEXT NOT NULL,
			expected_episode_count INTEGER NOT NULL
		);
		CREATE TABLE episodes (
			work_id INTEGER NOT NULL,
			episode_id TEXT NOT NULL,
			site_episode_id TEXT NOT NULL,
			source_url TEXT NOT NULL,
			sort_order INTEGER NOT NULL,
			display_index TEXT NOT NULL,
			title TEXT NOT NULL,
			chapter TEXT NOT NULL,
			subchapter TEXT NOT NULL,
			published_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			body_path TEXT NOT NULL,
			raw_path TEXT NOT NULL,
			content_hash TEXT NOT NULL,
			fetched_at TEXT NOT NULL,
			body_status TEXT NOT NULL,
			last_fetch_error TEXT NOT NULL
		);
		INSERT INTO works VALUES (1, 'syosetu', '小説家になろう', 'n1234', 'https://ncode.syosetu.com/n1234/', 'Fixture Novel', 'Author', 'Story', 'works/syosetu/n1234', '2026-01-01T00:00:00Z', 'complete', '', '', '', 1);
		INSERT INTO episodes VALUES (1, '1', '1', 'https://ncode.syosetu.com/n1234/1/', 0, '1', 'Episode 1', 'Chapter', '', '2026-01-01T00:00:00Z', '2026-01-02T00:00:00Z', 'works/syosetu/n1234/episodes/1.json', '', 'hash-1', '2026-01-02T00:00:00Z', 'complete', '');
	`); err != nil {
		t.Fatalf("seed library sqlite: %v", err)
	}
	writeHTTPFixtureFile(t, filepath.Join(libraryRoot, "works", "syosetu", "n1234", "episodes", "1.json"), `{
		"schema_version": 1,
		"episode_id": "1",
		"site_episode_id": "1",
		"source_url": "https://ncode.syosetu.com/n1234/1/",
		"sort_order": 0,
		"display_index": "1",
		"title": "Episode 1",
		"chapter": "Chapter",
		"subchapter": "",
		"published_at": "2026-01-01T00:00:00Z",
		"updated_at": "2026-01-02T00:00:00Z",
		"blocks": [{"type":"paragraph","section":"body","text":"本文です。"}],
		"fetched_at": "2026-01-02T00:00:00Z"
	}`)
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
