package readerassistant

import (
	"context"
	"errors"
	"slices"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/library"
)

func (s *Service) RunWorldMapSearch(ctx context.Context, novelID string, episodes []library.TocEpisodeSummary, config ai.OpenRouterConfig, messages []ai.ChatMessage, limit int) (ai.ChatResult, int, []ai.ChatMessage, error) {
	if len(episodes) == 0 || limit < 0 {
		return ai.ChatResult{}, 0, nil, errors.New("地図生成の検索範囲または上限が無効です。")
	}
	scope := readerAssistantContext{
		NovelID: novelID, TocEpisodes: episodes, HitRegistry: newReaderAssistantHitRegistry(),
		SpoilerBoundaryEpisodeIndex: episodes[len(episodes)-1].EpisodeIndex, SpoilerBoundaryEpisodeNumber: len(episodes),
	}
	tools := slices.DeleteFunc(readerAssistantToolDefinitions(), func(tool ai.ToolDefinition) bool {
		return tool.Function.Name != "search_full_text" && tool.Function.Name != "load_passages"
	})
	execute := func(ctx context.Context, name, arguments string) readerAssistantToolResult {
		if name != "search_full_text" && name != "load_passages" {
			return readerAssistantToolRecovery(name, errors.New("この操作では利用できないツールです。"))
		}
		return s.executeReaderAssistantTool(ctx, scope, name, arguments)
	}
	result, requests, _, transcript, err := runAssistantAgentLoop(ctx, config, messages, agentOptions{
		tools: tools, maxTurns: limit + 1, maxTools: limit, execute: execute,
	}, nil)
	return result, len(requests), transcript, err
}

func GenerateWorldMapPrompt(ctx context.Context, config ai.OpenRouterConfig, messages []ai.ChatMessage) (ai.ChatResult, error) {
	return generateAssistantChatTurn(ctx, config, messages, nil)
}
