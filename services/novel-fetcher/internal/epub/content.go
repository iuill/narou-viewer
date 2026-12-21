package epub

import (
	"crypto/sha256"
	"fmt"
	"html"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

type splitter struct {
	preview             bool
	book                *Book
	archive             *archive
	titles              map[target]string
	file, title         string
	part                int
	inlineDepth         int
	pendingTitle        string
	paragraph, content  strings.Builder
	chars, count, total int
	err                 error
	images              map[string]string
}

func kind(title string) string {
	switch {
	case strings.Contains(title, "あとがき"), strings.Contains(title, "後書き"), title == "解説":
		return "afterword"
	case title == "口絵", title == "人物紹介", title == "登場人物", title == "あらすじ", title == "表紙":
		return "frontmatter"
	case title == "奥付", title == "広告", title == "目次":
		return "skip"
	}
	return "body"
}

func (s *splitter) flush() {
	p := strings.TrimSpace(s.paragraph.String())
	s.paragraph.Reset()
	if p != "" {
		sceneBreak := strings.Trim(p, "＊*◇◆　 ") == ""
		if s.count > 0 && (s.count+s.chars > 15000 || (sceneBreak && s.count >= 12000)) {
			s.emit()
		}
		s.content.WriteString("<p>" + p + "</p>")
		s.count += s.chars
	}
	s.chars = 0
}

func (s *splitter) emit() {
	if s.content.Len() == 0 {
		return
	}
	title := s.title
	if title == "" {
		title = s.book.Title
	}
	episodeKind := kind(title)
	s.part++
	if s.part > 1 {
		title += "（" + strconv.Itoa(s.part) + "）"
	}
	episode := Episode{Title: title, Kind: episodeKind, Characters: s.count}
	if !s.preview {
		episode.HTML = s.content.String()
	}
	s.book.Episodes = append(s.book.Episodes, episode)
	if episodeKind == "body" {
		s.total += s.count
	}
	s.content.Reset()
	s.count = 0
}

func (s *splitter) finish() { s.flush(); s.emit() }
func (s *splitter) start(title string) {
	if title != "" {
		s.finish()
		s.title = title
		s.part = 0
	}
}

func (s *splitter) image(n *node) {
	ref := n.attr("src")
	if n.tag == "image" {
		ref = n.attr("href")
	}
	name, _ := resolve(s.file, ref)
	src := s.imageSource(name)
	alt := html.EscapeString(n.attr("alt"))
	if src == "" {
		s.book.warn("外部画像・未対応形式・参照切れの画像を省略しました")
		s.paragraph.WriteString(alt)
		return
	}
	s.paragraph.WriteString(`<img src="` + src + `" alt="` + alt + `">`)
}

func (s *splitter) visit(n *node) {
	if s.err != nil {
		return
	}
	switch n.tag {
	case "script", "style", "iframe", "object", "nav", "audio", "video", "rp":
		return
	case "":
		s.paragraph.WriteString(html.EscapeString(n.data))
		s.chars += utf8.RuneCountInString(strings.TrimSpace(n.data))
		return
	}
	if id := n.attr("id"); id != "" {
		if title := s.titles[target{s.file, id}]; title != "" {
			if s.inlineDepth == 0 {
				s.start(title)
			} else {
				// Keep ruby and vertical text intact when a TOC anchor is nested inside.
				s.pendingTitle = title
			}
		}
	}
	open, close := "", ""
	switch n.tag {
	case "img", "image":
		s.image(n)
		return
	case "br":
		s.paragraph.WriteString("<br>")
		return
	case "ruby", "rt":
		open = "<" + n.tag + ">"
		close = "</" + n.tag + ">"
	case "span":
		classes := strings.Fields(n.attr("class"))
		if slices.Contains(classes, "tcy") || slices.Contains(classes, "vertical-composition") || strings.Contains(n.attr("style"), "text-combine-upright: all") {
			open = `<span class="reader-tcy">`
			close = "</span>"
		}
	case "h1", "h2", "h3", "h4", "h5", "h6":
		s.flush()
		title := n.text()
		if len(s.titles) == 0 && title != "" && (n.tag == "h1" || n.tag == "h2") {
			s.start(title)
			return
		}
		if title != "" && s.count == 0 && (s.title == "" || title == s.title) {
			s.title = title
			return
		}
		if s.count >= 12000 {
			s.emit()
		}
		defer s.flush()
	case "p", "section", "div", "li", "tr", "body", "blockquote":
		s.flush()
		defer s.flush()
	}
	if open != "" {
		s.inlineDepth++
	}
	s.paragraph.WriteString(open)
	for _, child := range n.children {
		s.visit(child)
	}
	s.paragraph.WriteString(close)
	if close != "" {
		s.inlineDepth--
		if s.inlineDepth == 0 && s.pendingTitle != "" {
			s.start(s.pendingTitle)
			s.pendingTitle = ""
		}
	}
}

func (s *splitter) imageSource(name string) string {
	if s.images == nil {
		s.images = map[string]string{}
	}
	src, ok := s.images[name]
	if !ok && s.archive.files[name] != nil {
		data, err := s.archive.imageData(name, s.preview)
		if err != nil {
			s.err = err
			return ""
		}
		ext := map[string]string{"image/png": "png", "image/jpeg": "jpg", "image/gif": "gif", "image/webp": "webp"}[http.DetectContentType(data)]
		if ext != "" {
			src = fmt.Sprintf("%x.%s", sha256.Sum256(data), ext)
			if !s.preview {
				s.book.Images[src] = data
			}
		}
		s.images[name] = src
	}
	return src
}
