package checkpointstore

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"narou-viewer/apps/viewer-api-go/internal/state/schemaguard"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

func syntheticParallelBatch(index int) ParallelBatchResult {
	episode := strconv.Itoa(index)
	return ParallelBatchResult{
		Stage: "parallel_entities", BatchIndex: index, BatchFingerprint: "batch-" + episode,
		EpisodeIndexes: []string{episode}, CompletedAt: "2026-06-26T00:00:00Z",
		Delta: ParallelCheckpointDelta{Terms: []terms.GeneratedTerm{{
			Term: "星庭の灯り", DescriptionHistory: []terms.HistoryVersion{{
				EpisodeIndex: episode, Text: strings.Repeat("星庭の回廊の目印として使われる。", 8),
			}},
		}}},
	}
}

func TestParallelBatchCheckpointsCoexistWithLegacyAndAreDeleted(t *testing.T) {
	store := NewFileStore(t.TempDir())
	const novel, frontier, fingerprint, strategy = "synthetic", "3", "generation", "parallel_identity"
	legacy := Checkpoint{GenerationFingerprint: fingerprint, ParallelStrategy: strategy, ParallelBatchResults: []ParallelBatchResult{syntheticParallelBatch(1)}}
	if err := store.Save(novel, frontier, legacy); err != nil {
		t.Fatal(err)
	}
	legacyRaw, err := os.ReadFile(store.Path(novel, frontier))
	if err != nil {
		t.Fatal(err)
	}
	for _, index := range []int{3, 2} {
		if err := store.SaveParallelBatch(novel, frontier, fingerprint, strategy, syntheticParallelBatch(index)); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := store.Load(novel, frontier)
	if err != nil || len(loaded.ParallelBatchResults) != 3 {
		t.Fatalf("loaded=%+v err=%v", loaded, err)
	}
	for i, result := range loaded.ParallelBatchResults {
		if result.BatchIndex != i+1 {
			t.Fatalf("batch %d = %+v", i+1, result)
		}
	}
	if data, err := os.ReadFile(store.Path(novel, frontier)); err != nil || string(data) != string(legacyRaw) {
		t.Fatalf("legacy checkpoint changed: err=%v", err)
	}
	if err := store.Delete(novel, frontier); err != nil || store.Exists(novel, frontier) {
		t.Fatalf("checkpoint was not deleted: %v", err)
	}
	if _, err := store.Load(novel, frontier); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("load after delete=%v", err)
	}
}

func TestParallelBatchCheckpointRejectsMixedFingerprintsAndQuarantines(t *testing.T) {
	store := NewFileStore(t.TempDir())
	const novel, frontier, strategy = "synthetic", "2", "parallel_identity"
	for _, batch := range []int{2, 1} {
		if err := store.SaveParallelBatch(novel, frontier, "generation-"+strconv.Itoa(batch), strategy, syntheticParallelBatch(batch)); err != nil {
			t.Fatal(err)
		}
	}
	if !store.Exists(novel, frontier) {
		t.Fatal("shards without a legacy checkpoint must be found")
	}
	_, err := store.Load(novel, frontier)
	if _, ok := schemaguard.AsGuardError(err); !ok {
		t.Fatalf("expected a schema guard error, got %v", err)
	}
	if err := store.Quarantine(novel, frontier, "incompatible shards", err); !IsIncompatible(err) || store.Exists(novel, frontier) {
		t.Fatalf("quarantine failed: %v", err)
	}
}

func BenchmarkParallelCheckpointWrite(b *testing.B) {
	for _, size := range []int{100, 400} {
		for _, perBatch := range []bool{false, true} {
			b.Run(fmt.Sprintf("batches_%d/per_batch_%t", size, perBatch), func(b *testing.B) {
				const novel, frontier, fingerprint, strategy = "synthetic", "5000", "generation", "parallel_identity"
				batches := make([]ParallelBatchResult, size)
				for i := range batches {
					batches[i] = syntheticParallelBatch(i + 1)
				}
				var written int64
				for b.Loop() {
					store := NewFileStore(b.TempDir())
					checkpoint := Checkpoint{GenerationFingerprint: fingerprint, ParallelStrategy: strategy}
					for _, result := range batches {
						path := store.Path(novel, frontier)
						var err error
						if perBatch {
							err = store.SaveParallelBatch(novel, frontier, fingerprint, strategy, result)
							path = parallelBatchPath(path, result.BatchIndex)
						} else {
							checkpoint.ParallelBatchResults = append(checkpoint.ParallelBatchResults, result)
							err = store.Save(novel, frontier, checkpoint)
						}
						if err != nil {
							b.Fatal(err)
						}
						info, err := os.Stat(path)
						if err != nil {
							b.Fatal(err)
						}
						written += info.Size()
					}
				}
				b.ReportMetric(float64(written)/float64(b.N), "written-B/op")
			})
		}
	}
}
