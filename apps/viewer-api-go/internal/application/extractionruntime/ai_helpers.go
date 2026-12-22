package extractionruntime

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	core "narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

var errOpenRouterContextTooLarge = errors.New("OpenRouter context length is too small")

func positiveEnvInt(name string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func truncateRunes(value string, limit int) string {
	runes := []rune(strings.TrimSpace(value))
	if len(runes) <= limit {
		return string(runes)
	}
	return string(runes[:limit])
}

func resolveExtractionBatchBudget(ctx context.Context, config *store.ResolvedAIGenerationConfig, fallbackMaxBatchChars int) extractionBatchBudget {
	fallbackTokens := core.TokensFromChars(fallbackMaxBatchChars)
	if configuredTokens := positiveEnvInt("EXTRACTION_MAX_BATCH_TOKENS", 0); configuredTokens > 0 {
		return extractionBatchBudget{MaxTextTokens: configuredTokens}
	}
	budget := extractionBatchBudget{MaxTextChars: fallbackMaxBatchChars, MaxTextTokens: fallbackTokens}
	if config == nil {
		return budget
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	info, ok := ai.LookupOpenRouterModelInfo(lookupCtx, config.APIKey, config.ModelID, config.ProviderOrder)
	cancel()
	if !ok || info.ContextLength <= 0 {
		return budget
	}
	return core.ResolveBatchBudget(fallbackMaxBatchChars, info.ContextLength, info.MaxCompletionTokens)
}
