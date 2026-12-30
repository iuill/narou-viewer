import { act, createElement } from "react";
import { createRoot, type Root } from "react-dom/client";
import { JSDOM } from "jsdom";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { LibraryShellProps } from "../src/screens/LibraryShell";
import { LibraryShell } from "../src/screens/LibraryShell";
import { QueuePanel } from "../src/screens/library/QueuePanel";

vi.mock("../src/LibraryScreen", () => ({
  LibraryScreen: () => createElement("section", { "data-component": "library-screen" })
}));

vi.mock("../src/LibraryPanel", () => ({
  LibraryPanel: ({ section }: { section: string }) => createElement("section", { "data-section": section })
}));

function installDom() {
  const dom = new JSDOM('<!doctype html><html><body><div id="root"></div></body></html>', {
    url: "http://localhost/"
  });
  vi.stubGlobal("window", dom.window);
  vi.stubGlobal("document", dom.window.document);
  vi.stubGlobal("navigator", dom.window.navigator);
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  return dom;
}

function createBaseProps(overrides: Partial<LibraryShellProps> = {}): LibraryShellProps {
  return {
    aiGeneration: {
      activeJobsCount: 0,
      runtimeErrorDetail: null,
      workspaceProps: { activeView: null, onClose: vi.fn(), onOpenView: vi.fn() } as unknown as LibraryShellProps["aiGeneration"]["workspaceProps"]
    },
    onBackToLibrary: vi.fn(),
    isMobileLibraryViewport: false,
    libraryScreenProps: {} as LibraryShellProps["libraryScreenProps"],
    queue: {
      runningFetcherTasks: [],
      fetcherQueue: { available: true, running: false, total: 0, webWorker: 0, worker: 0 },
      fetcherStatusCheckedAt: null,
      fetcherStatusError: null,
      fetcherTasksFailedCount: 0,
      fetcherUpdateNotice: null,
      hasFetcherStatus: true,
      queuedTaskPreviewEntries: [],
      queueStatusLabel: "待機中",
      recentFailedFetcherTaskPreviewEntries: [],
    },
    status: {
      clientUpdateRequired: null,
      error: null,
      formatDate: (value) => value ?? "確認中",
      googleBooksConfigNotice: null,
      runtimeStatus: {
        checkedAt: "2026-01-01T00:00:00Z",
        services: [],
        status: "ok"
      },
      runtimeStatusLabel: "正常",
      viewerBuildCommitDate: "2026-01-01",
      viewerBuildSummary: "test-build"
    },
    ...overrides
  };
}

describe("LibraryShell", () => {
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

  it("keeps the library mounted while switching tabs and restores focus on cancel", async () => {
    const dom = installDom();
    const proto = dom.window.HTMLDialogElement.prototype;
    proto.showModal = function () { this.open = true; };
    proto.close = function () { this.open = false; };
    const container = dom.window.document.getElementById("root") as HTMLElement;
    const props = createBaseProps();
    root = createRoot(container);
    await act(async () => root?.render(createElement(LibraryShell, props)));
    const screen = container.querySelector("[data-component=library-screen]");
    expect(container.querySelectorAll('[aria-haspopup="dialog"]')).toHaveLength(1);
    const trigger = container.querySelector<HTMLButtonElement>('[aria-label="管理"]');
    if (!trigger) throw new Error("管理ボタンがありません");
    await act(async () => trigger.click());
    const dialog = container.querySelector<HTMLDialogElement>("dialog");
    if (!dialog) throw new Error("管理パネルがありません");
    expect(dialog.open).toBe(true);
    expect(dialog.querySelector('[aria-selected="true"]')?.textContent).toBe("ダウンロード");
    await act(async () => dialog.querySelector<HTMLButtonElement>("#management-tab-ai")?.click());
    expect(props.aiGeneration.workspaceProps.onOpenView).toHaveBeenCalledWith("jobs");
    expect(container.querySelector("dialog")).toBe(dialog);
    expect(container.querySelector("[data-component=library-screen]")).toBe(screen);
    await act(async () => {
      dialog.dispatchEvent(new dom.window.Event("cancel", { cancelable: true }));
    });
    expect(container.querySelector("dialog")).toBeNull();
    expect(dom.window.document.activeElement).toBe(trigger);
  });

  it("管理ボタンに処理件数を合計して表示し、現在のAI設定エラーや動作異常を優先する", async () => {
    const dom = installDom();
    const container = dom.window.document.getElementById("root") as HTMLElement;
    const props = createBaseProps();
    props.aiGeneration.activeJobsCount = 2;
    props.queue.fetcherQueue = { available: true, running: true, total: 3, webWorker: 0, worker: 1 };
    root = createRoot(container);
    await act(async () => root?.render(createElement(LibraryShell, props)));
    const button = container.querySelector('[aria-label="管理"]');
    expect(button?.querySelector(".management-badge")?.textContent).toBe("5");
    expect(button?.getAttribute("aria-description")).toBe("ダウンロード 3件、AI処理 2件");
    props.aiGeneration.runtimeErrorDetail = "AI設定エラー";
    await act(async () => root?.render(createElement(LibraryShell, props)));
    expect(button?.querySelector(".management-badge")?.textContent).toBe("!");
    expect(button?.getAttribute("aria-description")).toContain("AI機能の確認が必要です");
    props.aiGeneration.runtimeErrorDetail = null;
    props.status.runtimeStatus = { checkedAt: "2026-01-01T00:01:00Z", services: [], status: "error" };
    await act(async () => root?.render(createElement(LibraryShell, props)));
    expect(button?.querySelector(".management-badge")?.textContent).toBe("!");
    expect(button?.getAttribute("aria-description")).toBe("ダウンロード 3件、AI処理 2件、動作状況の確認が必要です");
  });

  it("renders queue detail branches for empty, active, and failed tasks", async () => {
    const dom = installDom();
    const rootElement = dom.window.document.getElementById("root");
    if (!rootElement) {
      throw new Error("root element not found");
    }
    const onScrollToQueueProgress = vi.fn();
    root = createRoot(rootElement);

    await act(async () => {
      root?.render(
        createElement(QueuePanel, {
          formatDate: (value: string | null) => value ?? "確認中",
          onScrollToQueueProgress,
          queue: {
            runningFetcherTasks: [{
              completedAt: null,
              currentStep: 1,
              elapsedTime: null,
              errorMessage: null,
              failedEpisodeId: null,
              id: "current",
              novelAuthor: null,
              novelId: null,
              novelIds: [],
              novelTitle: null,
              message: "取得中",
              progress: 50,
              resumeEpisodeId: null,
              savedEpisodeCount: null,
              startedAt: null,
              status: "running",
              target: "作品",
              totalSteps: 2,
              type: "download",
              warnings: []
            }],
            fetcherQueue: { available: true, running: true, total: 2, webWorker: 0, worker: 2 },
            fetcherStatusCheckedAt: "2026-07-01T00:00:00.000Z",
            fetcherStatusError: "一部取得失敗",
            fetcherTasksFailedCount: 1,
            fetcherUpdateNotice: null,
            hasFetcherStatus: true,
            queuedTaskPreviewEntries: [
              {
                key: "queued",
                task: {
                  completedAt: null,
                  currentStep: null,
                  elapsedTime: null,
                  errorMessage: null,
                  failedEpisodeId: null,
                  id: "queued",
                  message: null,
                  novelAuthor: null,
                  novelId: null,
                  novelIds: ["1"],
                  novelTitle: null,
                  progress: null,
                  resumeEpisodeId: null,
                  savedEpisodeCount: null,
                  startedAt: null,
                  status: "queued",
                  target: "待機作品",
                  totalSteps: null,
                  type: "resume",
                  warnings: []
                }
              }
            ],
            queueStatusLabel: "稼働中",
            recentFailedFetcherTaskPreviewEntries: [
              {
                key: "failed",
                task: {
                  completedAt: null,
                  currentStep: null,
                  elapsedTime: null,
                  errorMessage: "boom",
                  failedEpisodeId: "2",
                  id: "failed",
                  message: null,
                  novelAuthor: null,
                  novelId: null,
                  novelIds: [],
                  novelTitle: null,
                  progress: null,
                  resumeEpisodeId: "2",
                  savedEpisodeCount: null,
                  startedAt: null,
                  status: "failed",
                  target: "失敗作品",
                  totalSteps: null,
                  type: "update",
                  warnings: []
                }
              }
            ],
          }
        })
      );
    });

    expect(rootElement.textContent).toContain("一部取得失敗");
    expect(rootElement.textContent).toContain("作品");
    expect(rootElement.textContent).toContain("待機作品");
    expect(rootElement.textContent).toContain("失敗作品");

    const detailButton = rootElement.querySelector<HTMLButtonElement>(".queue-detail-button");
    await act(async () => {
      detailButton?.dispatchEvent(new dom.window.MouseEvent("click", { bubbles: true }));
    });
    expect(onScrollToQueueProgress).toHaveBeenCalled();
  });
});
