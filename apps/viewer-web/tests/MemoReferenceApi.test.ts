import { afterEach, describe, expect, it, vi } from "vitest";
import { fetchEpisodeReferenceImage, listEpisodeReferences } from "../src/features/memos/api";

afterEach(() => vi.unstubAllGlobals());

describe("話の資料候補 API", () => {
  it("ビューアと同じオリジンの候補一覧を取得する", async () => {
    const references = [{ id: "123", sourceUrl: "https://example.test/reference" }];
    const fetch = vi.fn().mockResolvedValue(Response.json(references));
    vi.stubGlobal("fetch", fetch);
    const { signal } = new AbortController();
    await expect(listEpisodeReferences("n/test", "200", signal)).resolves.toEqual(references);
    expect(fetch).toHaveBeenCalledWith("/api/library/novels/n%2Ftest/episodes/200/references", expect.objectContaining({ signal }));
  });

  it("選択した画像を同じオリジンから読み込み、添付できるファイルとして返す", async () => {
    const fetch = vi.fn().mockResolvedValue(new Response("img", { headers: { "content-type": "image/png" } }));
    vi.stubGlobal("fetch", fetch);
    const { signal } = new AbortController();
    const file = await fetchEpisodeReferenceImage("n/test", "200", "123", signal);
    expect(fetch).toHaveBeenCalledWith("/api/library/novels/n%2Ftest/episodes/200/references/123", expect.objectContaining({ signal }));
    expect(file.type).toBe("image/png");
    await expect(file.text()).resolves.toBe("img");
  });

  it("画像が存在しない場合はエラーを返す", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(null, { status: 404 })));
    await expect(fetchEpisodeReferenceImage("n/test", "200", "123", new AbortController().signal))
      .rejects.toThrow("資料画像を読み込めませんでした。");
  });
});
