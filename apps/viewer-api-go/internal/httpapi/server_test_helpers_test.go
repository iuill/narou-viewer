package httpapi

import (
	"errors"
	"narou-viewer/apps/viewer-api-go/internal/extractiontest"
	"net/http"
	"os"
	"path/filepath"

	"narou-viewer/apps/viewer-api-go/internal/application/fetchercommands"
	"narou-viewer/apps/viewer-api-go/internal/application/readertextcache"
	"narou-viewer/apps/viewer-api-go/internal/application/removedstate"
	"narou-viewer/apps/viewer-api-go/internal/config"
	"narou-viewer/apps/viewer-api-go/internal/fetcher"
	"narou-viewer/apps/viewer-api-go/internal/library"
	"narou-viewer/apps/viewer-api-go/internal/publications"
	"narou-viewer/apps/viewer-api-go/internal/store"
)

func newTestServerWithDataDir(dataDir string) (http.Handler, error) {
	stateStore := store.New(dataDir)
	initErr := stateStore.Initialize()
	publicationService := publications.NewService(filepath.Join(dataDir, "state"))
	publicationInitErr := publicationService.Ensure()
	characterInitErr := extractiontest.EnsureLegacyDirs(filepath.Join(dataDir, "state"))
	libraryService := library.NewService(filepath.Join(dataDir, "novel-fetcher"))
	joinedErr := errors.Join(initErr, publicationInitErr, characterInitErr)
	handler := newTestServerWithDependencies(dataDir, libraryService, publicationService, stateStore, joinedErr)
	return handler, joinedErr
}

func newTestServerWithStore(stateStore *store.Store) http.Handler {
	dataDir := filepath.Clean("../../data")
	return newTestServerWithLibraryAndStore(dataDir, library.NewService(filepath.Join(dataDir, "novel-fetcher")), stateStore)
}

func newTestServerWithAllowedOrigins(stateStore *store.Store, allowedOrigins []string) http.Handler {
	dataDir := filepath.Clean("../../data")
	libraryService := library.NewService(filepath.Join(dataDir, "novel-fetcher"))
	fetcherClient := fetcher.NewClient(config.FetcherAPIBaseURL())
	return NewServerWithDependencies(ServerDependencies{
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
	return NewServerWithDependencies(ServerDependencies{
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
