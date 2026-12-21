import { book } from "./epub.fixture";
import { expect, test } from "@playwright/test";
import { gotoLibrary, loadLibrary, openNovelByTitle, setupLibrarySmokeSuite } from "./library-smoke.helpers";

setupLibrarySmokeSuite(test);

test("EPUB を二巻取り込み巻をまたいで読める", async ({ page, request }, info) => {
  test.skip(info.project.name !== "pc-xga", "共有ライブラリへの登録は PC で代表する");
  const series = `合成連作${Date.now()}`;
  try {
    await gotoLibrary(page);
    await page.getByRole("button", { name: "作品を追加" }).click();
    await page.getByRole("button", { name: "EPUB を取り込む" }).click();
    const dialog = page.getByRole("dialog", { name: "EPUB の取り込み" });
    await dialog.locator('input[type="file"]').setInputFiles([book(`${series}原題`, 1), book(`${series}原題`, 1), book(`${series}原題`, 2)]);
    await expect(dialog.getByLabel("シリーズ名")).toHaveValue(`${series}原題`);
    await dialog.getByLabel("シリーズ名").fill(series);
    await dialog.getByText("この巻を保存").click();
    await expect(dialog.getByRole("alert")).toContainText("取り込み済み");
    await dialog.getByText("次のファイルへ").click();
    await expect(dialog.getByLabel("巻の題名")).toHaveValue("合成第2巻");
    await expect(dialog.getByLabel("取り込み先").locator("option:checked")).toHaveText(series);
    await dialog.getByText("この巻を保存").click();
    await expect(page.locator(".library-card").filter({ hasText: series })).toBeVisible();
    const { toc } = await openNovelByTitle(page, request, series);
    expect(toc.episodes.map((e) => e.title)).toEqual(["第1章", "第2章"]);
    await page.locator(".toc-item").first().click();
    await expect(page.locator(".reader-shell")).toContainText(/巻番号は[1１]です/);
    await page.getByRole("button", { name: "次の話へ進む" }).click();
    await expect(page.locator(".reader-shell")).toContainText(/巻番号は[2２]です/);
  } finally {
    const novel = (await loadLibrary(request)).novels.find((item) => item.title === series);
    if (novel) {
      const response = await request.post("/api/fetcher/works/remove", {
        headers: { "x-narou-viewer-api-contract-version": "1" },
        data: { novelIds: [novel.novelId], withFiles: true }
      });
      expect(response.ok()).toBeTruthy();
    }
  }
});
