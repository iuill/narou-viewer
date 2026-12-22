// @vitest-environment jsdom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { DisplayTitleEditor } from "../src/features/library/DisplayTitleEditor";
import { CoverRefresh } from "../src/features/publications/CoverRefresh";
import { ManualCoverDialog } from "../src/features/publications/ManualCoverDialog";
import { backgrounds, coverBackground, drawCover, initialLettering, silhouettes, type CoverTemplate } from "../src/features/publications/coverArtwork";

const novel = { novelId: "n1", title: "【告知】星の旅", displayTitle: "星の旅", author: "月" };
const png = new Blob(["fixture"], { type: "image/png" });
let root: Root;

function mockCanvas() {
  const context = {
    save: vi.fn(), restore: vi.fn(), drawImage: vi.fn(), rotate: vi.fn(), translate: vi.fn(),
    fillText: vi.fn(), strokeRect: vi.fn(), fillRect: vi.fn(), beginPath: vi.fn(),
    arc: vi.fn(), fill: vi.fn(), moveTo: vi.fn(), lineTo: vi.fn(),
    createLinearGradient: () => ({ addColorStop: vi.fn() }),
    measureText: (s: string) => ({ width: Array.from(s).length * 60 })
  };
  vi.stubGlobal("Path2D", class {});
  vi.stubGlobal("Image", class { async decode() {} });
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(context as unknown as CanvasRenderingContext2D);
  vi.spyOn(HTMLCanvasElement.prototype, "toBlob").mockImplementation(callback => callback(png));
  return context;
}

beforeEach(() => {
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  HTMLDialogElement.prototype.showModal = function () { this.open = true; };
  HTMLDialogElement.prototype.close = function () { this.open = false; };
  vi.stubGlobal("URL", class extends URL {
    static createObjectURL = vi.fn(() => "blob:preview");
    static revokeObjectURL = vi.fn();
  });
  root = createRoot(document.body.appendChild(document.createElement("div")));
});

afterEach(() => {
  act(() => root.unmount());
  document.body.replaceChildren();
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

function element<T extends Element = Element>(selector: string) {
  const node = document.querySelector<T>(selector);
  if (!node) throw new Error(selector);
  return node;
}

function button(name: string) {
  const button = Array.from(document.querySelectorAll("button")).find(b => (b.ariaLabel || b.textContent) === name);
  if (!button) throw new Error(name);
  return button;
}

async function click(name: string) {
  await act(async () => { button(name).click(); });
}

async function change(value: string, selector = "textarea") {
  const field = element(selector);
  const setter = Object.getOwnPropertyDescriptor(Object.getPrototypeOf(field), "value")?.set;
  if (!setter) throw new Error(selector);
  await act(async () => {
    setter.call(field, value);
    field.dispatchEvent(new Event(field instanceof HTMLSelectElement ? "change" : "input", { bubbles: true }));
  });
}

describe("表紙の描画", () => {
  it("全背景を同じ比率で描き、夕暮れの山だけに星印を置く", async () => {
    const ctx = mockCanvas();
    for (const background of Object.keys({ ...silhouettes, ...backgrounds }) as CoverTemplate["background"][]) {
      ctx.fillText.mockClear();
      const canvas = await coverBackground("空", "月", undefined, { background, layout: "split" });
      expect([canvas.width, canvas.height]).toEqual([640, 960]);
      expect(ctx.fillText.mock.calls.map(([text]) => text)).toEqual(background === "mountains" ? ["✦"] : []);
    }
    expect(ctx.drawImage).toHaveBeenCalledTimes(Object.keys(backgrounds).length);
  });

  it("縦書きの長音を回転し、長すぎるタイトルを縦横とも省略する", () => {
    const ctx = mockCanvas();
    const canvas = document.createElement("canvas");
    const base = document.createElement("canvas");
    const text = { ...initialLettering, title: `スター、海。\n${"旅".repeat(500)}` };
    drawCover(canvas, base, text, "", "vertical", false);
    expect(ctx.rotate).toHaveBeenCalledWith(Math.PI / 2);
    expect(ctx.fillText.mock.calls.at(-1)?.[0]).toBe("…");
    ctx.fillText.mockClear();
    drawCover(canvas, base, text, "月", "left", false);
    expect(ctx.fillText.mock.calls[10][0]).toMatch(/…$/);
    expect(ctx.fillText.mock.calls.at(-1)?.slice(0, 2)).toEqual(["月", 60]);
  });

  it("AI背景のタイトルを上に寄せ、手動で上下に移動しても枠内に収める", () => {
    const ctx = mockCanvas();
    const canvas = document.createElement("canvas");
    const base = document.createElement("canvas");
    const text = { ...initialLettering, title: "旅" };
    drawCover(canvas, base, text, "月", "split", true);
    const aiY = ctx.fillText.mock.calls[0][2];
    drawCover(canvas, base, text, "月", "split", false);
    expect(aiY).toBeLessThan(ctx.fillText.mock.calls[2][2]);
    drawCover(canvas, base, { ...text, titleOffset: -80, authorOffset: 80 }, "月", "band", false);
    expect(ctx.fillText.mock.calls[4][2]).toBeGreaterThan(48);
    expect(ctx.fillText.mock.calls[5][2]).toBeLessThan(912);
  });
});

describe("表紙登録", () => {
  it("説明と冒頭利用時の追加指定を別々に保持し、生成後の文字調整では再送しない", async () => {
    const ctx = mockCanvas();
    const bitmap = { width: 1000, height: 1000, close: vi.fn() };
    vi.stubGlobal("createImageBitmap", async () => bitmap);
    const request = vi.fn(async () => new Response("fixture"));
    vi.stubGlobal("fetch", request);
    const onSave = vi.fn().mockResolvedValue(true);
    const onClose = vi.fn();
    act(() => root.render(<ManualCoverDialog novel={novel} kind="novel" onSave={onSave} onClose={onClose} />));
    await click("AIで作成");
    expect(button("説明を送信して背景を生成").disabled).toBe(true);
    await change("海辺の街");
    const toggle = () => act(async () => { element<HTMLInputElement>("input[type=checkbox]").click(); });
    await toggle();
    expect(document.querySelector("textarea")?.value).toBe("");
    expect(button("本文を送信して背景を生成").disabled).toBe(false);
    await change(" アニメ風、明るめの配色 ");
    await toggle();
    expect(document.querySelector("textarea")?.value).toBe("海辺の街");
    await toggle();
    expect(request).not.toHaveBeenCalled();
    await click("本文を送信して背景を生成");
    expect(request).toHaveBeenCalledWith("/api/library/novels/n1/publications/cover-preview", expect.objectContaining({
      method: "POST", body: JSON.stringify({ prompt: "アニメ風、明るめの配色", useOpening: true })
    }));
    expect(ctx.drawImage).toHaveBeenCalledWith(bitmap, -160, 0, 960, 960);
    expect(bitmap.close).toHaveBeenCalledOnce();
    await change("vertical", "select");
    await click("文字を調整");
    expect(document.querySelector("textarea")?.value).toBe(novel.displayTitle);
    await change("短い\n題");
    await change("30", 'input[aria-label="タイトルの上下位置"]');
    expect(document.body.textContent).toContain("+30%");
    await click("初期値に戻す");
    expect(document.querySelector("textarea")?.value).toBe(novel.displayTitle);
    await change("新しい題");
    await click("適用");
    await click("文字を調整");
    expect(document.querySelector("textarea")?.value).toBe("新しい題");
    await click("戻る");
    await click("表紙を保存");
    expect(onSave).toHaveBeenCalledWith("novel", "", png);
    expect(onClose).toHaveBeenCalledOnce();
    expect(request).toHaveBeenCalledOnce();
  });

  it("説明だけの生成が失敗しても本文を送らず定型作成に切り替えられる", async () => {
    mockCanvas();
    const request = vi.fn(async () => new Response("", { status: 503 }));
    vi.stubGlobal("fetch", request);
    act(() => root.render(<ManualCoverDialog novel={novel} kind="comic" onSave={vi.fn()} onClose={vi.fn()} />));
    await click("AIで作成");
    await change("海");
    await click("説明を送信して背景を生成");
    expect(request).toHaveBeenCalledWith(expect.anything(), expect.objectContaining({
      body: JSON.stringify({ prompt: "海", useOpening: false })
    }));
    expect(document.querySelector('[role="alert"]')).toBeTruthy();
    await click("AIを閉じる");
    await click("定型で作成");
    await change("sea", "select");
    await change("band", "label:last-of-type select");
    await click("文字を調整");
    vi.mocked(HTMLCanvasElement.prototype.toBlob).mockImplementationOnce(callback => callback(null));
    await click("適用");
    expect(document.body.textContent).toContain("表紙を作成できませんでした");
    await click("戻る");
    await click("定型を閉じる");
    expect(button("表紙を保存").disabled).toBe(false);
  });

  it("ファイル選択のキャンセルで閉じず、不正な形式を拒否して貼り付けを受け付ける", async () => {
    const onSave = vi.fn().mockResolvedValue(false);
    const onClose = vi.fn();
    act(() => root.render(<ManualCoverDialog kind="comic" onSave={onSave} onClose={onClose} />));
    const input = element<HTMLInputElement>("input");
    await click("画像を選択");
    input.dispatchEvent(new Event("cancel", { bubbles: true }));
    expect(onClose).not.toHaveBeenCalled();
    Object.defineProperty(input, "files", { value: [new File(["text"], "a.txt")] });
    act(() => { input.dispatchEvent(new Event("change", { bubbles: true })); });
    expect(document.body.textContent).toContain("8 MiB以下");
    expect(button("表紙を保存").disabled).toBe(true);
    const read = vi.fn().mockRejectedValueOnce(new Error()).mockResolvedValueOnce([])
      .mockResolvedValueOnce([{ types: ["image/png"], getType: async () => png }]);
    vi.stubGlobal("navigator", { clipboard: { read } });
    await click("貼り付け");
    expect(document.body.textContent).toContain("画像を読み取れません");
    await click("貼り付け");
    expect(document.body.textContent).toContain("画像がありません");
    await click("貼り付け");
    await click("表紙を保存");
    expect(document.body.textContent).toContain("保存できませんでした");
    expect(onClose).not.toHaveBeenCalled();
    act(() => { element("img").dispatchEvent(new Event("error")); });
    expect(button("表紙を保存").disabled).toBe(true);
    act(() => {
      element("dialog").dispatchEvent(Object.assign(new Event("paste", { bubbles: true }), { clipboardData: { files: [png] } }));
    });
    expect(button("表紙を保存").disabled).toBe(false);
    act(() => { element("dialog").dispatchEvent(new Event("cancel")); });
    expect(onClose).toHaveBeenCalledOnce();
  });

  it.each([["9784040000008", "自動取得の表紙に戻します"], ["", "表紙のみの登録を削除"]])("手動表紙の削除を確認する ISBN %s", async (isbn13, message) => {
    const onSave = vi.fn().mockResolvedValue(true);
    act(() => root.render(<ManualCoverDialog kind="comic" onSave={onSave} onClose={vi.fn()}
      entry={{ kind: "comic", id: "c", status: "manual", override: "none", isManualCover: true, imageUrl: "/cover", isbn13 }} />));
    await click("手動表紙を削除…");
    expect(document.body.textContent).toContain(message);
    expect(onSave).not.toHaveBeenCalled();
    await click("削除する");
    expect(onSave).toHaveBeenCalledWith("comic", "c", null);
  });
});

it("表示タイトルの保存失敗時は入力を残し、空欄保存は元に戻す", async () => {
  const onSave = vi.fn().mockResolvedValueOnce(false).mockResolvedValue(true);
  act(() => root.render(<DisplayTitleEditor novel={novel} disabled={false} onSave={onSave} />));
  await click("表示タイトルを編集");
  expect(document.querySelector("textarea")?.value).toBe(novel.displayTitle);
  await change(" 月の\n旅 ");
  await click("保存");
  expect(onSave).toHaveBeenCalledWith("月の 旅");
  expect(document.querySelector("dialog")?.open).toBe(true);
  expect(document.querySelector("textarea")?.value).toBe(" 月の 旅 ");
  await change("");
  await click("元に戻す");
  expect(onSave).toHaveBeenLastCalledWith("");
  expect(document.querySelector("dialog")?.open).toBe(false);
  await click("表示タイトルを編集");
  await click("キャンセル");
  expect(onSave).toHaveBeenCalledTimes(2);
});

describe("表紙の一括更新", () => {
  it("ISBNの間隔を空けて更新・未収録・失敗を集計し、完了時に再読込する", async () => {
    vi.useFakeTimers();
    const onUpdated = vi.fn();
    const request = vi.fn().mockResolvedValueOnce(Response.json({ isbns: ["a", "b", "c"] }))
      .mockResolvedValueOnce(Response.json({ updated: 1 }))
      .mockResolvedValueOnce(Response.json({ updated: 0 }))
      .mockRejectedValueOnce(new Error());
    vi.stubGlobal("fetch", request);
    act(() => root.render(<CoverRefresh onUpdated={onUpdated} />));
    await click("表紙を一括更新");
    await click("更新を開始");
    await act(async () => { await vi.advanceTimersByTimeAsync(3499); });
    expect(request).toHaveBeenCalledTimes(2);
    await act(async () => { await vi.advanceTimersByTimeAsync(3501); });
    expect(request.mock.calls.slice(1).map(([, init]) => JSON.parse(init.body).isbn13)).toEqual(["a", "b", "c"]);
    expect(document.body.textContent).toContain("完了　更新 1 件・未収録 1 件・失敗 1 件");
    expect(onUpdated).toHaveBeenCalledOnce();
    await click("閉じる");
    expect(document.querySelector("dialog")?.open).toBe(false);
  });

  it("停止後は残りのISBNを送らず、再度開くと対象を取り直す", async () => {
    vi.useFakeTimers();
    const onUpdated = vi.fn();
    const request = vi.fn().mockResolvedValueOnce(Response.json({ isbns: ["a", "b"] }))
      .mockResolvedValueOnce(Response.json({ updated: 0 }))
      .mockResolvedValueOnce(Response.json({ isbns: [] }));
    vi.stubGlobal("fetch", request);
    act(() => root.render(<CoverRefresh onUpdated={onUpdated} />));
    await click("表紙を一括更新");
    await click("更新を開始");
    await click("停止する");
    await act(async () => { await vi.advanceTimersByTimeAsync(3500); });
    expect(document.body.textContent).toContain("停止　更新 0 件");
    expect(request).toHaveBeenCalledTimes(2);
    expect(onUpdated).not.toHaveBeenCalled();
    await click("閉じる");
    await click("表紙を一括更新");
    expect(document.body.textContent).toContain("対象のISBNはありません");
  });
});
