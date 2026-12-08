import { expect, test } from "@playwright/test";
import {
  clickReaderActionButton,
  goToNextReaderPage,
  gotoLibrary,
  illustratedNarouTitle,
  openEpisodeByIndex,
  openNovelByTitle,
  readerControlsNarouTitle,
  setupLibrarySmokeSuite
} from "./library-smoke.helpers";

setupLibrarySmokeSuite(test);

test.describe("作品メモの背景操作", () => {
  // Let Playwright intercept the autosave request so the draft stays unsaved.
  test.use({ serviceWorkers: "block" });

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

test("作品メモを自動保存し、添付画像を拡大して、別端末との更新競合を解決できる", async ({ page, request }, testInfo) => {
  await gotoLibrary(page);
  const { novelId } = await openNovelByTitle(page, request, readerControlsNarouTitle);
  await openEpisodeByIndex(page, "2");
  await clickReaderActionButton(page, "作品メモ");

  const title = `合成メモ ${testInfo.project.name} ${Date.now()}`;
  const path = `/api/library/novels/${encodeURIComponent(novelId)}/memos`;
  type SavedMemo = { id: string; title: string; body: string; version: number };

  async function findMemo(): Promise<SavedMemo | undefined> {
    const response = await request.get(path);
    expect(response.ok()).toBe(true);
    const result: { memos: SavedMemo[] } = await response.json();
    return result.memos.find((memo) => memo.title === title);
  }

  const memoDialog = page.getByRole("dialog", { name: "作品メモ", exact: true });
  try {
    await memoDialog.getByRole("button", { name: "新規メモ" }).click();
    await memoDialog.getByLabel("タイトル").fill(title);
    await memoDialog.getByLabel("本文（Markdown）").fill("## 合成見出し");
    await memoDialog.getByLabel("画像を追加").setInputFiles({
      name: "synthetic.png",
      mimeType: "image/png",
      buffer: Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAQAAAACACAIAAABr1yBdAAABcElEQVR4nO3TMQ0AMAzAsEIatEEZ5MHoEUsGkCdz7oOsWS+ARQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQJoBSDMAaQYgzQCkGYA0A5BmANIMQNoHHB4I6fl2exAAAAAASUVORK5CYII=", "base64")
    });
    await expect(memoDialog.getByRole("status")).toHaveText("保存済み");
    const saved = await findMemo();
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
  } finally {
    const saved = await findMemo();
    if (saved) {
      const removed = await request.delete(`${path}/${saved.id}`, { data: { expectedVersion: saved.version } });
      expect(removed.status()).toBe(204);
    }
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

  test("参照画像を読書位置を変えずに拡大し、選んだときだけ作品メモに保存できる", async ({ page, request }, testInfo) => {
    await gotoLibrary(page);
    const { novelId } = await openNovelByTitle(page, request, readerControlsNarouTitle);
    await openEpisodeByIndex(page, "2");
    const sourceUrl = `https://example.test/synthetic-reference/${testInfo.project.name}`;
    const base = `/api/library/novels/${encodeURIComponent(novelId)}`;
    const image = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAACAAAAAYCAIAAAAUMWhjAAAAJElEQVR4nGO4/+YbTRHDqAWjFoxaMGrBqAWjFoxaMGrB0LAAAJumQ3mVbMY9AAAAAElFTkSuQmCC", "base64");
    await page.route(`**${base}/episodes/2/references`, (route) =>
      route.fulfill({ json: [{ id: "123", sourceUrl }] }));
    await page.route(`**${base}/episodes/2/references/123`, (route) =>
      route.fulfill({ body: image, contentType: "image/png" }));

    async function findSavedMemo() {
      const response = await request.get(`${base}/memos`);
      expect(response.ok()).toBe(true);
      const { memos } = (await response.json()) as { memos: { id: string; body: string; version: number }[] };
      return memos.find((memo) => memo.body.includes(sourceUrl));
    }

    await clickReaderActionButton(page, "作品メモ");
    const memo = page.getByRole("dialog", { name: "作品メモ", exact: true });
    const candidates = memo.getByRole("region", { name: "この話の資料候補" });
    try {
      await expect(candidates.getByRole("link", { name: "出典を開く" })).toHaveAttribute("href", sourceUrl);
      const addressBefore = page.url();
      await candidates.getByRole("button", { name: "資料画像を拡大" }).click();
      await expect(page.getByRole("dialog", { name: "画像拡大表示" })).toBeVisible();
      await page.getByRole("button", { name: "画像拡大表示を閉じる" }).click();
      expect(await findSavedMemo()).toBeUndefined();
      await candidates.getByRole("button", { name: "メモに貼る" }).click();
      await expect(memo.getByRole("img", { name: "メモ画像を拡大" })).toBeVisible();
      expect((await findSavedMemo())?.body).toContain("memo-asset:");
      await memo.getByRole("button", { name: "作品メモを閉じる" }).click();
      await expect(memo).toBeHidden();
      expect(page.url()).toBe(addressBefore);
    } finally {
      const saved = await findSavedMemo();
      if (saved) {
        const removed = await request.delete(`${base}/memos/${saved.id}`, { data: { expectedVersion: saved.version } });
        expect(removed.status()).toBe(204);
      }
    }
  });
});
