package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"narou-viewer/services/novel-fetcher/internal/application"
	"narou-viewer/services/novel-fetcher/internal/config"
	"narou-viewer/services/novel-fetcher/internal/fetcher"
	"narou-viewer/services/novel-fetcher/internal/sites"
	"narou-viewer/services/novel-fetcher/internal/storage"
	"narou-viewer/services/novel-fetcher/internal/taskqueue"
	"narou-viewer/services/novel-fetcher/internal/taskstate"
	"narou-viewer/services/novel-fetcher/internal/worker"
)

type EpisodeReferenceFetcher interface {
	FetchImage(context.Context, sites.EpisodeReference) (fetcher.BinaryResponse, error)
}

type Options struct {
	References EpisodeReferenceFetcher
	Config     config.Config
	Store      *storage.Store
	Fetcher    sites.WorkFetcher
	Logger     *slog.Logger
}

type App struct {
	importMu    sync.Mutex
	admissionMu sync.Mutex // Serialize task admission with removal through file cleanup.
	cfg         config.Config
	store       *storage.Store
	logger      *slog.Logger
	queue       *taskqueue.Queue
	runner      *worker.Runner
	initErr     error
	references  EpisodeReferenceFetcher
}

func New(options Options) *App {
	app, err := NewWithError(options)
	if err != nil {
		return &App{cfg: options.Config, store: options.Store, logger: options.Logger, initErr: err}
	}
	return app
}

func NewWithError(options Options) (*App, error) {
	if options.Store == nil {
		return nil, errors.New("novel-fetcher storage is required")
	}
	repository := taskstate.NewSQLiteRepositoryWithReader(options.Store.DB(), options.Store.ReadDB())
	if err := repository.RecoverOnStartup(context.Background(), time.Now().UTC()); err != nil {
		return nil, err
	}
	queue := taskqueue.NewQueue(repository)
	service := application.NewService(application.Options{
		Store:    options.Store,
		Fetcher:  options.Fetcher,
		Reporter: queue,
	})
	return &App{
		cfg:        options.Config,
		store:      options.Store,
		logger:     options.Logger,
		queue:      queue,
		references: options.References,
		runner: worker.NewRunner(worker.Options{
			Queue:        queue,
			Executor:     service,
			WorkInterval: options.Config.WorkInterval,
			Logger:       options.Logger,
		}),
	}, nil
}

func (a *App) Start(ctx context.Context) {
	if a.initErr != nil {
		return
	}
	a.runner.Start(ctx)
	go a.expireImports(ctx)
}

func (a *App) Shutdown(ctx context.Context) {
	if a.runner != nil {
		a.runner.Stop(ctx)
	}
}

func (a *App) Handler() http.Handler {
	if a.initErr != nil {
		return http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			writeError(writer, http.StatusServiceUnavailable, "novel-fetcher initialization failed")
		})
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v2/epub-imports/volumes", a.listVolumes)
	mux.HandleFunc("POST /api/v2/epub-imports/volumes", a.withImportLock(a.changeVolume))
	mux.HandleFunc("POST /api/v2/epub-imports", a.withImportLock(a.previewEPUB))
	mux.HandleFunc("POST /api/v2/epub-imports/{id}/commit", a.withImportLock(a.commitEPUB))
	mux.HandleFunc("DELETE /api/v2/epub-imports/{id}", a.withImportLock(a.cancelEPUB))
	mux.HandleFunc("GET /health", a.handleHealth)
	mux.HandleFunc("GET /api/v2/system/version", a.handleVersion)
	mux.HandleFunc("GET /api/v2/system/queue", a.handleQueue)
	mux.HandleFunc("GET /api/v2/tasks/summary", a.handleTasksSummary)
	mux.HandleFunc("GET /api/v2/tasks/{taskID}", a.handleTask)
	mux.HandleFunc("POST /api/v2/tasks/{taskID}/pause", a.handlePauseTask)
	mux.HandleFunc("POST /api/v2/tasks/{taskID}/resume", a.handleResumeTask)
	mux.HandleFunc("POST /api/v2/tasks/{taskID}/cancel", a.handleCancelTask)
	mux.HandleFunc("GET /api/v2/novels", a.handleListNovels)
	mux.HandleFunc("GET /api/v1/works", a.handleListWorks)
	mux.HandleFunc("GET /api/v1/works/tocs", a.handleListTocs)
	mux.HandleFunc("GET /api/v1/works/{workID}", a.handleGetWork)
	mux.HandleFunc("GET /api/v1/works/{workID}/toc", a.handleGetToc)
	mux.HandleFunc("GET /api/v1/works/{workID}/episodes/{episodeID}", a.handleGetEpisode)
	mux.HandleFunc("GET /api/v1/works/{workID}/episodes/{episodeID}/references", a.handleEpisodeReferences)
	mux.HandleFunc("GET /api/v1/works/{workID}/episodes/{episodeID}/references/{referenceID}", a.handleEpisodeReferences)
	mux.HandleFunc("POST /api/v2/novels/download", a.handleDownloadNovels)
	mux.HandleFunc("POST /api/v2/novels/update", a.handleUpdateNovels)
	mux.HandleFunc("POST /api/v2/novels/resume", a.handleResumeNovels)
	mux.HandleFunc("POST /api/v2/novels/remove", a.handleRemoveNovels)
	return mux
}
