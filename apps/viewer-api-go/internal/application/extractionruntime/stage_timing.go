package extractionruntime

import "time"

// stageTiming attributes each interval to one operation, regardless of how many
// parallel workers are active. A snapshot never advances the clock.
type stageTiming struct {
	stage   string
	since   time.Time
	elapsed map[string]time.Duration
}

func newStageTiming(previous map[string]int64, now time.Time) stageTiming {
	elapsed := make(map[string]time.Duration, len(previous))
	for stage, millis := range previous {
		elapsed[stage] = time.Duration(millis) * time.Millisecond
	}
	return stageTiming{stage: "setup", since: now, elapsed: elapsed}
}

func (t *stageTiming) advance(stage string, now time.Time) {
	if stage == t.stage {
		return
	}
	t.elapsed[t.stage] += now.Sub(t.since)
	t.stage, t.since = stage, now
}

func (t *stageTiming) snapshot(now time.Time) map[string]int64 {
	result := make(map[string]int64, len(t.elapsed)+1)
	for stage, elapsed := range t.elapsed {
		if ms := elapsed.Milliseconds(); ms > 0 {
			result[stage] = ms
		}
	}
	if ms := (t.elapsed[t.stage] + now.Sub(t.since)).Milliseconds(); ms > 0 {
		result[t.stage] = ms
	}
	return result
}

func timingStage(phase, stage string) string {
	switch phase {
	case "parallelReady", "parallelStart", "parallelPrepare", "parallelCheckpoint", "start", "complete", "error":
		// Worker activity labels may alternate within one parallel extraction.
		return "extraction"
	}
	switch stage {
	case "lockingTarget":
		return "targetWait"
	case "loadingEpisodes":
		return "loadingEpisodes"
	case "planningBatches":
		return "planningBatches"
	case "dispatchingDiscovery", "discovery", "collectingDiscovery":
		return "discovery"
	case "dispatchingBatches", "batch", "applyingBatch", "batchComplete", "savingCheckpoint", "collectingBatches":
		return "extraction"
	case "resolvingIdentities":
		// For saved jobs from before the identity progress stages were split.
		return "integration"
	case "preparingIdentityResolution", "awaitingIdentityResolution", "planningIdentityGroups", "resolvingIdentityGroups", "mergingCharacters", "correctingCharacters", "mergingTerms", "reusingCharacterIds":
		return "integration"
	case "savingTerms", "refreshingList":
		// These stages can still occur in saved jobs from before SQLite.
		return "finalizing"
	case "checkingEpisodeOrder", "savingCharacters", "recordingUsage", "cleaningCheckpoint", "removingStaleEntries":
		return "finalizing"
	default:
		return "setup"
	}
}
