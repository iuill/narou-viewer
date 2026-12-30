import { afterEach, describe, expect, it, vi } from "vitest";
import { act, createElement, type ComponentProps } from "react";
import { createRoot, type Root } from "react-dom/client";
import { JSDOM } from "jsdom";

import { TocPanel } from "../src/TocPanel";

type PanelProps = ComponentProps<typeof TocPanel>;

function createProps(overrides: Partial<PanelProps> = {}): PanelProps {
  return {
    bookmarks: [
      {
        id: "b1",
        novelId: "n1",
        episodeIndex: "12",
        position: 100,
        label: "しおり1",
        createdAt: "2026-03-22T10:00:00Z"
      },
      {
        id: "b2",
        novelId: "n1",
        episodeIndex: "11",
        position: 50,
        label: null,
        createdAt: "2026-03-22T09:00:00Z"
      },
      {
        id: "b3",
        novelId: "n1",
        episodeIndex: "10",
        position: 10,
        label: null,
        createdAt: "2026-03-22T08:00:00Z"
      },
      {
        id: "b4",
        novelId: "n1",
        episodeIndex: "9",
        position: 10,
        label: null,
        createdAt: "2026-03-22T07:00:00Z"
      }
    ],
    currentNovel: {
      novelId: "n1",
      title: "小説A",
      author: "作者A",
      fetcherWorkId: "work-1",
      totalEpisodes: 18,
      lastReadEpisodeIndex: "12"
    },
    episodeDisplayLookup: new Map([
      ["9", { episodeIndex: "9", title: "第9話", chapter: null, subchapter: null, order: 9 }],
      ["10", { episodeIndex: "10", title: "第10話", chapter: null, subchapter: null, order: 10 }],
      ["11", { episodeIndex: "11", title: "第11話", chapter: null, subchapter: null, order: 11 }],
      ["12", { episodeIndex: "12", title: "第12話", chapter: "第一章", subchapter: null, order: 12 }]
    ]),
    isMobileLibraryViewport: true,
    isNovelActionSubmitting: false,
    isResumeSubmitting: false,
    isNovelLoading: false,
    publicationProps: {
      displayCoverEntryId: "",
      entries: [],
      isLoading: false,
      savingEntryId: null,
      onCreateISBN: vi.fn(),
      onSaveISBN: vi.fn(),
      onClear: vi.fn(),
      onDisable: vi.fn(),
      onRedisplay: vi.fn(),
      onSetDisplayCover: vi.fn()
    },
    isShowingAllBookmarks: false,
    latestBookmark: {
      id: "b1",
      novelId: "n1",
      episodeIndex: "12",
      position: 100,
      label: "しおり1",
      createdAt: "2026-03-22T10:00:00Z"
    },
    novelsCount: 1,
    onBackToLibrary: vi.fn(),
    onDeleteBookmark: vi.fn(),
    onOpenBookmark: vi.fn(),
    onOpenEpisode: vi.fn(),
    onOpenLastRead: vi.fn(),
    onRemoveNovel: vi.fn(),
    onResumeNovel: vi.fn(),
    onTocPageChange: vi.fn(),
    onToggleShowingAllBookmarks: vi.fn(),
    onUpdateNovel: vi.fn(),
    pendingBookmarkId: null,
    preferFriendlyEpisodeLabels: false,
    toc: {
      novelId: "n1",
      story: "",
      updatedAt: "2026-03-22T10:00:00Z"
    },
    tocPagination: {
      currentPage: 2,
      endItemNumber: 12,
      startItemNumber: 7,
      totalItems: 18,
      totalPages: 3
    },
    visibleBookmarks: [
      {
        id: "b1",
        novelId: "n1",
        episodeIndex: "12",
        position: 100,
        label: "しおり1",
        createdAt: "2026-03-22T10:00:00Z"
      },
      {
        id: "b2",
        novelId: "n1",
        episodeIndex: "11",
        position: 50,
        label: null,
        createdAt: "2026-03-22T09:00:00Z"
      }
    ],
    visibleTocEpisodes: [
      {
        episodeIndex: "12",
        title: "第12話",
        chapter: "第一章",
        subchapter: null,
        updatedAt: "2026-03-22T10:00:00Z",
        contentEtag: "etag-12"
      },
      {
        episodeIndex: "11",
        title: "第11話",
        chapter: null,
        subchapter: null,
        updatedAt: "2026-03-21T10:00:00Z",
        contentEtag: "etag-11"
      }
    ],
    ...overrides
  };
}

function installDom(): JSDOM {
  const dom = new JSDOM("<!doctype html><html><body><div id=\"root\"></div></body></html>", {
    url: "http://localhost/"
  });

  vi.stubGlobal("window", dom.window);
  vi.stubGlobal("document", dom.window.document);
  vi.stubGlobal("navigator", dom.window.navigator);
  vi.stubGlobal("HTMLElement", dom.window.HTMLElement);
  vi.stubGlobal("HTMLButtonElement", dom.window.HTMLButtonElement);
  vi.stubGlobal("HTMLFormElement", dom.window.HTMLFormElement);
  vi.stubGlobal("Node", dom.window.Node);
  vi.stubGlobal("Event", dom.window.Event);
  vi.stubGlobal("MouseEvent", dom.window.MouseEvent);
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);

  return dom;
}

async function renderPanel(props: PanelProps): Promise<{ container: HTMLElement; root: Root; dom: JSDOM }> {
  const dom = installDom();
  const container = dom.window.document.getElementById("root");

  if (!container) {
    throw new Error("root container not found");
  }

  const root = createRoot(container);

  await act(async () => {
    root.render(createElement(TocPanel, props));
  });

  return { container, root, dom };
}

function getButtonByText(container: HTMLElement, text: string): HTMLButtonElement {
  const normalizedTarget = text.replace(/\s+/g, " ").trim();
  const button = Array.from(container.querySelectorAll("button")).find((candidate) => {
    const normalizedText = candidate.textContent?.replace(/\s+/g, " ").trim() ?? "";

    return normalizedText === normalizedTarget || normalizedText.includes(normalizedTarget);
  });

  if (!(button instanceof HTMLButtonElement)) {
    throw new Error(`button not found: ${text}`);
  }

  return button;
}

function buttonWithLabel(container: HTMLElement, label: string) {
  const button = container.querySelector<HTMLButtonElement>(`button[aria-label="${label}"]`);
  if (!button) throw new Error(`button not found: ${label}`);
  return button;
}

async function click(element: Element, dom: JSDOM): Promise<void> {
  await act(async () => {
    element.dispatchEvent(new dom.window.MouseEvent("click", { bubbles: true }));
  });
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("TocPanel", () => {
  it("PC では作品情報にあらすじ・書籍情報・作品管理をまとめ、4 タブから切り替える", async () => {
    const defaults = createProps();
    const props = createProps({
      isMobileLibraryViewport: false,
      toc: { ...defaults.toc, story: "冒頭<br>末尾" },
      publicationProps: { ...defaults.publicationProps, onSaveDisplayTitle: vi.fn() }
    });
    const { container, root, dom } = await renderPanel(props);
    const tabs = Array.from(container.querySelectorAll<HTMLButtonElement>('[role="tab"]'));
    expect(tabs.map((tab) => tab.firstChild?.textContent)).toEqual([
      "目次", "栞", "作品メモ", "作品情報"
    ]);
    expect(container.querySelectorAll(".toc-panel > .panel-header button")).toHaveLength(1);
    expect(container.textContent).not.toContain("冒頭");
    expect(container.querySelector(".toc-management")).toBeNull();
    expect(container.querySelector(".episode-block h3")).toBeNull();
    expect(container.querySelectorAll(".episode-block .list-pagination")).toHaveLength(2);
    expect(container.querySelector(".toc-item.selected .toc-status")?.textContent).toBe("最終既読");

    await click(tabs[3], dom);
    const info = container.querySelector('[role="tabpanel"]');
    expect(info?.id).toBe(tabs[3].getAttribute("aria-controls"));
    expect(info?.getAttribute("aria-labelledby")).toBe(tabs[3].id);
    const story = getButtonByText(container, "あらすじ");
    expect(story.getAttribute("aria-expanded")).toBe("false");
    expect(info?.textContent).not.toContain("冒頭");
    await click(story, dom);
    expect(story.getAttribute("aria-expanded")).toBe("true");
    expect(story.textContent).toContain("閉じる");
    expect(info?.querySelector(".novel-summary-story")?.textContent).toBe("冒頭\n末尾");
    await click(story, dom);
    expect(story.getAttribute("aria-expanded")).toBe("false");
    expect(info?.textContent).not.toContain("冒頭");
    expect(container.querySelector(".episode-block")).toBeNull();

    const management = getButtonByText(container, "作品管理");
    expect(management.getAttribute("aria-expanded")).toBe("false");
    await click(management, dom);
    expect(management.getAttribute("aria-expanded")).toBe("true");
    expect(getButtonByText(container, "書籍情報").getAttribute("aria-expanded")).toBe("false");
    expect(tabs[3].getAttribute("aria-selected")).toBe("true");
    expect(container.querySelectorAll('[role="tabpanel"]')).toHaveLength(1);
    expect(container.querySelector(".toc-management")?.textContent).not.toContain("取得を再開");
    expect(buttonWithLabel(container, "表示タイトルを編集").disabled).toBe(false);

    await click(tabs[0], dom);
    expect(container.querySelector(".toc-management")).toBeNull();
    expect(container.querySelector(".episode-block")).not.toBeNull();
    await click(buttonWithLabel(container, "作品詳細を閉じる"), dom);
    expect(props.onBackToLibrary).toHaveBeenCalledOnce();
    await act(async () => root.unmount());
  });

  it("PC は未取得があるときに取得を再開でき、1ページならページ切り替えを省く", async () => {
    const defaults = createProps();
    const props = createProps({
      isMobileLibraryViewport: false,
      currentNovel: { ...defaults.currentNovel, savedEpisodes: 11 },
      tocPagination: { currentPage: 1, totalPages: 1, startItemNumber: 1, endItemNumber: 18, totalItems: 18 }
    });
    const { container, root, dom } = await renderPanel(props);
    expect(container.querySelector(".episode-block .list-pagination")).toBeNull();
    await click(getButtonByText(container, "作品情報"), dom);
    const actions = getButtonByText(container, "作品管理");

    await click(actions, dom);
    await click(getButtonByText(container, "取得を再開"), dom);
    expect(props.onResumeNovel).toHaveBeenCalledWith("n1");
    expect(actions.getAttribute("aria-expanded")).toBe("true");
    await click(getButtonByText(container, "更新"), dom);
    expect(props.onUpdateNovel).toHaveBeenCalledOnce();
    await click(getButtonByText(container, "削除"), dom);
    expect(props.onRemoveNovel).toHaveBeenCalledOnce();
    await act(async () => root.unmount());
  });

  it("PC では EPUB の作品操作に巻の管理を表示し、更新・再開を表示しない", async () => {
    const props = createProps({
      isMobileLibraryViewport: false,
      toc: { ...createProps().toc, site: "epub", fetcherWorkId: "epub-1" },
      onVolumesChanged: vi.fn()
    });
    const { container, root, dom } = await renderPanel(props);
    await click(getButtonByText(container, "作品情報"), dom);
    await click(getButtonByText(container, "作品管理"), dom);
    const buttons = container.querySelectorAll(".toc-management > div > button");
    expect(Array.from(buttons, (button) => button.textContent)).toEqual(["巻を管理", "削除"]);
    await click(getButtonByText(container, "作品管理"), dom);
    expect(container.querySelector(".toc-management")?.parentElement?.hidden).toBe(true);
    await act(async () => root.unmount());
  });

  it("モバイルでも目次、栞、作品メモ、作品情報の4タブで主要操作を処理する", async () => {
    const props = createProps();
    const { container, root, dom } = await renderPanel(props);

    const tabs = Array.from(container.querySelectorAll('[role="tab"]'));
    expect(tabs.map((tab) => tab.firstChild?.textContent)).toEqual(["目次", "栞", "作品メモ", "作品情報"]);
    expect(tabs[0].getAttribute("aria-selected")).toBe("true");
    expect(container.querySelector(".toc-item.selected .toc-status")?.textContent).toBe("最終既読");
    expect(container.textContent).toContain("小説A");
    expect(container.textContent).toContain("最終既読");
    expect(container.textContent).toContain("最新栞");
    expect(container.textContent).toContain("第12話");
    expect(container.querySelector(".episode-block")).toBeTruthy();
    expect(container.querySelector(".publication-block")).toBeNull();
    expect(container.querySelector(".bookmark-block")).toBeNull();

    await click(getButtonByText(container, "ライブラリへ"), dom);
    await click(tabs[3], dom);
    await click(getButtonByText(container, "あらすじ"), dom);
    expect(container.textContent).toContain("あらすじはありません。");
    await click(getButtonByText(container, "作品管理"), dom);
    expect(container.querySelector(".toc-management")?.textContent).not.toContain("取得を再開");
    await click(getButtonByText(container, "更新"), dom);
    await click(getButtonByText(container, "削除"), dom);
    await click(getButtonByText(container, "書籍情報"), dom);
    expect(container.querySelector(".publication-block")).toBeTruthy();
    expect(container.querySelector(".episode-block")).toBeNull();
    await click(getButtonByText(container, "栞"), dom);
    const bookmarkActions = container.querySelectorAll(".bookmark-item:first-child button");
    expect(Array.from(bookmarkActions, (button) => button.textContent)).toEqual(["削除", "開く"]);
    expect(bookmarkActions[0].classList.contains("btn--danger")).toBe(true);
    const bookmarkDeleteButton = bookmarkActions[0];
    if (!(bookmarkDeleteButton instanceof dom.window.HTMLButtonElement)) {
      throw new Error("bookmark delete button not found");
    }
    await click(getButtonByText(container, "開く"), dom);
    await click(bookmarkDeleteButton, dom);
    await click(tabs[0], dom);
    await click(getButtonByText(container, "前へ"), dom);
    await click(getButtonByText(container, "次へ"), dom);
    await click(getButtonByText(container, "第一章 - 第12話"), dom);

    expect(props.onBackToLibrary).toHaveBeenCalledTimes(1);
    expect(props.onResumeNovel).not.toHaveBeenCalled();
    expect(props.onUpdateNovel).toHaveBeenCalledTimes(1);
    expect(props.onRemoveNovel).toHaveBeenCalledTimes(1);
    expect(props.onOpenBookmark).toHaveBeenCalled();
    expect(props.onDeleteBookmark).toHaveBeenCalledWith("b1");
    expect(props.onTocPageChange).toHaveBeenNthCalledWith(1, 1);
    expect(props.onTocPageChange).toHaveBeenNthCalledWith(2, 3);
    expect(props.onOpenEpisode).toHaveBeenCalled();

    await act(async () => {
      root.unmount();
    });
  });

  it("toc がないときは空メッセージを出す", async () => {
    const props = createProps({
      currentNovel: null,
      novelsCount: 0,
      toc: null
    });
    const { container, root } = await renderPanel(props);

    expect(container.textContent).toContain("ライブラリに作品を追加すると、ここに目次が表示されます。");

    await act(async () => {
      root.unmount();
    });
  });

  it("栞や話が空なら補助メッセージを出す", async () => {
    const defaults = createProps();
    const props = createProps({
      bookmarks: [],
      currentNovel: { ...defaults.currentNovel, lastReadEpisodeIndex: null },
      latestBookmark: null,
      tocPagination: {
        currentPage: 1,
        endItemNumber: 0,
        startItemNumber: 0,
        totalItems: 0,
        totalPages: 1
      },
      visibleBookmarks: [],
      visibleTocEpisodes: []
    });
    const { container, root, dom } = await renderPanel(props);

    expect(container.textContent).toContain("話データがありません。");
    expect(container.textContent).toContain("未読");
    expect(container.textContent).toContain("なし");
    await act(async () => {
      getButtonByText(container, "栞").dispatchEvent(new dom.window.MouseEvent("click", { bubbles: true }));
    });
    expect(container.textContent).toContain("まだ栞はありません。");

    await act(async () => {
      root.unmount();
    });
  });

  it("作品が切り替わったら目次タブへ戻る", async () => {
    const props = createProps();
    const { container, root, dom } = await renderPanel(props);

    await click(getButtonByText(container, "作品情報"), dom);
    await click(getButtonByText(container, "書籍情報"), dom);
    expect(container.querySelector(".publication-block")?.parentElement?.hidden).toBe(false);

    await act(async () => {
      root.render(
        createElement(
          TocPanel,
          createProps({
            currentNovel: {
              ...props.currentNovel,
              novelId: "n2",
              title: "小説B"
            }
          })
        )
      );
    });

    expect(container.querySelector(".episode-block")).toBeTruthy();
    expect(container.querySelector(".publication-block")).toBeNull();

    await act(async () => {
      root.unmount();
    });
  });

  it("再開中は再開ボタンを無効化する", async () => {
    const props = createProps({
      currentNovel: {
        novelId: "n1",
        title: "小説A",
        author: "作者A",
        fetcherWorkId: "work-1",
        lastReadEpisodeIndex: null,
        fetchStatus: "failed",
        savedEpisodes: 12,
        totalEpisodes: 30,
        resumeEpisodeId: "13"
      },
      isResumeSubmitting: true
    });
    const { container, root, dom } = await renderPanel(props);

    await click(getButtonByText(container, "作品情報"), dom);
    await click(getButtonByText(container, "作品管理"), dom);
    const resumeButton = getButtonByText(container, "再開中...");
    expect(resumeButton.disabled).toBe(true);
    await click(resumeButton, dom);
    expect(props.onResumeNovel).not.toHaveBeenCalled();

    await act(async () => {
      root.unmount();
    });
  });

  it("未取得話があるときは操作列から再開できる", async () => {
    const props = createProps({
      currentNovel: {
        novelId: "n1",
        title: "小説A",
        author: "作者A",
        fetcherWorkId: "work-1",
        lastReadEpisodeIndex: null,
        fetchStatus: "partial",
        savedEpisodes: 12,
        totalEpisodes: 30,
        resumeEpisodeId: "13"
      }
    });
    const { container, root, dom } = await renderPanel(props);

    await click(getButtonByText(container, "作品情報"), dom);
    await click(getButtonByText(container, "作品管理"), dom);
    const resumeButton = getButtonByText(container, "再開");
    expect(resumeButton.disabled).toBe(false);
    await click(resumeButton, dom);
    expect(props.onResumeNovel).toHaveBeenCalledWith("n1");

    await act(async () => {
      root.unmount();
    });
  });

  it("resumeEpisodeId がなくても表示中の未取得話から再開できる", async () => {
    const props = createProps({
      currentNovel: {
        novelId: "n1",
        title: "小説A",
        author: "作者A",
        fetcherWorkId: "work-1",
        lastReadEpisodeIndex: null,
        totalEpisodes: 30
      },
      visibleTocEpisodes: [
        {
          episodeIndex: "13",
          title: "第13話",
          chapter: null,
          subchapter: null,
          updatedAt: "2026-03-23T10:00:00Z",
          contentEtag: "etag-13",
          bodyStatus: "missing"
        }
      ]
    });
    const { container, root, dom } = await renderPanel(props);

    await click(getButtonByText(container, "作品情報"), dom);
    await click(getButtonByText(container, "作品管理"), dom);
    const resumeButton = getButtonByText(container, "再開");
    expect(resumeButton.disabled).toBe(false);
    await click(resumeButton, dom);
    expect(props.onResumeNovel).toHaveBeenCalledWith("n1");

    await act(async () => {
      root.unmount();
    });
  });

  it("モバイルでは作品情報の中で書籍情報を開閉し、書籍情報のパネルを維持する", async () => {
    const { container, root, dom } = await renderPanel(createProps());
    await click(getButtonByText(container, "作品情報"), dom);
    const button = getButtonByText(container, "書籍情報");
    expect(button.getAttribute("aria-expanded")).toBe("false");
    await click(button, dom);
    const publications = container.querySelector(".publication-block");
    expect(publications?.parentElement?.hidden).toBe(false);
    await click(button, dom);
    expect(publications?.parentElement?.hidden).toBe(true);
    await click(button, dom);
    expect(container.querySelector(".publication-block")).toBe(publications);
    await act(async () => root.unmount());
  });
});
