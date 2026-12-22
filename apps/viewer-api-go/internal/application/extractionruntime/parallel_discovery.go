package extractionruntime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/application/airuntime"
	appextraction "narou-viewer/apps/viewer-api-go/internal/application/extraction"
	"narou-viewer/apps/viewer-api-go/internal/characters"
	core "narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

func (r *Runtime) discoverParallelIdentityNames(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, batches []extractionBatch, progressSink func(appextraction.BatchProgress)) ([]characters.GeneratedCharacter, []ai.UsageRequest, error) {
	if len(batches) == 0 {
		return nil, nil, nil
	}
	type discoveryResult struct {
		RequestIndex int
		Names        []parallelIdentityDiscoveredName
		Usage        ai.UsageRequest
		Err          error
	}
	results := make([]discoveryResult, len(batches))
	appextraction.ReportStage(progressSink, "dispatchingDiscovery")
	concurrency := parallelIdentityLLMConcurrency(config, batches, nil)
	workerSlots := newParallelWorkerSlots(concurrency)
	var sinkMu sync.Mutex
	completedCount := 0
	runErr := runParallelIdentityLLMJobs(ctx, len(batches), concurrency, extractionMemoryAdmissionLimit(config), func(requestCtx context.Context, index int) error {
		workerIndex := <-workerSlots
		defer func() { workerSlots <- workerIndex }()
		batch := batches[index]
		startedAt := time.Now()
		if progressSink != nil {
			sinkMu.Lock()
			progressSink(appextraction.BatchProgress{Phase: "discoveryStart", Batch: batch, WorkerIndex: workerIndex, CompletedBatchCount: completedCount})
			sinkMu.Unlock()
		}
		names, usage, err := r.discoverParallelIdentityNamesForBatch(requestCtx, config, novelID, upToEpisodeIndex, index, batch)
		results[index] = discoveryResult{RequestIndex: index, Names: names, Usage: usage, Err: err}
		if progressSink != nil {
			sinkMu.Lock()
			phase := "discoveryError"
			if err == nil {
				phase = "discoveryComplete"
				completedCount++
			}
			progressSink(appextraction.BatchProgress{
				Phase:                   phase,
				Batch:                   batch,
				WorkerIndex:             workerIndex,
				CompletedBatchCount:     completedCount,
				ElapsedMs:               time.Since(startedAt).Milliseconds(),
				GeneratedCharacterCount: len(names),
			})
			sinkMu.Unlock()
		}
		return err
	})
	appextraction.ReportStage(progressSink, "collectingDiscovery")
	merged := []parallelIdentityDiscoveredName{}
	usageRequests := []ai.UsageRequest{}
	for _, result := range results {
		if result.Usage.Kind != "" {
			result.Usage.RequestIndex = len(usageRequests)
			usageRequests = append(usageRequests, result.Usage)
		}
		for _, item := range result.Names {
			name := strings.TrimSpace(item.Name)
			if name == "" {
				continue
			}
			item.Name = name
			merged = append(merged, item)
		}
	}
	if runErr != nil {
		return nil, usageRequests, runErr
	}
	return discoveredNamesToGeneratedCharacters(merged, upToEpisodeIndex), usageRequests, nil
}

func (r *Runtime) discoverParallelIdentityNamesForBatch(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, requestIndex int, batch extractionBatch) ([]parallelIdentityDiscoveredName, ai.UsageRequest, error) {
	startedAt := time.Now()
	modelBatch, modelUpToEpisodeIndex, modelToActualEpisodeIndex := extractionBatchWithModelEpisodeReferences(batch, upToEpisodeIndex)
	strictResponseFormat := parallelIdentityDiscoveryResponseFormat(modelBatch.EpisodeIndexes...)
	responseFormat := resolveParallelIdentityDiscoveryResponseFormat(ctx, config, modelBatch.EpisodeIndexes)
	systemPrompt := strings.Join([]string{
		"あなたは日本語小説の登場人物名候補を発見するアシスタントです。",
		"本文に登場する人物名、通称、役職名つきの人物呼称だけを抽出してください。",
		"地名、組織名、種族名、一般名詞、説明だけの語は除外してください。",
		"episodeIndexにはbatch内の短い参照値（ep1、ep2など）だけを使用し、元の長いIDや推測した値は出力しないでください。",
		"出力は JSON のみです。",
	}, " ")
	payload := map[string]any{
		"novelId":          novelID,
		"upToEpisodeIndex": modelUpToEpisodeIndex,
		"batch":            extractionBatchPromptPayload(modelBatch),
		"outputContract":   "Return {\"characters\":[{\"name\":\"...\",\"aliases\":[\"...\"],\"episodeIndex\":\"...\",\"reason\":\"...\"}]}.",
	}
	if responseFormat["type"] == "json_object" {
		payload["expectedJSONSchema"] = strictResponseFormat["json_schema"].(map[string]any)["schema"]
	}
	raw, _ := json.MarshalIndent(payload, "", "  ")
	userPrompt := string(raw)
	promptTokens := airuntime.EstimateOpenRouterChatRequestTokens([]ai.ChatMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt},
	}, nil, responseFormat)
	maxTokens, temperature, err := airuntime.ResolveOpenRouterGenerationOptions(ctx, config.APIKey, config.ModelID, config.ProviderOrder, 2048, promptTokens, 0.1, errOpenRouterContextTooLarge)
	if err != nil {
		return nil, ai.UsageRequest{}, err
	}
	var normalized []parallelIdentityDiscoveredName
	requestConfig := airuntime.ChatConfig(config)
	requestConfig.MaxTokens = maxTokens
	requestConfig.Temperature = temperature
	requestConfig.ResponseFormat = responseFormat
	result, outputAttempts, err := generateOpenRouterChatWithOutputRetry(ctx, requestConfig, []ai.ChatMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt},
	}, func(result ai.ChatResult) error {
		var decoded []parallelIdentityDiscoveredName
		if contractErr := validateRequiredJSONArrayItems(result.Answer, "characters", []string{"name", "aliases", "episodeIndex", "reason"}); contractErr != nil {
			return contractErr
		}
		if decodeErr := decodeRequiredJSONArray(result.Answer, "characters", &decoded); decodeErr != nil {
			return decodeErr
		}
		for index := range decoded {
			if actualEpisodeIndex, ok := modelToActualEpisodeIndex[strings.TrimSpace(decoded[index].EpisodeIndex)]; ok {
				decoded[index].EpisodeIndex = actualEpisodeIndex
			}
			character := decoded[index]
			if strings.TrimSpace(character.Name) == "" || character.Aliases == nil {
				return errors.New("モデル出力の characters に不正な名前発見項目があります")
			}
		}
		var normalizeErr error
		normalized, normalizeErr = normalizeDiscoveredNamesForBatch(decoded, batch, upToEpisodeIndex)
		return normalizeErr
	})
	status := "ok"
	if err != nil {
		status = "error"
	}
	r.log("parallel_identity_name_discovery_openrouter", startedAt, "status", status, "novelId", novelID, "upToEpisodeIndex", upToEpisodeIndex, "requestIndex", requestIndex, "inputTokens", result.InputTokens, "outputTokens", result.OutputTokens, "totalTokens", result.TotalTokens)
	usage := ai.UsageRequest{}
	if outputAttempts > 0 {
		usage = ai.UsageRequest{
			Kind:         "extraction_name_discovery",
			InputTokens:  result.InputTokens,
			OutputTokens: result.OutputTokens,
			TotalTokens:  result.TotalTokens, Cost: result.Cost,
		}
		usedInputFallback := usage.InputTokens <= 0
		if usage.InputTokens <= 0 {
			usage.InputTokens = promptTokens * outputAttempts
		}
		if usage.TotalTokens <= 0 || usedInputFallback {
			usage.TotalTokens = usage.InputTokens + usage.OutputTokens
		}
	}
	if err != nil {
		return nil, usage, err
	}
	return normalized, usage, nil
}

func resolveParallelIdentityDiscoveryResponseFormat(ctx context.Context, config *store.ResolvedAIGenerationConfig, episodeIndexes []string) map[string]any {
	jsonObject := map[string]any{"type": "json_object"}
	if config == nil || !core.FitsStructuredOutputEpisodeIndexEnum(episodeIndexes) {
		return jsonObject
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	info, ok := ai.LookupOpenRouterModelInfo(lookupCtx, config.APIKey, config.ModelID, config.ProviderOrder)
	cancel()
	if !ok || !info.SupportsParameter("structured_outputs") {
		return jsonObject
	}
	return parallelIdentityDiscoveryResponseFormat(episodeIndexes...)
}

func normalizeDiscoveredNamesForBatch(values []parallelIdentityDiscoveredName, batch extractionBatch, upToEpisodeIndex string) ([]parallelIdentityDiscoveredName, error) {
	allowed := map[string]bool{}
	boundary := ""
	for _, episodeIndex := range append(append([]string{}, batch.EpisodeIndexes...), extractionBatchChunkEpisodeIndexes(batch)...) {
		episodeIndex = strings.TrimSpace(episodeIndex)
		if !isDigitsEpisodeIndex(episodeIndex) {
			continue
		}
		allowed[episodeIndex] = true
		if boundary == "" || batch.TOCPositions.Before(boundary, episodeIndex) {
			boundary = episodeIndex
		}
	}
	if boundary == "" {
		return nil, errors.New("name discovery batch has no valid episode indexes")
	}
	result := make([]parallelIdentityDiscoveredName, len(values))
	for index, value := range values {
		episodeIndex := strings.TrimSpace(value.EpisodeIndex)
		if episodeIndex == "" {
			episodeIndex = boundary
		}
		if !isDigitsEpisodeIndex(episodeIndex) || !allowed[episodeIndex] || (isDigitsEpisodeIndex(upToEpisodeIndex) && !batch.TOCPositions.Within(episodeIndex, upToEpisodeIndex)) {
			return nil, fmt.Errorf("name discovery response contained episodeIndex %q outside the current discovery batch", value.EpisodeIndex)
		}
		value.EpisodeIndex = episodeIndex
		result[index] = value
	}
	return result, nil
}

func extractionBatchChunkEpisodeIndexes(batch extractionBatch) []string {
	result := make([]string, 0, len(batch.Chunks))
	for _, chunk := range batch.Chunks {
		result = append(result, chunk.EpisodeIndex)
	}
	return result
}

func isDigitsEpisodeIndex(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	for _, character := range value {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

func discoveredNamesToGeneratedCharacters(values []parallelIdentityDiscoveredName, fallbackEpisodeIndex string) []characters.GeneratedCharacter {
	generated := make([]characters.GeneratedCharacter, 0, len(values))
	for _, value := range values {
		name := strings.TrimSpace(value.Name)
		if name == "" {
			continue
		}
		episodeIndex := strings.TrimSpace(value.EpisodeIndex)
		if episodeIndex == "" {
			episodeIndex = fallbackEpisodeIndex
		}
		aliases := []characters.GeneratedTextVersion{{Text: name, EpisodeIndex: episodeIndex}}
		for _, alias := range value.Aliases {
			alias = strings.TrimSpace(alias)
			if alias != "" && alias != name {
				aliases = append(aliases, characters.GeneratedTextVersion{Text: alias, EpisodeIndex: episodeIndex})
			}
		}
		character := characters.GeneratedCharacter{
			CanonicalName:               name,
			CanonicalEpisodeIndex:       episodeIndex,
			FirstAppearanceEpisodeIndex: episodeIndex,
			Aliases:                     mergeGeneratedTextVersionLists(aliases),
			NameHistory:                 []characters.GeneratedTextVersion{{Text: name, EpisodeIndex: episodeIndex}},
		}
		if reason := strings.TrimSpace(value.Reason); reason != "" {
			character.SummaryHistory = []characters.GeneratedHistoryVersion{{EpisodeIndex: episodeIndex, Text: reason}}
		}
		generated = append(generated, character)
	}
	return generated
}

type parallelIdentityCorrection struct {
	CharacterID   string   `json:"characterId"`
	CanonicalName string   `json:"canonicalName"`
	Aliases       []string `json:"aliases"`
	Keep          *bool    `json:"keep"`
	Reason        string   `json:"reason"`
}
