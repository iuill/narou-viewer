import { describe, expect, it } from "vitest";
import {
  MUTATING_CONTRACT_TESTS_ENABLED,
  REQUIRE_CONTRACT_FIXTURE,
  expectJsonResponse,
  requestJson,
  requestRaw
} from "../harness/apiClient";
import { findFixtureEpisode } from "../harness/fixtures";

type Memo = { id: string; title: string; body: string; version: number };

describe("novel memos contract", () => {
  it("lists memos and reports a stale edit with the current memo", async () => {
    const fixture = await findFixtureEpisode("novel memos");
    if (!fixture) return;
    const path = `/api/library/novels/${encodeURIComponent(fixture.novelId)}/memos`;
    const initial = await requestJson(path);
    expectJsonResponse(initial);
    expect(initial.json).toEqual({
      memos: expect.any(Array),
      memoCount: expect.any(Number),
      assetCount: expect.any(Number)
    });
    if (!MUTATING_CONTRACT_TESTS_ENABLED) return;

    const draft = {
      title: "合成メモ",
      body: "## 地図\n\n合成データです。",
      source: { kind: "world_map", episodeIndex: "9223372036854775808" }
    };
    const created = await requestJson<Memo>(path, { method: "POST", body: draft });
    expectJsonResponse(created, 201);
    const memoPath = `${path}/${encodeURIComponent(created.json.id)}`;
    let current = created.json;
    try {
      expect(current).toMatchObject({ ...draft, version: 1 });
      const updated = await requestJson<Memo>(memoPath, {
        method: "PUT",
        body: { ...draft, title: "別の端末から更新", expectedVersion: current.version }
      });
      expectJsonResponse(updated);
      current = updated.json;

      const conflict = await requestJson(memoPath, {
        method: "PUT",
        body: { ...draft, expectedVersion: created.json.version }
      });
      expectJsonResponse(conflict, 409);
      expect(conflict.json).toMatchObject({ code: "MEMO_VERSION_CONFLICT", details: { current } });
    } finally {
      const removed = await requestRaw(memoPath, { method: "DELETE", body: { expectedVersion: current.version } });
      expect(removed.status).toBe(204);
    }
  });
  it.runIf(MUTATING_CONTRACT_TESTS_ENABLED)("creates a memo asset from a saved episode image", async () => {
    const library = await requestJson<{ novels: { novelId: string; title: string }[] }>("/api/library/novels");
    expectJsonResponse(library);
    const fixture = library.json.novels.find((novel) => novel.title === "E2E ケースA 挿絵表示");
    if (REQUIRE_CONTRACT_FIXTURE) expect(fixture).toBeDefined();
    if (!fixture) return;

    const path = `/api/library/novels/${encodeURIComponent(fixture.novelId)}`;
    const episode = await requestJson<{ readerDocument: { blocks: { type: string; src?: string }[] } }>(`${path}/episodes/1`);
    expectJsonResponse(episode);
    const imageUrl = episode.json.readerDocument.blocks.find((block) => block.type === "image")?.src;
    expect(imageUrl).toContain("synthetic.png");

    const copied = await requestJson<{ assetId: string }>(`${path}/memo-assets/from-episode-asset`, {
      method: "POST",
      body: { episodeIndex: "1", imageUrl }
    });
    expectJsonResponse(copied, 201);
    expect(copied.json.assetId).toMatch(/^[0-9a-f]{64}\.png$/);
    const image = await requestRaw(`${path}/memo-assets/${copied.json.assetId}`);
    expect(image.status).toBe(200);
    expect(image.contentType).toBe("image/png");
  });

});
