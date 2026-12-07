package extractionruntime

import (
	"context"
	"fmt"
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
		{"one batch", batches[:1], nil, 0, 1},
		{"two batches", batches[:2], nil, 0, 2},
		{"short", batches[:40], nil, 0, 3},
		{"long", batches[:1650], nil, 0, 17},
		{"capped", batches, nil, 0, 20},
		{"resumed", batches, []int{1998, 1999}, 0, 2},
		{"split episode", append(append([]core.Batch{}, batches[:300]...), batches[2000]), nil, 0, 3},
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

func TestExtractionMemoryConcurrency(t *testing.T) {
	low := fmt.Sprintf("MemAvailable: %d kB\n", hostMemoryReserveKiB-1)
	enough := fmt.Sprintf("MemFree: 0 kB\nMemAvailable: %d kB\n", hostMemoryReserveKiB)
	for _, tc := range []struct {
		name      string
		info      string
		automatic bool
		want      int
	}{
		{"auto with low memory", low, true, 3},
		{"manual with low memory", low, false, 3},
		{"auto with enough memory", enough, true, 20},
		{"manual with enough memory", enough, false, 20},
		{"auto with no measurement", "", true, 3},
		{"manual with no measurement", "", false, 20},
		{"manual with invalid measurement", "MemAvailable: unknown kB", false, 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := extractionMemoryConcurrency(tc.automatic, tc.info); got != tc.want {
				t.Fatalf("admission limit = %d, want %d", got, tc.want)
			}
		})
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
