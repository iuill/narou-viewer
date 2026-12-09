import { expect, test } from "@playwright/test";
import {
  buildEpisodeLabel,
  clearBookmarks,
  createBookmark,
  exportNarouTitle,
  findNovelIdByTitle,
  getReadingState,
  gotoLibrary,
  illustratedNarouTitle,
  kakuyomuTitle,
  libraryPageSize,
  loadLibrary,
  listBookmarks,
  normalizeStoryText,
  novelStoryPreviewLength,
  openNovelDetailsByTitle,
  putReadingState,
  readerControlsNarouTitle,
  setupLibrarySmokeSuite
} from "./library-smoke.helpers";

setupLibrarySmokeSuite(test);

test.describe("pc-xga 代表の catalog checks", () => {
  test.skip(({ hasTouch }) => hasTouch === true, "catalog の非エンジン依存確認は pc-xga で代表する");

  test("Library と右ペインをそれぞれスクロールできる", async ({ page, request }) => {
    await gotoLibrary(page);
    await openNovelDetailsByTitle(page, request, readerControlsNarouTitle);

    const library = page.locator(".library-panel");
    const details = page.locator(".toc-panel");
    const title = details.getByRole("heading", { name: readerControlsNarouTitle });
    await expect(title).toBeInViewport();
    await library.hover();
    await page.mouse.wheel(0, 600);
    await expect.poll(() => library.evaluate((element) => element.scrollTop)).toBeGreaterThan(0);
    await expect(title).toBeInViewport();
    expect(await details.evaluate((element) => element.scrollTop)).toBe(0);

    const libraryScrollTop = await library.evaluate((element) => element.scrollTop);
    await details.hover();
    await page.mouse.wheel(0, 500);
    await expect.poll(() => details.evaluate((element) => element.scrollTop)).toBeGreaterThan(0);
    expect(await library.evaluate((element) => element.scrollTop)).toBe(libraryScrollTop);
    expect(await page.evaluate(() => window.scrollY)).toBe(0);
  });

  test("高さの小さい画面では Library の末尾からページをスクロールできる", async ({ page }) => {
    await page.setViewportSize({ width: 1024, height: 480 });
    await gotoLibrary(page);

    const library = page.locator(".library-panel");
    await library.evaluate((element) => {
      element.scrollTop = element.scrollHeight;
    });
    await library.hover({ position: { x: 20, y: 20 } });
    expect(await page.evaluate(() => window.scrollY)).toBe(0);
    await page.mouse.wheel(0, 500);
    await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(0);
  });

  test("右ペインの下部で話一覧を切り替えると新しいページの先頭へ戻る", async ({ page, request }) => {
    const novelId = await findNovelIdByTitle(request, readerControlsNarouTitle);
    const tocPath = `/api/library/novels/${encodeURIComponent(novelId)}/toc`;
    const response = await request.get(tocPath);
    expect(response.ok()).toBe(true);
    const toc = await response.json() as { episodes: Record<string, unknown>[] };
    expect(toc.episodes[0]).toBeDefined();
    const episodes = Array.from({ length: 75 }, (_, index) => ({
      ...toc.episodes[0], episodeIndex: String(index + 1), title: `確認用の第${index + 1}話`
    }));
    await page.route(`**${tocPath}`, (route) => route.fulfill({ json: { ...toc, totalEpisodes: episodes.length, episodes } }));
    await page.goto(`/?${new URLSearchParams({ novelId })}`);

    const pane = page.locator(".toc-panel");
    const top = pane.getByRole("navigation", { name: "話一覧ページ切り替え", exact: true });
    const bottom = pane.getByRole("navigation", { name: "話一覧ページ切り替え（下部）", exact: true });
    await bottom.getByRole("button", { name: "次へ" }).click();
    await expect(top).toHaveText(/51-75 \/ 75 件/u);
    await expect(top).toBeFocused();
    await expect(pane.locator('.toc-item[data-episode-index="51"]')).toBeInViewport();
  });

  test("ライブラリ一覧をタイトルや作者名で絞り込みできる", async ({ page, request }) => {
    const library = await loadLibrary(request);
    await gotoLibrary(page);

    const filterInput = page.getByRole("searchbox", { name: "ライブラリ絞り込み" });
    await filterInput.fill("カクヨム");
    await expect(page.locator(".library-card")).toHaveCount(1);
    await expect(page.locator(".library-card").first()).toContainText("カクヨム");
    await expect(page.locator(".library-panel .panel-header p")).toHaveText(`1 / ${library.novels.length} 作品`);

    await filterInput.fill("ケースA");
    await expect(page.locator(".library-card")).toHaveCount(1);
    await expect(page.locator(".library-card").first()).toContainText(illustratedNarouTitle);

    await page.getByRole("button", { name: "クリア" }).click();
    await expect(page.locator(".library-card")).toHaveCount(Math.min(library.novels.length, libraryPageSize));
    await expect(page.locator(".library-panel .panel-header p")).toHaveText(`${library.novels.length} 作品`);
  });

  test("ライブラリ一覧・既読・栞情報を YAML でエクスポートできる", async ({ page, request }) => {
    const library = await loadLibrary(request);
    await gotoLibrary(page);
    const novelId = await findNovelIdByTitle(request, exportNarouTitle);

    await clearBookmarks(request, novelId);
    await putReadingState(request, novelId, "1");

    try {
      await createBookmark(request, novelId, "1", 12, "E2E export bookmark");
      await gotoLibrary(page);
      await page.locator(".library-management-menu > summary").click();

      const [download] = await Promise.all([
        page.waitForEvent("download"),
        page.getByRole("button", { name: "ライブラリを書き出す", exact: true }).click()
      ]);
      const stream = await download.createReadStream();

      if (!stream) {
        throw new Error("export download stream was not available");
      }

      const chunks: Buffer[] = [];
      for await (const chunk of stream) {
        chunks.push(Buffer.isBuffer(chunk) ? chunk : Buffer.from(chunk));
      }

      const exportedYaml = Buffer.concat(chunks).toString("utf8");

      expect(download.suggestedFilename()).toMatch(/^narou-viewer-library-.+\.yaml$/u);
      expect(exportedYaml).toContain("formatVersion: 1");
      expect(exportedYaml).toContain(`novelsCount: ${library.novels.length}`);
      expect(exportedYaml).toContain(`novelId: ${novelId}`);
      expect(exportedYaml).toContain(`title: ${exportNarouTitle}`);
      expect(exportedYaml).toContain("lastReadEpisodeIndex: \"1\"");
      expect(exportedYaml).toContain("episodeIndex: \"1\"");
      expect(exportedYaml).toContain("label: E2E export bookmark");
      expect(exportedYaml).toContain("position: 12");

      await clearBookmarks(request, novelId);
      await putReadingState(request, novelId, null);
      const importNovel = library.novels.find((novel) => novel.novelId === novelId);
      if (!importNovel) {
        throw new Error("export fixture novel was not found");
      }
      const importDocument = {
        formatVersion: 1,
        exportedAt: "2026-07-28T12:00:00Z",
        novelsCount: 1,
        exportWarnings: [],
        novels: [{
          novelId,
          fetcherWorkId: importNovel.fetcherWorkId,
          title: importNovel.title,
          author: importNovel.author,
          siteName: importNovel.siteName,
          tocUrl: importNovel.tocUrl,
          updatedAt: importNovel.updatedAt,
          lastActivityAt: importNovel.lastActivityAt ?? null,
          totalEpisodes: importNovel.totalEpisodes,
          savedEpisodes: importNovel.savedEpisodes ?? null,
          fetchStatus: importNovel.fetchStatus ?? null,
          readingState: {
            lastReadEpisodeIndex: "1",
            position: 0,
            updatedAt: "2026-07-28T12:00:00Z"
          },
          bookmarks: [{
            id: "e2e-import-bookmark",
            novelId,
            episodeIndex: "1",
            position: 12,
            label: "E2E export bookmark",
            createdAt: "2026-07-28T12:00:00Z"
          }]
        }]
      };
      page.once("dialog", (dialog) => dialog.accept());
      await page.getByLabel("読み込むライブラリファイルを選択").setInputFiles({
        name: "library-export.yaml",
        mimeType: "application/x-yaml",
        buffer: Buffer.from(JSON.stringify(importDocument))
      });
      await expect(page.locator(".message")).toContainText("読み込みました。");
      const restoredState = await getReadingState(request, novelId);
      expect(restoredState.lastReadEpisodeIndex).toBe("1");
      const restoredBookmarks = await listBookmarks(request, novelId);
      expect(restoredBookmarks).toEqual(
        expect.arrayContaining([
          expect.objectContaining({ episodeIndex: "1", position: 12, label: "E2E export bookmark" })
        ])
      );
    } finally {
      await clearBookmarks(request, novelId);
      await putReadingState(request, novelId, null);
    }
  });
});

test("Library の上下からページを切り替えられる", async ({ page, request }) => {
  const { novels } = await loadLibrary(request);
  const [fixture] = novels;
  if (!fixture) {
    throw new Error("ページ切り替え用の合成作品がありません");
  }
  await page.route("**/api/library/novels", (route) =>
    route.fulfill({
      json: {
        novels: [
          fixture,
          ...Array.from({ length: libraryPageSize }, (_, index) => ({
            ...fixture,
            novelId: `paging-fixture-${index + 1}`,
            title: `ページ切り替え確認 ${index + 1}`
          }))
        ]
      }
    })
  );
  await gotoLibrary(page);

  const top = page.getByRole("navigation", { name: "ライブラリ一覧ページ切り替え", exact: true });
  const bottom = page.getByRole("navigation", { name: "ライブラリ一覧ページ切り替え（下部）", exact: true });
  await expect(bottom).toContainText(`1-${libraryPageSize} / ${libraryPageSize + 1} 件`);
  await bottom.getByRole("button", { name: "次へ" }).click();
  await expect(top).toContainText("2 / 2 ページ");
  await expect(top).toBeFocused();
  await expect(bottom).toContainText("2 / 2 ページ");
  const cards = page.locator(".library-card");
  await expect(cards).toHaveCount(1);
  await expect(cards.locator(".library-card-title-row")).toBeInViewport();

  await top.getByRole("button", { name: "前へ" }).click();
  await expect(bottom).toContainText("1 / 2 ページ");
  await expect(cards).toHaveCount(libraryPageSize);
});

test("ISBN 追加後に書籍情報タブで表紙を確認できる", async ({ page, request, hasTouch }) => {
  const novelId = await findNovelIdByTitle(request, illustratedNarouTitle);
  const publications = `/api/library/novels/${encodeURIComponent(novelId)}/publications`;
  const isbn13 = "9784040000008";
  const coverUrl = "/apple-touch-icon.png";
  let saved = false;
  await page.route("**/api/library/novels", async (route) => {
    const response = await route.fetch();
    if (!saved || !response.ok()) {
      await route.fulfill({ response });
      return;
    }
    const library: Awaited<ReturnType<typeof loadLibrary>> = await response.json();
    await route.fulfill({
      response,
      json: {
        novels: library.novels.map((novel) =>
          novel.novelId === novelId ? { ...novel, publicationCoverImageUrl: coverUrl } : novel
        )
      }
    });
  });
  await page.route(`**${publications}`, (route) =>
    route.fulfill({ json: { novelId, entries: [] } })
  );
  await page.route(`**${publications}/entries`, async (route) => {
    expect(route.request().postDataJSON()).toEqual({ kind: "novel", mode: "isbn", isbn13 });
    saved = true;
    await route.fulfill({
      status: 201,
      json: {
        novelId,
        entries: [{ id: `novel-${isbn13}`, kind: "novel", status: "manual", override: "isbn", isbn13, imageUrl: coverUrl }]
      }
    });
  });

  await gotoLibrary(page);
  if (hasTouch) {
    await page.getByRole("searchbox", { name: "ライブラリ絞り込み" }).fill(illustratedNarouTitle);
    await page.getByRole("button", { name: `${illustratedNarouTitle} の書籍情報を開く` }).click();
  } else {
    await openNovelDetailsByTitle(page, request, illustratedNarouTitle);
    await page.getByRole("tab", { name: /書籍情報/ }).click();
  }

  const input = page.getByRole("textbox", { name: "小説版を追加 ISBN13" });
  await input.fill(isbn13);
  const refresh = page.waitForResponse((response) => saved && new URL(response.url()).pathname === "/api/library/novels");
  await page.getByRole("button", { name: "小説版を追加", exact: true }).click();
  await refresh;
  const cover = page.locator(".publication-card .publication-cover img");
  await expect(cover).toHaveAttribute("src", coverUrl);
  await expect(cover).toBeInViewport({ ratio: 0.9 });
  await expect(input).toHaveValue("");
  await expect(page.getByRole("tab", { name: /書籍情報/ })).toHaveAttribute("aria-selected", "true");

  if (hasTouch) {
    await page.getByRole("button", { name: "ライブラリへ" }).click();
  }
  const listCard = page.locator(".library-card").filter({ hasText: illustratedNarouTitle });
  await expect(listCard.locator(".library-card-cover img")).toHaveAttribute("src", coverUrl);
});

test("トップページ右ペインの長いあらすじを展開と折りたたみで切り替えられる", async ({ page, request }) => {
  test.skip(test.info().project.use.hasTouch === true, "モバイルではトップページに作品詳細を表示しない");
  await gotoLibrary(page);

  await openNovelDetailsByTitle(page, request, illustratedNarouTitle);

  const summary = page.locator(".novel-summary-story");
  const story = summary.locator("p");
  const collapsedStory = normalizeStoryText(await story.innerText());
  expect(Array.from(collapsedStory).length).toBeLessThanOrEqual(novelStoryPreviewLength + 1);
  expect(collapsedStory.endsWith("…")).toBeTruthy();

  const expandButton = summary.getByRole("button", { name: "すべて表示" });
  await expect(expandButton).toHaveAttribute("aria-expanded", "false");
  await expandButton.click();

  const expandedStory = normalizeStoryText(await summary.locator("p").innerText());
  expect(Array.from(expandedStory).length).toBeGreaterThan(Array.from(collapsedStory).length);
  const collapseButton = summary.getByRole("button", { name: "折りたたみ" });
  await expect(collapseButton).toHaveAttribute("aria-expanded", "true");
  await collapseButton.click();

  await expect(summary.locator("p")).toHaveText(collapsedStory);
  await expect(summary.getByRole("button", { name: "すべて表示" })).toHaveAttribute("aria-expanded", "false");
});

test("カクヨム作品の話一覧は toc.yaml の順序を保持する", async ({ page, request }) => {
  test.skip(test.info().project.use.hasTouch === true, "モバイルではトップページに作品詳細を表示しない");
  await gotoLibrary(page);
  const { toc } = await openNovelDetailsByTitle(page, request, kakuyomuTitle);

  const expectedEpisodeLabels = toc.episodes.map((episode) => buildEpisodeLabel(episode)).slice(0, 8);
  const actualEpisodeLabels = (await page.locator(".toc-item strong").allTextContents())
    .map((text) => text.trim())
    .slice(0, expectedEpisodeLabels.length);
  const actualDisplayedIndexes = (await page.locator(".toc-item .toc-index").allTextContents())
    .map((text) => text.trim())
    .slice(0, expectedEpisodeLabels.length);

  expect(actualEpisodeLabels).toEqual(expectedEpisodeLabels);
  expect(actualDisplayedIndexes).toEqual(expectedEpisodeLabels.map((_, index) => `#${index + 1}`));
});

test("カクヨム作品では長い episode ID をタイトルと通し番号で表示する", async ({ page, request }) => {
  test.skip(test.info().project.use.hasTouch === true, "モバイルではトップページに作品詳細を表示しない");
  await gotoLibrary(page);

  const { novelId, toc } = await openNovelDetailsByTitle(page, request, kakuyomuTitle);
  const firstEpisode = toc.episodes[0];

  if (!firstEpisode) {
    throw new Error("カクヨム fixture に話がありません");
  }

  await clearBookmarks(request, novelId);

  try {
    await putReadingState(request, novelId, firstEpisode.episodeIndex);
    await createBookmark(request, novelId, firstEpisode.episodeIndex, 12, "先頭付近");

    await page.goto("/");
    await gotoLibrary(page);

    const novelCard = page.locator(".library-card").filter({ hasText: kakuyomuTitle }).first();
    await expect(novelCard).toContainText(`既読: ${firstEpisode.title}`);
    await expect(novelCard).not.toContainText(firstEpisode.episodeIndex);

    await openNovelDetailsByTitle(page, request, kakuyomuTitle);
    await expect(page.locator(".novel-summary")).toContainText("最終既読");
    await expect(page.locator(`.novel-summary [data-episode-index="${firstEpisode.episodeIndex}"]`).first()).toHaveText(
      firstEpisode.title
    );
    const latestBookmarkRow = page.locator(".novel-summary dl div").filter({ hasText: "最新栞" }).first();
    await expect(latestBookmarkRow.getByRole("button")).toHaveText(firstEpisode.title);
    await page.getByRole("tab", { name: /栞/ }).click();
    const bookmarkItem = page.locator(`.bookmark-item[data-episode-index="${firstEpisode.episodeIndex}"]`).first();
    await expect(bookmarkItem).toContainText(`${firstEpisode.title} - 先頭付近`);
    await bookmarkItem.getByRole("button", { name: "開く" }).click();
    await expect(page.getByRole("button", { name: "一覧へ戻る" })).toBeVisible();
    await expect.poll(() => new URL(page.url()).searchParams.get("episode")).toBe(firstEpisode.episodeIndex);
    await expect(page.locator(".reader-page-viewport")).toBeVisible();
    await page.getByRole("button", { name: "一覧へ戻る" }).click();

    await page.getByRole("tab", { name: /話/ }).click();
    await expect(page.locator(`.toc-item[data-episode-index="${firstEpisode.episodeIndex}"] .toc-index`).first()).toHaveText(
      "#1"
    );
  } finally {
    await clearBookmarks(request, novelId);
    await putReadingState(request, novelId, null);
  }
});
