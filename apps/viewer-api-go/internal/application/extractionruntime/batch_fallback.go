package extractionruntime

import (
	"context"
	"errors"
	"fmt"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/application/airuntime"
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

	primaryMessages := messages
	first := attempt(ctx, main, primaryMessages, "extraction_batch")
	result := extractionBatchResult{Delta: first.delta, Usage: first.usage}
	schemaFormat := main.ResponseFormat
	if jsonMode, jsonMessages, ok := ai.OpenRouterJSONModeFallback(main, messages, first.err); ok && ctx.Err() == nil {
		// Routing rejected the request before any model generated. Preserve
		// the rejection in the ledger, then start the generation attempt in
		// JSON mode with the same application-level validation.
		result.Usage.ExtractionAttempt.Outcome = "unsupported_schema"
		main, primaryMessages = jsonMode, jsonMessages
		first = attempt(ctx, main, primaryMessages, "extraction_batch_json_mode")
		if first.usage.Kind != "" {
			result.RetryUsage = append(result.RetryUsage, first.usage)
		}
		result.Delta = first.delta
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if first.err == nil {
		first.usage.ExtractionAttempt.Outcome = "adopted"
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
			last = attempt(ctx, main, primaryMessages, "extraction_batch_retry")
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

	mainMessages := primaryMessages
	if first.outputError {
		mainMessages = extractionOutputRetryMessages(primaryMessages)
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
	promptTokens := airuntime.EstimateOpenRouterChatRequestTokens(messages, nil, schemaFormat)
	for slot, modelID := range fallbackModels {
		if modelID == "" {
			continue
		}
		index := slot + 1
		started++
		go func() {
			fallback := ai.OpenRouterConfig{
				APIKey: main.APIKey, ModelID: modelID, AllowFallbacks: true,
				ResponseFormat: schemaFormat,
			}
			maxTokens, temperature, err := airuntime.ResolveOpenRouterGenerationOptions(retryCtx, fallback.APIKey, fallback.ModelID, nil, extractionDefaultMaxTokens, promptTokens, 0.2, errOpenRouterContextTooLarge)
			if err == nil && maxTokens < extractionMinimumCompletionTokens {
				err = errOpenRouterContextTooLarge
			}
			if err != nil {
				completed <- completedAttempt{index, extractionBatchAttempt{err: err}}
				return
			}
			fallback.MaxTokens = maxTokens
			fallback.Temperature = temperature
			kind := "extraction_batch_fallback"
			if index == 2 {
				kind = "extraction_batch_fallback_2"
			}
			completed <- completedAttempt{index, attempt(retryCtx, fallback, messages, kind)}
		}()
	}

	// Cancel outstanding requests as soon as a winner passes validation.
	// Drain their completions to retain usage already reported by OpenRouter.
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
