import { afterEach, describe, expect, it, vi } from "vitest";
import { act, createElement, type ComponentProps } from "react";
import { createRoot, type Root } from "react-dom/client";
import { JSDOM } from "jsdom";

import { ReaderSettingsPanel } from "../src/ReaderSettingsPanel";

type PanelProps = ComponentProps<typeof ReaderSettingsPanel>;

function createProps(overrides: Partial<PanelProps> = {}): PanelProps {
  return {
    onClose: vi.fn(),
    bottomButtons: [],
    onBottomButtonChange: vi.fn(),
    onDebugPageOverflowChange: vi.fn(),
    onReaderFontFamilyChange: vi.fn(),
    onReaderFontSizeChange: vi.fn(),
    onReaderLetterSpacingChange: vi.fn(),
    onHyphenDashNormalizationChange: vi.fn(),
    onParenthesisNormalizationChange: vi.fn(),
    onHalfwidthAlnumPunctuationNormalizationChange: vi.fn(),
    onTildeNormalizationChange: vi.fn(),
    onConsecutivePeriodNormalizationChange: vi.fn(),
    onCustomReplacementsChange: vi.fn(),
    onQuoteNormalizationChange: vi.fn(),
    onReverseTapPageNavigationChange: vi.fn(),
    onReaderThemeChange: vi.fn(),
    onReadingModeChange: vi.fn(),
    onReset: vi.fn(),
    debugPageOverflow: false,
    isReaderCorrectionSaving: false,
    hyphenDashNormalizationEnabled: false,
    parenthesisNormalizationEnabled: false,
    halfwidthAlnumPunctuationNormalizationEnabled: false,
    tildeNormalizationEnabled: false,
    consecutivePeriodNormalizationEnabled: false,
    customReplacements: [],
    quoteNormalizationEnabled: false,
    readerFontFamily: "mincho",
    readerFontSizePx: 20,
    readerLetterSpacingEm: 0.08,
    reverseTapPageNavigation: false,
    readerTheme: "classic",
    readingMode: "vertical",
    readerAIProofreadState: "idle",
    isShowingAIProofread: false,
    hasAIProofread: false,
    onGenerateAIProofread: vi.fn(),
    onDeleteAIProofread: vi.fn(),
    onShowingAIProofreadChange: vi.fn(),
    ...overrides
  };
}

function installDom(): JSDOM {
  const dom = new JSDOM("<!doctype html><html><body><div id=\"root\"></div></body></html>", {
    url: "http://localhost/"
  });

  vi.stubGlobal("window", dom.window);
  vi.stubGlobal("document", dom.window.document);
  vi.stubGlobal("navigator", dom.window.navigator);
  vi.stubGlobal("HTMLElement", dom.window.HTMLElement);
  vi.stubGlobal("HTMLInputElement", dom.window.HTMLInputElement);
  vi.stubGlobal("HTMLButtonElement", dom.window.HTMLButtonElement);
  vi.stubGlobal("HTMLSelectElement", dom.window.HTMLSelectElement);
  vi.stubGlobal("Node", dom.window.Node);
  vi.stubGlobal("Event", dom.window.Event);
  vi.stubGlobal("InputEvent", dom.window.InputEvent);
  vi.stubGlobal("MouseEvent", dom.window.MouseEvent);
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);

  return dom;
}

async function renderPanel(props: PanelProps): Promise<{ container: HTMLElement; root: Root; dom: JSDOM }> {
  const dom = installDom();
  const container = dom.window.document.getElementById("root");

  if (!container) {
    throw new Error("root container not found");
  }

  const root = createRoot(container);

  await act(async () => {
    root.render(createElement(ReaderSettingsPanel, props));
  });

  return { container, root, dom };
}

function getButtonByText(container: HTMLElement, text: string): HTMLButtonElement {
  const button = Array.from(container.querySelectorAll("button")).find((candidate) => candidate.textContent?.trim() === text);

  if (!(button instanceof HTMLButtonElement)) {
    throw new Error(`button not found: ${text}`);
  }

  return button;
}

async function click(element: Element, dom: JSDOM): Promise<void> {
  await act(async () => {
    element.dispatchEvent(new dom.window.MouseEvent("click", { bubbles: true }));
  });
}

async function changeSelect(select: HTMLSelectElement, value: string, dom: JSDOM): Promise<void> {
  await act(async () => {
    const descriptor = Object.getOwnPropertyDescriptor(dom.window.HTMLSelectElement.prototype, "value");
    descriptor?.set?.call(select, value);
    select.dispatchEvent(new dom.window.Event("change", { bubbles: true }));
  });
}

async function changeInput(input: HTMLInputElement, value: string, dom: JSDOM): Promise<void> {
  await act(async () => {
    const descriptor = Object.getOwnPropertyDescriptor(dom.window.HTMLInputElement.prototype, "value");
    descriptor?.set?.call(input, value);
    input.dispatchEvent(new dom.window.InputEvent("input", { bubbles: true, inputType: "insertText", data: value }));
  });
}

function getSwitchByLabel(container: HTMLElement, label: string): HTMLInputElement {
  const input = Array.from(container.querySelectorAll<HTMLInputElement>('input[role="switch"]')).find(
    (candidate) => candidate.closest("label")?.textContent?.includes(label)
  );

  if (!input) {
    throw new Error(`switch not found: ${label}`);
  }

  return input;
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("ReaderSettingsPanel", () => {
  it("読書設定を描画して主要ハンドラを呼び出す", async () => {
    const props = createProps();
    const { container, root, dom } = await renderPanel(props);

    expect(container.textContent).toContain("読書設定");
    expect(container.textContent).toContain("表示");
    expect(container.textContent).toContain("操作");
    expect(container.textContent).toContain("本文校正");
    expect(container.textContent).toContain("引用符を〝〟へ置換");
    expect(container.textContent).toContain("連続ハイフンをダッシュへ置換");
    expect(container.textContent).toContain("半角括弧を全角へ置換");
    expect(container.textContent).toContain("半角英数字・!?を全角へ置換");
    expect(container.textContent).toContain("半角チルダを波ダッシュへ置換");
    expect(container.textContent).toContain("連続ピリオドを……へ置換");
    expect(container.textContent).toContain("半角ピリオドが2個以上続く箇所を一律で……へ置換");
    expect(container.textContent).toContain("デバッグ");
    expect(container.textContent).toContain("文字サイズ: 20px");
    expect(container.textContent).toContain("文字間隔: 0.08em");
    expect(container.textContent).toContain("左右端タップ");

    await click(getButtonByText(container, "横書き"), dom);
    await click(getButtonByText(container, "読書設定を初期化"), dom);

    const selects = container.querySelectorAll("select");
    await changeSelect(selects[0] as HTMLSelectElement, "gothic", dom);
    await changeSelect(selects[1] as HTMLSelectElement, "forest", dom);
    await click(getSwitchByLabel(container, "左右端タップのページ移動を反転"), dom);
    await click(getSwitchByLabel(container, "引用符を〝〟へ置換"), dom);
    await click(getSwitchByLabel(container, "連続ハイフンをダッシュへ置換"), dom);
    await click(getSwitchByLabel(container, "半角括弧を全角へ置換"), dom);
    await click(getSwitchByLabel(container, "半角英数字・!?を全角へ置換"), dom);
    await click(getSwitchByLabel(container, "半角チルダを波ダッシュへ置換"), dom);
    await click(getSwitchByLabel(container, "連続ピリオドを……へ置換"), dom);
    await click(getSwitchByLabel(container, "あふれる列を緑で可視化"), dom);
    await click(container.querySelector('button[aria-label="読書設定を閉じる"]') as Element, dom);

    expect(props.onReadingModeChange).toHaveBeenCalledWith("horizontal");
    expect(props.onReset).toHaveBeenCalledTimes(1);
    expect(props.onReverseTapPageNavigationChange).toHaveBeenCalledWith(true);
    expect(props.onQuoteNormalizationChange).toHaveBeenCalledWith(true);
    expect(props.onHyphenDashNormalizationChange).toHaveBeenCalledWith(true);
    expect(props.onParenthesisNormalizationChange).toHaveBeenCalledWith(true);
    expect(props.onHalfwidthAlnumPunctuationNormalizationChange).toHaveBeenCalledWith(true);
    expect(props.onTildeNormalizationChange).toHaveBeenCalledWith(true);
    expect(props.onConsecutivePeriodNormalizationChange).toHaveBeenCalledWith(true);
    expect(props.onDebugPageOverflowChange).toHaveBeenCalledWith(true);
    expect(props.onReaderFontFamilyChange).toHaveBeenCalledWith("gothic");
    expect(props.onReaderThemeChange).toHaveBeenCalledWith("forest");
    expect(props.onClose).toHaveBeenCalledTimes(1);

    await act(async () => {
      root.unmount();
    });
  });

  it("組み方向の選択状態を読み上げに伝える", async () => {
    const props = createProps({
      readingMode: "horizontal"
    });
    const { container, root } = await renderPanel(props);

    expect(getButtonByText(container, "縦書き").getAttribute("aria-pressed")).toBe("false");
    expect(getButtonByText(container, "横書き").getAttribute("aria-pressed")).toBe("true");

    await act(async () => {
      root.unmount();
    });
  });

  it("縦書き切り替えを処理する", async () => {
    const props = createProps({
      readingMode: "horizontal"
    });
    const { container, root, dom } = await renderPanel(props);

    await click(getButtonByText(container, "縦書き"), dom);

    expect(props.onReadingModeChange).toHaveBeenCalledWith("vertical");

    await act(async () => {
      root.unmount();
    });
  });

  it("文字サイズと文字間隔を +/- ボタンで調整できる", async () => {
    const props = createProps();
    const { container, root, dom } = await renderPanel(props);

    await click(container.querySelector('button[aria-label="文字サイズを小さくする"]') as Element, dom);
    await click(container.querySelector('button[aria-label="文字サイズを大きくする"]') as Element, dom);
    await click(container.querySelector('button[aria-label="文字間隔を狭くする"]') as Element, dom);
    await click(container.querySelector('button[aria-label="文字間隔を広くする"]') as Element, dom);

    expect(props.onReaderFontSizeChange).toHaveBeenNthCalledWith(1, 19);
    expect(props.onReaderFontSizeChange).toHaveBeenNthCalledWith(2, 21);
    expect(props.onReaderLetterSpacingChange).toHaveBeenNthCalledWith(1, 0.07);
    expect(props.onReaderLetterSpacingChange).toHaveBeenNthCalledWith(2, 0.09);

    await act(async () => {
      root.unmount();
    });
  });

  it("上下限に達していると +/- ボタンを無効化する", async () => {
    const props = createProps({
      readerFontSizePx: 14,
      readerLetterSpacingEm: 0
    });
    const { container, root } = await renderPanel(props);

    expect((container.querySelector('button[aria-label="文字サイズを小さくする"]') as HTMLButtonElement).disabled).toBe(true);
    expect((container.querySelector('button[aria-label="文字間隔を狭くする"]') as HTMLButtonElement).disabled).toBe(true);
    expect((container.querySelector('button[aria-label="文字サイズを大きくする"]') as HTMLButtonElement).disabled).toBe(false);
    expect((container.querySelector('button[aria-label="文字間隔を広くする"]') as HTMLButtonElement).disabled).toBe(false);

    await act(async () => {
      root.unmount();
    });
  });

  it("下部ボタンを個別に切り替えられ、中央メニューは設定対象に含めない", async () => {
    const props = createProps({ bottomButtons: ["home"] });
    const { container, root } = await renderPanel(props);
    expect(getSwitchByLabel(container, "一覧へ戻る").checked).toBe(true);
    expect(getSwitchByLabel(container, "目次・検索").checked).toBe(false);
    expect(() => getSwitchByLabel(container, "読書メニュー")).toThrow();

    await act(async () => {
      getSwitchByLabel(container, "目次・検索").click();
      getSwitchByLabel(container, "一覧へ戻る").click();
    });
    expect(props.onBottomButtonChange).toHaveBeenNthCalledWith(1, "toc", true);
    expect(props.onBottomButtonChange).toHaveBeenNthCalledWith(2, "home", false);

    await act(async () => {
      root.unmount();
    });
  });

  it("左右端タップの反転設定をトグルの状態に応じて描画する", async () => {
    const props = createProps({
      reverseTapPageNavigation: true
    });
    const { container, root } = await renderPanel(props);

    expect(getSwitchByLabel(container, "左右端タップのページ移動を反転").checked).toBe(true);

    await act(async () => {
      root.unmount();
    });
  });

  it("列はみ出しデバッグ設定をトグルの状態に応じて描画する", async () => {
    const props = createProps({
      debugPageOverflow: true
    });
    const { container, root } = await renderPanel(props);

    expect(getSwitchByLabel(container, "あふれる列を緑で可視化").checked).toBe(true);

    await act(async () => {
      root.unmount();
    });
  });

  it("本文校正が利用できない間は各トグルを無効化する", async () => {
    const props = createProps({
      isReaderCorrectionSaving: true
    });
    const { container, root } = await renderPanel(props);

    expect(getSwitchByLabel(container, "引用符を〝〟へ置換").disabled).toBe(true);
    expect(getSwitchByLabel(container, "連続ハイフンをダッシュへ置換").disabled).toBe(true);
    expect(getSwitchByLabel(container, "半角括弧を全角へ置換").disabled).toBe(true);
    expect(getSwitchByLabel(container, "半角英数字・!?を全角へ置換").disabled).toBe(true);
    expect(getSwitchByLabel(container, "半角チルダを波ダッシュへ置換").disabled).toBe(true);
    expect(getSwitchByLabel(container, "連続ピリオドを……へ置換").disabled).toBe(true);
    expect(getButtonByText(container, "読書設定を初期化").disabled).toBe(true);
    expect(getButtonByText(container, "置換ルールを追加").disabled).toBe(true);
    const saveButton = getButtonByText(container, "保存中...");
    expect(saveButton.disabled).toBe(true);
    expect(saveButton.getAttribute("aria-busy")).toBe("true");

    await act(async () => {
      root.unmount();
    });
  });

  it("作品単位の置換ルールを追加して保存できる", async () => {
    const props = createProps({
      customReplacements: [{ from: "ココ最近", to: "ここ最近" }]
    });
    const { container, root, dom } = await renderPanel(props);

    expect((container.querySelector('input[aria-label="置換前 1"]') as HTMLInputElement).value).toBe("ココ最近");
    await changeInput(container.querySelector('input[aria-label="置換後 1"]') as HTMLInputElement, "近ごろ", dom);
    await click(getButtonByText(container, "置換ルールを追加"), dom);
    expect(container.textContent).toContain("置換前を入力すると保存できます");
    expect(container.querySelector('[role="alert"]')).toBeNull();
    expect(getButtonByText(container, "置換ルールを保存").disabled).toBe(true);

    await changeInput(container.querySelector('input[aria-label="置換前 2"]') as HTMLInputElement, "誤字", dom);
    await changeInput(container.querySelector('input[aria-label="置換後 2"]') as HTMLInputElement, "", dom);
    expect(container.querySelector('[role="alert"]')).toBeNull();
    expect(getButtonByText(container, "置換ルールを保存").disabled).toBe(false);
    await click(getButtonByText(container, "置換ルールを保存"), dom);

    expect(props.onCustomReplacementsChange).toHaveBeenCalledWith([
      { from: "ココ最近", to: "近ごろ" },
      { from: "誤字", to: "" }
    ]);

    await act(async () => {
      root.unmount();
    });
  });

  it("別の校正設定が保存されても未保存の置換下書きを保持する", async () => {
    const customReplacements = [{ from: "表記ゆれ", to: "統一表記" }];
    const props = createProps({ customReplacements });
    const { container, root, dom } = await renderPanel(props);

    await changeInput(container.querySelector('input[aria-label="置換後 1"]') as HTMLInputElement, "統一後", dom);
    await act(async () => {
      root.render(
        createElement(ReaderSettingsPanel, {
          ...props,
          halfwidthAlnumPunctuationNormalizationEnabled: true,
          customReplacements: [...customReplacements]
        })
      );
    });

    expect((container.querySelector('input[aria-label="置換後 1"]') as HTMLInputElement).value).toBe("統一後");
    expect(getButtonByText(container, "置換ルールを保存").disabled).toBe(false);

    await act(async () => {
      root.unmount();
    });
  });
});
