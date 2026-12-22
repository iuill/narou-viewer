package readertools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/application/airuntime"
	"narou-viewer/apps/viewer-api-go/internal/application/readertextcache"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

type Library interface {
	GetToc(ctx context.Context, novelID string) (*library.TocResponse, error)
	GetEpisode(ctx context.Context, novelID string, episodeIndex string) (*library.EpisodeResponse, error)
}

type SettingsProvider interface {
	ResolveActiveAIGenerationConfig() (*store.ResolvedAIGenerationConfig, error)
}

type Dependencies struct {
	Library  Library
	Settings SettingsProvider
	StateDir string

	TextCache *readertextcache.Store
}

type Service struct {
	Library  Library
	settings SettingsProvider
	stateDir string

	textCache *readertextcache.Store
}

type StreamSink func(map[string]any) bool

func NewService(deps Dependencies) *Service {
	textCache := deps.TextCache
	if textCache == nil {
		textCache = readertextcache.New(deps.StateDir)
	}
	return &Service{Library: normalizeLibrary(deps.Library), settings: normalizeSettings(deps.Settings), stateDir: deps.StateDir, textCache: textCache}
}

func normalizeLibrary(library Library) Library {
	if isNilPort(library) {
		return nil
	}
	return library
}

func normalizeSettings(settings SettingsProvider) SettingsProvider {
	if isNilPort(settings) {
		return nil
	}
	return settings
}

func isNilPort(value any) bool {
	if value == nil {
		return true
	}
	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return reflected.IsNil()
	default:
		return false
	}
}

var ErrContextTooLarge = errors.New("OpenRouter request exceeds model context length")

const (
	readerAssistantMaxAgentTurns           = 14
	readerAssistantMaxEpisodeRangeCount    = 20
	readerAssistantMaxSearchEpisodeCount   = 50
	readerAssistantMaxFullTextResults      = 50
	readerAssistantDefaultFullTextResults  = 20
	readerAssistantMaxFullTextPerEpisode   = 3
	readerAssistantFullTextCoverageBuckets = 8
	readerAssistantMaxFullTextQueryRunes   = 120
	readerAssistantMaxFullTextTerms        = 6
	readerAssistantDefaultPassageChars     = 1600
	readerAssistantMaxPassageChars         = 4000
	readerAssistantMaxPassageHitIDs        = 5
	readerAssistantDefaultMaxTokens        = 12000
)

type Context struct {
	NovelID                      string
	NovelTitle                   string
	CurrentEpisodeIndex          string
	CurrentEpisodeNumber         int
	SpoilerBoundaryEpisodeIndex  string
	SpoilerBoundaryEpisodeNumber int
	CurrentEpisodeRef            map[string]any
	CurrentExcerpt               string
	CurrentPosition              int
	Message                      string
	History                      []map[string]string
	TocEpisodes                  []library.TocEpisodeSummary
	RecentPreviousEpisodeCount   int
	HitRegistry                  *HitRegistry
}

func (context Context) BoundaryIndex() string {
	if context.SpoilerBoundaryEpisodeIndex != "" {
		return context.SpoilerBoundaryEpisodeIndex
	}
	return context.CurrentEpisodeIndex
}

func (context Context) BoundaryNumber() int {
	if context.SpoilerBoundaryEpisodeNumber > 0 {
		return context.SpoilerBoundaryEpisodeNumber
	}
	return EpisodeNumberByIndex(context.TocEpisodes, context.BoundaryIndex())
}

type ToolResult struct {
	Name   string
	Result map[string]any
}

type HitRegistry struct {
	SearchOrdinal int
	Hits          map[string]readerAssistantSearchHit
	Texts         map[string]readerAssistantEpisodeText
}

type readerAssistantSearchHit struct {
	NovelID         string
	MaxEpisodeIndex string
	EpisodeIndex    string
	EpisodeNumber   int
	Title           string
	Position        int
	MatchLength     int
	Query           string
	ContentEtag     string
}

type readerAssistantEpisodeText struct {
	Episode     *library.EpisodeResponse
	Text        string
	ContentEtag string
}

func (s *Service) ResolveConfig() (*store.ResolvedAIGenerationConfig, error) {
	if s == nil || s.settings == nil {
		return nil, nil
	}
	return s.settings.ResolveActiveAIGenerationConfig()
}

type agentOptions struct {
	tools              []ai.ToolDefinition
	maxTurns, maxTools int
	execute            func(context.Context, string, string) ToolResult
}

func runAssistantAgentLoop(ctx context.Context, config ai.OpenRouterConfig, messages []ai.ChatMessage, options agentOptions, streamSink StreamSink) (ai.ChatResult, []map[string]any, []map[string]any, []ai.ChatMessage, error) {
	toolRequests := []map[string]any{}
	toolResults := []map[string]any{}
	tokenTotals := ai.ChatResult{}

	for turn := 0; turn < options.maxTurns; turn++ {
		config.DisableToolCalls = options.maxTools >= 0 && len(toolRequests) >= options.maxTools
		result, err := generateAssistantChatTurn(ctx, config, messages, options.tools)
		result.AddUsage(tokenTotals)
		tokenTotals = result
		if err != nil {
			return tokenTotals, toolRequests, toolResults, messages, err
		}
		if config.DisableToolCalls && len(result.ToolCalls) > 0 {
			return tokenTotals, toolRequests, toolResults, messages, errors.New("ツールを無効にした最終応答にツール呼び出しが含まれています。")
		}
		if len(result.ToolCalls) == 0 {
			return result, toolRequests, toolResults, messages, nil
		}

		messages = append(messages, ai.ChatMessage{
			Role:             "assistant",
			Content:          result.Answer,
			ToolCalls:        result.ToolCalls,
			Reasoning:        result.Reasoning,
			ReasoningDetails: result.ReasoningDetails,
		})
		for _, toolCall := range result.ToolCalls {
			if options.maxTools >= 0 && len(toolRequests) >= options.maxTools {
				messages = append(messages, ai.ChatMessage{
					Role: "tool", ToolCallID: toolCall.ID, Name: toolCall.Function.Name,
					Content: mustJSON(map[string]string{"error": "ツール呼び出しの上限に達しました。これまでの結果で回答してください。"}),
				})
				continue
			}
			if streamSink != nil {
				if !streamSink(map[string]any{"type": "tool_call", "toolName": toolCall.Function.Name, "message": readerAssistantToolCallMessage(toolCall.Function.Name)}) {
					return tokenTotals, toolRequests, toolResults, messages, context.Canceled
				}
			}
			toolResult := options.execute(ctx, toolCall.Function.Name, toolCall.Function.Arguments)
			toolRequests = append(toolRequests, map[string]any{
				"name":      toolCall.Function.Name,
				"arguments": decodeToolArguments(toolCall.Function.Arguments),
			})
			toolResults = append(toolResults, map[string]any{
				"name":   toolResult.Name,
				"result": toolResult.Result,
			})
			if streamSink != nil {
				if !streamSink(map[string]any{"type": "tool_result", "toolName": toolResult.Name, "message": ToolResultMessage(toolResult.Name)}) {
					return tokenTotals, toolRequests, toolResults, messages, context.Canceled
				}
			}
			messages = append(messages, ai.ChatMessage{
				Role:       "tool",
				ToolCallID: toolCall.ID,
				Name:       toolCall.Function.Name,
				Content:    mustJSON(toolResult.Result),
			})
		}
	}

	return tokenTotals, toolRequests, toolResults, messages, errors.New("読書AIの応答生成に失敗しました: tool call の最大ターン数を超えました。")
}

func generateAssistantChatTurn(ctx context.Context, config ai.OpenRouterConfig, messages []ai.ChatMessage, tools []ai.ToolDefinition) (ai.ChatResult, error) {
	promptTokens := airuntime.EstimateOpenRouterChatRequestTokens(messages, tools, nil)
	maxTokens, err := airuntime.ResolveOpenRouterMaxOutputTokens(ctx, config.APIKey, config.ModelID, config.ProviderOrder, readerAssistantDefaultMaxTokens, promptTokens, ErrContextTooLarge)
	if err != nil {
		return ai.ChatResult{}, err
	}
	config.MaxTokens = maxTokens
	if len(tools) == 0 {
		return ai.GenerateOpenRouterChat(ctx, config, messages)
	}
	return ai.GenerateOpenRouterToolChat(ctx, config, messages, tools)
}

func Definitions() []ai.ToolDefinition {
	return []ai.ToolDefinition{
		readerAssistantTool("get_current_episode", "現在開いている話の参照情報を取得する。現在話がネタバレ境界内の場合だけ本文抜粋も返す。", map[string]any{"type": "object", "properties": map[string]any{}, "required": []string{}}),
		readerAssistantTool("get_previous_episode", "現在話のひとつ前の話の本文抜粋を取得する。", map[string]any{"type": "object", "properties": map[string]any{}, "required": []string{}}),
		readerAssistantTool("load_episode_range", "既読範囲内の指定話数範囲をまとめて取得する。startEpisodeNumber/endEpisodeNumber は1始まり。未指定ならネタバレ境界までの最大20話。", map[string]any{
			"type": "object",
			"properties": map[string]any{
				"startEpisodeNumber": map[string]any{"type": "number", "description": "読み込み開始話数。1始まり。"},
				"endEpisodeNumber":   map[string]any{"type": "number", "description": "読み込み終了話数。1始まり。ネタバレ境界より先は指定しない。"},
				"output":             map[string]any{"type": "string", "enum": []string{"excerpt", "summary"}},
				"summaryPurpose":     map[string]any{"type": "string", "enum": []string{"plot", "character_relationships", "reader_resume", "custom"}},
				"summaryFocus":       map[string]any{"type": "string"},
			},
			"required": []string{},
		}),
		readerAssistantTool("search_episodes", "ネタバレ境界内の本文をキーワードで検索する。検索範囲は最大50話。", map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query":              map[string]any{"type": "string"},
				"startEpisodeNumber": map[string]any{"type": "number"},
				"endEpisodeNumber":   map[string]any{"type": "number"},
			},
			"required": []string{"query"},
		}),
		readerAssistantTool("search_full_text", "現在のネタバレ境界内の全話または指定範囲を広域検索し、短いスニペットと hitId を返す。初出、過去の言及、長編全体の探索に使う。", map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query":              map[string]any{"type": "string"},
				"maxResults":         map[string]any{"type": "number", "description": "score 上位候補 topMatches の最大数。matches には coverageMatches が追加される場合がある。"},
				"startEpisodeNumber": map[string]any{"type": "number"},
				"endEpisodeNumber":   map[string]any{"type": "number"},
			},
			"required": []string{"query"},
		}),
		readerAssistantTool("load_passages", "search_full_text が返した hitId の周辺本文だけを読み込む。同一run内の hitId のみ指定できる。", map[string]any{
			"type": "object",
			"properties": map[string]any{
				"hitIds":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "minItems": 1, "maxItems": readerAssistantMaxPassageHitIDs},
				"contextChars": map[string]any{"type": "number"},
			},
			"required": []string{"hitIds"},
		}),
		readerAssistantTool("load_episode", "ネタバレ境界内の任意の話の本文抜粋を読み込む。", map[string]any{
			"type":       "object",
			"properties": map[string]any{"episodeIndex": map[string]any{"type": "string"}},
			"required":   []string{"episodeIndex"},
		}),
		readerAssistantTool("list_characters", "ネタバレ境界かつ生成済み範囲の人物を重要度順などで最大20件返す。totalCount は表示可能な人物の総数、returnedCount は返却件数。truncated が true なら一覧にない人物もいる。特定の名前は lookup_character を使う。", knowledgeListParameters()),
		readerAssistantTool("list_terms", "ネタバレ境界かつ生成済み範囲の用語を最大30件返す。totalCount は表示可能な用語の総数、returnedCount は返却件数。truncated が true なら一覧にない用語もある。特定の用語名は lookup_term を使う。", knowledgeListParameters()),
		readerAssistantTool("lookup_character", "ネタバレ境界かつ生成済み範囲の表示名・フルネーム・別名で完全一致検索する。表記の全角・半角や英字の大小、前後の空白は揃える。複数候補は ambiguous。見つからなければ search_full_text を使う。", knowledgeLookupParameters("作中の人物名または別名。")),
		readerAssistantTool("lookup_term", "ネタバレ境界かつ生成済み範囲の用語名で完全一致検索する。読みや説明の部分一致は行わない。表記の全角・半角や英字の大小、前後の空白は揃える。見つからなければ search_full_text を使う。", knowledgeLookupParameters("作中の用語の表記。")),
	}
}

func readerAssistantTool(name string, description string, parameters any) ai.ToolDefinition {
	return ai.ToolDefinition{Type: "function", Function: ai.ToolFunction{Name: name, Description: description, Parameters: parameters}}
}

func (s *Service) ExecuteTool(ctx context.Context, contextInfo Context, name string, rawArguments string) ToolResult {
	args := decodeToolArguments(rawArguments)
	switch name {
	case "get_current_episode":
		currentEpisodeVisible := readerAssistantEpisodeVisible(contextInfo, contextInfo.CurrentEpisodeIndex)
		result := map[string]any{
			"novelTitle":     contextInfo.NovelTitle,
			"currentEpisode": contextInfo.CurrentEpisodeRef,
			"excerpt":        "",
			"scopeNote":      "現在話はネタバレ境界外のため、話の参照情報だけを返し、本文抜粋は返していません。",
		}
		if currentEpisodeVisible {
			result["excerpt"] = TruncateRunes(contextInfo.CurrentExcerpt, 700)
			result["scopeNote"] = "現在話より先の本文は参照していません。"
		}
		return ToolResult{Name: name, Result: result}
	case "get_previous_episode":
		previousNumber := contextInfo.CurrentEpisodeNumber - 1
		if previousNumber < 1 || previousNumber > contextInfo.BoundaryNumber() {
			return ToolResult{Name: name, Result: map[string]any{"status": "not_available", "reason": "参照可能な前話がありません。"}}
		}
		return ToolResult{Name: name, Result: s.previousEpisodeResult(ctx, contextInfo.NovelID, contextInfo.NovelTitle, contextInfo.CurrentEpisodeIndex, contextInfo.TocEpisodes)}
	case "load_episode_range":
		startNumber, endNumber, err := resolveReaderAssistantEpisodeRange(contextInfo, args)
		if err != nil {
			return readerAssistantToolRecovery(name, err)
		}
		if args["output"] == "summary" {
			summaryPurpose := readerAssistantSummaryPurpose(args["summaryPurpose"])
			summaryFocus := readerAssistantSummaryFocus(args["summaryFocus"])
			return ToolResult{Name: name, Result: s.summarizeEpisodeRangeResult(ctx, contextInfo.NovelID, contextInfo.TocEpisodes, startNumber, endNumber, summaryPurpose, summaryFocus)}
		}
		return ToolResult{Name: name, Result: s.loadEpisodeRangeResult(ctx, contextInfo.NovelID, contextInfo.NovelTitle, contextInfo.TocEpisodes, startNumber, endNumber)}
	case "search_episodes":
		query, _ := args["query"].(string)
		if strings.TrimSpace(query) == "" {
			return readerAssistantToolRecovery(name, errors.New("query is required."))
		}
		startNumber, endNumber, err := resolveReaderAssistantSearchRange(contextInfo, args)
		if err != nil {
			return readerAssistantToolRecovery(name, err)
		}
		return ToolResult{Name: name, Result: s.searchEpisodesResultInRange(ctx, contextInfo.NovelID, strings.TrimSpace(query), contextInfo.TocEpisodes, startNumber, endNumber)}
	case "search_full_text":
		query, _ := args["query"].(string)
		normalizedQuery, err := FullTextQueryArg(query)
		if err != nil {
			return readerAssistantToolRecovery(name, err)
		}
		startNumber, endNumber, err := resolveReaderAssistantFullTextSearchRange(contextInfo, args)
		if err != nil {
			return readerAssistantToolRecovery(name, err)
		}
		maxResults, err := readerAssistantMaxResultsArg(args["maxResults"])
		if err != nil {
			return readerAssistantToolRecovery(name, err)
		}
		return ToolResult{Name: name, Result: s.SearchFullTextResult(ctx, contextInfo, normalizedQuery, startNumber, endNumber, maxResults)}
	case "load_passages":
		hitIDs, err := readerAssistantHitIDsArg(args["hitIds"])
		if err != nil {
			return readerAssistantToolRecovery(name, err)
		}
		contextChars, err := readerAssistantContextCharsArg(args["contextChars"])
		if err != nil {
			return readerAssistantToolRecovery(name, err)
		}
		return s.loadPassagesResult(ctx, contextInfo, hitIDs, contextChars)
	case "load_episode":
		episodeIndex, _ := args["episodeIndex"].(string)
		if strings.TrimSpace(episodeIndex) == "" {
			episodeIndex = contextInfo.BoundaryIndex()
		}
		if !readerAssistantEpisodeVisible(contextInfo, episodeIndex) {
			return readerAssistantToolRecovery(name, errors.New("episodeIndex is outside the spoiler boundary."))
		}
		return ToolResult{Name: name, Result: s.loadEpisodeResult(ctx, contextInfo.NovelID, episodeIndex)}
	case "list_characters", "list_terms", "lookup_character", "lookup_term":
		return s.executeKnowledgeTool(contextInfo, name, args)
	default:
		return readerAssistantToolRecovery(name, errors.New("unsupported reader assistant tool: "+name))
	}
}

func readerAssistantToolRecovery(toolName string, err error) ToolResult {
	guidance := "範囲や話数をネタバレ境界内・上限内に調整して、必要なら別のツール呼び出しで再試行してください。"
	if strings.Contains(err.Error(), "episode range must be ") {
		guidance = "範囲を上限内に分割して再試行してください。例: 第1〜30話なら第1〜20話、第21〜30話に分けて読み込んでください。"
	}
	return ToolResult{Name: "tool_recovery", Result: map[string]any{
		"toolName": toolName,
		"error":    err.Error(),
		"guidance": guidance,
	}}
}

func decodeToolArguments(raw string) map[string]any {
	args := map[string]any{}
	if strings.TrimSpace(raw) == "" {
		return args
	}
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		return map[string]any{}
	}
	return args
}

func mustJSON(value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

func readerAssistantToolCallMessage(name string) string {
	switch name {
	case "get_current_episode":
		return "現在の話を確認しています。"
	case "get_previous_episode":
		return "前話を確認しています。"
	case "load_episode_range", "summarize_episode_range":
		return "既読範囲の本文を確認しています。"
	case "search_episodes", "search_full_text":
		return "作品内を検索しています。"
	case "load_passages":
		return "検索ヒット周辺を読み込んでいます。"
	case "load_episode":
		return "指定話を読み込んでいます。"
	case "list_characters", "lookup_character":
		return "キャラクター情報を確認しています。"
	case "list_terms", "lookup_term":
		return "用語情報を確認しています。"
	default:
		return "読書文脈を確認しています。"
	}
}

func ToolResultMessage(name string) string {
	switch name {
	case "get_current_episode":
		return "現在の話を確認しました。"
	case "get_previous_episode":
		return "前話を確認しました。"
	case "load_episode_range", "summarize_episode_range":
		return "既読範囲の本文を確認しました。"
	case "search_episodes", "search_full_text":
		return "作品内を検索しました。"
	case "load_passages":
		return "検索ヒット周辺を読み込みました。"
	case "load_episode":
		return "指定話を読み込みました。"
	case "list_characters", "lookup_character":
		return "キャラクター情報を確認しました。"
	case "list_terms", "lookup_term":
		return "用語情報を確認しました。"
	default:
		return "読書文脈を確認しました。"
	}
}

func (s *Service) previousEpisodeResult(ctx context.Context, novelID string, novelTitle string, currentEpisodeIndex string, tocEpisodes []library.TocEpisodeSummary) map[string]any {
	currentNumber := EpisodeNumberByIndex(tocEpisodes, currentEpisodeIndex)
	if currentNumber <= 1 {
		return map[string]any{
			"status":     "not_available",
			"novelTitle": novelTitle,
			"episode":    nil,
			"excerpt":    "",
		}
	}
	previous := tocEpisodes[currentNumber-2]
	episode, _ := s.Episode(ctx, novelID, previous.EpisodeIndex)
	if episode == nil {
		return map[string]any{
			"status":     "not_available",
			"novelTitle": novelTitle,
			"episode":    nil,
			"excerpt":    "",
		}
	}
	return map[string]any{
		"status":     "ready",
		"novelTitle": novelTitle,
		"episode":    episodeReference(episode),
		"excerpt":    TruncateRunes(BodyText(episode.ReaderDocument), 700),
	}
}

func (s *Service) loadEpisodeResult(ctx context.Context, novelID string, episodeIndex string) map[string]any {
	episode, _ := s.Episode(ctx, novelID, episodeIndex)
	if episode == nil {
		return nil
	}
	return map[string]any{
		"episode": episodeReference(episode),
		"excerpt": TruncateRunes(BodyText(episode.ReaderDocument), 700),
	}
}

func (s *Service) loadEpisodeRangeResult(ctx context.Context, novelID string, novelTitle string, tocEpisodes []library.TocEpisodeSummary, startNumber int, endNumber int) map[string]any {
	if s == nil || s.Library == nil || len(tocEpisodes) == 0 {
		return nil
	}
	if startNumber < 1 {
		startNumber = 1
	}
	if endNumber > len(tocEpisodes) {
		endNumber = len(tocEpisodes)
	}
	if endNumber < startNumber {
		return nil
	}
	if endNumber-startNumber+1 > 20 {
		endNumber = startNumber + 19
	}
	episodes := []map[string]any{}
	for number := startNumber; number <= endNumber; number++ {
		summary := tocEpisodes[number-1]
		episode, _ := s.Episode(ctx, novelID, summary.EpisodeIndex)
		if episode == nil {
			continue
		}
		episodes = append(episodes, map[string]any{
			"episode": episodeReference(episode),
			"excerpt": TruncateRunes(BodyText(episode.ReaderDocument), 650),
		})
	}
	return map[string]any{
		"novelTitle":         novelTitle,
		"startEpisodeNumber": startNumber,
		"endEpisodeNumber":   endNumber,
		"episodeCount":       len(episodes),
		"output":             "excerpt",
		"episodes":           episodes,
	}
}

func (s *Service) searchEpisodesResultInRange(ctx context.Context, novelID string, query string, tocEpisodes []library.TocEpisodeSummary, startNumber int, endNumber int) map[string]any {
	matches := []map[string]any{}
	lowerQuery := strings.ToLower(query)
	for number := startNumber; number <= endNumber && len(matches) < 5; number++ {
		episode, _ := s.Episode(ctx, novelID, tocEpisodes[number-1].EpisodeIndex)
		if episode == nil {
			continue
		}
		text := BodyText(episode.ReaderDocument)
		lowerText := strings.ToLower(text)
		bytePosition := strings.Index(lowerText, lowerQuery)
		if bytePosition < 0 {
			continue
		}
		position := RuneOffsetForByteIndex(lowerText, bytePosition)
		matchLength := len([]rune(lowerQuery))
		matches = append(matches, map[string]any{
			"episode":  episodeReference(episode),
			"position": position,
			"snippet":  SnippetAround(text, position, matchLength, 140),
		})
	}
	return map[string]any{
		"query":              query,
		"isRegex":            false,
		"startEpisodeNumber": startNumber,
		"endEpisodeNumber":   endNumber,
		"episodeCount":       maxInt(0, endNumber-startNumber+1),
		"matches":            matches,
	}
}

func (s *Service) SearchFullTextResult(ctx context.Context, contextInfo Context, query string, startNumber int, endNumber int, maxResults int) map[string]any {
	startedAt := time.Now()
	registry := contextInfo.HitRegistry
	if registry == nil {
		registry = NewHitRegistry()
		contextInfo.HitRegistry = registry
	}
	registry.SearchOrdinal++
	searchOrdinal := registry.SearchOrdinal
	candidates := []readerAssistantFullTextCandidate{}
	stats := readerAssistantFullTextSearchStats{}
	cachedTexts, cacheUsable := s.readerAssistantFullTextCacheEntries(ctx, contextInfo, startNumber, endNumber, &stats)
	lowerQuery := strings.ToLower(query)
	queryTerms := readerAssistantSearchTerms(lowerQuery)
	for number := startNumber; number <= endNumber; number++ {
		if ctx.Err() != nil {
			break
		}
		if number < 1 || number > len(contextInfo.TocEpisodes) {
			continue
		}
		summary := contextInfo.TocEpisodes[number-1]
		episodeText := s.readerAssistantEpisodeTextForSearch(ctx, contextInfo.NovelID, summary, registry, cachedTexts, cacheUsable, &stats)
		if episodeText == nil || strings.TrimSpace(episodeText.Text) == "" {
			continue
		}
		lowerText := strings.ToLower(episodeText.Text)
		titleText := strings.ToLower(strings.Join([]string{stringValue(episodeText.Episode.Chapter), stringValue(episodeText.Episode.Subchapter), episodeText.Episode.Title}, " "))
		positions := readerAssistantFindQueryPositions(lowerText, lowerQuery, queryTerms, readerAssistantMaxFullTextPerEpisode)
		titleScore := readerAssistantTitleScore(titleText, lowerQuery, queryTerms)
		for _, position := range positions {
			score := readerAssistantFullTextScore(lowerText, position, lowerQuery, queryTerms, titleScore)
			candidates = append(candidates, readerAssistantFullTextCandidate{
				Episode:     episodeText.Episode,
				Text:        episodeText.Text,
				ContentEtag: episodeText.ContentEtag,
				Number:      number,
				Position:    position,
				MatchLength: readerAssistantMatchLengthAt(lowerText, position, lowerQuery, queryTerms),
				Score:       score,
			})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Score == candidates[j].Score {
			if candidates[i].Number == candidates[j].Number {
				return candidates[i].Position < candidates[j].Position
			}
			return candidates[i].Number < candidates[j].Number
		}
		return candidates[i].Score > candidates[j].Score
	})
	candidateCount := len(candidates)
	matchedEpisodeCount, firstMatchedEpisodeNumber, lastMatchedEpisodeNumber := readerAssistantFullTextDistribution(candidates)
	topMatchesTruncated := candidateCount > maxResults
	topCandidates := candidates
	if topMatchesTruncated {
		topCandidates = topCandidates[:maxResults]
	}
	coverageCandidates := readerAssistantCoverageFullTextCandidates(candidates, topCandidates, readerAssistantFullTextCoverageBuckets)
	selectedCandidates := append([]readerAssistantFullTextSelectedCandidate{}, readerAssistantSelectedFullTextCandidates(topCandidates, "top_score")...)
	selectedCandidates = append(selectedCandidates, readerAssistantSelectedFullTextCandidates(coverageCandidates, "coverage")...)
	matches := make([]map[string]any, 0, len(selectedCandidates))
	topMatches := make([]map[string]any, 0, len(topCandidates))
	coverageMatches := make([]map[string]any, 0, len(coverageCandidates))
	for index, selected := range selectedCandidates {
		candidate := selected.Candidate
		hitID := fmt.Sprintf("s%d_h%03d", searchOrdinal, index+1)
		registry.Hits[hitID] = readerAssistantSearchHit{
			NovelID:         contextInfo.NovelID,
			MaxEpisodeIndex: contextInfo.BoundaryIndex(),
			EpisodeIndex:    candidate.Episode.EpisodeIndex,
			EpisodeNumber:   candidate.Number,
			Title:           candidate.Episode.Title,
			Position:        candidate.Position,
			MatchLength:     candidate.MatchLength,
			Query:           query,
			ContentEtag:     candidate.ContentEtag,
		}
		match := map[string]any{
			"hitId":           hitID,
			"episode":         episodeReference(candidate.Episode),
			"episodeIndex":    candidate.Episode.EpisodeIndex,
			"episodeNumber":   candidate.Number,
			"title":           candidate.Episode.Title,
			"position":        candidate.Position,
			"snippet":         SnippetAround(candidate.Text, candidate.Position, candidate.MatchLength, 170),
			"score":           candidate.Score,
			"selectionReason": selected.SelectionReason,
		}
		matches = append(matches, match)
		if selected.SelectionReason == "coverage" {
			coverageMatches = append(coverageMatches, match)
		} else {
			topMatches = append(topMatches, match)
		}
	}
	omittedCandidateCount := maxInt(0, candidateCount-len(matches))
	truncated := omittedCandidateCount > 0
	metadata := map[string]any{
		"returnedCount":             len(matches),
		"candidateCount":            candidateCount,
		"matchedEpisodeCount":       matchedEpisodeCount,
		"firstMatchedEpisodeNumber": firstMatchedEpisodeNumber,
		"lastMatchedEpisodeNumber":  lastMatchedEpisodeNumber,
		"topMatchesTruncated":       topMatchesTruncated,
		"omittedCandidateCount":     omittedCandidateCount,
		"truncated":                 truncated,
		"elapsedMs":                 time.Since(startedAt).Milliseconds(),
		"cacheHitCount":             stats.CacheHitCount,
		"cacheMissCount":            stats.CacheMissCount,
		"cacheDisabledCount":        stats.CacheDisabledCount,
		"cacheErrorCount":           stats.CacheErrorCount,
		"memoryCacheHitCount":       stats.MemoryCacheHitCount,
		"loadedEpisodeCount":        stats.LoadedEpisodeCount,
		"failedEpisodeCount":        stats.FailedEpisodeCount,
	}
	return map[string]any{
		"query":                     query,
		"maxEpisodeIndex":           contextInfo.BoundaryIndex(),
		"startEpisodeNumber":        startNumber,
		"endEpisodeNumber":          endNumber,
		"searchedEpisodeCount":      maxInt(0, endNumber-startNumber+1),
		"maxResults":                maxResults,
		"returnedCount":             len(matches),
		"candidateCount":            candidateCount,
		"matchedEpisodeCount":       matchedEpisodeCount,
		"firstMatchedEpisodeNumber": firstMatchedEpisodeNumber,
		"lastMatchedEpisodeNumber":  lastMatchedEpisodeNumber,
		"topMatchesTruncated":       topMatchesTruncated,
		"omittedCandidateCount":     omittedCandidateCount,
		"truncated":                 truncated,
		"matches":                   matches,
		"topMatches":                topMatches,
		"coverageMatches":           coverageMatches,
		"metadata":                  metadata,
	}
}

type readerAssistantFullTextSearchStats struct {
	CacheHitCount       int
	CacheMissCount      int
	CacheDisabledCount  int
	CacheErrorCount     int
	MemoryCacheHitCount int
	LoadedEpisodeCount  int
	FailedEpisodeCount  int
}

type readerAssistantFullTextCandidate struct {
	Episode     *library.EpisodeResponse
	Text        string
	ContentEtag string
	Number      int
	Position    int
	MatchLength int
	Score       float64
}

type readerAssistantFullTextSelectedCandidate struct {
	Candidate       readerAssistantFullTextCandidate
	SelectionReason string
}

func readerAssistantSelectedFullTextCandidates(candidates []readerAssistantFullTextCandidate, reason string) []readerAssistantFullTextSelectedCandidate {
	selected := make([]readerAssistantFullTextSelectedCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		selected = append(selected, readerAssistantFullTextSelectedCandidate{
			Candidate:       candidate,
			SelectionReason: reason,
		})
	}
	return selected
}

func readerAssistantFullTextDistribution(candidates []readerAssistantFullTextCandidate) (int, any, any) {
	first, last, ok := readerAssistantFullTextEpisodeBounds(candidates)
	if !ok {
		return 0, nil, nil
	}
	seenEpisodes := map[int]bool{}
	for _, candidate := range candidates {
		seenEpisodes[candidate.Number] = true
	}
	return len(seenEpisodes), first, last
}

func readerAssistantCoverageFullTextCandidates(candidates []readerAssistantFullTextCandidate, topCandidates []readerAssistantFullTextCandidate, bucketCount int) []readerAssistantFullTextCandidate {
	if len(candidates) == 0 || bucketCount <= 0 {
		return nil
	}
	first, last, ok := readerAssistantFullTextEpisodeBounds(candidates)
	if !ok {
		return nil
	}
	episodeSpan := last - first + 1
	if episodeSpan < bucketCount {
		bucketCount = episodeSpan
	}
	if bucketCount <= 0 {
		return nil
	}
	topKeys := map[string]bool{}
	for _, candidate := range topCandidates {
		topKeys[readerAssistantFullTextCandidateKey(candidate)] = true
	}
	coverage := []readerAssistantFullTextCandidate{}
	coverageKeys := map[string]bool{}
	for bucket := 0; bucket < bucketCount; bucket++ {
		bucketStart := first + (episodeSpan*bucket)/bucketCount
		bucketEnd := first + (episodeSpan*(bucket+1))/bucketCount - 1
		var selected readerAssistantFullTextCandidate
		found := false
		for _, candidate := range candidates {
			if candidate.Number < bucketStart || candidate.Number > bucketEnd {
				continue
			}
			key := readerAssistantFullTextCandidateKey(candidate)
			if topKeys[key] || coverageKeys[key] {
				continue
			}
			selected = candidate
			found = true
			break
		}
		if found {
			coverage = append(coverage, selected)
			coverageKeys[readerAssistantFullTextCandidateKey(selected)] = true
		}
	}
	return coverage
}

func readerAssistantFullTextEpisodeBounds(candidates []readerAssistantFullTextCandidate) (int, int, bool) {
	if len(candidates) == 0 {
		return 0, 0, false
	}
	first := candidates[0].Number
	last := candidates[0].Number
	for _, candidate := range candidates {
		if candidate.Number < first {
			first = candidate.Number
		}
		if candidate.Number > last {
			last = candidate.Number
		}
	}
	return first, last, true
}

func readerAssistantFullTextCandidateKey(candidate readerAssistantFullTextCandidate) string {
	episodeIndex := ""
	if candidate.Episode != nil {
		episodeIndex = candidate.Episode.EpisodeIndex
	}
	return fmt.Sprintf("%s:%d", episodeIndex, candidate.Position)
}

func (s *Service) loadPassagesResult(ctx context.Context, contextInfo Context, hitIDs []string, contextChars int) ToolResult {
	if contextInfo.HitRegistry == nil {
		return readerAssistantToolRecovery("load_passages", errors.New("search_full_text must be called before load_passages."))
	}
	passages := []map[string]any{}
	for _, hitID := range hitIDs {
		hit, ok := contextInfo.HitRegistry.Hits[hitID]
		if !ok {
			return readerAssistantToolRecovery("load_passages", errors.New("hitId was not found in this reader-assistant run. Run search_full_text again and use the returned hitId."))
		}
		if hit.NovelID != contextInfo.NovelID || hit.MaxEpisodeIndex != contextInfo.BoundaryIndex() || !readerAssistantEpisodeVisible(contextInfo, hit.EpisodeIndex) {
			return readerAssistantToolRecovery("load_passages", errors.New("hitId is outside the current reader context or spoiler boundary."))
		}
		episodeText := s.readerAssistantEpisodeText(ctx, contextInfo.NovelID, hit.EpisodeIndex, contextInfo.HitRegistry)
		if episodeText == nil || episodeText.Episode == nil {
			return readerAssistantToolRecovery("load_passages", errors.New("hit episode could not be loaded."))
		}
		if hit.ContentEtag != "" && episodeText.ContentEtag != "" && hit.ContentEtag != episodeText.ContentEtag {
			return readerAssistantToolRecovery("load_passages", errors.New("hit episode content changed after search. Run search_full_text again."))
		}
		start, end := readerAssistantPassageRange(episodeText.Text, hit.Position, hit.MatchLength, contextChars)
		passages = append(passages, map[string]any{
			"hitId":           hitID,
			"episode":         episodeReference(episodeText.Episode),
			"episodeIndex":    hit.EpisodeIndex,
			"episodeNumber":   hit.EpisodeNumber,
			"title":           hit.Title,
			"position":        hit.Position,
			"range":           map[string]any{"start": start, "end": end},
			"text":            substringRunes(episodeText.Text, start, end),
			"truncatedBefore": start > 0,
			"truncatedAfter":  end < len([]rune(episodeText.Text)),
		})
	}
	return ToolResult{Name: "load_passages", Result: map[string]any{"passages": passages, "contextChars": contextChars}}
}

func (s *Service) summarizeEpisodeRangeResult(ctx context.Context, novelID string, tocEpisodes []library.TocEpisodeSummary, startNumber int, endNumber int, summaryPurpose string, summaryFocus any) map[string]any {
	if len(tocEpisodes) == 0 || endNumber < startNumber {
		return nil
	}
	summaries := []string{}
	for number := startNumber; number <= endNumber && len(summaries) < 20; number++ {
		episode, _ := s.Episode(ctx, novelID, tocEpisodes[number-1].EpisodeIndex)
		if episode == nil {
			continue
		}
		text := TruncateRunes(BodyText(episode.ReaderDocument), 180)
		if text != "" {
			summaries = append(summaries, episode.Title+": "+text)
		}
	}
	if summaryPurpose == "" {
		summaryPurpose = "custom"
	}
	return map[string]any{
		"status":              "ready",
		"summaryPurpose":      summaryPurpose,
		"summaryFocus":        summaryFocus,
		"startEpisodeNumber":  startNumber,
		"endEpisodeNumber":    endNumber,
		"sourceEpisodeCount":  len(summaries),
		"summary":             strings.Join(summaries, "\n"),
		"generatedBy":         "local",
		"spoilerBoundaryNote": "現在話より先の本文は参照していません。",
	}
}

func readerAssistantSummaryPurpose(value any) string {
	text, _ := value.(string)
	switch strings.TrimSpace(text) {
	case "plot", "character_relationships", "reader_resume", "custom":
		return strings.TrimSpace(text)
	default:
		return "custom"
	}
}

func readerAssistantSummaryFocus(value any) any {
	text, _ := value.(string)
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	return TruncateRunes(text, 400)
}

func (s *Service) Episode(ctx context.Context, novelID string, episodeIndex string) (*library.EpisodeResponse, error) {
	if s == nil || s.Library == nil {
		return nil, nil
	}
	ep, err := s.Library.GetEpisode(ctx, novelID, episodeIndex)
	if ep != nil && ep.Kind != "" && ep.Kind != "body" {
		return nil, err
	}
	return ep, err
}

func episodeReference(episode *library.EpisodeResponse) map[string]any {
	if episode == nil {
		return nil
	}
	return map[string]any{
		"episodeIndex": episode.EpisodeIndex,
		"title":        episode.Title,
		"chapter":      episode.Chapter,
		"subchapter":   episode.Subchapter,
	}
}

func NewHitRegistry() *HitRegistry {
	return &HitRegistry{
		Hits:  map[string]readerAssistantSearchHit{},
		Texts: map[string]readerAssistantEpisodeText{},
	}
}

func (s *Service) readerAssistantEpisodeText(ctx context.Context, novelID string, episodeIndex string, registry *HitRegistry) *readerAssistantEpisodeText {
	if registry != nil {
		if cached, ok := registry.Texts[episodeIndex]; ok {
			return &cached
		}
	}
	return s.readerAssistantFreshEpisodeText(ctx, novelID, episodeIndex, registry)
}

func (s *Service) readerAssistantFullTextCacheEntries(ctx context.Context, contextInfo Context, startNumber int, endNumber int, stats *readerAssistantFullTextSearchStats) (map[readertextcache.Key]readertextcache.Entry, bool) {
	if s == nil || s.textCache == nil {
		return nil, false
	}
	keys := make([]readertextcache.LookupKey, 0, maxInt(0, endNumber-startNumber+1))
	for number := startNumber; number <= endNumber; number++ {
		if number < 1 || number > len(contextInfo.TocEpisodes) {
			continue
		}
		summary := contextInfo.TocEpisodes[number-1]
		if strings.TrimSpace(summary.ContentEtag) == "" {
			continue
		}
		keys = append(keys, readertextcache.LookupKey{EpisodeIndex: summary.EpisodeIndex, ContentEtag: summary.ContentEtag})
	}
	entries, err := s.textCache.GetMany(ctx, contextInfo.NovelID, keys)
	if err != nil {
		log.Printf("viewer-api-go: reader assistant text cache lookup failed: novelID=%s err=%v", contextInfo.NovelID, err)
		if stats != nil {
			stats.CacheErrorCount++
		}
		return nil, false
	}
	return entries, true
}

func (s *Service) readerAssistantEpisodeTextForSearch(ctx context.Context, novelID string, summary library.TocEpisodeSummary, registry *HitRegistry, cachedTexts map[readertextcache.Key]readertextcache.Entry, cacheUsable bool, stats *readerAssistantFullTextSearchStats) *readerAssistantEpisodeText {
	if summary.Kind != "" && summary.Kind != "body" {
		return nil
	}
	if registry != nil {
		if cached, ok := registry.Texts[summary.EpisodeIndex]; ok && readerAssistantTextMatchesETag(cached, summary.ContentEtag) {
			if stats != nil {
				stats.MemoryCacheHitCount++
			}
			return &cached
		}
	}
	if cacheUsable && summary.ContentEtag != "" {
		entry, ok := cachedTexts[readertextcache.Key{EpisodeIndex: summary.EpisodeIndex, ContentEtag: summary.ContentEtag}]
		if ok {
			if stats != nil {
				stats.CacheHitCount++
				stats.LoadedEpisodeCount++
			}
			result := readerAssistantEpisodeText{
				Episode:     readerAssistantEpisodeFromTocSummary(novelID, summary, entry),
				Text:        entry.Text,
				ContentEtag: summary.ContentEtag,
			}
			if registry != nil {
				registry.Texts[summary.EpisodeIndex] = result
			}
			return &result
		}
		if stats != nil {
			stats.CacheMissCount++
		}
	} else if stats != nil {
		stats.CacheDisabledCount++
	}
	result := s.readerAssistantFreshEpisodeTextWithCache(ctx, novelID, summary.EpisodeIndex, registry, summary.ContentEtag != "")
	if result == nil {
		if stats != nil {
			stats.FailedEpisodeCount++
		}
		return nil
	}
	if stats != nil {
		stats.LoadedEpisodeCount++
	}
	return result
}

func (s *Service) readerAssistantFreshEpisodeText(ctx context.Context, novelID string, episodeIndex string, registry *HitRegistry) *readerAssistantEpisodeText {
	return s.readerAssistantFreshEpisodeTextWithCache(ctx, novelID, episodeIndex, registry, true)
}

func (s *Service) readerAssistantFreshEpisodeTextWithCache(ctx context.Context, novelID string, episodeIndex string, registry *HitRegistry, saveCache bool) *readerAssistantEpisodeText {
	episode, _ := s.Episode(ctx, novelID, episodeIndex)
	if episode == nil {
		return nil
	}
	text := BodyText(episode.ReaderDocument)
	result := readerAssistantEpisodeText{
		Episode:     episode,
		Text:        text,
		ContentEtag: episode.ContentEtag,
	}
	if saveCache && s != nil && s.textCache != nil {
		_ = s.textCache.Save(ctx, novelID, episodeIndex, episode.ContentEtag, text)
	}
	if registry != nil {
		registry.Texts[episodeIndex] = result
	}
	return &result
}

func readerAssistantTextMatchesETag(text readerAssistantEpisodeText, contentEtag string) bool {
	return contentEtag == "" || text.ContentEtag == contentEtag
}

func readerAssistantEpisodeFromTocSummary(novelID string, summary library.TocEpisodeSummary, entry readertextcache.Entry) *library.EpisodeResponse {
	plainTextLength := entry.PlainTextLength
	if plainTextLength == 0 && entry.Text != "" {
		plainTextLength = len([]rune(entry.Text))
	}
	return &library.EpisodeResponse{
		NovelID:         novelID,
		EpisodeIndex:    summary.EpisodeIndex,
		Title:           summary.Title,
		Chapter:         summary.Chapter,
		Subchapter:      summary.Subchapter,
		SourceURL:       summary.SourceURL,
		PlainTextLength: plainTextLength,
		UpdatedAt:       summary.UpdatedAt,
		ContentEtag:     summary.ContentEtag,
	}
}

func resolveReaderAssistantFullTextSearchRange(contextInfo Context, args map[string]any) (int, int, error) {
	maxNumber := contextInfo.BoundaryNumber()
	if maxNumber == 0 {
		return 1, 1, errors.New("current episode was not found in the table of contents.")
	}
	startNumber, err := readerAssistantEpisodeNumberArg(args["startEpisodeNumber"], 1, maxNumber)
	if err != nil {
		return 0, 0, err
	}
	endNumber, err := readerAssistantEpisodeNumberArg(args["endEpisodeNumber"], maxNumber, maxNumber)
	if err != nil {
		return 0, 0, err
	}
	if startNumber > endNumber {
		return 0, 0, errors.New("startEpisodeNumber must be less than or equal to endEpisodeNumber.")
	}
	return startNumber, endNumber, nil
}

func readerAssistantMaxResultsArg(value any) (int, error) {
	if value == nil {
		return readerAssistantDefaultFullTextResults, nil
	}
	number, err := readerAssistantPositiveIntArg(value, "maxResults")
	if err != nil {
		return 0, err
	}
	if number > readerAssistantMaxFullTextResults {
		return 0, errors.New("maxResults must be 50 or fewer.")
	}
	return number, nil
}

func readerAssistantContextCharsArg(value any) (int, error) {
	if value == nil {
		return readerAssistantDefaultPassageChars, nil
	}
	number, err := readerAssistantPositiveIntArg(value, "contextChars")
	if err != nil {
		return 0, err
	}
	if number > readerAssistantMaxPassageChars {
		return 0, errors.New("contextChars must be 4000 or fewer.")
	}
	return number, nil
}

func FullTextQueryArg(value string) (string, error) {
	query := strings.TrimSpace(value)
	if query == "" {
		return "", errors.New("query is required.")
	}
	if len([]rune(query)) > readerAssistantMaxFullTextQueryRunes {
		return "", fmt.Errorf("query must be %d characters or fewer. Use a concrete name or term.", readerAssistantMaxFullTextQueryRunes)
	}
	if readerAssistantSearchTermCount(query) > readerAssistantMaxFullTextTerms {
		return "", fmt.Errorf("query must contain %d terms or fewer. Use a concrete name or term.", readerAssistantMaxFullTextTerms)
	}
	return query, nil
}

func readerAssistantPositiveIntArg(value any, name string) (int, error) {
	var number int
	switch typed := value.(type) {
	case float64:
		if typed != float64(int(typed)) {
			return 0, errors.New(name + " must be an integer.")
		}
		number = int(typed)
	case int:
		number = typed
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(typed))
		if err != nil {
			return 0, errors.New(name + " must be an integer.")
		}
		number = parsed
	default:
		return 0, errors.New(name + " must be an integer.")
	}
	if number < 1 {
		return 0, errors.New(name + " must be positive.")
	}
	return number, nil
}

func readerAssistantHitIDsArg(value any) ([]string, error) {
	items, ok := value.([]any)
	if !ok || len(items) == 0 {
		return nil, errors.New("hitIds must be a non-empty array.")
	}
	if len(items) > readerAssistantMaxPassageHitIDs {
		return nil, errors.New("hitIds must contain 5 or fewer items.")
	}
	result := []string{}
	seen := map[string]bool{}
	for _, item := range items {
		hitID, _ := item.(string)
		hitID = strings.TrimSpace(hitID)
		if hitID == "" {
			return nil, errors.New("hitIds must contain only non-empty strings.")
		}
		if seen[hitID] {
			continue
		}
		seen[hitID] = true
		result = append(result, hitID)
	}
	if len(result) == 0 {
		return nil, errors.New("hitIds must be a non-empty array.")
	}
	return result, nil
}

func readerAssistantSearchTerms(lowerQuery string) []string {
	fields := strings.Fields(lowerQuery)
	terms := []string{}
	seen := map[string]bool{}
	for _, field := range fields {
		field = strings.TrimSpace(field)
		if field == "" || seen[field] {
			continue
		}
		seen[field] = true
		terms = append(terms, field)
		if len(terms) >= readerAssistantMaxFullTextTerms {
			break
		}
	}
	if len(terms) == 0 && strings.TrimSpace(lowerQuery) != "" {
		terms = append(terms, strings.TrimSpace(lowerQuery))
	}
	return terms
}

func readerAssistantSearchTermCount(query string) int {
	fields := strings.Fields(query)
	seen := map[string]bool{}
	count := 0
	for _, field := range fields {
		field = strings.TrimSpace(field)
		if field == "" || seen[field] {
			continue
		}
		seen[field] = true
		count++
	}
	if count == 0 && strings.TrimSpace(query) != "" {
		return 1
	}
	return count
}

func readerAssistantFindQueryPositions(lowerText string, lowerQuery string, terms []string, maxPerEpisode int) []int {
	positions := []int{}
	totalLimit := maxPerEpisode
	if len(terms) > 1 {
		totalLimit = maxPerEpisode * len(terms)
	}
	addPositions := func(needle string, limit int) {
		if needle == "" {
			return
		}
		searchFrom := 0
		added := 0
		for added < limit && len(positions) < totalLimit && searchFrom < len(lowerText) {
			bytePosition := strings.Index(lowerText[searchFrom:], needle)
			if bytePosition < 0 {
				return
			}
			position := RuneOffsetForByteIndex(lowerText, searchFrom+bytePosition)
			if !intSliceContains(positions, position) {
				positions = append(positions, position)
				added++
			}
			searchFrom += bytePosition + len(needle)
		}
	}
	addPositions(lowerQuery, maxPerEpisode)
	if len(positions) < totalLimit {
		for _, term := range terms {
			addPositions(term, maxPerEpisode)
			if len(positions) >= totalLimit {
				break
			}
		}
	}
	sort.Ints(positions)
	return positions
}

func readerAssistantTitleScore(titleText string, lowerQuery string, terms []string) float64 {
	score := 0.0
	if strings.Contains(titleText, lowerQuery) {
		score += 6
	}
	for _, term := range terms {
		if strings.Contains(titleText, term) {
			score += 1.5
		}
	}
	return score
}

func readerAssistantFullTextScore(lowerText string, position int, lowerQuery string, terms []string, titleScore float64) float64 {
	score := 1.0 + titleScore
	if lowerQuery != "" {
		bytePosition := byteIndexForRuneOffset(lowerText, position)
		if bytePosition >= 0 && strings.HasPrefix(lowerText[bytePosition:], lowerQuery) {
			score += 10
		}
	}
	window := strings.ToLower(substringRunes(lowerText, maxInt(0, position-240), position+240))
	matchedTerms := 0
	for _, term := range terms {
		if strings.Contains(window, term) {
			score += 2
			matchedTerms++
		}
	}
	if len(terms) > 1 && matchedTerms == len(terms) {
		score += 4
	}
	if position < 800 {
		score += 0.5
	}
	return score
}

func readerAssistantMatchLengthAt(lowerText string, position int, lowerQuery string, terms []string) int {
	bytePosition := byteIndexForRuneOffset(lowerText, position)
	if bytePosition >= 0 && lowerQuery != "" && strings.HasPrefix(lowerText[bytePosition:], lowerQuery) {
		return len([]rune(lowerQuery))
	}
	for _, term := range terms {
		if bytePosition >= 0 && strings.HasPrefix(lowerText[bytePosition:], term) {
			return len([]rune(term))
		}
	}
	return 0
}

func readerAssistantPassageRange(text string, position int, matchLength int, contextChars int) (int, int) {
	runes := len([]rune(text))
	if runes == 0 {
		return 0, 0
	}
	if position < 0 {
		position = 0
	}
	if position > runes {
		position = runes
	}
	before := contextChars / 2
	after := contextChars - before
	endTarget := position + maxInt(matchLength, 1) + after
	start := position - before
	if start < 0 {
		endTarget -= start
		start = 0
	}
	if endTarget > runes {
		start -= endTarget - runes
		endTarget = runes
		if start < 0 {
			start = 0
		}
	}
	return start, endTarget
}

func substringRunes(text string, start int, end int) string {
	runes := []rune(text)
	if start < 0 {
		start = 0
	}
	if end < start {
		end = start
	}
	if start > len(runes) {
		start = len(runes)
	}
	if end > len(runes) {
		end = len(runes)
	}
	return string(runes[start:end])
}

func byteIndexForRuneOffset(text string, offset int) int {
	if offset < 0 {
		return -1
	}
	if offset == 0 {
		return 0
	}
	count := 0
	for index := range text {
		if count == offset {
			return index
		}
		count++
	}
	if count == offset {
		return len(text)
	}
	return -1
}

func intSliceContains(values []int, target int) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func resolveReaderAssistantEpisodeRange(contextInfo Context, args map[string]any) (int, int, error) {
	currentNumber := contextInfo.CurrentEpisodeNumber
	if currentNumber == 0 {
		currentNumber = EpisodeNumberByIndex(contextInfo.TocEpisodes, contextInfo.CurrentEpisodeIndex)
	}
	if currentNumber == 0 {
		return 1, 1, errors.New("current episode was not found in the table of contents.")
	}
	maxNumber := contextInfo.BoundaryNumber()
	if maxNumber == 0 {
		return 1, 1, errors.New("spoiler boundary episode was not found in the table of contents.")
	}
	hasStart := args["startEpisodeNumber"] != nil
	hasEnd := args["endEpisodeNumber"] != nil
	if contextInfo.RecentPreviousEpisodeCount > 0 && !hasStart && !hasEnd {
		endNumber := maxNumber
		startNumber := endNumber - contextInfo.RecentPreviousEpisodeCount + 1
		if startNumber < 1 {
			startNumber = 1
		}
		if endNumber-startNumber+1 > readerAssistantMaxEpisodeRangeCount {
			return 0, 0, fmtEpisodeRangeError(readerAssistantMaxEpisodeRangeCount)
		}
		return startNumber, endNumber, nil
	}

	defaultStart := maxNumber - readerAssistantMaxEpisodeRangeCount + 1
	if defaultStart < 1 {
		defaultStart = 1
	}
	if hasStart || hasEnd {
		defaultStart = 1
	}
	startNumber, err := readerAssistantEpisodeNumberArg(args["startEpisodeNumber"], defaultStart, maxNumber)
	if err != nil {
		return 0, 0, err
	}
	endNumber, err := readerAssistantEpisodeNumberArg(args["endEpisodeNumber"], maxNumber, maxNumber)
	if err != nil {
		return 0, 0, err
	}
	if startNumber > endNumber {
		return 0, 0, errors.New("startEpisodeNumber must be less than or equal to endEpisodeNumber.")
	}
	if endNumber-startNumber+1 > readerAssistantMaxEpisodeRangeCount {
		return 0, 0, fmtEpisodeRangeError(readerAssistantMaxEpisodeRangeCount)
	}
	return startNumber, endNumber, nil
}

func resolveReaderAssistantSearchRange(contextInfo Context, args map[string]any) (int, int, error) {
	maxNumber := contextInfo.BoundaryNumber()
	if maxNumber == 0 {
		return 1, 1, errors.New("current episode was not found in the table of contents.")
	}
	hasStart := args["startEpisodeNumber"] != nil
	hasEnd := args["endEpisodeNumber"] != nil
	defaultStart := maxNumber - readerAssistantMaxSearchEpisodeCount + 1
	if defaultStart < 1 {
		defaultStart = 1
	}
	if hasStart || hasEnd {
		defaultStart = 1
	}
	startNumber, err := readerAssistantEpisodeNumberArg(args["startEpisodeNumber"], defaultStart, maxNumber)
	if err != nil {
		return 0, 0, err
	}
	endNumber, err := readerAssistantEpisodeNumberArg(args["endEpisodeNumber"], maxNumber, maxNumber)
	if err != nil {
		return 0, 0, err
	}
	if startNumber > endNumber {
		return 0, 0, errors.New("startEpisodeNumber must be less than or equal to endEpisodeNumber.")
	}
	if endNumber-startNumber+1 > readerAssistantMaxSearchEpisodeCount {
		return 0, 0, errors.New("search range must be 50 episodes or fewer.")
	}
	return startNumber, endNumber, nil
}

func readerAssistantEpisodeNumberArg(value any, fallback int, maxNumber int) (int, error) {
	if value == nil {
		return fallback, nil
	}
	var number int
	switch typed := value.(type) {
	case float64:
		if typed != float64(int(typed)) {
			return 0, errors.New("episode number must be an integer.")
		}
		number = int(typed)
	case int:
		number = typed
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(typed))
		if err != nil {
			return 0, errors.New("episode number must be an integer.")
		}
		number = parsed
	default:
		return 0, errors.New("episode number must be an integer.")
	}
	if number < 1 || number > maxNumber {
		return 0, errors.New("episode number must be between 1 and the spoiler boundary episode number.")
	}
	return number, nil
}

func fmtEpisodeRangeError(maxCount int) error {
	return errors.New("episode range must be " + strconv.Itoa(maxCount) + " episodes or fewer.")
}

func readerAssistantEpisodeVisible(contextInfo Context, episodeIndex string) bool {
	targetNumber := EpisodeNumberByIndex(contextInfo.TocEpisodes, episodeIndex)
	if targetNumber == 0 {
		return false
	}
	maxNumber := contextInfo.BoundaryNumber()
	return maxNumber > 0 && targetNumber <= maxNumber
}

var readerAssistantRecentPattern = regexp.MustCompile(`直近\s*([0-9０-９]+)\s*話`)

func RecentPreviousEpisodeCount(message string) int {
	if regexp.MustCompile(`(?:現在|今(?:の|読んでいる)?|表示中)の?話?(?:も|を)?含`).MatchString(message) {
		return 0
	}
	match := readerAssistantRecentPattern.FindStringSubmatch(message)
	if len(match) < 2 {
		return 0
	}
	value, err := strconv.Atoi(toASCIIDigits(match[1]))
	if err != nil || value < 1 {
		return 0
	}
	return value
}

func toASCIIDigits(value string) string {
	return strings.Map(func(r rune) rune {
		if r >= '０' && r <= '９' {
			return r - '０' + '0'
		}
		return r
	}, value)
}

func EpisodeNumberByIndex(tocEpisodes []library.TocEpisodeSummary, episodeIndex string) int {
	for index, episode := range tocEpisodes {
		if episode.EpisodeIndex == episodeIndex {
			return index + 1
		}
	}
	return 0
}

func SnippetAround(text string, position int, matchLength int, limit int) string {
	runes := []rune(text)
	if len(runes) == 0 {
		return ""
	}
	if position > len(runes) {
		position = len(runes)
	}
	start := position - limit/2
	if start < 0 {
		start = 0
	}
	end := start + limit
	if end > len(runes) {
		end = len(runes)
	}
	return strings.TrimSpace(string(runes[start:end]))
}

func RuneOffsetForByteIndex(text string, byteIndex int) int {
	if byteIndex <= 0 {
		return 0
	}
	if byteIndex >= len(text) {
		return len([]rune(text))
	}
	return len([]rune(text[:byteIndex]))
}

func maxInt(left int, right int) int {
	if left > right {
		return left
	}
	return right
}

func TruncateRunes(value string, limit int) string {
	runes := []rune(strings.TrimSpace(value))
	if len(runes) <= limit {
		return string(runes)
	}
	return string(runes[:limit])
}

func BodyText(document library.ReaderDocument) string {
	return readertextcache.BodyText(document)
}

func (s *Service) Run(ctx context.Context, assistantContext Context, config ai.OpenRouterConfig, messages []ai.ChatMessage, streamSink StreamSink) (ai.ChatResult, []map[string]any, []map[string]any, error) {
	result, requests, results, _, err := runAssistantAgentLoop(ctx, config, messages, agentOptions{
		tools: Definitions(), maxTurns: readerAssistantMaxAgentTurns, maxTools: -1,
		execute: func(ctx context.Context, name, arguments string) ToolResult {
			return s.ExecuteTool(ctx, assistantContext, name, arguments)
		},
	}, streamSink)
	return result, requests, results, err
}
