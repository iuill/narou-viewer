package extractionruntime

import (
	"os"
	"strconv"
	"strings"

	core "narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

const (
	episodesPerParallelWorker = 100
	hostMemoryReserveKiB      = 600 * 1024
)

// pending, when non-nil, excludes batches already in the checkpoint.
func parallelIdentityLLMConcurrency(config *store.ResolvedAIGenerationConfig, batches []core.Batch, pending []int) int {
	count := len(batches)
	if pending != nil {
		count = len(pending)
	}
	target := 0
	if config != nil {
		target = config.ExtractionParallelConcurrency
	}
	if target <= 0 {
		episodes := make(map[string]struct{})
		for i := 0; i < count; i++ {
			index := i
			if pending != nil {
				index = pending[i]
			}
			for _, episode := range batches[index].EpisodeIndexes {
				episodes[episode] = struct{}{}
			}
		}
		target = max(defaultParallelIdentityLLMConcurrency, (len(episodes)+episodesPerParallelWorker-1)/episodesPerParallelWorker)
	}
	return max(1, min(target, count, maxParallelIdentityLLMConcurrency))
}

// Check host memory before admitting another batch. Falling back to the
// original parallelism avoids a per-request memory estimate.
func extractionMemoryAdmissionLimit(config *store.ResolvedAIGenerationConfig) func() int {
	automatic := config == nil || config.ExtractionParallelConcurrency <= 0
	return func() int {
		memInfo, _ := os.ReadFile("/proc/meminfo")
		return extractionMemoryConcurrency(automatic, string(memInfo))
	}
}

func extractionMemoryConcurrency(automatic bool, memInfo string) int {
	for line := range strings.SplitSeq(memInfo, "\n") {
		if rest, found := strings.CutPrefix(line, "MemAvailable:"); found {
			fields := strings.Fields(rest)
			if len(fields) == 2 && fields[1] == "kB" {
				if available, err := strconv.ParseUint(fields[0], 10, 64); err == nil {
					if available < hostMemoryReserveKiB {
						return defaultParallelIdentityLLMConcurrency
					}
					return maxParallelIdentityLLMConcurrency
				}
			}
			break
		}
	}
	if automatic {
		return defaultParallelIdentityLLMConcurrency
	}
	return maxParallelIdentityLLMConcurrency
}
