package epub

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

const prose = "合成試験用の本文です。ここから次の段落に進みます。"

func fixture() map[string]string {
	return map[string]string{
		"mimetype":               "application/epub+zip",
		"META-INF/container.xml": `<container><rootfiles><rootfile full-path="O/book.opf"/></rootfiles></container>`,
		"O/book.opf":             `<package version="3.0"><metadata><title>試験</title><meta property="belongs-to-collection" id="s">全集</meta><meta property="group-position" refines="#s">2.2.1</meta></metadata><manifest><item id="a" href="a.xhtml"/><item id="b" href="b.xhtml"/><item id="nav" properties="nav" href="nav.xhtml"/></manifest><spine><itemref idref="b"/><itemref idref="a"/></spine></package>`,
		"O/nav.xhtml":            `<html xmlns:epub="urn:test"><body><nav epub:type="toc"><a href="b.xhtml#last">あとがき</a><a href="b.xhtml#first">第一章</a></nav></body></html>`,
		"O/b.xhtml":              `<html><head><title/></head><body><a id="first"/><h1>第一章</h1><p>` + prose + `<ruby>空<rt>そら</rt></ruby><span class="tcy">12</span><script>bad()</script><img src="https://example.invalid/p"/><svg><image href="../pic.bin"/></svg></p><p id="last">終わり</p></body></html>`,
		"O/a.xhtml":              `<html><body><p>続き</p></body></html>`,
		"pic.bin":                "GIF89a",
	}
}

func parseFixture(t *testing.T, files map[string]string) (*Book, error) {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for name, data := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	book, err := Parse(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err == nil {
		preview, err := Preview(bytes.NewReader(b.Bytes()), int64(b.Len()))
		if err != nil || len(preview.Images) != 0 || preview.Episodes[0].HTML != "" {
			t.Fatal("preview retained data", err)
		}
		actual, _ := json.Marshal(preview)
		expected, _ := json.Marshal(book)
		if !bytes.Equal(actual, expected) {
			t.Fatal("preview differs from commit")
		}
	}
	return book, err
}

func TestPreserveFullWidthSpaces(t *testing.T) {
	files := fixture()
	files["O/b.xhtml"] = "<html><body>\n  <p> 　" + prose + "</p>\n  <p>　</p>\n  <p> \t</p>\n  <p>続き</p></body></html>"
	book, err := parseFixture(t, files)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(book.Episodes[0].HTML, "<p>　"+prose+"</p><p>　</p><p>続き</p>") {
		t.Fatal(book.Episodes[0].HTML)
	}
}

func TestPreview(t *testing.T) {
	b, err := parseFixture(t, fixture())
	if err != nil {
		t.Fatal(err)
	}
	if b.Series != "全集" || b.Label != "2.2.1" || b.Author != "著者不明" || len(b.Images) != 1 || len(b.Warnings) != 3 || len(b.Episodes) != 2 {
		t.Fatal("metadata or split")
	}
	first, last := b.Episodes[0], b.Episodes[1]
	if first.Title != "第一章" || last.Kind != "afterword" || last.HTML != "<p>終わり</p><p>続き</p>" {
		t.Fatal("spine order")
	}
	for _, s := range []string{prose, "<ruby>空<rt>そら</rt></ruby>", "reader-tcy", ".gif"} {
		if !strings.Contains(first.HTML, s) {
			t.Fatal("missing normalized content")
		}
	}
	for _, s := range []string{"bad()", "https:", "第一章"} {
		if strings.Contains(first.HTML, s) {
			t.Fatal("unexpected content")
		}
	}
	data, err := json.Marshal(b)
	if err != nil || bytes.Contains(data, []byte(prose)) {
		t.Fatal("preview leaked content")
	}
}

func TestNCXAndFallback(t *testing.T) {
	f := fixture()
	f["O/book.opf"] = strings.NewReplacer(`version="3.0"`, `version="2.0"`, `properties="nav"`, "", "<spine>", `<spine toc="nav">`).Replace(f["O/book.opf"])
	f["O/nav.xhtml"] = `<ncx><navMap><navPoint><navLabel><text>冒頭</text></navLabel><content src="b.xhtml"/></navPoint></navMap></ncx>`
	b, err := parseFixture(t, f)
	if err != nil || len(b.Episodes) != 1 || b.Episodes[0].Title != "冒頭" {
		t.Fatal("NCX", err)
	}
	f["O/book.opf"] = strings.ReplaceAll(f["O/book.opf"], `toc="nav"`, "")
	f["O/b.xhtml"] = "<html><body><h1>冒頭</h1><p>" + strings.Repeat("文", 15000) + "</p><p>" + prose + "</p></body></html>"
	b, err = parseFixture(t, f)
	if err != nil || len(b.Episodes) != 2 || b.Episodes[1].Title != "冒頭（2）" || b.Episodes[0].Characters != 15000 || b.Episodes[0].Title != "冒頭" {
		t.Fatal("fallback", err)
	}
}

func TestReject(t *testing.T) {
	for name, change := range map[string]func(map[string]string){
		"unsafe":   func(f map[string]string) { f["../x"] = "" },
		"absolute": func(f map[string]string) { f["/x"] = "" },
		"fixed": func(f map[string]string) {
			f["O/book.opf"] = strings.ReplaceAll(f["O/book.opf"], "<metadata>", `<metadata><meta property="rendition:layout">pre-paginated</meta>`)
		},
		"encrypted": func(f map[string]string) { f["META-INF/encryption.xml"] = "<encryption><EncryptedData/></encryption>" },
		"entity": func(f map[string]string) {
			f["O/a.xhtml"] = `<!DOCTYPE html [<!ENTITY x SYSTEM "file:///x">]><html><body>&x;</body></html>`
		},
		"short": func(f map[string]string) { f["O/b.xhtml"] = "<html><body/></html>" },
	} {
		t.Run(name, func(t *testing.T) {
			f := fixture()
			change(f)
			if _, err := parseFixture(t, f); err == nil {
				t.Fatal("accepted invalid book")
			}
		})
	}
	for _, size := range []int64{0, MaxUpload + 1} {
		if _, err := Parse(bytes.NewReader(nil), size); err == nil {
			t.Fatal("invalid ZIP")
		}
	}
}

func TestFontObfuscationAndCalibre(t *testing.T) {
	f := fixture()
	f["META-INF/encryption.xml"] = `<encryption><EncryptedData><EncryptionMethod Algorithm="http://www.idpf.org/2008/embedding"/><CipherData><CipherReference URI="O/font.otf"/></CipherData></EncryptedData></encryption>`
	f["O/font.otf"] = "dummy"
	f["O/book.opf"] = strings.Replace(f["O/book.opf"], `<meta property="belongs-to-collection" id="s">全集</meta>`, `<meta name="calibre:series" content="合成"/><meta name="calibre:series_index" content="1.5"/>`, 1)
	b, err := parseFixture(t, f)
	if err != nil || b.Series != "合成" || b.Label != "1.5" {
		t.Fatal("font or calibre", err)
	}
}

func TestNoTOC(t *testing.T) {
	f := fixture()
	f["O/book.opf"] = strings.ReplaceAll(f["O/book.opf"], `properties="nav"`, "")
	f["O/b.xhtml"] = "<html><body><h1>始まり</h1><p>" + prose + "</p><h1>あとがき</h1><p>終わり</p></body></html>"
	b, err := parseFixture(t, f)
	if err != nil || len(b.Episodes) != 2 || b.Episodes[1].Kind != "afterword" {
		t.Fatal("heading fallback", err)
	}
}

func TestVolumeSuggestions(t *testing.T) {
	for title, want := range map[string]string{"試験 3": "3", "試験（３）": "３", "試験 第三巻": "三", "試験 上": "上", "試験（上）": "上"} {
		f := fixture()
		f["O/book.opf"] = strings.Replace(f["O/book.opf"], `<title>試験</title><meta property="belongs-to-collection" id="s">全集</meta>`, "<title>"+title+"</title>", 1)
		b, err := parseFixture(t, f)
		if err != nil || b.Series != "試験" || b.Label != want {
			t.Fatal(title, err)
		}
	}
}

func TestInvalidDocuments(t *testing.T) {
	for _, invalid := range []string{"", "<html/><html/>", "text<html/>", "<html><body>", strings.Repeat("<p>", 101) + strings.Repeat("</p>", 101)} {
		f := fixture()
		f["O/a.xhtml"] = invalid
		if _, err := parseFixture(t, f); err == nil {
			t.Fatal("accepted malformed document")
		}
	}
	for _, path := range []string{"mimetype", "O/book.opf", "O/b.xhtml"} {
		f := fixture()
		delete(f, path)
		if _, err := parseFixture(t, f); err == nil {
			t.Fatal("missing entry", path)
		}
	}
}

func TestHintsAndIgnoredMarkup(t *testing.T) {
	for title, want := range map[string]string{"登場人物": "frontmatter", "目次": "skip", "後書き": "afterword", "序章": "body"} {
		if kind(title) != want {
			t.Fatal(title)
		}
	}
	f := fixture()
	f["O/a.xhtml"] = `<html><body><p>続き<br/><a href="https://example.invalid/">注</a><style>bad</style></p><img src="../vector.svg" alt="代替"/></body></html>`
	f["vector.svg"] = "<svg/>"
	b, err := parseFixture(t, f)
	if err != nil || !strings.Contains(b.Episodes[1].HTML, "続き<br>注</p><p>代替</p>") {
		t.Fatal("normalization", err)
	}
}

func TestXHTMLEntitiesAndInlineAnchor(t *testing.T) {
	f := fixture()
	f["O/b.xhtml"] = `<html><body><p id="first">` + prose + `&hellip;&mdash;<ruby>空<span id="last"/><rt>そら</rt></ruby>終わり</p></body></html>`
	b, err := parseFixture(t, f)
	if err != nil || len(b.Episodes) != 2 {
		t.Fatal("inline anchor", err)
	}
	if b.Episodes[0].HTML != "<p>"+prose+"…—<ruby>空<rt>そら</rt></ruby></p>" || b.Episodes[1].HTML != "<p>終わり</p><p>続き</p>" {
		t.Fatal("unbalanced chapter boundary")
	}
}

func TestAmbiguousVolumeSuffix(t *testing.T) {
	for _, title := range []string{"城下", "1984", "天上天下"} {
		if volumeSuffix.MatchString(title) {
			t.Errorf("unexpected volume for %s", title)
		}
	}
}

func TestDeclaredCovers(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		files := fixture()
		prop := `properties="cover-image"`
		if legacy {
			files["O/book.opf"] = strings.Replace(files["O/book.opf"], "<metadata>", `<metadata><meta name="cover" content="cover"/>`, 1)
			prop = ""
		}
		files["O/book.opf"] = strings.Replace(files["O/book.opf"], "<manifest>", `<manifest><item id="cover" href="cover.jpg" `+prop+`/>`, 1)
		files["O/cover.jpg"] = "GIF89aSyntheticCover"
		book, err := parseFixture(t, files)
		if err != nil || book.Cover == "" || string(book.Images[book.Cover]) != files["O/cover.jpg"] {
			t.Fatal("cover", err)
		}
	}
}

func TestInlineAnnotations(t *testing.T) {
	f := fixture()
	f["O/style.css"] = ".special { -epub-text-emphasis: filled dot; color:red }"
	f["O/b.xhtml"] = `<html xmlns:epub="urn:test"><head><link rel="stylesheet" href="style.css"/></head><body><p>` + prose + `<span class="special">目印</span><span style="-webkit-text-emphasis: sesame">強調</span><img class="gaiji" src="../pic.bin" alt="星"/><a epub:type="noteref" href="a.xhtml#note">※</a><a role="doc-noteref" href="#missing">未解決</a></p></body></html>`
	f["O/a.xhtml"] = `<html><body><aside id="note"><p>説明 &amp; 補足<script>bad</script><a role="doc-backlink">戻る</a></p></aside></body></html>`
	b, err := parseFixture(t, f)
	if err != nil {
		t.Fatal(err)
	}
	body := b.Episodes[0].HTML
	for _, part := range []string{"reader-em-dot", "reader-em-sesame", "reader-gaiji", `title="説明 &amp; 補足">※`, "未解決"} {
		if !strings.Contains(body, part) {
			t.Fatal(body)
		}
	}
	if len(b.Episodes) != 1 || strings.Count(body, "説明") != 1 || strings.Contains(body, "bad") || strings.Contains(body, "戻る") {
		t.Fatal(body)
	}
}

func TestWarningsGroupByFeature(t *testing.T) {
	f := fixture()
	f["O/b.xhtml"] = `<html><body><p>` + prose + `</p><table><tr><td>一</td></tr></table><audio/><img src="secret.svg"/><a href="https://example.invalid/private">リンク</a></body></html>`
	f["O/a.xhtml"] = `<html><body><table><tr><td>二</td></tr></table><math>x</math></body></html>`
	b, err := parseFixture(t, f)
	if err != nil {
		t.Fatal(err)
	}
	warnings := strings.Join(b.Warnings, " ")
	if len(b.Warnings) != 5 || !strings.Contains(warnings, "2件・最初は b.xhtml") || strings.Contains(warnings, "private") || strings.Contains(warnings, "secret") {
		t.Fatal(warnings)
	}
}

func TestNoteOutsideSpine(t *testing.T) {
	f := fixture()
	f["O/book.opf"] = strings.Replace(f["O/book.opf"], "</manifest>", `<item id="n" href="notes.xhtml" media-type="application/xhtml+xml"/></manifest>`, 1)
	f["O/b.xhtml"] = `<html><body><p>` + prose + `<a role="doc-noteref" href="notes.xhtml#n">＊</a><a role="doc-noteref" href="notes.xhtml#m">※</a></p></body></html>`
	f["O/notes.xhtml"] = `<html><body><aside id="n">注釈一</aside><aside id="m">注釈二</aside><p>含めない</p></body></html>`
	b, err := parseFixture(t, f)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Episodes) != 1 || len(b.Warnings) != 0 || !strings.Contains(b.Episodes[0].HTML, `title="注釈一"`) || !strings.Contains(b.Episodes[0].HTML, `title="注釈二"`) || strings.Contains(b.Episodes[0].HTML, "含めない") {
		t.Fatal(b)
	}
}

func TestDecorationsAndLayoutWarnings(t *testing.T) {
	f := fixture()
	f["O/b.xhtml"] = `<html><head><style>/* Test */ p.c { text-align: center } .unused { text-indent:2em } .end { text-align:end } .test {font-weight:700;text-decoration:underline; text-emphasis: sesame}</style></head><body><p class="c">` + prose + `<span class="test">複合</span><b>太</b><u>線</u></p><p style="text-indent: 2em">字下げ</p><div class="end">末尾</div><p style="text-indent:0em">通常</p></body></html>`
	b, err := parseFixture(t, f)
	if err != nil {
		t.Fatal(err)
	}
	body := b.Episodes[0].HTML
	for _, value := range []string{`class="reader-bold">太`, `class="reader-underline">線`, `class="reader-em-sesame reader-bold reader-underline">複合`} {
		if !strings.Contains(body, value) {
			t.Fatal(body)
		}
	}
	if len(b.Warnings) != 3 || strings.Count(strings.Join(b.Warnings, ""), "1件") != 3 {
		t.Fatal(b.Warnings)
	}
}

func TestInlineStyleInheritanceAndSceneBreak(t *testing.T) {
	f := fixture()
	f["O/style.css"] = `@charset "UTF-8"; @import url("more.css"); .heavy {font-weight:bold}`
	f["O/b.xhtml"] = `<html><head><link rel="stylesheet" href="style.css"/></head><body><div class="heavy"><p>前<span style="font-weight: normal">通常</span>後</p><hr/><p><img src="../pic.bin"/></p></div><p><span class="em-sesame-open">白</span><span style="text-emphasis:open circle">丸</span>` + prose + `</p></body></html>`
	b, err := parseFixture(t, f)
	if err != nil {
		t.Fatal(err)
	}
	body := b.Episodes[0].HTML
	for _, value := range []string{`<span class="reader-bold">前</span>通常<span class="reader-bold">後</span>`, `</p><hr class="reader-scene-break"><p><img src="`, `class="reader-em-sesame-open">白`, `class="reader-em-dot-open">丸`} {
		if !strings.Contains(body, value) {
			t.Fatal(body)
		}
	}
	if len(b.Warnings) != 1 || !strings.Contains(b.Warnings[0], "@import") {
		t.Fatal(b.Warnings)
	}
}

func TestNoteParagraphAnchor(t *testing.T) {
	f := fixture()
	f["O/b.xhtml"] = `<html><body><p>` + prose + `<a role="doc-noteref" href="a.xhtml#n">※1</a><a role="doc-noteref" href="a.xhtml#m">※2</a></p></body></html>`
	f["O/a.xhtml"] = `<html><body><p role="doc-footnote"><a id="n">※1</a>　説明一</p><p role="doc-footnote"><span id="m"/>説明二</p></body></html>`
	b, err := parseFixture(t, f)
	if err != nil {
		t.Fatal(err)
	}
	body := b.Episodes[0].HTML
	if !strings.Contains(body, `title="※1　説明一"`) || !strings.Contains(body, `title="説明二"`) || strings.Count(body, "説明") != 2 {
		t.Fatal(body)
	}
}

func TestGaijiVariantsAndStyledRuby(t *testing.T) {
	f := fixture()
	f["O/b.xhtml"] = `<html><head><style>rt {font-weight:bold}</style></head><body><p>` + prose + `<ruby>星<rt>ほし</rt></ruby><img src="../pic.bin" class="small gaiji-line" alt="星"/></p><p>前<img src="../pic.bin" alt="未判定"/>後</p><p><img src="../pic.bin"/></p></body></html>`
	b, err := parseFixture(t, f)
	if err != nil {
		t.Fatal(err)
	}
	body := b.Episodes[0].HTML
	if !strings.Contains(body, `<ruby>星<rt>ほし</rt></ruby>`) || strings.Count(body, "reader-gaiji") != 1 || !strings.Contains(body, `alt="星" class="reader-gaiji"`) {
		t.Fatal(body)
	}
	if len(b.Warnings) != 1 || !strings.Contains(b.Warnings[0], "外字指定") || !strings.Contains(b.Warnings[0], "1件・最初は b.xhtml") {
		t.Fatal(b.Warnings)
	}
}

func TestChapterTitleIgnoresRubyAndHeadingSpacing(t *testing.T) {
	f := fixture()
	f["O/nav.xhtml"] = `<html><nav type="toc"><a href="b.xhtml#first">第一章　<ruby>峠<rt>とうげ</rt></ruby>の宿</a></nav></html>`
	f["O/b.xhtml"] = `<html><body><h1 id="first">第一章<br/><ruby>峠<rp>（</rp><rt>とうげ</rt><rp>）</rp></ruby>の宿</h1><h3>別の見出し</h3><p>` + prose + `</p></body></html>`
	b, err := parseFixture(t, f)
	if err != nil {
		t.Fatal(err)
	}
	if ep := b.Episodes[0]; ep.Title != "第一章　峠の宿" || strings.Contains(ep.HTML, "峠") || !strings.Contains(ep.HTML, "別の見出し") {
		t.Fatal(ep)
	}
	f["O/nav.xhtml"] = "<html/>"
	b, err = parseFixture(t, f)
	if err != nil || b.Episodes[0].Title != "第一章 峠の宿" {
		t.Fatal(b, err)
	}
}

func TestLocalCSSImports(t *testing.T) {
	f := fixture()
	f["O/b.xhtml"] = `<html><head><style>@import "styles/main.css";</style></head><body><p class="custom">` + prose + `</p></body></html>`
	f["O/styles/main.css"] = `@charset "UTF-8"; @import url( '../shared/base.css' ); @import url(line.css); .custom {text-emphasis:none}`
	f["O/styles/line.css"] = `.custom {text-decoration:underline}`
	f["O/shared/base.css"] = `.custom {font-weight:bold;text-emphasis:dot}`
	b, err := parseFixture(t, f)
	if err != nil || len(b.Warnings) != 0 || !strings.Contains(b.Episodes[0].HTML, `class="reader-bold reader-underline"`) {
		t.Fatal(b, err)
	}
	f["O/shared/base.css"] = `@import '../styles/main.css'; @import "https://example.invalid/x.css"; @import url(../../../bad.css); @import "print.css" print; .custom {font-weight:bold}`
	b, err = parseFixture(t, f)
	if err != nil {
		t.Fatal(err)
	}
	warnings := strings.Join(b.Warnings, " ")
	if !strings.Contains(warnings, "循環") || !strings.Contains(warnings, "2件") || !strings.Contains(warnings, "条件付き") || strings.Contains(warnings, "example.invalid") || !strings.Contains(b.Episodes[0].HTML, "reader-bold reader-underline") {
		t.Fatal(b)
	}
	f["O/shared/base.css"] = strings.Repeat(`@import "../styles/line.css";`, maxSheets)
	b, err = parseFixture(t, f)
	if err != nil || len(b.Warnings) != 1 || !strings.Contains(b.Warnings[0], "33件目") {
		t.Fatal(b, err)
	}
}

func TestDividerDoesNotShiftChapterNumbers(t *testing.T) {
	for _, tc := range []struct{ name, heading, expected string }{
		{"line break", "第一部<br/>旅", "第一部　旅|第一章|第二章|奥付"},
		{"ruby", "第一部　<ruby>旅<rt>たび</rt></ruby>", "第一部　旅|第一章|第二章|奥付"},
		{"blank only", "第一部　旅", "第一章|第二章|奥付"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := fixture()
			f["O/nav.xhtml"] = `<html><nav type="toc"><a href="b.xhtml#part">第一部　旅</a><a href="b.xhtml#one">第一章</a><a href="b.xhtml#two">第二章</a><a href="b.xhtml#end">奥付</a></nav></html>`
			f["O/b.xhtml"] = `<html><body><h1 id="part">` + tc.heading + `</h1><p>　</p><h2 id="one">第一章</h2><p>` + prose + `</p><h2 id="two">第二章</h2><p>` + prose + `</p><p id="end">発行</p></body></html>`
			b, err := parseFixture(t, f)
			if err != nil {
				t.Fatal(err)
			}
			var titles []string
			for _, ep := range b.Episodes {
				titles = append(titles, ep.Title)
			}
			if strings.Join(titles, "|") != tc.expected {
				t.Fatal(titles)
			}
		})
	}
}
