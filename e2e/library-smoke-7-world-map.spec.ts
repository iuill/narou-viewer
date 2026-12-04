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

test("作品メモでネタバレ境界を確認し、地図用プロンプトの編集を保存する", async ({ page, request }) => {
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
  await page.route("**/world-maps/preview?*", async (route) => {
    const query = new URL(route.request().url()).searchParams;
    expect(query.get("currentEpisodeIndex")).toBe("2");
    expect(query.has("spoilerBoundaryEpisodeIndex")).toBe(false);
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
  await clickReaderActionButton(page, "作品メモ");
  const panel = page.getByRole("dialog", { name: "作品メモ", exact: true });
  await panel.getByRole("button", { name: "ワールドマップ" }).click();
  await expect(panel.getByText("ネタバレ境界は第1話までです。")).toBeVisible();
  const history = panel.getByLabel("生成履歴");
  await expect(history.getByRole("option", { name: /境界より先・第2話まで/ })).toBeAttached();
  page.once("dialog", async (dialog) => {
    expect(dialog.message()).toContain("現在のネタバレ境界より先");
    await dialog.dismiss();
  });
  await history.selectOption("map_future");
  await expect(panel.getByLabel("プロンプト（版 1）")).toHaveCount(0);
  const start = panel.getByRole("button", { name: "地理情報とプロンプトを生成" });
  await expect(start).toBeDisabled();
  await panel.getByRole("checkbox", { name: "本文検索だけで続ける" }).check();
  await start.click();
  await expect(panel.getByText("合成の港（根拠: 第1話）")).toBeVisible();
  const body = panel.locator(".reader-overlay-panel-body");
  await expect.poll(() => body.evaluate((element) => element.scrollWidth - element.clientWidth)).toBeLessThanOrEqual(1);
  await panel.getByLabel("プロンプト（版 1）").fill("合成の港を水彩で描く");
  await panel.getByRole("button", { name: "新しい版として保存" }).click();
  await expect(panel.getByLabel("プロンプト（版 2）")).toHaveValue("合成の港を水彩で描く");
});
