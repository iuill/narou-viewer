import { JSDOM } from "jsdom";
import { act, useState } from "react";
import type { Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiResponseError } from "../src/api/errors";
import { WorldMapPanel } from "../src/features/world-map/WorldMapPanel";
import type { WorldMapPreview, WorldMapSession } from "../src/features/world-map/api";

const listMemos = vi.hoisted(() => vi.fn());
vi.mock("../src/features/memos/api", () => ({ listMemos }));

const api = vi.hoisted(() => ({
  previewWorldMap: vi.fn(), getWorldMapImagePricing: vi.fn(), listWorldMaps: vi.fn(), startWorldMap: vi.fn(),
  getWorldMap: vi.fn(), saveWorldMapPrompt: vi.fn(), candidateImageUrl: vi.fn(() => "/fixture.png"),
  startWorldMapCandidates: vi.fn(), adoptWorldMapCandidate: vi.fn(), cancelWorldMap: vi.fn(), deleteWorldMap: vi.fn(),
  worldMapStyles: { parchment: "古地図・羊皮紙風", fantasy: "ファンタジー小説の見返し地図風", atlas: "地図帳風", watercolor: "水彩" }
}));
vi.mock("../src/features/world-map/api", () => api);

const preview: WorldMapPreview = {
  boundaryEpisodeIndex: "2", boundaryEpisodeNumber: 2, termsProcessedThrough: 1, termsReady: false, toolLimit: 20
};
const running: WorldMapSession = {
  sessionId: "map_fixture", boundaryEpisodeIndex: "2", boundaryEpisodeNumber: 2,
  status: "spec_running", stylePreset: "parchment", prompts: []
};
const ready: WorldMapSession = {
  ...running, status: "prompt_ready", prompts: [{ version: 1, text: "合成の港を描く" }],
  spec: {
    worldName: "合成世界", regions: [], places: [{ name: "合成の港", region: "", evidenceEpisodes: [1] }],
    relations: [{ from: "合成の港", to: "山", type: "adjacent", detail: "位置は不明", confidence: "low" }],
    uncertain: ["距離は不明"]
  }
};
let root: Root | undefined;
let dom: JSDOM | undefined;

async function render(extra: Partial<React.ComponentProps<typeof WorldMapPanel>> = {}) {
  dom = new JSDOM('<div id="root"></div>', { url: "http://localhost/" });
  vi.stubGlobal("window", dom.window);
  vi.stubGlobal("document", dom.window.document);
  vi.stubGlobal("navigator", dom.window.navigator);
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  const { createRoot } = await import("react-dom/client");
  const container = document.getElementById("root");
  if (!container) throw new Error("Missing test container");
  root = createRoot(container);
  const onOpenTerms = vi.fn();
  const onDirtyChange = vi.fn();
  listMemos.mockResolvedValue({ memos: [] });
  function Harness() {
    const [includeCurrentEpisode, onIncludeCurrentEpisodeChange] = useState(false);
    return <WorldMapPanel novelId="fixture" episodeIndex="3" boundaryEpisodeIndex={includeCurrentEpisode ? "3" : "2"} isFirstEpisode={false} includeCurrentEpisode={includeCurrentEpisode} onIncludeCurrentEpisodeChange={onIncludeCurrentEpisodeChange} onOpenImage={vi.fn()} onOpenTerms={onOpenTerms} onDirtyChange={onDirtyChange} {...extra} />;
  }
  await act(async () => root?.render(<Harness />));
  return { container, onOpenTerms, onDirtyChange };
}

function button(container: HTMLElement,label: string) {
  const result = [...container.querySelectorAll("button")].find((element) => element.textContent === label);
  if (!result) throw new Error(`Missing button: ${label}`);
  return result;
}

async function click(container: HTMLElement,label: string) {
  await act(async () => button(container,label).click());
}

beforeEach(() => {
  api.getWorldMapImagePricing.mockResolvedValue({});
});

afterEach(async () => {
  await act(async () => root?.unmount());
  dom?.window.close();
  root = undefined;
  dom = undefined;
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.resetAllMocks();
});

describe("地図用プロンプト", () => {
  it("前話がない場合は境界を省略したプレビューを送らない", async () => {
    api.listWorldMaps.mockResolvedValue({ sessions: [] });
    await render({ boundaryEpisodeIndex: null, isFirstEpisode: true });
    expect(api.previewWorldMap).not.toHaveBeenCalled();
  });

  it("明示的なチェックで現在話を含む境界を再取得する", async () => {
    api.previewWorldMap.mockRejectedValueOnce(new Error("対象の話がありません。"));
    api.previewWorldMap.mockResolvedValue({ ...preview, boundaryEpisodeIndex: "3", boundaryEpisodeNumber: 3, termsProcessedThrough: 0 });
    api.listWorldMaps.mockResolvedValue({ sessions: [ready] });
    const { container } = await render();
    expect(container.querySelector('[role="alert"]')?.textContent).toContain("対象の話がありません。");
    expect(container.textContent).toContain("境界未確認・第2話まで");
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(false);
    const history = container.querySelector<HTMLSelectElement>('select:has(option[value="map_fixture"])');
    if (!history) throw new Error("Missing session selector");
    await act(async () => {
      history.value = ready.sessionId;
      history.dispatchEvent(new window.Event("change", { bubbles: true }));
    });
    expect(confirm).toHaveBeenCalledWith(expect.stringContaining("ネタバレ境界を確認できていません"));
    expect(container.querySelector("textarea")).toBeNull();
    await act(async () => container.querySelector("input")?.click());
    expect(api.previewWorldMap).toHaveBeenLastCalledWith("fixture", "3", "3", expect.any(AbortSignal));
    expect(container.textContent).toContain("第3話まで");
    expect(container.textContent).toContain("用語抽出はまだありません");
    expect(container.textContent).not.toContain("境界未確認");
  });
  it("抽出済み用語と残りの本文検索でプロンプトを生成する", async () => {
    api.previewWorldMap.mockResolvedValue(preview);
    api.listWorldMaps.mockResolvedValue({ sessions: [] });
    api.startWorldMap.mockResolvedValue(running);
    api.getWorldMap.mockResolvedValue(ready);
    const { container, onOpenTerms } = await render();
    expect(api.previewWorldMap).toHaveBeenCalledWith("fixture", "3", "2", expect.any(AbortSignal));
    expect(container.textContent).toContain("第1話までの抽出済み用語と、第2話までの本文検索で生成できます。");
    expect(button(container, "地理情報とプロンプトを生成").disabled).toBe(false);
    await click(container, "用語タブを開く");
    expect(onOpenTerms).toHaveBeenCalled();

    await click(container, "地理情報とプロンプトを生成");
    expect(api.startWorldMap).toHaveBeenCalledWith("fixture", "3", "2", "parchment", false);
    expect(container.textContent).toContain("地理情報を調べています");
    await act(async () => { await new Promise((resolve) => setTimeout(resolve, 1300)); });
    expect(container.textContent).toContain("合成の港（根拠: 第1話）");
    expect(container.textContent).toContain("不確か");
    const area = container.querySelector("textarea");
    expect(area?.value).toBe("合成の港を描く");
    await click(container, "プロンプトをコピー");
    expect(container.textContent).toContain("プロンプトを選択しました");
  });

  it("境界より先の履歴は確認してから開く", async () => {
    api.previewWorldMap.mockResolvedValue(preview);
    api.listWorldMaps.mockResolvedValue({ sessions: [{ ...ready, boundaryEpisodeNumber: 3 }] });
    const { container } = await render();
    expect(container.textContent).toContain("境界より先・第3話まで");
    const confirm = vi.spyOn(window, "confirm").mockReturnValueOnce(false).mockReturnValueOnce(true);
    const choice = container.querySelector<HTMLSelectElement>('select:has(option[value="map_fixture"])');
    if (!choice) throw new Error("Missing session selector");
    const choose = () => {
      choice.value = ready.sessionId;
      choice.dispatchEvent(new window.Event("change", { bubbles: true }));
    };
    await act(async () => choose());
    expect(confirm).toHaveBeenCalledWith(expect.stringContaining("第3話まで"));
    expect(container.querySelector("textarea")).toBeNull();
    await act(async () => choose());
    expect(container.querySelector("textarea")?.value).toBe(ready.prompts[0]?.text);
  });

  it("用語が途中まででも画像の料金を確認して生成し、メモへ追加できる", async () => {
    const images = {
      ...ready, status: "ready", candidates: [
        { candidateId: "map_image", promptVersion: 1, status: "ready" },
        { candidateId: "map_failed", promptVersion: 1, status: "failed" }
      ]
    } satisfies WorldMapSession;
    const memo = { id: "memo_fixture", title: "   ", body: "", updatedAt: "", version: 2 };
    const onOpenImage = vi.fn();
    api.previewWorldMap.mockResolvedValue({
      ...preview, imageModel: "fixture/images"
    });
    api.getWorldMapImagePricing.mockResolvedValue({
      imageModel: "fixture/images", imageCostMinUsd: 0.02, imageCostMaxUsd: 0.04
    });
    api.listWorldMaps.mockResolvedValue({ sessions: [] });
    api.startWorldMap.mockResolvedValue(images);
    api.startWorldMapCandidates.mockResolvedValue(images);
    api.adoptWorldMapCandidate
      .mockRejectedValueOnce(new ApiResponseError("作品メモが変更されました。", 409, "MEMO_VERSION_CONFLICT", { current: { ...memo, version: 3 } }, null, false))
      .mockResolvedValue({ ...memo, version: 4 });
    api.deleteWorldMap.mockResolvedValue(undefined);
    listMemos.mockResolvedValueOnce({ memos: [memo] });
    const { container } = await render({ onOpenImage });
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(true);
    const primaryActions = () => Array.from(container.querySelectorAll("button.btn--primary:enabled"), (button) => button.textContent);
    expect(primaryActions()).toEqual(["地理情報とプロンプトを生成"]);
    await click(container, "地図画像まで生成");
    expect(primaryActions()).toEqual(["生成を開始"]);
    expect(api.startWorldMap).not.toHaveBeenCalled();
    expect(container.textContent).toContain("$0.08〜$0.16");
    await click(container, "キャンセル");
    expect(primaryActions()).toEqual(["地理情報とプロンプトを生成"]);
    await click(container, "地図画像まで生成");
    await click(container, "生成を開始");
    expect(api.startWorldMap).toHaveBeenCalledWith("fixture", "3", "2", "parchment", false, 4);
    expect(container.textContent).toContain("地図候補 2・失敗");
    expect(container.textContent).toContain("最終更新から30日で削除されます");
    const thumbnail = container.querySelector<HTMLButtonElement>(".memo-image-button");
    await act(async () => thumbnail?.click());
    expect(onOpenImage).toHaveBeenCalledWith(expect.objectContaining({ src: "/fixture.png" }));
    await click(container, "メモに追加");
    const target = container.querySelector<HTMLSelectElement>('select:has(option[value="memo_fixture"])');
    if (!target) throw new Error("Missing memo selector");
    expect(target.querySelector('option[value="memo_fixture"]')?.textContent).toBe("無題のメモ");
    await act(async () => {
      target.value = memo.id;
      target.dispatchEvent(new window.Event("change", { bubbles: true }));
      [...container.querySelectorAll("label")].find((label) => label.textContent?.includes("地名一覧も追加する"))?.querySelector("input")?.click();
    });
    await click(container, "追加する");
    expect(api.adoptWorldMapCandidate).toHaveBeenCalledWith("fixture", images.sessionId, "map_image", memo, true);
    expect(container.querySelector('[role="alert"]')?.textContent).toContain("作品メモが変更されました");
    await click(container, "追加する");
    expect(api.adoptWorldMapCandidate).toHaveBeenLastCalledWith("fixture", images.sessionId, "map_image", { ...memo, version: 3 }, true);
    expect(container.textContent).toContain("「無題のメモ」に追加しました。");
    await click(container, "もう一回画像を生成");
    expect(primaryActions()).toEqual(["生成を開始"]);
    await click(container, "生成を開始");
    expect(api.startWorldMapCandidates).toHaveBeenCalledWith("fixture", images.sessionId, 4, 1);
    confirm.mockReturnValueOnce(false);
    await click(container, "生成履歴を削除");
    expect(api.deleteWorldMap).not.toHaveBeenCalled();
    await click(container, "生成履歴を削除");
    expect(api.deleteWorldMap).toHaveBeenCalledWith("fixture", images.sessionId);
  });

  it("中断した候補を残し、進行中の画像生成を中止できる", async () => {
    const active: WorldMapSession = {
      ...ready, status: "images_running", candidates: [{ candidateId: "image_a", promptVersion: 1, status: "pending" }]
    };
    api.previewWorldMap.mockResolvedValue({ ...preview, termsReady: true, imageModel: "fixture/images" });
    api.getWorldMapImagePricing.mockResolvedValue({
      imageModel: "fixture/images", imageCostMinUsd: 0.02, imageCostMaxUsd: 0.02
    });
    api.listWorldMaps.mockResolvedValue({ sessions: [active] });
    api.cancelWorldMap.mockResolvedValue({
      ...active, status: "canceled", candidates: [{ candidateId: "image_a", promptVersion: 1, status: "canceled" }]
    });
    api.startWorldMapCandidates.mockRejectedValue(new Error("画像生成は開始できませんでした。"));
    const { container } = await render();
    const history = container.querySelector<HTMLSelectElement>('select:has(option[value="map_fixture"])');
    if (!history) throw new Error("Missing history");
    await act(async () => {
      history.value = active.sessionId;
      history.dispatchEvent(new window.Event("change", { bubbles: true }));
    });
    expect(container.textContent).toContain("0 / 1 枚処理済み");
    expect(container.textContent).toContain("地図候補 1・待機中");
    await click(container, "中止");
    expect(api.cancelWorldMap).toHaveBeenCalledWith("fixture", active.sessionId);
    expect(container.textContent).toContain("地図候補 1・中止");
    await click(container, "もう一回画像を生成");
    expect(container.textContent).toContain("画像の目安料金 $0.08");
    await click(container, "生成を開始");
    expect(container.querySelector('[role="alert"]')?.textContent).toContain("開始できませんでした");
  });

  it("以前の結果を明示的に開いて、編集したプロンプトを次の版に保存する", async () => {
    api.previewWorldMap.mockResolvedValue({ ...preview, termsReady: true });
    api.listWorldMaps.mockResolvedValue({ sessions: [ready] });
    const { container, onDirtyChange } = await render();
    expect(container.querySelector("textarea")).toBeNull();
    const choice = container.querySelector<HTMLSelectElement>('select:has(option[value="map_fixture"])');
    if (!choice) throw new Error("Missing session selector");
    await act(async () => {
      choice.value = ready.sessionId;
      choice.dispatchEvent(new window.Event("change", { bubbles: true }));
    });
    const area = container.querySelector("textarea");
    if (!area) throw new Error("Missing prompt editor");
    const updated = "合成の港を水彩で描く";
    await act(async () => {
      Object.getOwnPropertyDescriptor(window.HTMLTextAreaElement.prototype, "value")?.set?.call(area, updated);
      area.dispatchEvent(new window.Event("input", { bubbles: true }));
    });
    expect(onDirtyChange).toHaveBeenCalledWith(true);
    api.saveWorldMapPrompt.mockResolvedValue({ ...ready, prompts: [...ready.prompts, { version: 2, text: updated }] });
    await click(container, "新しい版として保存");
    expect(api.saveWorldMapPrompt).toHaveBeenCalledWith("fixture", ready.sessionId, updated, 1);
    expect(container.textContent).toContain("プロンプト（版 2）");
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(window.navigator, "clipboard", { value: { writeText }, configurable: true });
    await click(container, "プロンプトをコピー");
    expect(writeText).toHaveBeenCalledWith(updated);
    expect(container.textContent).toContain("コピーしました。");
  });
});
