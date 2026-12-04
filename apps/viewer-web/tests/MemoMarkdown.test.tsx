import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { MemoMarkdown } from "../src/features/memos/MemoMarkdown";

describe("memo Markdown", () => {
  it("renders local attachments and blocks external images, raw HTML, and JavaScript links", () => {
    const id = `${"a".repeat(64)}.png`;
    const body = [
      `![添付](memo-asset:${id})`,
      "![外部](https://example.org/image.jpg)",
      '<img src="/raw.png" onerror="alert(1)">',
      "[危険](javascript:alert%281%29)"
    ].join("\n\n");
    const html = renderToStaticMarkup(<MemoMarkdown novelId="fixture" body={body} onOpenImage={() => {}} />);
    expect(html).toContain(`/api/library/novels/fixture/memo-assets/${id}`);
    expect(html).not.toMatch(/example\.org|raw\.png|onerror|javascript:/);
  });
});
