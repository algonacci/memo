package main

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/algonacci/memo/vault"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

// invalidName reports characters Obsidian and the file systems refuse in
// note names.
func invalidName(name string) string {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return "Name is empty"
	case strings.HasPrefix(name, "."):
		return "Name cannot start with a dot"
	case strings.ContainsAny(name, `\/:*?"<>|#^[]`):
		return `Name cannot contain \ / : * ? " < > | # ^ [ ]`
	}
	return ""
}

// createNote makes rel (a vault path ending in .md) and opens it. An
// existing note is just opened.
func (a *app) createNote(rel, content string) {
	if a.v == nil {
		return
	}
	if a.ix.Notes[rel] != nil {
		a.openNote(rel, true)
		return
	}
	err := a.v.Create(rel, []byte(content))
	if err != nil && !errors.Is(err, fs.ErrExist) {
		a.report(err)
		return
	}
	b, _ := a.v.Read(rel)
	e := vault.Entry{Path: rel, Size: int64(len(b))}
	if abs, err := a.v.Abs(rel); err == nil {
		if st, err := os.Stat(abs); err == nil {
			e.MTime = st.ModTime().UnixNano()
		}
	}
	a.ix.Set(vault.NoteFrom(e, b))
	// A new note is for writing: preview would show it empty.
	if a.mode == modePreview {
		a.mode = modeEdit
	}
	a.openNote(rel, true)
}

// newNoteIn creates "Untitled.md" (or Untitled 1, 2, …) in dir.
func (a *app) newNoteIn(dir string) {
	if a.v == nil {
		return
	}
	a.createNote(a.freeName(dir, "Untitled", ".md"), "")
}

func (a *app) freeName(dir, base, ext string) string {
	for i := 0; ; i++ {
		name := base
		if i > 0 {
			name += " " + itoa(i)
		}
		p := joinRel(dir, name+ext)
		if a.ix.Notes[p] == nil && !a.ix.Dirs[p] && !a.ix.Images[p] {
			return p
		}
	}
}

func joinRel(dir, name string) string {
	if dir == "" || dir == "." {
		return name
	}
	return dir + "/" + name
}

// dailyNote opens today's YYYY-MM-DD.md at the vault's root, creating it.
func (a *app) dailyNote() {
	if a.v == nil {
		return
	}
	name := time.Now().Format("2006-01-02") + ".md"
	if r := a.ix.Resolve(strings.TrimSuffix(name, ".md"), name); r.OK {
		a.openNote(r.Path, true)
		return
	}
	a.createNote(name, "")
}

// followLink opens a wikilink's target from note `from`; a target that
// names nothing becomes a new note at the vault's root (decision 3).
func (a *app) followLink(target, subpath, from string) {
	if target == "" {
		if d := a.cur(); d != nil {
			a.goToSubpath(d, subpath)
		}
		return
	}
	r := a.ix.Resolve(target, from)
	if !r.OK {
		if vault.IsImage(target) {
			a.message = "No file " + target
			return
		}
		name := path.Base(strings.ReplaceAll(target, `\`, "/"))
		if msg := invalidName(strings.TrimSuffix(name, ".md")); msg != "" {
			a.message = msg
			return
		}
		if !vault.IsNote(name) {
			name += ".md"
		}
		a.createNote(name, "")
		return
	}
	if !vault.IsNote(r.Path) {
		if abs, err := a.v.Abs(r.Path); err == nil {
			a.host.Reveal(abs)
		}
		return
	}
	d := a.openNote(r.Path, true)
	if d != nil && subpath != "" {
		a.goToSubpath(d, subpath)
	}
}

// goToSubpath moves to "#Heading" or "#^block" in a note.
func (a *app) goToSubpath(d *doc, subpath string) {
	sub := strings.TrimPrefix(subpath, "#")
	if sub == "" {
		return
	}
	text := d.buf.String()
	line := -1
	if strings.HasPrefix(sub, "^") {
		for i, l := range strings.Split(text, "\n") {
			if strings.HasSuffix(strings.TrimSpace(l), " "+sub) || strings.TrimSpace(l) == sub {
				line = i
				break
			}
		}
	} else {
		want := markdown.Slug(sub)
		for _, h := range vault.Parse(text).Headings {
			if strings.EqualFold(h.Text, sub) || markdown.Slug(h.Text) == want {
				line = h.Line
				break
			}
		}
	}
	if line < 0 {
		a.message = "No " + subpath + " in " + d.path
		return
	}
	a.goToLine(d, line)
}

func (a *app) goToLine(d *doc, line int) {
	d.st.GoTo(editor.Pos{Line: line})
	d.st.ScrollTo(line)
	if a.mode == modePreview {
		// The preview scrolls to the block at that line by its heading.
		for _, h := range vault.Parse(d.buf.String()).Headings {
			if h.Line == line {
				d.md.Anchor = markdown.Slug(h.Text)
				d.md.AnchorVersion++
			}
		}
	}
	a.focusE = a.mode != modePreview
}

// linkAt returns the wikilink around a byte offset of a note's text.
func linkAt(text string, off int) (vault.Link, bool) {
	for _, l := range vault.Parse(text).Links {
		if off >= l.Start && off <= l.End {
			return l, true
		}
	}
	return vault.Link{}, false
}

// setupEditor wires a tab's editor: [[ completion of note names, Ctrl/
// Cmd+click on a link to follow it, and app shortcuts kept from the
// editor's own bindings.
func (a *app) setupEditor(d *doc) {
	d.st.Bindings = []editor.Binding{
		{Mods: ui.Cmd, Key: ui.KeyO, Command: editor.NoCommand},
		{Mods: ui.Cmd, Key: ui.KeyP, Command: editor.NoCommand},
		{Mods: ui.Cmd, Key: ui.KeyD, Command: editor.NoCommand},
		{Mods: ui.Cmd, Key: ui.KeyE, Command: editor.NoCommand},
		{Mods: ui.Cmd, Key: ui.KeyG, Command: editor.NoCommand},
		{Mods: ui.Cmd, Key: ui.KeyN, Command: editor.NoCommand},
		{Mods: ui.Cmd, Key: ui.KeyW, Command: editor.NoCommand},
	}
	d.st.OnDefinition = func(off int) {
		if l, ok := linkAt(d.buf.String(), off); ok {
			a.followLink(l.Target, l.Subpath, d.path)
		}
	}
	d.st.OnCompletion = func(r editor.CompletionRequest) {
		text := d.buf.String()
		lineStart := strings.LastIndexByte(text[:r.Offset], '\n') + 1
		before := text[lineStart:r.Offset]
		open := strings.LastIndex(before, "[[")
		if open < 0 || strings.Contains(before[open:], "]]") {
			return
		}
		typed := before[open+2:]
		if strings.ContainsAny(typed, "|#") {
			return
		}
		start := lineStart + open + 2
		closed := strings.HasPrefix(text[r.Offset:], "]]")
		items := a.linkCompletions(typed, closed)
		if len(items) > 0 {
			d.st.ShowCompletions(start, items)
		}
	}
}

func (a *app) linkCompletions(typed string, closed bool) []editor.Completion {
	type scored struct {
		p     string
		score int
	}
	var list []scored
	for p := range a.ix.Notes {
		if s, ok := vault.Fuzzy(typed, strings.TrimSuffix(p, ".md")); ok {
			list = append(list, scored{p, s})
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].score != list[j].score {
			return list[i].score > list[j].score
		}
		return list[i].p < list[j].p
	})
	var out []editor.Completion
	for _, s := range list[:min(len(list), 50)] {
		name := strings.TrimSuffix(path.Base(s.p), ".md")
		insert := name
		if r := a.ix.Resolve(name, ""); r.Ambiguous {
			insert = strings.TrimSuffix(s.p, ".md")
		}
		if !closed {
			insert += "]]"
		}
		out = append(out, editor.Completion{Label: name, Detail: path.Dir(s.p), Insert: insert, FilterText: typed + name, Kind: editor.CompletionModule})
	}
	return out
}

// headingStyles shows headings larger in the editor, as Obsidian's
// source mode does.
func (a *app) headingStyles(d *doc) {
	if v := d.buf.Version(); v != d.styled {
		d.styled = v
		var ls []editor.LineStyle
		for _, h := range vault.Parse(d.buf.String()).Headings {
			ls = append(ls, editor.LineStyle{Line: h.Line, Font: ui.Font{Size: [7]float32{0, 24, 20, 17, 15, 14, 14}[h.Level], Weight: 700}})
		}
		d.st.SetLineStyles(ls)
	}
}

// renameTo moves a note or folder and updates the links to it
// (MEMO-007). Open tabs are saved first so the index has their text.
func (a *app) renameTo(from, to string) {
	if from == to || a.v == nil {
		return
	}
	a.saveAllNow()
	if a.ix.Notes[to] != nil || a.ix.Dirs[to] || a.ix.Images[to] {
		a.message = to + " already exists"
		return
	}
	res, err := a.v.MoveWithLinks(a.ix, from, to)
	if err != nil {
		a.report(err)
		return
	}
	moves := a.ix.Moves(from, to)
	for _, d := range a.tabs {
		if np, ok := moves[d.path]; ok {
			d.path = np
			d.st.Label = "Note " + np
		}
	}
	if a.sel == from {
		a.sel = to
	}
	if a.open[from] {
		a.open[to] = true
	}
	a.message = "Renamed to " + path.Base(to)
	if n := len(res.Updated); n > 0 {
		a.message += " · links updated in " + plural(n, "note")
	}
	if n := len(res.Skipped); n > 0 {
		a.message += " · " + plural(n, "note") + " changed on disk, not updated: " + strings.Join(res.Skipped, ", ")
	}
	a.reloadIndexNow()
	for _, d := range a.tabs {
		if n := a.ix.Notes[d.path]; n != nil && n.Hash != d.diskHash {
			a.diskChanged(d, n)
		}
	}
	a.rememberTabs()
}

// saveAllNow writes dirty tabs synchronously, for operations that read
// every note right after.
func (a *app) saveAllNow() {
	for _, d := range a.tabs {
		if d.conflict != "" || !d.buf.Modified() {
			continue
		}
		cur, err := a.v.Read(d.path)
		if err != nil || vault.HashOf(cur) != d.diskHash {
			d.conflict = "changed"
			continue
		}
		snap := d.buf.Snapshot()
		var sb strings.Builder
		snap.WriteTo(&sb)
		data := vault.JoinBOM([]byte(sb.String()), d.bom)
		if err := a.v.Write(d.path, data); err != nil {
			a.report(err)
			continue
		}
		d.diskHash = vault.HashOf(data)
		d.buf.MarkSaved()
	}
}

// reloadIndexNow reads the vault again on the UI thread; used after a
// rename, which touches few files but moves paths around.
func (a *app) reloadIndexNow() {
	ix, err := vault.Load(a.v)
	if err != nil {
		a.report(err)
		return
	}
	a.ix = ix
}

// trashPath moves a note or folder to the system trash (MEMO-009).
func (a *app) trashPath(p string) {
	abs, err := a.v.Abs(p)
	if err != nil {
		a.report(err)
		return
	}
	if err := a.host.Trash(abs); err != nil {
		a.report(err)
		return
	}
	for i := len(a.tabs) - 1; i >= 0; i-- {
		if d := a.tabs[i]; d.path == p || strings.HasPrefix(d.path, p+"/") {
			d.buf.MarkSaved() // its file is in the trash: nothing to save
			a.tabs = append(a.tabs[:i], a.tabs[i+1:]...)
		}
	}
	a.active = min(a.active, len(a.tabs)-1)
	a.ix.Remove(p)
	a.message = "Moved " + path.Base(p) + " to the trash"
	a.rememberTabs()
}

func (a *app) newFolderIn(dir, name string) {
	if msg := invalidName(name); msg != "" {
		a.message = msg
		return
	}
	p := joinRel(dir, strings.TrimSpace(name))
	if err := a.v.Mkdir(p); err != nil {
		a.report(err)
		return
	}
	a.ix.Dirs[p] = true
	a.open[p] = true
	a.open[dir] = true
}

func (a *app) revealPath(p string) {
	if abs, err := a.v.Abs(p); err == nil {
		a.host.Reveal(abs)
	}
}

func vaultName(root string) string { return filepath.Base(root) }
