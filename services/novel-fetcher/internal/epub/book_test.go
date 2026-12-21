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

func TestPreview(t *testing.T) {
	b, err := parseFixture(t, fixture())
	if err != nil {
		t.Fatal(err)
	}
	if b.Series != "全集" || b.Label != "2.2.1" || b.Author != "著者不明" || len(b.Images) != 1 || len(b.Warnings) != 1 || len(b.Episodes) != 2 {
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
