package epub

import (
	"errors"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"
)

type Book struct {
	Cover      string            `json:"-"`
	Title      string            `json:"title"`
	Author     string            `json:"author"`
	Identifier string            `json:"identifier"`
	Series     string            `json:"series"`
	Label      string            `json:"label"`
	Date       string            `json:"date"`
	Episodes   []Episode         `json:"episodes"`
	Warnings   []string          `json:"warnings"`
	Images     map[string][]byte `json:"-"`
}

type Episode struct {
	Title      string `json:"title"`
	Kind       string `json:"kind"`
	Characters int    `json:"characters"`
	HTML       string `json:"-"`
}

func (a *archive) checkEncryption() error {
	if a.files["META-INF/encryption.xml"] == nil {
		return nil
	}
	doc, err := a.document("META-INF/encryption.xml")
	if err != nil {
		return err
	}
	found := false
	doc.walk(func(n *node) {
		if n.tag != "EncryptedData" {
			return
		}
		found = true
		algo := n.child("EncryptionMethod").attr("Algorithm")
		ref, _ := resolve("", n.child("CipherData").child("CipherReference").attr("URI"))
		font := slices.Contains([]string{".ttf", ".otf", ".woff", ".woff2"}, strings.ToLower(path.Ext(ref)))
		if !font || (algo != "http://www.idpf.org/2008/embedding" && algo != "http://ns.adobe.com/pdf/enc#RC") {
			err = errors.New("暗号化された EPUB は取り込めません")
		}
	})
	if !found {
		return errors.New("暗号化情報を確認できません")
	}
	return err
}

// A suffix is only a preview suggestion. It never controls release order.
var volumeSuffix = regexp.MustCompile(`^(.+?)(?:[　 ]*[（(]([0-9０-９.．]+|上|中|下)[）)]|[　 ]*第?([0-9０-９一二三四五六七八九十百.．]+)巻|[　 ]+([0-9０-９]+|上|中|下))$`)

func metadata(pkg *node) (*Book, error) {
	m := pkg.child("metadata")
	b := &Book{Title: m.child("title").text(), Author: m.child("creator").text(), Date: m.child("date").text(), Identifier: m.child("identifier").text(), Images: map[string][]byte{}}
	if b.Author == "" {
		b.Author = "著者不明"
	}
	if b.Title == "" {
		return nil, errors.New("書名がありません")
	}
	collection := ""
	for _, n := range m.children {
		if n.tag == "identifier" && n.attr("id") == pkg.attr("unique-identifier") {
			b.Identifier = n.text()
		}
		if n.tag != "meta" {
			continue
		}
		switch n.attr("name") {
		case "calibre:series":
			b.Series = n.attr("content")
		case "calibre:series_index":
			b.Label = n.attr("content")
		case "fixed-layout":
			if n.attr("content") == "true" {
				return nil, errFixed
			}
		}
		switch n.attr("property") {
		case "rendition:layout":
			if n.text() == "pre-paginated" {
				return nil, errFixed
			}
		case "belongs-to-collection":
			b.Series = n.text()
			collection = n.attr("id")
		}
	}
	for _, n := range m.children {
		if collection != "" && n.attr("property") == "group-position" && n.attr("refines") == "#"+collection {
			b.Label = n.text()
		}
	}
	if match := volumeSuffix.FindStringSubmatch(b.Title); match != nil {
		if b.Series == "" {
			b.Series = strings.TrimSpace(match[1])
		}
		if b.Label == "" {
			b.Label = match[2] + match[3] + match[4]
		}
	}
	return b, nil
}

var errFixed = errors.New("固定レイアウトの EPUB は取り込めません")

type target struct{ file, id string }

type heading struct {
	label string
	// The pre-normalization title determines whether older imports kept a divider as a chapter.
	original string
}

func SameChapterTitle(a, b string) bool {
	return strings.Join(strings.Fields(a), "") == strings.Join(strings.Fields(b), "")
}

func chapterTitle(n *node) heading {
	// Keep the base text of ruby and use spaces for line breaks in headings.
	return heading{label: strings.ReplaceAll(noteText(n), "\n", " "), original: n.text()}
}

func (a *archive) toc(name string) (map[target]heading, error) {
	titles := map[target]heading{}
	if name == "" {
		return titles, nil
	}
	doc, err := a.document(name)
	if err != nil {
		return nil, err
	}
	add := func(ref string, title heading) {
		file, id := resolve(name, ref)
		key := target{file, id}
		if ref != "" && file != "" && titles[key].label == "" {
			titles[key] = title
		}
	}
	doc.walk(func(n *node) {
		if n.tag == "navPoint" {
			add(n.child("content").attr("src"), chapterTitle(n.child("navLabel")))
		}
		if n.tag == "nav" && slices.Contains(strings.Fields(n.attr("type")), "toc") {
			n.walk(func(link *node) {
				if link.tag == "a" {
					add(link.attr("href"), chapterTitle(link))
				}
			})
		}
	})
	return titles, nil
}

// Parse returns a preview and normalized content. It never fetches remote resources.
func Parse(r io.ReaderAt, size int64) (*Book, error) {
	return parse(r, size, false)
}

// Preview reads only the image signatures and discards normalized bodies.
func Preview(r io.ReaderAt, size int64) (*Book, error) {
	return parse(r, size, true)
}

func parse(r io.ReaderAt, size int64, preview bool) (*Book, error) {
	a, err := open(r, size)
	if err != nil {
		return nil, err
	}
	if err = a.checkEncryption(); err != nil {
		return nil, err
	}
	container, err := a.document("META-INF/container.xml")
	if err != nil {
		return nil, err
	}
	opf := container.child("rootfiles").child("rootfile").attr("full-path")
	pkg, err := a.document(opf)
	if err != nil {
		return nil, err
	}
	b, err := metadata(pkg)
	if err != nil {
		return nil, err
	}
	spine := pkg.child("spine")
	files := map[string]string{}
	xhtml := map[string]bool{}
	nav, cover, coverID := "", "", ""
	for _, meta := range pkg.child("metadata").children {
		if meta.tag == "meta" && meta.attr("name") == "cover" {
			coverID = meta.attr("content")
		}
	}
	for _, item := range pkg.child("manifest").children {
		if item.tag != "item" {
			continue
		}
		name, _ := resolve(opf, item.attr("href"))
		files[item.attr("id")] = name
		if item.attr("media-type") == "application/xhtml+xml" {
			xhtml[name] = true
		}
		if slices.Contains(strings.Fields(item.attr("properties")), "cover-image") {
			cover = name
		}
		if slices.Contains(strings.Fields(item.attr("properties")), "nav") {
			nav = name
		}
	}
	tocFile := nav
	if tocFile == "" {
		tocFile = files[spine.attr("toc")]
	}
	titles, err := a.toc(tocFile)
	if err != nil {
		return nil, err
	}
	s := splitter{preview: preview, book: b, archive: a, titles: titles, css: map[string]parsedCSS{}}
	if cover == "" && coverID != "" {
		cover = files[coverID]
	}
	if !preview && cover != "" {
		b.Cover = s.imageSource(cover)
		if s.err != nil {
			return nil, s.err
		}
	}
	bodies := map[string]*node{}
	heads := map[string]*node{}
	var order []string
	for _, item := range spine.children {
		if item.tag != "itemref" {
			continue
		}
		if slices.Contains(strings.Fields(item.attr("properties")), "rendition:layout-pre-paginated") {
			return nil, errFixed
		}
		name := files[item.attr("idref")]
		if name == "" || bodies[name] != nil {
			return nil, errors.New("spine の参照が不正です")
		}

		doc, err := a.document(name)
		if err != nil {
			return nil, err
		}
		body := doc.child("body")
		if body.tag == "" {
			return nil, errors.New("XHTML の本文がありません")
		}
		order = append(order, name)
		bodies[name] = body
		heads[name] = doc.child("head")
	}
	s.indexNotes(order, bodies, xhtml)
	if s.err != nil {
		return nil, s.err
	}
	for _, name := range order {
		body := bodies[name]
		delete(bodies, name)
		s.file = name
		s.loadStyles(heads[name])
		s.start(titles[target{name, ""}])
		s.visit(body, bookStyle{})
		if s.err != nil {
			return nil, s.err
		}
	}
	s.finish()
	s.reportWarnings()
	for _, episode := range b.Episodes {
		if len(episode.Title) > 4096 {
			return nil, errors.New("章題が長すぎます")
		}
	}
	if len(b.Episodes) > 9999 {
		return nil, errors.New("章数が 9999 を超えています")
	}
	if s.total < 20 {
		return nil, errors.New("本文の文字が少なすぎます")
	}
	return b, nil
}
