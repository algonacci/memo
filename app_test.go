package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type fakeHost struct {
	mu      sync.Mutex
	queue   []func()
	trashed []string
	folder  string
}

func (f *fakeHost) Update(fn func()) { f.mu.Lock(); f.queue = append(f.queue, fn); f.mu.Unlock() }
func (f *fakeHost) Close()           {}
func (f *fakeHost) PickFolder() (string, error) {
	return f.folder, nil
}
func (f *fakeHost) Trash(abs string) error {
	f.trashed = append(f.trashed, abs)
	return os.RemoveAll(abs)
}
func (f *fakeHost) Reveal(string)                      {}
func (f *fakeHost) SetAppearance(string)               {}
func (f *fakeHost) Watch(string, func()) (stop func()) { return func() {} }

// settle runs queued UI work until none is left and cond holds.
func (f *fakeHost) settle(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		f.mu.Lock()
		q := f.queue
		f.queue = nil
		f.mu.Unlock()
		for _, fn := range q {
			fn()
		}
		if len(q) == 0 && (cond == nil || cond()) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for UI work")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for p, s := range files {
		full := filepath.Join(dir, filepath.FromSlash(p))
		os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func readFile(t *testing.T, dir, p string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func setup(t *testing.T, files map[string]string) (*app, *fakeHost, *ui.Tester, string) {
	t.Helper()
	dir := t.TempDir()
	writeFiles(t, dir, files)
	h := &fakeHost{}
	a := newApp(h, nil, normalizePrefs(prefs{}))
	a.openVault(dir)
	h.settle(t, func() bool { return !a.indexing })
	tt := ui.NewTester(a.view, 1200, 800)
	return a, h, tt, a.v.Root
}

// flush saves every edited tab now, as autosave would after its delay.
func flush(t *testing.T, a *app, h *fakeHost) {
	t.Helper()
	a.tick()
	for _, d := range a.tabs {
		d.changed = time.Time{}
	}
	a.tick()
	h.settle(t, func() bool {
		for _, d := range a.tabs {
			if d.saving {
				return false
			}
		}
		return true
	})
}

func TestSwitcherOpensNoteAndEditsAutosave(t *testing.T) {
	a, h, tt, dir := setup(t, map[string]string{"Rapat 30 Nov.md": "# Rapat\n", "Other.md": ""})
	tt.Key(ui.Cmd, ui.KeyO)
	tt.Type("rapat")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	d := a.cur()
	if d == nil || d.path != "Rapat 30 Nov.md" {
		t.Fatalf("active = %v", d)
	}
	d.st.GoTo(posEnd(d))
	d.st.Insert("Agenda [[Other]]\n")
	flush(t, a, h)
	if got := readFile(t, dir, "Rapat 30 Nov.md"); got != "# Rapat\nAgenda [[Other]]\n" {
		t.Fatalf("file = %q", got)
	}
	if bl := a.ix.Backlinks("Other.md"); len(bl) != 1 || bl[0].From != "Rapat 30 Nov.md" {
		t.Fatalf("backlinks after save = %+v", bl)
	}
	a.openNote("Other.md", true)
	tt.Frame()
	if !tt.HasText("BACKLINKS · 1") {
		t.Errorf("right panel texts %q", tt.Texts())
	}
}

// MEMO-005
func TestExternalChanges(t *testing.T) {
	a, h, tt, dir := setup(t, map[string]string{"A.md": "one\n"})
	d := a.openNote("A.md", true)
	tt.Frame()

	// No local edits: the tab follows the disk.
	writeFiles(t, dir, map[string]string{"A.md": "two\n"})
	bump(t, dir, "A.md")
	a.rescan()
	h.settle(t, func() bool { return !a.rescanning })
	if d.buf.String() != "two\n" || d.conflict != "" {
		t.Fatalf("buffer %q conflict %q", d.buf.String(), d.conflict)
	}

	// Local edits and a disk change: nothing is overwritten.
	d.st.GoTo(posEnd(d))
	d.st.Insert("mine\n")
	writeFiles(t, dir, map[string]string{"A.md": "three\n"})
	bump(t, dir, "A.md")
	flush(t, a, h)
	if d.conflict != "changed" || readFile(t, dir, "A.md") != "three\n" {
		t.Fatalf("conflict %q, disk %q", d.conflict, readFile(t, dir, "A.md"))
	}
	tt.Frame()
	if !tt.HasText("Keep mine") {
		t.Fatalf("no conflict bar: %q", tt.Texts())
	}
	a.rescan()
	h.settle(t, func() bool { return !a.rescanning })
	if d.buf.String() != "two\nmine\n" {
		t.Fatalf("rescan replaced local edits: %q", d.buf.String())
	}
	if err := tt.Click("Keep mine"); err != nil {
		t.Fatal(err)
	}
	h.settle(t, func() bool { return !d.saving })
	if got := readFile(t, dir, "A.md"); got != "two\nmine\n" || d.conflict != "" {
		t.Fatalf("after keep mine: disk %q conflict %q", got, d.conflict)
	}

	// Use disk version.
	d.st.Insert("x")
	writeFiles(t, dir, map[string]string{"A.md": "four\n"})
	flush(t, a, h)
	a.resolveConflict(d, "disk")
	if d.buf.String() != "four\n" || d.buf.Modified() {
		t.Fatalf("after use disk: %q", d.buf.String())
	}
}

func bump(t *testing.T, dir, p string) {
	future := time.Now().Add(time.Duration(time.Now().UnixNano()%1000+1) * time.Second)
	os.Chtimes(filepath.Join(dir, p), future, future)
}

// MEMO-011
func TestOpenSaveKeepsBytes(t *testing.T) {
	src := "\xef\xbb\xbf# Title\r\nline two\r\nmixed\nno newline at end"
	a, h, _, dir := setup(t, map[string]string{"A.md": src})
	d := a.openNote("A.md", true)
	flush(t, a, h)
	a.closeTab(0)
	h.settle(t, nil)
	if got := readFile(t, dir, "A.md"); got != src {
		t.Fatalf("untouched note changed: %q", got)
	}
	d = a.openNote("A.md", true)
	d.st.Insert("x")
	d.buf.Undo()
	flush(t, a, h)
	if got := readFile(t, dir, "A.md"); got != src {
		t.Fatalf("edit+undo changed bytes: %q", got)
	}
	d.st.GoTo(posEnd(d))
	d.st.Insert("!")
	flush(t, a, h)
	if got := readFile(t, dir, "A.md"); got != src+"!" {
		t.Fatalf("edit lost BOM/CRLF: %q", got)
	}
}

// MEMO-007 through the UI.
func TestRenameDialogUpdatesLinks(t *testing.T) {
	a, h, tt, dir := setup(t, map[string]string{"Old.md": "x", "B.md": "see [[Old#Sec|here]] and [[Old]]"})
	a.openNote("Old.md", true)
	tt.Frame()
	tt.Key(0, ui.KeyF2)
	tt.Frame()
	if !a.rename.open {
		t.Fatal("rename dialog not open")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("New Name")
	tt.Key(0, ui.KeyEnter)
	h.settle(t, nil)
	if got := readFile(t, dir, "B.md"); got != "see [[New Name#Sec|here]] and [[New Name]]" {
		t.Fatalf("B = %q", got)
	}
	if a.cur().path != "New Name.md" || a.ix.Notes["Old.md"] != nil {
		t.Fatalf("tab %q", a.cur().path)
	}
}

func TestFollowMissingLinkCreatesAtRoot(t *testing.T) {
	a, _, _, dir := setup(t, map[string]string{"sub/A.md": "[[Ide Baru]]"})
	a.openNote("sub/A.md", true)
	a.followLink("Ide Baru", "", "sub/A.md")
	if _, err := os.Stat(filepath.Join(dir, "Ide Baru.md")); err != nil {
		t.Fatal(err)
	}
	if a.cur().path != "Ide Baru.md" {
		t.Fatalf("active %q", a.cur().path)
	}
}

func TestDailyNote(t *testing.T) {
	a, _, _, dir := setup(t, nil)
	a.dailyNote()
	name := time.Now().Format("2006-01-02") + ".md"
	if _, err := os.Stat(filepath.Join(dir, name)); err != nil || a.cur().path != name {
		t.Fatal("daily note not created/opened")
	}
	a.dailyNote()
	if len(a.tabs) != 1 {
		t.Fatal("second call should reuse the note")
	}
}

// MEMO-003: Obsidian's folder is never touched by Memo's operations.
func TestObsidianFolderUntouched(t *testing.T) {
	files := map[string]string{".obsidian/app.json": `{"x":1}`, ".obsidian/workspace.json": "{}", "A.md": "[[B]]", "B.md": ""}
	a, h, _, dir := setup(t, files)
	a.openNote("A.md", true).st.Insert("hi ")
	flush(t, a, h)
	a.renameTo("B.md", "folder/C.md")
	a.newNoteIn("")
	a.dailyNote()
	a.trashPath("A.md")
	for p, want := range files {
		if strings.HasPrefix(p, ".obsidian") && readFile(t, dir, p) != want {
			t.Fatalf("%s changed", p)
		}
	}
	ents, _ := os.ReadDir(filepath.Join(dir, ".obsidian"))
	if len(ents) != 2 {
		t.Fatalf(".obsidian has %d entries", len(ents))
	}
}

// MEMO-009
func TestDeleteGoesToTrash(t *testing.T) {
	a, h, tt, _ := setup(t, map[string]string{"A.md": ""})
	a.openNote("A.md", false)
	a.askTrash("A.md")
	tt.Frame()
	if err := tt.Click("Move to trash"); err != nil {
		t.Fatal(err)
	}
	if len(h.trashed) != 1 || len(a.tabs) != 0 || a.ix.Notes["A.md"] != nil {
		t.Fatalf("trashed %v tabs %d", h.trashed, len(a.tabs))
	}
}

// MEMO-010: indexing runs off the UI thread.
func TestLargeVaultIndexesInBackground(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 5000; i++ {
		p := filepath.Join(dir, fmt.Sprintf("d%02d", i%50), fmt.Sprintf("Note %d.md", i))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(fmt.Sprintf("# N%d\nlinks [[Note %d]] #tag%d\n", i, (i+1)%5000, i%7)), 0o644)
	}
	h := &fakeHost{}
	a := newApp(h, nil, normalizePrefs(prefs{}))
	start := time.Now()
	a.openVault(dir)
	if took := time.Since(start); took > 200*time.Millisecond || !a.indexing {
		t.Fatalf("openVault blocked %v", took)
	}
	tt := ui.NewTester(a.view, 1000, 700)
	tt.Frame() // the UI renders while indexing
	h.settle(t, func() bool { return !a.indexing })
	if len(a.ix.Notes) != 5000 || len(a.ix.Backlinks("d01/Note 1.md")) != 1 {
		t.Fatalf("notes %d", len(a.ix.Notes))
	}
	start = time.Now()
	a.openSwitcher()
	a.switcher.query = "note 4999"
	tt.Frame()
	if took := time.Since(start); took > 500*time.Millisecond {
		t.Errorf("switcher frame took %v", took)
	}
}

func TestPreviewSource(t *testing.T) {
	got := previewSource("a [[Note#Sec|lbl]] ![[pic.png]] [[Plain]] `[[code]]`")
	want := "a [lbl](<memo:Note?s=%23Sec>) ![pic.png](<memo:pic.png>) [Plain](<memo:Plain>) `[[code]]`"
	if got != want {
		t.Fatalf("\n%s\n%s", got, want)
	}
	if got := previewSource("---\ntags: [a]\n---\n# H\n"); got != "\n\n\n# H\n" {
		t.Fatalf("frontmatter: %q", got)
	}
	tgt, sub, ok := parseLinkURL("memo:Note?s=%23Sec")
	if !ok || tgt != "Note" || sub != "#Sec" {
		t.Fatal(tgt, sub)
	}
}

func TestLinkCompletions(t *testing.T) {
	a, _, _, _ := setup(t, map[string]string{"Rapat.md": "", "x/Dup.md": "", "y/Dup.md": ""})
	items := a.linkCompletions("rap", false)
	if len(items) == 0 || items[0].Insert != "Rapat]]" {
		t.Fatalf("%+v", items)
	}
	for _, it := range a.linkCompletions("dup", true) {
		if !strings.Contains(it.Insert, "/") {
			t.Fatalf("ambiguous name should insert its path: %+v", it)
		}
	}
}

func posEnd(d *doc) editor.Pos {
	n := d.buf.LineCount() - 1
	return editor.Pos{Line: n, Col: len(d.buf.Line(n))}
}

func TestFullScreenKeyAndHelp(t *testing.T) {
	a, _, tt, _ := setup(t, map[string]string{"a.md": ""})
	n := 0
	a.fullScreen = func() { n++ }
	tt.Key(0, ui.KeyF11)
	want := 1
	if runtime.GOOS == "darwin" {
		want = 0 // the native menu's role has the key
	}
	if n != want {
		t.Fatalf("F11 toggled full screen %d times, want %d", n, want)
	}
	a.run("fullscreen")
	if n != want+1 {
		t.Fatal("the fullscreen command did not toggle full screen")
	}
	tt.Key(ui.Cmd, ui.KeySlash)
	if !tt.HasText("Enter or exit full screen") || !tt.HasText(fullScreenKey().text()) {
		t.Fatal("help does not list full screen")
	}
}
