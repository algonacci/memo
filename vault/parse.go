package vault

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Link is a [[wikilink]] or ![[embed]] in a note.
type Link struct {
	Start, End int // byte range of the whole [[...]], with the ! of an embed
	TStart     int // byte range of Target within the note
	TEnd       int
	Target     string // note name or path, without #heading or |alias
	Subpath    string // "#Heading" or "#^block", or ""
	Alias      string // text after |, or ""
	Embed      bool
	Line       int // from 0
}

// Heading is an ATX heading.
type Heading struct {
	Level int
	Text  string
	Line  int // from 0
}

// Parsed is what Memo reads from a note.
type Parsed struct {
	Links    []Link
	Headings []Heading
	Tags     []string // without '#', in order of first appearance, unique
	Aliases  []string
}

// Parse reads links, headings, tags and frontmatter aliases. Code (fenced
// blocks and inline spans) and frontmatter contain no links or inline
// tags, as in Obsidian.
func Parse(text string) Parsed {
	var p Parsed
	seen := map[string]bool{}
	addTag := func(t string) {
		t = strings.TrimPrefix(strings.TrimSpace(t), "#")
		if t == "" || seen[strings.ToLower(t)] {
			return
		}
		seen[strings.ToLower(t)] = true
		p.Tags = append(p.Tags, t)
	}
	off, line := 0, 0
	lines := strings.SplitAfter(text, "\n")
	if fmEnd := frontmatterEnd(lines); fmEnd > 0 {
		fm := parseFrontmatter(lines[1 : fmEnd-1])
		for _, t := range fm["tags"] {
			addTag(t)
		}
		for _, t := range fm["tag"] {
			addTag(t)
		}
		p.Aliases = append(p.Aliases, fm["aliases"]...)
		p.Aliases = append(p.Aliases, fm["alias"]...)
		for _, l := range lines[:fmEnd] {
			off += len(l)
		}
		line = fmEnd
		lines = lines[fmEnd:]
	}
	var fence string
	for _, raw := range lines {
		l := strings.TrimRight(raw, "\r\n")
		trim := strings.TrimLeft(l, " ")
		indent := len(l) - len(trim)
		if fence != "" {
			if indent < 4 && strings.HasPrefix(trim, fence) && strings.Trim(trim, fence[:1]) == "" {
				fence = ""
			}
		} else if indent < 4 && (strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~")) {
			ch := trim[:1]
			n := len(trim) - len(strings.TrimLeft(trim, ch))
			fence = strings.Repeat(ch, n)
		} else {
			if h, ok := atxHeading(trim, indent); ok {
				h.Line = line
				p.Headings = append(p.Headings, h)
			}
			scanInline(l, off, line, &p, addTag)
		}
		off += len(raw)
		line++
	}
	return p
}

func atxHeading(trim string, indent int) (Heading, bool) {
	if indent > 3 {
		return Heading{}, false
	}
	n := 0
	for n < len(trim) && trim[n] == '#' {
		n++
	}
	if n == 0 || n > 6 || (n < len(trim) && trim[n] != ' ' && trim[n] != '\t') {
		return Heading{}, false
	}
	t := strings.TrimSpace(trim[n:])
	if s := strings.TrimRight(t, "#"); s != t && (s == "" || strings.HasSuffix(s, " ")) {
		t = strings.TrimSpace(s)
	}
	return Heading{Level: n, Text: t}, true
}

// scanInline finds wikilinks and #tags in one line outside code spans.
func scanInline(l string, off, line int, p *Parsed, addTag func(string)) {
	for i := 0; i < len(l); {
		switch {
		case l[i] == '`':
			n := 0
			for i+n < len(l) && l[i+n] == '`' {
				n++
			}
			ticks := l[i : i+n]
			if j := strings.Index(l[i+n:], ticks); j >= 0 {
				i += n + j + n
			} else {
				i += n
			}
		case l[i] == '\\':
			i += 2
		case strings.HasPrefix(l[i:], "[[") || strings.HasPrefix(l[i:], "![["):
			embed := l[i] == '!'
			start := i
			open := i + 2
			if embed {
				open++
			}
			j := strings.Index(l[open:], "]]")
			if j < 0 || strings.Contains(l[open:open+j], "[[") {
				i = open
				continue
			}
			inner := l[open : open+j]
			lk := Link{Start: off + start, End: off + open + j + 2, Embed: embed, Line: line}
			target := inner
			if k := strings.IndexByte(target, '|'); k >= 0 {
				lk.Alias = target[k+1:]
				target = target[:k]
			}
			if k := strings.IndexByte(target, '#'); k >= 0 {
				lk.Subpath = target[k:]
				target = target[:k]
			}
			lk.Target = strings.TrimSpace(target)
			lead := len(target) - len(strings.TrimLeft(target, " "))
			lk.TStart = off + open + lead
			lk.TEnd = lk.TStart + len(lk.Target)
			if lk.Target != "" || lk.Subpath != "" {
				p.Links = append(p.Links, lk)
			}
			i = open + j + 2
		case l[i] == '#' && (i == 0 || isTagBoundary(l[i-1])):
			j := i + 1
			for j < len(l) {
				r, size := utf8.DecodeRuneInString(l[j:])
				if !isTagRune(r) {
					break
				}
				j += size
			}
			tag := l[i+1 : j]
			if tag != "" && !isAllDigits(tag) {
				addTag(tag)
			}
			i = max(j, i+1)
		default:
			i++
		}
	}
}

func isTagBoundary(b byte) bool { return b == ' ' || b == '\t' || b == '(' || b == ',' }

func isTagRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' || r == '/'
}

func isAllDigits(s string) bool {
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// frontmatterEnd returns the count of lines through the closing --- of a
// YAML frontmatter, or 0.
func frontmatterEnd(lines []string) int {
	if len(lines) == 0 || strings.TrimRight(lines[0], "\r\n") != "---" {
		return 0
	}
	for i := 1; i < len(lines); i++ {
		if t := strings.TrimRight(lines[i], "\r\n"); t == "---" || t == "..." {
			return i + 1
		}
	}
	return 0
}

// parseFrontmatter reads the list-valued keys Memo uses (tags, aliases)
// from the YAML subset Obsidian writes: "key: a, b", "key: [a, b]" or a
// block list of "- a" lines. It is read-only.
func parseFrontmatter(lines []string) map[string][]string {
	out := map[string][]string{}
	key := ""
	for _, raw := range lines {
		l := strings.TrimRight(raw, "\r\n")
		t := strings.TrimSpace(l)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if strings.HasPrefix(t, "- ") && key != "" {
			out[key] = append(out[key], unquote(strings.TrimSpace(t[2:])))
			continue
		}
		k, v, ok := strings.Cut(l, ":")
		if !ok || strings.HasPrefix(l, " ") {
			key = ""
			continue
		}
		key = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		v = strings.TrimSuffix(strings.TrimPrefix(v, "["), "]")
		for _, item := range strings.Split(v, ",") {
			if item = unquote(strings.TrimSpace(item)); item != "" {
				out[key] = append(out[key], item)
			}
		}
	}
	return out
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' && s[len(s)-1] == '"' || s[0] == '\'' && s[len(s)-1] == '\'') {
		return s[1 : len(s)-1]
	}
	return s
}
