import { JSDOM } from "jsdom";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Illustration } from "../src/features/illustration/api";
import { illustrationContentEtag } from "../src/features/illustration/paragraph";
import { IllustrationDialog } from "../src/features/illustration/IllustrationDialog";
import { episodeIllustrationChangedEvent } from "../src/features/memos/illustrationEvents";

const position = { afterBlock: 3, contentEtag: "fixture" };
const plan = {
  position,
  scene: "合成の門",
  prompt: "静かな門を描く",
  characters: [
    { name: "旅人", appearance: "青い外套", evidence: "旅人は青い外套を着た。", evidenceEpisodeNumber: 1, profileAppearance: "茶色の瞳" },
    { name: "門番", appearance: "" }
  ]
};

let root: Root | undefined;
let dom: JSDOM | undefined;

async function render(illustrations: Illustration[] = [], previousEpisodeIndex: string | null = null, previousEpisodeFetched = previousEpisodeIndex !== null) {
  const browser = new JSDOM('<div id="root"></div>', { url: "http://localhost/" });
  dom = browser;
  vi.stubGlobal("window", browser.window);
  vi.stubGlobal("document", browser.window.document);
  vi.stubGlobal("Event", browser.window.Event);
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  Object.assign(browser.window.HTMLDialogElement.prototype, { showModal: vi.fn(), close: vi.fn() });
  const fetch = vi.fn();
  vi.stubGlobal("fetch", fetch);
  const onClose = vi.fn();
  const container = browser.window.document.getElementById("root");
  if (!container) throw new Error("Missing test container");
  root = createRoot(container);
  await act(async () => root?.render(
    <IllustrationDialog getTarget={() => ({ position, continues: true })} novelId="fixture" episodeIndex="3" onClose={onClose} illustrations={illustrations} previousEpisodeIndex={previousEpisodeIndex} previousEpisodeFetched={previousEpisodeFetched} />
  ));
  return {
    container,
    fetch,
    onClose,
    async cancel() {
      const event = new browser.window.Event("cancel", { cancelable: true });
      await act(async () => container.querySelector("dialog")?.dispatchEvent(event));
      expect(event.defaultPrevented).toBe(true);
    }
  };
}

function button(container: HTMLElement, name: string) {
  const target = [...container.querySelectorAll("button")].find(
    (candidate) => (candidate.getAttribute("aria-label") ?? candidate.textContent) === name
  );
  if (!target) throw new Error(`Missing button: ${name}`);
  return target;
}

async function click(container: HTMLElement, name: string) {
  await act(async () => button(container, name).click());
}

afterEach(async () => {
  await act(async () => root?.unmount());
  dom?.window.close();
  root = undefined;
  dom = undefined;
  vi.unstubAllGlobals();
});

describe("AI挿絵の確認", () => {
  it("旧キャッシュでは補正用の接尾辞だけを除き、新しい応答では原文の版を優先する", () => {
    const contentEtag = "fixture-reader-corrections-q1h1p1a1t0d0";
    expect(illustrationContentEtag({ contentEtag })).toBe("fixture");
    expect(illustrationContentEtag({ contentEtag: contentEtag + "-r0123456789abcdef" })).toBe("fixture");
    expect(illustrationContentEtag({ contentEtag, sourceContentEtag: "original" })).toBe("original");
    expect(illustrationContentEtag({ contentEtag: contentEtag + "-unknown" })).toBe(contentEtag + "-unknown");
  });

  it("保存済みの画像を再表示するだけでは生成せず、閉じられる", async () => {
    const { container, fetch, onClose } = await render([{ assetId: "saved.png", memoId: "saved", scene: "門" }]);
    expect(container.querySelector("img")?.getAttribute("src")).toBe("/api/library/novels/fixture/memo-assets/saved.png");
    expect(button(container, "別の場面を描く")).toBeDefined();
    expect(fetch).not.toHaveBeenCalled();
    expect(container.textContent).not.toContain("前話を振り返る");
    await click(container, "AI挿絵を閉じる");
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("挿絵案と画像を別々に依頼し、生成の失敗後も確認済みの案を使える", async () => {
    const { container, fetch } = await render();
    expect(container.textContent).toContain("次のページに続きます");
    const changed = vi.fn();
    window.addEventListener(episodeIllustrationChangedEvent, changed);
    expect(fetch).not.toHaveBeenCalled();

    fetch.mockRejectedValueOnce(new Error("テキスト生成に失敗しました"));
    await click(container, "挿絵案を作る");
    expect(container.querySelector('[role="alert"]')?.textContent).toBe("テキスト生成に失敗しました");

    fetch.mockResolvedValueOnce(Response.json(plan));
    await click(container, "挿絵案を作る");
    expect(container.textContent).toContain("本文の描写（第1話・参考）「旅人は青い外套を着た。」");
    expect(container.textContent).toContain("人物一覧の容姿（参考）「茶色の瞳」");
    expect(container.textContent).toContain("容姿の根拠を確認できませんでした");
    expect(fetch).toHaveBeenLastCalledWith("/api/library/novels/fixture/episodes/3/illustration/paragraph/plan", expect.objectContaining({ method: "POST", body: JSON.stringify(position) }));

    const style = container.querySelector("select");
    expect(style?.value).toBe("light_novel");
    expect([...style?.options ?? []].map((option) => option.textContent)).toEqual([
      "ライトノベル風", "モノクロ挿絵風", "水彩風", "水墨画風", "アメコミ風", "油彩風"
    ]);
    fetch.mockRejectedValueOnce("timeout");
    await click(container, "画像を生成して保存");
    expect(container.querySelector('[role="alert"]')?.textContent).toBe("処理に失敗しました。");
    expect(changed).not.toHaveBeenCalled();
    expect(JSON.parse(fetch.mock.lastCall?.[1].body)).toMatchObject({ stylePreset: "light_novel" });
    if (!style) throw new Error("No style selector");
    await act(async () => {
      style.value = "monochrome";
      style.dispatchEvent(new Event("change", { bubbles: true }));
    });
    expect(fetch).toHaveBeenCalledTimes(3);

    fetch.mockResolvedValueOnce(Response.json({ assetId: "fixture.png", memoId: "new", scene: "合成の門" }));
    await click(container, "画像を生成して保存");
    const [url, request] = fetch.mock.lastCall ?? [];
    expect(url).toBe("/api/library/novels/fixture/episodes/3/illustration");
    expect(JSON.parse(request.body)).toEqual({
      ...plan,
      stylePreset: "monochrome",
      characters: [{ name: "旅人", appearance: "青い外套" }, { name: "門番", appearance: "" }]
    });
    expect(container.querySelector("img")?.getAttribute("src")).toBe("/api/library/novels/fixture/memo-assets/fixture.png");
    expect(container.querySelector('[role="status"]')?.textContent).toContain("作品メモに保存し");
    expect(changed).toHaveBeenCalledTimes(1);
  });

  it("保存した場面を切り替え、別の場面の案を依頼できる", async () => {
    const { container, fetch } = await render([
      { assetId: "first.png", memoId: "first", scene: "門" },
      { assetId: "second.png", memoId: "second", scene: "川" }
    ]);
    await click(container, "川");
    expect(button(container, "川").getAttribute("aria-pressed")).toBe("true");
    expect(container.querySelector(".illustration-result img")?.getAttribute("src"))
      .toBe("/api/library/novels/fixture/memo-assets/second.png");
    const duplicateMessage = "この場面の挿絵はすでにあります。保存した場面の一覧で「別の場面を描く」を押してください。";
    fetch.mockResolvedValueOnce(Response.json({ message: duplicateMessage }, { status: 409 }));
    await click(container, "別の場面を描く");
    expect(container.querySelector('[role="alert"]')?.textContent).toBe(duplicateMessage);
    expect(button(container, "別の場面を描く").disabled).toBe(false);

    fetch.mockResolvedValueOnce(Response.json(plan));
    await click(container, "別の場面を描く");
    expect(container.querySelector('[role="alert"]')).toBeNull();
    expect(container.textContent).toContain("選ばれた場面");
    await click(container, "保存した場面へ戻る");
    expect(button(container, "川").getAttribute("aria-pressed")).toBe("true");
  });

  it("生成案の取得中に重送や閉じる操作を受けず、応答後に閉じられる", async () => {
    const { container, fetch, onClose, cancel } = await render();
    const response = Promise.withResolvers<Response>();
    fetch.mockReturnValueOnce(response.promise);
    await click(container, "挿絵案を作る");
    const status = container.querySelector('[role="status"]');
    expect(status?.textContent).toBe("挿絵案を作成中…");
    expect(status?.querySelector(".reader-panel-spinner")?.getAttribute("aria-hidden")).toBe("true");
    expect(button(container, "挿絵案を作る").disabled).toBe(true);
    await cancel();
    expect(onClose).not.toHaveBeenCalled();
    expect(fetch).toHaveBeenCalledTimes(1);
    await act(async () => response.resolve(Response.json(plan)));
    expect(container.querySelector(".reader-panel-spinner")).toBeNull();
    await cancel();
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});

describe("前話の振り返り", () => {
  it("前話が未取得なら、保存済みの振り返りだけを照会して新しい案は作らない", async () => {
    const { container, fetch } = await render([], "2", false);
    fetch.mockResolvedValueOnce(Response.json({}));
    await click(container, "前話を振り返る");
    expect(container.textContent).toContain("前話の本文が未取得です。");
    const prepare = button(container, "あらすじと挿絵案を作る");
    expect(prepare.disabled).toBe(true);
    await act(async () => prepare.click());
    expect(fetch).toHaveBeenCalledTimes(1);
    expect(fetch).toHaveBeenLastCalledWith("/api/library/novels/fixture/episodes/3/illustration/recap", expect.not.objectContaining({ method: "POST" }));
  });

  it("前話が未取得になっても、保存済みの振り返りは読める", async () => {
    const { container, fetch } = await render([], "2", false);
    fetch.mockResolvedValueOnce(Response.json({ assetId: "saved.png", memoId: "saved", summary: "旅人は港に着いた。" }));
    await click(container, "前話を振り返る");
    expect(container.textContent).toContain("旅人は港に着いた。");
    expect(container.querySelector('img[alt="前話のAI挿絵"]')).not.toBeNull();
  });
});
