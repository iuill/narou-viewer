import { VolumeEditor } from "../src/features/library/VolumeEditor";
import { VolumeEpisodes } from "../src/features/reader/VolumeEpisodes";
import { previousVolumeEnd, resolveVolumeBoundary } from "../src/features/reader/SpoilerBoundaryControl";
import { JSDOM } from "jsdom";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, it, vi } from "vitest";
import { ApiResponseError } from "../src/api/errors";
import { mutateJson, requestJson } from "../src/api/http";
import { EpubImport, filenameFields, suggestedDestination } from "../src/features/library/EpubImport";

vi.mock("../src/api/http", () => ({ requestJson: vi.fn(), mutateJson: vi.fn(), apiFetch: vi.fn() }));

function required<T>(value: T | null | undefined): T {
  if (!value) throw new Error("要素が見つかりません");
  return value;
}

it("連続取り込みは元のシリーズ名が同じときだけ直前の保存先を使う", () => {
  const previous = { series: "連作", siteWorkId: "saved" };
  const book = { series: " 連作 ", title: "下巻" };
  const volumes = [{ series: "連作", siteWorkId: "other" }, { series: "改名後", siteWorkId: "saved" }];
  expect(suggestedDestination(book, volumes, previous)).toBe("saved");
  expect(suggestedDestination(book, [volumes[0]], previous)).toBe("");
  expect(suggestedDestination(book, volumes, null)).toBe("");
  expect(suggestedDestination({ ...book, series: "別作品" }, volumes, previous)).toBe("");
  expect(suggestedDestination({ ...book, series: "" }, volumes, { ...previous, series: "" })).toBe("");
  expect(suggestedDestination({ ...book, series: "旧題" }, volumes, null, "saved")).toBe("saved");
});

it("別作品の後でも改名済みの改訂版を初回と同様に提案し、同名シリーズがあれば確認を優先する", () => {
  const previous = { series: "別作品", siteWorkId: "other" };
  const book = { series: "旧題", title: "上巻" };
  const volumes = [{ series: "改名後", siteWorkId: "saved" }, previous];
  expect(suggestedDestination(book, volumes, previous, "saved")).toBe("saved");
  expect(suggestedDestination(book, [...volumes, { series: "旧題", siteWorkId: "another" }], previous, "saved")).toBe("");
});

it.each([
  ["星の航路 第１２巻.epub", "星の航路", "１２"],
  ["星の航路（上）.EPUB", "星の航路", "上"],
  ["旅路_03.epub", "旅路", "03"],
  ["星の航路 Vol. 1.5.epub", "星の航路", "1.5"],
  ["星の航路 全10巻.epub", "星の航路 全10巻", ""],
  ["星の航路 2024-05.epub", "星の航路 2024-05", ""],
  ["星の航路 第2巻 出発.epub", "星の航路 出発", "2"],
  ["短編集.epub", "短編集", ""]
])("元のファイル名 %s から巻の候補を作る", (file, title, label) => {
  expect(filenameFields(file)).toEqual({ title, label });
});

it.each([true, false])("途中挿入の警告後に確定または末尾への変更を選べる（挿入 %s）", async (insert) => {
  const { window } = new JSDOM("<div id='root'></div>");
  vi.stubGlobal("window", window);
  vi.stubGlobal("document", window.document);
  vi.stubGlobal("FormData", window.FormData);
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  const container = required(window.document.querySelector("div"));
  const root = createRoot(container);
  const imported = vi.fn();
  vi.mocked(requestJson).mockResolvedValueOnce({
    importId: "test",
    volumes: [{ id: 2, siteWorkId: "existing", series: "連作", date: "2025-01-01", title: "続編", identifier: "shared" }],
    book: { identifier: "shared", title: "序編", series: "連作", label: "上", date: "2024-01-01", episodes: [{ title: "序", kind: "body", characters: 50 }] }
  });
  vi.mocked(mutateJson)
    .mockRejectedValueOnce(new ApiResponseError("再抽出が必要です", 409, "EPUB_CONFIRM", null, null, false))
    .mockResolvedValueOnce({ siteWorkId: "existing" });
  try {
    await act(async () => root.render(<EpubImport onImported={imported} />));
    const dialog = required(container.querySelector("dialog"));
    dialog.showModal = vi.fn();
    dialog.scrollTo = vi.fn();
    dialog.close = vi.fn();
    await act(async () => required(container.querySelector("button")).click());
    const input = required(dialog.querySelector("input"));
    Object.defineProperty(input, "files", { value: [new window.File(["test"], "test.epub")] });
    await act(async () => { input.dispatchEvent(new window.Event("change", { bubbles: true })); });
    const click = async (name: string) => {
      await act(async () => required(Array.from(dialog.querySelectorAll("button")).find((b) => b.textContent?.includes(name))).click());
    };
    expect(dialog.querySelector('button[type="submit"]')).toBeNull();
    expect(dialog.querySelector('[name="title"]')).toBeNull();
    expect(window.document.activeElement?.textContent).toContain("同名のシリーズがあります");
    if (!insert) {
      await click("別のシリーズとして作成");
      expect(required(dialog.querySelector<HTMLButtonElement>('button[type="submit"]')).disabled).toBe(false);
      const select = required(dialog.querySelector("select"));
      await act(async () => {
        select.value = "existing";
        select.dispatchEvent(new window.Event("change", { bubbles: true }));
      });
    } else await click("既存のシリーズに取り込む");
    await click("ファイル名から");
    expect(required(dialog.querySelector<HTMLInputElement>('[name="title"]')).value).toBe("test");
    await click("EPUB 情報から");
    expect(required(dialog.querySelector<HTMLInputElement>('[name="title"]')).value).toBe("序編");
    expect(required(dialog.querySelectorAll("select")[1]).value).toBe("0");
    const submit = () => act(async () => required(dialog.querySelector<HTMLButtonElement>('button[type="submit"]')).click());
    await submit();
    expect(dialog.querySelector('[role="alert"]')?.textContent).toBe("再抽出が必要です");
    expect(imported).not.toHaveBeenCalled();
    if (!insert) {
      await act(async () => required(Array.from(dialog.querySelectorAll("button")).find((b) => b.textContent === "末尾を選ぶ")).click());
      expect(dialog.querySelector('[role="alert"]')).toBeNull();
    }
    await submit();
    expect(mutateJson).toHaveBeenLastCalledWith(
      "/api/library/epub-imports/test/commit",
      expect.objectContaining({ sourceName: "test.epub", siteWorkId: "existing", order: [2], position: insert ? 1 : 2, confirm: insert, kinds: ["body"] }),
      expect.any(String)
    );
    expect(imported).toHaveBeenCalledWith(1);
  } finally {
    await act(async () => root.unmount());
    window.close();
    vi.unstubAllGlobals();
  }
});

it.each([true, false])("巻の削除または並べ替えは確認後にだけ確定する（削除 %s）", async (remove) => {
  const { window } = new JSDOM("<div></div>");
  vi.stubGlobal("window", window);
  vi.stubGlobal("document", window.document);
  vi.stubGlobal("FormData", window.FormData);
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  const container = required(window.document.querySelector("div"));
  const root = createRoot(container);
  const saved = vi.fn();
  const volumes = [3, 1, 2].map((id) => ({ workId: 4, siteWorkId: "series", series: "連作", date: "", sourceName: id+".epub", id, title: "巻" + id, label: "番号" + id, revision: 2 }));
  vi.mocked(requestJson).mockResolvedValueOnce({ volumes });
  vi.mocked(mutateJson)
    .mockRejectedValueOnce(new ApiResponseError("変更に注意", 409, "EPUB_CONFIRM", null, null, false))
    .mockResolvedValueOnce({});
  async function click(label: string) {
    await act(async () => required(Array.from(container.querySelectorAll("button")).find((b) => b.textContent === label)).click());
  }
  try {
    await act(async () => root.render(<VolumeEditor workId="4" onSaved={saved} />));
    const dialog = required(container.querySelector("dialog"));
    dialog.showModal = vi.fn();
    dialog.close = vi.fn();
    await click("巻を管理");
    await act(async () => required(container.querySelectorAll("li button")[3] as HTMLButtonElement).click());
    if (remove) await click("この巻を削除…");
    else await act(async () => required(container.querySelector<HTMLButtonElement>('[aria-label="巻1を上へ"]')).click());
    await click(remove ? "削除内容を確認" : "変更を保存");
    expect(container.textContent).toContain("変更に注意");
    expect(saved).not.toHaveBeenCalled();
    await click(remove ? "削除を確定" : "変更を確定");
    expect(mutateJson).toHaveBeenLastCalledWith("/api/library/epub-imports/volumes",
      expect.objectContaining({ order: [3,1,2], confirm: true, ...(remove
        ? { volumeId: 1, revision: 2, delete: true }
        : { volumes: [1,3,2].map((id) => expect.objectContaining({ id, revision: 2 })) }) }),
      expect.any(String));
    expect(saved).toHaveBeenCalledOnce();
  } finally {
    await act(async () => root.unmount());
    window.close();
    vi.unstubAllGlobals();
  }
});

it("前巻の末尾を目次順で選び、未読の巻の章題は開いたときだけ表示する", async () => {
  const { window } = new JSDOM("<div></div>");
  vi.stubGlobal("window", window);
  vi.stubGlobal("document", window.document);
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  const container = required(window.document.querySelector("div"));
  const root = createRoot(container);
  const episodes = [3, 3, 1, 1, 2].map((volumeId, i) => ({
    volumeId, episodeIndex: String(volumeId * 10000 + i), chapter: "巻" + volumeId, subchapter: null, title: "章" + i,
    contentEtag: "", sourceUrl: null, updatedAt: null
  }));
  expect(previousVolumeEnd(episodes, 1)).toBe(-1);
  expect(previousVolumeEnd(episodes, 3)).toBe(1);
  expect(previousVolumeEnd(episodes, 4)).toBe(3);
  const resolve = (current: number, include: boolean, previous: boolean) =>
    resolveVolumeBoundary(episodes, current, include, previous, vi.fn(), String);
  expect(resolve(3, false, true)).toMatchObject({ order: 2, boundary: episodes[1].episodeIndex, selected: true });
  expect(resolve(3, false, false)?.boundary).toBe(episodes[2].episodeIndex);
  expect(resolve(3, true, true)?.boundary).toBe(episodes[3].episodeIndex);
  expect(resolve(0, false, true)).toMatchObject({ available: false, boundary: null, order: 0 });
  try {
    await act(async () => root.render(
      <VolumeEpisodes episodes={episodes} visible={episodes} current={null}>
        {(episode) => <p key={episode.episodeIndex}>{episode.title}</p>}
      </VolumeEpisodes>
    ));
    expect(container.textContent).toContain("章1");
    expect(container.textContent).not.toContain("章2");
    await act(async () => root.render(
      <VolumeEpisodes episodes={episodes} visible={episodes} current={episodes[2].episodeIndex}>
        {(episode) => <p key={episode.episodeIndex}>{episode.title}</p>}
      </VolumeEpisodes>
    ));
    expect(container.textContent).toContain("章3");
    expect(container.textContent).not.toContain("章4");
    await act(async () => required(container.querySelector<HTMLButtonElement>('[aria-expanded="false"]')).click());
    expect(container.textContent).toContain("章4");

    // The first volume starts on the previous page. Its count still includes every episode.
    await act(async () => root.render(
      <VolumeEpisodes library key="library" episodes={episodes} visible={episodes.slice(1)} current={null}>
        {(episode) => <p key={episode.episodeIndex}>{episode.title}</p>}
      </VolumeEpisodes>
    ));
    const headings = Array.from(container.querySelectorAll("button"));
    expect(headings.map((button) => button.textContent)).toEqual(["巻3全2話", "巻1全2話", "巻2全1話"]);
    expect(container.textContent).not.toContain("章0");
    expect(container.textContent).toContain("章1");
    await act(async () => headings[1].click());
    const second = window.document.getElementById(headings[1].getAttribute("aria-controls") ?? "");
    expect(second?.textContent).toBe("章2章3");
    await act(async () => headings[0].click());
    expect(container.textContent).not.toContain("章1");
    expect(second?.hidden).toBe(false);
  } finally {
    await act(async () => root.unmount());
    window.close();
    vi.unstubAllGlobals();
  }
});
