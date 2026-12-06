import { expect, test } from "@playwright/test";
import {
  clickReaderActionButton,
  findNovelIdByTitle,
  readPageIndicator,
  readerControlsNarouTitle,
  setupLibrarySmokeSuite
} from "./library-smoke.helpers";

setupLibrarySmokeSuite(test);
test.use({ serviceWorkers: "block" });

test("AI挿絵の容姿を確認して保存し、作品メモから削除する", async ({ page, request }) => {
  const assetId = `${"a".repeat(64)}.png`;
  const memoId = "memo_fixture_illustration";
  const title = "第2話のAI挿絵";
  let saved = false;
  let imageRequests = 0;
  let planRequests = 0;
  await page.route("**/episodes/2/illustration/plan", (route) => {
    planRequests++;
    return route.fulfill({
      json: { scene: "門で待つ旅人", prompt: "静かな門", characters: [{ name: "旅人", appearance: "青い外套", evidence: "青い外套を着た。", evidenceEpisodeNumber: 1, profileAppearance: "黒髪" }] }
    });
  });
  await page.route("**/episodes/2/illustration", async (route) => {
    if (route.request().method() === "POST") {
      imageRequests++;
      expect(route.request().postDataJSON()).toMatchObject({
        stylePreset: "watercolor",
        characters: [{ name: "旅人", appearance: "紺の外套" }]
      });
      saved = true;
    }
    await route.fulfill({ json: saved ? { assetId } : {} });
  });
  await page.route(`**/memo-assets/${assetId}`, (route) => route.fulfill({
    contentType: "image/png",
    body: Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+a2T8AAAAASUVORK5CYII=", "base64")
  }));
  await page.route("**/memos", (route) => route.fulfill({ json: {
    memos: saved ? [{
      id: memoId, title, body: `![AI挿絵](memo-asset:${assetId})`, updatedAt: "2025-01-01T00:00:00Z",
      version: 1, source: { kind: "episode_illustration", episodeIndex: 2 }
    }] : [],
    memoCount: saved ? 1 : 0,
    assetCount: saved ? 1 : 0
  } }));
  await page.route(`**/memos/${memoId}`, (route) => {
    expect(route.request().method()).toBe("DELETE");
    saved = false;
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
  await expect(dialog).toBeVisible();
  expect(planRequests).toBe(0);
  await dialog.getByRole("button", { name: "挿絵案を作る" }).click();
  await expect(dialog.getByText("本文の描写（第1話・参考）「青い外套を着た。」")).toBeVisible();
  await expect(dialog.getByText("人物一覧の容姿（参考）「黒髪」")).toBeVisible();
  await expect(dialog.getByRole("combobox", { name: "画風", exact: true })).toHaveValue("light_novel");
  await dialog.getByRole("combobox", { name: "画風", exact: true }).selectOption("watercolor");
  expect(planRequests).toBe(1);
  expect(imageRequests).toBe(0);
  await dialog.getByLabel("旅人の容姿（AIの案・編集可）").fill("紺の外套");
  await dialog.getByRole("button", { name: "画像を生成して保存" }).click();
  await expect(dialog.getByRole("img", { name: "この話のAI挿絵" })).toBeVisible();
  await dialog.getByRole("button", { name: "AI挿絵を閉じる" }).click();
  const inlineImage = page.locator(".reader-title + .reader-episode-illustration img");
  await expect(inlineImage).toHaveAttribute("src", new RegExp(assetId));
  await clickReaderActionButton(page, "AI挿絵");
  await expect(dialog.getByRole("img", { name: "この話のAI挿絵" })).toBeVisible();
  await expect(dialog.getByRole("button", { name: "挿絵案を作る" })).toHaveCount(0);
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await clickReaderActionButton(page, "作品メモ");
  const memo = page.getByRole("dialog", { name: "作品メモ" });
  await memo.getByRole("button", { name: title, exact: true }).click();
  await expect(memo.getByRole("img", { name: "AI挿絵" })).toBeVisible();
  page.once("dialog", (confirmation) => confirmation.accept());
  await memo.getByRole("button", { name: "削除", exact: true }).click();
  await expect(inlineImage).toHaveCount(0);
  expect(planRequests).toBe(1);
  expect(imageRequests).toBe(1);
});
