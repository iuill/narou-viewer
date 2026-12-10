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

test("暗色テーマで地図パネルを表示し、ネタバレ境界とプロンプトの保存を確認する", async ({ page, request }) => {
  await page.route("**/api/reader/preferences", (route) => route.fulfill({
    json: { readingMode: "vertical", fontFamily: "mincho", theme: "midnight" }
  }));
  const initial = {
    sessionId: "map_fixture", boundaryEpisodeIndex: "1", boundaryEpisodeNumber: 1,
    status: "spec_running", stylePreset: "parchment", prompts: []
  };
  const ready = {
    ...initial, status: "prompt_ready",
    spec: {
      worldName: "合成地図", places: [{ name: "合成の港", region: "", evidenceEpisodes: [1] }],
      regions: [], relations: [], uncertain: []
    },
    prompts: [{ version: 1, text: "合成の港を描く" }]
  };
  let releasePreview = () => {};
  let previewAvailable = false;
  const previewGate = new Promise<void>((resolve) => { releasePreview = resolve; });
  await page.route("**/world-maps/preview?*", async (route) => {
    const query = new URL(route.request().url()).searchParams;
    expect(query.has("includeImageCost")).toBe(false);
    expect(query.get("currentEpisodeIndex")).toBe("2");
    expect(query.has("spoilerBoundaryEpisodeIndex")).toBe(false);
    await previewGate;
    if (!previewAvailable) {
      await route.fulfill({ status: 502, contentType: "text/html", body: "<html>502 Bad Gateway</html>" });
      return;
    }
    await route.fulfill({ json: {
      boundaryEpisodeIndex: "1", boundaryEpisodeNumber: 1, termsReady: false, termsProcessedThrough: 0, toolLimit: 20
    } });
  });
  await page.route("**/world-maps/sessions", async (route) => {
    if (route.request().method() === "GET") {
      await route.fulfill({ json: { sessions: [{
        ...ready, sessionId: "map_future", boundaryEpisodeIndex: "2", boundaryEpisodeNumber: 2,
        prompts: [{ version: 1, text: "合成の森を描く" }]
      }] } });
    } else {
      expect(route.request().postDataJSON()).toMatchObject({
        currentEpisodeIndex: "2", spoilerBoundaryEpisodeIndex: "1", mode: "prompt_only", searchOnly: true
      });
      await route.fulfill({ status: 202, json: initial });
    }
  });
  await page.route("**/world-maps/sessions/map_fixture", (route) => route.fulfill({ json: ready }));
  await page.route("**/world-maps/sessions/map_fixture/prompt", async (route) => {
    expect(route.request().postDataJSON()).toEqual({ prompt: "合成の港を水彩で描く", expectedVersion: 1 });
    await route.fulfill({ json: {
      ...ready, prompts: [...ready.prompts, { version: 2, text: "合成の港を水彩で描く" }]
    } });
  });

  await gotoLibrary(page);
  await openNovelByTitle(page, request, readerControlsNarouTitle);
  await openEpisodeByIndex(page, "2");
  await clickReaderActionButton(page, "作品ガイド");
  const panel = page.getByRole("dialog", { name: "作品ガイド", exact: true });
  await panel.getByRole("button", { name: "地図", exact: true }).click();
  try {
    await expect(panel.getByText("ネタバレ境界を確認中…")).toBeVisible();
    await expect(panel.getByText("参照できる話を確認できません。")).toHaveCount(0);
  } finally {
    releasePreview();
  }
  await expect(panel.getByText(/地図のサーバーに接続できませんでした（502）/)).toBeVisible();
  await expect(panel.getByText(/<html>/)).toHaveCount(0);
  previewAvailable = true;
  await panel.getByRole("button", { name: "再読み込み" }).click();
  await expect(panel.getByText("第1話までを参照します。")).toBeVisible();
  const boundaryLabel = panel.locator("label").filter({ hasText: "現在話を含む" });
  const alignment = await boundaryLabel.evaluate((label) => {
    const checkbox = label.querySelector("input")?.getBoundingClientRect();
    const text = label.querySelector("span")?.getBoundingClientRect();
    return Boolean(checkbox && text && checkbox.right <= text.left && checkbox.top < text.bottom && text.top < checkbox.bottom);
  });
  expect(alignment).toBe(true);
  const reader = page.locator(".reader-shell");
  await expect(page.locator("html")).toHaveAttribute("data-theme", "midnight");
  const readerSurface = await reader.evaluate((element) => getComputedStyle(element).getPropertyValue("--reader-surface"));
  await expect(panel.locator(".reader-panel-card").first()).toHaveCSS("--reader-surface", readerSurface);

  const contrast = await panel.evaluate((dialog) => {
    const canvas = document.createElement("canvas");
    canvas.width = 1;
    canvas.height = 1;
    const context = canvas.getContext("2d");
    if (!context) throw new Error("Canvas 2D context is unavailable");
    const dialogStyle = getComputedStyle(dialog);

    const paint = (color: string) => {
      context.fillStyle = color;
      context.fillRect(0, 0, 1, 1);
    };

    const luminance = () => {
      const [red, green, blue] = Array.from(context.getImageData(0, 0, 1, 1).data, (value) => {
        const channel = value / 255;
        return channel <= 0.04045 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4;
      });
      return 0.2126 * red + 0.7152 * green + 0.0722 * blue;
    };

    function lightTextContrast(selector: string) {
      const element = dialog.querySelector(selector);
      if (!element) throw new Error(`Missing element for contrast check: ${selector}`);
      const style = getComputedStyle(element);
      paint(dialogStyle.backgroundColor);
      // The dialog gradient paints the same panel surface color at both stops.
      paint(dialogStyle.getPropertyValue("--reader-panel-surface"));
      paint(style.backgroundColor);
      const background = luminance();
      paint(style.color);
      return (luminance() + 0.05) / (background + 0.05);
    }

    return {
      card: lightTextContrast(".reader-panel-card"),
      closeButton: lightTextContrast(".reader-overlay-panel-close")
    };
  });
  expect(contrast.card, "地図パネルの明るい文字と暗い背景").toBeGreaterThanOrEqual(4.5);
  expect(contrast.closeButton, "閉じるボタンの明るいアイコンと暗い背景").toBeGreaterThanOrEqual(4.5);
  const history = panel.getByLabel("生成履歴");
  await expect(history.getByRole("option", { name: /境界より先・第2話まで/ })).toBeAttached();
  page.once("dialog", async (dialog) => {
    expect(dialog.message()).toContain("現在のネタバレ境界より先");
    await dialog.dismiss();
  });
  await history.selectOption("map_future");
  await expect(panel.getByLabel("プロンプト（版 1）")).toHaveCount(0);
  await panel.getByRole("button", { name: "用語タブを開く" }).click();
  await expect(panel.getByRole("button", { name: "用語", exact: true })).toHaveAttribute("aria-pressed", "true");
  await panel.getByRole("button", { name: "地図", exact: true }).click();
  await panel.getByRole("button", { name: "作品ガイドを閉じる", exact: true }).click();
  await clickReaderActionButton(page, "作品ガイド");
  await expect(panel.getByRole("button", { name: "地図", exact: true })).toHaveAttribute("aria-pressed", "true");

  const start = panel.getByRole("button", { name: "地理情報とプロンプトを生成" });
  await expect(start).toBeDisabled();
  await panel.getByRole("checkbox", { name: "本文検索だけで続ける" }).check();
  await start.click();
  await expect(panel.getByText("合成の港（根拠: 第1話）")).toBeVisible();
  const body = panel.locator(".reader-overlay-panel-body");
  await expect.poll(() => body.evaluate((element) => element.scrollWidth - element.clientWidth)).toBeLessThanOrEqual(1);
  await panel.getByLabel("プロンプト（版 1）").fill("合成の港を水彩で描く");
  for (const leave of [
    () => panel.getByRole("button", { name: "人物", exact: true }).click(),
    () => panel.getByRole("button", { name: "読書メニュー" }).click(),
    () => page.keyboard.press("Escape")
  ]) {
    page.once("dialog", async (dialog) => {
      expect(dialog.message()).toContain("保存していないプロンプトの変更を破棄");
      await dialog.dismiss();
    });
    await leave();
    await expect(panel.getByLabel("プロンプト（版 1）")).toHaveValue("合成の港を水彩で描く");
  }
  await panel.getByRole("button", { name: "新しい版として保存" }).click();
  await expect(panel.getByLabel("プロンプト（版 2）")).toHaveValue("合成の港を水彩で描く");
  await panel.getByLabel("プロンプト（版 2）").fill("保存しない変更");
  page.once("dialog", (dialog) => dialog.accept());
  await panel.getByRole("button", { name: "人物", exact: true }).click();
  await expect(panel.getByRole("button", { name: "人物", exact: true })).toHaveAttribute("aria-pressed", "true");
});

test("生成した画像を拡大し、地名一覧とともに作品メモに採用する", async ({ page, request }) => {
  await page.addInitScript(() => {
    localStorage.setItem("narou-viewer.reader-local-preferences.v1", JSON.stringify({ bottomButtons: ["home", "characters"] }));
  });
  const initial = {
    sessionId: "map_images", boundaryEpisodeIndex: "2", boundaryEpisodeNumber: 2,
    status: "images_running", stylePreset: "parchment", prompts: [{ version: 1, text: "合成の港を描く" }],
    candidates: [{ candidateId: "image_synthetic", status: "pending", promptVersion: 1 }]
  };
  const ready = {
    ...initial, status: "ready", candidates: [{ ...initial.candidates[0], status: "ready" }]
  };
  await page.route("**/world-maps/preview?*", (route) => route.fulfill({ json: {
    boundaryEpisodeIndex: "2", boundaryEpisodeNumber: 2, termsReady: false, termsProcessedThrough: 1,
    toolLimit: 20, imageModel: "fixture/images"
  } }));
  let releasePricing = () => {};
  const pricingGate = new Promise<void>((resolve) => { releasePricing = resolve; });
  await page.route("**/world-maps/image-pricing", async (route) => {
    await pricingGate;
    await route.fulfill({ json: { imageModel: "fixture/images", imageCostMinUsd: 0.02, imageCostMaxUsd: 0.02 } });
  });
  await page.route("**/world-maps/sessions", async (route) => {
    if (route.request().method() === "GET") {
      await route.fulfill({ json: { sessions: [] } });
    } else {
      expect(route.request().postDataJSON()).toMatchObject({ mode: "full", candidateCount: 1, spoilerBoundaryEpisodeIndex: "2", searchOnly: false });
      await route.fulfill({ status: 202, json: initial });
    }
  });
  await page.route("**/world-maps/sessions/map_images", (route) => route.fulfill({ json: ready }));
  await page.route("**/candidates/image_synthetic/image", (route) => route.fulfill({
    contentType: "image/png",
    body: Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/l9sAAAAASUVORK5CYII=", "base64")
  }));
  const adoptedMemo = { id: "memo_map", title: "ワールドマップ（第2話時点）", body: "合成の港", version: 1 };
  let adopted = false;
  await page.route("**/memos", (route) => route.fulfill({
    json: { memos: adopted ? [adoptedMemo] : [], memoCount: adopted ? 1 : 0, assetCount: adopted ? 1 : 0 }
  }));
  await page.route("**/candidates/image_synthetic/adopt", async (route) => {
    expect(route.request().postDataJSON()).toEqual({ includePlaces: true });
    adopted = true;
    await route.fulfill({ json: adoptedMemo });
  });

  await gotoLibrary(page);
  await openNovelByTitle(page, request, readerControlsNarouTitle);
  await openEpisodeByIndex(page, "2");
  await page.locator(".reader-bottom-controls").getByRole("button", { name: "作品ガイド", exact: true }).click();
  const panel = page.getByRole("dialog", { name: "作品ガイド", exact: true });
  await panel.getByRole("button", { name: "地図", exact: true }).click();
  await panel.getByRole("checkbox", { name: "現在話を含む" }).check();
  await expect(panel.getByText("第1話までの抽出済み用語と、第2話までの本文検索で生成できます。")).toBeVisible();
  await panel.getByLabel("画像の枚数").selectOption("1");
  await panel.getByRole("button", { name: "地図画像まで生成" }).click();
  const confirmation = panel.getByRole("region", { name: "送信内容と料金の確認" });
  await expect(confirmation).toBeVisible();
  await expect(panel.getByRole("button", { name: "生成を開始" })).toBeEnabled();
  releasePricing();
  await expect(confirmation.getByText("画像の目安料金 $0.02", { exact: true })).toBeVisible();
  await panel.getByRole("button", { name: "生成を開始" }).click();
  await panel.getByRole("button", { name: "地図候補 1" }).click();
  await expect(page.locator(".reader-image-viewer")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.locator(".reader-image-viewer")).toHaveCount(0);
  await panel.getByRole("button", { name: "メモに追加" }).click();
  await panel.getByRole("checkbox", { name: "地名一覧も追加する" }).check();
  await panel.getByRole("button", { name: "追加する" }).click();
  await expect(panel.getByText("「ワールドマップ（第2話時点）」に追加しました。")).toBeVisible();
  await panel.getByRole("button", { name: "読書メニュー" }).click();
  await clickReaderActionButton(page, "作品メモ");
  const memo = page.getByRole("dialog", { name: "作品メモ", exact: true });
  await expect(memo.getByRole("button", { name: adoptedMemo.title, exact: true })).toBeVisible();
});
