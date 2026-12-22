package httpapi

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"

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
	"narou-viewer/apps/viewer-api-go/internal/extractiontest"
	"narou-viewer/apps/viewer-api-go/internal/fetcher"
	"narou-viewer/apps/viewer-api-go/internal/fetchertest"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/publications"
	"narou-viewer/apps/viewer-api-go/internal/storageusage"
	"narou-viewer/apps/viewer-api-go/internal/store"
	"narou-viewer/apps/viewer-api-go/internal/viewerfixture"
)

func newTestServerWithDataDir(dataDir string) (http.Handler, error) {
	stateStore := store.New(dataDir)
	initErr := stateStore.Initialize()
	publicationService := publications.NewService(filepath.Join(dataDir, "state"))
	publicationInitErr := publicationService.Ensure()
	characterInitErr := extractiontest.EnsureLegacyDirs(filepath.Join(dataDir, "state"))
	libraryService := viewerfixture.Library(dataDir)
	joinedErr := errors.Join(initErr, publicationInitErr, characterInitErr)
	handler := newTestServerWithDependencies(dataDir, libraryService, publicationService, stateStore, joinedErr)
	return handler, joinedErr
}

func newTestServerWithStore(stateStore *store.Store) http.Handler {
	dataDir := filepath.Clean("../../data")
	return newTestServerWithLibraryAndStore(dataDir, library.NewServiceWithFetcher(filepath.Join(dataDir, "novel-fetcher"), fetchertest.Library{}), stateStore)
}

func newTestServerWithAllowedOrigins(stateStore *store.Store, allowedOrigins []string) http.Handler {
	dataDir := filepath.Clean("../../data")
	libraryService := library.NewServiceWithFetcher(filepath.Join(dataDir, "novel-fetcher"), fetchertest.Library{})
	fetcherClient := fetcher.NewClient(config.FetcherAPIBaseURL())
	return newTestHTTPServer(ServerDependencies{
		DataDir:        dataDir,
		Library:        libraryService,
		StateStore:     stateStore,
		FetcherClient:  fetcherClient,
		FetcherCommand: fetchercommands.NewService(fetcherClient, fetchercommands.NewLibraryWorkIDResolver(libraryService)),
		AllowedOrigins: allowedOrigins,
	})
}

func newTestServerWithLibraryAndStore(dataDir string, libraryService *library.Service, stateStore *store.Store) http.Handler {
	return newTestServerWithDependencies(dataDir, libraryService, nil, stateStore, nil)
}

func newTestServerWithDependencies(dataDir string, libraryService *library.Service, publicationService *publications.Service, stateStore *store.Store, initErr error) http.Handler {
	allowedOrigins, err := config.ParseAllowedOrigins(os.Getenv("VIEWER_API_ALLOWED_ORIGINS"))
	if err != nil {
		panic(err)
	}
	fetcherClient := fetcher.NewClient(config.FetcherAPIBaseURL())
	stateDir := filepath.Join(dataDir, "state")
	textCache := readertextcache.New(stateDir)
	fetcherCommands := fetchercommands.NewService(
		fetcherClient,
		fetchercommands.NewLibraryWorkIDResolver(libraryService),
	).WithRemovedNovelStateCleaner(removedstate.NewServiceWithReaderSearchCache(stateStore, stateDir, filepath.Join(stateDir, "ai_usage.sqlite"), textCache))
	return newTestHTTPServer(ServerDependencies{
		DataDir:        dataDir,
		Library:        libraryService,
		Publications:   publicationService,
		StateStore:     stateStore,
		FetcherClient:  fetcherClient,
		FetcherCommand: fetcherCommands,
		StateInitErr:   initErr,
		AllowedOrigins: allowedOrigins,
	})
}

func isAllowedCORSOrigin(r *http.Request, origin string) bool {
	allowedOrigins, err := config.ParseAllowedOrigins(os.Getenv("VIEWER_API_ALLOWED_ORIGINS"))
	if err != nil {
		return false
	}
	_, allowed := (&Server{allowedOrigins: originSet(allowedOrigins)}).allowedCORSOrigin(r, origin)
	return allowed
}

func newTestHTTPServer(deps ServerDependencies) http.Handler {
	if deps.Publications == nil {
		deps.Publications = publications.NewService(filepath.Join(deps.DataDir, "state"))
	}
	if deps.LibraryView == nil {
		deps.LibraryView = libraryview.NewService(deps.Library, deps.StateStore, deps.Publications)
	}
	stateDir := filepath.Join(deps.DataDir, "state")
	textCache := readertextcache.New(stateDir)
	if deps.ReaderView == nil {
		deps.ReaderView = readerview.NewServiceWithTextCache(deps.Library, deps.StateStore, textCache)
	}
	if deps.ReaderAssistant == nil {
		deps.ReaderAssistant = readerassistant.NewService(readertools.NewService(readertools.Dependencies{
			Library:   deps.Library,
			Settings:  deps.StateStore,
			StateDir:  stateDir,
			TextCache: textCache,
		}), filepath.Join(deps.DataDir, "state", "ai_usage.sqlite"))
	}
	if deps.ReaderProofread == nil {
		deps.ReaderProofread = readerproofread.NewService(readerproofread.Dependencies{
			Library: deps.Library, Settings: deps.StateStore, StateDir: stateDir,
			UsageDBPath: filepath.Join(stateDir, "ai_usage.sqlite"),
		})
	}
	if deps.Extraction == nil {
		deps.Extraction = extractionruntime.NewRuntime(extractionruntime.RuntimeDependencies{
			StateDir:    stateDir,
			UsageDBPath: filepath.Join(stateDir, "ai_usage.sqlite"),
			Library:     deps.Library,
			Settings:    deps.StateStore,
			Logger:      logExtractionTiming,
		})
	}
	if deps.ExtractionQueue == nil {
		deps.ExtractionQueue = extractionjobs.NewService(filepath.Join(deps.DataDir, "state"), deps.Library, deps.StateStore)
	}
	var mapLibrary readertools.Library
	if deps.Library != nil {
		mapLibrary = deps.Library
	}
	if deps.Illustration == nil {
		deps.Illustration = illustration.New(mapLibrary, deps.ReaderAssistant.Tools, stateDir, filepath.Join(stateDir, "ai_usage.sqlite"))
	}
	if deps.WorldMap == nil {
		deps.WorldMap = worldmap.NewService(mapLibrary, deps.ReaderAssistant.Tools, stateDir, filepath.Join(stateDir, "ai_usage.sqlite"))
	}

	if deps.ExtractionJobCoordinator == nil {
		deps.ExtractionJobCoordinator = appextraction.NewJobCoordinator(stateDir, deps.Extraction.ProcessJob)
	}
	if deps.FetcherCommand != nil {
		deps.FetcherCommand.WithExtractionStopper(deps.ExtractionJobCoordinator)
	}
	if deps.StorageUsage == nil {
		deps.StorageUsage = storageusage.New(deps.DataDir, deps.Library)
	}
	return NewServerWithDependencies(deps)
}
