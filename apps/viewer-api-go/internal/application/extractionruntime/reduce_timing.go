package extractionruntime

import (
	"context"
	"errors"
	"log"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
)

// Only requests added after repeated output truncation share this phase-wide
// budget. Splitting before sending a request does not spend it.
const maxReduceOutputRecoveryRequests = 8

var errReduceOutputRecoveryLimit = errors.New("extraction reduce output recovery request limit reached")

// A reduce phase is sequential. Counters belong to that phase, not to the
// runtime, so jobs for different targets can log independently.
type extractionReduceTiming struct {
	runtime                  *Runtime
	stage, novelID, frontier string
	startedAt                time.Time
	inputItems               int
	requests, attempts       int
	itemLimits, promptLimits int
	contextLimits, truncated int
	skippedPairs, skipped    int
	recoveryRequests         int
	recoveryLimitHits        int
	skippedComparisonGroups  int
}

func (r *Runtime) startReduceTiming(stage, novelID, frontier string, inputItems int) *extractionReduceTiming {
	t := &extractionReduceTiming{
		runtime: r, stage: stage, novelID: novelID, frontier: frontier,
		inputItems: inputItems, startedAt: time.Now(),
	}
	t.log("start")
	return t
}

func (t *extractionReduceTiming) log(event string, fields ...any) {
	if t.runtime == nil {
		return
	}
	keys := []any{"novelId", t.novelID, "upToEpisodeIndex", t.frontier, "inputItemCount", t.inputItems}
	t.runtime.log(t.stage+"_"+event, t.startedAt, append(keys, fields...)...)
}

func (t *extractionReduceTiming) counts() []any {
	return []any{
		"requestCount", t.requests, "attemptCount", t.attempts, "outputRetryCount", t.attempts - t.requests,
		"itemLimitCount", t.itemLimits, "promptLimitCount", t.promptLimits,
		"modelContextLimitCount", t.contextLimits, "truncatedOutputCount", t.truncated,
		"skippedPairCount", t.skippedPairs, "skippedCorrectionCount", t.skipped,
		"outputRecoveryRequestCount", t.recoveryRequests, "outputRecoveryLimitCount", t.recoveryLimitHits,
		"skippedComparisonGroupCount", t.skippedComparisonGroups,
	}
}

func (t *extractionReduceTiming) admitRequest(recoveringOutput bool, items int) error {
	if !recoveringOutput {
		return nil
	}
	if t.recoveryRequests >= maxReduceOutputRecoveryRequests {
		t.limit(&t.recoveryLimitHits, "output_recovery_limit", items)
		return errReduceOutputRecoveryLimit
	}
	t.recoveryRequests++
	return nil
}

func (t *extractionReduceTiming) observeRequest(items, groups, promptTokens, maxOutputTokens int) func(int) {
	if t.runtime == nil {
		return nil
	}
	return func(attempt int) {
		if attempt == 1 {
			t.requests++
		}
		t.attempts++
		t.log("progress", append(t.counts(),
			"requestAttempt", attempt, "requestItemCount", items, "requestGroupCount", groups,
			"estimatedPromptTokens", promptTokens, "maxOutputTokens", maxOutputTokens)...)
	}
}

func (t *extractionReduceTiming) limit(count *int, reason string, items int) {
	(*count)++
	// Log the first occurrence of each limit immediately. Counts for the
	// remaining splits are included with progress and in the summary.
	if *count == 1 {
		t.log("limit", "reason", reason, "requestItemCount", items)
	}
}

func (t *extractionReduceTiming) finish(usage ai.UsageRequest, err error) {
	partial := t.skippedPairs > 0 || t.skipped > 0 || t.skippedComparisonGroups > 0
	if partial {
		log.Printf("viewer-api-go: extraction %s skipped %d identity pairs, %d comparison groups and %d corrections at request limits (novel=%s upTo=%s)", t.stage, t.skippedPairs, t.skippedComparisonGroups, t.skipped, t.novelID, t.frontier)
	}
	status := "ok"
	switch {
	case errors.Is(err, context.Canceled):
		status = "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		status = "deadline"
	case err != nil:
		status = "error"
	case partial:
		status = "partial"
	}
	t.log("summary", append(t.counts(), "status", status, "inputTokens", usage.InputTokens, "outputTokens", usage.OutputTokens)...)
}
