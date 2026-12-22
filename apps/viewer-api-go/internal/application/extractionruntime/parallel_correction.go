package extractionruntime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	"narou-viewer/apps/viewer-api-go/internal/application/airuntime"
	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	core "narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

func (r *Runtime) correctParallelIdentityCharacters(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, generated []characters.GeneratedCharacter, order episodeorder.Order) (corrected []characters.GeneratedCharacter, usage ai.UsageRequest, err error) {
	timing := r.startReduceTiming("parallel_identity_correction", novelID, upToEpisodeIndex, len(generated))
	defer func() { timing.finish(usage, err) }()
	corrected, usage, err = r.correctParallelIdentityCharactersRequest(ctx, config, novelID, upToEpisodeIndex, generated, order, false, timing)
	if err == nil || !isParallelIdentityOneShotTooLarge(err) {
		return corrected, usage, err
	}
	if len(generated) == 1 {
		timing.skipped++
		return generated, usage, nil
	}
	// Do not send the same request again when it already hit a size limit.
	chunkSize := parallelIdentityMaxReduceItems()
	if len(generated) <= chunkSize {
		chunkSize = (len(generated) + 1) / 2
	}
	corrected, chunkUsage, err := r.correctParallelIdentityCharactersInChunks(ctx, config, novelID, upToEpisodeIndex, generated, order, chunkSize, errors.Is(err, ai.ErrOpenRouterTruncatedResponse), timing)
	return corrected, aggregateParallelIdentityUsage("extraction_correction", []ai.UsageRequest{usage, chunkUsage}), err
}

func (r *Runtime) correctParallelIdentityCharactersRequest(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, generated []characters.GeneratedCharacter, order episodeorder.Order, recoveringOutput bool, timing *extractionReduceTiming) ([]characters.GeneratedCharacter, ai.UsageRequest, error) {
	if len(generated) == 0 {
		return generated, ai.UsageRequest{}, nil
	}
	if maxItems := parallelIdentityMaxReduceItems(); len(generated) > maxItems {
		timing.limit(&timing.itemLimits, "item_limit", len(generated))
		return nil, ai.UsageRequest{}, fmt.Errorf("%w for one-shot correction: %d characters exceeds limit %d; use serial or reduce target episodes.", errParallelIdentityOneShotTooLarge, len(generated), maxItems)
	}
	startedAt := time.Now()
	systemPrompt := strings.Join([]string{
		"あなたは日本語小説のキャラクター一覧を最終補正するアシスタントです。",
		"人物でない候補、重複後に残った不要候補、不自然な代表名を補正してください。",
		"本文根拠が弱い候補は keep=false にできます。出力は JSON のみです。",
	}, " ")
	payload := map[string]any{
		"novelId":          novelID,
		"upToEpisodeIndex": upToEpisodeIndex,
		"characters":       correctionCharacterCards(generated, order),
		"outputContract":   "Return {\"characters\":[{\"characterId\":\"...\",\"canonicalName\":\"...\",\"aliases\":[\"...\"],\"keep\":true,\"reason\":\"...\"}]}. Omitted characters are kept unchanged.",
	}
	raw, _ := json.MarshalIndent(payload, "", "  ")
	userPrompt := string(raw)
	responseFormat := parallelIdentityCorrectionResponseFormat()
	promptTokens := airuntime.EstimateOpenRouterChatRequestTokens([]ai.ChatMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt},
	}, nil, responseFormat)
	if maxTokens := parallelIdentityMaxReduceTokens(); promptTokens > maxTokens {
		timing.limit(&timing.promptLimits, "prompt_limit", len(generated))
		return nil, ai.UsageRequest{}, fmt.Errorf("%w for one-shot correction: estimated prompt tokens %d exceeds limit %d; use serial or reduce target episodes.", errParallelIdentityOneShotTooLarge, promptTokens, maxTokens)
	}
	maxTokens, temperature, err := airuntime.ResolveOpenRouterGenerationOptions(ctx, config.APIKey, config.ModelID, config.ProviderOrder, extractionDefaultMaxTokens, promptTokens, 0.1, errOpenRouterContextTooLarge)
	if err != nil {
		if errors.Is(err, errOpenRouterContextTooLarge) {
			timing.limit(&timing.contextLimits, "model_context_limit", len(generated))
			err = fmt.Errorf("%w for correction: %v", errParallelIdentityOneShotTooLarge, err)
		}
		return nil, ai.UsageRequest{}, err
	}
	if maxTokens < extractionMinimumCompletionTokens {
		timing.limit(&timing.contextLimits, "model_context_limit", len(generated))
		return nil, ai.UsageRequest{}, fmt.Errorf("%w: OpenRouter request has only %d output tokens available for correction; at least %d are required", errParallelIdentityOneShotTooLarge, maxTokens, extractionMinimumCompletionTokens)
	}
	if err := timing.admitRequest(recoveringOutput, len(generated)); err != nil {
		return nil, ai.UsageRequest{}, err
	}
	var decoded struct {
		Characters []parallelIdentityCorrection `json:"characters"`
	}
	requestConfig := airuntime.ChatConfig(config)
	requestConfig.MaxTokens = maxTokens
	requestConfig.Temperature = temperature
	requestConfig.ResponseFormat = responseFormat
	result, outputAttempts, err := generateOpenRouterChatWithOutputRetry(ctx, requestConfig, []ai.ChatMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt},
	}, func(result ai.ChatResult) error {
		decoded.Characters = nil
		if contractErr := validateRequiredJSONArrayItems(result.Answer, "characters", []string{"characterId", "canonicalName", "aliases", "keep", "reason"}); contractErr != nil {
			return contractErr
		}
		if decodeErr := decodeRequiredJSONArray(result.Answer, "characters", &decoded.Characters); decodeErr != nil {
			return decodeErr
		}
		for _, correction := range decoded.Characters {
			if strings.TrimSpace(correction.CharacterID) == "" || correction.Aliases == nil || correction.Keep == nil {
				return errors.New("モデル出力の characters に不正な補正項目があります")
			}
		}
		return nil
	}, timing.observeRequest(len(generated), 1, promptTokens, maxTokens))
	status := "ok"
	if err != nil {
		status = "error"
	}
	r.log("parallel_identity_correction_openrouter", startedAt, "status", status, "novelId", novelID, "upToEpisodeIndex", upToEpisodeIndex, "characterCount", len(generated), "inputTokens", result.InputTokens, "outputTokens", result.OutputTokens, "totalTokens", result.TotalTokens)
	usage := parallelIdentityUsageFromChatResult("extraction_correction", promptTokens, outputAttempts, result)
	if err != nil {
		if errors.Is(err, ai.ErrOpenRouterTruncatedResponse) {
			timing.limit(&timing.truncated, "truncated_output", len(generated))
			err = fmt.Errorf("%w: %w", errParallelIdentityOneShotTooLarge, err)
		}
		return nil, usage, err
	}
	corrected := applyParallelIdentityCorrections(generated, decoded.Characters, upToEpisodeIndex, order)
	return corrected, usage, nil
}

func parallelIdentityUsageFromChatResult(kind string, promptTokens int, outputAttempts int, result ai.ChatResult) ai.UsageRequest {
	if outputAttempts <= 0 {
		return ai.UsageRequest{}
	}
	usage := ai.UsageRequest{Kind: kind, InputTokens: result.InputTokens, OutputTokens: result.OutputTokens, TotalTokens: result.TotalTokens, Cost: result.Cost}
	usedInputFallback := usage.InputTokens <= 0
	if usage.InputTokens <= 0 {
		usage.InputTokens = promptTokens * outputAttempts
	}
	if usage.TotalTokens <= 0 || usedInputFallback {
		usage.TotalTokens = usage.InputTokens + usage.OutputTokens
	}
	return usage
}

func (r *Runtime) correctParallelIdentityCharactersInChunks(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, generated []characters.GeneratedCharacter, order episodeorder.Order, maxItems int, recoveringOutput bool, timing *extractionReduceTiming) ([]characters.GeneratedCharacter, ai.UsageRequest, error) {
	corrected := make([]characters.GeneratedCharacter, 0, len(generated))
	usageParts := []ai.UsageRequest{}
	for start := 0; start < len(generated); start += maxItems {
		if err := ctx.Err(); err != nil {
			return nil, aggregateParallelIdentityUsage("extraction_correction", usageParts), err
		}
		end := start + maxItems
		if end > len(generated) {
			end = len(generated)
		}
		chunk := generated[start:end]
		chunkCorrected, chunkUsage, err := r.correctParallelIdentityCharactersRequest(ctx, config, novelID, upToEpisodeIndex, chunk, order, recoveringOutput, timing)
		if chunkUsage.Kind != "" {
			usageParts = append(usageParts, chunkUsage)
		}
		if err != nil {
			if errors.Is(err, errReduceOutputRecoveryLimit) {
				timing.skipped += len(chunk)
				corrected = append(corrected, chunk...)
				continue
			}
			if !isParallelIdentityOneShotTooLarge(err) {
				return nil, aggregateParallelIdentityUsage("extraction_correction", usageParts), err
			}
			if len(chunk) == 1 {
				timing.skipped++
				chunkCorrected = chunk
			} else {
				recoveringChunk := recoveringOutput || errors.Is(err, ai.ErrOpenRouterTruncatedResponse)
				left, leftUsage, err := r.correctParallelIdentityCharactersInChunks(ctx, config, novelID, upToEpisodeIndex, chunk[:len(chunk)/2], order, maxItems, recoveringChunk, timing)
				usageParts = append(usageParts, leftUsage)
				if err != nil {
					return nil, aggregateParallelIdentityUsage("extraction_correction", usageParts), err
				}
				right, rightUsage, err := r.correctParallelIdentityCharactersInChunks(ctx, config, novelID, upToEpisodeIndex, chunk[len(chunk)/2:], order, maxItems, recoveringChunk, timing)
				usageParts = append(usageParts, rightUsage)
				if err != nil {
					return nil, aggregateParallelIdentityUsage("extraction_correction", usageParts), err
				}
				chunkCorrected = append(left, right...)
			}
		}
		corrected = append(corrected, chunkCorrected...)
	}
	return corrected, aggregateParallelIdentityUsage("extraction_correction", usageParts), nil
}

func applyParallelIdentityCorrections(generated []characters.GeneratedCharacter, corrections []parallelIdentityCorrection, fallbackEpisodeIndex string, order episodeorder.Order) []characters.GeneratedCharacter {
	correctionByID := map[string]parallelIdentityCorrection{}
	for _, correction := range corrections {
		id := strings.TrimSpace(correction.CharacterID)
		if id != "" {
			correctionByID[id] = correction
		}
	}
	result := []characters.GeneratedCharacter{}
	for _, character := range generated {
		correction, ok := correctionByID[strings.TrimSpace(character.CharacterID)]
		if ok && correction.Keep != nil && !*correction.Keep {
			continue
		}
		if ok {
			if name := strings.TrimSpace(correction.CanonicalName); name != "" {
				episodeIndex := generatedCharacterNameEpisodeIndex(character, name, order)
				if episodeIndex == "" {
					episodeIndex = fallbackEpisodeIndex
				}
				character.CanonicalName = name
				character.CanonicalEpisodeIndex = episodeIndex
				character.NameHistory = mergeGeneratedTextVersionLists(character.NameHistory, []characters.GeneratedTextVersion{{Text: name, EpisodeIndex: episodeIndex}})
			}
			aliases := []characters.GeneratedTextVersion{}
			for _, alias := range correction.Aliases {
				alias = strings.TrimSpace(alias)
				if alias != "" {
					episodeIndex := generatedCharacterNameEpisodeIndex(character, alias, order)
					if episodeIndex == "" {
						episodeIndex = fallbackEpisodeIndex
					}
					aliases = append(aliases, characters.GeneratedTextVersion{Text: alias, EpisodeIndex: episodeIndex})
				}
			}
			character.Aliases = mergeGeneratedTextVersionLists(character.Aliases, aliases)
		}
		result = append(result, character)
	}
	return result
}

func generatedCharacterNameEpisodeIndex(character characters.GeneratedCharacter, name string, order episodeorder.Order) string {
	name = strings.TrimSpace(name)
	best := ""
	consider := func(text string, episodeIndex string) {
		if strings.TrimSpace(text) != name || !isDigitsEpisodeIndex(episodeIndex) {
			return
		}
		if best == "" || order.Before(episodeIndex, best) {
			best = episodeIndex
		}
	}
	consider(character.CanonicalName, character.CanonicalEpisodeIndex)
	for _, versions := range [][]characters.GeneratedTextVersion{character.NameHistory, character.FullNameHistory, character.Aliases} {
		for _, version := range versions {
			consider(version.Text, version.EpisodeIndex)
		}
	}
	return best
}

func correctionCharacterCards(values []characters.GeneratedCharacter, order episodeorder.Order) []map[string]any {
	cards := make([]map[string]any, 0, len(values))
	for _, character := range values {
		cards = append(cards, map[string]any{
			"characterId":                 character.CharacterID,
			"canonicalName":               character.CanonicalName,
			"aliases":                     generatedTextVersionTexts(character.Aliases),
			"firstAppearanceEpisodeIndex": character.FirstAppearanceEpisodeIndex,
			"summary":                     core.LatestGeneratedHistoryText(character.SummaryHistory, order),
			"appearance":                  core.LatestGeneratedHistoryText(character.AppearanceHistory, order),
			"personality":                 core.LatestGeneratedHistoryText(character.PersonalityHistory, order),
		})
	}
	return cards
}

func parallelIdentityCandidateCards(candidates []parallelIdentityCandidate, order episodeorder.Order) []map[string]any {
	cards := make([]map[string]any, 0, len(candidates))
	for _, candidate := range candidates {
		character := candidate.Character
		card := map[string]any{
			"localId":                     candidate.LocalID,
			"source":                      candidate.Source,
			"canonicalName":               character.CanonicalName,
			"aliases":                     generatedTextVersionTexts(character.Aliases),
			"firstAppearanceEpisodeIndex": firstNonEmptySummaryString(character.FirstAppearanceEpisodeIndex, character.CanonicalEpisodeIndex),
			"summary":                     core.LatestGeneratedHistoryText(character.SummaryHistory, order),
			"appearance":                  core.LatestGeneratedHistoryText(character.AppearanceHistory, order),
			"personality":                 core.LatestGeneratedHistoryText(character.PersonalityHistory, order),
		}
		if candidate.BatchIndex > 0 {
			card["batchIndex"] = candidate.BatchIndex
		}
		if character.FullName != nil && strings.TrimSpace(*character.FullName) != "" {
			card["fullName"] = strings.TrimSpace(*character.FullName)
		}
		if character.Gender != nil && strings.TrimSpace(*character.Gender) != "" {
			card["gender"] = strings.TrimSpace(*character.Gender)
		}
		cards = append(cards, card)
	}
	return cards
}

func generatedTextVersionTexts(values []characters.GeneratedTextVersion) []string {
	result := []string{}
	seen := map[string]bool{}
	for _, value := range values {
		text := strings.TrimSpace(value.Text)
		if text == "" || seen[text] {
			continue
		}
		seen[text] = true
		result = append(result, text)
		if len(result) >= 12 {
			break
		}
	}
	return result
}

func isParallelIdentityOneShotTooLarge(err error) bool {
	return errors.Is(err, errParallelIdentityOneShotTooLarge)
}

func aggregateParallelIdentityUsage(kind string, values []ai.UsageRequest) ai.UsageRequest {
	usage := ai.UsageRequest{Kind: kind}
	hasUsage := false
	for _, value := range values {
		if value.Kind == "" {
			continue
		}
		hasUsage = true
		usage.InputTokens += value.InputTokens
		usage.OutputTokens += value.OutputTokens
		usage.TotalTokens += value.TotalTokens
		usage.CachedInputTokens += value.CachedInputTokens
		usage.ReasoningOutputTokens += value.ReasoningOutputTokens
		usage.Cost += value.Cost
	}
	if !hasUsage {
		return ai.UsageRequest{}
	}
	if usage.TotalTokens <= 0 {
		usage.TotalTokens = usage.InputTokens + usage.OutputTokens
	}
	return usage
}
