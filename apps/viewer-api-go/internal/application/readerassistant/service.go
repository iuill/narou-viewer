package readerassistant

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/application/airuntime"
	"narou-viewer/apps/viewer-api-go/internal/application/readertools"
	"narou-viewer/apps/viewer-api-go/internal/library"
)

type Service struct {
	Tools       *readertools.Service
	usageDBPath string
}

func NewService(tools *readertools.Service, usageDBPath string) *Service {
	return &Service{Tools: tools, usageDBPath: usageDBPath}
}

type Request struct {
	NovelID                     string
	CurrentEpisodeIndex         string
	SpoilerBoundaryEpisodeIndex string
	ReaderPosition              int
	Message                     string
	History                     []map[string]string
}

func (s *Service) Respond(ctx context.Context, request Request, streamSink readertools.StreamSink) (map[string]any, error) {
	if s == nil {
		return nil, ErrUnavailable
	}
	spoilerBoundaryEpisodeIndex := request.SpoilerBoundaryEpisodeIndex
	if spoilerBoundaryEpisodeIndex == "" {
		spoilerBoundaryEpisodeIndex = request.CurrentEpisodeIndex
	}
	return s.readerAssistantResponse(ctx, request.NovelID, request.CurrentEpisodeIndex, spoilerBoundaryEpisodeIndex, request.ReaderPosition, request.Message, request.History, streamSink)
}

var ErrUnavailable = errReaderAssistantUnavailable

var errReaderAssistantUnavailable = errors.New("読書AIはLLM連携が未設定のため利用できません。AI機能の設定でOpenRouter APIキーとモデルを設定してください。")

func (s *Service) readerAssistantResponse(ctx context.Context, novelID string, currentEpisodeIndex string, spoilerBoundaryEpisodeIndex string, readerPosition int, message string, history []map[string]string, streamSink readertools.StreamSink) (map[string]any, error) {
	runID := "go-reader-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	startedAt := ai.NowISO()
	novelTitle := ""
	episodeTitle := currentEpisodeIndex
	var currentEpisodeRef map[string]any
	excerpt := ""
	var tocEpisodes []library.TocEpisodeSummary
	if s.Tools.Library != nil {
		if toc, err := s.Tools.Library.GetToc(ctx, novelID); err == nil && toc != nil {
			novelTitle = toc.Title
			tocEpisodes = toc.Episodes
		}
		if episode, err := s.Tools.Episode(ctx, novelID, currentEpisodeIndex); err == nil && episode != nil {
			episodeTitle = episode.Title
			currentEpisodeRef = map[string]any{
				"episodeIndex": episode.EpisodeIndex,
				"title":        episode.Title,
				"chapter":      episode.Chapter,
				"subchapter":   episode.Subchapter,
			}
			excerpt = readertools.SnippetAround(readertools.BodyText(episode.ReaderDocument), readerPosition, 0, 800)
		}
	}
	if currentEpisodeRef == nil {
		currentEpisodeRef = map[string]any{
			"episodeIndex": currentEpisodeIndex,
			"title":        episodeTitle,
			"chapter":      nil,
			"subchapter":   nil,
		}
	}
	config, err := s.Tools.ResolveConfig()
	if err != nil {
		return nil, err
	}
	if config == nil {
		return nil, errReaderAssistantUnavailable
	}
	modelID := stringPtrOrNil(config.ModelID)
	profileID := stringPtrOrNil(config.ProfileID)
	profileLabel := stringPtrOrNil(config.ProfileLabel)
	assistantContext := readertools.Context{
		NovelID:                      novelID,
		NovelTitle:                   novelTitle,
		CurrentEpisodeIndex:          currentEpisodeIndex,
		CurrentEpisodeNumber:         readertools.EpisodeNumberByIndex(tocEpisodes, currentEpisodeIndex),
		SpoilerBoundaryEpisodeIndex:  spoilerBoundaryEpisodeIndex,
		SpoilerBoundaryEpisodeNumber: readertools.EpisodeNumberByIndex(tocEpisodes, spoilerBoundaryEpisodeIndex),
		CurrentEpisodeRef:            currentEpisodeRef,
		CurrentExcerpt:               excerpt,
		CurrentPosition:              readerPosition,
		Message:                      strings.TrimSpace(message),
		History:                      history,
		TocEpisodes:                  tocEpisodes,
		RecentPreviousEpisodeCount:   readertools.RecentPreviousEpisodeCount(message),
		HitRegistry:                  readertools.NewHitRegistry(),
	}
	openRouterConfig := airuntime.ChatConfig(config)

	reasoningRequest, err := ai.ResolveOpenRouterReasoningRequest(openRouterConfig)
	if err != nil {
		return nil, err
	}
	result, toolRequests, toolResults, err := s.runReaderAssistantAgentLoop(ctx, assistantContext, openRouterConfig, streamSink)
	if err != nil {
		_ = s.recordReaderAssistantUsage(readerAssistantUsageInput{
			RunID:                        runID,
			Status:                       "failed",
			StartedAt:                    startedAt,
			NovelID:                      novelID,
			NovelTitle:                   novelTitle,
			CurrentEpisodeIndex:          currentEpisodeIndex,
			CurrentEpisodeNumber:         assistantContext.CurrentEpisodeNumber,
			SpoilerBoundaryEpisodeIndex:  spoilerBoundaryEpisodeIndex,
			SpoilerBoundaryEpisodeNumber: assistantContext.SpoilerBoundaryEpisodeNumber,
			CurrentPosition:              assistantContext.CurrentPosition,
			Answer:                       "",
			Message:                      message,
			History:                      history,
			GenerationMode:               "remote",
			ModelID:                      modelID,
			ProfileID:                    profileID,
			ProfileLabel:                 profileLabel,
			Reasoning:                    &reasoningRequest,
			ToolRequests:                 toolRequests,
			ToolResults:                  toolResults,
			RecentPreviousEpisodeCount:   assistantContext.RecentPreviousEpisodeCount,
			Cost:                         result.Cost,
			InputTokens:                  result.InputTokens,
			OutputTokens:                 result.OutputTokens,
			ErrorMessage:                 err.Error(),
		})
		return nil, err
	}
	answer := result.Answer
	inputTokens := result.InputTokens
	outputTokens := result.OutputTokens
	if inputTokens == 0 {
		inputTokens = ai.EstimateTokenCount(message)
	}
	if outputTokens == 0 {
		outputTokens = ai.EstimateTokenCount(answer)
	}
	if err := s.recordReaderAssistantUsage(readerAssistantUsageInput{
		RunID:                        runID,
		Status:                       "completed",
		StartedAt:                    startedAt,
		NovelID:                      novelID,
		NovelTitle:                   novelTitle,
		CurrentEpisodeIndex:          currentEpisodeIndex,
		CurrentEpisodeNumber:         assistantContext.CurrentEpisodeNumber,
		SpoilerBoundaryEpisodeIndex:  spoilerBoundaryEpisodeIndex,
		SpoilerBoundaryEpisodeNumber: assistantContext.SpoilerBoundaryEpisodeNumber,
		CurrentPosition:              assistantContext.CurrentPosition,
		Answer:                       answer,
		Message:                      message,
		History:                      history,
		GenerationMode:               "remote",
		ModelID:                      modelID,
		ProfileID:                    profileID,
		ProfileLabel:                 profileLabel,
		Reasoning:                    &reasoningRequest,
		Cost:                         result.Cost,
		InputTokens:                  inputTokens,
		OutputTokens:                 outputTokens,
		ToolRequests:                 toolRequests,
		ToolResults:                  toolResults,
		RecentPreviousEpisodeCount:   assistantContext.RecentPreviousEpisodeCount,
	}); err != nil {
		runID = ""
	}
	var runIDValue any = runID
	if runID == "" {
		runIDValue = nil
	}
	return map[string]any{
		"answer":              answer,
		"novelId":             novelID,
		"currentEpisodeIndex": currentEpisodeIndex,
		"maxEpisodeIndex":     spoilerBoundaryEpisodeIndex,
		"runId":               runIDValue,
		"toolRequests":        toolRequests,
		"toolResults":         toolResults,
		"generationMode":      "remote",
		"reasoning":           reasoningRequest,
	}, nil
}

type readerAssistantUsageInput struct {
	RunID                        string
	Status                       string
	StartedAt                    string
	NovelID                      string
	NovelTitle                   string
	CurrentEpisodeIndex          string
	CurrentEpisodeNumber         int
	SpoilerBoundaryEpisodeIndex  string
	SpoilerBoundaryEpisodeNumber int
	CurrentPosition              int
	Answer                       string
	Message                      string
	History                      []map[string]string
	GenerationMode               string
	ModelID                      *string
	ProfileID                    *string
	ProfileLabel                 *string
	Reasoning                    *ai.OpenRouterReasoningRequest
	InputTokens                  int
	Cost                         float64
	OutputTokens                 int
	ToolRequests                 []map[string]any
	ToolResults                  []map[string]any
	RecentPreviousEpisodeCount   int
	ErrorMessage                 string
}

func (s *Service) recordReaderAssistantUsage(input readerAssistantUsageInput) error {
	if s == nil {
		return nil
	}
	startedAt := input.StartedAt
	if startedAt == "" {
		startedAt = ai.NowISO()
	}
	finishedAt := ai.NowISO()
	novelTitlePtr := stringPtrOrNil(input.NovelTitle)
	currentEpisodeIndexPtr := &input.CurrentEpisodeIndex
	totalTokens := input.InputTokens + input.OutputTokens
	requests := readerAssistantUsageRequests(input.ToolRequests, input.InputTokens, input.OutputTokens)
	requests[len(requests)-1].Cost = input.Cost
	var errorMessage *string
	if strings.TrimSpace(input.ErrorMessage) != "" {
		errorMessage = stringPtrOrNil(input.ErrorMessage)
	}
	return airuntime.SaveUsage(s.usageDBPath, ai.UsageRun{
		RunID:               input.RunID,
		Feature:             ai.FeatureReaderAssistant,
		WorkflowName:        "reader-ai-assistant",
		Status:              firstNonEmptyString(input.Status, "completed"),
		StartedAt:           startedAt,
		FinishedAt:          finishedAt,
		ElapsedMs:           elapsedMsBetweenISO(startedAt, finishedAt),
		NovelID:             &input.NovelID,
		NovelTitle:          novelTitlePtr,
		CurrentEpisodeIndex: currentEpisodeIndexPtr,
		ModelID:             input.ModelID,
		ProfileID:           input.ProfileID,
		ProfileLabel:        input.ProfileLabel,
		GenerationMode:      input.GenerationMode,
		AnswerChars:         len([]rune(input.Answer)),
		RequestCount:        len(requests),

		ToolCallCount:   len(input.ToolRequests),
		ToolResultCount: len(input.ToolResults),
		ErrorMessage:    errorMessage,
		Requests:        requests,
		Snapshot:        readerAssistantUsageSnapshot(input, requests),
	}, ai.ChatResult{InputTokens: input.InputTokens, OutputTokens: input.OutputTokens, TotalTokens: totalTokens, Cost: input.Cost})
}

func readerAssistantUsageSnapshot(input readerAssistantUsageInput, requests []ai.UsageRequest) map[string]any {
	recentRangeEndNumber := input.SpoilerBoundaryEpisodeNumber
	if recentRangeEndNumber == 0 {
		recentRangeEndNumber = input.CurrentEpisodeNumber
	}
	return map[string]any{
		"readingContext": map[string]any{
			"novelId":                      input.NovelID,
			"novelTitle":                   input.NovelTitle,
			"currentEpisodeIndex":          input.CurrentEpisodeIndex,
			"currentEpisodeNumber":         input.CurrentEpisodeNumber,
			"spoilerBoundaryEpisodeIndex":  input.SpoilerBoundaryEpisodeIndex,
			"spoilerBoundaryEpisodeNumber": input.SpoilerBoundaryEpisodeNumber,
			"currentPosition":              input.CurrentPosition,
			"maxEpisodeIndex":              input.SpoilerBoundaryEpisodeIndex,
			"recentPreviousEpisodeCount":   input.RecentPreviousEpisodeCount,
			"recentPreviousRange":          readerAssistantUsageRecentPreviousRange(recentRangeEndNumber, input.RecentPreviousEpisodeCount),
		},
		"conversation": map[string]any{
			"historyCount": len(input.History),
			"messageChars": len([]rune(input.Message)),
			"answerChars":  len([]rune(input.Answer)),
		},
		"toolCalls":     readerAssistantToolUsageSnapshot(input.ToolRequests),
		"toolRequests":  sanitizeReaderAssistantSnapshotValue(input.ToolRequests),
		"toolResults":   sanitizeReaderAssistantSnapshotValue(input.ToolResults),
		"usageRequests": requests,
		"mode":          input.GenerationMode,
		"reasoning":     input.Reasoning,
	}
}

func readerAssistantUsageRecentPreviousRange(endNumber int, count int) map[string]any {
	if endNumber < 1 || count <= 0 {
		return nil
	}
	startNumber := endNumber - count + 1
	if startNumber < 1 {
		startNumber = 1
	}
	return map[string]any{
		"startEpisodeNumber": startNumber,
		"endEpisodeNumber":   endNumber,
	}
}

func sanitizeReaderAssistantSnapshotValue(value any) any {
	return sanitizeReaderAssistantSnapshotValueDepth(value, 0)
}

func sanitizeReaderAssistantSnapshotValueDepth(value any, depth int) any {
	if depth > 8 {
		return nil
	}
	switch typed := value.(type) {
	case string:
		return readertools.TruncateRunes(typed, 1000)
	case []map[string]any:
		limit := len(typed)
		if limit > 20 {
			limit = 20
		}
		items := make([]any, 0, limit)
		for index := 0; index < limit; index++ {
			items = append(items, sanitizeReaderAssistantSnapshotValueDepth(typed[index], depth+1))
		}
		return items
	case []any:
		limit := len(typed)
		if limit > 20 {
			limit = 20
		}
		items := make([]any, 0, limit)
		for index := 0; index < limit; index++ {
			items = append(items, sanitizeReaderAssistantSnapshotValueDepth(typed[index], depth+1))
		}
		return items
	case map[string]any:
		result := make(map[string]any, len(typed))
		for key, item := range typed {
			result[key] = sanitizeReaderAssistantSnapshotValueDepth(item, depth+1)
		}
		return result
	default:
		return typed
	}
}

func readerAssistantToolUsageSnapshot(toolRequests []map[string]any) []map[string]any {
	snapshot := make([]map[string]any, 0, len(toolRequests))
	for _, toolRequest := range toolRequests {
		name, _ := toolRequest["name"].(string)
		summary := readertools.ToolResultMessage(name)
		snapshot = append(snapshot, map[string]any{
			"name":    name,
			"summary": summary,
		})
	}
	return snapshot
}

func (s *Service) runReaderAssistantAgentLoop(ctx context.Context, assistantContext readertools.Context, config ai.OpenRouterConfig, streamSink readertools.StreamSink) (ai.ChatResult, []map[string]any, []map[string]any, error) {
	temperature := 0.2
	config.Temperature = &temperature
	messages := []ai.ChatMessage{
		{Role: "system", Content: buildReaderAssistantInstructions(assistantContext)},
		{Role: "user", Content: buildReaderAssistantInput(assistantContext)},
	}
	return s.Tools.Run(ctx, assistantContext, config, messages, streamSink)
}

func buildReaderAssistantInstructions(context readertools.Context) string {
	currentNumber := context.CurrentEpisodeNumber
	if currentNumber == 0 {
		currentNumber = 1
	}
	boundaryNumber := context.BoundaryNumber()
	if boundaryNumber == 0 {
		boundaryNumber = currentNumber
	}
	return strings.Join([]string{
		"あなたは長編小説を読むユーザーを助ける「読書AI」です。",
		"必ず日本語で、簡潔かつ根拠に忠実に答えてください。",
		"読める範囲は現在のネタバレ境界までです。境界より先の話、未読話のタイトル、未読話の内容を推測・言及してはいけません。",
		"必要な情報はツールで確認してください。手元にない本文・人物・用語情報を記憶や推測で補わないでください。",
		"現在地の確認には get_current_episode を使ってください。現在話がネタバレ境界外なら話の参照情報だけが返り、本文抜粋は返りません。",
		"前話を尋ねられた場合は get_previous_episode を使ってください。",
		"複数話の流れ、1〜5話のような範囲指定、ここまでの状況、読書再開用の確認では load_episode_range を使ってください。",
		"load_episode_range の startEpisodeNumber/endEpisodeNumber は1始まりです。一度に20話を超える範囲は指定せず、20話以下に分割してください。",
		"ユーザーが『直近N話』と尋ねた場合、ネタバレ境界を終端としてN話分を扱ってください。",
		"具体的な人物名・用語・地名・出来事の初出や過去の言及箇所など、長編全体から探す必要がある場合は search_full_text を使ってください。",
		"search_full_text は score 上位の topMatches と、既読範囲を横断する coverageMatches を返します。人物像や関係性の全体像では topMatches だけで結論を出さず、coverageMatches も確認してください。",
		"search_full_text の結果で重要そうな hitId を選び、根拠を深く読む必要がある場合は load_passages を使ってください。",
		"load_passages の hitIds は一度に最大5件です。6件以上読みたい場合は複数回に分けて呼び出してください。",
		"search_episodes は範囲が明確な小さな検索だけに使い、ユーザー発話全文を検索語にしないでください。",
		"既読範囲の人物や用語の概観は list_characters / list_terms を使ってください。truncated が true なら一覧にないだけで、存在しないとは判断しないでください。",
		"特定の人物や用語は lookup_character / lookup_term に作中の名前を指定してください。複数候補は本文などで区別してください。",
		"名前が一致しない、抽出が未生成・途中、または情報不足なら、具体的な人物名や用語を query にして search_full_text で既読範囲を探してください。",
		"回答では Markdown の見出し記法（# や ##）と水平線（---）を使ってはいけません。節を分ける場合は普通の短い行や箇条書きにしてください。",
		"ツール結果で分からないことは分からないと明示し、断定しないでください。",
		"現在の作品: " + context.NovelTitle,
		"実際に開いている現在話: 第" + strconv.Itoa(currentNumber) + "話 (episodeIndex: " + context.CurrentEpisodeIndex + ")",
		"参照可能なネタバレ境界: 第" + strconv.Itoa(boundaryNumber) + "話まで (episodeIndex: " + context.BoundaryIndex() + ")",
	}, "\n")
}

func buildReaderAssistantInput(context readertools.Context) string {
	parts := []string{
		"ユーザーの質問: " + context.Message,
		"実際に開いている現在話の episodeIndex: " + context.CurrentEpisodeIndex,
		"参照可能なネタバレ境界の episodeIndex: " + context.BoundaryIndex(),
		"現在位置の文字オフセット: " + strconv.Itoa(context.CurrentPosition),
	}
	// Only disclose volume ranges within the server-validated boundary.
	for start, limit := 0, min(len(context.TocEpisodes), context.BoundaryNumber()); start < limit; {
		ep := context.TocEpisodes[start]
		if ep.VolumeID == 0 {
			break
		}
		end := start + 1
		for end < limit && context.TocEpisodes[end].VolumeID == ep.VolumeID {
			end++
		}
		if ep.Chapter != nil {
			parts = append(parts, fmt.Sprintf("巻名 %q（目次の第%d話〜第%d話）", readertools.TruncateRunes(*ep.Chapter, 100), start+1, end))
		}
		start = end
	}
	if note := readerAssistantRecentPreviousScopeNote(context); note != "" {
		parts = append(parts, note)
	}
	if len(context.History) > 0 {
		parts = append(parts, "直近の会話履歴:")
		for _, message := range context.History {
			role := "読書AI"
			if message["role"] == "user" {
				role = "ユーザー"
			}
			parts = append(parts, role+": "+message["text"])
		}
	}
	parts = append(parts, "上記に答えるため、必要ならツールを使ってから最終回答してください。")
	return strings.Join(parts, "\n")
}

func readerAssistantRecentPreviousScopeNote(context readertools.Context) string {
	if context.RecentPreviousEpisodeCount <= 0 {
		return ""
	}
	currentNumber := context.CurrentEpisodeNumber
	if currentNumber == 0 {
		currentNumber = readertools.EpisodeNumberByIndex(context.TocEpisodes, context.CurrentEpisodeIndex)
	}
	endNumber := context.BoundaryNumber()
	if currentNumber == 0 || endNumber == 0 {
		return ""
	}
	startNumber := endNumber - context.RecentPreviousEpisodeCount + 1
	if startNumber < 1 {
		startNumber = 1
	}
	return "今回の質問は『直近N話』です。要約対象範囲はネタバレ境界を終端とする第" + strconv.Itoa(startNumber) + "話〜第" + strconv.Itoa(endNumber) + "話です。load_episode_range を使う場合はこの範囲を指定し、第" + strconv.Itoa(endNumber) + "話より先は要約対象に含めないでください。"
}

func readerAssistantUsageRequests(toolRequests []map[string]any, inputTokens int, outputTokens int) []ai.UsageRequest {
	requests := make([]ai.UsageRequest, 0, len(toolRequests)+1)
	for index, toolRequest := range toolRequests {
		name, _ := toolRequest["name"].(string)
		requests = append(requests, ai.UsageRequest{
			RequestIndex:  index,
			Kind:          "tool_call",
			ToolNames:     []string{name},
			ToolSummaries: []string{readertools.ToolResultMessage(name)},
		})
	}
	requests = append(requests, ai.UsageRequest{
		RequestIndex:  len(requests),
		Kind:          "final_answer",
		ToolNames:     []string{},
		ToolSummaries: []string{},
		InputTokens:   inputTokens,
		OutputTokens:  outputTokens,
		TotalTokens:   inputTokens + outputTokens,
	})
	return requests
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func elapsedMsBetweenISO(startedAt string, finishedAt string) int {
	started, err := time.Parse(time.RFC3339Nano, startedAt)
	if err != nil {
		return 0
	}
	finished, err := time.Parse(time.RFC3339Nano, finishedAt)
	if err != nil || finished.Before(started) {
		return 0
	}
	return int(finished.Sub(started).Milliseconds())
}

func NormalizeHistory(value any) []map[string]string {
	items, ok := value.([]any)
	if !ok {
		return []map[string]string{}
	}
	result := []map[string]string{}
	for _, item := range items {
		record, ok := item.(map[string]any)
		if !ok {
			continue
		}
		role, _ := record["role"].(string)
		if role != "user" && role != "assistant" {
			continue
		}
		text, _ := record["text"].(string)
		text = readertools.TruncateRunes(text, 600)
		if strings.TrimSpace(text) == "" {
			continue
		}
		result = append(result, map[string]string{"role": role, "text": text})
	}
	if len(result) > 8 {
		return result[len(result)-8:]
	}
	return result
}

func stringPtrOrNil(value string) *string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return &value
}
