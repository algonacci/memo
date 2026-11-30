package vault

import (
	"path"
	"sort"
	"strings"
)

// Note is an indexed note.
type Note struct {
	Path   string
	Name   string // file name without .md
	Text   string // without BOM
	Hash   Hash   // of the bytes on disk
	MTime  int64
	Size   int64
	Parsed Parsed
}

// Backlink is a link in From that resolves to the note it is listed for.
type Backlink struct {
	From string
	Link Link
}

// Index holds every note's parse and the links between them. It is not
// safe for concurrent use: build one on a goroutine, then hand it to the
// UI thread, which owns it (MEMO-010).
type Index struct {
	Notes  map[string]*Note
	Images map[string]bool
	Dirs   map[string]bool

	byName  map[string][]string // lower(name) → paths (notes and images)
	byAlias map[string][]string
	back    map[string][]Backlink
	unres   map[string][]Backlink // lower(target) → links resolving nowhere
	tags    map[string][]string   // lower(tag) → paths
	// Version changes on every Relink, for views built from the index.
	Version uint64
	tagName map[string]string // lower(tag) → first spelling
}

func NewIndex() *Index {
	ix := &Index{Notes: map[string]*Note{}, Images: map[string]bool{}, Dirs: map[string]bool{}}
	ix.Relink()
	return ix
}

// Load reads the vault into a new index.
func Load(v *Vault) (*Index, error) {
	entries, err := v.Scan()
	if err != nil {
		return nil, err
	}
	ix := NewIndex()
	for _, e := range entries {
		switch {
		case e.Dir:
			ix.Dirs[e.Path] = true
		case IsNote(e.Path):
			b, err := v.ReadScanned(e)
			if err != nil {
				continue
			}
			ix.put(NoteFrom(e, b))
		default:
			ix.Images[e.Path] = true
		}
	}
	ix.Relink()
	return ix, nil
}

// NoteFrom parses a note read from disk.
func NoteFrom(e Entry, b []byte) *Note {
	text, _ := SplitBOM(b)
	return &Note{Path: e.Path, Name: noteName(e.Path), Text: text, Hash: HashOf(b), MTime: e.MTime, Size: e.Size, Parsed: Parse(text)}
}

func noteName(p string) string {
	base := path.Base(p)
	if IsNote(base) {
		return base[:len(base)-3]
	}
	return base
}

func (ix *Index) put(n *Note) { ix.Notes[n.Path] = n }

// Set replaces one note and relinks.
func (ix *Index) Set(n *Note) {
	ix.put(n)
	for d := path.Dir(n.Path); d != "."; d = path.Dir(d) {
		ix.Dirs[d] = true
	}
	ix.Relink()
}

// Remove drops a note, image or folder (with what is in it) and relinks.
func (ix *Index) Remove(p string) {
	delete(ix.Notes, p)
	delete(ix.Images, p)
	delete(ix.Dirs, p)
	prefix := p + "/"
	for k := range ix.Notes {
		if strings.HasPrefix(k, prefix) {
			delete(ix.Notes, k)
		}
	}
	for k := range ix.Images {
		if strings.HasPrefix(k, prefix) {
			delete(ix.Images, k)
		}
	}
	for k := range ix.Dirs {
		if strings.HasPrefix(k, prefix) {
			delete(ix.Dirs, k)
		}
	}
	ix.Relink()
}

// Relink rebuilds the name tables, backlinks, unresolved links and tags
// from the notes (MEMO-006, MEMO-012).
func (ix *Index) Relink() {
	ix.Version++
	ix.byName = map[string][]string{}
	ix.byAlias = map[string][]string{}
	ix.back = map[string][]Backlink{}
	ix.unres = map[string][]Backlink{}
	ix.tags = map[string][]string{}
	ix.tagName = map[string]string{}
	for p, n := range ix.Notes {
		k := strings.ToLower(n.Name)
		ix.byName[k] = append(ix.byName[k], p)
		for _, a := range n.Parsed.Aliases {
			k := strings.ToLower(strings.TrimSpace(a))
			ix.byAlias[k] = append(ix.byAlias[k], p)
		}
	}
	for p := range ix.Images {
		k := strings.ToLower(path.Base(p))
		ix.byName[k] = append(ix.byName[k], p)
	}
	for _, n := range ix.Notes {
		for _, l := range n.Parsed.Links {
			if l.Target == "" {
				continue // [[#Heading]] links within the note
			}
			r := ix.Resolve(l.Target, n.Path)
			bl := Backlink{From: n.Path, Link: l}
			if r.OK {
				ix.back[r.Path] = append(ix.back[r.Path], bl)
			} else {
				k := strings.ToLower(l.Target)
				ix.unres[k] = append(ix.unres[k], bl)
			}
		}
		for _, t := range n.Parsed.Tags {
			k := strings.ToLower(t)
			if _, ok := ix.tagName[k]; !ok {
				ix.tagName[k] = t
			}
			ix.tags[k] = append(ix.tags[k], n.Path)
		}
	}
	for _, m := range []map[string][]Backlink{ix.back, ix.unres} {
		for _, bls := range m {
			sort.Slice(bls, func(i, j int) bool {
				if bls[i].From != bls[j].From {
					return bls[i].From < bls[j].From
				}
				return bls[i].Link.Start < bls[j].Link.Start
			})
		}
	}
	for _, ps := range ix.tags {
		sort.Strings(ps)
	}
}

// Resolution is where a link target leads.
type Resolution struct {
	Path      string
	OK        bool
	Ambiguous bool // several files matched; Path is the one chosen
	ByAlias   bool
}

// Resolve finds the note or image a link target names, as Obsidian does
// (MEMO-008): a vault path ("folder/Note", optionally with .md), else a
// file name, case-insensitive, else a frontmatter alias. Of several
// matches it takes the one in the linking note's folder, else the
// shortest path, then the first by name, and reports the ambiguity.
func (ix *Index) Resolve(target, from string) Resolution {
	t := strings.TrimSpace(strings.ReplaceAll(target, `\`, "/"))
	if t == "" {
		return Resolution{}
	}
	if strings.HasPrefix(t, "./") || strings.HasPrefix(t, "../") {
		t = path.Join(path.Dir(from), t)
	}
	t = strings.TrimPrefix(t, "/")
	lower := strings.ToLower(t)
	lowerNoExt := lower
	if IsNote(lower) {
		lowerNoExt = lower[:len(lower)-3]
	}
	var cands []string
	if strings.Contains(lowerNoExt, "/") {
		base := path.Base(lowerNoExt)
		for _, p := range append(ix.byName[base], ix.byName[path.Base(lower)]...) {
			pl := strings.ToLower(p)
			if IsNote(pl) {
				pl = pl[:len(pl)-3]
			}
			if pl == lowerNoExt || strings.HasSuffix(pl, "/"+lowerNoExt) || strings.EqualFold(p, t) {
				cands = appendUnique(cands, p)
			}
		}
	} else {
		cands = append(cands, ix.byName[lowerNoExt]...)
	}
	byAlias := false
	if len(cands) == 0 {
		cands = append(cands, ix.byAlias[lowerNoExt]...)
		byAlias = len(cands) > 0
	}
	if len(cands) == 0 {
		return Resolution{}
	}
	best := pick(cands, path.Dir(from))
	return Resolution{Path: best, OK: true, Ambiguous: len(cands) > 1, ByAlias: byAlias}
}

func appendUnique(s []string, v string) []string {
	for _, x := range s {
		if x == v {
			return s
		}
	}
	return append(s, v)
}

func pick(cands []string, dir string) string {
	sorted := append([]string(nil), cands...)
	sort.Slice(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		as, bs := path.Dir(a) == dir, path.Dir(b) == dir
		if as != bs {
			return as
		}
		ad, bd := strings.Count(a, "/"), strings.Count(b, "/")
		if ad != bd {
			return ad < bd
		}
		return a < b
	})
	return sorted[0]
}

// Backlinks lists the links that resolve to p.
func (ix *Index) Backlinks(p string) []Backlink { return ix.back[p] }

// Unresolved lists links whose target names no file, by lower target.
func (ix *Index) Unresolved() map[string][]Backlink { return ix.unres }

// Tags returns each tag's spelling and its notes, sorted by tag.
func (ix *Index) Tags() []TagCount {
	out := make([]TagCount, 0, len(ix.tags))
	for k, ps := range ix.tags {
		out = append(out, TagCount{Tag: ix.tagName[k], Notes: ps})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Tag) < strings.ToLower(out[j].Tag) })
	return out
}

type TagCount struct {
	Tag   string
	Notes []string
}

// NotePaths returns every note path, sorted.
func (ix *Index) NotePaths() []string {
	out := make([]string, 0, len(ix.Notes))
	for p := range ix.Notes {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}
