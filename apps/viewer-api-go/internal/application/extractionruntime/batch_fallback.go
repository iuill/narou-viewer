package extractionruntime

import (
	"context"
	"errors"
	"fmt"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
)

type extractionBatchAttempt struct {
	delta       extractionDelta
	usage       ai.UsageRequest
	err         error
	outputError bool
	retryable   bool
}

func (r *Runtime) generateExtractionBatchWithFallback(
	ctx context.Context,
	main ai.OpenRouterConfig,
	fallbackModels [2]string,
	messages []ai.ChatMessage,
	batch extractionBatch,
	decode func(ai.ChatResult) (extractionDelta, error),
) (extractionBatchResult, error) {
	attempt := func(ctx context.Context, config ai.OpenRouterConfig, messages []ai.ChatMessage, kind string) extractionBatchAttempt {
		if err := ctx.Err(); err != nil {
			return extractionBatchAttempt{err: err}
		}
		startedAt := time.Now()
		config.IncludeUsage = true
		chat, retryable, err := ai.GenerateOpenRouterChatAttempt(ctx, config, messages)
		out := extractionBatchAttempt{err: err, retryable: retryable}
		if err == nil {
			out.delta, out.err = decode(chat)
			out.outputError = out.err != nil
		} else {
			out.outputError = ai.IsOpenRouterOutputError(err) || errors.Is(err, ai.ErrOpenRouterResponseTooLarge)
		}
		out.usage = ai.UsageRequest{
			RequestIndex: batch.BatchIndex - 1, Kind: kind,
			InputTokens: chat.InputTokens, OutputTokens: chat.OutputTokens, TotalTokens: chat.TotalTokens, Cost: chat.Cost,
		}
		status := "valid_not_adopted"
		if out.err != nil {
			switch {
			case ctx.Err() != nil:
				status = "canceled"
			case out.outputError:
				status = "invalid_output"
			case ai.IsOpenRouterRequestTimeout(out.err):
				status = "timeout"
			case ai.IsOpenRouterRateLimit(out.err):
				status = "rate_limited"
			default:
				status = "error"
			}
		}
		out.usage.ExtractionAttempt = &ai.ExtractionAttemptUsage{
			BatchIndex: batch.BatchIndex, ModelID: config.ModelID, Outcome: status,
			ElapsedMs: time.Since(startedAt).Milliseconds(), CostReported: chat.CostReported,
		}
		r.log("batch_openrouter_attempt", startedAt, "batch", batch.BatchIndex, "kind", kind, "model", config.ModelID, "status", status, "totalTokens", chat.TotalTokens)
		return out
	}

	first := attempt(ctx, main, messages, "extraction_batch")
	result := extractionBatchResult{Delta: first.delta, Usage: first.usage}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if first.err == nil {
		result.Usage.ExtractionAttempt.Outcome = "adopted"
		return result, nil
	}
	if !first.outputError && !ai.IsOpenRouterRequestTimeout(first.err) {
		// Keep the ordinary, serial transport retries for throttling and other
		// transient provider errors. No fallback request is sent in this path.
		last := first
		for count := 1; count < extractionOutputAttempts && last.retryable; count++ {
			select {
			case <-ctx.Done():
				return result, ctx.Err()
			case <-time.After(500 * time.Millisecond):
			}
			last = attempt(ctx, main, messages, "extraction_batch_retry")
			if last.usage.Kind != "" {
				result.RetryUsage = append(result.RetryUsage, last.usage)
			}
			if err := ctx.Err(); err != nil {
				return result, err
			}
		}
		result.Delta = last.delta
		if last.err == nil {
			last.usage.ExtractionAttempt.Outcome = "adopted"
		}
		return result, last.err
	}

	mainMessages := messages
	if first.outputError {
		mainMessages = extractionOutputRetryMessages(messages)
	}
	retryStartedAt := time.Now()
	retryCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	type completedAttempt struct {
		index int
		extractionBatchAttempt
	}
	completed := make(chan completedAttempt, 1+len(fallbackModels))
	started := 1
	go func() {
		completed <- completedAttempt{0, attempt(retryCtx, main, mainMessages, "extraction_batch_retry")}
	}()
	promptTokens := estimateOpenRouterChatRequestTokens(messages, nil, main.ResponseFormat)
	for slot, modelID := range fallbackModels {
		if modelID == "" {
			continue
		}
		index := slot + 1
		started++
		go func() {
			fallback := ai.OpenRouterConfig{
				APIKey: main.APIKey, ModelID: modelID, AllowFallbacks: true,
				ResponseFormat: main.ResponseFormat,
			}
			maxTokens, err := resolveOpenRouterMaxOutputTokens(retryCtx, fallback.APIKey, fallback.ModelID, nil, extractionDefaultMaxTokens, promptTokens)
			if err == nil && maxTokens < extractionMinimumCompletionTokens {
				err = errOpenRouterContextTooLarge
			}
			if err != nil {
				completed <- completedAttempt{index, extractionBatchAttempt{err: err}}
				return
			}
			fallback.MaxTokens = maxTokens
			kind := "extraction_batch_fallback"
			if index == 2 {
				kind = "extraction_batch_fallback_2"
			}
			completed <- completedAttempt{index, attempt(retryCtx, fallback, messages, kind)}
		}()
	}

	// Cancel immediately on the first validated result. Collect any usage
	// already received by the other attempts before returning to the worker.
	var attempts [3]extractionBatchAttempt
	winner := -1
	for range started {
		out := <-completed
		attempts[out.index] = out.extractionBatchAttempt
		if out.err == nil && winner == -1 {
			winner = out.index
			cancel()
		}
	}
	contextErr := ctx.Err()
	for index, out := range attempts {
		if out.usage.Kind == "" {
			continue
		}
		if index == winner && contextErr == nil {
			out.usage.ExtractionAttempt.Outcome = "adopted"
		}
		result.RetryUsage = append(result.RetryUsage, out.usage)
	}
	if contextErr != nil {
		return result, contextErr
	}
	if winner != -1 {
		out := attempts[winner]
		result.Delta = out.delta
		r.log("batch_retry_selected", retryStartedAt, "batch", batch.BatchIndex, "kind", out.usage.Kind)
		return result, nil
	}
	// Keep the first failure for diagnosis without appending raw errors from
	// multiple providers to job history.
	return result, fmt.Errorf("抽出バッチを主モデルと予備モデルで再試行しましたが、成功した試行がありませんでした: %w", first.err)
}
