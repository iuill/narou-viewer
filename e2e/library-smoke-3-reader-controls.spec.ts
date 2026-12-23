import { expect, test } from "@playwright/test";
import {
  activateReaderViewportEdge,
  appTitle,
  clickReaderBackToLibrary,
  clearReaderViewportTextSelection,
  clickReaderActionButton,
  enableReaderStateSave,
  expectReaderFullscreenState,
  findNovelIdByTitle,
  getLongNarouEpisodeIndex,
  goToNextReaderPage,
  gotoLibrary,
  illustratedNarouTitle,
  inspectImageViewerStage,
  inspectReaderImageBlankArea,
  kakuyomuTitle,
  openEpisodeByIndex,
  openNovelByTitle,
  putReadingState,
  readPageIndicator,
  readerControlsNarouTitle,
  readerSearchNarouTitle,
  selectReaderViewportTextThenEndAtEdge,
  setupLibrarySmokeSuite
} from "./library-smoke.helpers";

setupLibrarySmokeSuite(test);

test("読書メニューと端末ごとの下部ボタン設定を使える", async ({ page, request }, testInfo) => {
  testInfo.setTimeout(45_000);
  const novelId = await findNovelIdByTitle(request, readerControlsNarouTitle);
  const useTouch = testInfo.project.use.hasTouch === true;
  const controls = page.locator(".reader-bottom-controls");
  const openMenu = controls.getByRole("button", { name: "読書メニューを開く" });
  const menu = page.getByRole("dialog", { name: "読書メニュー", exact: true });
  const workspaceBackdrop = page.locator(".reader-panel-workspace-backdrop");
  await page.route("**/api/reader/preferences", async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...await response.json(), readingMode: "vertical" } });
  });

  await page.goto(`/?novelId=${novelId}&episode=2`);
  const viewport = page.locator(".reader-page-viewport");
  const prose = viewport.locator(".reader-prose-paged");
  await expect(viewport).toBeVisible();
  await expect(page.locator(".reader-loading-overlay")).toHaveCount(0);
  await expect(openMenu).toBeVisible();
  const fabLabels = async () => controls.locator(":scope > button").evaluateAll((buttons) =>
    buttons.map((button) => button.getAttribute("aria-label"))
  );
  await expect.poll(fabLabels).toEqual(useTouch
    ? ["一覧へ戻る", "次の話へ進む", "前の話へ戻る", "読書メニューを開く", "読書AI"]
    : ["一覧へ戻る", "次の話へ進む", "次のページへ進む", "前のページへ戻る", "前の話へ戻る", "読書メニューを開く", "読書AI"]
  );

  const bounds = await viewport.boundingBox();
  if (!bounds) {
    throw new Error("reader viewport not found");
  }
  const tapAt = (x: number, y: number) => useTouch ? page.touchscreen.tap(x, y) : page.mouse.click(x, y);
  const tapCenter = () => tapAt(bounds.x + bounds.width / 2, bounds.y + bounds.height / 2);
  const tapOutside = () => tapAt(bounds.x + 4, bounds.y + bounds.height / 2);
  const menuBody = menu.locator(".reader-overlay-panel-body");
  const menuOverflow = () => menuBody.evaluate((body) => body.scrollHeight - body.clientHeight);

  await tapCenter();
  await expect(workspaceBackdrop).toBeVisible();
  await expect(prose).toHaveCSS("filter", "blur(3px)");
  await expect(menu).toHaveClass(/reader-center-menu-entering/);
  await expect(menu).toHaveCSS("filter", "none");
  await expect(menu.getByText(readerControlsNarouTitle)).toBeVisible();
  await expect(menu.getByText(/小説家になろう.*作者 テスト作者/)).toBeVisible();
  await expect(menu.getByText("全2話中 2話目", { exact: true })).toBeVisible();
  await expect(menu.getByRole("region", { name: "移動" }).getByRole("button")).toHaveText(["一覧へ戻る", "次の話", "前の話"]);
  const homeLabel = menu.getByText("一覧へ戻る", { exact: true });
  await expect.poll(() => homeLabel.evaluate((label) => {
    const range = document.createRange();
    range.selectNodeContents(label);
    return range.getClientRects().length;
  })).toBe(1);
  const readingGroup = menu.getByRole("region", { name: "読書操作" });
  await expect(readingGroup.getByRole("heading", { name: "読書操作", exact: true })).toBeVisible();
  await expect(readingGroup.getByRole("button")).toHaveText(["目次・検索", "移動履歴", "栞一覧", "作品メモ", "読み上げ"]);
  const aiGroup = menu.getByRole("region", { name: "AIで知る・作る", exact: true });
  await expect(aiGroup.getByRole("heading", { name: "AIで知る・作る", exact: true })).toBeVisible();
  await expect(aiGroup.getByRole("button")).toHaveText(["読書AI", "作品ガイド", "AI挿絵"]);
  await expect(menu.getByText(/1 \/ \d+ ページ/)).toBeVisible();
  await expect.poll(menuOverflow).toBeLessThanOrEqual(1);
  await tapOutside();
  await expect(menu).toHaveCount(0);
  await expect(workspaceBackdrop).toHaveCount(0);
  await expect(prose).toHaveCSS("filter", "none");
  await expect.poll(async () => (await readPageIndicator(page)).current).toBe(1);

  const clickMenuButton = () => useTouch ? openMenu.tap() : openMenu.click();
  await clickMenuButton();
  await expect(menu).toBeVisible();
  await tapOutside();
  await expect(menu).toHaveCount(0);

  await clickMenuButton();
  await expect(menu).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(menu).toHaveCount(0);
  await expect(openMenu).toBeFocused();
  await page.keyboard.press("ArrowLeft");
  await expect.poll(async () => (await readPageIndicator(page)).current).toBe(2);
  await expect(openMenu).toBeFocused();
  await page.keyboard.press("ArrowRight");
  await expect.poll(async () => (await readPageIndicator(page)).current).toBe(1);

  await clickReaderActionButton(page, "読書設定");
  const settings = page.getByRole("dialog", { name: "読書設定", exact: true });
  const bottomButtons = settings.getByRole("region", { name: "下部ボタン" });
  await expect(bottomButtons.getByRole("switch", { name: "情報", exact: true })).toHaveCount(0);
  await expect(bottomButtons.locator(".reader-settings-switch-label").filter({
    hasText: /^(目次・検索|移動履歴|栞|作品メモ|読み上げ|読書AI|作品ガイド|AI挿絵)$/
  })).toHaveText(["目次・検索", "移動履歴", "栞", "作品メモ", "読み上げ", "読書AI", "作品ガイド", "AI挿絵"]);
  await bottomButtons.getByRole("switch", { name: "読書AI" }).click();
  await bottomButtons.getByRole("switch", { name: "目次・検索" }).click();
  await expect(controls.getByRole("button", { name: "目次・検索", exact: true })).toBeVisible();
  await expect(controls.getByRole("button", { name: "読書AI", exact: true })).toHaveCount(0);
  await expect(openMenu).toBeVisible();
  const expectedWithoutAi = useTouch
    ? ["一覧へ戻る", "次の話へ進む", "前の話へ戻る", "読書メニューを開く", "目次・検索"]
    : ["一覧へ戻る", "次の話へ進む", "次のページへ進む", "前のページへ戻る", "前の話へ戻る", "読書メニューを開く", "目次・検索"];
  await expect.poll(fabLabels).toEqual(expectedWithoutAi);
  await page.reload();
  await expect.poll(fabLabels).toEqual(expectedWithoutAi);

  await clickMenuButton();
  await expect(menu.getByRole("button", { name: "読書AI", exact: true })).toBeVisible();
  const anchor = (panel: typeof menu) => panel.evaluate(async (element) => {
    await Promise.all(element.getAnimations().map((animation) => animation.finished));
    const { left, top, width } = element.getBoundingClientRect();
    return { center: left + width / 2, top, width };
  });
  const workspaceAnchor = await anchor(menu);
  const anchorTolerance = 2;
  const expectSameAnchor = async (panel: typeof menu) => {
    const actual = await anchor(panel);
    for (const key of ["center", "top", "width"] as const) {
      expect(Math.abs(actual[key] - workspaceAnchor[key])).toBeLessThanOrEqual(anchorTolerance);
    }
  };
  expect(Math.abs(workspaceAnchor.center - (bounds.x + bounds.width / 2))).toBeLessThanOrEqual(anchorTolerance);
  expect(workspaceAnchor.top).toBeLessThan(bounds.y + bounds.height / 4);
  const backdropBeforeSwitch = await workspaceBackdrop.elementHandle();
  await menu.getByRole("button", { name: "目次・検索", exact: true }).click();
  await expect(menu).toHaveCount(0);
  const toc = page.getByLabel("本文画面の目次");
  await expect(toc).toBeVisible();
  await expect(workspaceBackdrop).toBeVisible();
  await expect(prose).toHaveCSS("filter", "blur(3px)");
  expect(await workspaceBackdrop.evaluate((element, previous) => element === previous, backdropBeforeSwitch)).toBe(true);
  await expectSameAnchor(toc);
  await toc.getByRole("button", { name: "読書メニュー" }).click();
  await expect(menu).toBeVisible();
  await expect(menu).not.toHaveClass(/reader-center-menu-entering/);
  await expect(workspaceBackdrop).toBeVisible();
  await expect(toc).toHaveCount(0);
  await expectSameAnchor(menu);

  await menu.getByRole("button", { name: "栞一覧", exact: true }).click();
  const bookmarks = page.getByLabel("本文画面の栞");
  await expect(bookmarks).toBeVisible();
  await expect(prose).toHaveCSS("filter", "blur(3px)");
  await expectSameAnchor(bookmarks);
  await page.keyboard.press("Escape");
  await expect(bookmarks).toHaveCount(0);
  await expect(menu).toHaveCount(0);

  await controls.getByRole("button", { name: "目次・検索", exact: true }).click();
  await expect(toc).toBeVisible();
  await expect(prose).toHaveCSS("filter", "blur(3px)");
  await expectSameAnchor(toc);

  if (useTouch) {
    await clickReaderActionButton(page, "読書設定");
    for (const label of ["作品ガイド", "作品メモ", "読み上げ", "フルスクリーン"]) {
      await bottomButtons.getByRole("switch", { name: label, exact: true }).click();
    }
    await expect(openMenu).toBeVisible();
    await expect(controls.locator(":scope > button").first()).toHaveAccessibleName("一覧へ戻る");
    await controls.getByRole("button", { name: "その他の操作" }).tap();
    await expect(controls.getByRole("menuitem", { name: /フルスクリーン/ })).toBeVisible();
  }

  const defaultViewport = page.viewportSize();
  if (!defaultViewport) throw new Error("viewport size not found");
  await page.setViewportSize({ ...defaultViewport, height: 330 });
  await clickMenuButton();
  await expect.poll(menuOverflow).toBeGreaterThan(1);
  const illustration = aiGroup.getByRole("button", { name: "AI挿絵", exact: true });
  await illustration.scrollIntoViewIfNeeded();
  await expect(illustration).toBeInViewport();
  await expect(menu.getByRole("button", { name: "読書メニューを閉じる", exact: true })).toBeInViewport();
});

test("縦書きのルビは親文字と同じページでだけ表示される", async ({ page, request }, testInfo) => {
  const novelId = await findNovelIdByTitle(request, readerControlsNarouTitle);
  await page.route("**/api/reader/preferences", async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...await response.json(), readingMode: "vertical" } });
  });
  await page.route("**/api/reader/state?*", async (route) => {
    const response = await route.fetch();
    await route.fulfill({
      response,
      json: { ...await response.json(), lastReadEpisodeIndex: null, position: 0, scroll: null }
    });
  });
  await page.route(`**/api/library/novels/${encodeURIComponent(novelId)}/episodes/2`, async (route) => {
    const response = await route.fetch();
    const blocks = Array.from({ length: 80 }, () => ({
      type: "paragraph",
      section: "body",
      inlines: [{ type: "text", text: "夜空に" }, { type: "ruby", text: "月影", ruby: "つきかげ" }, { type: "text", text: "が浮かぶ。" }]
    }));
    await route.fulfill({
      response,
      json: {
        ...await response.json(),
        plainTextLength: blocks.length * 10,
        readerDocument: { version: 1, blocks }
      }
    });
  });

  await page.goto(`/?novelId=${novelId}&episode=2`);
  await expect.poll(async () => (await readPageIndicator(page)).total).toBeGreaterThan(1);
  await expect.poll(async () => (await readPageIndicator(page)).current).toBe(1);
  await expect(page.locator(".reader-loading-overlay")).toHaveCount(0);

  const ruby = page.locator('.reader-prose-paged [data-reader-pagination-fragment="ruby"]');
  const readVisibility = () => ruby.evaluateAll((elements) =>
    elements.map((element) => {
      const baseVisible = Array.from(element.querySelectorAll('[data-reader-visibility-fragment="ruby"]'))
        .some((base) => getComputedStyle(base).visibility === "visible");
      const annotation = element.querySelector("rt");
      return { baseVisible, annotationVisible: annotation !== null && getComputedStyle(annotation).visibility === "visible" };
    })
  );
  const expectVisibilityToMatch = () => expect.poll(async () => {
    const states = await readVisibility();
    return {
      hasVisibleBase: states.some((state) => state.baseVisible),
      hasHiddenBase: states.some((state) => !state.baseVisible),
      mismatches: states.filter((state) => state.baseVisible !== state.annotationVisible).length
    };
  }).toEqual({ hasVisibleBase: true, hasHiddenBase: true, mismatches: 0 });

  await expectVisibilityToMatch();
  const firstPage = await readVisibility();
  await goToNextReaderPage(page, testInfo.project.use.hasTouch === true);
  await expect.poll(async () => (await readPageIndicator(page)).current).toBe(2);
  await expectVisibilityToMatch();
  const secondPage = await readVisibility();
  expect(secondPage.some((state, index) => state.annotationVisible && !firstPage[index]?.annotationVisible)).toBe(true);
  expect(secondPage.some((state, index) => !state.annotationVisible && firstPage[index]?.annotationVisible)).toBe(true);
});

test("本文をダブルクリックすると読書メニューを開かずに文字を選択できる", async ({ page, request }, testInfo) => {
  test.skip(testInfo.project.use.hasTouch === true, "マウス操作を検証する");
  const novelId = await findNovelIdByTitle(request, readerControlsNarouTitle);
  await page.route("**/api/reader/preferences", async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...await response.json(), readingMode: "horizontal" } });
  });

  await page.goto(`/?novelId=${novelId}&episode=2`);
  const passage = page.locator(".reader-section-body p").filter({ hasText: "合成本文" }).first();
  await expect(passage).toBeInViewport();
  await expect(page.locator(".reader-loading-overlay")).toHaveCount(0);
  const word = "テスト";
  const { x, y } = await passage.evaluate((paragraph, text) => {
    const walker = document.createTreeWalker(paragraph, NodeFilter.SHOW_TEXT);
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      const index = (node.textContent ?? "").indexOf(text);
      if (index < 0) continue;
      const range = document.createRange();
      range.setStart(node, index);
      range.setEnd(node, index + text.length);
      const rect = range.getBoundingClientRect();
      return { x: rect.left + rect.width / 2, y: rect.top + rect.height / 2 };
    }
    throw new Error("selection test word not found");
  }, word);
  const backdrop = page.locator(".reader-panel-workspace-backdrop");
  await page.clock.install();
  await page.mouse.dblclick(x, y);
  await page.clock.runFor(600);
  await expect(page.getByRole("dialog", { name: "選択したテキスト" })).toBeVisible();
  await expect(backdrop).toHaveCount(0);
  expect(await page.evaluate(() => window.getSelection()?.toString())).toBe(word);
});

test("読書メニューはカクヨムの話IDではなく目次順で進捗を表示する", async ({ page, request }) => {
  const novelId = await findNovelIdByTitle(request, kakuyomuTitle);
  const response = await request.get(`/api/library/novels/${encodeURIComponent(novelId)}/toc`);
  expect(response.ok()).toBe(true);
  const toc = await response.json() as { totalEpisodes: number; episodes: { episodeIndex: string; sourceUrl: string | null }[] };
  const episode = toc.episodes[1];
  if (!episode?.sourceUrl) {
    throw new Error("カクヨム fixture に2話目の元URLがありません");
  }
  const { episodeIndex, sourceUrl } = episode;
  expect(episodeIndex).toMatch(/^0+2$/);

  await page.goto(`/?${new URLSearchParams({ novelId, episode: episodeIndex })}`);
  await clickReaderActionButton(page, "読書メニューを開く");
  const menu = page.getByRole("dialog", { name: "読書メニュー", exact: true });
  await expect(menu.getByText(/カクヨム.*作者 テスト作者/)).toBeVisible();
  await expect(menu.getByText(`全${toc.totalEpisodes}話中 2話目`, { exact: true })).toBeVisible();
  await expect(menu.getByText(episodeIndex, { exact: true })).toHaveCount(0);
  await expect(menu.getByRole("link", { name: sourceUrl, exact: true })).toHaveAttribute("href", sourceUrl);
  await expect(menu.getByRole("button", { name: "作品情報", exact: true })).toHaveCount(0);
});

test("本文の目次は一覧の下部からページを切り替えられる", async ({ page, request }) => {
  const novelId = await findNovelIdByTitle(request, readerControlsNarouTitle);
  const tocPath = `/api/library/novels/${encodeURIComponent(novelId)}/toc`;
  const response = await request.get(tocPath);
  expect(response.ok()).toBe(true);
  const toc = await response.json() as { episodes: Record<string, unknown>[] };
  const firstEpisode = toc.episodes[0];
  expect(firstEpisode).toBeDefined();
  const episodes = Array.from({ length: 51 }, (_, index) => ({
    ...firstEpisode, episodeIndex: String(index + 1), title: `目次確認用の第${index + 1}話`
  }));
  await page.route(`**${tocPath}`, (route) => route.fulfill({ json: { ...toc, totalEpisodes: episodes.length, episodes } }));

  await page.goto(`/?${new URLSearchParams({ novelId, episode: "1" })}`);
  await clickReaderActionButton(page, "目次・検索");
  const panel = page.getByLabel("本文画面の目次");
  const top = panel.getByRole("navigation", { name: "本文画面の話一覧ページ切り替え", exact: true });
  const bottom = panel.getByRole("navigation", { name: "本文画面の話一覧ページ切り替え（下部）", exact: true });
  await expect(top).toContainText("1-50 / 51 件");
  await expect(bottom).toContainText("1-50 / 51 件");
  await expect(bottom.getByRole("button", { name: "前へ" })).toBeDisabled();
  await bottom.scrollIntoViewIfNeeded();
  expect(await bottom.evaluate((pager) => {
    const lastItem = pager.previousElementSibling?.lastElementChild;
    return lastItem && lastItem.getBoundingClientRect().bottom <= pager.getBoundingClientRect().top;
  })).toBe(true);

  await bottom.getByRole("button", { name: "次へ" }).click();
  await expect(top).toContainText("51-51 / 51 件");
  await expect(top).toBeFocused();
  await expect(bottom).toContainText("51-51 / 51 件");
  await expect(bottom.getByRole("button", { name: "次へ" })).toBeDisabled();
  await expect(panel.locator('[data-episode-index="51"]')).toBeInViewport();

  await bottom.getByRole("button", { name: "前へ" }).click();
  await expect(top).toContainText("1-50 / 51 件");
  await expect(panel.locator('[data-episode-index="1"]')).toBeInViewport();
});

test("本文の選択から用語の説明を確認し、読書AIの下書きに追記できる", async ({ page, request }) => {
  const novelId = await findNovelIdByTitle(request, readerControlsNarouTitle);
  const selectedText = "合成前書きです。";
  const description = "本文選択テスト用の合成用語です。";
  await page.route("**/api/ai-generation/settings", async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...await response.json(), effectiveGenerationMode: "openrouter" } });
  });
  await page.route(`**/api/library/novels/${novelId}/selection-lookup`, (route) => {
    expect(route.request().method()).toBe("POST");
    expect(route.request().postDataJSON()).toEqual({ text: selectedText, upToEpisodeIndex: "1" });
    return route.fulfill({
      json: {
        characters: [],
        terms: [{ term: selectedText, reading: null, category: "other", description }]
      }
    });
  });
  const aiRequests: string[] = [];
  await page.route("**/reader-assistant/chat/stream", (route) => {
    aiRequests.push(route.request().method());
    return route.abort();
  });

  await page.goto(`/?novelId=${novelId}&episode=2`);
  await expect.poll(async () => (await readPageIndicator(page)).total).toBeGreaterThan(1);
  await expect(page.locator(".reader-loading-overlay")).toHaveCount(0);
  const passage = page.locator(".reader-prose p").filter({ hasText: selectedText }).first();
  const selectionPanel = page.getByRole("dialog", { name: "選択したテキスト" });
  async function openSelection() {
    await passage.evaluate((element) => {
      const range = document.createRange();
      range.selectNodeContents(element);
      const selection = window.getSelection();
      selection?.removeAllRanges();
      selection?.addRange(range);
    });
    await expect(selectionPanel.getByText(description)).toBeVisible();
    await expect(selectionPanel).not.toHaveClass(/reader-panel-docked/);
    await expect(selectionPanel.getByRole("button", { name: "読書メニュー" })).toHaveCount(0);
    await expect(page.locator(".reader-panel-workspace-backdrop")).toHaveCount(0);
    expect(await page.evaluate(() => window.getSelection()?.toString())).toBe(selectedText);
    await selectionPanel.getByRole("button", { name: "読書AIに聞く" }).click();
  }

  await openSelection();
  const assistant = page.getByRole("dialog", { name: "読書AI", exact: true });
  const draft = assistant.getByRole("textbox", { name: "読書AIへの質問" });
  await expect(draft).toHaveValue(`${selectedText}ってなに？`);
  await draft.fill("作品内での意味を教えて。");
  await assistant.getByRole("button", { name: "読書AIを閉じる" }).click();

  await openSelection();
  await expect(draft).toHaveValue(`作品内での意味を教えて。\n${selectedText}ってなに？`);
  await assistant.getByRole("checkbox", { name: "現在話を含む" }).check();
  await assistant.getByRole("button", { name: "読書AIを閉じる" }).click();
  await clickReaderActionButton(page, "作品ガイド");
  const guide = page.getByRole("dialog", { name: "作品ガイド", exact: true });
  await expect(guide.getByRole("checkbox", { name: "現在話を含む" })).toBeChecked();
  await expect(guide.getByText("第2話までを参照します。")).toBeVisible();
  expect(aiRequests).toHaveLength(0);
});

test("作品内検索のプレビューは既読位置を変えず、明示操作で本文を開く", async ({ page, request }, testInfo) => {
  await enableReaderStateSave(page);
  await gotoLibrary(page);
  await openNovelByTitle(page, request, readerSearchNarouTitle);
  if (testInfo.project.use.hasTouch !== true) {
    await openEpisodeByIndex(page, "1");
  }
  const episodeTwoStateWrites: string[] = [];
  page.on("request", (stateRequest) => {
    if (stateRequest.method() !== "PUT" || !stateRequest.url().endsWith("/api/reader/state")) {
      return;
    }
    if (stateRequest.postDataJSON().lastReadEpisodeIndex === "2") {
      episodeTwoStateWrites.push(stateRequest.url());
    }
  });

  await clickReaderActionButton(page, "目次・検索");
  const panel = page.getByLabel("本文画面の目次");
  await panel.getByRole("searchbox", { name: "作品内検索" }).fill("case-h-40");
  await panel.getByRole("button", { name: "検索", exact: true }).click();
  await expect(panel.getByText("1件の検索結果")).toBeVisible();
  const stateWriteCountBeforePreview = episodeTwoStateWrites.length;
  await panel.getByRole("button", { name: /第二話.*case-h-40/s }).click();
  await expect(panel.getByText("プレビュー", { exact: true })).toBeVisible();
  await expect(panel.getByText("プレビューでは最終既読位置を変更しません。")).toBeVisible();
  await page.waitForTimeout(500);
  expect(episodeTwoStateWrites).toHaveLength(stateWriteCountBeforePreview);

  const savedEpisode = page.waitForRequest(
    (request) => {
      if (request.method() !== "PUT" || !request.url().endsWith("/api/reader/state")) {
        return false;
      }
      const payload = request.postDataJSON() as { lastReadEpisodeIndex?: string; position?: number };
      return payload.lastReadEpisodeIndex === "2" && typeof payload.position === "number" && payload.position > 0;
    }
  );
  await panel.getByRole("button", { name: "この位置から読む" }).click();
  await savedEpisode;
  await expect.poll(() => new URL(page.url()).searchParams.get("episode")).toBe("2");
  await expect
    .poll(() => Number.parseInt(new URL(page.url()).searchParams.get("pos") ?? "", 10))
    .toBeGreaterThan(0);
  await expect(page.getByLabel("本文画面の目次")).toHaveCount(0);
});

test("本文ページでページ移動と各アイコンの機能が動作する", async ({ page, request }, testInfo) => {
  testInfo.setTimeout(60_000);
  const useTouch = testInfo.project.use.hasTouch === true;

  await gotoLibrary(page);

  const novelId = await findNovelIdByTitle(request, readerControlsNarouTitle);
  await putReadingState(request, novelId, null);

  await openNovelByTitle(page, request, readerControlsNarouTitle);
  const longestEpisodeIndex = await getLongNarouEpisodeIndex(request, novelId);

  await openEpisodeByIndex(page, longestEpisodeIndex);

  await clickReaderActionButton(page, "読書設定");
  const readerSettingsPanel = page.locator(".reader-settings-panel");
  await expect(readerSettingsPanel).toBeVisible();
  await expect(page.getByRole("slider", { name: /^文字サイズ:/ })).toHaveValue("20");
  await expect(page.getByRole("slider", { name: /^文字間隔:/ })).toHaveValue("0.08");
  const resetReaderSettingsButton = readerSettingsPanel.getByRole("button", { name: "読書設定を初期化" });
  await resetReaderSettingsButton.scrollIntoViewIfNeeded();
  await expect(resetReaderSettingsButton).toBeVisible();

  await page.getByRole("combobox", { name: "フォント" }).selectOption("gothic");
  await expect(page.getByRole("combobox", { name: "フォント" })).toHaveValue("gothic");
  await page.getByRole("combobox", { name: "テーマ" }).selectOption("forest");
  await expect(page.getByRole("combobox", { name: "テーマ" })).toHaveValue("forest");
  await resetReaderSettingsButton.click();
  await expect(page.locator(".reader-notice")).toContainText("読書設定を初期化しました");
  await expect(page.getByRole("combobox", { name: "フォント" })).toHaveValue("mincho");
  await expect(page.getByRole("combobox", { name: "テーマ" })).toHaveValue("classic");

  await clickReaderActionButton(page, "目次・検索");
  await expect(readerSettingsPanel).toHaveCount(0);
  const readerTocPanel = page.getByLabel("本文画面の目次");
  const readerTocEpisodes = readerTocPanel.locator('[data-reader-panel-item="toc-episode"]');
  await expect(readerTocPanel).toBeVisible();
  await expect
    .poll(async () => readerTocEpisodes.count(), {
      message: "reader toc should list at least one episode"
    })
    .toBeGreaterThan(0);
  await expect(
    readerTocPanel.locator(`[data-reader-panel-item="toc-episode"][data-episode-index="${longestEpisodeIndex}"]`)
  ).toHaveCount(1);
  await readerTocPanel.getByRole("button", { name: "目次を閉じる" }).click();
  await expect(page.locator(".reader-toc-panel")).toHaveCount(0);

  await expect
    .poll(async () => (await readPageIndicator(page)).total, {
      message: "reader should have multiple pages for the longest episode"
    })
    .toBeGreaterThan(1);

  await goToNextReaderPage(page, useTouch);
  await expect.poll(async () => (await readPageIndicator(page)).current).toBe(2);

  if (useTouch) {
    await selectReaderViewportTextThenEndAtEdge(page, "right");
    await expect.poll(async () => (await readPageIndicator(page)).current).toBe(2);
    await clearReaderViewportTextSelection(page);
  }

  await activateReaderViewportEdge(page, "right", useTouch);
  await expect.poll(async () => (await readPageIndicator(page)).current).toBe(1);

  if (!useTouch) {
    await clickReaderActionButton(page, "フルスクリーン表示");
    await expectReaderFullscreenState(page, true);

    await clickReaderActionButton(page, "フルスクリーン解除");
    await expectReaderFullscreenState(page, false);
  }

  await clickReaderBackToLibrary(page);
  await expect(page.getByRole("heading", { name: appTitle })).toBeVisible();
  if (useTouch) {
    const selectedCard = page.locator(`.library-card.selected[data-novel-id="${novelId}"], .library-card.selected`).first();
    await expect(selectedCard).toBeVisible();
    await selectedCard.getByRole("button").first().click();
    await expect(page.getByRole("button", { name: "一覧へ戻る" })).toBeVisible();
    return;
  }
  await expect(page.locator(".toc-item").first()).toBeVisible();
});

test("PCでは画像下の空白をクリックしても何も起きない", async ({ page, request }, testInfo) => {
  test.skip(testInfo.project.use.hasTouch === true, "PC 向けの回帰テスト");

  await gotoLibrary(page);
  await openNovelByTitle(page, request, illustratedNarouTitle);
  await openEpisodeByIndex(page, "1");

  const initialUrl = page.url();
  const imageArea = await inspectReaderImageBlankArea(page);
  let popupCount = 0;
  const onPopup = () => {
    popupCount += 1;
  };

  page.on("popup", onPopup);
  try {
    if (imageArea.hasClickableBlankArea) {
      await page.mouse.click(imageArea.clickX, imageArea.clickY);
      await page.waitForTimeout(300);
      await expect(page.locator(".reader-image-viewer")).toHaveCount(0);
      await expect.poll(() => page.url()).toBe(initialUrl);
      expect(popupCount).toBe(0);
    } else {
      expect(imageArea.anchorExists).toBe(false);
    }
  } finally {
    page.off("popup", onPopup);
  }
});

test("PCでは拡大画像をドラッグして見切れた部分を表示できる", async ({ page, request }, testInfo) => {
  test.skip(testInfo.project.use.hasTouch === true, "PC 向けの回帰テスト");

  await gotoLibrary(page);
  await openNovelByTitle(page, request, illustratedNarouTitle);
  await openEpisodeByIndex(page, "1");

  const inlineImage = page.locator(".reader-prose-paged img").first();
  await expect(inlineImage).toBeVisible();
  await inlineImage.click();
  await expect(page.locator(".reader-image-viewer")).toBeVisible();
  await expect(page.getByRole("dialog", { name: "読書メニュー", exact: true })).toHaveCount(0);

  await page.locator(".reader-image-viewer-zoom-control input").evaluate((input) => {
    const element = input as HTMLInputElement;
    element.value = "300";
    element.dispatchEvent(new Event("input", { bubbles: true }));
    element.dispatchEvent(new Event("change", { bubbles: true }));
  });

  const initialStage = await inspectImageViewerStage(page);
  expect(
    initialStage.scrollWidth > initialStage.clientWidth || initialStage.scrollHeight > initialStage.clientHeight
  ).toBeTruthy();

  const dragOffsetX = initialStage.scrollWidth > initialStage.clientWidth ? 160 : 0;
  const dragOffsetY = initialStage.scrollHeight > initialStage.clientHeight ? 160 : 0;

  await page.mouse.move(initialStage.centerX, initialStage.centerY);
  await page.mouse.down();
  await page.mouse.move(initialStage.centerX - dragOffsetX, initialStage.centerY - dragOffsetY, { steps: 12 });
  await page.mouse.up();

  await expect
    .poll(async () => {
      const stage = await inspectImageViewerStage(page);
      return {
        scrollLeft: stage.scrollLeft,
        scrollTop: stage.scrollTop
      };
    })
    .not.toEqual({
      scrollLeft: initialStage.scrollLeft,
      scrollTop: initialStage.scrollTop
    });
});
