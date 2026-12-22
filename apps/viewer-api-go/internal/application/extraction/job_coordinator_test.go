package extraction

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	extractdomain "narou-viewer/apps/viewer-api-go/internal/extraction"
)

func TestJobCoordinatorDoesNotProcessMultipleActiveJobsForOneNovel(t *testing.T) {
	stateDir := t.TempDir()
	jobDir := filepath.Join(stateDir, "extraction_jobs")
	if err := os.MkdirAll(jobDir, 0o700); err != nil {
		t.Fatalf("mkdir jobs: %v", err)
	}
	for name, status := range map[string]string{"job-queued": "queued", "job-running": "running"} {
		raw := "schema_version: 2\nrevision: 1\njob_id: " + name + "\nnovel_id: novel-1\nrequested_up_to_episode_index: \"1\"\nstatus: " + status + "\ncreated_at: 2026-01-01T00:00:00Z\n"
		if err := os.WriteFile(filepath.Join(jobDir, name+".yaml"), []byte(raw), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	called := false
	coordinator := NewJobCoordinator(stateDir, func(ctx context.Context, novelID string, job extractdomain.Job) bool {
		called = true
		return true
	})
	coordinator.Recover()
	coordinator.processJobs(context.Background())

	if called {
		t.Fatal("processor must not run when a novel has multiple active canonical jobs")
	}
}

func TestJobCoordinatorNoopsWithoutProcessor(t *testing.T) {
	NewJobCoordinator(t.TempDir(), nil).Kick(nil)
	(*JobCoordinator)(nil).Recover()
	(*JobCoordinator)(nil).Kick(context.Background())
}

func TestJobCoordinatorDoesNotProcessCurrentJobWhenSameNovelHasFutureJob(t *testing.T) {
	stateDir := t.TempDir()
	if err := extractdomain.SaveJob(stateDir, "novel-mixed", extractdomain.Job{JobID: "current-job", RequestedUpToEpisodeIndex: "1", Status: "queued"}); err != nil {
		t.Fatalf("SaveJob current: %v", err)
	}
	future := []byte("schema_version: 99\njob_id: future-job\nnovel_id: novel-mixed\nstatus: running\n")
	if err := os.WriteFile(filepath.Join(stateDir, "extraction_jobs", "future-job.yaml"), future, 0o600); err != nil {
		t.Fatalf("write future job: %v", err)
	}
	called := false
	coordinator := NewJobCoordinator(stateDir, func(context.Context, string, extractdomain.Job) bool {
		called = true
		return true
	})
	coordinator.Recover()
	coordinator.processJobs(context.Background())
	if called {
		t.Fatal("processor must not be called for a novel with an incompatible canonical job")
	}
}

func TestJobCoordinatorKickProcessesWithBackgroundContext(t *testing.T) {
	stateDir := t.TempDir()
	job := extractdomain.Job{JobID: "job-1", RequestedUpToEpisodeIndex: "1", GenerationMode: "heuristic", Status: "queued", CreatedAt: "2026-01-01T00:00:00Z"}
	if err := extractdomain.SaveJob(stateDir, "novel-1", job); err != nil {
		t.Fatalf("SaveJob returned error: %v", err)
	}

	processed := make(chan string, 1)
	coordinator := NewJobCoordinator(stateDir, func(_ context.Context, novelID string, job extractdomain.Job) bool {
		processed <- novelID + ":" + job.JobID
		return false
	})
	coordinator.Kick(nil)

	select {
	case got := <-processed:
		if got != "novel-1:job-1" {
			t.Fatalf("unexpected processed job: %s", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Kick did not process queued job")
	}
}

func TestJobCoordinatorProcessJobsStopsWhenContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	called := false
	NewJobCoordinator(t.TempDir(), func(context.Context, string, extractdomain.Job) bool {
		called = true
		return false
	}).processJobs(ctx)
	if called {
		t.Fatal("processor should not be called for a canceled context")
	}
}

func TestJobStillExecutableRejectsStoppedStaleSelection(t *testing.T) {
	jobs := []extractdomain.Job{{JobID: "job-1", Status: extractdomain.JobStatusPaused}}
	if jobStillExecutable(jobs, "job-1") {
		t.Fatal("paused job selected before a control request must not start")
	}
	jobs[0].Status = extractdomain.JobStatusQueued
	if !jobStillExecutable(jobs, "job-1") {
		t.Fatal("queued job should remain executable")
	}
}

func TestJobCoordinatorPausesAfterRunningWorkerExits(t *testing.T) {
	stateDir := t.TempDir()
	job := extractdomain.Job{JobID: "job-pause", RequestedUpToEpisodeIndex: "1", Status: extractdomain.JobStatusRunning, CreatedAt: "2026-01-01T00:00:00Z"}
	if err := extractdomain.SaveJob(stateDir, "novel-1", job); err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	coordinator := NewJobCoordinator(stateDir, func(jobCtx context.Context, _ string, _ extractdomain.Job) bool {
		close(started)
		<-jobCtx.Done()
		return false
	})
	done := make(chan struct{})
	go func() { defer close(done); coordinator.processJobs(ctx) }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("worker did not start")
	}
	pausing, err := coordinator.ControlJob("novel-1", job.JobID, "pause")
	if err != nil || pausing.Status != extractdomain.JobStatusPausing {
		t.Fatalf("active worker pause = %+v, %v", pausing, err)
	}
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("worker did not stop")
	}
	jobs, _, err := extractdomain.LoadJobs(stateDir, "novel-1")
	if err != nil || len(jobs) != 1 || jobs[0].Status != extractdomain.JobStatusPaused {
		t.Fatalf("after worker exit = %+v, %v", jobs, err)
	}
}

func TestStopForRemovalLeavesOtherProcessorRunning(t *testing.T) {
	dir := t.TempDir()
	if err := extractdomain.SaveJob(dir, "other", extractdomain.Job{JobID: "job-other", Status: "queued", RequestedUpToEpisodeIndex: "1"}); err != nil {
		t.Fatal(err)
	}
	started := make(chan context.Context, 1)
	worker := NewJobCoordinator(dir, func(ctx context.Context, _ string, _ extractdomain.Job) bool {
		started <- ctx
		<-ctx.Done()
		return false
	})
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); worker.processJobs(ctx) }()
	select {
	case jobCtx := <-started:
		if err := worker.StopForRemoval(ctx, []string{"target"}); err != nil || jobCtx.Err() != nil {
			t.Errorf("unrelated job interrupted or blocked removal: %v, %v", err, jobCtx.Err())
		}
	case <-ctx.Done():
		t.Error("worker did not start")
	}
	cancel()
	<-done
}

func TestFailedRemovalDoesNotRedispatchSelectedJobs(t *testing.T) {
	dir := t.TempDir()
	// The canonical filename fits in 255 bytes, but an atomic temporary
	// filename with a random suffix cannot fit in the same directory.
	id := strings.Repeat("x", 250)
	jobDir := filepath.Join(dir, "extraction_jobs")
	if err := os.MkdirAll(jobDir, 0700); err != nil {
		t.Fatal(err)
	}
	raw := "schema_version: 2\nrevision: 1\njob_id: " + id + "\nnovel_id: target\nrequested_up_to_episode_index: \"1\"\nstatus: running\ncreated_at: 2026-01-01T00:00:00Z\n"
	if err := os.WriteFile(filepath.Join(jobDir, id+".yaml"), []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	started := make(chan struct{})
	calls := 0
	worker := NewJobCoordinator(dir, func(jobCtx context.Context, novelID string, job extractdomain.Job) bool {
		if novelID == "other" {
			if _, err := extractdomain.ControlJob(dir, novelID, job.JobID, "cancel"); err != nil {
				t.Error(err)
				cancel()
			}
			return true
		}
		calls++
		if calls > 1 {
			t.Error("retried after cancellation failed")
			cancel()
			return false
		}
		close(started)
		<-jobCtx.Done()
		return false
	})
	done := make(chan struct{})
	go func() { defer close(done); worker.processJobs(ctx) }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("job did not start")
	}
	if err := worker.StopForRemoval(ctx, []string{"target"}); err == nil {
		t.Error("expected persistence error")
	}
	<-done
	if err := extractdomain.SaveJob(dir, "other", extractdomain.Job{JobID: "other-job", Status: "queued", RequestedUpToEpisodeIndex: "1"}); err != nil {
		t.Fatal(err)
	}
	worker.processJobs(ctx)
	jobs, _, err := extractdomain.LoadJobs(dir, "other")
	if err != nil || len(jobs) != 1 || jobs[0].Status != "canceled" || calls != 1 || ctx.Err() != nil {
		t.Fatalf("other job, calls=%d: %+v %v", calls, jobs, err)
	}
	if ran, err := worker.processOne(ctx, extractdomain.JobWithNovel{NovelID: "target", Job: extractdomain.Job{JobID: id}}); ran || err != nil || calls != 1 {
		t.Fatalf("stale selection ran: %v %v", ran, err)
	}
}

func TestControlStoppedJobRequiresExplicitResume(t *testing.T) {
	dir := t.TempDir()
	job := extractdomain.Job{JobID: "blocked", Status: extractdomain.JobStatusRunning, RequestedUpToEpisodeIndex: "1"}
	if err := extractdomain.SaveJob(dir, "novel", job); err != nil {
		t.Fatal(err)
	}
	c := NewJobCoordinator(dir, nil)
	c.blocked[job.JobID] = true
	paused, err := c.ControlJob("novel", job.JobID, "pause")
	if err != nil || paused.Status != extractdomain.JobStatusPaused || !c.blocked[job.JobID] {
		t.Fatalf("pause = %+v, %v", paused, err)
	}
	resumed, err := c.ControlJob("novel", job.JobID, "resume")
	if err != nil || resumed.Status != extractdomain.JobStatusQueued || c.blocked[job.JobID] {
		t.Fatalf("resume = %+v, %v", resumed, err)
	}
}
