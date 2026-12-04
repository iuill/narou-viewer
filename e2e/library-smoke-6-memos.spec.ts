import { expect, test } from "@playwright/test";
import {
  clickReaderActionButton,
  gotoLibrary,
  openEpisodeByIndex,
  openNovelByTitle,
  readerControlsNarouTitle,
  setupLibrarySmokeSuite
} from "./library-smoke.helpers";

setupLibrarySmokeSuite(test);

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
