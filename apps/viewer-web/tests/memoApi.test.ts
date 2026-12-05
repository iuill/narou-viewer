import { afterEach, expect, it, vi } from "vitest";
import { uploadMemoAsset } from "../src/features/memos/api";

afterEach(() => vi.unstubAllGlobals());

it("10 MiB を超える画像は送信しない", async () => {
  const fetchMock = vi.fn();
  vi.stubGlobal("fetch", fetchMock);
  const file = new File([new Uint8Array(10 * 1024 * 1024 + 1)], "synthetic.png");

  await expect(uploadMemoAsset("fixture", file)).rejects.toThrow("画像は1枚 10 MiB までです。");
  expect(fetchMock).not.toHaveBeenCalled();
});

it("10 MiB ちょうどの画像は送信する", async () => {
  const fetchMock = vi.fn().mockResolvedValue(Response.json({ assetId: "synthetic.png" }, { status: 201 }));
  vi.stubGlobal("fetch", fetchMock);
  const file = new File([new Uint8Array(10 * 1024 * 1024)], "synthetic.png");

  await expect(uploadMemoAsset("fixture", file)).resolves.toEqual({ assetId: "synthetic.png" });
  expect(fetchMock).toHaveBeenCalledOnce();
});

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
