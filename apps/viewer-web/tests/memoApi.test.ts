import { afterEach, expect, it, vi } from "vitest";
import { uploadMemoAsset } from "../src/features/memos/api";

afterEach(() => vi.unstubAllGlobals());

it.each([
  ["text/html", "<html><title>413 Request Entity Too Large</title></html>"],
  ["application/json", JSON.stringify({ error: "Memo image is too large." })]
])("画像アップロードの 413 (%s) を日本語で表示できる", async (contentType, body) => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(body, {
    status: 413,
    headers: { "content-type": contentType }
  })));

  await expect(uploadMemoAsset("fixture", new File([], "synthetic.png"))).rejects.toThrow(
    "画像がアップロードできるサイズの上限を超えています。"
  );
});
