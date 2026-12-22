package airuntime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
)

func EstimateChatMessagesTokenCount(messages []ai.ChatMessage) int {
	total := 0
	for _, message := range messages {
		total += ai.EstimateTokenCount(message.Role)
		switch content := message.Content.(type) {
		case string:
			total += ai.EstimateTokenCount(content)
		case nil:
		default:
			raw, err := json.Marshal(content)
			if err == nil {
				total += ai.EstimateTokenCount(string(raw))
			}
		}
		for _, toolCall := range message.ToolCalls {
			total += ai.EstimateTokenCount(toolCall.Function.Name)
			total += ai.EstimateTokenCount(toolCall.Function.Arguments)
		}
	}
	return total
}
func EstimateOpenRouterChatRequestTokens(messages []ai.ChatMessage, tools []ai.ToolDefinition, responseFormat any) int {
	payload := map[string]any{
		"messages": messages,
	}
	if len(tools) > 0 {
		payload["tools"] = tools
	}
	if responseFormat != nil {
		payload["response_format"] = responseFormat
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return EstimateChatMessagesTokenCount(messages)
	}
	return ai.EstimateTokenCount(string(raw))
}
func ResolveOpenRouterMaxOutputTokens(ctx context.Context, apiKey string, modelID string, providerOrder []string, fallback int, promptTokens int, contextError error) (int, error) {
	maxTokens, _, err := resolveOpenRouterOutputLimits(ctx, apiKey, modelID, providerOrder, fallback, promptTokens, contextError)
	return maxTokens, err
}
func ResolveOpenRouterGenerationOptions(ctx context.Context, apiKey string, modelID string, providerOrder []string, fallback int, promptTokens int, temperature float64, contextError error) (int, *float64, error) {
	maxTokens, info, err := resolveOpenRouterOutputLimits(ctx, apiKey, modelID, providerOrder, fallback, promptTokens, contextError)
	if err != nil {
		return 0, nil, err
	}
	// A missing list is unknown, unlike a list that explicitly omits temperature.
	if info.SupportedParameters != nil && !info.SupportsParameter("temperature") {
		return maxTokens, nil, nil
	}
	return maxTokens, &temperature, nil
}
func resolveOpenRouterOutputLimits(ctx context.Context, apiKey string, modelID string, providerOrder []string, fallback int, promptTokens int, contextError error) (int, ai.OpenRouterModelInfo, error) {
	if fallback <= 0 {
		fallback = 4096
	}
	maxTokens := fallback
	lookupCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	info, ok := ai.LookupOpenRouterModelInfo(lookupCtx, apiKey, modelID, providerOrder)
	cancel()
	if ok {
		if info.MaxCompletionTokens > 0 {
			maxTokens = info.MaxCompletionTokens
		}
		if info.ContextLength > 0 && promptTokens > 0 {
			available := info.ContextLength - promptTokens - 256
			if available <= 0 {
				return 0, info, fmt.Errorf("%w: prompt estimate %d tokens is too large for context length %d. Reduce conversation history, tool results, or target text.", contextError, promptTokens, info.ContextLength)
			}
			if available < maxTokens {
				maxTokens = available
			}
		}
	}
	if maxTokens < 1 {
		return 0, info, errors.New("OpenRouter max_tokens could not be resolved.")
	}
	return maxTokens, info, nil
}
