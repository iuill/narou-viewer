import { JSDOM } from "jsdom";
import { act } from "react";
import type { Root } from "react-dom/client";
import { afterEach, describe, expect, it, vi } from "vitest";
import { WorldMapPanel } from "../src/features/world-map/WorldMapPanel";
import type { WorldMapPreview, WorldMapSession } from "../src/features/world-map/api";

const api = vi.hoisted(() => ({
  previewWorldMap: vi.fn(), listWorldMaps: vi.fn(), startWorldMap: vi.fn(),
  getWorldMap: vi.fn(), saveWorldMapPrompt: vi.fn(),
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

async function render() {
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
  await act(async () => root?.render(
    <WorldMapPanel novelId="fixture" episodeIndex="3" onBack={vi.fn()} onOpenTerms={onOpenTerms} onDirtyChange={onDirtyChange} />
  ));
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
    expect(api.previewWorldMap).toHaveBeenLastCalledWith("fixture", "3", true, expect.any(AbortSignal));
    expect(container.textContent).toContain("第3話まで");
    expect(container.textContent).toContain("用語抽出はまだありません");
    expect(container.textContent).not.toContain("境界未確認");
  });
  it("用語抽出の不足を通知し、同意後に境界付きで生成して結果を表示する", async () => {
    api.previewWorldMap.mockResolvedValue(preview);
    api.listWorldMaps.mockResolvedValue({ sessions: [] });
    api.startWorldMap.mockResolvedValue(running);
    api.getWorldMap.mockResolvedValue(ready);
    const { container, onOpenTerms } = await render();
    expect(api.previewWorldMap).toHaveBeenCalledWith("fixture", "3", false, expect.any(AbortSignal));
    expect(container.textContent).toContain("用語抽出は第1話まで");
    expect(button(container, "地理情報とプロンプトを生成").disabled).toBe(true);
    await click(container, "用語抽出を開く");
    expect(onOpenTerms).toHaveBeenCalled();

    await act(async () => container.querySelectorAll("input")[1]?.click());
    await click(container, "地理情報とプロンプトを生成");
    expect(api.startWorldMap).toHaveBeenCalledWith("fixture", "3", "2", "parchment", true);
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
