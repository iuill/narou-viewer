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
  openManagementPanel,
  openNovelDetailsByTitle,
  putReadingState,
  setupLibrarySmokeSuite
} from "./library-smoke.helpers";

setupLibrarySmokeSuite(test);

test("作品一覧を最終既読日時やタイトルで並べ替え、検索語・サイト・作者・読書状態で絞り込める", async ({ page }) => {
  const [a, b, c, d, e] = ["A 海の地図", "B 森の地図", "C 山の手紙", "D 空の地図", "E 川の地図"] as const;
  const novels = [
    { title: c, siteName: "小説家になろう", author: "春野", lastReadAt: "2026-01-01T09:00:00Z" },
    { title: b, siteName: "小説家になろう", author: "春野", lastReadAt: null },
    { title: d, siteName: "カクヨム", author: "春野", lastReadAt: "2026-01-01T12:00:00Z" },
    { title: e, siteName: "小説家になろう", author: "青島", lastReadAt: "2026-01-03T09:00:00Z" },
    { title: a, siteName: "小説家になろう", author: "春野", lastReadAt: "2026-01-02T09:00:00Z" }
  ].map((novel, index) => ({
    ...novel,
    novelId: `sorting-${index}`,
    fetcherWorkId: String(index + 1),
    tocUrl: null,
    updatedAt: `2026-02-0${5 - index}T00:00:00Z`,
    lastReadEpisodeIndex: novel.lastReadAt ? "1" : null,
    lastReadEpisodeTitle: novel.lastReadAt ? "第1話" : null,
    latestBookmarkEpisodeIndex: null,
    bookmarkCount: 0,
    totalEpisodes: 2
  }));
  await page.route("**/api/library/novels", (route) => route.fulfill({ json: { novels } }));
  await gotoLibrary(page);

  const titles = page.locator(".library-card-title-row strong");
  const toggle = page.getByRole("button", { name: "並び替え・絞り込み" });
  const sort = page.getByRole("combobox", { name: "並び順" });
  const query = page.getByRole("searchbox", { name: "ライブラリ絞り込み" });
  const reading = page.getByRole("combobox", { name: "読書状態" });
  await expect(titles).toHaveText([c, b, d, e, a]);
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  await toggle.click();
  await expect(sort).toHaveValue("activity");
  await sort.selectOption("read-desc");
  await expect(titles).toHaveText([e, a, d, c, b]);
  await sort.selectOption("read-asc");
  await expect(titles).toHaveText([c, d, a, e, b]);
  await sort.selectOption("title-asc");
  await expect(titles).toHaveText([a, b, c, d, e]);
  await sort.selectOption("title-desc");
  await expect(titles).toHaveText([e, d, c, b, a]);

  await query.fill("地図");
  await expect(titles).toHaveText([e, d, b, a]);
  await page.getByRole("combobox", { name: "サイト" }).selectOption("小説家になろう");
  await expect(titles).toHaveText([e, b, a]);
  await page.getByRole("combobox", { name: "作者" }).selectOption("春野");
  await expect(titles).toHaveText([b, a]);
  await reading.selectOption("read");
  await expect(titles).toHaveText([a]);
  await reading.selectOption("unread");
  await expect(titles).toHaveText([b]);
  await toggle.click();
  await expect(sort).toBeHidden();
  await expect(titles).toHaveText([b]);

  await page.getByRole("button", { name: "絞り込みを解除" }).click();
  await expect(query).toHaveValue("");
  await expect(titles).toHaveText([e, d, c, b, a]);
  await toggle.click();
  await expect(reading).toHaveValue("all");
  await expect(sort).toHaveValue("title-desc");
  await sort.selectOption("activity");
  await expect(titles).toHaveText([c, b, d, e, a]);
});

test.describe("pc-xga 代表の catalog checks", () => {
  test.skip(({ hasTouch }) => hasTouch === true, "catalog の非エンジン依存確認は pc-xga で代表する");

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

    await page.getByRole("button", { name: "絞り込みを解除" }).click();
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
      const management = await openManagementPanel(page, "ライブラリ管理");

      const [download] = await Promise.all([
        page.waitForEvent("download"),
        management.getByRole("button", { name: "ライブラリを書き出す", exact: true }).click()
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
      await management.getByLabel("読み込むライブラリファイルを選択").setInputFiles({
        name: "library-export.yaml",
        mimeType: "application/x-yaml",
        buffer: Buffer.from(JSON.stringify(importDocument))
      });
      await expect(management.getByRole("status").filter({ hasText: "読み込みました。" })).toBeVisible();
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

test("作品情報で長いあらすじを展開して目次に戻れる", async ({ page, request }) => {
  const longStory = Array.from({ length: 100 }, (_, index) => `航海${index + 1}日目、海図に新しい航路を記した。`).join("\n");
  await page.route("**/api/library/novels/*/toc", async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...await response.json(), story: longStory } });
  });
  await gotoLibrary(page);
  await openNovelDetailsByTitle(page, request, illustratedNarouTitle);
  const infoTab = page.getByRole("tab", { name: "作品情報" });
  const info = page.getByRole("tabpanel", { name: "作品情報" });
  const toggle = info.getByRole("button", { name: /^あらすじ/ });
  const story = info.locator(".novel-summary-story");
  await infoTab.click();
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  await expect(story).toBeHidden();
  await toggle.click();
  await expect(toggle).toContainText("閉じる");
  await expect(story).toHaveText(longStory);

  await story.evaluate((element) => element.scrollIntoView({ block: "center" }));
  await expect.poll(() => story.evaluate((element) => element.getBoundingClientRect().top)).toBeLessThan(0);
  await expect(toggle).toBeInViewport({ ratio: 1 });
  await toggle.click();
  await expect(story).toBeHidden();
  await expect(info.getByRole("button", { name: /書籍情報/ })).toBeInViewport();
  await expect(info.getByRole("button", { name: "作品管理" })).toBeInViewport();

  await toggle.click();
  await expect(story).toBeVisible();
  await page.getByRole("tab", { name: /^目次/ }).click();
  await expect(page.locator(".toc-item").first()).toBeVisible();
  await infoTab.click();
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  await expect(story).toBeHidden();
});

test("カクヨム作品の話一覧は toc.yaml の順序を保持する", async ({ page, request }) => {
  test.skip(test.info().project.use.hasTouch === true, "話の並び順は PC で代表する");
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
  test.skip(test.info().project.use.hasTouch === true, "本文から直接詳細に戻る PC の操作を確認する");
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

    await page.getByRole("tab", { name: /^目次/ }).click();
    await expect(page.locator(`.toc-item[data-episode-index="${firstEpisode.episodeIndex}"] .toc-index`).first()).toHaveText(
      "#1"
    );

    const longTitle = "第一章　古い海図を広げた測量士が夜明けの港で小さな観測船を見つけるまでの記録";
    await page.route(`**/api/library/novels/${encodeURIComponent(novelId)}/toc`, (route) =>
      route.fulfill({ json: { ...toc, episodes: [{ ...firstEpisode, title: longTitle }, ...toc.episodes.slice(1)] } })
    );
    await page.reload();
    const summary = page.locator(".novel-summary");
    await expect(summary.getByRole("button")).toHaveText([longTitle, longTitle]);
    for (const link of await summary.getByRole("button").all()) {
      await expect(link).toHaveAttribute("title", longTitle);
      await expect(link).toBeInViewport({ ratio: 1 });
    }
    await expect(summary.locator("time")).toBeInViewport({ ratio: 1 });
    expect(await summary.evaluate((element) => element.scrollWidth <= element.clientWidth)).toBe(true);
  } finally {
    await clearBookmarks(request, novelId);
    await putReadingState(request, novelId, null);
  }
});
