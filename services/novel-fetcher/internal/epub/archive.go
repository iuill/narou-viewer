// Package epub reads local books without extracting archive paths to disk.
package epub

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"net/url"
	"path"
	"strings"
)

const MaxUpload = 200 << 20
const maxEntry = 32 << 20

type archive struct {
	files     map[string]*zip.File
	remaining int64
	nodes     int
}

func open(r io.ReaderAt, size int64) (*archive, error) {
	if size > MaxUpload {
		return nil, errors.New("EPUB が 200 MiB を超えています")
	}
	z, err := zip.NewReader(r, size)
	if err != nil {
		return nil, errors.New("ZIP を読み取れません")
	}
	if len(z.File) > 10000 {
		return nil, errors.New("ZIP の項目が 10000 件を超えています")
	}
	a := &archive{files: map[string]*zip.File{}, remaining: 1 << 30, nodes: 500000}
	var total uint64
	for _, f := range z.File {
		name := strings.TrimSuffix(f.Name, "/")
		if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\:\x00") || (!f.Mode().IsRegular() && !f.Mode().IsDir()) || a.files[name] != nil {
			return nil, errors.New("ZIP 内に不正または重複したパスがあります")
		}
		if f.UncompressedSize64 > maxEntry {
			return nil, errors.New("ZIP 内のファイルが 32 MiB を超えています")
		}
		total += f.UncompressedSize64
		if total > 1<<30 {
			return nil, errors.New("展開サイズが 1 GiB を超えています")
		}
		a.files[name] = f
	}
	mime, err := a.read("mimetype")
	if err != nil || string(mime) != "application/epub+zip" {
		return nil, errors.New("EPUB の mimetype が不正です")
	}
	return a, nil
}

func (a *archive) read(name string) ([]byte, error) {
	f := a.files[name]
	if f == nil || f.Mode().IsDir() {
		return nil, errors.New("EPUB の参照先が見つかりません")
	}
	if int64(f.UncompressedSize64) > a.remaining {
		return nil, errors.New("EPUB の読み込み量が上限を超えました")
	}
	a.remaining -= int64(f.UncompressedSize64)
	r, err := f.Open()
	if err != nil {
		return nil, errors.New("ZIP 項目を開けません")
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, int64(f.UncompressedSize64)+1))
	if err != nil || len(b) != int(f.UncompressedSize64) {
		return nil, errors.New("ZIP 項目が破損しています")
	}
	return b, nil
}

func resolve(base, ref string) (string, string) {
	u, err := url.Parse(ref)
	if err != nil || u.IsAbs() || u.Host != "" || strings.HasPrefix(u.Path, "/") || strings.ContainsAny(u.Path, "\\:\x00") {
		return "", ""
	}
	name := base
	if u.Path != "" {
		name = path.Join(path.Dir(base), u.Path)
	}
	if !fs.ValidPath(name) {
		return "", ""
	}
	return name, u.Fragment
}

type node struct {
	tag, data string
	attrs     []xml.Attr
	children  []*node
}

func (n *node) attr(key string) string {
	for _, x := range n.attrs {
		if x.Name.Local == key {
			return x.Value
		}
	}
	return ""
}

func (n *node) walk(fn func(*node)) {
	fn(n)
	for _, c := range n.children {
		c.walk(fn)
	}
}
func (n *node) text() string {
	var b strings.Builder
	n.walk(func(c *node) { b.WriteString(c.data) })
	return strings.TrimSpace(b.String())
}
func (n *node) child(tag string) *node {
	for _, c := range n.children {
		if c.tag == tag {
			return c
		}
	}
	return &node{}
}

func (a *archive) document(name string) (*node, error) {
	b, err := a.read(name)
	if err != nil {
		return nil, err
	}
	d := xml.NewDecoder(bytes.NewReader(b))
	d.Entity = xml.HTMLEntity
	root := &node{}
	stack := []*node{root}
	invalid := errors.New("EPUB 内の XML が不正です")
	for {
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, invalid
		}
		parent := stack[len(stack)-1]
		var n *node
		switch t := token.(type) {
		case xml.StartElement:
			if len(stack) > 100 || len(t.Attr) > 128 {
				return nil, invalid
			}
			n = &node{tag: t.Name.Local, attrs: t.Attr}
			stack = append(stack, n)
		case xml.CharData:
			if parent == root {
				if len(bytes.TrimSpace(t)) != 0 {
					return nil, invalid
				}
				continue
			}
			n = &node{data: string(t)}
		case xml.EndElement:
			stack = stack[:len(stack)-1]
			continue
		default:
			continue
		}
		a.nodes--
		if a.nodes < 0 {
			return nil, errors.New("XML の要素数が上限を超えました")
		}
		parent.children = append(parent.children, n)
	}
	if len(root.children) != 1 {
		return nil, invalid
	}
	return root.children[0], nil
}

func (a *archive) imageData(name string, preview bool) ([]byte, error) {
	if !preview {
		return a.read(name)
	}
	r, err := a.files[name].Open()
	if err != nil {
		return nil, errors.New("画像を開けません")
	}
	defer r.Close()
	// DetectContentType uses at most 512 bytes.
	data, err := io.ReadAll(io.LimitReader(r, 512))
	if err != nil {
		return nil, errors.New("画像を読み取れません")
	}
	return data, nil
}
