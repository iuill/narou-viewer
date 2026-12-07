import { describe, expect, it } from "vitest";
import { resolveSpoilerBoundary } from "../src/features/reader/SpoilerBoundaryControl";

describe("resolveSpoilerBoundary", () => {
  it("blocks the first episode until current episode is included", () => {
    expect(resolveSpoilerBoundary(null, true)).toEqual({
      canSubmit: false,
      message: "第1話では「現在話を含む」を有効にしてください。"
    });
    expect(resolveSpoilerBoundary("1", false)).toEqual({
      canSubmit: true,
      message: "第1話までを参照します。"
    });
  });

  it("uses only the pending or error message when the boundary is not yet available", () => {
    expect(resolveSpoilerBoundary(null, false, { message: "ネタバレ境界を確認中…" })).toEqual({
      canSubmit: false,
      message: "ネタバレ境界を確認中…"
    });
    expect(resolveSpoilerBoundary(null, false, { message: "取得に失敗しました。", error: true })).toEqual({
      canSubmit: false,
      error: true,
      message: "取得に失敗しました。"
    });
  });
});
