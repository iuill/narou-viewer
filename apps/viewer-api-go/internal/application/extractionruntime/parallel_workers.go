package extractionruntime

import (
	"context"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/characters"
	core "narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/store"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

func (r *Runtime) parallelIdentityRuntimeBatches(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, knownCharacters []characters.GeneratedCharacter, knownTerms []terms.GeneratedTerm, batches []extractionBatch, pendingUnresolved []characters.GeneratedUnresolvedMention, identityMergeEventSets ...[]characters.GeneratedIdentityMergeEvent) ([]extractionBatch, error) {
	identityMergeEvents := []characters.GeneratedIdentityMergeEvent(nil)
	if len(identityMergeEventSets) > 0 {
		identityMergeEvents = identityMergeEventSets[0]
	}
	runtimeBatches := []extractionBatch{}
	for _, batch := range batches {
		boundary := extractionBatchBoundary(batch)
		projectedCharacters := projectGeneratedCharactersAtBoundary(knownCharacters, boundary, batch.TOCPositions)
		projectedUnresolved := filterGeneratedUnresolvedAtBoundary(pendingUnresolved, boundary, batch.TOCPositions)
		remaining := append([]extractionChunk{}, batch.Chunks...)
		for len(remaining) > 0 {
			runtimeBatch, nextRemaining, err := r.nextRuntimeBatchForFocus(ctx, config, novelID, upToEpisodeIndex, projectedCharacters, knownTerms, batch, remaining, "parallel_entities", projectedUnresolved, identityMergeEvents)
			if err != nil {
				return nil, err
			}
			runtimeBatches = append(runtimeBatches, runtimeBatch)
			remaining = nextRemaining
		}
	}
	return renumberParallelIdentityRuntimeBatches(runtimeBatches), nil
}

func renumberParallelIdentityRuntimeBatches(values []extractionBatch) []extractionBatch {
	for index := range values {
		values[index].BatchIndex = index + 1
		values[index].BatchCount = len(values)
	}
	return values
}

type parallelIdentityExtractionResult struct {
	RequestIndex   int
	Batch          extractionBatch
	Candidates     []parallelIdentityCandidate
	MergeProposals []core.MergeProposal
	Unresolved     []extractionUnresolvedMention
	Terms          []terms.GeneratedTerm
	Usage          []ai.UsageRequest
	Err            error
}

func parallelIdentityLLMStartInterval() time.Duration {
	raw := strings.TrimSpace(os.Getenv("EXTRACTION_LLM_START_INTERVAL_MS"))
	if raw == "" {
		return time.Duration(defaultParallelIdentityLLMStartIntervalMS) * time.Millisecond
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return time.Duration(defaultParallelIdentityLLMStartIntervalMS) * time.Millisecond
	}
	return time.Duration(value) * time.Millisecond
}

func parallelIdentityMaxReduceItems() int {
	return positiveEnvInt("EXTRACTION_PARALLEL_MAX_REDUCE_ITEMS", defaultParallelIdentityMaxReduceItems)
}

func parallelIdentityMaxReduceTokens() int {
	return positiveEnvInt("EXTRACTION_PARALLEL_MAX_REDUCE_TOKENS", defaultParallelIdentityMaxReduceTokens)
}

func runParallelIdentityLLMJobs(ctx context.Context, jobCount int, concurrency int, admissionLimit func() int, run func(context.Context, int) error) error {
	if jobCount == 0 {
		return nil
	}
	if concurrency < 1 {
		concurrency = defaultParallelIdentityLLMConcurrency
	}
	if concurrency > maxParallelIdentityLLMConcurrency {
		concurrency = maxParallelIdentityLLMConcurrency
	}
	done := make(chan struct{}, concurrency)
	startInterval := parallelIdentityLLMStartInterval()
	var nextStart time.Time
	var wg sync.WaitGroup
	var errMu sync.Mutex
	var firstErr error
	setErr := func(err error) {
		if err == nil {
			return
		}
		errMu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		errMu.Unlock()
	}

	inFlight := 0
schedule:
	for index := 0; index < jobCount; index++ {
		for {
			if ctx.Err() != nil {
				break schedule
			}
			limit := concurrency
			if admissionLimit != nil {
				limit = max(1, min(limit, admissionLimit()))
			}
			if inFlight < limit {
				break
			}
			select {
			case <-done:
				inFlight--
			case <-ctx.Done():
				break schedule
			}
		}
		if wait := time.Until(nextStart); wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				break schedule
			}
		}
		if ctx.Err() != nil {
			break
		}
		nextStart = time.Now().Add(startInterval)
		inFlight++
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { done <- struct{}{} }()
			if err := run(ctx, index); err != nil {
				setErr(err)
			}
		}()
	}
	wg.Wait()
	errMu.Lock()
	defer errMu.Unlock()
	if firstErr != nil {
		return firstErr
	}
	return ctx.Err()
}

func newParallelWorkerSlots(concurrency int) chan int {
	if concurrency < 1 {
		concurrency = 1
	}
	slots := make(chan int, concurrency)
	for workerIndex := 1; workerIndex <= concurrency; workerIndex++ {
		slots <- workerIndex
	}
	return slots
}
