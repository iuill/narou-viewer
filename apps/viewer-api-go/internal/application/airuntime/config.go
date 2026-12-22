package airuntime

import (
	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

func ChatConfig(config *store.ResolvedAIGenerationConfig) ai.OpenRouterConfig {
	return ai.OpenRouterConfig{APIKey: config.APIKey, ModelID: config.ModelID, ProviderOrder: config.ProviderOrder, AllowFallbacks: config.AllowFallbacks, RequireParameters: config.RequireParameters, ReasoningEffort: config.ReasoningEffort}
}

func ImageConfig(config *store.ResolvedAIGenerationConfig) ai.OpenRouterConfig {
	return ai.OpenRouterConfig{APIKey: config.APIKey, ModelID: config.ImageModel}
}

func WithUsage(run ai.UsageRun, result ai.ChatResult) ai.UsageRun {
	run.InputTokens = result.InputTokens
	run.OutputTokens = result.OutputTokens
	run.TotalTokens = result.TotalTokens
	run.TotalCost = result.Cost
	return run
}

func SaveUsage(path string, run ai.UsageRun, result ai.ChatResult) error {
	return ai.SaveUsageRun(path, WithUsage(run, result))
}
