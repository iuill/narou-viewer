import { expect, test } from "@playwright/test";
import {
  appTitle,
  findFirstReadableEpisodeIndex,
  findNovelIdByTitle,
  getLibraryCardInfo,
  gotoLibrary,
  illustratedNarouTitle,
  kakuyomuTitle,
  libraryPageSize,
  loadLibrary,
  openManagementPanel,
  openNovelDetailsByTitle,
  openNovelByTitle,
  setupLibrarySmokeSuite
} from "./library-smoke.helpers";

setupLibrarySmokeSuite(test);

test.describe("pc-xga 代表の fetcher validation", () => {
  test.skip(({ hasTouch }) => hasTouch === true, "request-only の配線確認は pc-xga で代表する");

  test("fetcher download API validates targets before proxying", async ({ request }) => {
    const response = await request.post("/api/fetcher/works/download", {
      data: {
        targets: []
      }
    });

    expect(response.status()).toBe(400);
    const payload = await response.json();
    expect(payload).toMatchObject({
      error: "targets must be a non-empty string array."
    });
  });
});

test("トップの入口は管理ボタンにまとまり、ダウンロードから作品を追加できる", async ({ page }) => {
  await gotoLibrary(page);
  await expect(page.getByRole("button", { name: "管理", exact: true })).toHaveAttribute("aria-haspopup", "dialog");
  await expect(page.getByRole("button", { name: /^(ダウンロード|AI機能|動作状況)$/ })).toHaveCount(0);

  if (test.info().project.use.hasTouch === true) {
    await expect(page.locator(".toc-panel")).toHaveCount(0);
    await expect(page.getByRole("button", { name: "ライブラリ", exact: true })).toBeVisible();
  }

  const panel = await openManagementPanel(page, "ダウンロード");
  const composer = panel.locator(".library-download-composer");
  await expect(composer).toBeVisible();
  const submitButton = composer.getByRole("button", { name: "ダウンロード" });
  await expect(submitButton).toBeDisabled();

  await composer.getByRole("textbox").fill("n9669bk");
  await expect(submitButton).toBeEnabled();
});

test("過去の失敗・中止はAI処理履歴に残し、管理のバッジには進行中の件数を表示する", async ({ page }) => {
  const jobs = ["failed", "canceled", "running"].map((status) => ({
    jobId: `fixture-${status}`, novelId: "fixture", kind: "extraction", status,
    novelTitle: "合成作品", requestedUpToEpisodeIndex: "1", createdAt: "2026-07-01T00:00:00Z"
  }));
  await page.route("**/api/ai-generation/jobs", (route) => route.fulfill({ json: { jobs } }));
  await gotoLibrary(page);
  const button = page.getByRole("button", { name: "管理", exact: true });
  await expect(button.locator(".management-badge")).toHaveText("1");
  const panel = await openManagementPanel(page, "AI機能");
  await expect(panel.getByRole("tab", { name: "AI機能" }).locator(".management-badge")).toHaveText("1");
  const failed = panel.getByRole("button", { name: /^失敗/ });
  await expect(failed).toContainText("2");
  await failed.click();
  await expect(panel.locator(".ai-job-card")).toHaveCount(2);
});

test("AI設定や管理タブを切り替えても背後の一覧を押し下げず、閉じると元の絞り込みに戻る", async ({ page }) => {
  await gotoLibrary(page);
  const filter = page.getByRole("searchbox", { name: "ライブラリ絞り込み" });
  await filter.fill(kakuyomuTitle);
  const card = page.locator(".library-card");
  await expect(card).toHaveCount(1);
  await expect(card).toContainText(kakuyomuTitle);
  const top = await card.evaluate((node) => node.getBoundingClientRect().top);

  const panel = await openManagementPanel(page, "AI機能");
  const menu = panel.getByRole("navigation", { name: "AI機能の画面" });
  const select = panel.getByRole("combobox", { name: "AI機能の画面" });
  if (await page.evaluate(() => window.innerWidth <= 1000)) {
    await expect(menu).toBeHidden();
    await expect(select).toHaveValue("jobs");
    await select.selectOption({ label: "設定" });
    await expect(select).toHaveValue("settings");
  } else {
    await expect(select).toBeHidden();
    await expect(menu.getByRole("button", { name: "AI処理の履歴" })).toHaveAttribute("aria-current", "page");
    const settings = menu.getByRole("button", { name: "設定", exact: true });
    await settings.click();
    await expect(settings).toHaveAttribute("aria-current", "page");
  }
  await expect(panel.getByRole("heading", { name: "連携モード" })).toBeVisible();
  await expect.poll(() => card.evaluate((node) => node.getBoundingClientRect().top)).toBeCloseTo(top, 0);
  await panel.getByRole("tab", { name: "ライブラリ管理" }).click();
  await expect(panel.getByRole("button", { name: "表紙を一括更新" })).toBeVisible();
  await panel.getByRole("tab", { name: "動作状況" }).click();
  await expect(panel.getByText("viewer-api", { exact: true })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(panel).toBeHidden();
  await expect(filter).toHaveValue(kakuyomuTitle);
  await expect(card).toContainText(kakuyomuTitle);
  await openManagementPanel(page, "ダウンロード");
  await expect(panel.getByRole("heading", { name: "保存済み作品の更新" })).toBeVisible();
});

test("ダウンロード一覧で選択した作品だけをまとめて更新できる", async ({ page, request }) => {
  const { novels } = await loadLibrary(request);
  const updates: { novelIds: string[] }[] = [];
  await page.route("**/api/fetcher/works/update", async (route) => {
    updates.push(route.request().postDataJSON());
    await route.fulfill({ json: { taskIds: ["update-1", "update-2"], message: "更新を開始しました。" } });
  });
  await gotoLibrary(page);
  const panel = await openManagementPanel(page, "ダウンロード");
  const update = panel.getByRole("button", { name: "選択した作品を更新" });
  await expect(update).toBeDisabled();
  for (const title of [illustratedNarouTitle, kakuyomuTitle]) {
    await panel.getByRole("checkbox", { name: `${title} を選択` }).check();
  }
  await update.click();
  await expect(panel).toContainText("2 作品の更新を受け付けました。");
  const selectedIds = novels
    .filter((novel) => [illustratedNarouTitle, kakuyomuTitle].includes(novel.title))
    .map((novel) => novel.novelId);
  expect(updates).toHaveLength(1);
  expect(updates[0]).toMatchObject({ forceRedownload: false, skipUnchanged: true });
  expect(updates[0].novelIds.sort()).toEqual(selectedIds.sort());
});

test("スマホ・タブレット幅で目次から4タブを開き、管理パネルを閉じると元の書籍情報に戻る", async ({ page }, testInfo) => {
  if (!testInfo.project.use.hasTouch) {
    await page.setViewportSize({ width: 768, height: 1024 });
  }
  await gotoLibrary(page);
  const card = page.locator(".library-card").filter({ hasText: illustratedNarouTitle });
  await expect(card.getByRole("button")).toHaveCount(2);
  const toc = card.getByRole("button", { name: `${illustratedNarouTitle} の目次を開く`, exact: true });
  await expect(toc).toHaveText("目次");
  await toc.click();
  const details = page.locator(".toc-panel");
  await expect(details.locator(".panel-header h2")).toHaveText(illustratedNarouTitle);
  await expect(page.locator(".library-panel")).toBeHidden();
  await expect(page.locator(".reader-shell")).toHaveCount(0);
  await expect.poll(() => new URL(page.url()).searchParams.get("episode")).toBeNull();
  await expect(details.getByRole("tab")).toHaveText([/^目次/, /^栞/, /^作品メモ$/, /^作品情報$/]);
  await expect(details.getByRole("tab", { name: /^目次/, selected: true })).toBeVisible();
  await expect(details.locator(".toc-item").first()).toBeVisible();
  for (const name of [/^栞/, /^作品メモ$/, /^作品情報$/]) {
    await details.getByRole("tab", { name }).click();
    await expect(details.getByRole("tabpanel", { name })).toBeVisible();
  }
  const publications = details.getByRole("button", { name: /書籍情報/ });
  await expect(publications).toHaveAttribute("aria-expanded", "false");
  await publications.click();
  await expect(publications).toHaveAttribute("aria-expanded", "true");
  const panel = await openManagementPanel(page, "ダウンロード");
  await panel.getByRole("button", { name: "管理パネルを閉じる" }).click();
  await expect(details.getByRole("tab", { name: "作品情報", selected: true })).toBeVisible();
  await expect(publications).toHaveAttribute("aria-expanded", "true");
  await details.getByRole("button", { name: "ライブラリへ" }).click();
  await expect(details).toBeHidden();
  await toc.click();
  await expect(details.getByRole("tab", { name: /^目次/, selected: true })).toBeVisible();
  const episode = details.locator(".toc-item:enabled").first();
  const index = await episode.getAttribute("data-episode-index");
  await episode.click();
  await expect(page.locator(".reader-page-indicator")).toContainText("/");
  await expect.poll(() => new URL(page.url()).searchParams.get("episode")).toBe(index);
});

test.describe("PC の作品詳細パネル", () => {
  test.skip(({ hasTouch }) => hasTouch === true, "PC の作品一覧から開く右パネルを確認する");

  test("一覧から作品詳細を切り替え、同じ作品の再選択・閉じるボタン・Esc で一覧に戻れる", async ({ page }) => {
    await gotoLibrary(page);
    const first = page.locator(".library-card-primary-button").filter({ hasText: illustratedNarouTitle });
    const second = page.locator(".library-card-primary-button").filter({ hasText: kakuyomuTitle });
    const panel = page.locator(".toc-panel");
    const heading = panel.locator(".panel-header h2");
    await expect(first).toBeVisible();
    await expect(panel).toBeHidden();

    await first.click();
    await expect(heading).toHaveText(illustratedNarouTitle);
    await second.click();
    await expect(heading).toHaveText(kakuyomuTitle);
    await second.click();
    await expect(panel).toBeHidden();

    await first.click();
    await panel.getByRole("button", { name: "作品詳細を閉じる" }).click();
    await expect(panel).toBeHidden();
    await first.press("Enter");
    await expect(heading).toHaveText(illustratedNarouTitle);
    await expect(panel).toBeFocused();
    await page.keyboard.press("Escape");
    await expect(panel).toBeHidden();
    await expect(first).toBeFocused();
  });

  test("AI処理履歴から一覧の対象外の作品を開くときだけ絞り込みを解除する", async ({ page, request }) => {
    const novelId = await findNovelIdByTitle(request, illustratedNarouTitle);
    await page.route("**/api/ai-generation/jobs", (route) => route.fulfill({
      json: { jobs: [{
        jobId: "map-fixture", kind: "world_map", status: "running", novelId, novelTitle: illustratedNarouTitle,
        targetEpisodeNumber: 1, requestedUpToEpisodeIndex: "1", createdAt: "2026-07-01T00:00:00Z"
      }] }
    }));
    await gotoLibrary(page);
    const filter = page.getByRole("searchbox", { name: "ライブラリ絞り込み" });
    const details = page.locator(".toc-panel");
    for (const query of [kakuyomuTitle, illustratedNarouTitle]) {
      await filter.fill(query);
      await expect(page.locator(".library-card")).toHaveCount(1);
      const panel = await openManagementPanel(page, "AI機能");
      await panel.getByRole("button", { name: "作品を開く" }).click();
      await expect(panel).toBeHidden();
      await expect(details.locator(".panel-header h2")).toHaveText(illustratedNarouTitle);
      await expect(filter).toHaveValue(query === illustratedNarouTitle ? query : "");
      await details.getByRole("button", { name: "作品詳細を閉じる" }).click();
    }
  });

  test("作品詳細の4タブを切り替え、作品情報の作品管理から更新と削除を選べる", async ({ page, request }) => {
    await gotoLibrary(page);
    const { toc, bookmarkCount } = await openNovelDetailsByTitle(page, request, illustratedNarouTitle);
    const panel = page.locator(".toc-panel");
    const headerButtons = panel.locator(".panel-header").first().getByRole("button");
    await expect(headerButtons).toHaveCount(1);
    await expect(headerButtons).toHaveAccessibleName("作品詳細を閉じる");
    const tabs = panel.getByRole("tablist");
    const names = [
      new RegExp(`^目次\\s*${toc.episodes.length}\\s*話$`),
      new RegExp(`^栞\\s*${bookmarkCount}\\s*件$`),
      /^作品メモ$/,
      /^作品情報$/
    ];
    await expect(tabs.getByRole("tab")).toHaveText(names);
    await expect(tabs.getByRole("tab", { selected: true })).toHaveAccessibleName(names[0]);
    const update = panel.getByRole("button", { name: "更新", exact: true });
    const remove = panel.getByRole("button", { name: "削除", exact: true });
    for (const name of names.slice(1)) {
      await tabs.getByRole("tab", { name }).click();
      await expect(tabs.getByRole("tab", { selected: true })).toHaveAccessibleName(name);
      await expect(panel.getByRole("tabpanel")).toHaveAccessibleName(name);
    }
    const management = panel.getByRole("button", { name: "作品管理" });
    await expect(panel.getByRole("button", { name: /書籍情報/ })).toHaveAttribute("aria-expanded", "false");
    await expect(management).toHaveAttribute("aria-expanded", "false");
    await expect(update).toBeHidden();
    await expect(remove).toBeHidden();
    await management.click();
    await expect(management).toHaveAttribute("aria-expanded", "true");
    await expect(panel.getByRole("button", { name: "表示タイトルを編集" })).toBeVisible();
    await expect(update).toBeVisible();
    await expect(remove).toBeVisible();
    await management.click();
    await expect(management).toHaveAttribute("aria-expanded", "false");
    await expect(remove).toBeHidden();
    await page.keyboard.press("Escape");
    await expect(panel).toBeHidden();
  });

  test("「読み始める」で直接先頭の話を読み、一覧へ戻るとその作品の詳細が開く", async ({ page, request }) => {
    const novelId = await findNovelIdByTitle(request, illustratedNarouTitle);
    const episode = await findFirstReadableEpisodeIndex(request, novelId);
    await gotoLibrary(page);
    const card = page.locator(".library-card").filter({ hasText: illustratedNarouTitle });
    let resume!: () => void;
    const pending = new Promise<void>((resolve) => { resume = resolve; });
    await page.route(`**/api/library/novels/${novelId}/toc`, async (route) => {
      await pending;
      await route.continue();
    }, { times: 1 });
    await card.getByRole("button", { name: "読み始める", exact: true }).click();
    try {
      await expect(card.getByRole("button", { name: "読み込み中", exact: true })).toBeDisabled();
      await expect(page.locator(".toc-panel")).toHaveCount(0);
    } finally {
      resume();
    }
    await expect(page.locator(".reader-page-indicator")).toContainText("/");
    await expect.poll(() => new URL(page.url()).searchParams.get("novelId")).toBe(novelId);
    await expect.poll(() => new URL(page.url()).searchParams.get("episode")).toBe(episode);
    await page.getByRole("button", { name: "一覧へ戻る" }).click();
    await expect(page.locator(".toc-panel .panel-header h2")).toHaveText(illustratedNarouTitle);
    await expect(card).toBeVisible();
  });

  test("deep link で指定した小説を初回ロード後も維持する", async ({ page, request }) => {
    const library = await loadLibrary(request);
    expect(library.novels.length, "library should include at least two novels").toBeGreaterThan(1);

    const targetNovel = library.novels.at(1);
    if (!targetNovel) {
      throw new Error("library should include a second novel");
    }

    await page.goto(`/?novelId=${encodeURIComponent(targetNovel.novelId)}`);

    await expect(page.getByRole("heading", { name: appTitle })).toBeVisible();
    await expect
      .poll(() => new URL(page.url()).searchParams.get("novelId"), {
        message: "deep-linked novelId should remain selected after the initial library load"
      })
      .toBe(targetNovel.novelId);
    await expect(page.locator(".toc-panel .panel-header h2")).toHaveText(targetNovel.title);
  });
});

test("トップページに複数小説が表示され、PC は話一覧経由で、タッチ端末は本文へ遷移できる", async ({ page, request }, testInfo) => {
  const useTouch = testInfo.project.use.hasTouch === true;
  const library = await loadLibrary(request);
  await gotoLibrary(page);

  const libraryCards = page.locator(".library-card");
  await expect(libraryCards).toHaveCount(Math.min(library.novels.length, libraryPageSize));

  const sites: string[] = [];
  for (let index = 0; index < Math.min(library.novels.length, libraryPageSize); index += 1) {
    const cardInfo = await getLibraryCardInfo(libraryCards.nth(index));
    sites.push(cardInfo.siteName);
    expect(cardInfo.text).toMatch(/話数:\s*\d+/);
    const reading = libraryCards.nth(index).locator(".library-card-chip.reading");
    if (library.novels[index].lastReadEpisodeIndex === null) {
      await expect(reading).toHaveText("未読");
    } else {
      await expect(reading).toHaveText(/^既読: .+/);
    }
    expect(cardInfo.text).toMatch(/栞:\s*\d+/);
    expect(cardInfo.text).toMatch(/更新:/);
  }
  expect(sites).toEqual(expect.arrayContaining(["カクヨム", "小説家になろう"]));

  if (!useTouch) {
    const kakuyomu = await openNovelByTitle(page, request, kakuyomuTitle);
    expect(kakuyomu.totalEpisodes).toBeGreaterThan(0);
  }

  const openedNovel = await openNovelByTitle(page, request, illustratedNarouTitle);

  if (useTouch) {
    await expect(page.getByRole("button", { name: "一覧へ戻る" })).toBeVisible();
    await expect(page.locator(".reader-page-indicator")).toContainText("/");
    await expect
      .poll(() => new URL(page.url()).searchParams.get("episode"), {
        message: "touch projects should navigate directly to the reader"
      })
      .not.toBeNull();
    return;
  }

  const firstEpisodeIndex = await findFirstReadableEpisodeIndex(request, openedNovel.novelId);
  const firstEpisode = page.locator(`.toc-item[data-episode-index="${firstEpisodeIndex}"]`).first();

  await firstEpisode.click();

  await expect(page.getByRole("button", { name: "一覧へ戻る" })).toBeVisible();
  await expect(page.locator(".reader-page-indicator")).toContainText("/");
  await expect.poll(() => new URL(page.url()).searchParams.get("episode")).toBe(firstEpisodeIndex);
});
