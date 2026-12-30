import { afterEach, describe, expect, it, vi } from "vitest";
import { act, createElement } from "react";
import { createRoot, type Root } from "react-dom/client";
import { JSDOM } from "jsdom";

import { defaultLibraryOptions } from "../src/features/library/search";
import type { NovelSummary } from "../src/features/library/types";
import type { RuntimeStatusResponse } from "../src/features/runtime/types";
import { useLibrary, useLibraryReadingRefresh } from "../src/hooks/useLibrary";

type HookResult = ReturnType<typeof useLibrary>;

function installDom(): JSDOM {
  const dom = new JSDOM("<!doctype html><html><body><div id=\"root\"></div></body></html>", {
    url: "http://localhost/"
  });

  vi.stubGlobal("window", dom.window);
  vi.stubGlobal("document", dom.window.document);
  vi.stubGlobal("navigator", dom.window.navigator);

  return dom;
}

async function flushAsyncWork(): Promise<void> {
  await Promise.resolve();
  await Promise.resolve();
}

function renderHookHarness(props: {
  initialNovelId?: string | null;
  isMobileLibraryViewport?: boolean;
  fetchData: () => Promise<{ runtimeStatus: RuntimeStatusResponse; novels: NovelSummary[] }>;
  onRuntimeStatusLoaded?: (status: RuntimeStatusResponse) => void;
  onError?: (message: string | null) => void;
  refreshOnResume?: boolean;
  onRender: (result: HookResult) => void;
}): Root {
  const rootElement = document.getElementById("root");
  if (!rootElement) {
    throw new Error("root element is missing");
  }
  const onRuntimeStatusLoaded = props.onRuntimeStatusLoaded ?? vi.fn();
  const onError = props.onError ?? vi.fn();

  function Harness() {
    const result = useLibrary({
      initialNovelId: props.initialNovelId ?? null,
      isMobileLibraryViewport: props.isMobileLibraryViewport ?? false,
      fetchData: props.fetchData,
      onRuntimeStatusLoaded,
      onError
    });
    useLibraryReadingRefresh(Boolean(props.refreshOnResume) && !result.isInitialLoading, result.novels, result.setNovels);
    props.onRender(result);
    return null;
  }

  const root = createRoot(rootElement);
  root.render(createElement(Harness));
  return root;
}

function createRuntimeStatus(): RuntimeStatusResponse {
  return {
    status: "ok",
    checkedAt: "2026-06-15T00:00:00.000Z",
    services: []
  };
}

function createNovel(novelId: string, title: string): NovelSummary {
  return {
    novelId,
    fetcherWorkId: novelId,
    title,
    author: "著者",
    siteName: "narou",
    tocUrl: `https://example.test/${novelId}/`,
    totalEpisodes: 10,
    lastReadEpisodeIndex: null,
    lastReadEpisodeTitle: null,
    latestBookmarkEpisodeIndex: null,
    bookmarkCount: 0,
    updatedAt: null
  };
}

describe("useLibrary", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("loads the library without opening the first novel", async () => {
    installDom();
    const runtimeStatus = createRuntimeStatus();
    const novels = [createNovel("novel-a", "Alpha"), createNovel("novel-b", "Beta")];
    const fetchData = vi.fn().mockResolvedValue({ runtimeStatus, novels });
    const onRuntimeStatusLoaded = vi.fn();
    const onError = vi.fn();

    let latest: HookResult | null = null;
    let root: Root | null = null;
    await act(async () => {
      root = renderHookHarness({
        fetchData,
        onRuntimeStatusLoaded,
        onError,
        onRender: (result) => {
          latest = result;
        }
      });
      await flushAsyncWork();
    });

    expect(fetchData).toHaveBeenCalledTimes(1);
    expect(onRuntimeStatusLoaded).toHaveBeenCalledWith(runtimeStatus);
    expect(onError).toHaveBeenCalledWith(null);
    expect(latest?.isInitialLoading).toBe(false);
    expect(latest?.novels).toEqual(novels);
    expect(latest?.selectedNovelId).toBeNull();
    expect(latest?.currentNovel).toBeNull();

    await act(async () => {
      root?.unmount();
    });
  });

  it("keeps an existing initial selection when it still exists", async () => {
    installDom();
    const novels = [createNovel("novel-a", "Alpha"), createNovel("novel-b", "Beta")];
    const fetchData = vi.fn().mockResolvedValue({ runtimeStatus: createRuntimeStatus(), novels });

    let latest: HookResult | null = null;
    let root: Root | null = null;
    await act(async () => {
      root = renderHookHarness({
        initialNovelId: "novel-b",
        fetchData,
        onRender: (result) => {
          latest = result;
        }
      });
      await flushAsyncWork();
    });

    expect(latest?.selectedNovelId).toBe("novel-b");
    expect(latest?.currentNovel?.title).toBe("Beta");

    await act(async () => {
      root?.unmount();
    });
  });

  it("clears an unknown initial selection", async () => {
    installDom();
    const fetchData = vi.fn().mockResolvedValue({
      runtimeStatus: createRuntimeStatus(),
      novels: [createNovel("novel-a", "Alpha")]
    });

    let latest: HookResult | null = null;
    let root: Root | null = null;
    await act(async () => {
      root = renderHookHarness({
        initialNovelId: "missing",
        fetchData,
        onRender: (result) => {
          latest = result;
        }
      });
      await flushAsyncWork();
    });

    expect(latest?.selectedNovelId).toBeNull();

    await act(async () => {
      root?.unmount();
    });
  });

  it("filters library entries and resets pagination when the query changes", async () => {
    installDom();
    const novels = Array.from({ length: 14 }, (_, index) =>
      createNovel(`novel-${index + 1}`, index === 13 ? "Needle" : `Title ${index + 1}`)
    );
    const fetchData = vi.fn().mockResolvedValue({ runtimeStatus: createRuntimeStatus(), novels });

    let latest: HookResult | null = null;
    let root: Root | null = null;
    await act(async () => {
      root = renderHookHarness({
        fetchData,
        onRender: (result) => {
          latest = result;
        }
      });
      await flushAsyncWork();
    });

    await act(async () => {
      latest?.setLibraryPage(2);
      await flushAsyncWork();
    });
    expect(latest?.libraryPagination.currentPage).toBe(2);

    await act(async () => {
      latest?.changeLibraryFilterQuery("needle");
      await flushAsyncWork();
    });

    expect(latest?.libraryFilterQuery).toBe("needle");
    expect(latest?.libraryPagination.currentPage).toBe(1);
    expect(latest?.visibleLibraryNovels.map((novel) => novel.title)).toEqual(["Needle"]);

    await act(async () => {
      latest?.clearLibraryFilter();
      await flushAsyncWork();
    });

    expect(latest?.libraryFilterQuery).toBe("");
    expect(latest?.libraryPagination.currentPage).toBe(1);
    expect(latest?.visibleLibraryNovels).toHaveLength(12);

    await act(async () => {
      root?.unmount();
    });
  });

  it("並べ替え後の選択作品にページを合わせ、絞り込みを解除しても並び順は保つ", async () => {
    installDom();
    const novels = Array.from({ length: 15 }, (_, index) => ({
      ...createNovel(`n${index + 1}`, `題名${index + 1}`),
      author: index === 14 ? "別の作者" : "著者",
      siteName: index === 14 ? "カクヨム" : "小説家になろう",
      lastReadEpisodeIndex: [0, 3, 10].includes(index) ? "1" : null
    }));
    let latest!: HookResult;
    let root!: Root;
    await act(async () => {
      root = renderHookHarness({
        fetchData: vi.fn().mockResolvedValue({ runtimeStatus: createRuntimeStatus(), novels }),
        initialNovelId: "n1",
        onRender: (result) => { latest = result; }
      });
    });
    const sorted = { ...defaultLibraryOptions, sort: "title-desc" } as const;
    await act(async () => latest.changeLibraryOptions(sorted));
    expect(latest.libraryPage).toBe(2);
    expect(latest.visibleLibraryNovels.map((novel) => novel.novelId)).toEqual(["n3", "n2", "n1"]);

    await act(async () => {
      latest.changeLibraryOptions({ ...sorted, reading: "read", site: "小説家になろう", author: "著者" });
      latest.changeLibraryFilterQuery("題名1");
    });
    expect(latest.libraryPage).toBe(1);
    expect(latest.visibleLibraryNovels.map((novel) => novel.novelId)).toEqual(["n11", "n1"]);
    expect(latest.librarySites).toContain("カクヨム");
    expect(latest.libraryAuthors).toContain("別の作者");

    await act(async () => latest.clearLibraryFilter());
    expect(latest.libraryFilterQuery).toBe("");
    expect(latest.libraryOptions).toEqual(sorted);
    expect(latest.libraryPage).toBe(2);
    expect(latest.selectedNovelId).toBe("n1");
    await act(async () => root.unmount());
  });

  it("1ペインでは選択作品の移動に追従し、並べ替えや絞り込みの変更時は先頭に戻る", async () => {
    installDom();
    const novels = Array.from({ length: 30 }, (_, index) => ({
      ...createNovel(`n${index + 1}`, `題名${index + 1}`),
      author: index === 0 ? "別の作者" : "著者",
      lastReadEpisodeIndex: index === 1 ? "1" : null
    }));
    let latest!: HookResult;
    let root!: Root;
    await act(async () => {
      root = renderHookHarness({
        fetchData: vi.fn().mockResolvedValue({ runtimeStatus: createRuntimeStatus(), novels }),
        initialNovelId: "n30",
        isMobileLibraryViewport: true,
        onRender: (result) => { latest = result; }
      });
    });
    expect(latest.libraryPage).toBe(3);
    await act(async () => latest.setNovels([novels[29], ...novels.slice(0, 29)]));
    expect(latest.libraryPage).toBe(1);

    const sorted = { ...defaultLibraryOptions, sort: "title-asc" } as const;
    await act(async () => latest.changeLibraryOptions(sorted));
    expect(latest.libraryPage).toBe(1);
    expect(latest.visibleLibraryNovels[0].novelId).toBe("n1");

    await act(async () => latest.setSelectedNovelId("n29"));
    expect(latest.libraryPage).toBe(3);
    await act(async () => latest.changeLibraryFilterQuery("著者"));
    expect(latest.libraryPage).toBe(1);
    expect(latest.visibleLibraryNovels[0].novelId).toBe("n2");

    await act(async () => latest.setLibraryPage(3));
    await act(async () => latest.changeLibraryOptions({ ...sorted, reading: "unread" }));
    expect(latest.libraryPage).toBe(1);
    expect(latest.visibleLibraryNovels[0].novelId).toBe("n3");

    await act(async () => latest.setLibraryPage(3));
    await act(async () => latest.clearLibraryFilter());
    expect(latest.libraryPage).toBe(1);
    expect(latest.selectedNovelId).toBe("n29");
    expect(latest.visibleLibraryNovels[0].novelId).toBe("n1");
    await act(async () => root.unmount());
  });

  it("復帰時に同じ話の最終既読日だけが変わっても日付順を反映する", async () => {
    const dom = installDom();
    Object.defineProperty(document, "hidden", { value: false });
    const novels = ["a", "b"].map((id, index) => ({
      ...createNovel(id, id),
      lastReadEpisodeIndex: "1",
      lastReadAt: `2026-03-0${index + 1}T00:00:00Z`
    }));
    const updated = { ...novels[0], lastReadAt: "2026-03-03T00:00:00Z" };
    vi.stubGlobal("fetch", vi.fn(async () => Response.json({ novels: [updated, novels[1]] })));
    let latest!: HookResult;
    let root!: Root;
    await act(async () => {
      root = renderHookHarness({
        fetchData: vi.fn().mockResolvedValue({ runtimeStatus: createRuntimeStatus(), novels }),
        refreshOnResume: true,
        onRender: (result) => { latest = result; }
      });
    });
    await act(async () => latest.changeLibraryOptions({ ...defaultLibraryOptions, sort: "read-desc" }));
    expect(latest.visibleLibraryNovels[0].novelId).toBe("b");
    await act(async () => { window.dispatchEvent(new dom.window.Event("focus")); });
    expect(latest.visibleLibraryNovels[0]).toEqual(updated);
    await act(async () => root.unmount());
  });

  it("refreshes reading labels on resume without replacing the current page or reordering the novels", async () => {
    const dom = installDom();
    Object.defineProperty(document, "hidden", { value: false });
    const novels = Array.from({ length: 14 }, (_, index) => createNovel(`novel-${index + 1}`, `Title ${index + 1}`));
    const updatedNovel = {
      ...novels[12],
      lastReadEpisodeIndex: "4",
      lastReadEpisodeTitle: "第4話",
      lastActivityAt: "2026-06-16T00:00:00.000Z"
    };
    const fetchData = vi.fn().mockResolvedValue({ runtimeStatus: createRuntimeStatus(), novels });
    const fetch = vi.fn().mockImplementation(async () => new Response(JSON.stringify({
      novels: [updatedNovel, ...novels.filter((novel) => novel.novelId !== updatedNovel.novelId)]
    }), { headers: { "content-type": "application/json" } }));
    vi.stubGlobal("fetch", fetch);

    let latest: HookResult | null = null;
    let root: Root | null = null;
    await act(async () => {
      root = renderHookHarness({
        fetchData,
        initialNovelId: "novel-1",
        refreshOnResume: true,
        onRender: (result) => {
          latest = result;
        }
      });
    });

    await act(async () => {
      latest?.setLibraryPage(2);
    });

    await act(async () => {
      document.dispatchEvent(new dom.window.Event("visibilitychange"));
      window.dispatchEvent(new dom.window.Event("focus"));
    });

    expect(fetch).toHaveBeenCalledTimes(1);
    expect(latest?.novels.map((novel) => novel.novelId)).toEqual(novels.map((novel) => novel.novelId));
    expect(latest?.selectedNovelId).toBe("novel-1");
    expect(latest?.libraryPagination.currentPage).toBe(2);
    expect(latest?.visibleLibraryNovels[0]).toEqual({
      ...novels[12],
      lastReadEpisodeIndex: "4",
      lastReadEpisodeTitle: "第4話"
    });

    await act(async () => {
      root?.unmount();
    });
  });

  it("clears a removed selection on reload", async () => {
    installDom();
    const fetchData = vi
      .fn()
      .mockResolvedValueOnce({
        runtimeStatus: createRuntimeStatus(),
        novels: [createNovel("novel-a", "Alpha")]
      })
      .mockResolvedValueOnce({
        runtimeStatus: createRuntimeStatus(),
        novels: [createNovel("novel-b", "Beta")]
      });

    let latest: HookResult | null = null;
    let root: Root | null = null;
    await act(async () => {
      root = renderHookHarness({
        initialNovelId: "novel-a",
        fetchData,
        onRender: (result) => {
          latest = result;
        }
      });
      await flushAsyncWork();
    });

    expect(latest?.selectedNovelId).toBe("novel-a");

    await act(async () => {
      latest?.requestLibraryReload();
      await flushAsyncWork();
    });

    expect(fetchData).toHaveBeenCalledTimes(2);
    expect(latest?.selectedNovelId).toBeNull();
    expect(latest?.currentNovel).toBeNull();

    await act(async () => {
      root?.unmount();
    });
  });
});
