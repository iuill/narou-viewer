// Package aijobs assembles the reader's AI processing history.
package aijobs

import (
	"context"
	"log"
	"sort"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/application/worldmap"
	"narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/library"
)

type Entry struct {
	extraction.Job
	Kind        string  `json:"kind"`
	NovelID     string  `json:"novelId"`
	NovelTitle  *string `json:"novelTitle"`
	NovelAuthor *string `json:"novelAuthor"`
	// Unlike the per-novel extraction API, history omits an empty strategy.
	GenerationStrategy string `json:"generationStrategy,omitempty"`
}

func List(ctx context.Context, stateDir, usageDB string, lib *library.Service, maps *worldmap.Service) ([]Entry, error) {
	records, err := extraction.LoadJobsForDisplay(stateDir)
	if err != nil {
		return nil, err
	}
	novels := make(map[string]library.NovelSummary)
	if lib != nil {
		if result, err := lib.ListNovels(ctx); err == nil {
			for _, novel := range result.Novels {
				novels[novel.NovelID] = novel
			}
		}
	}
	var sessions []worldmap.Session
	if maps != nil {
		sessions, err = maps.ListForHistory(ctx)
		if err != nil {
			log.Print("AI processing history: world map sessions could not be read")
		}
	}
	runs, err := ai.LoadRecentIllustrationRuns(usageDB)
	if err != nil {
		log.Print("AI processing history: illustration runs could not be read")
	}
	return combine(records, sessions, runs, novels, func(id string) *library.TocResponse {
		if lib == nil {
			return nil
		}
		toc, err := lib.GetToc(ctx, id)
		if err != nil {
			return nil
		}
		return toc
	}), nil
}

func combine(records []extraction.JobWithNovel, sessions []worldmap.Session, runs []ai.UsageRun, novels map[string]library.NovelSummary, loadTOC func(string) *library.TocResponse) []Entry {
	jobs := make([]Entry, 0, len(records)+len(sessions)+len(runs))
	for _, record := range records {
		jobs = append(jobs, Entry{Kind: "extraction", NovelID: record.NovelID, Job: record.Job, GenerationStrategy: record.Job.GenerationStrategy})
	}
	for _, session := range sessions {
		jobs = append(jobs, mapEntry(session))
	}
	numbers := map[string]map[string]int{}
	for _, run := range runs {
		if run.NovelID == nil {
			continue
		}
		entry := Entry{Kind: "illustration", NovelID: *run.NovelID, NovelTitle: run.NovelTitle, Job: extraction.Job{
			JobID: run.RunID, ModelID: run.ModelID, Status: run.Status, CreatedAt: run.StartedAt,
			StartedAt: new(run.StartedAt), FinishedAt: new(run.FinishedAt), ErrorMessage: run.ErrorMessage,
		}}
		if run.CurrentEpisodeIndex != nil {
			entry.RequestedUpToEpisodeIndex = *run.CurrentEpisodeIndex
			if _, loaded := numbers[entry.NovelID]; !loaded {
				numbers[entry.NovelID] = nil
				if toc := loadTOC(entry.NovelID); toc != nil {
					positions := make(map[string]int, len(toc.Episodes))
					for i, episode := range toc.Episodes {
						positions[episode.EpisodeIndex] = i + 1
					}
					numbers[entry.NovelID] = positions
				}
			}
			entry.TargetEpisodeNumber = numbers[entry.NovelID][entry.RequestedUpToEpisodeIndex]
		}
		jobs = append(jobs, entry)
	}
	for i := range jobs {
		if novel, ok := novels[jobs[i].NovelID]; ok {
			jobs[i].NovelTitle = new(novel.Title)
			jobs[i].NovelAuthor = new(novel.Author)
		}
	}
	sort.SliceStable(jobs, func(i, j int) bool { return jobs[i].CreatedAt > jobs[j].CreatedAt })
	return jobs
}

func mapEntry(session worldmap.Session) Entry {
	job := extraction.Job{
		JobID: session.ID, RequestedUpToEpisodeIndex: session.Boundary, TargetEpisodeNumber: session.BoundaryNumber,
		ModelID: new(session.ModelID), Status: session.Status, ProgressStage: new(session.Status),
		CreatedAt: session.CreatedAt.Format(time.RFC3339Nano),
	}
	switch session.Status {
	case "spec_running", "prompt_running", "images_running":
		job.Status = "running"
	case "prompt_ready", "ready":
		job.Status = "completed"
	}
	if job.Status != "running" {
		job.FinishedAt = new(session.UpdatedAt.Format(time.RFC3339Nano))
	}
	if session.Error != "" {
		job.ErrorMessage = new(session.Error)
	}
	return Entry{Kind: "world_map", NovelID: session.NovelID, Job: job}
}
