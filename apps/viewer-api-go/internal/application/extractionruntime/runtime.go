package extractionruntime

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"maps"
	"os"
	"reflect"
	"strings"
	"sync"
	"time"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	appextraction "narou-viewer/apps/viewer-api-go/internal/application/extraction"
	"narou-viewer/apps/viewer-api-go/internal/characters"
	"narou-viewer/apps/viewer-api-go/internal/episodeorder"
	core "narou-viewer/apps/viewer-api-go/internal/extraction"
	extractdomain "narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/extraction/checkpointstore"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/novelstate"
	"narou-viewer/apps/viewer-api-go/internal/store"
	"narou-viewer/apps/viewer-api-go/internal/terms"
)

type Library interface {
	GetToc(ctx context.Context, novelID string) (*library.TocResponse, error)
	GetEpisode(ctx context.Context, novelID string, episodeIndex string) (*library.EpisodeResponse, error)
	FindWork(novelID string) (library.Work, bool, error)
}

type tocEpisodeReader interface {
	GetEpisodeFromToc(context.Context, string, *library.TocResponse, library.TocEpisodeSummary) (*library.EpisodeResponse, error)
}

type SettingsProvider interface {
	GetAIGenerationSettings() (ai.SettingsResponse, error)
	ResolveActiveAIGenerationConfig() (*store.ResolvedAIGenerationConfig, error)
}

type RuntimeDependencies struct {
	StateDir    string
	UsageDBPath string
	Library     Library
	Settings    SettingsProvider
	Logger      Logger
}

type Runtime struct {
	stateDir    string
	usageDBPath string
	library     Library
	settings    SettingsProvider
	logger      Logger

	generationMu      sync.Mutex
	generationTargets map[string]*generationTargetLock
}

type generationTargetLock struct {
	mu   sync.Mutex
	refs int
}

func NewRuntime(deps RuntimeDependencies) *Runtime {
	return &Runtime{
		stateDir:    deps.StateDir,
		usageDBPath: deps.UsageDBPath,
		library:     normalizeLibrary(deps.Library),
		settings:    normalizeSettingsProvider(deps.Settings),
		logger:      deps.Logger,
	}
}

func normalizeLibrary(library Library) Library {
	if isNilInterface(library) {
		return nil
	}
	return library
}

func normalizeSettingsProvider(settings SettingsProvider) SettingsProvider {
	if isNilInterface(settings) {
		return nil
	}
	return settings
}

func isNilInterface(value any) bool {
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

func (r *Runtime) Workflow() *appextraction.Workflow {
	return appextraction.NewWorkflow(r)
}

func (r *Runtime) Result(ctx context.Context, novelID string, upToEpisodeIndex string, options appextraction.RequestOptions) (appextraction.Result, error) {
	if r == nil {
		return appextraction.Result{}, nil
	}
	return appextraction.NewService(r.stateDir, r.library, r.settings, r).Result(ctx, novelID, upToEpisodeIndex, options)
}

func (r *Runtime) PreparePreview(ctx context.Context, novelID string, upToEpisodeIndex string, resolvedConfig *store.ResolvedAIGenerationConfig) (appextraction.PreparedPreview, error) {
	if r == nil {
		return appextraction.PreparedPreview{}, nil
	}
	return r.Workflow().PreparePreview(ctx, novelID, upToEpisodeIndex, resolvedConfig)
}

func (r *Runtime) ProcessJob(ctx context.Context, novelID string, job extractdomain.Job) bool {
	if r == nil {
		return false
	}
	processor := NewProcessor(Dependencies{
		StateDir: r.stateDir,
		Workflow: r.Workflow(),
		Settings: r.settings,
		Logger:   r.logger,
	})
	return processor.Process(ctx, novelID, job)
}

func (r *Runtime) LockTarget(novelID string, upToEpisodeIndex string) func() {
	if r == nil {
		return func() {}
	}
	key := novelID + "\x00" + upToEpisodeIndex
	r.generationMu.Lock()
	if r.generationTargets == nil {
		r.generationTargets = map[string]*generationTargetLock{}
	}
	target := r.generationTargets[key]
	if target == nil {
		target = &generationTargetLock{}
		r.generationTargets[key] = target
	}
	target.refs++
	r.generationMu.Unlock()

	target.mu.Lock()
	return func() {
		target.mu.Unlock()
		r.generationMu.Lock()
		target.refs--
		if target.refs == 0 && r.generationTargets[key] == target {
			delete(r.generationTargets, key)
		}
		r.generationMu.Unlock()
	}
}

func (r *Runtime) ActiveLockCount() int {
	if r == nil {
		return 0
	}
	r.generationMu.Lock()
	defer r.generationMu.Unlock()
	return len(r.generationTargets)
}

func (r *Runtime) GenerateAndSave(ctx context.Context, novelID string, upToEpisodeIndex string, resolvedOverride *store.ResolvedAIGenerationConfig, strategy string, progressSink func(appextraction.BatchProgress)) (appextraction.FinalCounts, error) {
	if r == nil {
		return appextraction.FinalCounts{}, nil
	}
	return r.Workflow().GenerateAndSave(ctx, novelID, upToEpisodeIndex, resolvedOverride, strategy, progressSink)
}

func (r *Runtime) GeneratePreview(ctx context.Context, novelID string, upToEpisodeIndex string, resolvedOverride *store.ResolvedAIGenerationConfig, strategy string, progressSink func(appextraction.BatchProgress), episodeIndexes []string, preloaded *appextraction.Inputs) (appextraction.Result, error) {
	if r == nil {
		return appextraction.Result{}, nil
	}
	return r.Workflow().GeneratePreview(ctx, novelID, upToEpisodeIndex, resolvedOverride, strategy, progressSink, episodeIndexes, preloaded)
}

func (r *Runtime) GetAIGenerationSettings() (ai.SettingsResponse, error) {
	if r == nil || r.settings == nil {
		return ai.SettingsResponse{}, nil
	}
	return r.settings.GetAIGenerationSettings()
}

func (r *Runtime) ResolveActiveAIGenerationConfig() (*store.ResolvedAIGenerationConfig, error) {
	if r == nil || r.settings == nil {
		return nil, nil
	}
	return r.settings.ResolveActiveAIGenerationConfig()
}

func (r *Runtime) NovelTitle(ctx context.Context, novelID string) *string {
	if r == nil || r.library == nil {
		return nil
	}
	work, ok, err := r.library.FindWork(novelID)
	if err != nil || !ok || strings.TrimSpace(work.Title) == "" {
		return nil
	}
	return &work.Title
}

func (r *Runtime) RecordUsage(run ai.UsageRun) error {
	if r == nil || strings.TrimSpace(r.usageDBPath) == "" {
		return nil
	}
	return ai.SaveUsageRun(r.usageDBPath, run)
}

func (r *Runtime) Limits() (int, int) {
	return extractionLimits()
}

func (r *Runtime) LoadInputs(ctx context.Context, novelID string, upToEpisodeIndex string, maxChunkChars int, maxBatchChars int, afterEpisodeIndex string, progressSink func(appextraction.BatchProgress)) (appextraction.Inputs, error) {
	startedAt := time.Now()
	defer r.log("load_inputs", startedAt, "novelId", novelID, "upToEpisodeIndex", upToEpisodeIndex, "afterEpisodeIndex", afterEpisodeIndex)
	if r == nil || r.library == nil {
		return appextraction.Inputs{}, nil
	}
	toc, err := r.library.GetToc(ctx, novelID)
	if err != nil {
		return appextraction.Inputs{}, err
	}
	if toc == nil {
		return appextraction.Inputs{}, errors.New("extraction target novel was not found")
	}
	afterEpisodeIndex = strings.TrimSpace(afterEpisodeIndex)
	episodes := []characters.HeuristicEpisode{}
	chunks := []extractionChunk{}
	positions := tocEpisodeOrder(toc.Episodes)
	if !positions.Contains(upToEpisodeIndex) || (afterEpisodeIndex != "" && !positions.Contains(afterEpisodeIndex)) {
		return appextraction.Inputs{}, episodeorder.ErrBoundary
	}
	var report func(int)
	if progressSink != nil {
		targetNumber := positions[upToEpisodeIndex]
		total := max(0, targetNumber-positions[afterEpisodeIndex])
		sink := func(progress appextraction.BatchProgress) {
			progress.TargetEpisodeNumber = targetNumber
			progressSink(progress)
		}
		if total == 0 {
			sink(appextraction.BatchProgress{Stage: "loadingEpisodes", StageProgress: &core.StageProgress{}})
		} else {
			report = stageCounter(sink, "loadingEpisodes", total)
		}
	}
	tocReader, canReuseToc := r.library.(tocEpisodeReader)
	for _, episodeSummary := range toc.Episodes {
		if !positions.Within(episodeSummary.EpisodeIndex, upToEpisodeIndex) {
			break
		}
		if afterEpisodeIndex != "" && positions.Within(episodeSummary.EpisodeIndex, afterEpisodeIndex) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return appextraction.Inputs{}, err
		}
		var episode *library.EpisodeResponse
		if canReuseToc {
			episode, err = tocReader.GetEpisodeFromToc(ctx, novelID, toc, episodeSummary)
		} else {
			episode, err = r.library.GetEpisode(ctx, novelID, episodeSummary.EpisodeIndex)
		}
		if err != nil {
			return appextraction.Inputs{}, err
		}
		if episode == nil {
			return appextraction.Inputs{}, errors.New("extraction could not load episode bodies")
		}
		input := core.EpisodeInput{
			EpisodeIndex:   episode.EpisodeIndex,
			Title:          episode.Title,
			Chapter:        episode.Chapter,
			Subchapter:     episode.Subchapter,
			HTML:           episode.HTML,
			ReaderDocument: episode.ReaderDocument,
		}
		text := extractExtractionEpisodeText(input)
		episodes = append(episodes, characters.HeuristicEpisode{
			EpisodeIndex: episode.EpisodeIndex,
			Text:         text,
			ContentEtag:  episode.ContentEtag,
		})
		chunks = append(chunks, createExtractionChunksFromText(input, text, maxChunkChars)...)
		if report != nil {
			report(len(episodes))
		}
	}
	inputs := appextraction.Inputs{Episodes: episodes, TOCPositions: positions}
	return inputs.WithBatches(createExtractionBatches(chunks, maxBatchChars)), nil
}

func tocEpisodeOrder(episodes []library.TocEpisodeSummary) episodeorder.Order {
	ids := make([]string, 0, len(episodes))
	for _, episode := range episodes {
		ids = append(ids, episode.EpisodeIndex)
	}
	return episodeorder.FromIDs(ids)
}

func (r *Runtime) EpisodeOrder(ctx context.Context, novelID string) (episodeorder.Order, error) {
	if r == nil || r.library == nil {
		return nil, nil
	}
	toc, err := r.library.GetToc(ctx, novelID)
	if err != nil {
		return nil, err
	}
	if toc == nil {
		return nil, episodeorder.ErrBoundary
	}
	return tocEpisodeOrder(toc.Episodes), nil
}

func (r *Runtime) LoadGenerationSeed(novelID string, upToEpisodeIndex string) ([]characters.GeneratedCharacter, []characters.GeneratedIdentityMergeEvent, *string, bool, error) {
	existing, events, processed, ok, err := characters.LoadGeneratedCharacterState(r.stateDir, novelID)
	if err != nil || !ok || processed == nil {
		return nil, events, processed, ok, err
	}
	return existing, events, processed, true, nil
}

func (r *Runtime) LoadGeneratedCharactersBeforeEpisode(novelID string, episodeIndex string, order episodeorder.Order) ([]characters.GeneratedCharacter, []characters.GeneratedIdentityMergeEvent, *string, bool, error) {
	return characters.LoadGeneratedCharacterStateBeforeEpisode(r.stateDir, novelID, episodeIndex, order)
}

func (r *Runtime) LoadGeneratedTermsAtOrBefore(novelID string, committedFrontier string, order episodeorder.Order) ([]terms.GeneratedTerm, *string, bool, error) {
	return terms.LoadGeneratedTermsAtOrBefore(r.stateDir, novelID, committedFrontier, order)
}

func (r *Runtime) LoadGeneratedTermsBeforeEpisode(novelID string, episodeIndex string, order episodeorder.Order) ([]terms.GeneratedTerm, *string, bool, error) {
	return terms.LoadGeneratedTermsBeforeEpisode(r.stateDir, novelID, episodeIndex, order)
}

func (r *Runtime) PlanReprocess(ctx context.Context, novelID string, processedEpisodeIndex *string, requested string, order episodeorder.Order) (appextraction.ReprocessPlan, error) {
	if processedEpisodeIndex == nil || strings.TrimSpace(*processedEpisodeIndex) == "" {
		return appextraction.ReprocessPlan{}, nil
	}
	toc, err := r.library.GetToc(ctx, novelID)
	if err != nil {
		return appextraction.ReprocessPlan{}, err
	}
	if toc == nil || !order.Contains(requested) {
		return appextraction.ReprocessPlan{}, episodeorder.ErrBoundary
	}
	ids := make([]string, 0, len(toc.Episodes))
	for _, episode := range toc.Episodes {
		ids = append(ids, episode.EpisodeIndex)
	}
	current := episodeorder.FromIDs(ids)
	if !maps.Equal(order, current) {
		return appextraction.ReprocessPlan{}, episodeorder.ErrChanged
	}
	prefix, err := characters.LoadCommittedTOC(r.stateDir, novelID, *processedEpisodeIndex, ids, order)
	if err != nil {
		return appextraction.ReprocessPlan{}, err
	}
	plan := appextraction.ReprocessPlan{Through: prefix.Through, SavedOrder: prefix.SavedOrder}
	if order.Within(prefix.FirstChanged, requested) {
		plan.From = prefix.FirstChanged
	}
	if prefix.RemovedTail != "" && requested == prefix.Through {
		plan.RemovedTail = prefix.RemovedTail
	}
	etagByEpisode := make(map[string]string, len(prefix.Digests))
	for _, digest := range prefix.Digests {
		etagByEpisode[digest.EpisodeIndex] = strings.TrimSpace(digest.ContentEtag)
	}
	for _, episode := range toc.Episodes {
		if !order.Within(episode.EpisodeIndex, plan.Through) || !order.Within(episode.EpisodeIndex, requested) {
			break
		}
		savedEtag := etagByEpisode[episode.EpisodeIndex]
		if savedEtag == "" || savedEtag != strings.TrimSpace(episode.ContentEtag) {
			plan.From = episode.EpisodeIndex
			plan.Through = order.Previous(plan.From)
			break
		}
	}
	return plan, nil
}

func (r *Runtime) MaterializeGeneratedSummary(novelID string) error {
	startedAt := time.Now()
	_, err := characters.MaterializeGeneratedSummary(r.stateDir, novelID)
	status := "ok"
	if err != nil {
		status = "error"
	}
	r.log("materialize_generated_summary", startedAt, "status", status, "novelId", novelID)
	return err
}

func (r *Runtime) LoadPendingUnresolved(novelID string, reprocessFromEpisodeIndex string, order episodeorder.Order) ([]characters.GeneratedUnresolvedMention, error) {
	pending, err := characters.LoadGeneratedUnresolvedMentions(r.stateDir, novelID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(reprocessFromEpisodeIndex) == "" {
		return pending, nil
	}
	return filterGeneratedUnresolvedMentionsBeforeEpisode(pending, reprocessFromEpisodeIndex, order), nil
}

func (r *Runtime) RebatchInputs(ctx context.Context, inputs appextraction.Inputs, config *store.ResolvedAIGenerationConfig, fallbackMaxBatchChars int, progressSink func(appextraction.BatchProgress)) appextraction.Inputs {
	startedAt := time.Now()
	result := rebatchExtractionInputs(ctx, inputs, config, fallbackMaxBatchChars, progressSink)
	r.log("rebatch_inputs", startedAt, "episodeCount", len(result.Episodes), "batchCount", len(result.Batches), "chunkCount", countExtractionChunks(result.Batches))
	return result
}

func (r *Runtime) LoadIDAllocator(novelID string, seed []characters.GeneratedCharacter) (*characters.GeneratedCharacterIDAllocator, error) {
	return characters.LoadGeneratedCharacterIDAllocator(r.stateDir, novelID, seed)
}

func (r *Runtime) PlanRuntimeBatch(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, knownCharacters []characters.GeneratedCharacter, knownTerms []terms.GeneratedTerm, template extractionBatch, chunks []extractionChunk, unresolvedMentions []characters.GeneratedUnresolvedMention, identityMergeEvents []characters.GeneratedIdentityMergeEvent) (extractionBatch, []extractionChunk, error) {
	startedAt := time.Now()
	runtimeBatch, remaining, err := r.nextRuntimeBatch(ctx, config, novelID, upToEpisodeIndex, knownCharacters, knownTerms, template, chunks, unresolvedMentions, identityMergeEvents)
	status := "ok"
	if err != nil {
		status = "error"
	}
	r.log("plan_runtime_batch", startedAt, "status", status, "novelId", novelID, "upToEpisodeIndex", upToEpisodeIndex, "templateBatch", template.BatchIndex, "runtimeBatch", runtimeBatch.BatchIndex, "inputChunks", len(chunks), "runtimeChunks", len(runtimeBatch.Chunks), "remainingChunks", len(remaining), "knownCharacters", len(knownCharacters), "unresolvedMentions", len(unresolvedMentions))
	return runtimeBatch, remaining, err
}

func (r *Runtime) GenerateBatch(ctx context.Context, config *store.ResolvedAIGenerationConfig, novelID string, upToEpisodeIndex string, knownCharacters []characters.GeneratedCharacter, knownTerms []terms.GeneratedTerm, batch extractionBatch, unresolvedMentions []characters.GeneratedUnresolvedMention) (appextraction.BatchResult, error) {
	startedAt := time.Now()
	result, err := r.generateOpenRouterBatch(ctx, config, novelID, upToEpisodeIndex, knownCharacters, knownTerms, batch, unresolvedMentions)
	status := "ok"
	if err != nil {
		status = "error"
	}
	r.log("generate_batch", startedAt, "status", status, "novelId", novelID, "upToEpisodeIndex", upToEpisodeIndex, "batch", batch.BatchIndex, "batchCount", batch.BatchCount, "chunks", len(batch.Chunks), "knownCharacters", len(knownCharacters), "unresolvedMentions", len(unresolvedMentions), "inputTokens", result.Usage.InputTokens, "outputTokens", result.Usage.OutputTokens, "totalTokens", result.Usage.TotalTokens)
	return appextraction.BatchResult{Delta: result.Delta, Usage: result.Usage}, err
}

func (r *Runtime) SaveGeneratedTerms(novelID string, upToEpisodeIndex string, generated []terms.GeneratedTerm, replaceFromEpisodeIndex string, order episodeorder.Order) error {
	var replaceFrom *string
	if strings.TrimSpace(replaceFromEpisodeIndex) != "" {
		replaceFrom = &replaceFromEpisodeIndex
	}
	return terms.SaveGeneratedTerms(r.stateDir, novelID, upToEpisodeIndex, generated, replaceFrom, order)
}

func (r *Runtime) LoadCheckpoint(novelID string, upToEpisodeIndex string) (checkpointstore.Checkpoint, error) {
	return checkpointstore.NewFileStore(r.stateDir).Load(novelID, upToEpisodeIndex)
}

func (r *Runtime) QuarantineCheckpoint(novelID string, upToEpisodeIndex string, reason string, cause error) error {
	return checkpointstore.NewFileStore(r.stateDir).Quarantine(novelID, upToEpisodeIndex, reason, cause)
}

func (r *Runtime) SaveCheckpoint(novelID string, upToEpisodeIndex string, checkpoint checkpointstore.Checkpoint) error {
	startedAt := time.Now()
	err := checkpointstore.NewFileStore(r.stateDir).Save(novelID, upToEpisodeIndex, checkpoint)
	status := "ok"
	if err != nil {
		status = "error"
	}
	r.log("save_checkpoint", startedAt, "status", status, "novelId", novelID, "upToEpisodeIndex", upToEpisodeIndex, "characterCount", len(checkpoint.Characters), "processedBatchCount", len(checkpoint.ProcessedBatchIndexes))
	return err
}

func (r *Runtime) SaveParallelCheckpointBatch(novelID, upToEpisodeIndex, fingerprint string, result checkpointstore.ParallelBatchResult) error {
	startedAt := time.Now()
	err := checkpointstore.NewFileStore(r.stateDir).SaveParallelBatch(novelID, upToEpisodeIndex, fingerprint, appextraction.GenerationStrategyParallelIdentity, result)
	status := "ok"
	if err != nil {
		status = "error"
	}
	r.log("save_parallel_checkpoint_batch", startedAt, "status", status, "novelId", novelID, "upToEpisodeIndex", upToEpisodeIndex, "batchIndex", result.BatchIndex)
	return err
}

func (r *Runtime) DeleteCheckpoint(novelID string, upToEpisodeIndex string) error {
	return checkpointstore.NewFileStore(r.stateDir).Delete(novelID, upToEpisodeIndex)
}

func (r *Runtime) TrimGeneratedTail(novelID, boundary, cutoff string, order episodeorder.Order) error {
	return characters.TrimGeneratedTail(r.stateDir, novelID, boundary, cutoff, order)
}

func (r *Runtime) SaveGeneratedSummary(novelID string, upToEpisodeIndex string, generated []characters.GeneratedCharacter, episodes []characters.HeuristicEpisode, options characters.SaveGeneratedSummaryOptions) error {
	startedAt := time.Now()
	err := characters.SaveGeneratedSummaryWithOptions(r.stateDir, novelID, upToEpisodeIndex, generated, episodes, options)
	status := "ok"
	if err != nil {
		status = "error"
	}
	r.log("save_generated_summary", startedAt, "status", status, "novelId", novelID, "upToEpisodeIndex", upToEpisodeIndex, "characterCount", len(generated), "episodeCount", len(episodes))
	return err
}

func (r *Runtime) BuildGeneratedPreview(novelID string, upToEpisodeIndex string, generated []characters.GeneratedCharacter, episodes []characters.HeuristicEpisode, episodeIndexes []string, options characters.SaveGeneratedSummaryOptions) (characters.SummaryResponse, error) {
	startedAt := time.Now()
	result, err := buildGeneratedExtractionPreview(r.stateDir, novelID, upToEpisodeIndex, generated, episodes, episodeIndexes, options)
	status := "ok"
	if err != nil {
		status = "error"
	}
	r.log("build_generated_preview", startedAt, "status", status, "novelId", novelID, "upToEpisodeIndex", upToEpisodeIndex, "characterCount", len(generated), "episodeCount", len(episodes))
	return result, err
}

func (r *Runtime) SaveHeuristicSummary(novelID string, upToEpisodeIndex string, episodes []characters.HeuristicEpisode) error {
	return characters.SaveHeuristicSummary(r.stateDir, novelID, upToEpisodeIndex, episodes)
}

func (r *Runtime) BuildHeuristicPreview(novelID string, upToEpisodeIndex string, episodes []characters.HeuristicEpisode, episodeIndexes []string) (characters.SummaryResponse, error) {
	return buildHeuristicExtractionPreview(novelID, upToEpisodeIndex, episodes, episodeIndexes)
}

func (r *Runtime) LoadRequiredPreview(novelID string, upToEpisodeIndex string, episodeIndexes []string) (characters.SummaryResponse, error) {
	return loadRequiredExtractionPreview(r.stateDir, novelID, upToEpisodeIndex, episodeIndexes)
}

func (r *Runtime) CheckpointExists(novelID string, upToEpisodeIndex string) bool {
	return checkpointstore.NewFileStore(r.stateDir).Exists(novelID, upToEpisodeIndex)
}

func (r *Runtime) CheckpointPath(novelID string, upToEpisodeIndex string) string {
	return checkpointstore.NewFileStore(r.stateDir).Path(novelID, upToEpisodeIndex)
}

func (r *Runtime) log(stage string, startedAt time.Time, fields ...any) {
	if r != nil && r.logger != nil {
		r.logger(stage, startedAt, fields...)
		return
	}
	if !extractionTimingLogEnabled() {
		return
	}
	values := []any{"stage", stage, "elapsedMs", time.Since(startedAt).Milliseconds()}
	values = append(values, fields...)
	log.Printf("viewer-api-go: extraction timing %s", formatTimingFields(values...))
}

func extractionTimingLogEnabled() bool {
	return strings.TrimSpace(os.Getenv("VIEWER_EXTRACTION_TIMING_LOG")) == "1"
}

func FormatTimingFields(fields ...any) string {
	return formatTimingFields(fields...)
}

func formatTimingFields(fields ...any) string {
	parts := make([]string, 0, len(fields)/2)
	for index := 0; index+1 < len(fields); index += 2 {
		parts = append(parts, fmt.Sprintf("%v=%v", fields[index], fields[index+1]))
	}
	return strings.Join(parts, " ")
}

func countExtractionChunks(batches []extractionBatch) int {
	count := 0
	for _, batch := range batches {
		count += len(batch.Chunks)
	}
	return count
}

func rebatchExtractionInputs(ctx context.Context, inputs appextraction.Inputs, config *store.ResolvedAIGenerationConfig, fallbackMaxBatchChars int, progressSink func(appextraction.BatchProgress)) appextraction.Inputs {
	if config == nil || len(inputs.Batches) == 0 {
		return inputs
	}
	chunks := make([]extractionChunk, 0)
	for _, batch := range inputs.Batches {
		chunks = append(chunks, batch.Chunks...)
	}
	budget := resolveExtractionBatchBudget(ctx, config, fallbackMaxBatchChars)
	report := stageCounter(progressSink, "planningBatches", len(chunks))
	return inputs.WithBatches(core.CreateBatchesWithBudgetProgress(chunks, budget, report))
}

// Always report the start and finish, but avoid rewriting job state for every input.
func stageCounter(sink func(appextraction.BatchProgress), stage string, total int) func(int) {
	if sink == nil || total <= 0 {
		return nil
	}
	var last time.Time
	report := func(completed int) {
		now := time.Now()
		if completed != total && now.Sub(last) < time.Second {
			return
		}
		last = now
		sink(appextraction.BatchProgress{
			Stage: stage, StageProgress: &core.StageProgress{Completed: completed, Total: total},
		})
	}
	report(0)
	return report
}

func buildGeneratedExtractionPreview(stateDir string, novelID string, upToEpisodeIndex string, generated []characters.GeneratedCharacter, episodes []characters.HeuristicEpisode, episodeIndexes []string, options characters.SaveGeneratedSummaryOptions) (characters.SummaryResponse, error) {
	return buildExtractionPreview(novelID, upToEpisodeIndex, episodeIndexes, func(tempDir string) error {
		if err := copyExtractionPreviewEvents(stateDir, tempDir, novelID); err != nil {
			return err
		}
		return characters.SaveGeneratedSummaryWithOptions(tempDir, novelID, upToEpisodeIndex, generated, episodes, options)
	})
}

func buildHeuristicExtractionPreview(novelID string, upToEpisodeIndex string, episodes []characters.HeuristicEpisode, episodeIndexes []string) (characters.SummaryResponse, error) {
	return buildExtractionPreview(novelID, upToEpisodeIndex, episodeIndexes, func(tempDir string) error {
		return characters.SaveHeuristicSummary(tempDir, novelID, upToEpisodeIndex, episodes)
	})
}

func buildExtractionPreview(novelID string, upToEpisodeIndex string, episodeIndexes []string, writeSummary func(string) error) (characters.SummaryResponse, error) {
	tempDir, err := os.MkdirTemp("", "narou-viewer-extraction-preview-*")
	if err != nil {
		return characters.SummaryResponse{}, err
	}
	defer os.RemoveAll(tempDir)
	if err := writeSummary(tempDir); err != nil {
		return characters.SummaryResponse{}, err
	}
	return loadRequiredExtractionPreview(tempDir, novelID, upToEpisodeIndex, episodeIndexes)
}

func copyExtractionPreviewEvents(sourceStateDir, targetStateDir, novelID string) error {
	if strings.TrimSpace(sourceStateDir) == "" || strings.TrimSpace(targetStateDir) == "" || strings.TrimSpace(novelID) == "" {
		return nil
	}
	return extractiondb.Copy(sourceStateDir, targetStateDir, novelID)
}

func loadRequiredExtractionPreview(stateDir string, novelID string, upToEpisodeIndex string, episodeIndexes []string) (characters.SummaryResponse, error) {
	summary, ok, err := characters.LoadSummaryForEpisodes(stateDir, novelID, upToEpisodeIndex, episodeIndexes)
	if err != nil {
		return characters.SummaryResponse{}, err
	}
	if !ok {
		return characters.SummaryResponse{}, errors.New("extraction preview could not be built")
	}
	return summary, nil
}

func filterGeneratedUnresolvedMentionsBeforeEpisode(values []characters.GeneratedUnresolvedMention, fromEpisodeIndex string, order episodeorder.Order) []characters.GeneratedUnresolvedMention {
	fromEpisodeIndex = strings.TrimSpace(fromEpisodeIndex)
	if fromEpisodeIndex == "" {
		return append([]characters.GeneratedUnresolvedMention{}, values...)
	}
	result := make([]characters.GeneratedUnresolvedMention, 0, len(values))
	for _, value := range values {
		if strings.TrimSpace(value.EpisodeIndex) != "" && order.Before(value.EpisodeIndex, fromEpisodeIndex) {
			result = append(result, value)
		}
	}
	return result
}

func earliestGeneratedEpisodeDigest(digests []characters.GeneratedEpisodeDigest, processedEpisodeIndex string) string {
	earliest := ""
	for _, digest := range digests {
		episodeIndex := strings.TrimSpace(digest.EpisodeIndex)
		if episodeIndex == "" || compareEpisodeString(episodeIndex, processedEpisodeIndex) > 0 {
			continue
		}
		if earliest == "" || compareEpisodeString(episodeIndex, earliest) < 0 {
			earliest = episodeIndex
		}
	}
	return earliest
}

func extractionStateFromAllocator(unresolved []characters.GeneratedUnresolvedMention, allocator *characters.GeneratedCharacterIDAllocator) extractionGenerationState {
	state := extractionGenerationState{
		UnresolvedMentions: append([]characters.GeneratedUnresolvedMention{}, unresolved...),
	}
	if allocator != nil {
		state.IssuedCharacterIDs = allocator.IssuedCharacterIDs()
		state.RetiredCharacterIDs = allocator.RetiredCharacterIDs()
		state.NextOrdinal = allocator.NextCharacterOrdinal()
	}
	return state
}

func compareEpisodeString(left string, right string) int {
	return core.CompareEpisodeString(left, right)
}

func (r *Runtime) commit(novelID string, write func(*sql.Tx) error) error {
	return novelstate.WithLock(novelID, func() error { return extractiondb.Update(r.stateDir, novelID, write) })
}

func (r *Runtime) CommitGenerated(novelID, boundary string, result appextraction.CommitResult) error {
	start := time.Now()
	err := r.commit(novelID, func(tx *sql.Tx) error {
		var from *string
		if result.ReplaceTermsFrom != "" {
			from = &result.ReplaceTermsFrom
		}
		if err := terms.SaveGeneratedTermsTx(tx, boundary, result.Terms, from, result.Options.TOCPositions); err != nil {
			return err
		}
		return characters.SaveGeneratedSummaryTx(tx, novelID, boundary, result.Characters, result.Episodes, result.Options)
	})
	status := "ok"
	if err != nil {
		status = "error"
	}
	r.log("save_generated_summary", start, "status", status, "novelId", novelID, "upToEpisodeIndex", boundary, "characterCount", len(result.Characters), "termCount", len(result.Terms))
	return err
}

func (r *Runtime) CommitRemovedTail(novelID, boundary, cutoff string, order episodeorder.Order) error {
	return r.commit(novelID, func(tx *sql.Tx) error {
		if err := terms.SaveGeneratedTermsTx(tx, boundary, nil, &cutoff, order); err != nil {
			return err
		}
		return characters.TrimGeneratedTailTx(tx, novelID, boundary, cutoff, order)
	})
}

func (r *Runtime) CommitHeuristic(novelID, boundary string, inputs appextraction.Inputs) error {
	var from *string
	if len(inputs.Episodes) > 0 {
		from = &inputs.Episodes[0].EpisodeIndex
	}
	return r.commit(novelID, func(tx *sql.Tx) error {
		if err := terms.SaveGeneratedTermsTx(tx, boundary, nil, from, inputs.TOCPositions); err != nil {
			return err
		}
		return characters.SaveHeuristicSummaryTx(tx, novelID, boundary, inputs.Episodes)
	})
}
