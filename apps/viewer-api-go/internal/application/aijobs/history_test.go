package aijobs

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/application/worldmap"
	"narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/library"
)

func TestCombinedHistory(t *testing.T) {
	now := time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)
	records := []extraction.JobWithNovel{{NovelID: "a", Job: extraction.Job{
		JobID: "extract", CreatedAt: now.Format(time.RFC3339Nano), GenerationStrategy: "serial", ActiveWorkers: []extraction.ActiveWorker{{WorkerIndex: 2}},
	}}}
	sessions := []worldmap.Session{{ID: "map", NovelID: "a", Status: "images_running", CreatedAt: now}}
	runs := []ai.UsageRun{{}, {RunID: "recent", NovelID: new("a"), CurrentEpisodeIndex: new("3"), StartedAt: "2025-01-03T00:00:00Z"}, {RunID: "older", NovelID: new("a"), CurrentEpisodeIndex: new("91"), StartedAt: "2025-01-01T00:00:00Z"}}
	calls := 0
	jobs := combine(records, sessions, runs, map[string]library.NovelSummary{"a": {Title: "合成作品"}}, func(string) *library.TocResponse {
		calls++
		return &library.TocResponse{Episodes: []library.TocEpisodeSummary{{EpisodeIndex: "91"}, {EpisodeIndex: "3"}}}
	})
	if calls != 1 || len(jobs) != 4 || jobs[0].JobID != "recent" || jobs[0].TargetEpisodeNumber != 2 || jobs[1].JobID != "extract" || jobs[2].Status != "running" || jobs[2].FinishedAt != nil || jobs[3].TargetEpisodeNumber != 1 {
		t.Fatalf("calls=%d jobs=%+v", calls, jobs)
	}
	data, err := json.Marshal(jobs)
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	for i, row := range rows {
		if row["novelTitle"] != "合成作品" || row["jobId"] != jobs[i].JobID {
			t.Fatalf("row %d: %v", i, row)
		}
		if _, ok := row["generationStrategy"]; ok != (i == 1) {
			t.Fatalf("strategy: %v", row)
		}
	}
	if rows[1]["generationStrategy"] != "serial" || rows[1]["activeWorkers"] == nil || rows[2]["progressStage"] != "images_running" {
		t.Fatalf("unexpected history: %s", data)
	}
}

func TestUnavailableTOCAndDeletedNovel(t *testing.T) {
	run := ai.UsageRun{NovelID: new("missing"), NovelTitle: new("保存した題名"), CurrentEpisodeIndex: new("5")}
	calls := 0
	jobs := combine(nil, nil, []ai.UsageRun{run, run}, nil, func(string) *library.TocResponse { calls++; return nil })
	if calls != 1 || len(jobs) != 2 || jobs[0].TargetEpisodeNumber != 0 || *jobs[0].NovelTitle != "保存した題名" {
		t.Fatalf("fallback: %+v", jobs)
	}
}

// Check declared fields as well as the JSON examples above. An optional field
// can be absent from every fixture yet expose data when populated in production.
func TestHistoryPublicFields(t *testing.T) {
	for _, tc := range []struct {
		typ  reflect.Type
		keys string
	}{
		{reflect.TypeFor[Entry](), `
 kind novelId novelTitle novelAuthor jobId requestedUpToEpisodeIndex
 targetEpisodeNumber loadedEpisodeCount profileId profileLabel generationMode
 generationStrategy modelId status progress progressStage stageProgress
 stageDurationsMs currentBatchIndex batchCount completedBatchCount
 generatedCharacterCount generatedTermCount activeWorkers createdAt
 startedAt finishedAt errorMessage`},
		{reflect.TypeFor[extraction.ActiveWorker](), "workerIndex batchIndex startEpisodeIndex endEpisodeIndex phase"},
		{reflect.TypeFor[extraction.StageProgress](), "completed total"},
	} {
		var got []string
		for _, field := range reflect.VisibleFields(tc.typ) {
			key, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if !field.IsExported() || key == "-" || field.Anonymous && key == "" {
				continue
			}
			if key == "" {
				key = field.Name
			}
			got = append(got, key)
		}
		want := strings.Fields(tc.keys)
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s: review the fields exposed by AI history\ngot  %v\nwant %v", tc.typ, got, want)
		}
	}
}
