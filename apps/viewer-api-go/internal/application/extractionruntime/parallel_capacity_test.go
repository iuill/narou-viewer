package extractionruntime

import (
	"context"
	"strconv"
	"sync/atomic"
	"testing"
	"testing/synctest"

	core "narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

func TestParallelIdentityLLMConcurrencyUsesUnfinishedDistinctEpisodes(t *testing.T) {
	batches := make([]core.Batch, 2000)
	for i := range batches {
		batches[i].EpisodeIndexes = []string{strconv.Itoa(i + 1)}
	}
	batches = append(batches, core.Batch{EpisodeIndexes: []string{"1", "2"}})
	for _, tc := range []struct {
		name    string
		batches []core.Batch
		pending []int
		manual  int
		want    int
	}{
		{"short", batches[:2], nil, 0, 1},
		{"long", batches[:1650], nil, 0, 17},
		{"capped", batches, nil, 0, 20},
		{"resumed", batches, []int{1998, 1999}, 0, 1},
		{"split episode", append(append([]core.Batch{}, batches[:100]...), batches[2000]), nil, 0, 1},
		{"manual", batches, nil, 4, 4},
		{"manual limited to pending batches", batches, []int{1998, 1999}, 20, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := &store.ResolvedAIGenerationConfig{ExtractionParallelConcurrency: tc.manual}
			if got := parallelIdentityLLMConcurrency(config, tc.batches, tc.pending); got != tc.want {
				t.Fatalf("worker target = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestWorkersWithinHeadroom(t *testing.T) {
	for _, tc := range []struct {
		bytes int64
		want  int
	}{
		{-1, 1},
		{estimatedRequestHeadroom - 1, 1},
		{4*estimatedRequestHeadroom + 1, 4},
		{100 * estimatedRequestHeadroom, 20},
	} {
		if got := workersWithinHeadroom(tc.bytes); got != tc.want {
			t.Fatalf("with %d bytes, got %d workers, want %d", tc.bytes, got, tc.want)
		}
	}
}

func TestParallelSchedulerReducesAndRestoresAdmissions(t *testing.T) {
	t.Setenv("EXTRACTION_LLM_START_INTERVAL_MS", "0")
	synctest.Test(t, func(t *testing.T) {
		var limit atomic.Int32
		limit.Store(2)
		started, finish := make(chan int, 5), make(chan struct{})
		done := make(chan error, 1)
		go func() {
			done <- runParallelIdentityLLMJobs(t.Context(), 5, 3, func() int { return int(limit.Load()) }, func(_ context.Context, index int) error {
				started <- index
				<-finish
				return nil
			})
		}()
		synctest.Wait()
		if len(started) != 2 {
			t.Errorf("initial admissions = %d, want 2", len(started))
		}
		limit.Store(1)
		finish <- struct{}{}
		synctest.Wait()
		if len(started) != 2 {
			t.Errorf("must not admit new work during low headroom, started = %d", len(started))
		}
		limit.Store(3)
		finish <- struct{}{}
		synctest.Wait()
		if len(started) != 5 {
			t.Errorf("admissions should recover, started = %d", len(started))
		}
		close(finish)
		if err := <-done; err != nil {
			t.Fatalf("scheduler error: %v", err)
		}
	})
}
