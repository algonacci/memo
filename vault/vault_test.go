package vault

import (
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func newVault(t *testing.T, files map[string]string) *Vault {
	t.Helper()
	dir := t.TempDir()
	for p, s := range files {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	v, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// MEMO-002, MEMO-003
func TestAbsRejectsOutsideAndDotFolders(t *testing.T) {
	v := newVault(t, map[string]string{"a.md": ""})
	outside := t.TempDir()
	link := filepath.Join(v.Root, "escape")
	symlinked := os.Symlink(outside, link) == nil
	for _, p := range []string{"../x.md", "a/../../x.md", "/etc/passwd", `C:\x.md`, ".obsidian/app.json", "sub/.git/config", "", ".", `..\x.md`} {
		if _, err := v.Abs(p); !errors.Is(err, ErrOutside) {
			t.Errorf("Abs(%q) = %v, want ErrOutside", p, err)
		}
	}
	if symlinked {
		if _, err := v.Abs("escape/x.md"); !errors.Is(err, ErrOutside) {
			t.Errorf("symlink out of the vault accepted: %v", err)
		}
	}
	for _, p := range []string{"a.md", "new/b.md", "x/y/z.md"} {
		if _, err := v.Abs(p); err != nil {
			t.Errorf("Abs(%q) = %v", p, err)
		}
	}
}

// MEMO-003
func TestScanSkipsDotFolders(t *testing.T) {
	v := newVault(t, map[string]string{
		"a.md": "", ".obsidian/workspace.md": "", "n/.git/x.md": "", "img.png": "x", "notes.txt": "",
	})
	es, _ := v.Scan()
	var got []string
	for _, e := range es {
		got = append(got, e.Path)
	}
	if want := "a.md img.png n"; strings.Join(got, " ") != want {
		t.Fatalf("scan = %v, want %s", got, want)
	}
}

// MEMO-004
func TestWriteIsAtomic(t *testing.T) {
	v := newVault(t, map[string]string{"a.md": "old content"})
	writeHook = func(f *os.File, data []byte) (int, error) {
		n, _ := f.Write(data[:len(data)/2])
		return n, errors.New("disk full")
	}
	defer func() { writeHook = nil }()
	if err := v.Write("a.md", []byte("new content that is long")); err == nil {
		t.Fatal("want error")
	}
	b, _ := v.Read("a.md")
	if string(b) != "old content" {
		t.Fatalf("file = %q after failed write", b)
	}
	ents, _ := os.ReadDir(v.Root)
	if len(ents) != 1 {
		t.Fatalf("temp file left behind: %v", ents)
	}
}

func TestParse(t *testing.T) {
	src := "---\ntags: [proj, Work]\naliases:\n  - Alpha\n---\n# Title\nSee [[Other Note#Sec|other]] and ![[pic.png]] #todo #123 a#b\n" +
		"```\n[[not a link]] #nottag\n```\n`[[code]]` [[ spaced ]] [[#Local]]\n## Sub ##\n"
	p := Parse(src)
	var targets []string
	for _, l := range p.Links {
		targets = append(targets, fmt.Sprintf("%s|%s|%s|%v", l.Target, l.Subpath, l.Alias, l.Embed))
		if l.Target != "" && src[l.TStart:l.TEnd] != l.Target {
			t.Errorf("target range %q != %q", src[l.TStart:l.TEnd], l.Target)
		}
	}
	want := []string{"Other Note|#Sec|other|false", "pic.png|||true", "spaced|||false", "|#Local||false"}
	if strings.Join(targets, ";") != strings.Join(want, ";") {
		t.Errorf("links = %v", targets)
	}
	if strings.Join(p.Tags, ",") != "proj,Work,todo" {
		t.Errorf("tags = %v", p.Tags)
	}
	if strings.Join(p.Aliases, ",") != "Alpha" {
		t.Errorf("aliases = %v", p.Aliases)
	}
	if len(p.Headings) != 2 || p.Headings[0].Text != "Title" || p.Headings[1].Text != "Sub" || p.Headings[1].Line != 11 {
		t.Errorf("headings = %+v", p.Headings)
	}
}

// MEMO-008
func TestResolve(t *testing.T) {
	ix := indexOf(map[string]string{
		"Home.md":          "---\naliases: [Start]\n---\n",
		"a/Dup.md":         "",
		"b/Dup.md":         "",
		"b/c/Dup.md":       "",
		"Projects/Plan.md": "",
		"Plan.md":          "",
		"img/pic.png":      "",
	})
	cases := []struct {
		target, from, want string
		amb, ok            bool
	}{
		{"home", "x.md", "Home.md", false, true},
		{"Home.md", "x.md", "Home.md", false, true},
		{"Start", "x.md", "Home.md", false, true},
		{"Dup", "b/x.md", "b/Dup.md", true, true},
		{"Dup", "z.md", "a/Dup.md", true, true},
		{"c/Dup", "z.md", "b/c/Dup.md", false, true},
		{"Projects/Plan", "z.md", "Projects/Plan.md", false, true},
		{"Plan", "Projects/x.md", "Projects/Plan.md", true, true},
		{"Plan", "z.md", "Plan.md", true, true},
		{"pic.png", "z.md", "img/pic.png", false, true},
		{"Missing", "z.md", "", false, false},
	}
	for _, c := range cases {
		r := ix.Resolve(c.target, c.from)
		if r.Path != c.want || r.Ambiguous != c.amb || r.OK != c.ok {
			t.Errorf("Resolve(%q from %q) = %+v, want %s amb=%v", c.target, c.from, r, c.want, c.amb)
		}
	}
}

func indexOf(files map[string]string) *Index {
	ix := NewIndex()
	for p, s := range files {
		if IsNote(p) {
			ix.put(NoteFrom(Entry{Path: p}, []byte(s)))
		} else {
			ix.Images[p] = true
		}
	}
	ix.Relink()
	return ix
}

func randomVault(r *rand.Rand) map[string]string {
	names := []string{"Alpha", "Beta", "Gamma", "Delta", "Rapat 30 Nov", "Ide"}
	dirs := []string{"", "x/", "y/z/"}
	files := map[string]string{}
	for i := 0; i < 2+r.Intn(8); i++ {
		files[dirs[r.Intn(len(dirs))]+names[r.Intn(len(names))]+".md"] = ""
	}
	var paths []string
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		var b strings.Builder
		for j := 0; j < r.Intn(6); j++ {
			tgt := names[r.Intn(len(names))]
			switch r.Intn(4) {
			case 0:
				tgt = strings.TrimSuffix(paths[r.Intn(len(paths))], ".md")
			case 1:
				tgt += "#Head"
			case 2:
				tgt += "|label"
			}
			fmt.Fprintf(&b, "text %d [[%s]] more\r\n", j, tgt)
		}
		files[p] = b.String()
	}
	return files
}

// MEMO-006: backlinks are exactly the inverse of resolved forward links.
func TestBacklinksInverseProperty(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for iter := 0; iter < 300; iter++ {
		ix := indexOf(randomVault(r))
		fwd := map[string]int{}
		for _, n := range ix.Notes {
			for _, l := range n.Parsed.Links {
				if res := ix.Resolve(l.Target, n.Path); res.OK {
					fwd[n.Path+"→"+res.Path+fmt.Sprint(l.Start)]++
				}
			}
		}
		back := map[string]int{}
		for p := range ix.Notes {
			for _, bl := range ix.Backlinks(p) {
				back[bl.From+"→"+p+fmt.Sprint(bl.Link.Start)]++
			}
		}
		if fmt.Sprint(fwd) != fmt.Sprint(back) {
			t.Fatalf("iter %d: forward %v != backlinks %v", iter, fwd, back)
		}
	}
}

// MEMO-007: after renaming, every link that pointed at the note points at
// it at its new path, and nothing else in any file changed.
func TestRenameProperty(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	for iter := 0; iter < 200; iter++ {
		files := randomVault(r)
		v := newVault(t, files)
		ix, err := Load(v)
		if err != nil {
			t.Fatal(err)
		}
		paths := ix.NotePaths()
		from := paths[r.Intn(len(paths))]
		to := "renamed/Omega" + fmt.Sprint(iter) + ".md"
		before := map[string]string{} // link id → old resolution
		for _, n := range ix.Notes {
			for _, l := range n.Parsed.Links {
				before[n.Path+fmt.Sprint(l.Line)] = ix.Resolve(l.Target, n.Path).Path
			}
		}
		if _, err := v.MoveWithLinks(ix, from, to); err != nil {
			t.Fatal(err)
		}
		ix2, _ := Load(v)
		for _, n := range ix2.Notes {
			old := n.Path
			if n.Path == to {
				old = from
			}
			orig := files[old]
			// Only link targets may differ: strip [[...]] targets and compare the rest.
			if stripTargets(orig) != stripTargets(n.Text) {
				t.Fatalf("iter %d: %s changed outside links:\n%q\n%q", iter, n.Path, orig, n.Text)
			}
			for _, l := range n.Parsed.Links {
				want := before[old+fmt.Sprint(l.Line)]
				if want == from {
					want = to
				}
				if got := ix2.Resolve(l.Target, n.Path).Path; got != want {
					t.Fatalf("iter %d: link %q in %s → %q, want %q (moved %s → %s)", iter, l.Target, n.Path, got, want, from, to)
				}
			}
		}
	}
}

func stripTargets(s string) string {
	p := Parse(s)
	for i := len(p.Links) - 1; i >= 0; i-- {
		l := p.Links[i]
		s = s[:l.TStart] + s[l.TEnd:]
	}
	return s
}

func TestMoveSkipsFilesChangedOnDisk(t *testing.T) {
	v := newVault(t, map[string]string{"A.md": "", "B.md": "[[A]]"})
	ix, _ := Load(v)
	os.WriteFile(filepath.Join(v.Root, "B.md"), []byte("[[A]] edited elsewhere"), 0o644)
	res, err := v.MoveWithLinks(ix, "A.md", "C.md")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := v.Read("B.md")
	if len(res.Skipped) != 1 || string(b) != "[[A]] edited elsewhere" {
		t.Fatalf("res %+v, B = %q", res, b)
	}
}

func TestFolderMoveRewritesPathLinks(t *testing.T) {
	v := newVault(t, map[string]string{"old/A.md": "", "B.md": "[[old/A]] [[A#x|y]]"})
	ix, _ := Load(v)
	if _, err := v.MoveWithLinks(ix, "old", "new"); err != nil {
		t.Fatal(err)
	}
	b, _ := v.Read("B.md")
	if string(b) != "[[new/A]] [[A#x|y]]" {
		t.Fatalf("B = %q", b)
	}
}

// MEMO-011 at the file layer: BOM and CRLF survive a rewrite.
func TestBOMPreserved(t *testing.T) {
	v := newVault(t, map[string]string{"A.md": "", "B.md": "\ufeffx [[A]]\r\ny\r\n"})
	ix, _ := Load(v)
	v.MoveWithLinks(ix, "A.md", "Z.md")
	b, _ := v.Read("B.md")
	if string(b) != "\ufeffx [[Z]]\r\ny\r\n" {
		t.Fatalf("B = %q", b)
	}
}

// MEMO-012
func TestIndexFollowsChanges(t *testing.T) {
	ix := indexOf(map[string]string{"A.md": "", "B.md": "[[A]] #t"})
	if len(ix.Backlinks("A.md")) != 1 || len(ix.Tags()) != 1 {
		t.Fatal("initial index")
	}
	ix.Set(NoteFrom(Entry{Path: "B.md"}, []byte("no links")))
	if len(ix.Backlinks("A.md")) != 0 || len(ix.Tags()) != 0 {
		t.Fatal("after edit")
	}
	ix.Set(NoteFrom(Entry{Path: "C.md"}, []byte("[[A]]")))
	ix.Remove("A.md")
	if len(ix.Unresolved()["a"]) != 1 {
		t.Fatalf("unresolved %v", ix.Unresolved())
	}
}

func TestFuzzyAndSearch(t *testing.T) {
	if _, ok := Fuzzy("rpt", "Rapat 30 Nov"); !ok {
		t.Error("subsequence should match")
	}
	if _, ok := Fuzzy("xyz", "Rapat"); ok {
		t.Error("should not match")
	}
	a, _ := Fuzzy("rap", "Rapat")
	b, _ := Fuzzy("rap", "Some long grape app thing")
	if a <= b {
		t.Errorf("prefix %d should beat scattered %d", a, b)
	}
	hits := Search(t.Context(), []Doc{{"a.md", "one\nHello World\nhello"}, {"b.md", "world"}}, "hello world", 10)
	if len(hits) != 1 || hits[0].Line != 1 {
		t.Errorf("hits %+v", hits)
	}
}
