package epub

import (
	"fmt"
	"path"
	"strings"
)

// Keep preview and commit deterministic. Only include a short archive filename,
// never a paragraph, link URL or book-provided markup.
type warning struct {
	message, first string
	count          int
}

func (s *splitter) warn(message string) {
	for i, w := range s.warnings {
		if w.message == message {
			s.warnings[i].count++
			return
		}
	}
	name := []rune(path.Base(s.file))
	if len(name) > 64 {
		name = append([]rune("…"), name[len(name)-63:]...)
	}
	s.warnings = append(s.warnings, warning{message, string(name), 1})
}

func (s *splitter) warnImage(name string) {
	switch {
	case name == "":
		s.warn("外部画像や不正なパスの画像は読み込みません")
	case s.archive.files[name] == nil:
		s.warn("参照先が見つからない画像があります")
	case strings.EqualFold(path.Ext(name), ".svg"):
		s.warn("独立した SVG 画像は表示できません")
	default:
		s.warn("未対応形式の画像は表示できません")
	}
}

func (s *splitter) reportWarnings() {
	for _, w := range s.warnings {
		s.book.Warnings = append(s.book.Warnings, fmt.Sprintf("%s（%d件・最初は %s）", w.message, w.count, w.first))
	}
}
