import { expect, test } from "@playwright/test";
import { gotoLibrary, openLibraryCardDetails, openManagementPanel, setupLibrarySmokeSuite } from "./library-smoke.helpers";

setupLibrarySmokeSuite(test);

test("管理から表紙を一括更新し、未収録の件数を確認できる", async ({ page }) => {
  const sent: string[] = [];
  await page.route("**/api/library/publication-covers", async (route) => {
    if (route.request().method() === "GET") {
      await route.fulfill({ json: { isbns: ["9784040000008", "9784040000022"] } });
    } else {
      sent.push(route.request().postDataJSON().isbn13);
      await route.fulfill({ json: { updated: sent.length === 1 ? 1 : 0 } });
    }
  });
  await gotoLibrary(page);
  await openManagementPanel(page, "ライブラリ管理");
  await page.getByRole("button", { name: "表紙を一括更新" }).click();
  const dialog = page.getByRole("dialog", { name: "表紙を一括更新" });
  await expect(dialog.getByRole("status")).toContainText("2件");
  expect(sent).toEqual([]);
  await dialog.getByRole("button", { name: "更新を開始" }).click();
  await expect(dialog.getByRole("status")).toContainText("更新 1 件・未収録 1 件・失敗 0 件", { timeout: 10000 });
  expect(sent).toEqual(["9784040000008", "9784040000022"]);
  await dialog.getByRole("button", { name: "閉じる" }).click();
  await expect(dialog).not.toBeVisible();
});

test("ISBNなしで表紙を作成し、手動表紙を差し替えて解除できる", async ({ page }) => {
  await gotoLibrary(page);
  const card = page.locator(".library-card").first();
  const useTouch = test.info().project.use.hasTouch === true;
  const info = page.getByRole("tabpanel", { name: "作品情報" });
  const management = info.getByRole("button", { name: "作品管理" });
  const publications = info.getByRole("button", { name: /書籍情報/ });
  await openLibraryCardDetails(card);
  await page.getByRole("tab", { name: "作品情報" }).click();
  await management.click();
  const editTitle = page.getByRole("button", { name: "表示タイトルを編集" });
  await editTitle.click();
  const titleDialog = page.getByRole("dialog", { name: "表示タイトルを編集" });
  const name = titleDialog.getByLabel("ライブラリの表示タイトル");
  await name.focus();
  const labelClearance = await name.evaluate((field) => {
    const label = field.closest("label");
    if (!label?.firstChild) throw new Error("表示タイトルのラベルがありません");
    const text = document.createRange();
    text.selectNodeContents(label.firstChild);
    const style = getComputedStyle(field);
    return field.getBoundingClientRect().top - text.getBoundingClientRect().bottom
      - parseFloat(style.outlineWidth) - parseFloat(style.outlineOffset);
  });
  expect(labelClearance).toBeGreaterThan(0);
  const sourceTitle = await name.inputValue();
  await name.fill("旅人の航海記");
  await titleDialog.getByRole("button", { name: "保存" }).click();
  await expect(page.getByRole("heading", { name: "旅人の航海記", exact: true })).toBeVisible();
  await management.click();
  await publications.click();
  await expect(publications).toHaveAttribute("aria-expanded", "true");
  await page.getByRole("button", { name: "小説版の表紙だけ追加" }).click();
  const dialog = page.getByRole("dialog", { name: /小説版の表紙/ });
  await expect(dialog.getByText("旅人の航海記", { exact: true })).toBeVisible();
  await dialog.getByRole("button", { name: "定型で作成" }).click();
  const preview = dialog.getByAltText("登録する表紙");
  await expect(preview).toBeVisible();
  const background = dialog.getByRole("combobox", { name: "背景画" });
  const layout = dialog.getByRole("combobox", { name: "文字の配置" });
  for (const [field, value] of [[background, "pines"], [background, "town"], [background, "sail"], [background, "cascade"], [background, "sea"], [layout, "left"], [background, "forest"], [layout, "vertical"], [background, "castle"], [background, "library"], [background, "orbit"], [layout, "band"]] as const) {
    const before = await preview.getAttribute("src");
    await field.selectOption(value);
    await expect(preview).not.toHaveAttribute("src", before ?? "");
    await expect(field).toHaveValue(value);
  }
  await expect(background).toHaveValue("orbit");
  await dialog.getByRole("button", { name: "定型を閉じる" }).click();
  const selected = await preview.getAttribute("src");
  await dialog.getByLabel("表紙画像").dispatchEvent("cancel", { bubbles: true, cancelable: false });
  await expect(dialog).toBeVisible();
  await expect(preview).toHaveAttribute("src", selected ?? "");
  const png = await preview.evaluate(async (img: HTMLImageElement) =>
    Array.from(new Uint8Array(await (await fetch(img.src)).arrayBuffer())));
  await dialog.getByRole("button", { name: "表紙を保存" }).click();
  const edit = page.getByRole("button", { name: "手動表紙を編集" });
  await expect(edit).toBeVisible();
  const cover = page.locator(".publication-cover img").first();
  await expect(cover).toHaveAttribute("src", /manual-cover/);
  await expect.poll(() => cover.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(640);
  if (await page.evaluate(() => window.innerWidth <= 720)) {
    const actions = page.locator(".publication-card.has-cover form.publication-form").first().getByRole("button");
    await expect(actions).toHaveText(["更新", "解除", "非表示"]);
    const bounds = await actions.evaluateAll((buttons) => buttons.map((button) => button.getBoundingClientRect().toJSON()));
    expect(new Set(bounds.map(({ top }) => top)).size).toBe(1);
    expect(bounds.every(({ width, height }) => width >= 44 && height >= 44)).toBe(true);
  }
  if (!useTouch) {
    await expect(page.locator(".library-card.selected .library-card-cover img")).toHaveAttribute("src", /manual-cover/);
    await expect(page.locator(".library-card:not(:has(.library-card-cover img))").first()).toBeVisible();
    const leftEdges = await page.locator(".library-card-title-row strong").evaluateAll((titles) =>
      titles.map((title) => title.getBoundingClientRect().left)
    );
    expect(Math.max(...leftEdges) - Math.min(...leftEdges), "表紙の有無にかかわらず作品名の左端を揃える").toBeLessThan(1);
  }
  const enlarged = page.getByRole("dialog", { name: "表紙の拡大表示" });
  await cover.click();
  await expect(enlarged).toBeVisible();
  await expect(enlarged.getByRole("img")).toHaveAttribute("src", await cover.getAttribute("src") ?? "");
  await expect.poll(() => enlarged.getByRole("img").evaluate((img) => img.clientWidth)).toBeGreaterThan(180);
  await enlarged.getByRole("button", { name: "表紙の拡大表示を閉じる" }).click();
  await expect(enlarged).not.toBeVisible();
  await cover.click();
  await page.keyboard.press("Escape");
  await expect(enlarged).not.toBeVisible();
  await cover.click();
  await page.mouse.click(5, 8);
  await expect(enlarged).not.toBeVisible();
  await edit.click();
  const prompts: { prompt: string; useOpening: boolean }[] = [];
  await page.route("**/publications/cover-preview", async (route) => {
    prompts.push(route.request().postDataJSON());
    await route.fulfill({ contentType: "image/png", body: Buffer.from(png) });
  });
  await dialog.getByRole("button", { name: "AIで作成" }).click();
  expect(prompts).toEqual([]);
  await dialog.getByLabel("表紙の背景の説明").fill("星空");
  await dialog.getByRole("button", { name: "説明を送信して背景を生成" }).click();
  await expect(preview).toBeVisible();
  await expect(background).not.toBeVisible();
  for (const value of ["left", "band", "vertical", "split"]) {
    const before = await preview.getAttribute("src");
    await layout.selectOption(value);
    await expect(preview).not.toHaveAttribute("src", before ?? "");
    await expect(layout).toHaveValue(value);
  }
  const adjust = dialog.getByRole("button", { name: "文字を調整" });
  await adjust.click();
  const lettering = page.getByRole("dialog", { name: "表紙の文字を調整" });
  const titleField = lettering.getByLabel("表紙用タイトル", { exact: false });
  const originalTitle = await titleField.inputValue();
  const previewPixels = () => lettering.locator("canvas").evaluate((canvas: HTMLCanvasElement) => canvas.toDataURL().length);
  const original = await previewPixels();
  await titleField.fill("星の航海記\n夜明けの港");
  for (const label of ["タイトルの文字サイズ", "タイトルの上下位置", "作者名の上下位置"]) {
    const before = await previewPixels();
    await lettering.getByRole("slider", { name: label }).press("ArrowLeft");
    await expect.poll(previewPixels).not.toBe(before);
  }
  await lettering.getByRole("button", { name: "初期値に戻す" }).click();
  await expect(titleField).toHaveValue(originalTitle);
  await expect.poll(previewPixels).toBe(original);
  await titleField.fill("星の航海記\n夜明けの港");
  await lettering.getByRole("button", { name: "適用" }).click();
  await expect(dialog.getByText(originalTitle, { exact: true })).toBeVisible();
  await layout.selectOption("vertical");
  await adjust.click();
  await expect(titleField).toHaveValue("星の航海記\n夜明けの港");
  await lettering.getByRole("button", { name: "戻る" }).click();
  expect(prompts).toEqual([{ prompt: "星空", useOpening: false }]);
  await dialog.getByRole("button", { name: "AIで作成" }).click();
  const opening = dialog.getByLabel("冒頭の最大5話から題材を選ぶ");
  await opening.check();
  const preferences = dialog.getByLabel("画風・配色などの追加指定（任意）");
  await expect(preferences).toHaveValue("");
  await expect(dialog.getByRole("button", { name: "本文を送信して背景を生成" })).toBeEnabled();
  await preferences.fill("アニメ風、明るめの配色");
  await opening.uncheck();
  await expect(dialog.getByLabel("表紙の背景の説明")).toHaveValue("星空");
  await opening.check();
  await expect(preferences).toHaveValue("アニメ風、明るめの配色");
  expect(prompts).toHaveLength(1);
  await dialog.getByRole("button", { name: "本文を送信して背景を生成" }).click();
  await expect(dialog.getByRole("button", { name: "AIで作成" })).toBeVisible();
  expect(prompts[1]).toEqual({ prompt: "アニメ風、明るめの配色", useOpening: true });
  await layout.selectOption("left");
  await expect(layout).toHaveValue("left");
  expect(prompts).toHaveLength(2);
  const savedUrl = await cover.getAttribute("src");
  await dialog.click({ position: { x: 8, y: 24 } });
  await expect(dialog).toBeVisible();
  if (await page.evaluate(() => navigator.maxTouchPoints > 0)) await page.touchscreen.tap(5, 8);
  else await page.mouse.click(5, 8);
  await expect(dialog).not.toBeVisible();
  await expect(cover).toHaveAttribute("src", savedUrl ?? "");
  await edit.click();
  await expect(preview).not.toBeVisible();
  await expect(layout).not.toBeVisible();
  await dialog.getByLabel("表紙画像").setInputFiles({ name: "cover.png", mimeType: "image/png", buffer: Buffer.from(png) });
  await expect(preview).toBeVisible();
  await dialog.getByRole("button", { name: "表紙を保存" }).click();
  await expect(dialog).not.toBeVisible();
  await edit.click();
  await dialog.getByRole("button", { name: "手動表紙を削除…" }).click();
  await dialog.getByRole("button", { name: "削除する" }).click();
  await expect(edit).not.toBeVisible();
  await publications.click();
  await expect(publications).toHaveAttribute("aria-expanded", "false");
  await management.click();
  await editTitle.click();
  await expect(name).toHaveValue("旅人の航海記");
  await name.fill("");
  await titleDialog.getByRole("button", { name: "元に戻す" }).click();
  await expect(page.getByRole("heading", { name: sourceTitle, exact: true })).toBeVisible();
});
