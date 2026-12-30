import { JSDOM } from "jsdom";
import { act } from "react";
import type { Root } from "react-dom/client";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiResponseError } from "../src/api/errors";
import { MemoDialog } from "../src/features/memos/MemoDialog";
import type { EpisodeMemoImage, Memo } from "../src/features/memos/api";

const api = vi.hoisted(() => ({
  listMemos: vi.fn(),
  listEpisodeReferences: vi.fn(),
  fetchEpisodeReferenceImage: vi.fn(),
  copyEpisodeMemoAsset: vi.fn(),
  memoAssetUrl: vi.fn(() => "/memo-image.png"),
  uploadMemoAsset: vi.fn(),
  writeMemo: vi.fn()
}));
vi.mock("../src/features/memos/api", () => api);

const first: Memo = {
  id: "first", version: 1, title: "最初", body: "本文", createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-03T00:00:00Z"
};
const second: Memo = { ...first, id: "second", title: "次", createdAt: "2026-01-02T00:00:00Z", updatedAt: "2026-01-02T00:00:00Z" };
let root: Root | undefined;
let dom: JSDOM | undefined;

async function render(
  memos = [first, second],
  episodeImage?: EpisodeMemoImage,
  onClose = vi.fn(),
  referenceEpisode?: { index: string; label: string },
  lastReadEpisodeIndex?: string,
  inline = false
) {
  const browser = new JSDOM('<div id="root"></div>', { url: "http://localhost/" });
  dom = browser;
  vi.stubGlobal("window", browser.window);
  vi.stubGlobal("document", browser.window.document);
  vi.stubGlobal("HTMLAnchorElement", browser.window.HTMLAnchorElement);
  vi.stubGlobal("navigator", browser.window.navigator);
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => { callback(0); return 1; });
  Object.assign(browser.window.HTMLDialogElement.prototype, {
    showModal(this: HTMLDialogElement) { this.open = true; },
    close(this: HTMLDialogElement) { this.open = false; }
  });
  browser.window.confirm = vi.fn(() => true);
  api.listMemos.mockResolvedValue({ memos });
  const container = browser.window.document.getElementById("root");
  if (!container) throw new Error("Missing test container");
  const { createRoot } = await import("react-dom/client");
  root = createRoot(container);
  const episodes = [
    { episodeIndex: "90001", title: "出発", volumeId: 9, chapter: "1 ・ 旅立ち" },
    { episodeIndex: "80001", title: "番外", volumeId: 8, chapter: "1.5 ・ 短編集" },
    { episodeIndex: "10001", title: "到着", volumeId: 1, chapter: "2 ・ 到着" },
    { episodeIndex: "10002", title: "結末", volumeId: 1, chapter: "2 ・ 到着" }
  ];
  await act(async () => root?.render(<MemoDialog inline={inline} episodes={episodes} lastReadEpisodeIndex={lastReadEpisodeIndex} novelId="fixture" onClose={onClose} episodeImage={episodeImage} referenceEpisode={referenceEpisode} />));
  return container;
}

async function click(container: HTMLElement, name: string) {
  const button = [...container.querySelectorAll("button")].find(
    (candidate) => (candidate.getAttribute("aria-label") ?? candidate.textContent) === name
  );
  expect(button, name).toBeDefined();
  await act(async () => button?.click());
}

function mockReferenceImage() {
  const revokeObjectURL = vi.fn();
  vi.stubGlobal("URL", class extends URL {
    static createObjectURL = vi.fn(() => "blob:reference-preview");
    static revokeObjectURL = revokeObjectURL;
  });
  vi.stubGlobal("Image", class {
    src = "";
    naturalWidth = 480;
    naturalHeight = 320;
    decode = vi.fn().mockResolvedValue(undefined);
  });
  return revokeObjectURL;
}

afterEach(async () => {
  await act(async () => root?.unmount());
  dom?.window.close();
  root = undefined;
  dom = undefined;
  vi.resetAllMocks();
  vi.unstubAllGlobals();
});

describe("作品メモ", () => {
  const episodeImage = { episodeIndex: "1", imageUrl: "/api/library/novels/fixture/assets/assets/episodes/1/synthetic.png", caption: "第1話より" };

  it("タブ内でメモを閲覧・削除でき、編集中の破棄確認を経て元の詳細に戻る", async () => {
    const onClose = vi.fn();
    const container = await render([first, second], undefined, onClose, undefined, "90001", true);
    expect(container.querySelector("dialog")).toBeNull();
    await click(container, "次");
    await click(container, "次へ");
    expect(container.querySelector(".memo-inline h3")?.textContent).toBe("最初");
    await click(container, "前へ");
    expect(container.querySelector(".memo-inline h3")?.textContent).toBe("次");
    expect(container.querySelector("dialog")).toBeNull();
    await click(container, "編集");
    const dialog = container.querySelector<HTMLDialogElement>('dialog[open][aria-label="作品メモ"]');
    const input = dialog?.querySelector("input");
    if (!dialog || !input) throw new Error("編集ダイアログがありません");
    await act(async () => {
      Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, "value")?.set?.call(input, "未保存の題名");
      input.dispatchEvent(new window.InputEvent("input", { bubbles: true }));
    });
    expect(container.querySelector(".memo-inline h3")?.textContent).toBe("次");
    vi.mocked(window.confirm).mockReturnValueOnce(false);
    await act(async () => { dialog.dispatchEvent(new window.Event("cancel", { cancelable: true })); });
    expect(window.confirm).toHaveBeenCalledWith("未保存の変更を破棄しますか？");
    expect(dialog.open).toBe(true);
    await act(async () => { dialog.dispatchEvent(new window.Event("cancel", { cancelable: true })); });
    expect(container.querySelector("dialog")).toBeNull();
    expect(container.querySelector(".memo-inline h3")?.textContent).toBe("次");
    expect(api.writeMemo).not.toHaveBeenCalled();
    await click(container, "削除");
    expect(api.writeMemo).toHaveBeenCalledWith("fixture", { title: "", body: "" }, second, "DELETE");
    expect(container.querySelector(".memo-inline .memo-list-item")?.textContent).toBe("最初");
    expect(onClose).not.toHaveBeenCalled();
  });

  it("タブから新規メモを自動保存した後も閉じると一覧に戻る", async () => {
    const onClose = vi.fn();
    const container = await render([], undefined, onClose, undefined, undefined, true);
    await click(container, "新規メモ");
    const input = container.querySelector("dialog[open] input");
    if (!input) throw new Error("新規メモのタイトル欄がありません");
    const timers = vi.spyOn(window, "setTimeout");
    await act(async () => {
      Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, "value")?.set?.call(input, first.title);
      input.dispatchEvent(new window.InputEvent("input", { bubbles: true }));
    });
    const save = timers.mock.calls.find(([, delay]) => delay === 1500)?.[0];
    timers.mockRestore();
    if (typeof save !== "function") throw new Error("自動保存が予約されていません");
    api.writeMemo.mockResolvedValueOnce(first);
    await act(async () => { save(); });
    expect(api.writeMemo).toHaveBeenCalledWith("fixture", expect.objectContaining({ title: first.title }), null);
    await click(container, "作品メモを閉じる");
    expect(container.querySelector("dialog")).toBeNull();
    expect(container.querySelector(".memo-inline .memo-list-item")?.textContent).toBe(first.title);
    expect(api.listMemos).toHaveBeenCalledOnce();
    expect(window.confirm).not.toHaveBeenCalled();
    expect(onClose).not.toHaveBeenCalled();
  });

  it("タブ内で画像を拡大した時の Escape は画像だけ閉じる", async () => {
    const withImage = { ...first, body: `![](memo-asset:${"a".repeat(64)}.png)` };
    const container = await render([withImage], undefined, vi.fn(), undefined, undefined, true);
    await click(container, first.title);
    await act(async () => container.querySelector<HTMLButtonElement>(".memo-image-button")?.click());
    const image = container.querySelector('dialog[open] [aria-label="画像拡大表示"]');
    if (!image) throw new Error("画像が拡大されていません");
    const parent = vi.fn();
    document.addEventListener("keydown", parent);
    await act(async () => {
      image.dispatchEvent(new window.KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
    });
    document.removeEventListener("keydown", parent);
    expect(parent).not.toHaveBeenCalled();
    expect(container.querySelector("dialog")).toBeNull();
    expect(container.querySelector(".memo-inline h3")?.textContent).toBe(first.title);
  });

  it("ライブラリでは最終読書位置より先を巻ごとに畳み、削除済みと出典のみのメモを区別する", async () => {
    const container = await render([
      { ...first, source: { kind: "episode_asset", episodeIndex: "10002" } },
      { ...second, visibleFromEpisodeIndex: "10001" },
      { ...second, id: "later", title: "最後", visibleFromEpisodeIndex: "10002" },
      { ...second, id: "lost", title: "旧巻", visibleFromEpisodeIndex: "3" }
    ], undefined, vi.fn(), undefined, "90001");
    expect(container.textContent).toContain("最初");
    expect(container.textContent).not.toMatch(/次|最後|旧巻/);
    await click(container, "▸ 2 ・ 到着 のメモ 2件");
    expect(container.textContent).toContain("最後");
    await click(container, "▸ 対象の話が見つからないメモ 1件");
    expect(container.textContent).toContain("旧巻");
  });

  it("巻の見出しを目次順に並べ、対象不明のメモを最後に置く", async () => {
    const container = await render([
      { ...second, visibleFromEpisodeIndex: "10001" },
      { ...second, id: "lost", visibleFromEpisodeIndex: "3" },
      { ...first, visibleFromEpisodeIndex: "80001" }
    ], undefined, vi.fn(), undefined, "90001");
    expect([...container.querySelectorAll(".memo-list-item button")].map((button) => button.textContent)).toEqual([
      "▸ 1.5 ・ 短編集 のメモ 1件", "▸ 2 ・ 到着 のメモ 1件", "▸ 対象の話が見つからないメモ 1件"
    ]);
    await click(container, "新規メモ");
    expect(container.querySelector('option[value="10001"]')?.textContent).toBe("通算第3話・2 ・ 到着");
  });

  it("目次未取得時は削除済みと区別して題名を隠す", async () => {
    const container = await render([{ ...first, visibleFromEpisodeIndex: "10001" }]);
    await act(async () => root?.render(<MemoDialog novelId="fixture" onClose={vi.fn()} />));
    expect(container.textContent).toContain("目次未取得");
    expect(container.textContent).not.toMatch(/最初|見つからない/);
  });

  it("本文からの新規作成は現在話が初期値で、表示開始だけでも解除して保存できる", async () => {
    api.listEpisodeReferences.mockResolvedValue([]);
    const container = await render([{ ...first, visibleFromEpisodeIndex: "90001" }], undefined, vi.fn(), { index: "90001", label: "第1話" });
    await click(container, "新規メモ");
    expect(container.querySelector("select")?.value).toBe("90001");
    expect(api.writeMemo).not.toHaveBeenCalled();
    await click(container, "一覧へ");
    await click(container, "最初");
    await click(container, "編集");
    const select = container.querySelector("select");
    if (!select) throw new Error("表示開始の選択欄なし");
    await act(async () => {
      select.value = "";
      select.dispatchEvent(new window.Event("change", { bubbles: true }));
    });
    api.writeMemo.mockResolvedValueOnce({ ...first, version: 2 });
    await click(container, "保存");
    expect(api.writeMemo.mock.calls[0][1].visibleFromEpisodeIndex).toBeUndefined();
  });

  it("画像の追記先でも未読メモを隠す", async () => {
    const container = await render([{ ...first, visibleFromEpisodeIndex: "10002" }], { ...episodeImage, episodeIndex: "90001" });
    expect(container.textContent).not.toContain("最初");
    await click(container, "▸ 2 ・ 到着 のメモ 1件");
    expect(container.textContent).toContain("最初に追記");
  });

  it("外で押し始め、外で終わったクリックだけで閉じる", async () => {
    const onClose = vi.fn();
    const container = await render([], undefined, onClose);
    const dialog = container.querySelector("dialog");
    const panel = dialog?.querySelector('[role="region"]');
    if (!dialog || !panel) throw new Error("Missing memo dialog and panel");
    vi.spyOn(dialog, "getBoundingClientRect").mockReturnValue(new window.DOMRect(10, 10, 80, 80));

    function dispatch(target: Element, type: "pointerdown" | "click", x: number, y: number) {
      target.dispatchEvent(new window.MouseEvent(type, { bubbles: true, clientX: x, clientY: y }));
    }

    await act(async () => {
      dispatch(panel, "pointerdown", 50, 50);
      dispatch(dialog, "click", 5, 50);
      dispatch(dialog, "pointerdown", 95, 50);
      dispatch(dialog, "click", 50, 50);
    });
    expect(onClose).not.toHaveBeenCalled();

    await act(async () => {
      dispatch(dialog, "pointerdown", 50, 5);
      dispatch(dialog, "click", 50, 95);
    });
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("本文画像の取得に失敗した後も同じメモへ追記できる", async () => {
    const container = await render([first], episodeImage);
    api.copyEpisodeMemoAsset.mockRejectedValueOnce(new Error("画像が見つかりません"));
    await click(container, "最初に追記");
    expect(container.querySelector('[role="alert"]')?.textContent).toBe("画像が見つかりません");

    api.copyEpisodeMemoAsset.mockResolvedValueOnce({ assetId: "fixture.png" });
    await click(container, "最初に追記");
    expect(api.copyEpisodeMemoAsset).toHaveBeenLastCalledWith("fixture", episodeImage);
    expect(container.querySelector("textarea")?.value).toBe("本文\n\n![](memo-asset:fixture.png)\n\n第1話より");
  });

  it("一覧を取得できなくても本文画像と出典を新規メモに保存できる", async () => {
    api.listMemos.mockRejectedValueOnce(new Error("一覧を取得できませんでした"));
    const episodeIndex = "9223372036854775808";
    const container = await render([], { ...episodeImage, episodeIndex });
    expect(container.querySelector('[role="alert"]')?.textContent).toBe("一覧を取得できませんでした");
    api.copyEpisodeMemoAsset.mockResolvedValueOnce({ assetId: "fixture.png" });
    await click(container, "新規メモに貼る");
    const body = "![](memo-asset:fixture.png)\n\n第1話より";
    api.writeMemo.mockResolvedValueOnce({ ...first, body, title: "" });
    await click(container, "保存");
    expect(api.writeMemo).toHaveBeenCalledWith("fixture", {
      title: "", body, visibleFromEpisodeIndex: episodeIndex, source: { kind: "episode_asset", episodeIndex }
    }, null);
  });

  it("資料の候補一覧から画像を選び、取り直さずに既存メモに追記する", async () => {
    const sourceUrl = "https://example.test/reference";
    const assetId = `${"a".repeat(64)}.png`;
    const attachment = new File(["image"], "map.png", { type: "image/png" });
    const revoked = mockReferenceImage();
    api.listEpisodeReferences.mockResolvedValue([{ id: "123", sourceUrl }]);
    const container = await render([first], undefined, vi.fn(), { index: "1000", label: "第3話" });
    expect(api.listEpisodeReferences).toHaveBeenCalledWith("fixture", "1000", expect.any(AbortSignal));
    expect(container.querySelector('section[aria-label="この話の資料候補"] a')?.getAttribute("href")).toBe(sourceUrl);
    expect(api.fetchEpisodeReferenceImage).not.toHaveBeenCalled();

    api.fetchEpisodeReferenceImage.mockRejectedValueOnce(new Error("取得失敗"));
    await click(container, "画像を見る");
    expect(container.querySelector('[role="alert"]')?.textContent).toContain("資料画像を表示できませんでした");

    api.fetchEpisodeReferenceImage.mockResolvedValueOnce(attachment);
    await click(container, "画像を見る");
    expect(container.querySelector('[aria-label="画像拡大表示"] img')?.getAttribute("src")).toBe("blob:reference-preview");
    expect(api.uploadMemoAsset).not.toHaveBeenCalled();
    await click(container, "メモに貼る");
    await click(container, "資料候補に戻る");
    await click(container, "画像を見る");
    await click(container, "メモに貼る");
    expect(api.fetchEpisodeReferenceImage).toHaveBeenCalledTimes(2);

    api.uploadMemoAsset.mockResolvedValueOnce({ assetId });
    await click(container, "最初に追記");
    const body = `本文\n\n![](memo-asset:${assetId})\n\n第3話より · [出典を開く](<${sourceUrl}>)`;
    expect(api.uploadMemoAsset).toHaveBeenCalledWith("fixture", attachment);
    expect(container.querySelector("textarea")?.value).toBe(body);
    api.writeMemo.mockResolvedValueOnce({ ...first, body, version: 2 });
    await click(container, "保存");
    expect(api.writeMemo).toHaveBeenCalledWith("fixture", { title: "最初", body, source: undefined }, first);

    await act(async () => root?.unmount());
    root = undefined;
    expect(revoked).toHaveBeenCalledWith("blob:reference-preview");
  });

  it("ウィンドウのEscapeで閉じた資料を別の画像に貼り付けない", async () => {
    mockReferenceImage();
    api.listEpisodeReferences.mockResolvedValue([{ id: "123", sourceUrl: "https://example.test/reference" }]);
    api.fetchEpisodeReferenceImage.mockResolvedValue(new File(["image"], "map.png", { type: "image/png" }));
    const memoWithImage = { ...first, body: `![](memo-asset:${"a".repeat(64)}.png)` };
    const container = await render([memoWithImage], undefined, vi.fn(), { index: "1000", label: "第3話" });
    await click(container, "画像を見る");
    expect(container.querySelector('[aria-label="画像拡大表示"] .reader-image-viewer-memo-button')).not.toBeNull();

    await act(async () => { window.dispatchEvent(new window.KeyboardEvent("keydown", { key: "Escape" })); });
    expect(container.querySelector('[aria-label="画像拡大表示"]')).toBeNull();

    await click(container, "最初");
    const memoImageButton = container.querySelector<HTMLButtonElement>("article .memo-image-button");
    expect(memoImageButton).not.toBeNull();
    await act(async () => memoImageButton?.click());
    const viewer = container.querySelector('[aria-label="画像拡大表示"]');
    expect(viewer?.querySelector("img")?.getAttribute("src")).toBe("/memo-image.png");
    expect(viewer?.querySelector(".reader-image-viewer-memo-button")).toBeNull();
  });

  it("別の話の資料候補に前の話の画像エラーを表示しない", async () => {
    api.listEpisodeReferences.mockResolvedValue([{ id: "123", sourceUrl: "https://example.test/reference" }]);
    api.fetchEpisodeReferenceImage.mockRejectedValueOnce(new Error("画像の取得失敗"));
    const onClose = vi.fn();
    const container = await render([], undefined, onClose, { index: "1000", label: "第3話" });

    await click(container, "画像を見る");
    expect(container.querySelector('[role="alert"]')?.textContent).toContain("資料画像を表示できませんでした");

    await act(async () => root?.render(<MemoDialog novelId="fixture" onClose={onClose} referenceEpisode={{ index: "2000", label: "第4話" }} />));
    expect(api.listEpisodeReferences).toHaveBeenLastCalledWith("fixture", "2000", expect.any(AbortSignal));
    expect(container.querySelector('[role="alert"]')).toBeNull();
  });

  it("画像を取得し直してもメモ一覧取得のエラーが消えない", async () => {
    api.listMemos.mockRejectedValueOnce(new Error("メモ一覧を取得できませんでした"));
    api.listEpisodeReferences.mockResolvedValue([{ id: "123", sourceUrl: "https://example.test/reference" }]);
    api.fetchEpisodeReferenceImage.mockRejectedValue(new Error("画像の取得失敗"));
    const container = await render([], undefined, vi.fn(), { index: "1000", label: "第3話" });

    await click(container, "画像を見る");
    const notices = [...container.querySelectorAll('[role="alert"]')].map((item) => item.textContent);
    expect(notices).toContain("メモ一覧を取得できませんでした");
    expect(notices.some((notice) => notice?.includes("資料画像を表示できませんでした"))).toBe(true);
    expect(container.textContent).not.toContain("読み込み中…");
  });

  it("資料候補の取得に失敗しても通常の作品メモを開ける", async () => {
    api.listEpisodeReferences.mockRejectedValueOnce(new Error("取得失敗"));
    const container = await render([first], undefined, vi.fn(), { index: "1000", label: "第3話" });
    expect(container.querySelector('[role="status"]')?.textContent).toBe("この話の資料候補を読み込めませんでした。");
    await click(container, "最初");
    expect(container.querySelector("article")?.textContent).toContain("本文");
  });

  it.each([
    ["episode_illustration", true, "first"],
    ["episode_illustration", false, null],
    ["episode_recap", false, null]
  ] as const)("元の話へのリンクは位置付き挿絵だけにメモIDを渡す（%s、位置 %s）", async (kind, positioned, expected) => {
    const source = { kind, episodeIndex: "90001", position: positioned ? { afterBlock: 3, contentEtag: "v1" } : undefined };
    const container = await render([{ ...first, source }]);
    await click(container, first.title);
    const link = container.querySelector<HTMLAnchorElement>("article a");
    if (!link) throw new Error("元の話へのリンクがありません");
    const url = new URL(link.href);
    expect(url.searchParams.get("episode")).toBe("90001");
    expect(url.searchParams.get("pos")).toBe("0");
    expect(url.searchParams.get("illustrationMemoId")).toBe(expected);
  });

  it.each([["episode_illustration", "AI挿絵"], ["episode_recap", "振り返り"]])(
    "%s の自動タイトルは表示開始とは別に、出典の現在の巻見出しと通算話数で表示する",
    async (kind, label) => {
      const scene = "山道の夜明け";
      const source = { kind, episodeIndex: "10001", scene };
      const original = { ...first, title: `第9話の${label} — ${scene}`, visibleFromEpisodeIndex: "90001", source };
      const edited = { ...second, title: `第9話の${label} — 手動で変更`, source };
      const container = await render([original, edited], undefined, vi.fn(), undefined, "90001");
      const title = `${label} — ${scene}（通算第3話・2 ・ 到着）`;
      expect(container.textContent).toContain(edited.title);
      await click(container, title);
      expect(container.querySelector("h3")?.textContent).toBe(title);
      await click(container, "編集");
      const input = container.querySelector("input");
      expect(input?.value).toBe(title);
      const save = Array.from(container.querySelectorAll("button")).find(button => button.textContent === "保存");
      const enterTitle = async (value: string) => {
        await act(async () => {
          Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, "value")?.set?.call(input, value);
          input?.dispatchEvent(new window.InputEvent("input", { bubbles: true }));
        });
      };
      await enterTitle(title + "追記");
      expect(save?.disabled).toBe(false);
      await enterTitle(title);
      expect(save?.disabled).toBe(true);
      expect(container.querySelector("select")?.value).toBe("90001");
      expect(api.writeMemo).not.toHaveBeenCalled();
    }
  );

  it("空白だけのタイトルは無題と表示し、編集欄では空白を保持する", async () => {
    const title = " \u3000 ";
    const container = await render([{ ...first, title }, second]);
    await click(container, "無題のメモ");
    expect(container.querySelector("h3")?.textContent).toBe("無題のメモ");

    await click(container, "編集");
    expect(container.querySelector("input")?.value).toBe(title);
    await click(container, "閲覧へ");

    api.writeMemo.mockResolvedValueOnce(undefined);
    await click(container, "削除");
    expect(window.confirm).toHaveBeenCalledWith("「無題のメモ」を削除しますか？");
  });

  it("作成日時の新しい順を初期表示にし、古い順にも切り替えられる", async () => {
    const third: Memo = {
      ...first, id: "third", title: "話の資料", createdAt: "2026-01-03T00:00:00Z",
      source: { kind: "episode_asset", episodeIndex: "2" }
    };
    const container = await render([second, first, third]);
    const select = container.querySelector("select");
    if (!select) throw new Error("Missing memo sort selector");
    const titles = () => [...container.querySelectorAll(".memo-list-item button")].map((button) => button.textContent);
    expect([...select.options].map((option) => option.value)).toEqual(["created-desc", "created-asc"]);
    expect(select.value).toBe("created-desc");
    expect(titles()).toEqual(["話の資料", "次", "最初"]);

    await act(async () => {
      select.value = "created-asc";
      select.dispatchEvent(new window.Event("change", { bubbles: true }));
    });
    expect(titles()).toEqual(["最初", "次", "話の資料"]);
    expect(api.listMemos).toHaveBeenCalledTimes(1);
    expect(api.writeMemo).not.toHaveBeenCalled();
  });

  it("更新競合時は相手の内容を確認してから削除できる", async () => {
    const container = await render();
    await click(container, "最初");
    const updated = { ...first, title: "相手の更新", version: 2 };
    api.writeMemo.mockRejectedValueOnce(new ApiResponseError(
      "競合", 409, "MEMO_VERSION_CONFLICT", { current: updated }, null, false
    ));
    await click(container, "削除");
    expect(container.querySelector("h3")?.textContent).toBe(updated.title);
    expect(container.querySelector('[role="alert"]')?.textContent).toContain("別の端末で更新されました");

    api.writeMemo.mockResolvedValueOnce(undefined);
    await click(container, "削除");
    expect(api.writeMemo).toHaveBeenLastCalledWith("fixture", { title: "", body: "" }, updated, "DELETE");
    expect(container.querySelectorAll(".memo-list-item")).toHaveLength(1);
  });

  it("競合したメモを読み込み、削除済みなら新しいメモとして保存する", async () => {
    const container = await render();
    await click(container, "最初");
    await click(container, "編集");
    const updated = { ...first, title: "他端末のメモ", body: "他端末で編集", version: 2 };

    async function editBody(value: string) {
      const editor = container.querySelector("textarea");
      if (!editor) throw new Error("Missing editor");
      api.uploadMemoAsset.mockResolvedValueOnce({ assetId: value });
      const file = new window.File(["fixture"], "fixture.png", { type: "image/png" });
      const event = new window.Event("drop", { bubbles: true, cancelable: true });
      Object.defineProperty(event, "dataTransfer", { value: { files: [file] } });
      await act(async () => { editor.dispatchEvent(event); });
    }

    await editBody(`${"a".repeat(64)}.png`);
    api.writeMemo.mockRejectedValueOnce(new ApiResponseError(
      "競合", 409, "MEMO_VERSION_CONFLICT", { current: updated }, null, false
    ));
    await click(container, "保存");
    await click(container, "相手の内容を読み込む");
    expect(container.querySelector("textarea")?.value).toBe(updated.body);

    await editBody(`${"b".repeat(64)}.png`);
    api.writeMemo.mockRejectedValueOnce(new ApiResponseError("更新対象なし", 404, null, null, null, false));
    await click(container, "保存");
    const recreated = { ...updated, id: "recreated", version: 1, body: container.querySelector("textarea")?.value ?? "" };
    api.writeMemo.mockResolvedValueOnce(recreated);
    await click(container, "新規メモとして保存");
    expect(api.writeMemo).toHaveBeenLastCalledWith("fixture", expect.objectContaining({ body: recreated.body }), null);

    await click(container, "プレビュー");
    expect(container.querySelector("article img")?.getAttribute("src")).toBe("/memo-image.png");
    await click(container, "閲覧へ");
    expect(container.querySelector("h3")?.textContent).toBe(recreated.title);
  });

  it("保存中の画像ドロップを通知し、保存完了後に同じ画像を追加できる", async () => {
    const container = await render([]);
    await click(container, "新規メモ");
    const saved = Promise.withResolvers<Memo>();
    api.writeMemo.mockReturnValueOnce(saved.promise);
    await click(container, "保存");

    const textarea = container.querySelector("textarea");
    if (!textarea) throw new Error("Missing editor");
    const file = new window.File(["fixture"], "fixture.png", { type: "image/png" });
    const drop = async () => {
      const event = new window.Event("drop", { bubbles: true, cancelable: true });
      Object.defineProperty(event, "dataTransfer", { value: { files: [file] } });
      await act(async () => { textarea.dispatchEvent(event); });
    };

    await drop();
    expect(container.querySelector('[role="alert"]')?.textContent).toContain("完了後にもう一度");
    expect(api.uploadMemoAsset).not.toHaveBeenCalled();

    await act(async () => { saved.resolve({ ...first, title: "", body: "" }); });
    api.uploadMemoAsset.mockResolvedValue({ assetId: `${"a".repeat(64)}.png` });
    await drop();
    expect(api.uploadMemoAsset).toHaveBeenCalledWith("fixture", file);
    expect(textarea.value).toContain("![](memo-asset:");
    expect(container.querySelector('[role="alert"]')).toBeNull();
  });
});

describe("作品メモの表示順と複数選択", () => {
  const hidden = { ...first, id: "later", title: "先の話", visibleFromEpisodeIndex: "10002" };

  it("折りたたみに関係なく巻をまたぐときだけ双方向で確認する", async () => {
    const container = await render([
      { ...first, visibleFromEpisodeIndex: "90001" },
      { ...second, visibleFromEpisodeIndex: "10001" },
      hidden
    ], undefined, undefined, undefined, "90001");
    await click(container, "最初");
    await click(container, "前へ");
    expect(window.confirm).not.toHaveBeenCalled();
    vi.mocked(window.confirm).mockReturnValueOnce(false);
    await click(container, "次へ");
    expect(window.confirm).toHaveBeenCalledWith("「2 ・ 到着」のメモに移動しますか？");
    expect(container.querySelector("h3")?.textContent).toBe("最初");
    await click(container, "次へ");
    expect(container.querySelector("h3")?.textContent).toBe("次");
    await click(container, "次へ");
    await click(container, "次へ");
    expect(container.querySelector("h3")?.textContent).toBe("先の話");
    await click(container, "前へ");
    expect(window.confirm).toHaveBeenCalledTimes(2);
    await click(container, "前へ");
    expect(window.confirm).toHaveBeenLastCalledWith("「1 ・ 旅立ち」のメモに移動しますか？");
    await click(container, "一覧へ");
    expect(container.textContent).not.toContain("先の話");
  });

  it("折りたたみを除く全選択から個別に解除し、確認後に削除する", async () => {
    const container = await render([first, hidden, second]);
    await click(container, "複数選択");
    await click(container, "全選択");
    await act(async () => container.querySelector<HTMLInputElement>('input[type="checkbox"]')?.click());
    await click(container, "1件を削除");
    expect(api.writeMemo).toHaveBeenCalledTimes(1);
    expect(api.writeMemo).toHaveBeenCalledWith("fixture", expect.anything(), first, "DELETE");
  });

  it("表示中の全件を削除した後も残ったグループを開ける", async () => {
    const container = await render([first, hidden, second]);
    await click(container, "複数選択");
    await click(container, "全選択");
    await click(container, "2件を削除");
    expect(api.writeMemo).toHaveBeenCalledTimes(2);
    await act(async () => container.querySelector<HTMLButtonElement>("button[aria-expanded=false]")?.click());
    await click(container, "先の話");
    expect(container.querySelector("h3")?.textContent).toBe("先の話");
  });

  it("選択中にグループを閉じるとその中の選択だけ解除する", async () => {
    const container = await render([first, hidden]);
    const toggle = () => act(async () => container.querySelector<HTMLButtonElement>("button[aria-expanded]")?.click());
    await click(container, "複数選択");
    await toggle();
    await click(container, "全選択");
    await toggle();
    await toggle();
    await click(container, "1件を削除");
    expect(api.writeMemo).toHaveBeenCalledTimes(1);
    expect(api.writeMemo).toHaveBeenCalledWith("fixture", expect.anything(), first, "DELETE");
  });

  it("別端末で削除済みのメモを一覧から除いて残りも削除する", async () => {
    const container = await render();
    api.writeMemo.mockRejectedValueOnce(new ApiResponseError("削除済み", 404, "NOT_FOUND", null, null, false));
    await click(container, "複数選択");
    await click(container, "全選択");
    await click(container, "2件を削除");
    expect(api.writeMemo).toHaveBeenCalledTimes(2);
    expect(api.writeMemo).toHaveBeenLastCalledWith("fixture", expect.anything(), first, "DELETE");
    expect(container.textContent).toContain("メモはまだありません");
    expect(container.querySelector('[role="alert"]')).toBeNull();
  });

  it("一括削除中に競合したら最新内容を表示し、後続を削除しない", async () => {
    const updated = { ...first, version: 2, title: "更新後" };
    const container = await render([second, first, { ...first, id: "last", title: "残り" }]);
    api.writeMemo.mockResolvedValueOnce(undefined).mockRejectedValueOnce(new ApiResponseError(
      "競合", 409, "MEMO_VERSION_CONFLICT", { current: updated }, null, false
    ));
    await click(container, "複数選択");
    await click(container, "全選択");
    await click(container, "3件を削除");
    expect(api.writeMemo).toHaveBeenCalledTimes(2);
    expect(container.querySelector('[role="alert"]')?.textContent).toContain("3件中1件");
    expect(container.querySelector("h3")?.textContent).toBe("更新後");
    await click(container, "一覧へ");
    expect([...container.querySelectorAll(".memo-list-item")].map((row) => row.textContent)).toEqual(["更新後", "残り"]);
  });

  it("途中で失敗したら削除済みの行だけを除く", async () => {
    api.writeMemo.mockResolvedValueOnce(undefined).mockRejectedValueOnce(new Error("失敗"));
    const container = await render();
    await click(container, "複数選択");
    await click(container, "全選択");
    await click(container, "2件を削除");
    expect(container.querySelector('[role="alert"]')?.textContent).toContain("2件中1件");
    expect(container.querySelector(".memo-choice")?.textContent).toBe("最初");
  });
});
