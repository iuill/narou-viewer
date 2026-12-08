import { expect, test } from "@playwright/test";
import {
  clickReaderActionButton,
  findNovelIdByTitle,
  gotoLibrary,
  kakuyomuTitle,
  openEpisodeByIndex,
  openNovelByTitle,
  readerControlsNarouTitle,
  setupLibrarySmokeSuite
} from "./library-smoke.helpers";

setupLibrarySmokeSuite(test);

test("人物と用語が未生成なら参照範囲を目次順で一度だけ案内する", async ({ page, request }) => {
  const novelId = await findNovelIdByTitle(request, kakuyomuTitle);
  const response = await request.get(`/api/library/novels/${encodeURIComponent(novelId)}/toc`);
  expect(response.ok()).toBe(true);
  const { episodes } = await response.json() as { episodes: { episodeIndex: string }[] };
  const firstEpisode = episodes[0].episodeIndex;
  expect(firstEpisode).not.toBe("1");
  await page.route("**/extraction-jobs", (route) => route.fulfill({ json: { jobs: [] } }));
  for (const kind of ["characters", "terms"]) {
    await page.route(`**/${kind}?*`, (route) => route.fulfill({ json: {
      status: "not_generated", upToEpisodeIndex: firstEpisode, processedUpToEpisodeIndex: null, [kind]: [],
      page: { totalCount: 0, filteredCount: 0, offset: 0, limit: 50 }
    } }));
  }

  const panel = page.getByRole("dialog", { name: "作品ガイド", exact: true });
  await page.goto(`/?${new URLSearchParams({ novelId, episode: firstEpisode })}`);
  await clickReaderActionButton(page, "作品ガイド");
  for (const tab of ["人物", "用語"]) {
    await panel.getByRole("button", { name: tab, exact: true }).click();
    await expect(panel.getByText("第1話では「現在話を含む」を有効にしてください。", { exact: true })).toBeVisible();
    await expect(panel.getByText("「現在話を含む」を有効にすると第1話を生成できます。")).toHaveCount(0);
  }

  await page.goto(`/?${new URLSearchParams({ novelId, episode: episodes[1].episodeIndex })}`);
  await clickReaderActionButton(page, "作品ガイド");
  for (const tab of ["人物", "用語"]) {
    await panel.getByRole("button", { name: tab, exact: true }).click();
    await expect(panel.getByText(`${tab}一覧はまだ生成されていません。`)).toBeVisible();
    await expect(panel.getByText("第1話までを参照します。", { exact: true })).toBeVisible();
    await expect(panel.getByText(/時点までの情報を確認します。|時点の用語です。/)).toHaveCount(0);
    const clearButton = panel.getByRole("button", { name: "生成データをクリア", exact: true });
    await expect(clearButton).toBeDisabled();
    await expect(clearButton).toHaveCSS("cursor", "not-allowed");
  }
});

test("作品ガイドは開いた一覧だけを取得し、人物と用語の結果を個別に表示する", async ({ page, request }) => {
  let termRequests = 0;
  const characterRequests: number[] = [];
  let releaseCharacters = () => {};
  const charactersGate = new Promise<void>((resolve) => { releaseCharacters = resolve; });
  let releaseTerms = () => {};
  const termsGate = new Promise<void>((resolve) => { releaseTerms = resolve; });
  await page.route("**/extraction-jobs", (route) => route.fulfill({ json: { jobs: [] } }));
  await page.route("**/characters?*", async (route) => {
    const query = new URL(route.request().url()).searchParams;
    const requestedPage = Number(query.get("page"));
    expect(query.get("category")).toBe("main");
    characterRequests.push(requestedPage);
    await charactersGate;
    const characters = [{
        characterId: "synthetic", canonicalName: "合成の案内人", fullName: null, gender: null,
        firstAppearanceEpisodeIndex: "1", aliases: [], appearance: null, personality: null, summary: null, importance: { category: "main", score: 0.8 }
      }, ...Array.from({ length: 50 }, (_, i) => ({
        characterId: `synthetic-${i}`, canonicalName: `合成の人物${i + 1}`, fullName: null, gender: null,
        firstAppearanceEpisodeIndex: "1", aliases: [], appearance: null, personality: null, summary: null, importance: { category: "main", score: 0.7 }
      }))];
    const offset = (requestedPage - 1) * 50;
    await route.fulfill({ json: {
      status: "ready", upToEpisodeIndex: "1", processedUpToEpisodeIndex: "1",
      page: { totalCount: characters.length, filteredCount: characters.length, offset, limit: 50 },
      characters: characters.slice(offset, offset + 50)
    } });
  });
  await page.route("**/terms?*", async (route) => {
    termRequests += 1;
    await termsGate;
    await route.fulfill({ json: {
      status: "not_generated", upToEpisodeIndex: "1", processedUpToEpisodeIndex: null, terms: [],
      page: { totalCount: 0, filteredCount: 0, offset: 0, limit: 50 }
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
  expect(characterRequests).toEqual([1, 2]);

  await panel.getByRole("button", { name: "用語", exact: true }).click();
  try {
    await expect(panel.getByText("用語一覧を読み込み中…")).toBeVisible();
    await expect(panel.getByText("用語一覧はまだ生成されていません。")).toHaveCount(0);
    await expect.poll(() => termRequests).toBeGreaterThan(0);
  } finally {
    releaseTerms();
  }
  await expect(panel.getByText("用語一覧はまだ生成されていません。")).toBeVisible();

  const requestsBeforeReturn = characterRequests.length;
  await panel.getByRole("button", { name: "人物", exact: true }).click();
  await expect(panel.getByText("合成の人物50", { exact: true })).toBeVisible();
  expect(characterRequests).toHaveLength(requestsBeforeReturn);
});

test("名寄せの進捗が切り替わり、ジョブ操作の応答待ちを表示する", async ({ page, request }) => {
  let progressStage = "awaitingIdentityResolution";
  let releasePause = () => {};
  const pauseGate = new Promise<void>((resolve) => { releasePause = resolve; });
  await page.route("**/extraction-jobs/synthetic-identity", async (route) => {
    expect(route.request().postDataJSON()).toEqual({ action: "pause" });
    await pauseGate;
    await route.fulfill({ json: { jobId: "synthetic-identity", status: "pausing" } });
  });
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
  const pauseButton = panel.getByRole("button", { name: "一時停止", exact: true });
  await pauseButton.click();
  try {
    for (const label of ["一時停止", "取消"]) {
      const button = panel.getByRole("button", { name: label, exact: true });
      await expect(button).toBeDisabled();
      await expect(button).toHaveCSS("cursor", "progress");
    }
  } finally {
    releasePause();
  }
  await expect(pauseButton).toBeEnabled();
});
