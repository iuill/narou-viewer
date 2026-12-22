import { crc32 } from "node:zlib";

// Tiny uncompressed ZIP for synthetic EPUBs. No external book or binary fixture.
export function book(series: string, number: number) {
  const entries = Object.entries({
    mimetype: "application/epub+zip",
    "META-INF/container.xml": '<container><rootfiles><rootfile full-path="book.opf"/></rootfiles></container>',
    "book.opf": `<package version="3.0"><metadata><title>合成第${number}巻</title><meta property="belongs-to-collection">${series}</meta></metadata>
      <manifest><item id="a" href="a.xhtml"/></manifest><spine><itemref idref="a"/></spine></package>`,
    "star.png": Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M/wHwAF/gL+3cRZ5wAAAABJRU5ErkJggg==", "base64"),
    "styles/main.css": '@import "../emphasis.css";',
    "emphasis.css": ".important { font-weight: bold; }",
    "a.xhtml": `<html><head><link rel="stylesheet" href="styles/main.css"/><style>rt{font-weight:bold}</style></head><body><h1>第${number}<ruby>章<rt>しょう</rt></ruby></h1><p>　これは複数巻の読書操作を確認するための合成本文です。巻番号は${number}です。</p><p>　</p><p><span class="em-sesame">星印</span><span class="important">の</span><img class="gaiji-line" src="star.png" alt="星"/><u>説明</u><a role="doc-noteref" href="#note">注</a>です。</p><hr/><p role="doc-footnote"><a id="note">※</a>合成の脚注文です。</p><div><img src="star.png" alt="地図"/><br/>地図の説明<a role="doc-noteref" href="#map">図注</a></div><aside id="map">地図の補足です。</aside><p><ruby>空<rt>そら</rt></ruby></p><audio/></body></html>`
  });
  const records: Buffer[] = [];
  const directory: Buffer[] = [];
  let offset = 0;
  for (const [path, text] of entries) {
    const name = Buffer.from(path);
    const data = typeof text === "string" ? Buffer.from(text) : text;
    const header = Buffer.alloc(30);
    header.writeUInt32LE(0x04034b50);
    header.writeUInt16LE(20, 4);
    header.writeUInt32LE(crc32(data), 14);
    header.writeUInt32LE(data.length, 18);
    header.writeUInt32LE(data.length, 22);
    header.writeUInt16LE(name.length, 26);
    records.push(header, name, data);
    const entry = Buffer.alloc(46);
    entry.writeUInt32LE(0x02014b50);
    header.copy(entry, 6, 4);
    entry.writeUInt32LE(offset, 42);
    directory.push(entry, name);
    offset += header.length + name.length + data.length;
  }
  const end = Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50);
  end.writeUInt16LE(entries.length, 8);
  end.writeUInt16LE(entries.length, 10);
  end.writeUInt32LE(Buffer.concat(directory).length, 12);
  end.writeUInt32LE(offset, 16);
  return { name: `volume${number}.epub`, mimeType: "application/epub+zip", buffer: Buffer.concat([...records, ...directory, end]) };
}
