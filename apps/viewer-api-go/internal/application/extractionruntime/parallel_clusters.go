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
	appextraction "narou-viewer/apps/viewer-api-go/internal/application/extraction"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	core "narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

func (r *Runtime) resolveParallelIdentityClusters(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, candidates []parallelIdentityCandidate, order episodeorder.Order, progressSink func(appextraction.BatchProgress)) (clusters []parallelIdentityCluster, usage ai.UsageRequest, err error) {
	timing := r.startReduceTiming("parallel_identity_resolution", novelID, upToEpisodeIndex, len(candidates))
	defer func() { timing.finish(usage, err) }()
	appextraction.ReportStage(progressSink, "preparingIdentityResolution")
	clusters, usage, err = r.resolveParallelIdentityClustersRequest(ctx, config, novelID, upToEpisodeIndex, candidates, order, false, timing, func() {
		appextraction.ReportStage(progressSink, "awaitingIdentityResolution")
	})
	if err == nil || !isParallelIdentityOneShotTooLarge(err) {
		return clusters, usage, err
	}
	clusters, groupedUsage, err := r.resolveParallelIdentityClustersByNameGroups(ctx, config, novelID, upToEpisodeIndex, candidates, order, err, timing, progressSink)
	return clusters, aggregateParallelIdentityUsage("extraction_identity_resolution", []ai.UsageRequest{usage, groupedUsage}), err
}

func (r *Runtime) resolveParallelIdentityClustersRequest(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, candidates []parallelIdentityCandidate, order episodeorder.Order, recoveringOutput bool, timing *extractionReduceTiming, onRequest func(), comparisonGroups ...[]parallelIdentityCandidate) ([]parallelIdentityCluster, ai.UsageRequest, error) {
	if len(candidates) == 0 {
		return nil, ai.UsageRequest{}, nil
	}
	if len(candidates) == 1 {
		return []parallelIdentityCluster{{LocalIDs: []string{candidates[0].LocalID}, CanonicalName: candidates[0].Character.CanonicalName, Confidence: 1}}, ai.UsageRequest{}, nil
	}
	if maxItems := parallelIdentityMaxReduceItems(); len(candidates) > maxItems {
		timing.limit(&timing.itemLimits, "item_limit", len(candidates))
		return nil, ai.UsageRequest{}, fmt.Errorf("%w for one-shot identity resolution: %d candidates exceeds limit %d; use serial or reduce target episodes.", errParallelIdentityOneShotTooLarge, len(candidates), maxItems)
	}
	startedAt := time.Now()
	systemPrompt := strings.Join([]string{
		"あなたは日本語小説のキャラクター同一人物判定専用アシスタントです。",
		"入力された候補人物を、本文上で同一人物と判断できるものだけ cluster 化してください。",
		"名前や別名が似ているだけで同一人物にしないでください。",
		"役職、関係名、説明的な呼称だけを根拠に統合しないでください。",
		"出力は JSON のみです。",
	}, " ")
	cards := parallelIdentityCandidateCards(candidates, order)
	var groupByLocalID map[string]int
	if len(comparisonGroups) > 1 {
		systemPrompt += " comparisonGroup が同じ候補同士だけを比較し、異なるグループをまたぐ cluster は出力しないでください。"
		groupByLocalID = make(map[string]int, len(candidates))
		cardIndex := 0
		for index, group := range comparisonGroups {
			for _, candidate := range group {
				cards[cardIndex]["comparisonGroup"] = index + 1
				groupByLocalID[candidate.LocalID] = index + 1
				cardIndex++
			}
		}
	}
	payload := map[string]any{
		"novelId":          novelID,
		"upToEpisodeIndex": upToEpisodeIndex,
		"candidates":       cards,
		"outputContract":   "Return {\"clusters\":[{\"localIds\":[...],\"canonicalName\":\"...\",\"confidence\":0.0,\"reason\":\"...\"}]}. Include only clusters you are confident about; omitted candidates will be kept as separate people.",
	}
	raw, _ := json.MarshalIndent(payload, "", "  ")
	userPrompt := string(raw)
	responseFormat := parallelIdentityClusterResponseFormat()
	promptTokens := airuntime.EstimateOpenRouterChatRequestTokens([]ai.ChatMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt},
	}, nil, responseFormat)
	if maxTokens := parallelIdentityMaxReduceTokens(); promptTokens > maxTokens {
		timing.limit(&timing.promptLimits, "prompt_limit", len(candidates))
		return nil, ai.UsageRequest{}, fmt.Errorf("%w for one-shot identity resolution: estimated prompt tokens %d exceeds limit %d; use serial or reduce target episodes.", errParallelIdentityOneShotTooLarge, promptTokens, maxTokens)
	}
	maxTokens, temperature, err := airuntime.ResolveOpenRouterGenerationOptions(ctx, config.APIKey, config.ModelID, config.ProviderOrder, extractionDefaultMaxTokens, promptTokens, 0.1, errOpenRouterContextTooLarge)
	if err != nil {
		if errors.Is(err, errOpenRouterContextTooLarge) {
			timing.limit(&timing.contextLimits, "model_context_limit", len(candidates))
			err = fmt.Errorf("%w for identity resolution: %v", errParallelIdentityOneShotTooLarge, err)
		}
		return nil, ai.UsageRequest{}, err
	}
	if maxTokens < extractionMinimumCompletionTokens {
		timing.limit(&timing.contextLimits, "model_context_limit", len(candidates))
		return nil, ai.UsageRequest{}, fmt.Errorf("%w: OpenRouter request has only %d output tokens available for character identity resolution; at least %d are required", errParallelIdentityOneShotTooLarge, maxTokens, extractionMinimumCompletionTokens)
	}
	if err := timing.admitRequest(recoveringOutput, len(candidates)); err != nil {
		return nil, ai.UsageRequest{}, err
	}
	if onRequest != nil {
		onRequest()
	}
	var decoded struct {
		Clusters []parallelIdentityCluster `json:"clusters"`
	}
	requestConfig := airuntime.ChatConfig(config)
	requestConfig.MaxTokens = maxTokens
	requestConfig.Temperature = temperature
	requestConfig.ResponseFormat = responseFormat
	result, outputAttempts, err := generateOpenRouterChatWithOutputRetry(ctx, requestConfig, []ai.ChatMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt},
	}, func(result ai.ChatResult) error {
		decoded.Clusters = nil
		if contractErr := validateRequiredJSONArrayItems(result.Answer, "clusters", []string{"localIds", "canonicalName", "confidence", "reason"}); contractErr != nil {
			return contractErr
		}
		if decodeErr := decodeRequiredJSONArray(result.Answer, "clusters", &decoded.Clusters); decodeErr != nil {
			return decodeErr
		}
		for _, cluster := range decoded.Clusters {
			if len(cluster.LocalIDs) < 2 || strings.TrimSpace(cluster.CanonicalName) == "" || !(cluster.Confidence >= 0 && cluster.Confidence <= 1) {
				return errors.New("モデル出力の clusters に不正な項目があります")
			}
		}
		return nil
	}, timing.observeRequest(len(candidates), max(1, len(comparisonGroups)), promptTokens, maxTokens))
	status := "ok"
	if err != nil {
		status = "error"
	}
	r.log("parallel_identity_resolve_openrouter", startedAt, "status", status, "novelId", novelID, "upToEpisodeIndex", upToEpisodeIndex, "candidates", len(candidates), "inputTokens", result.InputTokens, "outputTokens", result.OutputTokens, "totalTokens", result.TotalTokens)
	usage := parallelIdentityUsageFromChatResult("extraction_identity_resolution", promptTokens, outputAttempts, result)
	if err != nil {
		if errors.Is(err, ai.ErrOpenRouterTruncatedResponse) {
			timing.limit(&timing.truncated, "truncated_output", len(candidates))
			err = fmt.Errorf("%w: %w", errParallelIdentityOneShotTooLarge, err)
		}
		return nil, usage, err
	}
	clusters := filterAutoApplicableParallelIdentityClusters(decoded.Clusters)
	if groupByLocalID != nil {
		filtered := clusters[:0]
		for _, cluster := range clusters {
			group := groupByLocalID[cluster.LocalIDs[0]]
			if group == 0 {
				continue
			}
			sameGroup := true
			for _, id := range cluster.LocalIDs[1:] {
				if groupByLocalID[id] != group {
					sameGroup = false
					break
				}
			}
			if sameGroup {
				filtered = append(filtered, cluster)
			}
		}
		clusters = filtered
	}
	return completeParallelIdentitySingletons(clusters, candidates), usage, nil
}

func filterAutoApplicableParallelIdentityClusters(values []parallelIdentityCluster) []parallelIdentityCluster {
	result := make([]parallelIdentityCluster, 0, len(values))
	for _, value := range values {
		value.LocalIDs = normalizeParallelIdentityLocalIDs(value.LocalIDs)
		if !core.IsAutoApplicableMergeConfidence(value.Confidence) || len(value.LocalIDs) < 2 {
			continue
		}
		result = append(result, value)
	}
	return result
}

func (r *Runtime) resolveParallelIdentityClustersByNameGroups(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, candidates []parallelIdentityCandidate, order episodeorder.Order, oneShotSizeError error, timing *extractionReduceTiming, progressSink func(appextraction.BatchProgress)) ([]parallelIdentityCluster, ai.UsageRequest, error) {
	maxItems := parallelIdentityMaxReduceItems()
	appextraction.ReportStage(progressSink, "planningIdentityGroups")
	groups := parallelIdentityCandidateNameGroups(candidates, maxItems)
	total := 0
	for _, group := range groups {
		if len(group) >= 2 {
			total++
		}
	}
	report := stageCounter(progressSink, "resolvingIdentityGroups", total)
	completed := 0
	clusters := []parallelIdentityCluster{}
	usageParts := []ai.UsageRequest{}
	var resolve func([][]parallelIdentityCandidate, bool, bool) error
	resolve = func(batch [][]parallelIdentityCandidate, recoveringOutput, countOriginalGroups bool) error {
		if len(batch) == 0 {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		markDone := func() {
			if countOriginalGroups && report != nil {
				completed += len(batch)
				report(completed)
			}
		}
		flat := []parallelIdentityCandidate{}
		for _, group := range batch {
			flat = append(flat, group...)
		}
		var groupClusters []parallelIdentityCluster
		var groupUsage ai.UsageRequest
		err := oneShotSizeError
		// A single group containing all candidates would repeat the failed request.
		if len(batch) > 1 || len(flat) != len(candidates) {
			groupClusters, groupUsage, err = r.resolveParallelIdentityClustersRequest(ctx, config, novelID, upToEpisodeIndex, flat, order, recoveringOutput, timing, nil, batch...)
		}
		if groupUsage.Kind != "" {
			usageParts = append(usageParts, groupUsage)
		}
		if err == nil {
			for _, cluster := range groupClusters {
				if len(cluster.LocalIDs) > 1 {
					clusters = append(clusters, cluster)
				}
			}
			markDone()
			return nil
		}
		if errors.Is(err, errReduceOutputRecoveryLimit) {
			timing.skippedComparisonGroups += len(batch)
			markDone()
			return nil
		}
		if !isParallelIdentityOneShotTooLarge(err) {
			return err
		}
		recoveringOutput = recoveringOutput || errors.Is(err, ai.ErrOpenRouterTruncatedResponse)
		if len(batch) > 1 {
			mid := len(batch) / 2
			if err := resolve(batch[:mid], recoveringOutput, countOriginalGroups); err != nil {
				return err
			}
			return resolve(batch[mid:], recoveringOutput, countOriginalGroups)
		}
		if len(flat) == 2 {
			timing.skippedPairs++
			markDone()
			return nil
		}
		// Keep a shared candidate across splits. It is evidence to compare,
		// not a forced merge, so results can only connect through accepted clusters.
		mid := (len(flat) + 1) / 2
		// Both fragments belong to the same original comparison group.
		if err := resolve([][]parallelIdentityCandidate{flat[:mid]}, recoveringOutput, false); err != nil {
			return err
		}
		right := append([]parallelIdentityCandidate{flat[0]}, flat[mid:]...)
		if err := resolve([][]parallelIdentityCandidate{right}, recoveringOutput, false); err != nil {
			return err
		}
		markDone()
		return nil
	}

	// Pack disjoint groups up to the item ceiling, then enforce the exact
	// prompt-token ceiling before sending each request.
	batch := [][]parallelIdentityCandidate{}
	recoveringOutput := errors.Is(oneShotSizeError, ai.ErrOpenRouterTruncatedResponse)
	batchItems := 0
	batchIDs := map[string]bool{}
	for _, group := range groups {
		if len(group) < 2 {
			continue
		}
		overlap := false
		for _, candidate := range group {
			if batchIDs[candidate.LocalID] {
				overlap = true
				break
			}
		}
		if overlap || batchItems+len(group) > maxItems {
			if err := resolve(batch, recoveringOutput, true); err != nil {
				return nil, aggregateParallelIdentityUsage("extraction_identity_resolution", usageParts), err
			}
			batch, batchItems, batchIDs = nil, 0, map[string]bool{}
		}
		batch = append(batch, group)
		batchItems += len(group)
		for _, candidate := range group {
			batchIDs[candidate.LocalID] = true
		}
	}
	if err := resolve(batch, recoveringOutput, true); err != nil {
		return nil, aggregateParallelIdentityUsage("extraction_identity_resolution", usageParts), err
	}
	return completeParallelIdentitySingletons(mergeOverlappingParallelIdentityClusters(clusters), candidates), aggregateParallelIdentityUsage("extraction_identity_resolution", usageParts), nil
}

type parallelIdentityDiscoveredName struct {
	Name         string   `json:"name"`
	Aliases      []string `json:"aliases"`
	EpisodeIndex string   `json:"episodeIndex"`
	Reason       string   `json:"reason"`
}
