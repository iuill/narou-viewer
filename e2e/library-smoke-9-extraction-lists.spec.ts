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

test("作品ガイドは開いた一覧だけを取得し、人物と用語の結果を個別に表示する", async ({ page, request }) => {
  let termRequests = 0;
  let characterRequests = 0;
  let releaseCharacters = () => {};
  const charactersGate = new Promise<void>((resolve) => { releaseCharacters = resolve; });
  let releaseTerms = () => {};
  const termsGate = new Promise<void>((resolve) => { releaseTerms = resolve; });
  await page.route("**/extraction-jobs", (route) => route.fulfill({ json: { jobs: [] } }));
  await page.route("**/characters?*", async (route) => {
    characterRequests += 1;
    await charactersGate;
    await route.fulfill({ json: {
      status: "ready", upToEpisodeIndex: "1", processedUpToEpisodeIndex: "1",
      characters: [{
        characterId: "synthetic", canonicalName: "合成の案内人", fullName: null, gender: null,
        firstAppearanceEpisodeIndex: "1", aliases: [], appearance: null, personality: null, summary: null, importance: { category: "main", score: 0.8 }
      }, ...Array.from({ length: 50 }, (_, i) => ({
        characterId: `synthetic-${i}`, canonicalName: `合成の人物${i + 1}`, fullName: null, gender: null,
        firstAppearanceEpisodeIndex: "1", aliases: [], appearance: null, personality: null, summary: null, importance: { category: "main", score: 0.7 }
      }))]
    } });
  });
  await page.route("**/terms?*", async (route) => {
    termRequests += 1;
    await termsGate;
    await route.fulfill({ json: {
      status: "not_generated", upToEpisodeIndex: "1", processedUpToEpisodeIndex: null, terms: []
    } });
  });

  await gotoLibrary(page);
  await openNovelByTitle(page, request, readerControlsNarouTitle);
  await openEpisodeByIndex(page, "2");
  await clickReaderActionButton(page, "作品ガイド");
  const panel = page.getByRole("dialog", { name: "作品ガイド", exact: true });
  await panel.getByRole("button", { name: "人物", exact: true }).click();
  try {
    await expect(panel.getByText("人物一覧を読み込み中…")).toBeVisible();
    await expect(panel.getByText("人物一覧はまだ生成されていません。")).toHaveCount(0);
    expect(termRequests).toBe(0);
  } finally {
    releaseCharacters();
  }
  await expect(panel.getByText("合成の案内人")).toBeVisible();
  await expect(panel.getByLabel("カテゴリ")).toHaveValue("main");
  await expect(panel.locator(".reader-character-card")).toHaveCount(50);
  await panel.getByRole("button", { name: "次の50件" }).click();
  await expect(panel.getByText("合成の人物50", { exact: true })).toBeVisible();
  await expect(panel.locator(".reader-character-card")).toHaveCount(1);

  await panel.getByRole("button", { name: "用語", exact: true }).click();
  try {
    await expect(panel.getByText("用語一覧を読み込み中…")).toBeVisible();
    await expect(panel.getByText("用語一覧はまだ生成されていません。")).toHaveCount(0);
    await expect.poll(() => termRequests).toBeGreaterThan(0);
  } finally {
    releaseTerms();
  }
  await expect(panel.getByText("用語一覧はまだ生成されていません。")).toBeVisible();

  const requestsBeforeReturn = characterRequests;
  await panel.getByRole("button", { name: "人物", exact: true }).click();
  await expect(panel.getByText("合成の案内人")).toBeVisible();
  expect(characterRequests).toBe(requestsBeforeReturn);
});

test("名寄せのAI応答待ちからグループ別の進捗に切り替わる", async ({ page, request }) => {
  let progressStage = "awaitingIdentityResolution";
  await page.route("**/extraction-jobs", (route) => route.fulfill({ json: { jobs: [{
    jobId: "synthetic-identity",
    requestedUpToEpisodeIndex: "1",
    status: "running",
    generationMode: "openrouter",
    generationStrategy: "parallel_identity",
    progress: 88,
    progressStage,
    stageProgress: progressStage === "resolvingIdentityGroups" ? { completed: 24, total: 87 } : undefined,
    createdAt: "2026-01-01T00:00:00Z",
    startedAt: "2026-01-01T00:00:00Z",
    finishedAt: null,
    errorMessage: null
  }] } }));

  await gotoLibrary(page);
  await openNovelByTitle(page, request, readerControlsNarouTitle);
  await openEpisodeByIndex(page, "2");
  await clickReaderActionButton(page, "作品ガイド");
  const panel = page.getByRole("dialog", { name: "作品ガイド", exact: true });
  await panel.getByRole("button", { name: "人物", exact: true }).click();
  await expect(panel.getByText("名寄せのAI応答待ち（一括判定）")).toBeVisible();
  progressStage = "resolvingIdentityGroups";
  await expect(panel.getByText("名寄せ中（グループ別） · 24 / 87 グループ")).toBeVisible();
});
