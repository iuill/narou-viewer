package extractionruntime

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	core "narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

const (
	episodesPerParallelWorker = 100
	viewerRSSBudget           = 1_400_000_000
	hostMemoryReserve         = 600 << 20
	cgroupMemoryReserve       = 64 << 20
	estimatedRequestHeadroom  = 16 << 20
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
		target = (len(episodes) + episodesPerParallelWorker - 1) / episodesPerParallelWorker
	}
	return max(1, min(target, count, maxParallelIdentityLLMConcurrency))
}

// Recheck before admitting another batch. This is a headroom estimate, not
// an RSS limit. Keep one worker eligible so existing jobs can make progress.
func extractionMemoryConcurrency() int {
	limit := maxParallelIdentityLLMConcurrency
	systemMemoryKnown := false
	if available, ok := readProcMemory("/proc/meminfo", "MemAvailable:"); ok {
		limit = min(limit, workersWithinHeadroom(available-hostMemoryReserve))
		systemMemoryKnown = true
	}
	if remaining, ok := cgroupMemoryHeadroom(); ok {
		limit = min(limit, workersWithinHeadroom(remaining-cgroupMemoryReserve))
		systemMemoryKnown = true
	}
	rss, ok := readProcMemory("/proc/self/status", "VmRSS:")
	if ok {
		limit = min(limit, workersWithinHeadroom(viewerRSSBudget-rss))
	}
	if !ok || !systemMemoryKnown {
		limit = min(limit, defaultParallelIdentityLLMConcurrency)
	}
	return limit
}

func workersWithinHeadroom(bytes int64) int {
	return int(max(1, min(maxParallelIdentityLLMConcurrency, bytes/estimatedRequestHeadroom)))
}

func readProcMemory(path, key string) (int64, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 3 && fields[0] == key && fields[2] == "kB" {
			value, err := strconv.ParseInt(fields[1], 10, 64)
			return value * 1024, err == nil && value >= 0
		}
	}
	return 0, false
}

func cgroupMemoryHeadroom() (int64, bool) {
	const root = "/sys/fs/cgroup"
	membership, _ := os.ReadFile("/proc/self/cgroup")
	dir := root
	for line := range strings.SplitSeq(string(membership), "\n") {
		if path, ok := strings.CutPrefix(line, "0::/"); ok {
			dir = filepath.Join(root, filepath.Clean("/"+path))
			break
		}
	}
	var headroom int64
	found := false
	for {
		limit, limitOK := readMemoryCounter(filepath.Join(dir, "memory.max"))
		used, usedOK := readMemoryCounter(filepath.Join(dir, "memory.current"))
		if limitOK && usedOK && (!found || limit-used < headroom) {
			headroom, found = limit-used, true
		}
		if dir == root {
			return headroom, found
		}
		dir = filepath.Dir(dir)
	}
}

func readMemoryCounter(path string) (int64, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	value, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	return value, err == nil && value >= 0
}
