import { ApiResponseError } from "../src/api/errors";
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, createElement, useState } from "react";
import { createRoot, type Root } from "react-dom/client";
import { JSDOM } from "jsdom";

import { fetchCharacterSummary } from "../src/features/characters/api";
import type { CharacterSummaryResponsePage } from "../src/features/characters/types";
import {
  clearExtraction,
  controlExtractionJob,
  fetchExtractionJobs,
  submitExtraction,
} from "../src/features/extraction/api";
import type { ExtractionJobsResponse } from "../src/features/extraction/types";
import type { TocResponse } from "../src/features/reader/types";
import { fetchTerms } from "../src/features/terms/api";
import type { TermsResponsePage } from "../src/features/terms/types";
import { useExtraction } from "../src/hooks/useExtraction";

vi.mock("../src/features/characters/api", () => ({
  fetchCharacterSummary: vi.fn(),
}));
vi.mock("../src/features/extraction/api", () => ({
  clearExtraction: vi.fn(),
  controlExtractionJob: vi.fn(),
  fetchExtractionJobs: vi.fn(),
  submitExtraction: vi.fn(),
}));
vi.mock("../src/features/terms/api", () => ({ fetchTerms: vi.fn() }));

type HookResult = ReturnType<typeof useExtraction>;

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((nextResolve, nextReject) => {
    resolve = nextResolve;
    reject = nextReject;
  });
  return { promise, reject, resolve };
}

function installDom(): JSDOM {
  const dom = new JSDOM(
    '<!doctype html><html><body><div id="root"></div></body></html>',
    {
      url: "http://localhost/",
    },
  );

  vi.stubGlobal("window", dom.window);
  vi.stubGlobal("document", dom.window.document);
  vi.stubGlobal("navigator", dom.window.navigator);
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);

  return dom;
}

async function flushAsyncWork(): Promise<void> {
  await Promise.resolve();
  await Promise.resolve();
  await Promise.resolve();
}

function createToc(): TocResponse {
  return {
    novelId: "novel-a",
    fetcherWorkId: "novel-a",
    title: "作品",
    author: "著者",
    siteName: "narou",
    tocUrl: null,
    updatedAt: "2026-06-16T00:00:00.000Z",
    story: "",
    totalEpisodes: 3,
    episodes: [
      {
        episodeIndex: "1",
        title: "一",
        chapter: null,
        subchapter: null,
        sourceUrl: null,
        updatedAt: null,
        contentEtag: "toc-1",
        bodyStatus: "complete",
      },
      {
        episodeIndex: "2",
        title: "二",
        chapter: null,
        subchapter: null,
        sourceUrl: null,
        updatedAt: null,
        contentEtag: "toc-2",
        bodyStatus: "complete",
      },
      {
        episodeIndex: "3",
        title: "三",
        chapter: null,
        subchapter: null,
        sourceUrl: null,
        updatedAt: null,
        contentEtag: "toc-3",
        bodyStatus: "complete",
      },
    ],
  };
}

function createTocForNovel(novelId: string): TocResponse {
  return { ...createToc(), novelId, fetcherWorkId: novelId, title: `作品 ${novelId}` };
}

function renderSwitchableHookHarness(onRender: (result: HookResult) => void, notices: string[]) {
  const rootElement = document.getElementById("root");
  if (!rootElement) {
    throw new Error("root element is missing");
  }
  const root = createRoot(rootElement);
  function Harness({ novelId }: { novelId: string }) {
    const [includeCurrentEpisode, onIncludeCurrentEpisodeChange] = useState(false);
    const [activeTab, setActiveTab] = useState<"characters" | "terms" | null>(null);
    const result = useExtraction({
      includeCurrentEpisode,
      onIncludeCurrentEpisodeChange,
      currentTocEpisodeIndex: 2,
      formatEpisodeOrderLabel: (episodeIndex) => episodeIndex,
      activeTab,
      onClosePanel: () => setActiveTab(null),
      onOpenPanel: () => { setActiveTab("characters"); return true; },
      onOpenTermsPanel: () => { setActiveTab("terms"); return true; },
      screenMode: "reader",
      selectedNovelId: novelId,
      setReaderNotice: (nextNotice) => {
        if (typeof nextNotice !== "function" && nextNotice !== null) {
          notices.push(nextNotice);
        }
      },
      toc: createTocForNovel(novelId),
    });
    onRender(result);
    return null;
  }
  return {
    render: (novelId: string) => root.render(createElement(Harness, { novelId })),
    root,
  };
}

function createReadySummary(
  upToEpisodeIndex: string,
): CharacterSummaryResponsePage {
  return {
    status: "ready",
    novelId: "novel-a",
    upToEpisodeIndex,
    processedUpToEpisodeIndex: upToEpisodeIndex,
    page: { totalCount: 0, filteredCount: 0, offset: 0, limit: 50 },
    characters: [],
  };
}

function createReadyTerms(upToEpisodeIndex: string): TermsResponsePage {
  return {
    status: "ready",
    novelId: "novel-a",
    upToEpisodeIndex,
    processedUpToEpisodeIndex: upToEpisodeIndex,
    page: { totalCount: 0, filteredCount: 0, offset: 0, limit: 50 },
    terms: [],
  };
}

function renderHookHarness(props: {
  currentTocEpisodeIndex?: number;
  toc?: TocResponse;
  onRender: (result: HookResult, notices: string[], openCalls: number) => void;
}): Root {
  const rootElement = document.getElementById("root");
  if (!rootElement) {
    throw new Error("root element is missing");
  }

  const notices: string[] = [];
  let openCalls = 0;

  function Harness() {
    const [includeCurrentEpisode, onIncludeCurrentEpisodeChange] = useState(false);
    const [activeTab, setActiveTab] = useState<"characters" | "terms" | null>(null);
    const result = useExtraction({
      includeCurrentEpisode,
      onIncludeCurrentEpisodeChange,
      currentTocEpisodeIndex: props.currentTocEpisodeIndex ?? 1,
      formatEpisodeOrderLabel: (episodeIndex) => episodeIndex,
      activeTab,
      onClosePanel: () => setActiveTab(null),
      onOpenPanel: () => {
        openCalls += 1;
        setActiveTab("characters");
        return true;
      },
      onOpenTermsPanel: () => { setActiveTab("terms"); return true; },
      screenMode: "reader",
      selectedNovelId: "novel-a",
      setReaderNotice: (nextNotice) => {
        if (typeof nextNotice === "function") {
          return;
        }
        if (nextNotice !== null) {
          notices.push(nextNotice);
        }
      },
      toc: props.toc ?? createToc(),
    });
    props.onRender(result, notices, openCalls);
    return null;
  }

  const root = createRoot(rootElement);
  root.render(createElement(Harness));
  return root;
}

describe("useExtraction", () => {
  afterEach(() => {
    vi.clearAllMocks();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  const runningJob = {
    jobId: "ongoing",
    requestedUpToEpisodeIndex: "3",
    generationMode: "openrouter" as const,
    generationStrategy: "parallel_identity" as const,
    modelId: null,
    status: "running" as const,
    progressStage: "resolvingIdentities",
    createdAt: "2026-07-11T00:00:00Z",
    startedAt: "2026-07-11T00:00:01Z",
    finishedAt: null,
    errorMessage: null,
  };

  it("offers explicit clearing for legacy YAML without submitting a regeneration", async () => {
    const dom = installDom();
    vi.mocked(fetchExtractionJobs).mockResolvedValue({ jobs: [], legacyYaml: true });
    vi.mocked(fetchCharacterSummary).mockRejectedValue(new Error("旧形式"));
    let latest!: HookResult;
    let root!: Root;
    await act(async () => {
      root = renderHookHarness({ currentTocEpisodeIndex: 2, onRender: (result) => { latest = result; } });
    });
    await act(async () => latest.handleOpen());
    expect(latest.notice).toContain("生成データをクリア");
    expect(latest.canClear).toBe(true);
    expect(latest.canGenerate).toBe(false);
    await act(async () => { await latest.handleGenerate(); });
    expect(submitExtraction).not.toHaveBeenCalled();
    expect(clearExtraction).not.toHaveBeenCalled();
    await act(async () => root.unmount());
    dom.window.close();
  });

  it("loads and polls existing progress on the first episode without requesting a spoiler boundary", async () => {
    const dom = installDom();
    const timers = vi.spyOn(dom.window, "setTimeout");
    vi.mocked(fetchExtractionJobs)
      .mockResolvedValueOnce({ jobs: [runningJob] })
      .mockResolvedValue({ jobs: [{ ...runningJob, progressStage: "mergingCharacters" }] });
    let latest!: HookResult;
    let root!: Root;
    await act(async () => {
      root = renderHookHarness({ currentTocEpisodeIndex: 0, onRender: (result) => { latest = result; } });
    });
    await act(async () => {
      await latest.handleOpenTerms();
    });
    expect(latest.activeJobs[0]?.progressStage).toBe("resolvingIdentities");
    expect(fetchCharacterSummary).not.toHaveBeenCalled();
    expect(fetchTerms).not.toHaveBeenCalled();
    const poll = timers.mock.calls.find(([, delay]) => delay === 2000)?.[0];
    expect(typeof poll).toBe("function");
    await act(async () => {
      if (typeof poll === "function") poll();
      await flushAsyncWork();
    });
    expect(latest.activeJobs[0]?.progressStage).toBe("mergingCharacters");
    await act(async () => root.unmount());
  });

  it("tracks the job being paused until its request settles", async () => {
    const dom = installDom();
    const pause = deferred<Awaited<ReturnType<typeof controlExtractionJob>>>();
    vi.mocked(controlExtractionJob).mockReturnValueOnce(pause.promise);
    vi.mocked(fetchExtractionJobs).mockResolvedValue({ jobs: [runningJob] });

    let latest!: HookResult;
    let root!: Root;
    await act(async () => {
      root = renderHookHarness({ currentTocEpisodeIndex: 0, onRender: (result) => { latest = result; } });
    });
    try {
      await act(async () => latest.handleOpen());
      let operation!: Promise<void>;
      await act(async () => { operation = latest.handleControlJob(runningJob.jobId, "pause"); });
      expect(controlExtractionJob).toHaveBeenCalledExactlyOnceWith("novel-a", runningJob.jobId, "pause");
      expect(latest.controllingJobId).toBe(runningJob.jobId);

      await act(async () => {
        pause.resolve({ ...runningJob, status: "pausing" });
        await operation;
      });
      expect(latest.controllingJobId).toBeNull();
    } finally {
      await act(async () => root.unmount());
      dom.window.close();
    }
  });

  it("loads only the active tab, preserves its cache, and shows jobs independently of list failures", async () => {
    installDom();
    const terms = deferred<TermsResponsePage>();
    vi.mocked(fetchExtractionJobs).mockResolvedValue({ jobs: [runningJob] });
    vi.mocked(fetchCharacterSummary).mockResolvedValue(createReadySummary("2"));
    vi.mocked(fetchTerms).mockReturnValue(terms.promise);
    let latest!: HookResult;
    let root!: Root;
    await act(async () => {
      root = renderHookHarness({ currentTocEpisodeIndex: 2, onRender: (result) => { latest = result; } });
    });
    await act(async () => {
      latest.handleOpen();
      await flushAsyncWork();
    });
    expect(latest.isLoading).toBe(false);
    expect(latest.data?.status).toBe("ready");
    expect(fetchTerms).not.toHaveBeenCalled();
    expect(latest.activeJobs[0]?.jobId).toBe(runningJob.jobId);
    await act(async () => latest.handleOpenTerms());
    expect(latest.isLoading).toBe(true);
    expect(latest.termsData).toBeNull();
    expect(fetchCharacterSummary).toHaveBeenCalledTimes(1);
    await act(async () => {
      terms.reject(new Error("用語一覧を読み込めませんでした。"));
      await flushAsyncWork();
    });
    expect(latest.error).toBe("用語一覧を読み込めませんでした。");
    expect(latest.isLoading).toBe(false);
    expect(latest.activeJobs[0]?.jobId).toBe(runningJob.jobId);
    await act(async () => latest.handleOpen());
    expect(fetchCharacterSummary).toHaveBeenCalledTimes(1);
    expect(latest.data?.status).toBe("ready");
    expect(latest.error).toBeNull();
    await act(async () => root.unmount());
  });

  it("polls jobs sequentially and refreshes only the visible list after completion", async () => {
    const dom = installDom();
    const scheduledTimers = new Map<
      number,
      { callback: () => void; delay: number | undefined }
    >();
    let nextTimeoutId = 1;
    vi.spyOn(dom.window, "setTimeout").mockImplementation(
      (handler, timeout) => {
        const timeoutId = nextTimeoutId;
        nextTimeoutId += 1;
        if (typeof handler === "function") {
          scheduledTimers.set(timeoutId, { callback: handler, delay: timeout });
        }
        return timeoutId;
      },
    );
    vi.spyOn(dom.window, "clearTimeout").mockImplementation((timeoutId) => {
      scheduledTimers.delete(Number(timeoutId));
    });
    const timersWithDelay = (delay: number) =>
      [...scheduledTimers.entries()].filter(
        ([, timer]) => timer.delay === delay,
      );
    const runNextTimer = (delay: number) => {
      const nextTimer = timersWithDelay(delay)[0];
      expect(nextTimer).toBeDefined();
      if (!nextTimer) {
        return;
      }
      scheduledTimers.delete(nextTimer[0]);
      nextTimer[1].callback();
    };

    const runningJob = {
      jobId: "job-running",
      requestedUpToEpisodeIndex: "2",
      generationMode: "openrouter" as const,
      generationStrategy: "parallel_identity" as const,
      modelId: "synthetic/model",
      status: "running" as const,
      progress: 35,
      generatedCharacterCount: 10,
      generatedTermCount: 20,
      createdAt: "2026-07-11T00:00:00Z",
      startedAt: "2026-07-11T00:00:01Z",
      finishedAt: null,
      errorMessage: null,
    };
    const delayedPoll = deferred<ExtractionJobsResponse>();
    let jobRequestCount = 0;
    let inFlightJobRequests = 0;
    let maxInFlightJobRequests = 0;
    vi.mocked(fetchExtractionJobs).mockImplementation(async () => {
      jobRequestCount += 1;
      inFlightJobRequests += 1;
      maxInFlightJobRequests = Math.max(
        maxInFlightJobRequests,
        inFlightJobRequests,
      );
      try {
        if (jobRequestCount === 1) {
          return { jobs: [runningJob] };
        }
        if (jobRequestCount === 2) {
          throw new Error("ジョブ状態の取得に失敗しました。");
        }
        if (jobRequestCount === 3) {
          return await delayedPoll.promise;
        }
        return {
          jobs: [
            {
              ...runningJob,
              status: "completed",
              progress: 100,
              finishedAt: "2026-07-11T00:00:10Z",
            },
          ],
        };
      } finally {
        inFlightJobRequests -= 1;
      }
    });
    const delayedCompletionSummary = deferred<CharacterSummaryResponsePage>();
    let summaryRequestCount = 0;
    vi.mocked(fetchCharacterSummary).mockImplementation(async () => {
      summaryRequestCount += 1;
      if (summaryRequestCount === 2) {
        return await delayedCompletionSummary.promise;
      }
      return createReadySummary("2");
    });
    vi.mocked(fetchTerms).mockResolvedValue(createReadyTerms("2"));

    let latest: HookResult | null = null;
    let root: Root | null = null;
    await act(async () => {
      root = renderHookHarness({
        currentTocEpisodeIndex: 2,
        onRender: (result) => {
          latest = result;
        },
      });
      await flushAsyncWork();
    });

    expect(timersWithDelay(4000)).toHaveLength(0);

    await act(async () => {
      await latest?.handleOpen();
      await flushAsyncWork();
    });

    expect(timersWithDelay(2000)).toHaveLength(1);
    expect(fetchCharacterSummary).toHaveBeenCalledTimes(1);
    expect(fetchTerms).not.toHaveBeenCalled();

    await act(async () => {
      runNextTimer(2000);
      await flushAsyncWork();
    });

    expect(jobRequestCount).toBe(2);
    expect(maxInFlightJobRequests).toBe(1);
    expect(latest?.error).toBe("ジョブ状態の取得に失敗しました。");
    expect(timersWithDelay(2000)).toHaveLength(1);

    await act(async () => {
      runNextTimer(2000);
      await flushAsyncWork();
    });

    expect(jobRequestCount).toBe(3);
    expect(timersWithDelay(2000)).toHaveLength(0);

    await act(async () => {
      delayedPoll.resolve({
        jobs: [
          {
            ...runningJob,
            progress: 75,
            generatedCharacterCount: 30,
            generatedTermCount: 60,
          },
        ],
      });
      await delayedPoll.promise;
      await flushAsyncWork();
    });

    expect(latest?.activeJobs[0]?.progress).toBe(75);
    expect(latest?.error).toBeNull();
    expect(timersWithDelay(2000)).toHaveLength(1);
    expect(fetchCharacterSummary).toHaveBeenCalledTimes(1);
    expect(fetchTerms).not.toHaveBeenCalled();

    await act(async () => {
      runNextTimer(2000);
      await flushAsyncWork();
    });

    expect(maxInFlightJobRequests).toBe(1);
    expect(jobRequestCount).toBe(4);
    expect(timersWithDelay(4000)).toHaveLength(1);
    expect(fetchCharacterSummary).toHaveBeenCalledTimes(2);
    expect(fetchTerms).not.toHaveBeenCalled();
    expect(latest?.isLoading).toBe(true);
    expect(latest?.data?.status).toBe("ready");

    await act(async () => {
      runNextTimer(4000);
      await flushAsyncWork();
    });

    expect(fetchCharacterSummary).toHaveBeenCalledTimes(2);
    expect(fetchTerms).not.toHaveBeenCalled();
    expect(jobRequestCount).toBe(5);
    expect(timersWithDelay(4000)).toHaveLength(1);

    await act(async () => {
      delayedCompletionSummary.resolve(createReadySummary("2"));
      await delayedCompletionSummary.promise;
      await flushAsyncWork();
      await flushAsyncWork();
    });

    expect(latest?.activeJobs).toHaveLength(0);
    expect(fetchCharacterSummary).toHaveBeenCalledTimes(2);
    expect(fetchTerms).not.toHaveBeenCalled();

    await act(async () => {
      root?.unmount();
    });
  });

  it("opens at the previous episode by default and keeps partial extraction data visible", async () => {
    installDom();
    const jobs: ExtractionJobsResponse = { jobs: [] };
    vi.mocked(fetchExtractionJobs).mockResolvedValue(jobs);
    vi.mocked(fetchTerms).mockResolvedValue(createReadyTerms("2"));
    vi.mocked(fetchCharacterSummary).mockResolvedValue({
      status: "partial",
      novelId: "novel-a",
      upToEpisodeIndex: "2",
      processedUpToEpisodeIndex: "1",
      page: { totalCount: 0, filteredCount: 0, offset: 0, limit: 50 },
      characters: [],
    });

    let latest: HookResult | null = null;
    let openCalls = 0;
    let root: Root | null = null;
    await act(async () => {
      root = renderHookHarness({
        currentTocEpisodeIndex: 2,
        onRender: (result, _notices, nextOpenCalls) => {
          latest = result;
          openCalls = nextOpenCalls;
        },
      });
      await flushAsyncWork();
    });

    await act(async () => {
      await latest?.handleOpen();
      await flushAsyncWork();
    });

    expect(openCalls).toBe(1);
    expect(fetchCharacterSummary).toHaveBeenCalledWith("novel-a", "2", { category: "main", page: 1 }, expect.any(AbortSignal));
    expect(fetchCharacterSummary).toHaveBeenCalledTimes(1);
    expect(latest?.data?.status).toBe("partial");
    expect(latest?.notice).toContain(
      "第1話時点までの生成済み人物一覧を表示しています。",
    );

    await act(async () => {
      root?.unmount();
    });
  });

  it("keeps incompatible jobs visible as non-active recovery history", async () => {
    installDom();
    const incompatibleJob = {
      jobId: "future-job",
      requestedUpToEpisodeIndex: "",
      generationMode: null,
      generationStrategy: null,
      modelId: null,
      status: "incompatible" as const,
      createdAt: "",
      startedAt: null,
      finishedAt: null,
      errorMessage: "この抽出 job は現在の build と互換性がないため、変更せず保持されています。",
    };
    vi.mocked(fetchExtractionJobs).mockResolvedValue({ jobs: [incompatibleJob] });
    vi.mocked(fetchCharacterSummary).mockResolvedValue(createReadySummary("2"));
    vi.mocked(fetchTerms).mockResolvedValue(createReadyTerms("2"));

    let latest: HookResult | null = null;
    let root: Root | null = null;
    await act(async () => {
      root = renderHookHarness({
        currentTocEpisodeIndex: 2,
        onRender: (result) => {
          latest = result;
        },
      });
      await flushAsyncWork();
    });

    await act(async () => {
      await latest?.handleOpen();
      await flushAsyncWork();
    });

    expect(latest?.activeJobs).toEqual([]);
    expect(latest?.completedJobs).toEqual([incompatibleJob]);
    expect(latest?.completedJobs[0]?.errorMessage).toContain("互換性がない");

    await act(async () => {
      root?.unmount();
    });
  });

  it("submits a character summary job and refreshes the panel", async () => {
    installDom();
    vi.mocked(fetchExtractionJobs).mockResolvedValue({ jobs: [] });
    vi.mocked(fetchCharacterSummary).mockResolvedValue(createReadySummary("2"));
    vi.mocked(fetchTerms).mockResolvedValue(createReadyTerms("2"));
    vi.mocked(submitExtraction).mockResolvedValue({
      jobId: "job-a",
      generationStrategy: "parallel_identity",
      message: "生成を開始しました。",
      requestedUpToEpisodeIndex: "2",
      status: "queued",
    });

    let latest: HookResult | null = null;
    let latestNotices: string[] = [];
    let root: Root | null = null;
    await act(async () => {
      root = renderHookHarness({
        currentTocEpisodeIndex: 2,
        onRender: (result, notices) => {
          latest = result;
          latestNotices = notices;
        },
      });
      await flushAsyncWork();
    });

    await act(async () => latest?.handleOpen());
    await act(async () => {
      latest?.setRequestedUpToEpisodeIndex("2");
      await flushAsyncWork();
      await latest?.handleGenerate();
      await flushAsyncWork();
    });

    expect(submitExtraction).toHaveBeenCalledWith("novel-a", {
      generationStrategy: "parallel_identity",
      upToEpisodeIndex: "2",
    });
    expect(fetchCharacterSummary).toHaveBeenCalledWith("novel-a", "2", { category: "main", page: 1 }, expect.any(AbortSignal));
    expect(latestNotices).toContain("生成を開始しました。");

    await act(async () => {
      root?.unmount();
    });
  });

  it("reports a partial term boundary without replacing it with another request", async () => {
    installDom();
    vi.mocked(fetchExtractionJobs).mockResolvedValue({ jobs: [] });
    vi.mocked(fetchCharacterSummary).mockResolvedValue(createReadySummary("2"));
    vi.mocked(fetchTerms).mockResolvedValue({
      status: "partial",
      novelId: "novel-a",
      upToEpisodeIndex: "2",
      processedUpToEpisodeIndex: "1",
      page: { totalCount: 0, filteredCount: 0, offset: 0, limit: 50 },
      terms: [],
    });

    let latest: HookResult | null = null;
    let root: Root | null = null;
    await act(async () => {
      root = renderHookHarness({
        currentTocEpisodeIndex: 2,
        onRender: (result) => {
          latest = result;
        },
      });
      await flushAsyncWork();
    });
    await act(async () => {
      await latest?.handleOpenTerms();
      await flushAsyncWork();
    });

    expect(fetchCharacterSummary).not.toHaveBeenCalled();
    expect(latest?.termsData?.upToEpisodeIndex).toBe("2");
    expect(latest?.termsData?.status).toBe("partial");
    expect(latest?.notice).toContain(
      "第1話時点までの生成済み用語一覧を表示しています。",
    );
    expect(vi.mocked(fetchTerms).mock.calls.every(([, episodeIndex]) => episodeIndex === "2")).toBe(true);
    await act(async () => root?.unmount());
  });

  it("shows the legacy YAML notice before the job list is available", async () => {
    installDom();
    vi.mocked(fetchExtractionJobs).mockImplementation(() => new Promise(() => {}));
    vi.mocked(fetchCharacterSummary).mockRejectedValue(
      new ApiResponseError("生成データをクリアしてください。", 409, "EXTRACTION_LEGACY_YAML", null, null, false),
    );

    let latest: HookResult | null = null;
    let root: Root | null = null;
    await act(async () => {
      root = renderHookHarness({
        currentTocEpisodeIndex: 2,
        onRender: (result) => {
          latest = result;
        },
      });
      await flushAsyncWork();
    });
    await act(async () => {
      await latest?.handleOpen();
      await flushAsyncWork();
    });
    expect(latest?.notice).toContain("生成データをクリア");
    expect(latest?.error).toBeNull();
    expect(latest?.canGenerate).toBe(false);
    expect(latest?.canClear).toBe(true);
    await act(async () => root?.unmount());
  });

  it("switches the extraction boundary between the current and previous episode", async () => {
    installDom();
    vi.mocked(fetchExtractionJobs).mockResolvedValue({ jobs: [] });
    vi.mocked(fetchCharacterSummary).mockImplementation(async (_novelId, episodeIndex) => createReadySummary(episodeIndex));
    vi.mocked(fetchTerms).mockImplementation(async (_novelId, episodeIndex) => createReadyTerms(episodeIndex));

    const toc = createToc();
    toc.episodes = toc.episodes.map((episode) => ({ ...episode, episodeIndex: episode.episodeIndex.padStart(19, "0") }));
    let latest: HookResult | null = null;
    let root: Root | null = null;
    await act(async () => {
      root = renderHookHarness({
        currentTocEpisodeIndex: 2,
        toc,
        onRender: (result) => {
          latest = result;
        },
      });
      await flushAsyncWork();
    });

    await act(async () => latest?.handleOpen());
    expect(latest?.includeCurrentEpisode).toBe(false);
    expect(latest?.defaultUpToEpisodeOrder).toBe("2");
    expect(fetchCharacterSummary).toHaveBeenCalledWith("novel-a", "0000000000000000002", { category: "main", page: 1 }, expect.any(AbortSignal));
    await act(async () => {
      latest?.setIncludeCurrentEpisode(true);
      await flushAsyncWork();
    });
    expect(latest?.includeCurrentEpisode).toBe(true);
    expect(latest?.defaultUpToEpisodeOrder).toBe("3");
    expect(latest?.requestedUpToEpisodeIndex).toBe("3");
    expect(fetchCharacterSummary).toHaveBeenCalledWith("novel-a", "0000000000000000003", { category: "main", page: 1 }, expect.any(AbortSignal));

    await act(async () => root?.unmount());
  });

  it("does not write an old generation result after switching away and back", async () => {
    installDom();
    const submitA = deferred<Awaited<ReturnType<typeof submitExtraction>>>();
    vi.mocked(submitExtraction).mockReturnValue(submitA.promise);
    vi.mocked(fetchExtractionJobs).mockResolvedValue({ jobs: [] });
    vi.mocked(fetchCharacterSummary).mockImplementation(async (novelId, episodeIndex) => ({
      ...createReadySummary(episodeIndex),
      novelId,
    }));
    vi.mocked(fetchTerms).mockImplementation(async (novelId, episodeIndex) => ({
      ...createReadyTerms(episodeIndex),
      novelId,
    }));

    let latest: HookResult | null = null;
    const notices: string[] = [];
    const harness = renderSwitchableHookHarness((result) => {
      latest = result;
    }, notices);
    await act(async () => {
      harness.render("novel-a");
      await flushAsyncWork();
      latest?.setRequestedUpToEpisodeIndex("2");
      await flushAsyncWork();
    });
    let oldOperation!: Promise<void>;
    await act(async () => {
      oldOperation = latest?.handleGenerate() ?? Promise.resolve();
      await flushAsyncWork();
    });
    await act(async () => {
      harness.render("novel-b");
      await flushAsyncWork();
    });
    await act(async () => {
      harness.render("novel-a");
      await flushAsyncWork();
    });
    await act(async () => {
      await latest?.handleOpen();
      await flushAsyncWork();
    });
    const refreshCallsBeforeOldResult = vi.mocked(fetchCharacterSummary).mock.calls.length;
    await act(async () => {
      submitA.resolve({
        jobId: "old-job-a",
        generationStrategy: "parallel_identity",
        message: "古い生成結果",
        requestedUpToEpisodeIndex: "2",
        status: "queued",
      });
      await oldOperation;
      await flushAsyncWork();
    });

    expect(latest?.data?.novelId).toBe("novel-a");
    expect(vi.mocked(fetchCharacterSummary)).toHaveBeenCalledTimes(refreshCallsBeforeOldResult);
    expect(notices).not.toContain("古い生成結果");
    expect(latest?.isSubmitting).toBe(false);
    await act(async () => harness.root.unmount());
  });

  it("does not write an old clear result into the newly selected novel", async () => {
    installDom();
    const clearA = deferred<Awaited<ReturnType<typeof clearExtraction>>>();
    vi.mocked(clearExtraction).mockReturnValue(clearA.promise);
    vi.mocked(fetchExtractionJobs).mockResolvedValue({ jobs: [] });
    vi.mocked(fetchCharacterSummary).mockImplementation(async (novelId, episodeIndex) => ({
      ...createReadySummary(episodeIndex),
      novelId,
    }));
    vi.mocked(fetchTerms).mockImplementation(async (novelId, episodeIndex) => ({
      ...createReadyTerms(episodeIndex),
      novelId,
    }));

    let latest: HookResult | null = null;
    const notices: string[] = [];
    const harness = renderSwitchableHookHarness((result) => {
      latest = result;
    }, notices);
    await act(async () => {
      harness.render("novel-a");
      await flushAsyncWork();
      await latest?.handleOpen();
      await flushAsyncWork();
    });
    let oldOperation!: Promise<void>;
    await act(async () => {
      oldOperation = latest?.handleClear() ?? Promise.resolve();
      await flushAsyncWork();
    });
    await act(async () => {
      harness.render("novel-b");
      await flushAsyncWork();
    });
    await act(async () => {
      await latest?.handleOpen();
      await flushAsyncWork();
    });
    const refreshCallsBeforeOldResult = vi.mocked(fetchCharacterSummary).mock.calls.length;
    await act(async () => {
      clearA.resolve({
        message: "古いクリア結果",
        characterProfileDeleted: true,
        characterEventsDeleted: true,
        termProfileDeleted: true,
        extractionJobsDeleted: 1,
        extractionJobIndexDeleted: true,
        extractionCheckpointsDeleted: 0,
      });
      await oldOperation;
      await flushAsyncWork();
    });

    expect(latest?.data?.novelId).toBe("novel-b");
    expect(vi.mocked(fetchCharacterSummary)).toHaveBeenCalledTimes(refreshCallsBeforeOldResult);
    expect(notices).not.toContain("古いクリア結果");
    expect(latest?.isClearing).toBe(false);
    await act(async () => harness.root.unmount());
  });
});
