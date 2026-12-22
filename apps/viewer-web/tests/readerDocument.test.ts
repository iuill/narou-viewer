import { afterEach, describe, expect, it, vi } from "vitest";
import { JSDOM } from "jsdom";
import { renderReaderDocumentHtml, type ReaderDocument } from "../src/readerDocument";

describe("readerDocument", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  function installDom(): void {
    const dom = new JSDOM("<!doctype html><html><body></body></html>");
    vi.stubGlobal("document", dom.window.document);
  }

  it("EPUB の傍点と外字を段落内に保ち、脚注は文字列だけを渡す", () => {
    const note = '説明"><img src=x>';
    const html = renderReaderDocumentHtml({ version: 1, blocks: [{
      type: "paragraph", section: "body", inlines: [
        { type: "text", text: "空", emphasis: "sesame", bold: true, underline: true },
        { type: "text", text: "星", gaijiSrc: "/api/library/novels/book/assets/assets/volumes/1/star.png" },
        { type: "text", text: "注", footnote: note },
        { type: "text", text: "代替", gaijiSrc: "https://example.invalid/image" }
      ]
    }] });
    const doc = new JSDOM(html).window.document;
    expect(doc.querySelector(".reader-em-sesame.reader-bold.reader-underline")?.textContent).toBe("空");
    expect(doc.querySelectorAll("img")).toHaveLength(1);
    expect(doc.querySelector("img")?.alt).toBe("星");
    expect(doc.querySelector("button")?.dataset.readerNote).toBe(note);
    expect(doc.querySelector("p")?.textContent).toBe("空注代替");
    expect(doc.querySelector("p > span:last-child")?.dataset.readerPositionStart).toBe("3");
  });

  it("挿絵の説明にある脚注も本文と同じボタンで開き、注釈を HTML として扱わない", () => {
    installDom();
    const html = renderReaderDocumentHtml({ version: 1, blocks: [{
      type: "html", section: "body", plainText: "図一 注",
      html: '<p><img src="/map.png">図一 <span class="reader-note" title="説明 &lt;img&gt;">注</span></p>'
    }] });
    const doc = new JSDOM(html).window.document;
    const button = doc.querySelector("button.reader-noteref");
    expect(button?.getAttribute("data-reader-note")).toBe("説明 <img>");
    expect(button?.textContent).toBe("注");
    expect(doc.querySelectorAll("img")).toHaveLength(1);
  });

  it("renders readerDocument images without anchor wrappers and preserves original metadata", () => {
    const readerDocument: ReaderDocument = {
      version: 1,
      blocks: [
        {
          type: "image",
          section: "body",
          src: "/images/example.png",
          alt: "挿絵",
          originalUrl: "https://example.com/original.png",
          title: "元画像"
        }
      ]
    };

    expect(renderReaderDocumentHtml(readerDocument)).toBe(
      '<section class="reader-section reader-section-body"><p><img src="/images/example.png" alt="挿絵" title="元画像" data-reader-image-original-href="https://example.com/original.png" data-reader-image-original-title="元画像" data-reader-pagination-fragment="image" data-reader-position-start="0" data-reader-position-end="1"></p></section>'
    );
  });

  it("places legacy AI illustrations after the title without shifting saved text positions", () => {
    const readerDocument: ReaderDocument = {
      version: 1,
      blocks: [
        { type: "title", text: "門" },
        { type: "paragraph", section: "body", inlines: [{ type: "text", text: "旅人が立っていた。" }] }
      ]
    };
    const html = renderReaderDocumentHtml(readerDocument, { illustrationUrls: [{ url: "/api/example.png" }, { url: "/api/second.png" }] });
    expect(html).toContain('</h1><p class="reader-episode-illustration">');
    expect(html.indexOf("/api/example.png")).toBeLessThan(html.indexOf("/api/second.png"));
    expect(html.replace(/<p class="reader-episode-illustration">.*?<\/p>/g, "")).toBe(
      renderReaderDocumentHtml(readerDocument)
    );
  });

  it("keeps break positions, linked text and earlier illustrations when inserting between lines", () => {
    const book: ReaderDocument = { version: 1, blocks: [{ type: "paragraph", section: "body", inlines: [
      { type: "link", href: "/", children: [{ type: "text", text: "甲" }, { type: "lineBreak" }, { type: "text", text: "乙" }] },
      { type: "lineBreak" }, { type: "text", text: "丙" }
    ] }] };
    const html = renderReaderDocumentHtml(book, { illustrationUrls: [
      { url: "/end.png", afterBlock: 0 },
      { url: "/b.png", afterBlock: 0, beforeBreak: 2 },
      { url: "/a.png", afterBlock: 0, beforeBreak: 1 }
    ] });
    const doc = new JSDOM(html).window.document;
    expect([...doc.querySelectorAll("p")].map((p) => p.textContent || p.querySelector("img")?.getAttribute("src")))
      .toEqual(["甲", "/a.png", "乙", "/b.png", "丙", "/end.png"]);
    expect([...doc.querySelectorAll("a")].map((a) => a.textContent)).toEqual(["甲", "乙"]);
    expect([...doc.querySelectorAll<HTMLElement>("[data-reader-position-start]")].map((el) => el.dataset.readerPositionStart))
      .toEqual(["0", "1", "2", "3", "4"]);
    expect(doc.querySelector('[data-reader-break-offset="2"]')?.textContent).toBe("丙");
  });

  it("keeps the second body paragraph anchored when front matter and separators are added", () => {
    const book: ReaderDocument = { version: 1, blocks: [
      { type: "meta", role: "chapter", text: "章" },
      { type: "title", text: "題" },
      { type: "paragraph", section: "introduction", inlines: [{ type: "text", text: "告知" }] },
      { type: "html", section: "body", html: "<hr>", plainText: "" },
      { type: "paragraph", section: "body", inlines: [{ type: "text", text: "甲" }] },
      { type: "paragraph", section: "body", inlines: [{ type: "text", text: "乙" }, { type: "lineBreak" }, { type: "text", text: "丙" }] }
    ] };
    const doc = new JSDOM(renderReaderDocumentHtml(book, { illustrationUrls: [{ url: "/b.png", afterBlock: 1, beforeBreak: 1 }] })).window.document;
    const target = doc.querySelector('[data-reader-block-index="1"]');
    expect(target?.textContent).toBe("乙");
    expect(target?.nextElementSibling?.querySelector("img")?.getAttribute("src")).toBe("/b.png");
  });

  it("keeps illustrations near revised paragraphs without inserting them in the postscript", () => {
    const book: ReaderDocument = { version: 1, blocks: [
      { type: "title", text: "題" },
      { type: "paragraph", section: "body", inlines: [{ type: "text", text: "本文" }] },
      { type: "paragraph", section: "postscript", inlines: [{ type: "text", text: "後書き" }] }
    ] };
    const illustrationUrls = [
      { url: "/break.png", afterBlock: 0, beforeBreak: 3 },
      { url: "/shift.png", afterBlock: 2 },
      { url: "/gone.png", afterBlock: 99, memoId: "gone" }
    ];
    const doc = new JSDOM(renderReaderDocumentHtml(book, { illustrationUrls })).window.document;
    expect([...doc.querySelectorAll(".reader-section-body p")].map((p) => p.textContent || p.querySelector("img")?.getAttribute("src")))
      .toEqual(["本文", "/break.png", "/shift.png", "/gone.png"]);
    expect(doc.querySelector('[data-illustration-memo="gone"]')?.getAttribute("src")).toBe("/gone.png");
    const empty = renderReaderDocumentHtml({ version: 1, blocks: [book.blocks[0]] }, { illustrationUrls });
    expect(empty.indexOf("/gone.png")).toBeGreaterThan(empty.indexOf("題"));
  });

  it("drops unsafe href values from rendered inline links", () => {
    const readerDocument: ReaderDocument = {
      version: 1,
      blocks: [
        {
          type: "paragraph",
          section: "body",
          inlines: [
            {
              type: "link",
              href: "javascript:alert(1)",
              children: [{ type: "text", text: "危険リンク" }]
            }
          ]
        }
      ]
    };

    expect(renderReaderDocumentHtml(readerDocument, { enableVisibilityFragments: true })).toBe(
      '<section class="reader-section reader-section-body"><p data-reader-block-index="0"><a><span data-reader-pagination-fragment="text" data-reader-position-start="0" data-reader-position-end="5"><span data-reader-visibility-fragment="text">危</span><span data-reader-visibility-fragment="text">険</span><span data-reader-visibility-fragment="text">リ</span><span data-reader-visibility-fragment="text">ン</span><span data-reader-visibility-fragment="text">ク</span></span></a></p></section>'
    );
  });

  it("drops image blocks with unsafe src values", () => {
    const readerDocument: ReaderDocument = {
      version: 1,
      blocks: [
        {
          type: "image",
          section: "body",
          src: "javascript:alert(1)",
          alt: "危険画像",
          originalUrl: "https://example.com/original.png",
          title: "元画像"
        }
      ]
    };

    expect(renderReaderDocumentHtml(readerDocument)).toBe("");
  });

  it("wraps measurable text and fallback html fragments for vertical pagination", () => {
    const readerDocument: ReaderDocument = {
      version: 1,
      blocks: [
        {
          type: "title",
          text: "表題"
        },
        {
          type: "paragraph",
          section: "body",
          inlines: [
            { type: "text", text: "本文" },
            { type: "tcy", text: "2026" },
            { type: "ruby", text: "続", ruby: "つづ" }
          ]
        },
        {
          type: "html",
          section: "postscript",
          html: "<blockquote>補足</blockquote>",
          plainText: "補足"
        }
      ]
    };

    expect(renderReaderDocumentHtml(readerDocument, { enableVisibilityFragments: true })).toBe(
      '<h1 class="reader-title"><span data-reader-pagination-fragment="title" data-reader-position-start="0" data-reader-position-end="2"><span data-reader-visibility-fragment="title">表</span><span data-reader-visibility-fragment="title">題</span></span></h1><section class="reader-section reader-section-body"><p data-reader-block-index="0"><span data-reader-pagination-fragment="text" data-reader-position-start="2" data-reader-position-end="4"><span data-reader-visibility-fragment="text">本</span><span data-reader-visibility-fragment="text">文</span></span><span data-reader-pagination-fragment="tcy" class="reader-tcy" data-reader-position-start="4" data-reader-position-end="8"><span data-reader-visibility-fragment="tcy">2</span><span data-reader-visibility-fragment="tcy">0</span><span data-reader-visibility-fragment="tcy">2</span><span data-reader-visibility-fragment="tcy">6</span></span><ruby data-reader-pagination-fragment="ruby" data-reader-position-start="8" data-reader-position-end="9"><span data-reader-visibility-fragment="ruby">続</span><rt>つづ</rt></ruby></p></section><section class="reader-section reader-section-postscript"><div class="reader-html-fragment" data-reader-pagination-fragment="html" data-reader-position-start="9" data-reader-position-end="10"><blockquote>補足</blockquote></div></section>'
    );
  });

  it.each([false, true])("omits ruby with no base text (visibility fragments: %s)", (enableVisibilityFragments) => {
    const body = [
      { type: "ruby", text: "星", ruby: "ほし" },
      { type: "text", text: "が浮かぶ。" }
    ] as const;
    const withEmptyRuby: ReaderDocument = {
      version: 1,
      blocks: [{
        type: "paragraph",
        section: "body",
        inlines: [{ type: "ruby", text: "", ruby: "つきかげ" }, ...body]
      }]
    };
    const withoutEmptyRuby: ReaderDocument = {
      version: 1,
      blocks: [{ type: "paragraph", section: "body", inlines: [...body] }]
    };
    const options = { enableVisibilityFragments };

    expect(renderReaderDocumentHtml(withEmptyRuby, options)).toBe(renderReaderDocumentHtml(withoutEmptyRuby, options));
  });

  it("wraps repeated horizontal bars without changing reader positions", () => {
    const readerDocument: ReaderDocument = {
      version: 1,
      blocks: [
        {
          type: "paragraph",
          section: "body",
          inlines: [{ type: "text", text: "錬金術――――2つ" }]
        }
      ]
    };

    expect(renderReaderDocumentHtml(readerDocument)).toBe(
      '<section class="reader-section reader-section-body"><p data-reader-block-index="0"><span data-reader-pagination-fragment="text" data-reader-position-start="0" data-reader-position-end="9">錬金術<span class="reader-dash-run">――――</span>2つ</span></p></section>'
    );
  });

  it("keeps visibility fragments inside repeated horizontal bar runs", () => {
    const readerDocument: ReaderDocument = {
      version: 1,
      blocks: [
        {
          type: "paragraph",
          section: "body",
          inlines: [{ type: "text", text: "A――B" }]
        }
      ]
    };

    expect(renderReaderDocumentHtml(readerDocument, { enableVisibilityFragments: true })).toBe(
      '<section class="reader-section reader-section-body"><p data-reader-block-index="0"><span data-reader-pagination-fragment="text" data-reader-position-start="0" data-reader-position-end="4"><span data-reader-visibility-fragment="text">A</span><span class="reader-dash-run"><span data-reader-visibility-fragment="text">―</span><span data-reader-visibility-fragment="text">―</span></span><span data-reader-visibility-fragment="text">B</span></span></p></section>'
    );
  });

  it("wraps repeated horizontal bars in fallback html text nodes", () => {
    installDom();
    const readerDocument: ReaderDocument = {
      version: 1,
      blocks: [
        {
          type: "html",
          section: "body",
          html: "<blockquote>錬金術――――2つ</blockquote><ul><li>相方――――ゴーレム</li></ul><p>段落――――終わり</p>",
          plainText: "錬金術――――2つ 相方――――ゴーレム 段落――――終わり"
        }
      ]
    };

    expect(renderReaderDocumentHtml(readerDocument)).toBe(
      '<section class="reader-section reader-section-body"><div class="reader-html-fragment" data-reader-pagination-fragment="html" data-reader-position-start="0" data-reader-position-end="1"><blockquote>錬金術<span class="reader-dash-run">――――</span>2つ</blockquote><ul><li>相方<span class="reader-dash-run">――――</span>ゴーレム</li></ul><p>段落<span class="reader-dash-run">――――</span>終わり</p></div></section>'
    );
  });

  it("wraps fallback html horizontal bars across inline node boundaries", () => {
    installDom();
    const readerDocument: ReaderDocument = {
      version: 1,
      blocks: [
        {
          type: "html",
          section: "body",
          html: '<p><a href="/">―</a><em>―</em><strong>―</strong><span>―</span><ruby>―<rt>よみ</rt></ruby>終わり</p>',
          plainText: "―――――よみ終わり"
        }
      ]
    };

    expect(renderReaderDocumentHtml(readerDocument)).toBe(
      '<section class="reader-section reader-section-body"><div class="reader-html-fragment" data-reader-pagination-fragment="html" data-reader-position-start="0" data-reader-position-end="1"><p><a href="/"><span class="reader-dash-run reader-dash-run-split-start">―</span></a><em><span class="reader-dash-run reader-dash-run-split-middle">―</span></em><strong><span class="reader-dash-run reader-dash-run-split-middle">―</span></strong><span><span class="reader-dash-run reader-dash-run-split-middle">―</span></span><ruby><span class="reader-dash-run reader-dash-run-split-end">―</span><rt>よみ</rt></ruby>終わり</p></div></section>'
    );
  });

  it("wraps local fallback html horizontal bars in text nodes that also join cross-node bars", () => {
    installDom();
    const readerDocument: ReaderDocument = {
      version: 1,
      blocks: [
        {
          type: "html",
          section: "body",
          html: "<p><span>―</span><em>― X ――</em></p>",
          plainText: "―― X ――"
        }
      ]
    };

    expect(renderReaderDocumentHtml(readerDocument)).toBe(
      '<section class="reader-section reader-section-body"><div class="reader-html-fragment" data-reader-pagination-fragment="html" data-reader-position-start="0" data-reader-position-end="1"><p><span><span class="reader-dash-run reader-dash-run-split-start">―</span></span><em><span class="reader-dash-run reader-dash-run-split-end">―</span> X <span class="reader-dash-run">――</span></em></p></div></section>'
    );
  });

  it("does not wrap fallback html horizontal bars across block boundaries", () => {
    installDom();
    const readerDocument: ReaderDocument = {
      version: 1,
      blocks: [
        {
          type: "html",
          section: "body",
          html: "<p>―</p><p>―</p><ul><li>―</li><li>―</li></ul><blockquote>―</blockquote><p>―</p>",
          plainText: "― ― ― ― ― ―"
        }
      ]
    };

    expect(renderReaderDocumentHtml(readerDocument)).toBe(
      '<section class="reader-section reader-section-body"><div class="reader-html-fragment" data-reader-pagination-fragment="html" data-reader-position-start="0" data-reader-position-end="1"><p>―</p><p>―</p><ul><li>―</li><li>―</li></ul><blockquote>―</blockquote><p>―</p></div></section>'
    );
  });

  it("splits long repeated horizontal bars into breakable dash runs", () => {
    const readerDocument: ReaderDocument = {
      version: 1,
      blocks: [
        {
          type: "paragraph",
          section: "body",
          inlines: [{ type: "text", text: `区切り${"―".repeat(30)}終わり` }]
        }
      ]
    };

    const html = renderReaderDocumentHtml(readerDocument);
    expect(html).toContain(
      `区切り<span class="reader-dash-run reader-dash-run-split-start">${"―".repeat(12)}</span><span class="reader-dash-run reader-dash-run-split-middle">${"―".repeat(12)}</span><span class="reader-dash-run reader-dash-run-split-end">${"―".repeat(6)}</span>終わり`
    );
  });
});
