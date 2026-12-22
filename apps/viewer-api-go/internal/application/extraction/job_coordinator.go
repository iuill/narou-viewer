package extraction

import (
	"context"
	"log"
	"slices"
	"sync"

	extractdomain "narou-viewer/apps/viewer-api-go/internal/extraction"
)

type JobProcessor func(ctx context.Context, novelID string, job extractdomain.Job) bool

type JobCoordinator struct {
	stateDir string
	process  JobProcessor

	mu       sync.Mutex
	activeMu sync.Mutex
	active   *activeJob
	blocked  map[string]bool // protected by activeMu, keyed by canonical job ID
}

type activeJob struct {
	novelID, jobID string
	cancel         context.CancelFunc
	done           chan struct{}
}

func NewJobCoordinator(stateDir string, process JobProcessor) *JobCoordinator {
	return &JobCoordinator{
		stateDir: stateDir,
		process:  process,
		blocked:  make(map[string]bool),
	}
}

func (c *JobCoordinator) Recover() {
	if c == nil {
		return
	}
	if _, err := extractdomain.RecoverRunningJobs(c.stateDir); err != nil {
		log.Printf("viewer-api-go: failed to recover character jobs: %v", err)
	}
}

func (c *JobCoordinator) Kick(ctx context.Context) {
	if c == nil || c.process == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	go c.processJobs(ctx)
}

func (c *JobCoordinator) Cancel(jobID string) {
	if c == nil {
		return
	}
	c.activeMu.Lock()
	defer c.activeMu.Unlock()
	if c.active != nil && c.active.jobID == jobID {
		c.active.cancel()
	}
}

// Resume is called only after an explicit resume has been persisted.
func (c *JobCoordinator) Resume(ctx context.Context, jobID string) {
	c.activeMu.Lock()
	delete(c.blocked, jobID)
	c.activeMu.Unlock()
	c.Kick(ctx)
}

// StopForRemoval runs while enqueue and resume are excluded. A worker
// registering after cancellation rechecks persisted status before processing.
func (c *JobCoordinator) StopForRemoval(ctx context.Context, novelIDs []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// Serialize persistence and registration so a stale selection cannot slip
	// through between the failed write and the in-memory block.
	c.activeMu.Lock()
	unsaved, err := extractdomain.CancelJobsForRemoval(c.stateDir, novelIDs)
	for _, id := range unsaved {
		c.blocked[id] = true
	}
	active := c.active
	if err != nil && active != nil && slices.Contains(novelIDs, active.novelID) {
		c.blocked[active.jobID] = true
	}
	c.activeMu.Unlock()
	if active != nil && slices.Contains(novelIDs, active.novelID) {
		active.cancel()
		select {
		case <-active.done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if err != nil {
		return err
	}
	return ctx.Err()
}

func (c *JobCoordinator) processJobs(ctx context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()

	for {
		if ctx.Err() != nil {
			return
		}
		records, err := extractdomain.LoadJobsForExecution(c.stateDir)
		if err != nil {
			return
		}
		var next *extractdomain.JobWithNovel
		c.activeMu.Lock()
		for i := range records {
			if c.blocked[records[i].Job.JobID] {
				continue
			}
			if records[i].Job.Status == extractdomain.JobStatusQueued || records[i].Job.Status == extractdomain.JobStatusRunning {
				record := records[i]
				next = &record
			}
		}
		c.activeMu.Unlock()
		if next == nil {
			return
		}
		processed, err := c.processOne(ctx, *next)
		if err != nil {
			return
		}
		if !processed && ctx.Err() != nil {
			return
		}
	}
}

func (c *JobCoordinator) processOne(ctx context.Context, next extractdomain.JobWithNovel) (bool, error) {
	jobCtx, cancel := context.WithCancel(ctx)
	active := &activeJob{novelID: next.NovelID, jobID: next.Job.JobID, cancel: cancel, done: make(chan struct{})}
	c.activeMu.Lock()
	if c.blocked[active.jobID] {
		c.activeMu.Unlock()
		cancel()
		return false, nil
	}
	c.active = active
	c.activeMu.Unlock()
	defer func() {
		cancel()
		c.activeMu.Lock()
		c.active = nil
		close(active.done)
		c.activeMu.Unlock()
	}()

	jobs, _, err := extractdomain.LoadJobs(c.stateDir, next.NovelID)
	if err != nil || !jobStillExecutable(jobs, next.Job.JobID) {
		return false, err
	}
	processed := c.process(jobCtx, next.NovelID, next.Job)
	return processed, extractdomain.FinalizePausingJob(c.stateDir, next.NovelID, next.Job.JobID)
}

func jobStillExecutable(jobs []extractdomain.Job, jobID string) bool {
	for _, job := range jobs {
		if job.JobID == jobID {
			return job.Status == extractdomain.JobStatusQueued || job.Status == extractdomain.JobStatusRunning
		}
	}
	return false
}
