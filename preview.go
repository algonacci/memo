package main

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/algonacci/memo/vault"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
)

const linkScheme = "memo:"

// previewSource rewrites wikilinks into Markdown links the preview can
// show: [[Note#Sec|label]] becomes [label](memo:Note#Sec), ![[pic.png]]
// an image and ![[Note]] a link to the note. Code is left alone, as the
// parser finds links only outside it.
func previewSource(text string) string {
	text = blankFrontmatter(text)
	links := vault.Parse(text).Links
	if len(links) == 0 {
		return text
	}
	var b strings.Builder
	last := 0
	for _, l := range links {
		b.WriteString(text[last:l.Start])
		label := l.Alias
		if label == "" {
			label = l.Target + strings.ReplaceAll(l.Subpath, "#", " › ")
			label = strings.TrimPrefix(label, " › ")
		}
		dest := linkScheme + url.PathEscape(l.Target)
		if l.Subpath != "" {
			dest += "?s=" + url.QueryEscape(l.Subpath)
		}
		label = escapeLabel(label)
		if l.Embed && vault.IsImage(l.Target) {
			b.WriteString("![" + label + "](<" + dest + ">)")
		} else {
			b.WriteString("[" + label + "](<" + dest + ">)")
		}
		last = l.End
	}
	b.WriteString(text[last:])
	return b.String()
}

// blankFrontmatter empties the lines of a YAML frontmatter, which the
// preview would show as a rule and a heading; the line count stays, so
// task lines still match the note's.
func blankFrontmatter(text string) string {
	lines := strings.SplitAfter(text, "\n")
	if len(lines) == 0 || strings.TrimRight(lines[0], "\r\n") != "---" {
		return text
	}
	for i := 1; i < len(lines); i++ {
		if t := strings.TrimRight(lines[i], "\r\n"); t == "---" || t == "..." {
			return strings.Repeat("\n", i+1) + strings.Join(lines[i+1:], "")
		}
	}
	return text
}

func escapeLabel(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `[`, `\[`, `]`, `\]`, `*`, `\*`, `_`, `\_`, "`", "\\`")
	return r.Replace(s)
}

func parseLinkURL(u string) (target, subpath string, ok bool) {
	if !strings.HasPrefix(u, linkScheme) {
		return "", "", false
	}
	rest := strings.TrimPrefix(u, linkScheme)
	q := ""
	if i := strings.IndexByte(rest, '?'); i >= 0 {
		rest, q = rest[:i], rest[i+1:]
	}
	target, err := url.PathUnescape(rest)
	if err != nil {
		return "", "", false
	}
	if vals, err := url.ParseQuery(q); err == nil {
		subpath = vals.Get("s")
	}
	return target, subpath, true
}

// setupPreview wires a tab's preview: wikilinks open notes, relative
// links and images resolve in the vault, and tasks tick in the file.
func (a *app) setupPreview(d *doc) {
	d.md.OnLink = func(u string) {
		if t, sub, ok := parseLinkURL(u); ok {
			a.followLink(t, sub, d.path)
			return
		}
		if strings.HasPrefix(u, "#") {
			d.md.Anchor = u
			d.md.AnchorVersion++
			return
		}
		if ui.SafeToOpen(u) {
			openURL(u)
			return
		}
		// A Markdown link to a vault file, as [x](Other%20note.md).
		if p, err := url.PathUnescape(u); err == nil {
			a.followLink(strings.TrimPrefix(p, "./"), "", d.path)
		}
	}
	d.md.AnchorBlock = func(doc *parser.Document, name string) int {
		if !strings.HasPrefix(name, "^") {
			return -1
		}
		for i := 1; i < doc.Len(); i++ {
			if doc.Block(i).Kind == parser.Paragraph && strings.HasSuffix(strings.TrimSpace(doc.Lines(i)), " "+name) {
				return i
			}
		}
		return -1
	}
	d.md.LoadImage = func(u string) (ui.ImageSource, error) {
		if a.v == nil {
			return nil, os.ErrNotExist
		}
		rel := ""
		if t, _, ok := parseLinkURL(u); ok {
			r := a.ix.Resolve(t, d.path)
			if !r.OK {
				return nil, os.ErrNotExist
			}
			rel = r.Path
		} else if strings.Contains(u, "://") || strings.HasPrefix(u, "data:") {
			return nil, os.ErrNotExist
		} else {
			p, err := url.PathUnescape(u)
			if err != nil {
				return nil, err
			}
			dir := filepath.ToSlash(filepath.Dir(d.path))
			rel = filepath.ToSlash(filepath.Join(dir, p))
		}
		abs, err := a.v.Abs(rel)
		if err != nil {
			return nil, err
		}
		return markdown.FileImages(filepath.Dir(abs))(filepath.Base(abs))
	}
	d.md.OnTask = func(line int, checked bool) {
		text := d.buf.String()
		lines := strings.SplitAfter(text, "\n")
		if line < 1 || line > len(lines) {
			return
		}
		off := 0
		for _, l := range lines[:line-1] {
			off += len(l)
		}
		l := lines[line-1]
		i := strings.Index(l, "[")
		if i < 0 || i+3 > len(l) {
			return
		}
		mark := " "
		if checked {
			mark = "x"
		}
		d.buf.Edit(editor.Edit{Start: off + i + 1, End: off + i + 2, Text: mark})
	}
}
