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
  // JSDOM exposes Range without laying out its client rectangles.
  Object.defineProperty(range, "getClientRects", {
    value: () => [{ left: 20, top: 30, right: 40, bottom: 50 }]
  });
  const selection = dom.window.getSelection();
  selection?.removeAllRanges();
  selection?.addRange(range);
  return selection;
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("ReaderPager", () => {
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

  it("PCではドラッグ中にボタンを出さず、選択後に右下のボタンからルビを除いた文字列を渡す", async () => {
    const onUseSelection = vi.fn();
    const { container, dom, root } = await renderPager({
      episode: episodeWithLink, onUseSelection,
      renderedEpisodeHtml: "<p><ruby>月<rp>（</rp><rt>つき</rt><rp>）</rp></ruby>の塔</p>"
    });
    const viewport = container.querySelector(".reader-page-viewport") as HTMLElement;
    await act(async () => {
      viewport.dispatchEvent(new dom.window.PointerEvent("pointerdown", {
        bubbles: true, isPrimary: true, pointerType: "mouse", button: 0
      }));
      selectContents(dom, viewport.querySelector("article p") as HTMLElement);
      document.dispatchEvent(new dom.window.Event("selectionchange"));
    });
    expect(container.querySelector(".reader-selection-action")).toBeNull();

    await act(async () => {
      dom.window.dispatchEvent(new dom.window.PointerEvent("pointerup"));
    });
    const action = container.querySelector<HTMLButtonElement>(".reader-selection-action");
    const buttonPress = new dom.window.MouseEvent("mousedown", { bubbles: true, cancelable: true });
    await act(async () => {
      action?.dispatchEvent(buttonPress);
      action?.click();
    });
    expect(buttonPress.defaultPrevented).toBe(true);
    expect(onUseSelection).toHaveBeenCalledWith("月の塔");
    expect(container.querySelector(".reader-selection-action")).toBeNull();
    expect(dom.window.getSelection()?.isCollapsed).toBe(true);
    await act(async () => root.unmount());
  });

  it("PCで選択範囲を直接クリックすると選択が解除されてもページ送りをせず、範囲外ならページ操作に渡す", async () => {
    const onUseSelection = vi.fn();
    const onViewportClick = vi.fn();
    const { container, dom, root } = await renderPager({
      episode: episodeWithLink, onUseSelection, onViewportClick, renderedEpisodeHtml: "<p>月の塔</p>"
    });
    const viewport = container.querySelector(".reader-page-viewport") as HTMLElement;
    const passage = viewport.querySelector("article p") as HTMLElement;
    function clickAt(clientX: number, clientY: number) {
      const selection = selectContents(dom, passage);
      viewport.dispatchEvent(new dom.window.PointerEvent("pointerdown", {
        bubbles: true, isPrimary: true, pointerType: "mouse", button: 0, clientX, clientY
      }));
      selection?.removeAllRanges();
      viewport.dispatchEvent(new dom.window.MouseEvent("click", { bubbles: true, detail: 1, clientX, clientY }));
    }
    await act(async () => clickAt(25, 35));
    expect(onUseSelection).toHaveBeenCalledWith("月の塔");
    expect(onViewportClick).not.toHaveBeenCalled();
    await act(async () => clickAt(25, 70));
    expect(onUseSelection).toHaveBeenCalledOnce();
    expect(onViewportClick).toHaveBeenCalledOnce();
    await act(async () => root.unmount());
  });

  it("本文からはみ出した選択を無視し、本文内の選択は Enter で開ける", async () => {
    const onUseSelection = vi.fn();
    const { container, dom, root } = await renderPager({
      episode: episodeWithLink, onUseSelection, renderedEpisodeHtml: "<p>月の塔</p>"
    });
    const viewport = container.querySelector(".reader-page-viewport") as HTMLElement;
    const pressEnter = () => viewport.dispatchEvent(new dom.window.KeyboardEvent("keydown", { bubbles: true, key: "Enter" }));
    await act(async () => {
      selectContents(dom, container);
      document.dispatchEvent(new dom.window.Event("selectionchange"));
      pressEnter();
    });
    expect(container.querySelector(".reader-selection-action")).toBeNull();
    expect(onUseSelection).not.toHaveBeenCalled();
    await act(async () => {
      selectContents(dom, viewport.querySelector("article p") as HTMLElement);
      pressEnter();
    });
    expect(onUseSelection).toHaveBeenCalledWith("月の塔");
    await act(async () => root.unmount());
  });

  it("タッチでは短いタップだけで選択を開き、複数の指や長押しは既存のジェスチャー処理に渡す", async () => {
    const onUseSelection = vi.fn();
    const onViewportTouchStart = vi.fn();
    const onViewportTouchEnd = vi.fn();
    const onViewportTouchCancel = vi.fn();
    let now = 1000;
    const clock = vi.spyOn(Date, "now").mockImplementation(() => now);
    const { container, dom, root } = await renderPager({
      episode: episodeWithLink, isTouchDevice: true, onUseSelection, onViewportTouchStart,
      onViewportTouchEnd, onViewportTouchCancel, renderedEpisodeHtml: "<p>月の塔</p>"
    });
    const viewport = container.querySelector(".reader-page-viewport") as HTMLElement;
    const passage = viewport.querySelector("article p") as HTMLElement;
    const touch = { clientX: 25, clientY: 35 };
    const secondTouch = { clientX: 30, clientY: 40 };
    function dispatchTouch(type: string, touches: (typeof touch)[]) {
      const event = new dom.window.Event(type, { bubbles: true });
      Object.defineProperties(event, { touches: { value: touches }, changedTouches: { value: [touch] } });
      viewport.dispatchEvent(event);
    }
    await act(async () => {
      selectContents(dom, passage);
      dispatchTouch("touchstart", [touch]);
      dispatchTouch("touchend", []);
    });
    expect(onUseSelection).toHaveBeenCalledWith("月の塔");
    expect(onViewportTouchStart).toHaveBeenCalledOnce();
    expect(onViewportTouchCancel).toHaveBeenCalledOnce();
    expect(onViewportTouchEnd).not.toHaveBeenCalled();
    expect(container.querySelector(".reader-selection-action")).toBeNull();

    await act(async () => {
      selectContents(dom, passage);
      dispatchTouch("touchstart", [touch]);
      now += 600;
      dispatchTouch("touchend", []);
      dispatchTouch("touchstart", [touch, secondTouch]);
      dispatchTouch("touchend", [secondTouch]);
      dispatchTouch("touchcancel", []);
    });
    expect(onUseSelection).toHaveBeenCalledOnce();
    expect(onViewportTouchEnd).toHaveBeenCalledTimes(2);
    expect(onViewportTouchCancel).toHaveBeenCalledTimes(2);
    await act(async () => root.unmount());
    clock.mockRestore();
  });
});
