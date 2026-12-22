package runtime

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"

	"narou-viewer/apps/viewer-api-go/internal/ai"
	appextraction "narou-viewer/apps/viewer-api-go/internal/application/extraction"
	"narou-viewer/apps/viewer-api-go/internal/application/extractionjobs"
	"narou-viewer/apps/viewer-api-go/internal/application/extractionruntime"
	"narou-viewer/apps/viewer-api-go/internal/application/fetchercommands"
	"narou-viewer/apps/viewer-api-go/internal/application/illustration"
	"narou-viewer/apps/viewer-api-go/internal/application/libraryview"
	"narou-viewer/apps/viewer-api-go/internal/application/readerassistant"
	"narou-viewer/apps/viewer-api-go/internal/application/readerproofread"
	"narou-viewer/apps/viewer-api-go/internal/application/readertextcache"
	"narou-viewer/apps/viewer-api-go/internal/application/readertools"
	"narou-viewer/apps/viewer-api-go/internal/application/readerview"
	"narou-viewer/apps/viewer-api-go/internal/application/removedstate"
	"narou-viewer/apps/viewer-api-go/internal/application/worldmap"
	"narou-viewer/apps/viewer-api-go/internal/config"
	extractdomain "narou-viewer/apps/viewer-api-go/internal/extraction"
	"narou-viewer/apps/viewer-api-go/internal/extractiondb"
	"narou-viewer/apps/viewer-api-go/internal/fetcher"
	"narou-viewer/apps/viewer-api-go/internal/httpapi"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/publications"
	"narou-viewer/apps/viewer-api-go/internal/storageusage"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

type HandlerResult struct {
	Handler         http.Handler
	InitErr         error
	startBackground func(context.Context)
}

func (r HandlerResult) StartBackground(ctx context.Context) error {
	if r.InitErr != nil {
		return r.InitErr
	}
	if r.startBackground != nil {
		r.startBackground(ctx)
	}
	return nil
}

func NewHandler(dataDir string, allowedOrigins []string) HandlerResult {
	stateDir := filepath.Join(dataDir, "state")
	usageDBPath := filepath.Join(stateDir, "ai_usage.sqlite")
	stateStore := store.New(dataDir)
	initErr := stateStore.Initialize()
	usageInitErr := ai.EnsureUsageDB(usageDBPath)
	publicationService := publications.NewService(stateDir)
	publicationInitErr := publicationService.Ensure()
	extractionResultInitErr := extractiondb.EnsureStateDir(stateDir)
	extractionInitErr := extractdomain.EnsureStateDirs(stateDir)
	fetcherClient := fetcher.NewClient(config.FetcherAPIBaseURL())
	libraryService := library.NewServiceWithFetcher(filepath.Join(dataDir, "novel-fetcher"), fetcherClient)
	textCache := readertextcache.New(stateDir)
	fetcherCommands := fetchercommands.NewService(
		fetcherClient,
		fetchercommands.NewLibraryWorkIDResolver(libraryService),
	).WithRemovedNovelStateCleaner(removedstate.NewServiceWithReaderSearchCache(stateStore, stateDir, usageDBPath, textCache))
	libraryViewService := libraryview.NewService(libraryService, stateStore, publicationService)
	readerViewService := readerview.NewServiceWithTextCache(libraryService, stateStore, textCache)
	tools := readertools.NewService(readertools.Dependencies{
		Library:   libraryService,
		Settings:  stateStore,
		StateDir:  stateDir,
		TextCache: textCache,
	})
	readerAssistantService := readerassistant.NewService(tools, usageDBPath)
	extractionRuntime := extractionruntime.NewRuntime(extractionruntime.RuntimeDependencies{
		StateDir:    stateDir,
		UsageDBPath: usageDBPath,
		Library:     libraryService,
		Settings:    stateStore,
		Logger:      httpapi.LogExtractionTiming,
	})
	extractionJobsService := extractionjobs.NewService(stateDir, libraryService, stateStore)
	characterJobCoordinator := appextraction.NewJobCoordinator(stateDir, extractionRuntime.ProcessJob)
	fetcherCommands.WithExtractionStopper(characterJobCoordinator)
	joinedInitErr := errors.Join(initErr, usageInitErr, publicationInitErr, extractionResultInitErr, extractionInitErr)
	handler := httpapi.NewServerWithDependencies(httpapi.ServerDependencies{
		DataDir:         dataDir,
		Library:         libraryService,
		Publications:    publicationService,
		StateStore:      stateStore,
		FetcherClient:   fetcherClient,
		FetcherCommand:  fetcherCommands,
		LibraryView:     libraryViewService,
		ReaderAssistant: readerAssistantService,
		ReaderProofread: readerproofread.NewService(readerproofread.Dependencies{
			Library: libraryService, Settings: stateStore, StateDir: stateDir, UsageDBPath: usageDBPath,
		}),
		Illustration:             illustration.New(libraryService, tools, stateDir, usageDBPath),
		WorldMap:                 worldmap.NewService(libraryService, tools, stateDir, usageDBPath),
		StorageUsage:             storageusage.New(dataDir, libraryService),
		ReaderView:               readerViewService,
		Extraction:               extractionRuntime,
		ExtractionQueue:          extractionJobsService,
		ExtractionJobCoordinator: characterJobCoordinator,
		StateInitErr:             joinedInitErr,
		AllowedOrigins:           allowedOrigins,
	})

	result := HandlerResult{
		Handler: handler,
		InitErr: joinedInitErr,
	}
	if background, ok := handler.(interface{ StartBackground(context.Context) }); ok {
		result.startBackground = background.StartBackground
	}
	return result
}
