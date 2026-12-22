package epub

import (
	"regexp"
	"slices"
	"strings"
)

const maxSheets = 32

type parsedCSS struct {
	imports []string
	rules   styleSheet
}

func (s *splitter) loadStyles(head *node) {
	s.styles = nil
	// Bound traversal per XHTML, including repeated imports and failed references.
	remaining := maxSheets
	active := map[string]bool{}
	var load func(base, ref string, inline *node)
	load = func(base, ref string, inline *node) {
		if remaining == 0 {
			s.warn("33件目以降のスタイルシートは読み込みません")
			remaining--
			return
		}
		remaining--
		file := base
		var sheet parsedCSS
		if inline != nil {
			sheet = s.parseStyles(inline.text())
		} else {
			file, _ = resolve(base, ref)
			f := s.archive.files[file]
			if ref == "" || f == nil || f.Mode().IsDir() || f.UncompressedSize64 > 1<<20 {
				s.warn("参照できない、または 1 MiB を超える CSS（@import を含む）は読み込みません")
				return
			}
			if active[file] {
				s.warn("CSS の @import が循環しているため、その参照を省略します")
				return
			}
			var ok bool
			sheet, ok = s.css[file]
			if !ok {
				data, err := s.archive.read(file)
				if err != nil {
					s.err = err
					return
				}
				sheet = s.parseStyles(string(data))
				s.css[file] = sheet
			}
		}
		active[file] = true
		for _, child := range sheet.imports {
			if remaining < 0 || s.err != nil {
				break
			}
			load(file, child, nil)
		}
		delete(active, file)
		s.styles = append(s.styles, sheet.rules)
	}
	for _, n := range head.children {
		if remaining < 0 || s.err != nil {
			break
		}
		if n.tag == "style" {
			load(s.file, "", n)
		}
		if n.tag == "link" && slices.Contains(strings.Fields(n.attr("rel")), "stylesheet") {
			load(s.file, n.attr("href"), nil)
		}
	}
}

// Only unconditional archive-local imports and known declarations are used.
var cssImport = regexp.MustCompile(`(?i)^@import\s*(?:"([^"]+)"|'([^']+)'|url\(\s*(?:"([^"]+)"|'([^']+)'|([^\s"'()]+))\s*\))\s*;$`)
var cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
var cssDirective = regexp.MustCompile(`(?i)@(charset|import)\b[^;{}]*;`)
var classRule = regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`)
var classSelector = regexp.MustCompile(`^(?:[a-zA-Z][\w-]*)?(?:\.[\w-]+)?$`)
var indentClass = regexp.MustCompile(`^(?:jisage|indent|m-start|start)-[1-9]`)
var zeroLength = regexp.MustCompile(`^0(?:\.0+)?(?:[a-z]+|%)?$`)

type styleSheet map[string]bookStyle
type bookStyle struct {
	mark, weight, line, align string
	indent                    bool
}

func (s *bookStyle) apply(v bookStyle) {
	if v.mark != "" {
		s.mark = v.mark
	}
	if v.weight != "" {
		s.weight = v.weight
	}
	if v.line != "" {
		s.line = v.line
	}
	if v.align != "" {
		s.align = v.align
	}
	s.indent = s.indent || v.indent
}

func declarations(css string) bookStyle {
	var style bookStyle
	for _, pair := range strings.Split(strings.ToLower(css), ";") {
		key, value, ok := strings.Cut(pair, ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(value), "!important"))
		key = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(key), "-webkit-"), "-epub-")
		switch key {
		case "text-emphasis", "text-emphasis-style":
			fields := strings.Fields(value)
			switch {
			case slices.Contains(fields, "none"):
				style.mark = "none"
			case slices.Contains(fields, "dot") || slices.Contains(fields, "circle"):
				style.mark = "dot"
			default:
				style.mark = "sesame"
			}
			if style.mark != "none" && slices.Contains(fields, "open") {
				style.mark += "-open"
			}
		case "font-weight":
			style.weight = value
		case "text-decoration", "text-decoration-line":
			style.line = "none"
			if slices.Contains(strings.Fields(value), "underline") {
				style.line = "underline"
			}
		case "text-align":
			style.align = value
		case "text-indent", "padding-inline-start", "margin-inline-start", "margin-start", "padding-start":
			style.indent = value != "" && !zeroLength.MatchString(value)
		}
	}
	return style
}

func (s *splitter) parseStyles(css string) parsedCSS {
	var imports []string
	css = cssComment.ReplaceAllString(strings.TrimPrefix(css, "\uFEFF"), "")
	css = cssDirective.ReplaceAllStringFunc(css, func(directive string) string {
		if strings.HasPrefix(strings.ToLower(directive), "@import") {
			if match := cssImport.FindStringSubmatch(directive); match == nil {
				s.warn("条件付きまたは未対応の CSS @import は読み込みません")
			} else if len(imports) < maxSheets {
				imports = append(imports, strings.Join(match[1:], ""))
			}
		}
		return ""
	})
	styles := styleSheet{}
	for _, rule := range classRule.FindAllStringSubmatch(css, -1) {
		value := declarations(rule[2])
		if value == (bookStyle{}) {
			continue
		}
		for _, selector := range strings.Split(rule[1], ",") {
			key := strings.TrimSpace(selector)
			if key != "" && classSelector.MatchString(key) {
				old := styles[key]
				old.apply(value)
				styles[key] = old
			}
		}
	}
	return parsedCSS{imports: imports, rules: styles}
}

func (s *splitter) styleFor(n *node) bookStyle {
	var style bookStyle
	switch n.tag {
	case "b", "strong":
		style.weight = "bold"
	case "u":
		style.line = "underline"
	case "center":
		style.align = "center"
	}
	classes := strings.Fields(n.attr("class"))
	for _, class := range classes {
		switch class {
		case "sesame", "em-sesame", "bouten", "boten", "emphasis":
			style.mark = "sesame"
		case "em-sesame-open":
			style.mark = "sesame-open"
		case "em-dot-open", "em-circle-open":
			style.mark = "dot-open"
		case "em-dot", "em-circle":
			style.mark = "dot"
		case "bold", "futoji", "font-weight-bold":
			style.weight = "bold"
		case "underline", "bousen", "em-line", "em-line-right", "em-line-left":
			style.line = "underline"
		case "align-end", "chitsuki", "chizuki", "text-right", "text-end":
			style.align = "end"
		case "align-center", "center", "text-center":
			style.align = "center"
		case "jisage", "indent":
			style.indent = true
		}
		if indentClass.MatchString(class) {
			style.indent = true
		}
	}
	if align := n.attr("align"); align != "" {
		style.align = align
	}
	for _, sheet := range s.styles {
		style.apply(sheet[n.tag])
		for _, class := range classes {
			style.apply(sheet["."+class])
			style.apply(sheet[n.tag+"."+class])
		}
	}
	if inline := n.attr("style"); inline != "" {
		style.apply(declarations(inline))
	}
	if style.indent {
		s.warn("字下げの指定は反映されません")
	}
	switch style.align {
	case "end", "right":
		s.warn("地付き・行末寄せの指定は反映されません")
	case "center":
		s.warn("中央寄せの指定は反映されません")
	}
	return style
}

func (s bookStyle) classes() string {
	var classes []string
	if s.mark != "" && s.mark != "none" {
		classes = append(classes, "reader-em-"+s.mark)
	}
	switch s.weight {
	case "bold", "bolder", "600", "700", "800", "900":
		classes = append(classes, "reader-bold")
	}
	if s.line == "underline" {
		classes = append(classes, "reader-underline")
	}
	return strings.Join(classes, " ")
}
