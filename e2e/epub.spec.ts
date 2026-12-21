import { crc32 } from "node:zlib";
import { expect, test } from "@playwright/test";
import { gotoLibrary, loadLibrary, openNovelByTitle, setupLibrarySmokeSuite } from "./library-smoke.helpers";

setupLibrarySmokeSuite(test);

// Tiny uncompressed ZIP for synthetic EPUBs. No external book or binary fixture.
function book(series: string, number: number) {
  const entries = Object.entries({
    mimetype: "application/epub+zip",
    "META-INF/container.xml": '<container><rootfiles><rootfile full-path="book.opf"/></rootfiles></container>',
    "book.opf": `<package version="3.0"><metadata><title>合成第${number}巻</title><meta property="belongs-to-collection">${series}</meta></metadata>
      <manifest><item id="a" href="a.xhtml"/></manifest><spine><itemref idref="a"/></spine></package>`,
    "a.xhtml": `<html><body><h1>第${number}章</h1><p>これは複数巻の読書操作を確認するための合成本文です。巻番号は${number}です。</p></body></html>`
  });
  const records: Buffer[] = [];
  const directory: Buffer[] = [];
  let offset = 0;
  for (const [path, text] of entries) {
    const name = Buffer.from(path);
    const data = Buffer.from(text);
    const header = Buffer.alloc(30);
    header.writeUInt32LE(0x04034b50);
    header.writeUInt16LE(20, 4);
    header.writeUInt32LE(crc32(data), 14);
    header.writeUInt32LE(data.length, 18);
    header.writeUInt32LE(data.length, 22);
    header.writeUInt16LE(name.length, 26);
    records.push(header, name, data);
    const entry = Buffer.alloc(46);
    entry.writeUInt32LE(0x02014b50);
    header.copy(entry, 6, 4);
    entry.writeUInt32LE(offset, 42);
    directory.push(entry, name);
    offset += header.length + name.length + data.length;
  }
  const end = Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50);
  end.writeUInt16LE(entries.length, 8);
  end.writeUInt16LE(entries.length, 10);
  end.writeUInt32LE(Buffer.concat(directory).length, 12);
  end.writeUInt32LE(offset, 16);
  return { name: `volume${number}.epub`, mimeType: "application/epub+zip", buffer: Buffer.concat([...records, ...directory, end]) };
}

test("EPUB を二巻取り込み巻をまたいで読める", async ({ page, request }, info) => {
  test.skip(info.project.name !== "pc-xga", "共有ライブラリへの登録は PC で代表する");
  const series = `合成連作${Date.now()}`;
  try {
    await gotoLibrary(page);
    await page.getByRole("button", { name: "作品を追加" }).click();
    await page.getByRole("button", { name: "EPUB を取り込む" }).click();
    const dialog = page.getByRole("dialog", { name: "EPUB の取り込み" });
    await dialog.locator('input[type="file"]').setInputFiles([book(series, 1), book(series, 2)]);
    await expect(dialog.getByLabel("シリーズ名")).toHaveValue(series);
    await dialog.getByText("この巻を保存").click();
    await expect(dialog.getByLabel("巻の題名")).toHaveValue("合成第2巻");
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
