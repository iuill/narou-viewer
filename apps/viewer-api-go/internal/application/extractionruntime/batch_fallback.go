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
	fallbackModelID string,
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
		status := "ok"
		if out.err != nil {
			switch {
			case ctx.Err() != nil:
				status = "canceled"
			case out.outputError:
				status = "invalid_output"
			case ai.IsOpenRouterRequestTimeout(out.err):
				status = "timeout"
			default:
				status = "error"
			}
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
	completed := make(chan completedAttempt, 2)
	go func() {
		completed <- completedAttempt{0, attempt(retryCtx, main, mainMessages, "extraction_batch_retry")}
	}()
	go func() {
		fallback := ai.OpenRouterConfig{
			APIKey: main.APIKey, ModelID: fallbackModelID, AllowFallbacks: true,
			ResponseFormat: main.ResponseFormat,
		}
		promptTokens := estimateOpenRouterChatRequestTokens(messages, nil, fallback.ResponseFormat)
		maxTokens, err := resolveOpenRouterMaxOutputTokens(retryCtx, fallback.APIKey, fallback.ModelID, nil, extractionDefaultMaxTokens, promptTokens)
		if err == nil && maxTokens < extractionMinimumCompletionTokens {
			err = errOpenRouterContextTooLarge
		}
		if err != nil {
			completed <- completedAttempt{1, extractionBatchAttempt{err: err}}
			return
		}
		fallback.MaxTokens = maxTokens
		completed <- completedAttempt{1, attempt(retryCtx, fallback, messages, "extraction_batch_fallback")}
	}()

	// Cancel immediately on the first validated result. Collect any usage
	// already received by the other attempt before returning to the batch worker.
	var attempts [2]extractionBatchAttempt
	winner := ""
	for range attempts {
		out := <-completed
		attempts[out.index] = out.extractionBatchAttempt
		if out.err == nil && winner == "" {
			result.Delta = out.delta
			winner = out.usage.Kind
			cancel()
		}
	}
	for _, out := range attempts {
		if out.usage.Kind != "" {
			result.RetryUsage = append(result.RetryUsage, out.usage)
		}
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if winner != "" {
		r.log("batch_retry_selected", retryStartedAt, "batch", batch.BatchIndex, "kind", winner)
		return result, nil
	}
	// Keep the first failure for diagnosis without appending raw errors from
	// multiple providers to job history.
	return result, fmt.Errorf("抽出バッチを主モデルと予備モデルで再試行しましたが、どちらも成功しませんでした: %w", first.err)
}
