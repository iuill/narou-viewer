import { expect, test } from "@playwright/test";
import {
  clickReaderActionButton,
  findNovelIdByTitle,
  goToNextReaderPage,
  readPageIndicator,
  readerControlsNarouTitle,
  setupLibrarySmokeSuite
} from "./library-smoke.helpers";

setupLibrarySmokeSuite(test);
test.use({ serviceWorkers: "block" });

test("異なる場面のAI挿絵を追加し、本文と作品メモから1枚ずつ削除できる", async ({ page, request }, testInfo) => {
  let position: { afterBlock: number; beforeBreak?: number; contentEtag: string };
  const scenes = [
    { assetId: `${"a".repeat(64)}.png`, memoId: "memo_fixture_first", scene: "門で待つ旅人" },
    { assetId: `${"b".repeat(64)}.png`, memoId: "memo_fixture_second", scene: "夜の橋" }
  ];
  let saved: Array<typeof scenes[number] & { position: typeof position }> = [];
  let imageRequests = 0;
  let planRequests = 0;
  let sourceEtag = "";
  await page.route("**/episodes/2", async (route) => {
    const response = await route.fetch();
    const cached = await response.json();
    sourceEtag = cached.sourceContentEtag;
    // A single paragraph spanning pages with explicit line breaks, as in some EPUBs.
    const blocks = cached.readerDocument.blocks;
    const body = blocks.filter((block: { type: string; section: string }) => block.type === "paragraph" && block.section === "body");
    const inlines = body.flatMap((block: { inlines: unknown[] }) => [...block.inlines, { type: "lineBreak" }, { type: "lineBreak" }]);
    cached.readerDocument.blocks = [...blocks.slice(0, blocks.indexOf(body[0])), { ...body[0], inlines }];
    await route.fulfill({ response, json: cached });
  });
  await page.route("**/episodes/2/illustration/paragraph/plan", (route) => {
    position = route.request().postDataJSON();
    expect(sourceEtag).toBeTruthy();
    expect(position.contentEtag).toBe(sourceEtag);
    expect(position.afterBlock).toBe(0);
    expect(position.beforeBreak).toBeGreaterThan(0);
    const index = planRequests++;
    return route.fulfill({
      json: {
        position, scene: scenes[index].scene, prompt: index === 0 ? "静かな門" : "橋の遠景",
        characters: index === 0 ? [{ name: "旅人", appearance: "青い外套", evidence: "青い外套を着た。", evidenceEpisodeNumber: 1, profileAppearance: "黒髪" }] : []
      }
    });
  });
  await page.route("**/episodes/2/illustration", async (route) => {
    if (route.request().method() === "POST") {
      const index = imageRequests++;
      const scene = { ...scenes[index], position };
      expect(route.request().postDataJSON()).toMatchObject({
        position, scene: scene.scene, stylePreset: index === 0 ? "watercolor" : "light_novel",
        characters: index === 0 ? [{ name: "旅人", appearance: "紺の外套" }] : []
      });
      saved = [...saved, scene];
      await route.fulfill({ json: scene });
    } else {
      await route.fulfill({ json: { illustrations: saved, assetId: saved[0]?.assetId } });
    }
  });
  await page.route("**/memo-assets/*.png", (route) => route.fulfill({
    contentType: "image/png",
    body: Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+a2T8AAAAASUVORK5CYII=", "base64")
  }));
  await page.route("**/memos", (route) => route.fulfill({ json: {
    memos: saved.map(({ memoId, scene, assetId, position }) => ({
      id: memoId, title: `第2話のAI挿絵 — ${scene}`, body: `![AI挿絵](memo-asset:${assetId})`, updatedAt: "2025-01-01T00:00:00Z",
      version: 1, source: { kind: "episode_illustration", episodeIndex: "2", position }
    })),
    memoCount: saved.length,
    assetCount: saved.length
  } }));
  await page.route("**/memos/memo_fixture_*", (route) => {
    expect(route.request().method()).toBe("DELETE");
    const deleted = new URL(route.request().url()).pathname.split("/").at(-1);
    saved = saved.filter((item) => item.memoId !== deleted);
    return route.fulfill({ status: 204 });
  });

  const novelId = await findNovelIdByTitle(request, readerControlsNarouTitle);
  await page.goto(`/?${new URLSearchParams({ novelId, episode: "2" })}`);
  await expect(page.locator(".reader-title")).toBeVisible();
  await expect(page.locator(".reader-loading-overlay")).toBeHidden();
  const { current, total } = await readPageIndicator(page);
  expect(current).toBeLessThan(total);
  await clickReaderActionButton(page, "AI挿絵");
  const dialog = page.getByRole("dialog", { name: "AI挿絵" });
  await expect.poll(() => dialog.evaluate((element) => getComputedStyle(element, "::backdrop").backgroundColor)).toBe("rgba(0, 0, 0, 0)");
  const preview = dialog.getByRole("img", { name: "この話のAI挿絵" });
  const generate = dialog.getByRole("button", { name: "画像を生成して保存" });
  await expect(dialog).toBeVisible();
  await dialog.getByText("AI挿絵", { exact: true }).click();
  await expect(dialog).toBeVisible();
  const outsideY = await page.evaluate(() => window.innerHeight / 2);
  if (testInfo.project.use.hasTouch) {
    await page.touchscreen.tap(4, outsideY);
  } else {
    await page.mouse.click(4, outsideY);
  }
  await expect(dialog).toBeHidden();
  await expect(page.getByRole("dialog", { name: "読書メニュー", exact: true })).toBeHidden();
  expect((await readPageIndicator(page)).current).toBe(current);
  await goToNextReaderPage(page, testInfo.project.use.hasTouch === true);
  await expect.poll(async () => (await readPageIndicator(page)).current).toBe(current + 1);
  // A small image at the start of page two can reflow onto page one on desktop.
  await goToNextReaderPage(page, testInfo.project.use.hasTouch === true);
  await expect.poll(async () => (await readPageIndicator(page)).current).toBe(current + 2);
  await clickReaderActionButton(page, "AI挿絵");
  expect(planRequests).toBe(0);
  await dialog.getByRole("button", { name: "挿絵案を作る" }).click();
  await expect(dialog.getByText("本文の描写（第1話・参考）「青い外套を着た。」")).toBeVisible();
  await expect(dialog.getByText("人物一覧の容姿（参考）「黒髪」")).toBeVisible();
  const style = dialog.getByRole("combobox", { name: "画風", exact: true });
  await expect(style).toHaveValue("light_novel");
  await style.selectOption("watercolor");
  expect(planRequests).toBe(1);
  expect(imageRequests).toBe(0);
  await dialog.getByLabel("旅人の容姿（AIの案・編集可）").fill("紺の外套");
  await generate.click();
  await expect(preview).toHaveAttribute("src", new RegExp(scenes[0].assetId));

  await dialog.getByRole("button", { name: "別の場面を描く" }).click();
  await expect(dialog.getByText(scenes[1].scene, { exact: true })).toBeVisible();
  await expect(style).toHaveValue("watercolor");
  await style.selectOption("light_novel");
  await generate.click();
  await expect(preview).toHaveAttribute("src", new RegExp(scenes[1].assetId));
  await dialog.getByRole("button", { name: scenes[0].scene, exact: true }).click();
  await expect(preview).toHaveAttribute("src", new RegExp(scenes[0].assetId));
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();

  const inlineImages = page.locator(".reader-episode-illustration img");
  await expect(inlineImages).toHaveCount(2);
  await expect(page.locator(`[data-reader-break-offset="${saved[0].position.beforeBreak}"]`)).toHaveCount(1);
  await expect(page.locator(`[data-reader-block-index="${saved[0].position.afterBlock}"] + .reader-episode-illustration img`)).toHaveAttribute("src", new RegExp(scenes[0].assetId));
  await expect(inlineImages.nth(0)).toHaveAttribute("src", new RegExp(scenes[0].assetId));
  await expect(inlineImages.nth(1)).toHaveAttribute("src", new RegExp(scenes[1].assetId));
  // A revision keeps both images and their individual memo jump targets.
  saved = saved.map((item) => ({ ...item, position: { ...item.position, contentEtag: "older-edition" } }));
  // Return to the start first, so a no-op cannot pass the memo jump check.
  await page.goto(`/?${new URLSearchParams({ novelId, episode: "2", pos: "0" })}`);
  await expect(inlineImages).toHaveCount(2);
  await expect(page.locator(".reader-loading-overlay")).toBeHidden();
  await expect.poll(async () => (await readPageIndicator(page)).current).toBe(1);
  await expect(inlineImages.nth(1)).not.toBeInViewport();
  await clickReaderActionButton(page, "作品メモ");
  const memo = page.getByRole("dialog", { name: "作品メモ" });
  await expect.poll(() => memo.evaluate((element) => getComputedStyle(element, "::backdrop").backgroundColor)).toBe("rgba(0, 0, 0, 0)");
  await memo.getByRole("button", { name: `第2話のAI挿絵 — ${scenes[1].scene}`, exact: true }).click();
  const sourceLink = memo.getByRole("link", { name: "元の話を開く" });
  const href = await sourceLink.getAttribute("href");
  expect(href).toContain("illustrationMemoId=memo_fixture_second");
  await sourceLink.click();
  await expect(memo).toBeHidden();
  await expect(inlineImages.nth(1)).toBeVisible();
  await expect(inlineImages.nth(1)).toBeInViewport();
  await expect.poll(async () => (await readPageIndicator(page)).current).toBeGreaterThan(1);
  if (!href) throw new Error("元の話へのリンクがありません");
  await page.goto(href);
  await expect(page.locator(".reader-loading-overlay")).toBeHidden();
  await expect(inlineImages.nth(1)).toBeVisible();
  await expect(inlineImages.nth(1)).toBeInViewport();
  await expect.poll(async () => (await readPageIndicator(page)).current).toBeGreaterThan(1);
  await clickReaderActionButton(page, "作品メモ");
  const remove = async (scene: string) => {
    await memo.getByRole("button", { name: `第2話のAI挿絵 — ${scene}`, exact: true }).click();
    await expect(memo.getByRole("img", { name: "AI挿絵" })).toBeVisible();
    page.once("dialog", (confirmation) => confirmation.accept());
    await memo.getByRole("button", { name: "削除", exact: true }).click();
  };
  await remove(scenes[0].scene);
  await expect(inlineImages).toHaveCount(1);
  await expect(inlineImages.first()).toHaveAttribute("src", new RegExp(scenes[1].assetId));
  await remove(scenes[1].scene);
  await expect(inlineImages).toHaveCount(0);
  expect(planRequests).toBe(2);
  expect(imageRequests).toBe(2);
});

test("前話のあらすじを先に読めて、画像を作っても現在話の本文には追加しない", async ({ page, request }) => {
  const summary = "旅人は港に着き、翌日の船を待った。";
  const saved = { assetId: `${"c".repeat(64)}.png`, memoId: "memo_fixture_recap", scene: "港の旅人", summary };
  let imageRequests = 0;
  await page.route("**/episodes/2/illustration/recap/plan", (route) => {
    expect(route.request().method()).toBe("POST");
    return route.fulfill({ json: { scene: saved.scene, prompt: "霧の港", characters: [], summary, sourceEpisodeIndex: "1" } });
  });
  await page.route("**/episodes/2/illustration/recap", async (route) => {
    if (route.request().method() === "POST") {
      imageRequests++;
      expect(route.request().postDataJSON()).toMatchObject({ stylePreset: "sumi_ink", summary, sourceEpisodeIndex: "1" });
      await route.fulfill({ json: saved });
    } else {
      await route.fulfill({ json: imageRequests ? saved : {} });
    }
  });
  await page.route("**/memo-assets/*.png", (route) => route.fulfill({
    contentType: "image/png",
    body: Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+a2T8AAAAASUVORK5CYII=", "base64")
  }));

  const novelId = await findNovelIdByTitle(request, readerControlsNarouTitle);
  await page.goto(`/?${new URLSearchParams({ novelId, episode: "2" })}`);
  await expect(page.locator(".reader-loading-overlay")).toBeHidden();
  await clickReaderActionButton(page, "AI挿絵");
  const dialog = page.getByRole("dialog", { name: "AI挿絵" });
  await dialog.getByRole("button", { name: "前話を振り返る" }).click();
  await dialog.getByRole("button", { name: "あらすじと挿絵案を作る" }).click();
  await expect(dialog.getByText(summary)).toBeVisible();
  expect(imageRequests).toBe(0);
  await dialog.getByRole("button", { name: "この話の挿絵" }).click();
  await expect(dialog.getByText(summary)).toBeHidden();
  await dialog.getByRole("button", { name: "前話を振り返る" }).click();
  await expect(dialog.getByText(summary)).toBeVisible();
  await dialog.getByRole("combobox", { name: "画風" }).selectOption("sumi_ink");
  await dialog.getByRole("button", { name: "画像を生成して保存" }).click();
  await expect(dialog.getByRole("img", { name: "前話のAI挿絵" })).toHaveAttribute("src", new RegExp(saved.assetId));
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await expect(page.locator(".reader-episode-illustration img")).toHaveCount(0);
  await clickReaderActionButton(page, "AI挿絵");
  await dialog.getByRole("button", { name: "前話を振り返る" }).click();
  await expect(dialog.getByText(summary)).toBeVisible();
  await expect(dialog.getByRole("img", { name: "前話のAI挿絵" })).toBeVisible();
  expect(imageRequests).toBe(1);
});
