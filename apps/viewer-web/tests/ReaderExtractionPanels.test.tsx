import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, type ComponentProps, type ReactNode } from "react";
import { createRoot, type Root } from "react-dom/client";
import { JSDOM } from "jsdom";
import { ReaderCharacterSummaryPanel } from "../src/ReaderCharacterSummaryPanel";
import { ReaderExtractionJobs } from "../src/ReaderExtractionJobs";
import { ReaderTermListPanel } from "../src/ReaderTermListPanel";
import type { ExtractionJobSummary } from "../src/features/extraction/types";

const firstEpisodeId = "0000000000000000001";

function ungeneratedPanelProps(): Omit<ComponentProps<typeof ReaderCharacterSummaryPanel>, "data"> {
  return {
    activeJobs: [],
    canClear: false,
    canGenerate: true,
    completedJobs: [],
    controllingJobId: null,
    defaultUpToEpisodeOrder: null,
    error: null,
    formatEpisodeOrderLabel: (episodeId) => episodeId === firstEpisodeId ? "1" : episodeId,
    includeCurrentEpisode: false,
    isClearing: false,
    isLoading: false,
    isSubmitting: false,
    listControls: { category: "all", pending: false, changeCategory: vi.fn(), changePage: vi.fn() },
    notice: null,
    onClear: vi.fn(),
    onControlJob: vi.fn(),
    onIncludeCurrentEpisodeChange: vi.fn(),
    onRequestedGenerationStrategyChange: vi.fn(),
    onRequestedUpToEpisodeIndexChange: vi.fn(),
    onSubmit: vi.fn(),
    requestedGenerationStrategy: "parallel_identity",
    requestedUpToEpisodeIndex: "",
  };
}

const emptyPage = {
  status: "not_generated",
  novelId: "synthetic-novel",
  upToEpisodeIndex: firstEpisodeId,
  processedUpToEpisodeIndex: null,
  page: { totalCount: 0, filteredCount: 0, offset: 0, limit: 50 },
} as const;

describe("作品ガイドの抽出パネル", () => {
  let dom: JSDOM;
  let container: HTMLElement;
  let root: Root;

  beforeEach(() => {
    dom = new JSDOM('<!doctype html><div id="root"></div>');
    vi.stubGlobal("window", dom.window);
    vi.stubGlobal("document", dom.window.document);
    vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
    const element = dom.window.document.getElementById("root");
    if (!element) throw new Error("root container not found");
    container = element;
    root = createRoot(container);
  });

  afterEach(async () => {
    await act(async () => root.unmount());
    dom.window.close();
    vi.unstubAllGlobals();
  });

  async function render(node: ReactNode) {
    await act(async () => root.render(node));
  }

  function button(label: string): HTMLButtonElement {
    const found = Array.from(container.querySelectorAll("button")).find((candidate) => candidate.textContent === label);
    if (!found) throw new Error(`ボタンが見つかりません: ${label}`);
    return found;
  }

  it.each([
    ["人物", (props) => <ReaderCharacterSummaryPanel {...props} data={{ ...emptyPage, characters: [] }} />],
    ["用語", (props) => <ReaderTermListPanel {...props} data={{ ...emptyPage, terms: [] }} />],
  ] satisfies [string, (props: ReturnType<typeof ungeneratedPanelProps>) => ReactNode][])(
    "%sが未生成のときは参照範囲を目次順で一度だけ案内する",
    async (label, panel) => {
      const props = ungeneratedPanelProps();
      const emptyMessage = `${label}一覧はまだ生成されていません。`;
      await render(panel(props));
      expect(container.textContent?.split("第1話では「現在話を含む」を有効にしてください。")).toHaveLength(2);
      expect(container.textContent).not.toContain("「現在話を含む」を有効にすると第1話を生成できます。");
      expect(container.textContent).not.toContain(emptyMessage);

      await render(panel({ ...props, defaultUpToEpisodeOrder: "1", requestedUpToEpisodeIndex: "1" }));
      expect(container.textContent).toContain(emptyMessage);
      expect(container.textContent?.split("第1話までを参照します。")).toHaveLength(2);
      expect(container.textContent).not.toMatch(/時点までの情報を確認します。|時点の用語です。/);
      expect(container.textContent).not.toContain(firstEpisodeId);
      expect(button("生成データをクリア").disabled).toBe(true);

      await render(panel({
        ...props,
        defaultUpToEpisodeOrder: "1",
        boundaryEpisode: { volumeId: 1, episodeIndex: "10001", chapter: "上巻", subchapter: null, title: "序章" },
      }));
      expect(container.textContent).toContain("上巻 - 序章までを参照します。");
    },
  );

  it("名寄せの段階を表示し、一時停止の応答待ちでは操作を無効にする", async () => {
    const onControlJob = vi.fn();
    const job: ExtractionJobSummary = {
      jobId: "synthetic-identity",
      requestedUpToEpisodeIndex: "1",
      generationMode: "openrouter",
      generationStrategy: "parallel_identity",
      modelId: null,
      status: "running",
      progress: 88,
      progressStage: "awaitingIdentityResolution",
      createdAt: "2026-01-01T00:00:00Z",
      startedAt: "2026-01-01T00:00:00Z",
      finishedAt: null,
      errorMessage: null,
    };
    const renderJob = (activeJob: ExtractionJobSummary, controllingJobId: string | null = null) =>
      render(<ReaderExtractionJobs
        activeJobs={[activeJob]}
        completedJobs={[]}
        controllingJobId={controllingJobId}
        formatEpisodeOrderLabel={(episodeId) => episodeId}
        onControlJob={onControlJob}
      />);

    await renderJob(job);
    expect(container.textContent).toContain("名寄せのAI応答待ち（一括判定）");
    const resolving = { ...job, progressStage: "resolvingIdentityGroups", stageProgress: { completed: 24, total: 87 } };
    await renderJob(resolving);
    expect(container.textContent).toContain("名寄せ中（グループ別） · 24 / 87 グループ");
    expect(container.textContent).not.toContain("名寄せのAI応答待ち（一括判定）");
    await act(async () => button("一時停止").click());
    expect(onControlJob).toHaveBeenCalledExactlyOnceWith(job.jobId, "pause");

    await renderJob(resolving, job.jobId);
    for (const label of ["一時停止", "取消"]) {
      expect(button(label).disabled).toBe(true);
      expect(button(label).getAttribute("aria-busy")).toBe("true");
    }
    await renderJob(resolving);
    expect(button("一時停止").disabled).toBe(false);
    expect(button("取消").disabled).toBe(false);
  });
});
