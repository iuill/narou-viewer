package epub

import (
	"errors"
	"html"
	"slices"
	"strings"
)

func noteRef(n *node) bool {
	return n.tag == "a" && (slices.Contains(strings.Fields(n.attr("type")), "noteref") || n.attr("role") == "doc-noteref" || slices.Contains(strings.Fields(n.attr("class")), "noteref"))
}

func noteText(n *node) string {
	var b strings.Builder
	var visit func(*node)
	visit = func(c *node) {
		switch c.tag {
		case "script", "style", "rt", "rp", "iframe", "object":
			return
		case "a":
			if c.attr("role") == "doc-backlink" || c.attr("type") == "backlink" {
				return
			}
		case "br", "p", "li":
			b.WriteString("\n")
		case "img":
			b.WriteString(c.attr("alt"))
		case "":
			b.WriteString(c.data)
		}
		for _, child := range c.children {
			visit(child)
		}
	}
	visit(n)
	return strings.TrimSpace(b.String())
}

// Resolve explicit note references across the spine before splitting into episodes.
func (s *splitter) indexNotes(files []string, bodies map[string]*node, xhtml map[string]bool) {
	targets := slices.Clone(files)
	refs := map[target][]*node{}
	for _, file := range files {
		bodies[file].walk(func(n *node) {
			if !noteRef(n) {
				return
			}
			name, id := resolve(file, n.attr("href"))
			if id == "" || name == "" {
				return
			}
			// A referenced notes document may be in the manifest but outside the reading order.
			if bodies[name] == nil && xhtml[name] {
				delete(xhtml, name)
				doc, err := s.archive.document(name)
				if err != nil {
					return
				}
				bodies[name] = doc.child("body")
				targets = append(targets, name)
			}
			if bodies[name] != nil {
				key := target{name, id}
				refs[key] = append(refs[key], n)
			}
		})
	}
	if len(refs) == 0 {
		return
	}
	s.notes = map[*node]string{}
	remaining := 8 << 20
	for _, file := range targets {
		paragraphs := map[*node]*node{}
		bodies[file].walk(func(n *node) {
			if n.tag == "p" || n.tag == "li" {
				for _, child := range n.children {
					if child.attr("id") != "" && (child.tag == "a" || len(child.children) == 0) {
						paragraphs[child] = n
					}
				}
			}
			if n.tag == "" || s.err != nil {
				return
			}
			key := target{file, n.attr("id")}
			links := refs[key]
			if len(links) == 0 {
				return
			}
			delete(refs, key)
			if parent := paragraphs[n]; parent != nil {
				n = parent
			}
			text := html.EscapeString(noteText(n))
			if text == "" {
				return
			}
			if len(text) > remaining/len(links) {
				s.err = errors.New("脚注の展開サイズが上限を超えました")
				return
			}
			remaining -= len(text) * len(links)
			for _, link := range links {
				s.notes[link] = text
			}
			if n.tag == "aside" || n.attr("role") == "doc-footnote" || n.attr("role") == "doc-endnote" || slices.Contains(strings.Fields(n.attr("type")), "footnote") || slices.Contains(strings.Fields(n.attr("type")), "endnote") {
				s.notes[n] = ""
			}
		})
	}
}
