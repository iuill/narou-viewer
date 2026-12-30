import { expect, test } from "@playwright/test";
import {
  clickReaderActionButton,
  goToNextReaderPage,
  gotoLibrary,
  illustratedNarouTitle,
  kakuyomuTitle,
  openEpisodeByIndex,
  openNovelByTitle,
  openNovelDetailsByTitle,
  readerControlsNarouTitle,
  setupLibrarySmokeSuite
} from "./library-smoke.helpers";

setupLibrarySmokeSuite(test);

const syntheticMemoImage = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAACAAAAAYCAIAAAAUMWhjAAAAJElEQVR4nGO4/+YbTRHDqAWjFoxaMGrBqAWjFoxaMGrB0LAAAJumQ3mVbMY9AAAAAElFTkSuQmCC", "base64");

test.describe("作品メモの開閉と未保存の変更", () => {
  // Let Playwright intercept the autosave request so the draft stays unsaved.
  test.use({ serviceWorkers: "block" });

  test("作品メモタブでは一覧と閲覧を維持し、新規・編集だけをダイアログで開く", async ({ page, request }) => {
    const image = `${"a".repeat(64)}.png`;
    const memo = {
      id: "existing", title: "航海記のメモ", body: `合成メモの本文\n\n![](memo-asset:${image})`,
      version: 1, createdAt: "2026-01-02T00:00:00Z", updatedAt: "2026-01-02T00:00:00Z"
    };
    await page.route("**/api/library/novels/*/memos", (route) => route.request().method() === "GET"
      ? route.fulfill({ json: { memos: [memo], memoCount: 1, assetCount: 1 } })
      : route.fulfill({ status: 500, json: { message: "合成の保存エラー" } }));
    await page.route(`**/memo-assets/${image}`, (route) =>
      route.fulfill({ body: syntheticMemoImage, contentType: "image/png" }));
    await gotoLibrary(page);
    await openNovelDetailsByTitle(page, request, readerControlsNarouTitle);
    await page.getByRole("tab", { name: "作品メモ" }).click();
    const panel = page.getByRole("tabpanel", { name: "作品メモ" });
    const entry = panel.getByRole("button", { name: memo.title });
    const editor = page.getByRole("dialog", { name: "作品メモ", exact: true });
    await expect(entry).toBeVisible();
    await expect(editor).toBeHidden();

    await panel.getByRole("button", { name: "新規メモ" }).click();
    const title = editor.getByLabel("タイトル");
    await title.fill("下書き");
    await expect(editor.getByRole("alert")).toHaveText("合成の保存エラー");
    const [message] = await Promise.all([
      page.waitForEvent("dialog").then(async (confirmation) => {
        await confirmation.dismiss();
        return confirmation.message();
      }),
      page.keyboard.press("Escape")
    ]);
    expect(message).toBe("未保存の変更を破棄しますか？");
    await expect(title).toHaveValue("下書き");
    page.once("dialog", (confirmation) => confirmation.accept());
    await editor.getByRole("button", { name: "作品メモを閉じる" }).click();
    await expect(editor).toBeHidden();
    await expect(entry).toBeVisible();

    await entry.click();
    await expect(panel).toContainText("合成メモの本文");
    await expect(editor).toBeHidden();
    await panel.getByRole("button", { name: "メモ画像を拡大" }).click();
    const viewer = page.getByRole("dialog", { name: "画像拡大表示" });
    await expect(viewer).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(viewer).toBeHidden();
    await panel.getByRole("button", { name: "編集", exact: true }).click();
    await expect(title).toHaveValue(memo.title);
    await page.keyboard.press("Escape");
    await expect(editor).toBeHidden();
    await expect(panel).toContainText("合成メモの本文");
    await panel.getByRole("button", { name: "一覧へ", exact: true }).click();
    await expect(entry).toBeVisible();
  });

  test("作品メモは背景クリックで閉じ、未保存の変更は確認する", async ({ page, request }, testInfo) => {
    await gotoLibrary(page);
    const { novelId } = await openNovelByTitle(page, request, readerControlsNarouTitle);
    await openEpisodeByIndex(page, "2");
    await clickReaderActionButton(page, "作品メモ");

    const memoDialog = page.getByRole("dialog", { name: "作品メモ", exact: true });
    await expect(memoDialog.getByRole("button", { name: "ワールドマップ", exact: true })).toHaveCount(0);
    const newMemo = memoDialog.getByRole("button", { name: "新規メモ" });
    const clickBackdrop = () => testInfo.project.use.hasTouch ? page.touchscreen.tap(1, 1) : page.mouse.click(1, 1);
    await expect(newMemo).toBeEnabled();
    await newMemo.hover();
    await page.mouse.down();
    await page.mouse.move(1, 1);
    await page.mouse.up();
    await expect(memoDialog).toBeVisible();

    await clickBackdrop();
    await expect(memoDialog).toBeHidden();

    await page.route(`**/api/library/novels/${encodeURIComponent(novelId)}/memos`, (route) =>
      route.request().method() === "POST"
        ? route.fulfill({ status: 500, json: { message: "合成の保存エラー" } })
        : route.fallback());
    await clickReaderActionButton(page, "作品メモ");
    await newMemo.click();
    const title = memoDialog.getByLabel("タイトル");
    await title.fill("未保存の作品メモ");
    await expect(memoDialog.getByRole("alert")).toHaveText("合成の保存エラー");

    const [message] = await Promise.all([
      page.waitForEvent("dialog").then(async (confirmation) => {
        await confirmation.dismiss();
        return confirmation.message();
      }),
      memoDialog.getByRole("button", { name: "読書メニュー" }).click()
    ]);
    expect(message).toBe("未保存の変更を破棄しますか？");
    await expect(title).toHaveValue("未保存の作品メモ");

    page.once("dialog", (confirmation) => confirmation.accept());
    await memoDialog.getByRole("button", { name: "読書メニュー" }).click();
    await expect(memoDialog).toBeHidden();
    await expect(page.getByRole("dialog", { name: "読書メニュー", exact: true })).toBeVisible();
  });
});

test("作品メモを自動保存して添付画像を拡大できる（PCでは更新競合も確認）", async ({ page, request }, testInfo) => {
  await gotoLibrary(page);
  const { novelId } = await openNovelByTitle(page, request, readerControlsNarouTitle);
  await openEpisodeByIndex(page, "2");
  await clickReaderActionButton(page, "作品メモ");

  const title = `合成メモ ${testInfo.project.name} ${Date.now()}`;
  const path = `/api/library/novels/${encodeURIComponent(novelId)}/memos`;
  type SavedMemo = { visibleFromEpisodeIndex?: string; id: string; title: string; body: string; version: number };

  async function findMemo(): Promise<SavedMemo | undefined> {
    const response = await request.get(path);
    expect(response.ok()).toBe(true);
    const result: { memos: SavedMemo[] } = await response.json();
    return result.memos.find((memo) => memo.title === title);
  }

  const memoDialog = page.getByRole("dialog", { name: "作品メモ", exact: true });
  try {
    await memoDialog.getByRole("button", { name: "新規メモ" }).click();
    await expect(memoDialog.getByLabel("表示開始")).toHaveValue("2");
    await memoDialog.getByLabel("タイトル").fill(title);
    await memoDialog.getByLabel("本文（Markdown）").fill("## 合成見出し");
    await memoDialog.getByLabel("画像を追加").setInputFiles({
      name: "synthetic.png",
      mimeType: "image/png",
      buffer: Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAQAAAACACAIAAABr1yBdAAABcElEQVR4nO3TMQ0AMAzAsEIatEEZ5MHoEUsGkCdz7oOsWS+ARQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQNoHHB4I6fl2exAAAAAASUVORK5CYII=", "base64")
    });
    await expect(memoDialog.getByRole("status")).toHaveText("保存済み");
    const saved = await findMemo();
    expect(saved?.visibleFromEpisodeIndex).toBe("2");
    expect(saved?.body).toContain("![](memo-asset:");
    if (!saved) throw new Error("自動保存したメモがありません");

    await memoDialog.getByRole("button", { name: "プレビュー" }).click();
    await expect(memoDialog.getByRole("heading", { name: "合成見出し" })).toBeVisible();
    const thumbnail = memoDialog.getByRole("img", { name: "メモ画像を拡大" });
    await expect.poll(() => thumbnail.evaluate((image: HTMLImageElement) => image.naturalWidth)).toBe(256);
    await memoDialog.getByRole("button", { name: "メモ画像を拡大" }).click();
    const zoom = page.getByRole("dialog", { name: "画像拡大表示" });
    await expect(zoom).toBeVisible();
    const zoomedImage = zoom.locator("img");
    const width = await zoomedImage.evaluate((image) => image.getBoundingClientRect().width);
    await zoom.getByRole("button", { name: "拡大", exact: true }).click();
    await expect.poll(() => zoomedImage.evaluate((image) => image.getBoundingClientRect().width)).toBeGreaterThan(width);
    await zoom.getByRole("button", { name: "画像拡大表示を閉じる" }).click();
    await expect(memoDialog).toBeVisible();

    await test.step("別端末との更新競合を解決する", async (step) => {
      step.skip(testInfo.project.use.hasTouch === true, "更新競合は PC で代表する");
      const updated = await request.put(`${path}/${saved.id}`, {
        data: { title, body: `${saved.body}\n別端末の変更`, expectedVersion: saved.version }
      });
      expect(updated.ok()).toBe(true);
      await memoDialog.getByRole("button", { name: "編集", exact: true }).click();
      await memoDialog.getByLabel("本文（Markdown）").fill(`${saved.body}\nこの端末の変更`);
      await expect(memoDialog.getByRole("alert")).toHaveText("別の端末で更新されました。");
      await memoDialog.getByRole("button", { name: "こちらで上書き" }).click();
      await expect(memoDialog.getByRole("status")).toHaveText("保存済み");
      expect((await findMemo())?.body).toContain("この端末の変更");
    });
  } finally {
    const saved = await findMemo();
    if (saved) {
      const removed = await request.delete(`${path}/${saved.id}`, { data: { expectedVersion: saved.version } });
      expect(removed.status()).toBe(204);
    }
  }
});

test("先の話のメモを題名ごと畳み、表示開始を解除すると一覧に残る", async ({ page, request }, testInfo) => {
  await gotoLibrary(page);
  const { novelId } = await openNovelByTitle(page, request, readerControlsNarouTitle);
  const path = `/api/library/novels/${encodeURIComponent(novelId)}/memos`;
  const title = `次話の合成メモ ${testInfo.project.name}`;
  const response = await request.post(path, { data: { title, visibleFromEpisodeIndex: "2" } });
  expect(response.status()).toBe(201);
  const { id } = await response.json();
  try {
    await openEpisodeByIndex(page, "1");
    await clickReaderActionButton(page, "作品メモ");
    const dialog = page.getByRole("dialog", { name: "作品メモ", exact: true });
    const group = dialog.getByRole("button", { name: /この先のメモ/ });
    const entry = dialog.getByRole("button", { name: title, exact: true });
    await expect(group).toHaveAttribute("aria-expanded", "false");
    await expect(entry).toHaveCount(0);
    await group.click();
    await entry.click();
    await dialog.getByRole("button", { name: "編集", exact: true }).click();
    await dialog.getByLabel("表示開始").selectOption("");
    await expect(dialog.getByRole("status")).toHaveText("保存済み");
    await dialog.getByRole("button", { name: "一覧へ", exact: true }).click();
    await expect(entry).toBeVisible();
  } finally {
    const list = await (await request.get(path)).json();
    const saved = list.memos.find((item: { id: string }) => item.id === id);
    if (saved) await request.delete(`${path}/${id}`, { data: { expectedVersion: saved.version } });
  }
});

test("本文の画像を新しい作品メモに取り込み、同じメモに追記できる", async ({ page, request }, testInfo) => {
  await page.addInitScript(() => {
    Object.defineProperty(URL, "canParse", { configurable: true, value: undefined });
  });
  await gotoLibrary(page);
  const { novelId } = await openNovelByTitle(page, request, illustratedNarouTitle);
  await openEpisodeByIndex(page, "1");
  await expect(page.locator(".reader-loading-overlay")).toHaveCount(0);
  const inlineImage = page.locator(".reader-prose-paged img").first();
  if (!(await inlineImage.isVisible())) {
    await goToNextReaderPage(page, testInfo.project.use.hasTouch === true);
  }
  await inlineImage.click();

  const title = `本文画像の取り込み ${testInfo.project.name} ${Date.now()}`;
  const path = `/api/library/novels/${encodeURIComponent(novelId)}/memos`;
  const viewer = page.getByRole("dialog", { name: "画像拡大表示" });
  const editor = page.getByRole("dialog", { name: "作品メモ", exact: true });

  async function findMemo() {
    const response = await request.get(path);
    expect(response.ok()).toBe(true);
    const result: { memos: { id: string; title: string; body: string; version: number; source?: unknown }[] } = await response.json();
    return result.memos.find((memo) => memo.title === title);
  }

  try {
    await viewer.getByRole("button", { name: "メモに貼る" }).click();
    await editor.getByRole("button", { name: "新規メモに貼る" }).click();
    await editor.getByLabel("タイトル").fill(title);
    await expect(editor.getByRole("status")).toHaveText("保存済み");
    const saved = await findMemo();
    expect(saved?.source).toEqual({ kind: "episode_asset", episodeIndex: "1" });
    expect(saved?.body).toMatch(/!\[\]\(memo-asset:[a-f0-9]{64}\.png\)\n\n第1話より/);

    await editor.getByRole("button", { name: "作品メモを閉じる" }).click();
    await viewer.getByRole("button", { name: "メモに貼る" }).click();
    await editor.getByRole("button", { name: `${title}に追記` }).click();
    await expect(editor.getByRole("status")).toHaveText("保存済み");
    expect((await findMemo())?.body.match(/第1話より/g)).toHaveLength(2);
    await editor.getByRole("button", { name: "プレビュー" }).click();
    const images = editor.getByRole("img", { name: "メモ画像を拡大" });
    await expect(images).toHaveCount(2);
    await expect.poll(() => images.first().evaluate((image: HTMLImageElement) => image.naturalWidth)).toBeGreaterThan(0);
  } finally {
    const saved = await findMemo();
    if (saved) {
      const removed = await request.delete(`${path}/${saved.id}`, { data: { expectedVersion: saved.version } });
      expect(removed.status()).toBe(204);
    }
  }
});

test.describe("話の資料候補", () => {
  test.use({ serviceWorkers: "block" });

  test("選んだ資料だけを取得し、取り直さずに新規メモと既存メモへ貼れる", async ({ page, request }, testInfo) => {
    await gotoLibrary(page);
    const { novelId } = await openNovelByTitle(page, request, kakuyomuTitle);
    const index = "0000000000000000002";
    await openEpisodeByIndex(page, index);
    const sourceUrl = `https://example.test/synthetic-reference/${testInfo.project.name}`;
    const base = `/api/library/novels/${encodeURIComponent(novelId)}`;
    await page.route(`**${base}/episodes/${index}/references`, (route) =>
      route.fulfill({ json: [{ id: "123", sourceUrl }] }));
    let imageRequests = 0;
    await page.route(`**${base}/episodes/${index}/references/123`, (route) => {
      imageRequests++;
      return route.fulfill({ body: syntheticMemoImage, contentType: "image/png" });
    });
    const existingTitle = `資料追記先 ${testInfo.project.name}`;
    const created = await request.post(`${base}/memos`, {
      data: { title: existingTitle, body: "もとの合成メモ本文" }
    });
    expect(created.status()).toBe(201);
    const existing = (await created.json()) as { id: string; version: number };

    async function listSavedMemos() {
      const response = await request.get(`${base}/memos`);
      expect(response.ok()).toBe(true);
      const { memos } = (await response.json()) as { memos: { id: string; body: string; version: number }[] };
      return memos;
    }

    const memo = page.getByRole("dialog", { name: "作品メモ", exact: true });
    const candidates = memo.getByRole("region", { name: "この話の資料候補" });
    const viewer = page.getByRole("dialog", { name: "画像拡大表示" });
    try {
      await clickReaderActionButton(page, "作品メモ");
      await expect(candidates.getByRole("link", { name: "出典を開く" })).toHaveAttribute("href", sourceUrl);
      expect(imageRequests).toBe(0);
      const addressBefore = page.url();
      await candidates.getByRole("button", { name: "画像を見る", exact: true }).click();
      await expect(viewer).toBeVisible();
      expect(imageRequests).toBe(1);
      expect((await listSavedMemos()).filter((item) => item.body.includes(sourceUrl))).toHaveLength(0);

      await viewer.getByRole("button", { name: "メモに貼る", exact: true }).click();
      await memo.getByRole("button", { name: "新規メモに貼る" }).click();
      await expect(memo.getByRole("status")).toHaveText("保存済み");
      const saved = (await listSavedMemos()).find((item) => item.body.includes(sourceUrl));
      expect(saved?.body).toContain("memo-asset:");
      expect(saved?.id).not.toBe(existing.id);

      await memo.getByRole("button", { name: "一覧へ", exact: true }).click();
      await candidates.getByRole("button", { name: "画像を見る", exact: true }).click();
      await viewer.getByRole("button", { name: "メモに貼る", exact: true }).click();
      await memo.getByRole("button", { name: `${existingTitle}に追記` }).click();
      await expect(memo.getByRole("status")).toHaveText("保存済み");
      const updated = (await listSavedMemos()).find((item) => item.id === existing.id);
      expect(updated?.body).toContain("もとの合成メモ本文");
      expect(updated?.body).toContain(sourceUrl);
      expect(imageRequests).toBe(1);
      await memo.getByRole("button", { name: "作品メモを閉じる" }).click();
      await expect(memo).toBeHidden();
      expect(page.url()).toBe(addressBefore);
    } finally {
      const cleanup = (await listSavedMemos()).filter((item) => item.id === existing.id || item.body.includes(sourceUrl));
      for (const item of cleanup) {
        const removed = await request.delete(`${base}/memos/${item.id}`, { data: { expectedVersion: item.version } });
        expect(removed.status()).toBe(204);
      }
    }
  });
});
