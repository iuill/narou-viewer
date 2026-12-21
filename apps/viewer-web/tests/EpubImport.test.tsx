import { JSDOM } from "jsdom";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, it, vi } from "vitest";
import { ApiResponseError } from "../src/api/errors";
import { mutateJson, requestJson } from "../src/api/http";
import { EpubImport } from "../src/features/library/EpubImport";

vi.mock("../src/api/http", () => ({ requestJson: vi.fn(), mutateJson: vi.fn(), apiFetch: vi.fn() }));

function required<T>(value: T | null | undefined): T {
  if (!value) throw new Error("要素が見つかりません");
  return value;
}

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
    volumes: [{ id: 2, siteWorkId: "existing", series: "連作", date: "2025-01-01", title: "続編" }],
    book: { title: "序編", series: "連作", label: "上", date: "2024-01-01", episodes: [{ title: "序", kind: "body", characters: 50 }] }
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
      expect.objectContaining({ siteWorkId: "existing", order: [2], position: insert ? 1 : 2, confirm: insert, kinds: ["body"] }),
      expect.any(String)
    );
    expect(imported).toHaveBeenCalledWith(1);
  } finally {
    await act(async () => root.unmount());
    window.close();
    vi.unstubAllGlobals();
  }
});
