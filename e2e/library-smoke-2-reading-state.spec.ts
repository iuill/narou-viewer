import { expect, test, type Page } from "@playwright/test";
import {
  disableReaderStateSave,
  enableReaderStateSave,
  ensureLibraryPanelVisible,
  findFirstReadableEpisodeIndex,
  findNovelIdByTitle,
  getLongNarouEpisodeIndex,
  getReadingState,
  goToNextReaderPage,
  gotoLibrary,
  illustratedNarouTitle,
  openEpisodeByIndex,
  openNovelByTitle,
  putReadingState,
  readPageIndicator,
  readingStateAnchorNarouTitle,
  readingStateNarouTitle,
  setupLibrarySmokeSuite
} from "./library-smoke.helpers";

setupLibrarySmokeSuite(test);

async function expectNovelBefore(page: Page, earlierNovelId: string, laterNovelId: string) {
  const novelIds = await page.locator(".library-card").evaluateAll((cards) =>
    cards.map((card) => card.getAttribute("data-novel-id") ?? "")
  );
  const earlierIndex = novelIds.indexOf(earlierNovelId);
  const laterIndex = novelIds.indexOf(laterNovelId);

  expect(earlierIndex, `${earlierNovelId} should be visible in the library`).toBeGreaterThanOrEqual(0);
  expect(laterIndex, `${laterNovelId} should be visible in the library`).toBeGreaterThanOrEqual(0);
  expect(earlierIndex, `${earlierNovelId} should be listed before ${laterNovelId}`).toBeLessThan(laterIndex);
}

test("未読で絞り込んだ作品を読み始めても本文は閉じず、一覧に戻ると未読の対象から外れる", async ({ page, request, hasTouch }) => {
  await enableReaderStateSave(page);
  const novelId = await findNovelIdByTitle(request, illustratedNarouTitle);
  try {
    await gotoLibrary(page);
    await page.getByRole("searchbox", { name: "ライブラリ絞り込み" }).fill(illustratedNarouTitle);
    const toggle = page.getByRole("button", { name: "並び替え・絞り込み" });
    const reading = page.getByRole("combobox", { name: "読書状態" });
    await toggle.click();
    await reading.selectOption("unread");
    await toggle.click();

    const card = page.locator(".library-card").filter({ hasText: illustratedNarouTitle });
    await expect(card.locator(".library-card-chip.reading")).toHaveText("未読");
    if (hasTouch) {
      await card.locator(".library-card-title-row strong").tap();
    } else {
      await card.getByRole("button", { name: "読み始める", exact: true }).click();
    }
    await expect(page.locator(".reader-prose-paged p").first()).toBeAttached();
    await expect(page.locator(".reader-page-viewport")).toBeVisible();
    await expect.poll(async () => (await getReadingState(request, novelId)).lastReadEpisodeIndex).not.toBeNull();
    await page.getByRole("button", { name: "一覧へ戻る" }).click();

    await expect(page.getByText("条件に一致する作品がありません", { exact: true })).toBeVisible();
    await expect(card).toHaveCount(0);
    await toggle.click();
    await expect(reading).toHaveValue("unread");
    await reading.selectOption("read");
    await expect(card.locator(".library-card-chip.reading")).toHaveText(/^既読: .+/);
  } finally {
    await disableReaderStateSave(page);
    await putReadingState(request, novelId, null);
  }
});

test("既読位置が保存・復元され、一覧へ戻ると対象作品が活動順の先頭へ移動する", async ({ page, request }, testInfo) => {
  const useTouch = testInfo.project.use.hasTouch === true;
  testInfo.setTimeout(60_000);
  await enableReaderStateSave(page);

  await gotoLibrary(page);

  const novelId = await findNovelIdByTitle(request, readingStateNarouTitle);
  const anchorNovelId = await findNovelIdByTitle(request, readingStateAnchorNarouTitle);
  const resumeEpisodeIndex = await getLongNarouEpisodeIndex(request, novelId);

  await putReadingState(request, novelId, null);
  await putReadingState(request, anchorNovelId, null);

  try {
    await gotoLibrary(page);
    await ensureLibraryPanelVisible(page);
    await expectNovelBefore(page, anchorNovelId, novelId);

    const openedNovel = await openNovelByTitle(page, request, readingStateNarouTitle);
    expect(openedNovel.novelId).toBe(novelId);

    await openEpisodeByIndex(page, resumeEpisodeIndex);
    await expect
      .poll(async () => (await readPageIndicator(page)).total, {
        message: "reading position restore test requires a multi-page episode"
      })
      .toBeGreaterThan(1);

    await goToNextReaderPage(page, useTouch);
    await expect.poll(async () => (await readPageIndicator(page)).current).toBe(2);

    const currentPage = await readPageIndicator(page);
    expect(currentPage.current).toBe(2);

    await expect
      .poll(
        async () => {
          const state = await getReadingState(request, novelId);
          return state.position;
        },
        {
          message: "reading state should persist the current position"
        }
      )
      .toBeGreaterThan(0);
    const savedState = await getReadingState(request, novelId);
    expect(savedState.lastReadEpisodeIndex).toBe(resumeEpisodeIndex);

    await page.getByRole("button", { name: "一覧へ戻る" }).click();
    await ensureLibraryPanelVisible(page);
    await expectNovelBefore(page, novelId, anchorNovelId);

    if (useTouch) {
      const selectedCard = page.locator(`.library-card.selected[data-novel-id="${novelId}"]`);
      await selectedCard.locator(".library-card-title-row strong").tap();
    } else {
      await expect(page.locator(".toc-panel .panel-header h2")).toHaveText(readingStateNarouTitle);
      await page.getByRole("button", { name: "作品詳細を閉じる" }).click();
      const card = page.locator(`.library-card[data-novel-id="${novelId}"]`);
      await card.getByRole("button", { name: "続きを読む", exact: true }).click();
    }

    await expect(page.getByRole("button", { name: "一覧へ戻る" })).toBeVisible();
    await expect.poll(() => new URL(page.url()).searchParams.get("episode")).toBe(resumeEpisodeIndex);
    await expect
      .poll(() => new URL(page.url()).searchParams.get("pos"), {
        message: "restored reader URL should include the saved position"
      })
      .toBe(String(savedState.position));
    await expect(page.locator(".reader-page-viewport")).toBeVisible();
    if (useTouch) {
      await expect
        .poll(async () => (await readPageIndicator(page)).current, {
          message: "touch reader should reopen on a readable page after restoring the saved position"
        })
        .toBeGreaterThan(0);
      return;
    }
    await expect
      .poll(async () => (await readPageIndicator(page)).current, {
        message: "reader should reopen on the saved page"
      })
      .toBe(currentPage.current);

    await page.getByRole("button", { name: "一覧へ戻る" }).click();
    await ensureLibraryPanelVisible(page);
    const lastRead = page.locator(".novel-summary dl div").filter({ hasText: "最終既読" }).first().getByRole("button");
    await expect(lastRead).toBeEnabled();

    await putReadingState(request, novelId, resumeEpisodeIndex);
    await lastRead.click();
    await expect(page.getByRole("button", { name: "一覧へ戻る" })).toBeVisible();
    await expect.poll(() => new URL(page.url()).searchParams.get("pos")).toBe("0");

    await page.getByRole("button", { name: "一覧へ戻る" }).click();
    await ensureLibraryPanelVisible(page);
    await expect(lastRead).toHaveAttribute("data-episode-index", resumeEpisodeIndex);
    const otherEpisodeIndex = await findFirstReadableEpisodeIndex(request, novelId);
    expect(otherEpisodeIndex).not.toBe(resumeEpisodeIndex);

    await putReadingState(request, novelId, otherEpisodeIndex);
    await page.evaluate(() => window.dispatchEvent(new Event("focus")));
    await expect(page.locator(`.library-card[data-novel-id="${novelId}"] .library-card-chip.reading`)).toHaveText(
      `既読: ${otherEpisodeIndex}`
    );
    await expect(lastRead).toHaveAttribute("data-episode-index", otherEpisodeIndex);
    await lastRead.click();
    await expect.poll(() => new URL(page.url()).searchParams.get("episode")).toBe(otherEpisodeIndex);
  } finally {
    await disableReaderStateSave(page);
    await page.goto("about:blank");
    await putReadingState(request, novelId, null);
    await putReadingState(request, anchorNovelId, null);
  }
});
