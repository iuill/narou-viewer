package extractionruntime

import (
	"context"
	"errors"
	"maps"
	"testing"
	"testing/synctest"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	appextraction "narou-viewer/apps/viewer-api-go/internal/application/extraction"
	core "narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

type fakeExecutionSettings struct {
	response ai.SettingsResponse
	config   *store.ResolvedAIGenerationConfig
	err      error
}

func (s fakeExecutionSettings) GetAIGenerationSettings() (ai.SettingsResponse, error) {
	return s.response, s.err
}

func (s fakeExecutionSettings) ResolveActiveAIGenerationConfig() (*store.ResolvedAIGenerationConfig, error) {
	return s.config, s.err
}

type captureWorkflow struct {
	resolvedOverride *store.ResolvedAIGenerationConfig
}

func (w *captureWorkflow) GenerateAndSave(_ context.Context, _ string, _ string, resolvedOverride *store.ResolvedAIGenerationConfig, _ string, _ func(appextraction.BatchProgress)) (appextraction.FinalCounts, error) {
	w.resolvedOverride = resolvedOverride
	return appextraction.FinalCounts{}, nil
}

type fakeWorkflow struct {
	err error
}

type multiBatchWorkflow struct{}

type parallelWorkerWorkflow struct{}

type discoveryWorkflow struct{}

func (multiBatchWorkflow) GenerateAndSave(_ context.Context, _ string, _ string, _ *store.ResolvedAIGenerationConfig, _ string, progressSink func(appextraction.BatchProgress)) (appextraction.FinalCounts, error) {
	progressSink(appextraction.BatchProgress{Phase: "start", Batch: core.Batch{BatchIndex: 1, BatchCount: 2}})
	progressSink(appextraction.BatchProgress{Phase: "complete", Batch: core.Batch{BatchIndex: 1, BatchCount: 2}, CompletedBatchCount: 1, MergedCharacterCount: 3, MergedTermCount: 2})
	progressSink(appextraction.BatchProgress{Phase: "start", Batch: core.Batch{BatchIndex: 2, BatchCount: 2}})
	return appextraction.FinalCounts{CharacterCount: 3, TermCount: 2}, nil
}

func (parallelWorkerWorkflow) GenerateAndSave(_ context.Context, _ string, _ string, _ *store.ResolvedAIGenerationConfig, _ string, progressSink func(appextraction.BatchProgress)) (appextraction.FinalCounts, error) {
	first := core.Batch{BatchIndex: 1, BatchCount: 2, EpisodeIndexes: []string{"1"}}
	second := core.Batch{BatchIndex: 2, BatchCount: 2, EpisodeIndexes: []string{"2", "3"}}
	progressSink(appextraction.BatchProgress{Phase: "parallelStart", Batch: first, WorkerIndex: 1})
	progressSink(appextraction.BatchProgress{Phase: "parallelStart", Batch: second, WorkerIndex: 2})
	progressSink(appextraction.BatchProgress{Phase: "complete", Batch: first, WorkerIndex: 1, CompletedBatchCount: 1, MergedCharacterCount: 2, MergedTermCount: 1})
	return appextraction.FinalCounts{CharacterCount: 2, TermCount: 1}, nil
}

func (discoveryWorkflow) GenerateAndSave(_ context.Context, _ string, _ string, _ *store.ResolvedAIGenerationConfig, _ string, progressSink func(appextraction.BatchProgress)) (appextraction.FinalCounts, error) {
	batch := core.Batch{BatchIndex: 1, BatchCount: 1, EpisodeIndexes: []string{"1"}}
	progressSink(appextraction.BatchProgress{Phase: "discoveryStart", Batch: batch, WorkerIndex: 1})
	progressSink(appextraction.BatchProgress{Phase: "discoveryComplete", Batch: batch, WorkerIndex: 1, CompletedBatchCount: 1})
	progressSink(appextraction.BatchProgress{Phase: "discoveryError", Batch: batch, WorkerIndex: 1})
	progressSink(appextraction.BatchProgress{Phase: "error", Batch: batch, WorkerIndex: 1})
	return appextraction.FinalCounts{}, nil
}

type stageCounterWorkflow struct{}

func (stageCounterWorkflow) GenerateAndSave(_ context.Context, _, _ string, _ *store.ResolvedAIGenerationConfig, _ string, sink func(appextraction.BatchProgress)) (appextraction.FinalCounts, error) {
	appextraction.ReportStage(sink, "loadingEpisodes")
	for _, completed := range []int{0, 840} {
		sink(appextraction.BatchProgress{Stage: "loadingEpisodes", StageProgress: &core.StageProgress{Completed: completed, Total: 2000}})
	}
	appextraction.ReportStage(sink, "planningBatches")
	return appextraction.FinalCounts{}, nil
}

func (w fakeWorkflow) GenerateAndSave(ctx context.Context, novelID string, upToEpisodeIndex string, resolvedOverride *store.ResolvedAIGenerationConfig, strategy string, progressSink func(appextraction.BatchProgress)) (appextraction.FinalCounts, error) {
	progressSink(appextraction.BatchProgress{
		Phase: "start",
		Batch: core.Batch{BatchIndex: 1, BatchCount: 2},
	})
	progressSink(appextraction.BatchProgress{
		Phase:                "complete",
		Batch:                core.Batch{BatchIndex: 1, BatchCount: 2},
		CompletedBatchCount:  1,
		MergedCharacterCount: 3,
		MergedTermCount:      2,
	})
	return appextraction.FinalCounts{CharacterCount: 3, TermCount: 2}, w.err
}

type fakeJobStore struct {
	jobs []core.Job
	err  error
}

func (s *fakeJobStore) SaveIfCurrentStatus(_ string, job core.Job, _ ...string) (bool, error) {
	job.ActiveWorkers = append([]core.ActiveWorker(nil), job.ActiveWorkers...)
	s.jobs = append(s.jobs, job)
	return s.err == nil, s.err
}

func (s *fakeJobStore) SavePausingStageDurations(string, string, map[string]int64) error {
	return s.err
}

type blockingFilesystemJobStore struct {
	stateDir string
	entered  chan struct{}
	release  chan struct{}
}

func (s *blockingFilesystemJobStore) SaveIfCurrentStatus(novelID string, job core.Job, expectedStatuses ...string) (bool, error) {
	s.entered <- struct{}{}
	<-s.release
	return core.SaveJobIfCurrentStatus(s.stateDir, novelID, job, expectedStatuses...)
}

func (s *blockingFilesystemJobStore) SavePausingStageDurations(novelID, jobID string, durations map[string]int64) error {
	return core.SavePausingJobStageDurations(s.stateDir, novelID, jobID, durations)
}

type timingWorkflow func(func(appextraction.BatchProgress)) error

func (w timingWorkflow) GenerateAndSave(_ context.Context, _, _ string, _ *store.ResolvedAIGenerationConfig, _ string, sink func(appextraction.BatchProgress)) (appextraction.FinalCounts, error) {
	return appextraction.FinalCounts{}, w(sink)
}

func TestProcessorMeasuresWallTimeAcrossOverlappingWorkers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &fakeJobStore{}
		w := timingWorkflow(func(sink func(appextraction.BatchProgress)) error {
			appextraction.ReportStage(sink, "lockingTarget")
			time.Sleep(2 * time.Second)
			sink(appextraction.BatchProgress{Stage: "loadingEpisodes", TargetEpisodeNumber: 2, StageProgress: &core.StageProgress{Total: 1}})
			time.Sleep(3 * time.Second)
			sink(appextraction.BatchProgress{Stage: "loadingEpisodes", TargetEpisodeNumber: 2, StageProgress: &core.StageProgress{Completed: 1, Total: 1}})
			appextraction.ReportStage(sink, "planningBatches")
			time.Sleep(time.Second)
			appextraction.ReportStage(sink, "dispatchingDiscovery")
			time.Sleep(time.Second)
			appextraction.ReportStage(sink, "collectingDiscovery")
			time.Sleep(time.Second)
			batch := core.Batch{BatchIndex: 1, BatchCount: 2, EpisodeIndexes: []string{"1"}}
			sink(appextraction.BatchProgress{Phase: "parallelReady", Batch: batch})
			sink(appextraction.BatchProgress{Phase: "parallelStart", Batch: batch, WorkerIndex: 1})
			time.Sleep(time.Second)
			sink(appextraction.BatchProgress{Phase: "parallelPrepare", Batch: batch, WorkerIndex: 2})
			time.Sleep(2 * time.Second)
			sink(appextraction.BatchProgress{Phase: "parallelCheckpoint", Batch: batch, WorkerIndex: 1})
			time.Sleep(time.Second)
			appextraction.ReportStage(sink, "collectingBatches")
			time.Sleep(time.Second)
			appextraction.ReportStage(sink, "resolvingIdentities")
			time.Sleep(2 * time.Second)
			appextraction.ReportStage(sink, "savingCharacters")
			time.Sleep(500 * time.Millisecond)
			return nil
		})
		processor := NewProcessor(Dependencies{Workflow: w, JobStore: store})
		if !processor.Process(t.Context(), "novel", core.Job{Status: core.JobStatusQueued, RequestedUpToEpisodeIndex: "2"}) {
			t.Fatal("expected successful processing")
		}
		last := store.jobs[len(store.jobs)-1]
		if last.TargetEpisodeNumber != 2 || last.LoadedEpisodeCount == nil || *last.LoadedEpisodeCount != 1 {
			t.Fatalf("completed job lost input progress: %+v", last)
		}
		want := map[string]int64{"targetWait": 2000, "loadingEpisodes": 3000, "planningBatches": 1000, "discovery": 2000, "extraction": 5000, "integration": 2000, "finalizing": 500}
		if !maps.Equal(last.StageDurationsMs, want) {
			t.Fatalf("durations = %v, want %v", last.StageDurationsMs, want)
		}
	})
}

func TestProcessorKeepsMeasuredTimeAcrossPauseAndResume(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stateDir := t.TempDir()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		job := core.Job{JobID: "job-timed", Status: core.JobStatusQueued, RequestedUpToEpisodeIndex: "2", CreatedAt: "2026-01-01T00:00:00Z"}
		if err := core.SaveJob(stateDir, "novel", job); err != nil {
			t.Fatal(err)
		}
		w := timingWorkflow(func(sink func(appextraction.BatchProgress)) error {
			appextraction.ReportStage(sink, "loadingEpisodes")
			time.Sleep(3 * time.Second)
			if _, err := core.ControlJob(stateDir, "novel", job.JobID, "pause"); err != nil {
				t.Fatal(err)
			}
			cancel()
			return ctx.Err()
		})
		if NewProcessor(Dependencies{Workflow: w, StateDir: stateDir}).Process(ctx, "novel", job) {
			t.Fatal("paused processing should not complete")
		}
		if err := core.FinalizePausingJob(stateDir, "novel", job.JobID); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Minute)
		resumed, err := core.ControlJob(stateDir, "novel", job.JobID, "resume")
		if err != nil || resumed.StageDurationsMs["loadingEpisodes"] != 3000 {
			t.Fatalf("resume should preserve time until pause: %+v, %v", resumed, err)
		}
		w = timingWorkflow(func(sink func(appextraction.BatchProgress)) error {
			appextraction.ReportStage(sink, "loadingEpisodes")
			time.Sleep(time.Second)
			return nil
		})
		if !NewProcessor(Dependencies{Workflow: w, StateDir: stateDir}).Process(t.Context(), "novel", resumed) {
			t.Fatal("resumed processing should complete")
		}
		jobs, _, err := core.LoadJobs(stateDir, "novel")
		if err != nil || len(jobs) != 1 || jobs[0].Status != core.JobStatusCompleted || !maps.Equal(jobs[0].StageDurationsMs, map[string]int64{"loadingEpisodes": 4000}) {
			t.Fatalf("paused time must not enter the persisted breakdown: %+v, %v", jobs, err)
		}
	})
}

func TestProcessorMarksCompletedJob(t *testing.T) {
	store := &fakeJobStore{}
	processor := NewProcessor(Dependencies{Workflow: fakeWorkflow{}, JobStore: store})
	if !processor.Process(t.Context(), "novel", core.Job{Status: "queued", RequestedUpToEpisodeIndex: "2"}) {
		t.Fatal("processor should report success")
	}
	last := store.jobs[len(store.jobs)-1]
	if last.Status != "completed" || last.Progress == nil || *last.Progress != 100 || last.ProgressStage == nil || *last.ProgressStage != "completed" {
		t.Fatalf("job should be completed with progress: %+v", last)
	}
	if last.CompletedBatchCount == nil || last.BatchCount == nil || *last.CompletedBatchCount != *last.BatchCount {
		t.Fatalf("completed job should record all completed batches: %+v", last)
	}
}

func TestProcessorMarksFailedJob(t *testing.T) {
	store := &fakeJobStore{}
	processor := NewProcessor(Dependencies{Workflow: fakeWorkflow{err: errors.New("generation failed")}, JobStore: store})
	if !processor.Process(t.Context(), "novel", core.Job{Status: "queued", RequestedUpToEpisodeIndex: "2"}) {
		t.Fatal("processor should save failed job state")
	}
	last := store.jobs[len(store.jobs)-1]
	if last.Status != "failed" || last.ErrorMessage == nil || *last.ErrorMessage != "generation failed" {
		t.Fatalf("job should be failed with error message: %+v", last)
	}
}

func TestProcessorKeepsGeneratedCountsWhileNextBatchRuns(t *testing.T) {
	jobStore := &fakeJobStore{}
	processor := NewProcessor(Dependencies{Workflow: multiBatchWorkflow{}, JobStore: jobStore})
	if !processor.Process(t.Context(), "novel", core.Job{Status: "queued", RequestedUpToEpisodeIndex: "2"}) {
		t.Fatal("processor should report success")
	}
	for _, job := range jobStore.jobs {
		if job.ProgressStage != nil && *job.ProgressStage == "batch" && job.CurrentBatchIndex != nil && *job.CurrentBatchIndex == 2 {
			if job.GeneratedCharacterCount == nil || *job.GeneratedCharacterCount != 3 || job.GeneratedTermCount == nil || *job.GeneratedTermCount != 2 {
				t.Fatalf("next batch start should retain completed counts: %+v", job)
			}
			return
		}
	}
	t.Fatalf("second batch progress was not saved: %+v", jobStore.jobs)
}

func TestProcessorTracksActiveParallelWorkers(t *testing.T) {
	jobStore := &fakeJobStore{}
	processor := NewProcessor(Dependencies{Workflow: parallelWorkerWorkflow{}, JobStore: jobStore})
	if !processor.Process(t.Context(), "novel", core.Job{Status: "queued", RequestedUpToEpisodeIndex: "3"}) {
		t.Fatal("processor should report success")
	}
	foundTwoWorkers := false
	foundRemainingWorker := false
	for _, job := range jobStore.jobs {
		if len(job.ActiveWorkers) == 2 {
			foundTwoWorkers = job.ActiveWorkers[0].WorkerIndex == 1 && job.ActiveWorkers[1].WorkerIndex == 2 && job.ActiveWorkers[1].EndEpisodeIndex == "3"
		}
		if len(job.ActiveWorkers) == 1 && job.ActiveWorkers[0].WorkerIndex == 2 {
			foundRemainingWorker = job.ProgressStage != nil && *job.ProgressStage == "batch"
		}
	}
	if !foundTwoWorkers || !foundRemainingWorker {
		t.Fatalf("active worker snapshots were not preserved correctly: %+v", jobStore.jobs)
	}
	last := jobStore.jobs[len(jobStore.jobs)-1]
	if len(last.ActiveWorkers) != 0 {
		t.Fatalf("completed job should clear active workers: %+v", last.ActiveWorkers)
	}
}

func TestProcessorPersistsUpdatesWithinStageAndClearsOnTransition(t *testing.T) {
	jobStore := &fakeJobStore{}
	processor := NewProcessor(Dependencies{Workflow: stageCounterWorkflow{}, JobStore: jobStore})
	if !processor.Process(t.Context(), "novel", core.Job{Status: "queued", RequestedUpToEpisodeIndex: "2000"}) {
		t.Fatal("processor should report success")
	}
	var completed []int
	for _, job := range jobStore.jobs {
		stage := ValueOrDefaultString(job.ProgressStage, "")
		if job.StageProgress != nil {
			if stage != "loadingEpisodes" || job.StageProgress.Total != 2000 || job.BatchCount != nil || ValueOrDefaultInt(job.Progress, 0) != 0 {
				t.Fatalf("stage count leaked or changed extraction progress: %+v", job)
			}
			completed = append(completed, job.StageProgress.Completed)
		}
	}
	if len(completed) != 2 || completed[0] != 0 || completed[1] != 840 {
		t.Fatalf("same-stage updates not saved: %v", completed)
	}
}

func TestProcessorPersistsDiscoveryProgress(t *testing.T) {
	jobStore := &fakeJobStore{}
	processor := NewProcessor(Dependencies{Workflow: discoveryWorkflow{}, JobStore: jobStore})
	if !processor.Process(t.Context(), "novel", core.Job{Status: "queued", RequestedUpToEpisodeIndex: "1"}) {
		t.Fatal("processor should report success")
	}
	foundDiscoveryWorker := false
	foundCompletedDiscoveryBatch := false
	for _, job := range jobStore.jobs {
		if job.ProgressStage != nil && *job.ProgressStage == "discovery" && len(job.ActiveWorkers) == 1 {
			foundDiscoveryWorker = true
		}
		if job.StageProgress != nil && job.StageProgress.Completed == 1 && job.CompletedBatchCount == nil {
			foundCompletedDiscoveryBatch = true
		}
	}
	if !foundDiscoveryWorker || !foundCompletedDiscoveryBatch {
		t.Fatalf("discovery progress should expose its active worker and separate count: %+v", jobStore.jobs)
	}
}

func TestProcessorUpdatesJobMetadataToResolvedExecutionProfile(t *testing.T) {
	workflow := &captureWorkflow{}
	jobStore := &fakeJobStore{}
	config := &store.ResolvedAIGenerationConfig{ProfileID: "profile-b", ProfileLabel: "Profile B", ModelID: "model-b"}
	processor := NewProcessor(Dependencies{
		Workflow: workflow,
		JobStore: jobStore,
		Settings: fakeExecutionSettings{
			response: ai.SettingsResponse{EffectiveGenerationMode: "openrouter"},
			config:   config,
		},
	})
	profileA := "profile-a"
	modelA := "model-a"
	if !processor.Process(t.Context(), "novel", core.Job{Status: "queued", RequestedUpToEpisodeIndex: "2", ProfileID: &profileA, ModelID: &modelA}) {
		t.Fatal("processor should complete with the resolved execution profile")
	}
	last := jobStore.jobs[len(jobStore.jobs)-1]
	if last.ProfileID == nil || *last.ProfileID != "profile-b" || last.ModelID == nil || *last.ModelID != "model-b" || last.GenerationMode != "openrouter" {
		t.Fatalf("job metadata must reflect the executed profile: %+v", last)
	}
	if workflow.resolvedOverride != config {
		t.Fatalf("workflow should execute the exact resolved config: %+v", workflow.resolvedOverride)
	}
}

func TestProcessorUpdatesJobMetadataToHeuristicExecution(t *testing.T) {
	workflow := &captureWorkflow{}
	jobStore := &fakeJobStore{}
	processor := NewProcessor(Dependencies{
		Workflow: workflow,
		JobStore: jobStore,
		Settings: fakeExecutionSettings{response: ai.SettingsResponse{EffectiveGenerationMode: "heuristic"}},
	})
	profileID := "stale-profile"
	profileLabel := "Stale Profile"
	modelID := "stale-model"
	job := core.Job{
		Status:                    "queued",
		RequestedUpToEpisodeIndex: "2",
		GenerationMode:            "openrouter",
		ProfileID:                 &profileID,
		ProfileLabel:              &profileLabel,
		ModelID:                   &modelID,
	}
	if !processor.Process(t.Context(), "novel", job) {
		t.Fatal("processor should complete with heuristic execution settings")
	}
	last := jobStore.jobs[len(jobStore.jobs)-1]
	if last.GenerationMode != "heuristic" || last.ProfileID != nil || last.ProfileLabel != nil || last.ModelID != nil {
		t.Fatalf("heuristic metadata should clear stale OpenRouter fields: %+v", last)
	}
	if workflow.resolvedOverride != nil {
		t.Fatalf("heuristic execution should not pin an OpenRouter config: %+v", workflow.resolvedOverride)
	}
}

func TestProcessorMarksJobFailedWhenExecutionSettingsCannotBeResolved(t *testing.T) {
	jobStore := &fakeJobStore{}
	processor := NewProcessor(Dependencies{
		Workflow: &captureWorkflow{},
		JobStore: jobStore,
		Settings: fakeExecutionSettings{err: errors.New("settings unavailable")},
	})
	if !processor.Process(t.Context(), "novel", core.Job{Status: "queued", RequestedUpToEpisodeIndex: "2"}) {
		t.Fatal("processor should persist the settings resolution failure")
	}
	last := jobStore.jobs[len(jobStore.jobs)-1]
	if last.Status != "failed" || last.ErrorMessage == nil || *last.ErrorMessage != "settings unavailable" || last.StartedAt == nil || last.FinishedAt == nil {
		t.Fatalf("settings resolution failure should be recorded on the job: %+v", last)
	}
}

func TestProcessorRejectsMissingOpenRouterExecutionProfile(t *testing.T) {
	jobStore := &fakeJobStore{}
	processor := NewProcessor(Dependencies{
		Workflow: &captureWorkflow{},
		JobStore: jobStore,
		Settings: fakeExecutionSettings{response: ai.SettingsResponse{EffectiveGenerationMode: "openrouter"}},
	})
	if !processor.Process(t.Context(), "novel", core.Job{Status: "queued", RequestedUpToEpisodeIndex: "2"}) {
		t.Fatal("processor should persist the missing profile failure")
	}
	last := jobStore.jobs[len(jobStore.jobs)-1]
	if last.Status != "failed" || last.ErrorMessage == nil || *last.ErrorMessage != "AI生成プロファイルが見つかりません。" {
		t.Fatalf("missing OpenRouter profile should fail before generation: %+v", last)
	}
}

func TestProcessorStopsWhenContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	store := &fakeJobStore{}
	processor := NewProcessor(Dependencies{Workflow: fakeWorkflow{}, JobStore: store})
	if processor.Process(ctx, "novel", core.Job{Status: "queued"}) {
		t.Fatal("canceled context should stop processing")
	}
	if len(store.jobs) != 0 {
		t.Fatalf("canceled context should not save jobs: %+v", store.jobs)
	}
}

func TestProcessorDoesNotOverwritePauseWhileStarting(t *testing.T) {
	stateDir := t.TempDir()
	job := core.Job{JobID: "job-race", Status: core.JobStatusQueued, RequestedUpToEpisodeIndex: "2", CreatedAt: "2026-01-01T00:00:00Z"}
	if err := core.SaveJob(stateDir, "novel", job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}
	store := &blockingFilesystemJobStore{stateDir: stateDir, entered: make(chan struct{}, 1), release: make(chan struct{})}
	processor := NewProcessor(Dependencies{Workflow: fakeWorkflow{}, JobStore: store})
	done := make(chan bool, 1)
	go func() {
		done <- processor.Process(t.Context(), "novel", job)
	}()

	<-store.entered
	if _, err := core.ControlJob(stateDir, "novel", job.JobID, "pause"); err != nil {
		t.Fatalf("ControlJob pause: %v", err)
	}
	close(store.release)
	if <-done {
		t.Fatal("processor should stop when the queued job was paused before its running transition")
	}

	jobs, _, err := core.LoadJobs(stateDir, "novel")
	if err != nil || len(jobs) != 1 || jobs[0].Status != core.JobStatusPaused {
		t.Fatalf("paused state must win over the stale processor save: jobs=%+v err=%v", jobs, err)
	}
}

func TestProcessorAcceptsNilContext(t *testing.T) {
	store := &fakeJobStore{}
	processor := NewProcessor(Dependencies{Workflow: fakeWorkflow{}, JobStore: store})
	if !processor.Process(nil, "novel", core.Job{Status: "queued", RequestedUpToEpisodeIndex: "2"}) {
		t.Fatal("nil context should fall back to background context")
	}
	if len(store.jobs) == 0 {
		t.Fatal("nil context should not prevent processing")
	}
}

func TestProgressHelpers(t *testing.T) {
	job := core.Job{}
	currentBatchIndex := 1
	batchCount := 2
	generatedCharacterCount := 3
	SetExtractionJobProgress(&job, 120, "batchComplete", &currentBatchIndex, &batchCount, &generatedCharacterCount, nil)
	SetExtractionJobCompletedBatchCount(&job, 3)
	if job.Progress == nil || *job.Progress != 100 || job.ProgressStage == nil || *job.ProgressStage != "batchComplete" {
		t.Fatalf("progress should be clamped and staged: %+v", job)
	}
	if job.CompletedBatchCount == nil || *job.CompletedBatchCount != 2 {
		t.Fatalf("completed batch count should be clamped to batch count: %+v", job)
	}
	SetExtractionJobProgress(&job, 50, "batchComplete", &currentBatchIndex, &batchCount, &generatedCharacterCount, nil)
	if job.Progress == nil || *job.Progress != 100 {
		t.Fatalf("progress should not move backwards: %+v", job)
	}
	if ExtractionJobBatchProgressPercent(0, 0) != 70 || ExtractionJobBatchProgressPercent(2, 4) != 62 {
		t.Fatal("batch progress percent returned an unexpected value")
	}
	if ExtractionJobDiscoveryProgressPercent(0, 4) != 5 || ExtractionJobDiscoveryProgressPercent(4, 4) != 30 {
		t.Fatal("discovery progress percent returned an unexpected value")
	}
	workerProgress := appextraction.BatchProgress{
		WorkerIndex: 2,
		Batch: core.Batch{
			BatchIndex:     3,
			EpisodeIndexes: []string{"10", "11"},
		},
	}
	SetExtractionJobActiveWorker(&job, workerProgress, "extraction")
	if len(job.ActiveWorkers) != 1 || job.ActiveWorkers[0].WorkerIndex != 2 || job.ActiveWorkers[0].StartEpisodeIndex != "10" || job.ActiveWorkers[0].EndEpisodeIndex != "11" {
		t.Fatalf("active worker should expose its episode range: %+v", job.ActiveWorkers)
	}
	RemoveExtractionJobActiveWorker(&job, 2)
	if len(job.ActiveWorkers) != 0 {
		t.Fatalf("completed worker should be removed: %+v", job.ActiveWorkers)
	}
	stage := "batch"
	if ValueOrDefaultString(nil, "fallback") != "fallback" || ValueOrDefaultString(&stage, "fallback") != "batch" {
		t.Fatal("string fallback helper returned an unexpected value")
	}
}
