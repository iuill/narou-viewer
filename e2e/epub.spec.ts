import { book } from "./epub.fixture";
import { expect, test } from "@playwright/test";
import { clickLibraryCardPrimaryAction, clickReaderActionButton, gotoLibrary, loadLibrary, openManagementPanel, setupLibrarySmokeSuite } from "./library-smoke.helpers";

setupLibrarySmokeSuite(test);

test("EPUB を二巻取り込み巻をまたいで読める", async ({ page, request }, info) => {
  test.skip(info.project.name !== "pc-xga", "共有ライブラリへの登録は PC で代表する");
  const series = `合成連作${Date.now()}`;
  await page.route("**/api/ai-generation/settings", async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...await response.json(), effectiveGenerationMode: "openrouter" } });
  });
  await page.route("**/reader-assistant/chat/stream", (route) => route.fulfill({
    contentType: "application/x-ndjson",
    body: JSON.stringify({ type: "result", response: {
      answer: "合成の回答です。", maxEpisodeIndex: route.request().postDataJSON().spoilerBoundaryEpisodeIndex,
      toolResults: [], toolRequests: [], runId: null
    } }) + "\n"
  }));
  try {
    await gotoLibrary(page);
    await openManagementPanel(page, "ダウンロード");
    await page.getByRole("button", { name: "EPUB を取り込む" }).click();
    const dialog = page.getByRole("dialog", { name: "EPUB の取り込み" });
    await dialog.locator('input[type="file"]').setInputFiles([book(`${series}原題`, 1), book(`${series}原題`, 1), book(`${series}原題`, 1), book(`${series}原題`, 2), book(`${series}別作品`, 3)]);
    await expect(dialog.getByLabel("取り込み時の注意")).toContainText("外字指定のない画像");
    await expect(dialog.getByLabel("取り込み時の注意")).toContainText("「audio」の内容は省略します（1件・最初は a.xhtml）");
    await expect(dialog.getByLabel("シリーズ名")).toHaveValue(`${series}原題`);
    await dialog.getByLabel("シリーズ名").fill(series);
    await dialog.getByLabel("巻番号・表示名").fill("前編");
    await dialog.getByText("この巻を保存").click();
    await expect(dialog.getByRole("heading", { name: "取り込み済みの EPUB です" })).toBeVisible();
    await expect(dialog.getByLabel("取り込み先")).toHaveCount(0);
    await expect(dialog.getByRole("button", { name: "差し替えを確認" })).toBeVisible();
    await expect(dialog.getByLabel("巻番号・表示名")).toHaveValue("前編");
    await dialog.getByText("差し替えを確認").click();
    await expect(dialog.getByRole("alert")).toContainText("再抽出");
    // Simulate a previous parser assigning different chapter numbers on the next preview.
    await page.route("**/api/library/epub-imports", async (route) => {
      const response = await route.fetch();
      await route.fulfill({ response, json: { ...await response.json(), chapterMappingChanged: true } });
    }, { times: 1 });
    await dialog.getByText("差し替えを確定").click();
    await expect(dialog.getByRole("alert")).toContainText("栞・読書位置・メモが別の章を指す場合があります");
    await expect(dialog.getByLabel("巻番号・表示名")).toHaveValue("前編");
    await dialog.getByText("次のファイルへ").click();
    await expect(dialog.getByLabel("巻の題名")).toHaveValue("合成第2巻");
    await expect(dialog.getByLabel("取り込み先").locator("option:checked")).toHaveText(series);
    await dialog.getByText("この巻を保存").click();
    await expect(dialog.getByLabel("シリーズ名")).toHaveValue(`${series}別作品`);
    await expect(dialog.getByLabel("取り込み先")).toHaveValue("");
    await dialog.getByRole("button", { name: "閉じる" }).click();
    await page.getByRole("button", { name: "管理パネルを閉じる" }).click();
    await expect(page.locator(".library-card").filter({ hasText: series })).toBeVisible();
    await gotoLibrary(page);
    await openManagementPanel(page, "ダウンロード");
    await page.getByRole("button", { name: "EPUB を取り込む" }).click();
    await dialog.locator('input[type="file"]').setInputFiles(book(series, 3));
    await expect(dialog.getByRole("heading", { name: "同名のシリーズがあります" })).toBeFocused();
    await expect(dialog.getByText("この巻を保存")).toHaveCount(0);
    await dialog.getByRole("button", { name: "既存のシリーズに取り込む" }).click();
    await expect(dialog.getByLabel("取り込み先").locator("option:checked")).toHaveText(series);
    await dialog.getByRole("button", { name: "閉じる" }).click();
    await page.getByRole("button", { name: "管理パネルを閉じる" }).click();
    await clickLibraryCardPrimaryAction(page.locator(".library-card").filter({ hasText: series }));
    const toc = page.getByRole("tabpanel", { name: /^目次/ });
    const firstVolume = toc.getByRole("button", { name: /合成第1巻/ });
    const secondVolume = toc.getByRole("button", { name: /合成第2巻/ });
    const chapters = toc.locator(".toc-item");
    await expect(firstVolume).toHaveAttribute("aria-expanded", "true");
    await expect(secondVolume).toHaveAttribute("aria-expanded", "false");
    await expect(chapters).toHaveText([/第1章/]);
    await secondVolume.click();
    await expect(secondVolume).toHaveAttribute("aria-expanded", "true");
    await expect(chapters).toHaveText([/第1章/, /第2章/]);
    await firstVolume.click();
    await expect(firstVolume).toHaveAttribute("aria-expanded", "false");
    await expect(chapters).toHaveText([/第2章/]);
    await page.getByRole("tab", { name: "作品情報" }).click();
    await page.getByRole("button", { name: "作品管理" }).click();
    await page.getByRole("button", { name: "巻を管理" }).click();
    const editor = page.getByRole("dialog", { name: "巻を管理" });
    const first = editor.getByRole("button", { name: /volume1.epub/ });
    const second = editor.getByRole("button", { name: /volume2.epub/ });
    await editor.locator(".epub-grip").nth(1).dragTo(first);
    await expect(second).toHaveText(/^1\./);
    await editor.getByRole("button", { name: "合成第1巻を上へ" }).click();
    await expect(first).toHaveText(/^1\./);
    await first.click();
    const longTitle = "合成の上巻 風の谷を越える長い旅の記録（SyntheticLongVolumeTitleForTesting）";
    await editor.getByLabel("巻の題名").fill(longTitle);
    await editor.getByRole("button", { name: "変更を保存", exact: true }).click();
    await expect(editor).not.toBeVisible();
    await page.getByRole("tab", { name: /^目次/ }).click();
    await expect(page.getByRole("button", { name: /合成の上巻/ })).toHaveAttribute("aria-expanded", "true");
    await expect(chapters).toHaveText([/第1章/]);
    await chapters.click();
    await expect(page.locator(".reader-shell")).toContainText(/巻番号は[1１]です/);
    const paragraphs = page.locator(".reader-section-body > p");
    expect(await paragraphs.first().textContent()).toMatch(/^　これは/);
    expect(await paragraphs.nth(1).textContent()).toBe("　");
    await expect(page.locator(".reader-em-sesame")).toHaveText("星印");
    await expect(page.locator(".reader-bold")).toHaveText("の");
    await expect(page.locator(".reader-underline")).toHaveText("説明");
    await expect(page.locator(".reader-gaiji")).toHaveJSProperty("naturalWidth", 1);
    await expect(page.locator(".reader-scene-break")).toBeVisible();
    await expect(page.locator('img[alt="地図"]')).not.toHaveClass(/reader-gaiji/);
    await expect(page.locator(".reader-html-fragment p").filter({ hasText: "地図の説明" })).toBeVisible();
    await expect(page.locator("ruby > rt")).toHaveText("そら");
    await page.getByRole("button", { name: "注", exact: true }).click();
    const note = page.getByRole("dialog", { name: "脚注" });
    await expect(note).toContainText("合成の脚注文です。");
    await note.getByRole("button", { name: "閉じる" }).click();
    await expect(note).not.toBeVisible();
    await page.getByRole("button", { name: "図注", exact: true }).click();
    await expect(note).toContainText("地図の補足です。");
    await note.getByRole("button", { name: "閉じる" }).click();
    await page.getByRole("button", { name: "次の話へ進む" }).click();
    await expect(page.locator(".reader-shell")).toContainText(/巻番号は[2２]です/);
    await page.route("**/characters?*", (route) => {
      const index = new URL(route.request().url()).searchParams.get("upToEpisodeIndex");
      return route.fulfill({ json: {
        status: "ready", upToEpisodeIndex: index, processedUpToEpisodeIndex: index,
        page: { totalCount: 1, filteredCount: 1, offset: 0, limit: 50 },
        characters: [{
          characterId: "synthetic", canonicalName: "合成の案内人", fullName: null, gender: null,
          firstAppearanceEpisodeIndex: index, aliases: [], appearance: null, personality: null, summary: null,
          importance: { category: "main", score: 0.8 }
        }]
      } });
    });
    await clickReaderActionButton(page, "作品ガイド");
    const guide = page.getByRole("dialog", { name: "作品ガイド", exact: true });
    const scope = guide.getByRole("combobox", { name: "参照範囲" });
    await expect(scope.locator("option:checked")).toHaveText("前話まで（前の巻を含む）");
    await expect(guide.getByLabel("生成対象話数（通算）")).toHaveValue("1");
    await expect(guide.locator(".reader-extraction-list-summary")).toContainText(longTitle);
    const body = guide.locator(".reader-story-guide-body");
    await expect.poll(() => body.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0);
    await scope.selectOption("volume");
    await expect(guide).toContainText(`シリーズの先頭から前編 ・ ${longTitle} - 第1章までを参照します。`);
    await guide.getByRole("tab", { name: "地図", exact: true }).click();
    await expect(scope).toHaveValue("volume");
    const fits = await scope.evaluate((select) => {
      const style = getComputedStyle(select);
      const available = select.clientHeight - parseFloat(style.paddingTop) - parseFloat(style.paddingBottom);
      const line = style.lineHeight === "normal" ? parseFloat(style.fontSize) : parseFloat(style.lineHeight);
      return line <= available + 1;
    });
    expect(fits, "参照範囲の文字が選択欄の上下の余白内に収まる").toBe(true);
    await guide.getByRole("button", { name: "作品ガイドを閉じる", exact: true }).click();
    await clickReaderActionButton(page, "読書AI");
    const assistant = page.getByRole("dialog", { name: "読書AI", exact: true });
    await assistant.getByLabel("読書AIへの質問").fill("合成の質問です。");
    await assistant.locator(".reader-ai-submit-button").click();
    await expect(assistant.getByText("合成の回答です。")).toBeVisible();
    await expect(assistant.locator(".reader-ai-message-meta")).toHaveCount(2);
    await expect(assistant.locator(".reader-ai-message-meta").first()).toContainText(longTitle);
    const chat = assistant.locator(".reader-overlay-panel-body");
    await expect.poll(() => chat.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0);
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
