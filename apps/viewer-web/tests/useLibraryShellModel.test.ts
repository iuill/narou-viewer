import { defaultLibraryOptions } from "../src/features/library/search";
import { act, createElement } from "react";
import { createRoot, type Root } from "react-dom/client";
import { JSDOM } from "jsdom";
import { afterEach, describe, expect, it, vi } from "vitest";

import { useLibraryShellModel } from "../src/screens/library/useLibraryShellModel";

type HookResult = ReturnType<typeof useLibraryShellModel>;

function installDom(): JSDOM {
  const dom = new JSDOM('<!doctype html><html><body><div id="root"></div></body></html>', {
    url: "http://localhost/"
  });
  Object.defineProperty(dom.window, "requestAnimationFrame", {
    configurable: true,
    value: (callback: FrameRequestCallback) => callback(0)
  });
  vi.stubGlobal("window", dom.window);
  vi.stubGlobal("document", dom.window.document);
  vi.stubGlobal("navigator", dom.window.navigator);
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  return dom;
}

async function renderHookHarness(input: Parameters<typeof useLibraryShellModel>[0]): Promise<{ model: HookResult; root: Root }> {
  let model: HookResult | null = null;

  function Harness() {
    model = useLibraryShellModel(input);
    return null;
  }

  const rootElement = document.getElementById("root");
  if (!rootElement) {
    throw new Error("root element not found");
  }

  const root = createRoot(rootElement);
  await act(async () => {
    root.render(createElement(Harness));
    await Promise.resolve();
  });

  if (!model) {
    throw new Error("hook result was not rendered");
  }
  return { model, root };
}

function createFetcherModel() {
  return {
    activeFetcherTaskEntries: [],
    activeFetcherTasks: [],
    cancelingFetcherTaskIds: new Set<string>(),
    runningFetcherTasks: [],
    downloadForce: false,
    downloadTarget: "",
    fetcherActionBusyNovelIds: new Set<string>(),
    fetcherQueue: { available: true, running: false, total: 0, worker: 0, webWorker: 0 },
    fetcherStatusCheckedAt: "2026-07-01T00:00:00.000Z",
    fetcherStatusError: null,
    fetcherTasks: null,
    fetcherUpdateNotice: null,
    handleCancelFetcherTask: vi.fn(),
    handleDownloadDrop: vi.fn(),
    handleDownloadSubmit: vi.fn(),
    handleExportLibrary: vi.fn(),
    handleRemoveCurrentNovel: vi.fn(),
    handleResumeNovel: vi.fn(),
    handleUpdateCurrentNovel: vi.fn(),
    handleUpdateNovels: vi.fn(),
    hasActiveFetcherTasks: false,
    hasFetcherStatus: true,
    isDownloadDropActive: false,
    isDownloadSubmitting: false,
    isLibraryExporting: false,
    isNovelActionSubmitting: false,
    queuedTaskPreviewEntries: [],
    queueStatusLabel: "待機中",
    recentFailedFetcherTaskPreviewEntries: [],
    resumableNovels: [],
    setDownloadForce: vi.fn(),
    setDownloadTarget: vi.fn(),
    setIsDownloadDropActive: vi.fn(),
    updatableNovels: []
  };
}

function createInput(overrides: Record<string, unknown> = {}) {
  const fetcher = createFetcherModel();
  return {
    activeMobileLibraryPanel: "details",
    aiGeneration: { activeJobsCount: 0, failedJobsCount: 0, runtimeErrorDetail: null, workspaceProps: {} },
    clientUpdateRequired: null,
    currentNovel: { novelId: "novel-a", title: "作品" },
    error: null,
    episodeDisplayLookup: new Map(),
    fetcher,
    filteredNovelsCount: 1,
    googleBooksConfigNotice: null,
    isInitialLoading: false,
    isMobileLibraryViewport: false,
    isNovelLoading: false,
    isShowingAllBookmarks: false,
    libraryControls: { options: defaultLibraryOptions, sites: [], authors: [], onChange: vi.fn() },
    libraryFilterQuery: "",
    libraryNotice: null,
    libraryPagination: { currentPage: 1, totalPages: 1, totalItems: 1, startItemNumber: 1, endItemNumber: 1 },
    novelPublications: {
      displayCoverEntryId: null,
      entries: [],
      isLoading: false,
      saveEntry: vi.fn(),
      createEntry: vi.fn(),
      setDisplayCover: vi.fn(),
      savingEntryId: null
    },
    novelsCount: 1,
    onBackToLibrary: vi.fn(),
    onClearLibraryFilter: vi.fn(),
    onDeleteBookmark: vi.fn(),
    onLibraryFilterQueryChange: vi.fn(),
    onLibraryPageChange: vi.fn(),
    onOpenBookmark: vi.fn(),
    onOpenEpisode: vi.fn(),
    onOpenLastRead: vi.fn(),
    onOpenNovelToc: vi.fn(),
    onSelectNovel: vi.fn(),
    readerBookmarks: {
      bookmarks: [],
      latestBookmark: null,
      pendingBookmarkId: null,
      visibleBookmarks: []
    },
    readerToc: {
      preferFriendlyEpisodeLabels: false,
      toc: null,
      tocPagination: { currentPage: 1, totalPages: 1, totalItems: 0, startItemNumber: 0, endItemNumber: 0 },
      visibleTocEpisodes: []
    },
    runtimeStatus: { checkedAt: "2026-07-01T00:00:00.000Z", services: [], status: "ok" },
    runtimeStatusLabel: "正常",
    selectedNovelId: "novel-a",
    setIsShowingAllBookmarks: vi.fn(),
    setTocPage: vi.fn(),
    viewerBuildCommitDate: "2026-07-01",
    viewerBuildSummary: "build",
    visibleLibraryNovels: [],
    ...overrides
  } as Parameters<typeof useLibraryShellModel>[0] & { fetcher: ReturnType<typeof createFetcherModel> };
}

describe("useLibraryShellModel", () => {
  let root: Root | null = null;

  afterEach(async () => {
    await act(async () => {
      root?.unmount();
      await Promise.resolve();
    });
    root = null;
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("assembles desktop management and library props", async () => {
    installDom();
    const input = createInput();
    const rendered = await renderHookHarness(input);
    root = rendered.root;
    const model = rendered.model;
    expect(model.libraryScreenProps.tocPanelProps?.currentNovel).toBe(input.currentNovel);
    expect(model.libraryScreenProps.libraryPanelProps.onOpenNovelToc).toBeUndefined();

    expect(model.libraryScreenProps.libraryPanelProps.onUpdateNovels).toBe(input.fetcher.handleUpdateNovels);
    expect(model.queue.fetcherQueue).toBe(input.fetcher.fetcherQueue);
  });

  it("does not show the previous novel's episodes while switching works", async () => {
    installDom();
    const input = createInput();
    input.readerToc.toc = { novelId: "previous" } as NonNullable<typeof input.readerToc.toc>;
    const rendered = await renderHookHarness(input);
    root = rendered.root;
    expect(rendered.model.libraryScreenProps.tocPanelProps?.toc).toBeNull();
  });

  it("keeps the mobile list separate from work details", async () => {
    installDom();
    const input = createInput({
      activeMobileLibraryPanel: "library",
      isMobileLibraryViewport: true,
    });
    const rendered = await renderHookHarness(input);
    root = rendered.root;
    const model = rendered.model;

    expect(model.libraryScreenProps.tocPanelProps).toBeNull();
    expect(model.libraryScreenProps.libraryPanelProps.onOpenNovelToc).toBe(input.onOpenNovelToc);
  });

  it("passes the selected work to the single-pane table of contents", async () => {
    installDom();
    const input = createInput({ isMobileLibraryViewport: true, activeMobileLibraryPanel: "details" });
    const rendered = await renderHookHarness(input);
    root = rendered.root;
    const details = rendered.model.libraryScreenProps.tocPanelProps;
    expect(details?.currentNovel).toBe(input.currentNovel);
    expect(details?.isMobileLibraryViewport).toBe(true);
    expect(details?.onBackToLibrary).toBe(input.onBackToLibrary);
  });
});
