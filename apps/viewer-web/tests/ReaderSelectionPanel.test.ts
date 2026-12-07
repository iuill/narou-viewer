import { act, createElement } from "react";
import { createRoot } from "react-dom/client";
import { JSDOM } from "jsdom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fetchCharacterSummary } from "../src/features/characters/api";
import { fetchTerms } from "../src/features/terms/api";
import { ReaderSelectionPanel } from "../src/ReaderSelectionPanel";

vi.mock("../src/features/characters/api", () => ({ fetchCharacterSummary: vi.fn() }));
vi.mock("../src/features/terms/api", () => ({ fetchTerms: vi.fn() }));

const lookupScope = { novelId: "n1", upToEpisodeIndex: "1", processedUpToEpisodeIndex: "1" };
const noCharacters = { ...lookupScope, status: "not_generated", characters: [] } as const;
const noTerms = { ...lookupScope, status: "not_generated", terms: [] } as const;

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
    vi.mocked(fetchCharacterSummary).mockResolvedValue({ ...noCharacters, characters: [] });
    vi.mocked(fetchTerms).mockResolvedValue({ ...noTerms, terms: [] });
  });
  afterEach(() => vi.unstubAllGlobals());

  it("同じ名前の人物と用語を両方表示し、別名を正規化して照合する", async () => {
    vi.mocked(fetchCharacterSummary).mockResolvedValue({
      ...lookupScope,
      status: "partial",
      characters: [
        {
          characterId: "c1", canonicalName: "ルナ隊長", fullName: null, gender: null,
          firstAppearanceEpisodeIndex: "1", aliases: ["ＬＵＮＡ"], appearance: null, personality: null,
          summary: "探検隊の隊長。", importance: null
        },
        {
          characterId: "c2", canonicalName: "ミナ", fullName: "Luna", gender: null,
          firstAppearanceEpisodeIndex: "1", aliases: [], appearance: null, personality: null,
          summary: null, importance: null
        }
      ]
    });
    vi.mocked(fetchTerms).mockResolvedValue({
      ...lookupScope,
      status: "ready",
      terms: [
        { term: "luna", reading: null, category: "item", description: "合成用の地図。" },
        { term: "塔", reading: null, category: "place", description: "別の用語。" }
      ]
    });
    const { container, onAskAi, onClose, root } = await renderSelection({ text: " Luna " });
    expect(fetchCharacterSummary).toHaveBeenCalledWith("n1", "1");
    expect(fetchTerms).toHaveBeenCalledWith("n1", "1");
    expect(container.textContent).toContain("探検隊の隊長。");
    expect(container.textContent).toContain("概要はまだありません。");
    expect(container.textContent).toContain("合成用の地図。");
    expect(container.textContent).not.toContain("別の用語。");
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

  it("用語の取得に失敗しても人物を表示する", async () => {
    vi.mocked(fetchTerms).mockRejectedValue(new Error("用語取得失敗"));
    vi.mocked(fetchCharacterSummary).mockResolvedValue({
      ...lookupScope,
      status: "ready",
      characters: [
        {
          characterId: "c1", canonicalName: "ルナ", fullName: null, gender: null,
          firstAppearanceEpisodeIndex: "1", aliases: [], appearance: "銀色の髪。", personality: null,
          summary: null, importance: null
        },
        {
          characterId: "c2", canonicalName: "ミナ", fullName: null, gender: null,
          firstAppearanceEpisodeIndex: "1", aliases: [], appearance: null, personality: null,
          summary: "別の人物。", importance: null
        }
      ]
    });
    const { container, root } = await renderSelection();
    expect(container.textContent).toContain("人物・用語情報を取得できませんでした");
    expect(container.textContent).toContain("銀色の髪。");
    expect(container.textContent).not.toContain("別の人物。");
    await act(async () => root.unmount());
  });

  it("人物の取得に失敗しても用語を表示する", async () => {
    vi.mocked(fetchCharacterSummary).mockRejectedValue(new Error("人物取得失敗"));
    vi.mocked(fetchTerms).mockResolvedValue({
      ...lookupScope,
      status: "ready",
      terms: [{ term: "ルナ", reading: null, category: "item", description: "合成用の地図。" }]
    });
    const { container, root } = await renderSelection();
    expect(container.textContent).toContain("人物・用語情報を取得できませんでした");
    expect(container.textContent).toContain("合成用の地図。");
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
    expect(fetchCharacterSummary).not.toHaveBeenCalled();
    expect(fetchTerms).not.toHaveBeenCalled();
    await act(async () => root.unmount());
  });

  it("未完了の照合を待たずにパネルを閉じられる", async () => {
    const pending = Promise.withResolvers<Awaited<ReturnType<typeof fetchTerms>>>();
    vi.mocked(fetchTerms).mockReturnValue(pending.promise);
    const { container, root } = await renderSelection({ canAskAi: false });
    expect(container.textContent).toContain("人物・用語を確認中");
    expect(container.querySelector<HTMLButtonElement>(".reader-overlay-panel-body button")?.disabled).toBe(true);
    await act(async () => root.unmount());
    await act(async () => pending.resolve({ ...noTerms, terms: [] }));
  });
});
