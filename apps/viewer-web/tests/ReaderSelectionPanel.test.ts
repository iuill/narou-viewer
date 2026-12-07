import { act, createElement } from "react";
import { createRoot } from "react-dom/client";
import { JSDOM } from "jsdom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiResponseError } from "../src/api/errors";
import { requestJson } from "../src/api/http";
import { ReaderSelectionPanel } from "../src/ReaderSelectionPanel";

vi.mock("../src/api/http", () => ({ requestJson: vi.fn() }));

const noMatches = { characters: [], terms: [] };
const person = {
  characterId: "c1", canonicalName: "ルナ隊長", fullName: null, gender: null,
  firstAppearanceEpisodeIndex: "1", aliases: ["ＬＵＮＡ"], appearance: null, personality: null,
  summary: "探検隊の隊長。", importance: null
};
const term = { term: "luna", reading: null, category: "item", description: "合成用の地図。" };

async function renderSelection(props: Partial<Parameters<typeof ReaderSelectionPanel>[0]> = {}) {
  const dom = new JSDOM('<div id="root"></div>');
  const container = dom.window.document.body.firstElementChild as HTMLElement;
  vi.stubGlobal("window", dom.window);
  vi.stubGlobal("document", dom.window.document);
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  const root = createRoot(container);
  const onAskAi = vi.fn();
  const onClose = vi.fn();
  await act(async () => {
    root.render(createElement(ReaderSelectionPanel, {
      boundary: "1",
      canAskAi: true,
      novelId: "n1",
      onAskAi,
      onClose,
      panelRef: { current: null },
      text: "ルナ",
      ...props
    }));
  });
  return { container, onAskAi, onClose, root };
}

describe("ReaderSelectionPanel", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.mocked(requestJson).mockResolvedValue(noMatches);
  });
  afterEach(() => vi.unstubAllGlobals());

  it("専用APIの人物と用語を両方表示する", async () => {
    vi.mocked(requestJson).mockResolvedValue({
      characters: [person, { ...person, characterId: "c2", summary: null }],
      terms: [term]
    });
    const { container, onAskAi, onClose, root } = await renderSelection({ text: " Luna " });
    expect(requestJson).toHaveBeenCalledExactlyOnceWith(
      "/api/library/novels/n1/selection-lookup",
      { method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ text: " Luna ", upToEpisodeIndex: "1" }), signal: expect.any(AbortSignal) },
      expect.any(String)
    );
    expect(container.textContent).toContain("探検隊の隊長。");
    expect(container.textContent).toContain("概要はまだありません。");
    expect(container.textContent).toContain("合成用の地図。");
    const close = container.querySelector<HTMLButtonElement>(".reader-overlay-panel-close");
    expect(document.activeElement).toBe(document.body);
    await act(async () => {
      container.querySelector<HTMLButtonElement>(".reader-overlay-panel-body button")?.click();
      close?.click();
    });
    expect(onAskAi).toHaveBeenCalledOnce();
    expect(onClose).toHaveBeenCalledOnce();
    await act(async () => root.unmount());
  });

  it("取得に失敗した場合は一致なしではなくエラーを表示する", async () => {
    vi.mocked(requestJson).mockRejectedValue(new Error("取得失敗"));
    const { container, root } = await renderSelection();
    expect(container.textContent).toContain("人物・用語情報を取得できませんでした");
    expect(container.textContent).not.toContain("一致する人物・用語はありません");
    await act(async () => root.unmount());
  });

  it.each(["EXTRACTION_LEGACY_YAML", "EXTRACTION_OBSOLETE_SQLITE"])("旧形式ではサーバーの案内を表示する (%s)", async (code) => {
    const message = "旧形式のデータがあります。「生成データをクリア」してから再生成してください。";
    vi.mocked(requestJson).mockRejectedValue(new ApiResponseError(message, 409, code, null, null, false));
    const { container, root } = await renderSelection();
    expect(container.textContent).toContain(message);
    expect(container.textContent).not.toContain("人物・用語情報を取得できませんでした");
    expect(container.textContent).not.toContain("一致する人物・用語はありません");
    expect(container.querySelector<HTMLButtonElement>(".reader-overlay-panel-body button")?.disabled).toBe(false);
    await act(async () => root.unmount());
  });

  it("一致しない場合も読書AIへ進める", async () => {
    const { container, root } = await renderSelection();
    expect(container.textContent).toContain("一致する人物・用語はありません。");
    expect(container.querySelector<HTMLButtonElement>(".reader-overlay-panel-body button")?.disabled).toBe(false);
    await act(async () => root.unmount());
  });

  it.each([
    { text: "霧".repeat(101), boundary: "1", message: "100文字以内を選択してください。" },
    { text: "霧", boundary: null, message: "人物・用語情報を参照できる話がありません。" }
  ])("照合できない場合の案内を表示する ($message)", async ({ text, boundary, message }) => {
    const { container, root } = await renderSelection({ boundary, text });
    expect(container.textContent).toContain(message);
    expect(container.querySelector<HTMLButtonElement>(".reader-overlay-panel-body button")?.disabled).toBe(false);
    expect(requestJson).not.toHaveBeenCalled();
    await act(async () => root.unmount());
  });

  it("未完了の照合を待たずにパネルを閉じられる", async () => {
    const pending = Promise.withResolvers<typeof noMatches>();
    vi.mocked(requestJson).mockReturnValue(pending.promise);
    const { container, root } = await renderSelection({ canAskAi: false });
    expect(container.textContent).toContain("人物・用語を確認中");
    expect(container.querySelector<HTMLButtonElement>(".reader-overlay-panel-body button")?.disabled).toBe(true);
    await act(async () => root.unmount());
    expect(vi.mocked(requestJson).mock.calls[0]?.[1]?.signal?.aborted).toBe(true);
    await act(async () => pending.resolve(noMatches));
  });
});
