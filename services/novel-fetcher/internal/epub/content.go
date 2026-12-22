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
	notes    map[*node]string
	css      map[string]parsedCSS
	styles   []styleSheet
	warnings []warning

	preview             bool
	book                *Book
	archive             *archive
	titles              map[target]heading
	file                string
	title, pendingTitle heading
	part                int
	inlineDepth         int
	divider             string
	hasContent          bool
	paragraph, content  strings.Builder
	chars, count, total int
	illustrations       int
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
	p := strings.Trim(s.paragraph.String(), " \t\r\n")
	s.paragraph.Reset()
	if s.chars > 0 {
		for range s.illustrations {
			s.warn("文字と同じ段落にある外字指定のない画像は、挿絵として表示します")
		}
	}
	s.illustrations = 0
	if p != "" {
		sceneBreak := s.chars > 0 && strings.Trim(p, "＊*◇◆　 ") == ""
		if s.count > 0 && (s.count+s.chars > 15000 || (sceneBreak && s.count >= 12000)) {
			s.emit()
		}
		s.hasContent = s.hasContent || strings.TrimSpace(p) != ""
		s.content.WriteString("<p>" + p + "</p>")
		s.count += s.chars
	}
	s.chars = 0
}

func (s *splitter) emit() {
	// Blank paragraphs are meaningful inside a chapter, but cannot start one.
	if !s.hasContent {
		s.content.Reset()
		if s.divider == "" {
			return
		}
		s.content.WriteString("<p>" + html.EscapeString(s.divider) + "</p>")
		s.count = utf8.RuneCountInString(s.divider)
	}
	s.divider = ""
	s.hasContent = false
	title := s.title.label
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
func (s *splitter) start(title heading) {
	if title.label != "" {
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
		s.warnImage(name)
		s.paragraph.WriteString(alt)
		return
	}
	class := ""
	for _, c := range strings.Fields(n.attr("class")) {
		if strings.HasPrefix(c, "gaiji") || c == "inline-gaiji" || c == "glyph" {
			class = ` class="reader-gaiji"`
			break
		}
	}
	if class == "" {
		s.illustrations++
	}
	s.paragraph.WriteString(`<img src="` + src + `" alt="` + alt + `"` + class + `>`)
}

func (s *splitter) visit(n *node, inherited bookStyle) {
	if s.err != nil {
		return
	}
	switch n.tag {
	case "script", "iframe", "object", "audio", "video", "canvas":
		s.warn("「" + n.tag + "」の内容は省略します")
		return
	case "style", "nav", "rp":
		return
	case "":
		text := html.EscapeString(n.data)
		if class := inherited.classes(); class != "" && strings.TrimSpace(n.data) != "" {
			text = `<span class="` + class + `">` + text + "</span>"
		}
		s.paragraph.WriteString(text)
		s.chars += utf8.RuneCountInString(strings.TrimSpace(n.data))
		return
	}
	if note, ok := s.notes[n]; ok {
		if note != "" {
			label := noteText(n)
			if label == "" {
				label = "注"
			}
			s.paragraph.WriteString(`<span class="reader-note" title="` + note + `">` + html.EscapeString(label) + `</span>`)
			s.chars += utf8.RuneCountInString(label)
		}
		return
	}
	inherited.apply(s.styleFor(n))
	switch n.tag {
	case "a":
		if noteRef(n) {
			s.warn("参照先を確認できない脚注はリンク文字だけを表示します")
		} else if n.attr("href") != "" {
			s.warn("脚注以外のリンクは文字だけを表示します")
		}
	case "table":
		s.warn("表はセルの配置を保たず、行ごとに表示します")
	case "math":
		s.warn("数式（MathML）は文字だけを表示します")
	case "svg":
		if n.child("image").tag == "" {
			s.warn("SVG の図形は表示できません")
		}
	case "ol", "ul":
		s.warn("リストの自動番号や箇条書き記号は省略します")
	}
	if id := n.attr("id"); id != "" {
		if title := s.titles[target{s.file, id}]; title.label != "" {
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
	case "hr":
		s.flush()
		s.hasContent = true
		s.content.WriteString(`<hr class="reader-scene-break">`)
		return
	case "br":
		s.paragraph.WriteString("<br>")
		return
	case "ruby", "rt":
		// The reader recognizes only direct rt children of ruby.
		if n.tag == "rt" {
			inherited = bookStyle{}
		}
		open = "<" + n.tag + ">"
		close = "</" + n.tag + ">"
	case "span", "em", "strong":
		classes := strings.Fields(n.attr("class"))
		if slices.Contains(classes, "tcy") || slices.Contains(classes, "vertical-composition") || strings.Contains(n.attr("style"), "text-combine-upright: all") {
			open = `<span class="reader-tcy">`
			close = "</span>"
		}
	case "h1", "h2", "h3", "h4", "h5", "h6":
		s.flush()
		title := chapterTitle(n)
		if len(s.titles) == 0 && title.label != "" && (n.tag == "h1" || n.tag == "h2") {
			s.start(title)
			return
		}
		if title.label != "" && s.count == 0 {
			if s.title.label == "" {
				s.title = title
				return
			}
			if SameChapterTitle(title.label, s.title.label) {
				// Restore only dividers that used to be emitted before ruby/spacing normalization.
				if title.original != s.title.original {
					s.divider = title.label
				}
				return
			}
		}
		if s.count >= 12000 {
			s.emit()
		}
		defer s.flush()
	case "p", "aside", "section", "div", "li", "tr", "body", "blockquote":
		s.flush()
		defer s.flush()
	}
	// Keep ruby and tcy atomic. Other styles are emitted on text leaves so
	// descendants can reset inherited styles and illustrations stay unwrapped.
	if open != "" {
		if class := inherited.classes(); class != "" {
			inherited = bookStyle{}
			open = `<span class="` + class + `">` + open
			close += "</span>"
		}
	}
	if open != "" {
		s.inlineDepth++
	}
	s.paragraph.WriteString(open)
	for _, child := range n.children {
		s.visit(child, inherited)
	}
	s.paragraph.WriteString(close)
	if close != "" {
		s.inlineDepth--
		if s.inlineDepth == 0 && s.pendingTitle.label != "" {
			s.start(s.pendingTitle)
			s.pendingTitle = heading{}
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
