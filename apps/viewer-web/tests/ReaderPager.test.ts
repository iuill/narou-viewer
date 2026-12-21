import { afterEach, describe, expect, it, vi } from "vitest";
import { act, createElement } from "react";
import { createRoot, type Root } from "react-dom/client";
import { JSDOM } from "jsdom";

import { ReaderPager } from "../src/ReaderPager";
import type { EpisodeResponse } from "../src/features/reader/types";

const episodeWithLink: EpisodeResponse = {
  novelId: "n1",
  episodeIndex: "1",
  title: "第1話",
  chapter: null,
  subchapter: null,
  html: "",
  readerDocument: { version: 1, blocks: [] },
  plainTextLength: 0,
  updatedAt: "2026-06-22T00:00:00Z",
  contentEtag: "etag-1"
};

function installDom(): JSDOM {
  const dom = new JSDOM("<!doctype html><html><body><div id=\"root\"></div></body></html>", {
    url: "http://localhost/"
  });

  vi.stubGlobal("window", dom.window);
  vi.stubGlobal("document", dom.window.document);
  vi.stubGlobal("HTMLImageElement", dom.window.HTMLImageElement);
  vi.stubGlobal("HTMLElement", dom.window.HTMLElement);
  vi.stubGlobal("MouseEvent", dom.window.MouseEvent);
  vi.stubGlobal("TouchEvent", dom.window.TouchEvent);
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);

  return dom;
}

async function renderPager(
  options: {
    episode?: EpisodeResponse | null;
    isTouchDevice?: boolean;
    onUseSelection?: ReturnType<typeof vi.fn>;
    onViewportClick?: ReturnType<typeof vi.fn>;
    onViewportTouchCancel?: ReturnType<typeof vi.fn>;
    onViewportTouchEnd?: ReturnType<typeof vi.fn>;
    onViewportTouchStart?: ReturnType<typeof vi.fn>;
    renderedEpisodeHtml?: string;
  } = {}
): Promise<{ container: HTMLElement; dom: JSDOM; root: Root }> {
  const dom = installDom();
  const container = dom.window.document.getElementById("root");

  if (!container) {
    throw new Error("root container not found");
  }

  const root = createRoot(container);

  await act(async () => {
    root.render(
      createElement(ReaderPager, {
        articleFontFamilyCss: "serif",
        articleFontWeight: null,
        displayedPageNumber: 1,
        episode: options.episode ?? null,
        isEpisodeLoading: !options.episode,
        isFullscreen: false,
        isLoadingOverlayVisible: !options.episode,
        isTouchDevice: options.isTouchDevice ?? false,
        letterSpacingEm: 0.08,
        loadingEpisodeTitle: "第一章 - 第1話",
        loadingNovelTitle: "小説A",
        onUseSelection: options.onUseSelection ?? vi.fn(),
        onViewportClick: options.onViewportClick ?? vi.fn(),
        onViewportTouchCancel: options.onViewportTouchCancel ?? vi.fn(),
        onViewportTouchEnd: options.onViewportTouchEnd ?? vi.fn(),
        onViewportTouchStart: options.onViewportTouchStart ?? vi.fn(),
        pageIndicatorRef: { current: null },
        readerFontSizePx: 20,
        readingMode: "vertical",
        renderedEpisodeHtml: options.renderedEpisodeHtml ?? "",
        totalPages: 0,
        verticalLastPageReservePx: 0,
        viewportRef: { current: null }
      })
    );
  });

  return { container, dom, root };
}

function selectContents(dom: JSDOM, element: Element) {
  const range = dom.window.document.createRange();
  range.selectNodeContents(element);
  const selection = dom.window.getSelection();
  selection?.removeAllRanges();
  selection?.addRange(range);
  return selection;
}

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("ReaderPager", () => {
  it("ウィンドウ復帰の押下だけを本文と挿絵の処理より先に止める", async () => {
    const onViewportClick = vi.fn();
    const { container, dom, root } = await renderPager({
      episode: episodeWithLink, onViewportClick, renderedEpisodeHtml: "<p><img alt='test'></p>"
    });
    const image = container.querySelector("img");
    if (!image) throw new Error("image not found");
    const onImage = vi.fn();
    image.addEventListener("click", onImage);
    const press = () => image.dispatchEvent(new dom.window.PointerEvent("pointerdown", {
      bubbles: true, pointerType: "mouse", button: 0
    }));
    const click = () => image.dispatchEvent(new dom.window.MouseEvent("click", { bubbles: true, detail: 1 }));
    const now = vi.spyOn(performance, "now").mockReturnValue(1000);
    try {
      dom.window.dispatchEvent(new dom.window.Event("blur"));
      press();
      dom.window.dispatchEvent(new dom.window.Event("focus"));
      click();
      dom.window.dispatchEvent(new dom.window.Event("blur"));
      dom.window.dispatchEvent(new dom.window.Event("focus"));
      press();
      click();
      expect(onImage).not.toHaveBeenCalled();
      expect(onViewportClick).not.toHaveBeenCalled();
      press();
      click();
      dom.window.dispatchEvent(new dom.window.Event("blur"));
      dom.window.dispatchEvent(new dom.window.Event("focus"));
      now.mockReturnValue(1200);
      press();
      click();
      expect(onImage).toHaveBeenCalledTimes(2);
      expect(onViewportClick).toHaveBeenCalledTimes(2);
    } finally {
      now.mockRestore();
      await act(async () => root.unmount());
      dom.window.close();
    }
  });

  it("ロード表示に作品名と話タイトルを表示する", async () => {
    const { container, root } = await renderPager();

    expect(container.querySelector(".reader-loading-overlay")).not.toBeNull();
    expect(container.querySelector(".reader-loading-logo")).not.toBeNull();
    expect(container.textContent).toContain("本文を読み込み中");
    expect(container.textContent).toContain("小説A");
    expect(container.textContent).toContain("第一章 - 第1話");

    await act(async () => {
      root.unmount();
    });
  });

  it("本文内リンクの Enter 操作を本文ページクリックとして扱わない", async () => {
    const onViewportClick = vi.fn();
    const { container, dom, root } = await renderPager({
      episode: episodeWithLink,
      onViewportClick,
      renderedEpisodeHtml: '<p><a href="https://example.com/story">外部リンク</a></p>'
    });
    const link = container.querySelector("a");

    if (!link) {
      throw new Error("reader link not found");
    }

    await act(async () => {
      link.dispatchEvent(new dom.window.KeyboardEvent("keydown", { bubbles: true, key: "Enter" }));
    });

    expect(onViewportClick).not.toHaveBeenCalled();

    await act(async () => {
      root.unmount();
    });
  });

  it("PCではドラッグ完了後にルビを除いた本文を渡し、再クリックでは開かない", async () => {
    vi.useFakeTimers();
    const onUseSelection = vi.fn();
    const onViewportClick = vi.fn();
    const { container, dom, root } = await renderPager({
      episode: episodeWithLink, onUseSelection, onViewportClick,
      renderedEpisodeHtml: "<p><ruby>月<rp>（</rp><rt>つき</rt><rp>）</rp></ruby>の塔</p>"
    });
    const viewport = container.querySelector(".reader-page-viewport") as HTMLElement;
    function pressPointer() {
      viewport.dispatchEvent(new dom.window.PointerEvent("pointerdown", {
        bubbles: true, pointerType: "mouse", button: 0
      }));
    }
    function releasePointer() {
      dom.window.dispatchEvent(new dom.window.PointerEvent("pointerup"));
    }
    await act(async () => {
      pressPointer();
      selectContents(dom, viewport.querySelector("article p") as HTMLElement);
      document.dispatchEvent(new dom.window.Event("selectionchange"));
      await vi.advanceTimersByTimeAsync(500);
    });
    expect(onUseSelection).not.toHaveBeenCalled();

    await act(async () => {
      releasePointer();
      await vi.advanceTimersByTimeAsync(500);
    });
    expect(onUseSelection).toHaveBeenCalledExactlyOnceWith("月の塔");
    expect(dom.window.getSelection()?.isCollapsed).toBe(false);
    await act(async () => {
      pressPointer();
      dom.window.getSelection()?.removeAllRanges();
      releasePointer();
      viewport.dispatchEvent(new dom.window.MouseEvent("click", { bubbles: true, detail: 1 }));
      await vi.advanceTimersByTimeAsync(500);
    });
    expect(onUseSelection).toHaveBeenCalledOnce();
    expect(onViewportClick).not.toHaveBeenCalled();
    await act(async () => root.unmount());
  });

  it("タッチ端末では本文外の選択を無視し、調整の止まった選択をタップなしで渡す", async () => {
    vi.useFakeTimers();
    const onUseSelection = vi.fn();
    const { container, dom, root } = await renderPager({
      episode: episodeWithLink, isTouchDevice: true, onUseSelection,
      renderedEpisodeHtml: "<p>月の塔</p><p>星の城</p>"
    });
    async function select(element: Element, waitMs: number) {
      await act(async () => {
        selectContents(dom, element);
        document.dispatchEvent(new dom.window.Event("selectionchange"));
        await vi.advanceTimersByTimeAsync(waitMs);
      });
    }
    await select(container, 500);
    expect(onUseSelection).not.toHaveBeenCalled();

    const passages = container.querySelectorAll("article p");
    await select(passages[0] as Element, 100);
    expect(onUseSelection).not.toHaveBeenCalled();
    await select(passages[1] as Element, 500);
    expect(onUseSelection).toHaveBeenCalledExactlyOnceWith("星の城");
    await act(async () => root.unmount());
  });
});
