import { describe, expect, it } from "vitest";
import {
  MUTATING_CONTRACT_TESTS_ENABLED,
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

    const draft = { title: "合成メモ", body: "## 地図\n\n合成データです。" };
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
});
