import { expect, test } from "@playwright/test";
import { findNovelIdByTitle, readerControlsNarouTitle, setupLibrarySmokeSuite } from "./library-smoke.helpers";

setupLibrarySmokeSuite(test);

test("初期表示のテーマをキャッシュから復元し、サーバー設定をトップと本文で共有する", async ({ page, request }, testInfo) => {
  const novelId = await findNovelIdByTitle(request, readerControlsNarouTitle);
  await page.addInitScript(() => {
    if (!localStorage.getItem("narou-viewer.theme.v1")) {
      localStorage.setItem("narou-viewer.theme.v1", "midnight");
    }
  });
  let releasePreferences!: () => void;
  const preferencesReady = new Promise<void>((resolve) => {
    releasePreferences = resolve;
  });
  await page.route("**/api/reader/preferences", async (route) => {
    await preferencesReady;
    await route.fulfill({ json: { readingMode: "vertical", fontFamily: "mincho", theme: "forest" } });
  });

  const root = page.locator("html");
  const themeColor = page.locator('meta[name="theme-color"]');
  try {
    await page.goto("/");
    await expect(root).toHaveAttribute("data-theme", "midnight");
    await expect(root).toHaveCSS("color-scheme", "dark");
    await expect(page.locator(".library-panel")).toBeVisible();
    const surface = await page.evaluate(() => {
      // Resolve the token as a color, just like the hero background. The production
      // CSS minifier may serialize the token as hex rather than rgba().
      const probe = document.createElement("div");
      probe.hidden = true;
      probe.style.backgroundColor = "var(--reader-panel-surface)";
      document.body.append(probe);
      const color = getComputedStyle(probe).backgroundColor;
      probe.remove();
      return color;
    });
    await expect(page.locator(".hero")).toHaveCSS("background-color", surface);
    await expect(themeColor).toHaveAttribute("content", "#0f1824");
  } finally {
    releasePreferences();
  }

  await expect(root).toHaveAttribute("data-theme", "forest");
  await expect(root).toHaveCSS("color-scheme", "light");
  await expect(themeColor).toHaveAttribute("content", "#edf4ed");
  await expect.poll(() => page.evaluate(() => localStorage.getItem("narou-viewer.theme.v1"))).toBe("forest");

  await page.goto(`/?novelId=${novelId}&episode=2`);
  await expect(root).toHaveAttribute("data-theme", "forest");
  await expect(page.locator(".reader-shell")).toHaveCSS("color", "rgb(29, 42, 34)");
  const fab = page.locator(".reader-bottom-controls").getByRole("button", { name: "読書メニューを開く" });
  const width = testInfo.project.use.viewport?.width ?? 0;
  const fabSize = width > 560 && width <= 1100 ? "52px" : "44px";
  await expect(fab).toHaveCSS("width", fabSize);
  await expect(fab).toHaveCSS("height", fabSize);
});
