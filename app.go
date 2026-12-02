package main

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"strings"
	"time"

	"github.com/algonacci/memo/vault"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

// host is what the app needs from the desktop; tests use a fake.
// Update queues fn on the UI thread; it is not synchronous.
type host interface {
	Update(fn func())
	Close()
	PickFolder() (string, error)
	Trash(abs string) error
	Reveal(abs string)
	SetAppearance(theme string)
	Watch(root string, changed func()) (stop func())
}

const (
	modeEdit    = "edit"
	modePreview = "preview"
	modeSplit   = "split"

	sideFiles  = "files"
	sideSearch = "search"
	sideTags   = "tags"
)

// doc is an open note.
type doc struct {
	path     string
	buf      *editor.Buffer
	st       *editor.State
	md       markdown.Options
	bom      bool
	diskHash vault.Hash
	// conflict: the file changed (or went away) on disk while this tab
	// had unsaved edits; nothing is written until the user chooses.
	conflict string
	saving   bool
	version  uint64 // buffer version last seen by autosave
	changed  time.Time
	styled   uint64 // buffer version the heading styles were made for
	split    float32
}

type app struct {
	// fullScreen enters or leaves full screen; main sets it.
	fullScreen func()
	host       host
	prefs      prefs
	store      *prefsStore
	prefsVer   uint64

	v                       *vault.Vault
	ix                      *vault.Index
	gen                     uint64 // bumps on each vault open: late results of an old vault are dropped
	indexing                bool
	stopWatch               func()
	rescanning, rescanAgain bool

	open   map[string]bool // expanded folders
	sel    string          // selected tree row
	tabs   []*doc
	active int
	mode   string
	left   bool
	side   string
	right  bool
	// message is the status bar's state (indexing, note count); err shows
	// in a banner until dismissed (UI-006); toast is a success the next
	// frame shows once.
	message, err, toast string
	closed              bool
	reduceMotion        bool

	search struct {
		query string
		hits  []vault.Hit
		gen   uint64
		busy  bool
		focus bool
	}
	switcher struct {
		open    bool
		query   string
		sel     int
		createN bool
	}
	palette command.State
	rename  struct {
		open bool
		from string
		name string
		dir  bool
	}
	newEntry struct {
		open   bool
		dir    string
		name   string
		folder bool
	}
	trash struct {
		open bool
		path string
	}
	help bool

	graphOpen   bool
	graphFilter string
	// graphFilterField is the graph's filter input, for Cmd+F.
	graphFilterField ui.Handle
	fullGraph        *graphPane
	mini             *graphPane
	focusE           bool // give the active editor the keyboard next frame
}

func newApp(h host, store *prefsStore, p prefs) *app {
	a := &app{host: h, store: store, prefs: p, open: map[string]bool{}, mode: modePreview, left: !p.HideLeft, right: !p.HideRight, side: sideFiles, fullGraph: newPane(), mini: newPane()}
	a.palette = command.State{Label: "Commands", Placeholder: "Search commands…", EmptyText: "No matching commands"}
	return a
}

func (a *app) cur() *doc {
	if a.active >= 0 && a.active < len(a.tabs) {
		return a.tabs[a.active]
	}
	return nil
}

func (a *app) report(err error) {
	if err != nil {
		a.err = err.Error()
	}
}

// openVault switches to a folder: tabs of the old vault are saved and
// closed, and the new one is indexed on a goroutine.
func (a *app) openVault(dir string) {
	v, err := vault.Open(dir)
	if err != nil {
		a.report(err)
		return
	}
	a.saveAll()
	if a.stopWatch != nil {
		a.stopWatch()
		a.stopWatch = nil
	}
	a.gen++
	a.v, a.ix, a.tabs, a.active, a.sel = v, vault.NewIndex(), nil, -1, ""
	a.open = map[string]bool{}
	a.search.query, a.search.hits = "", nil
	a.graphOpen, a.fullGraph, a.mini = false, newPane(), newPane()
	a.indexing = true
	a.message = "Indexing " + path.Base(strings.ReplaceAll(v.Root, `\`, "/")) + "…"
	a.prefs.addRecent(v.Root)
	a.savePrefs()
	gen := a.gen
	go func() {
		start := time.Now()
		ix, err := vault.Load(v)
		a.host.Update(func() {
			if gen != a.gen || a.closed {
				return
			}
			a.indexing = false
			if err != nil {
				a.report(err)
				return
			}
			a.ix = ix
			a.message = plural(len(ix.Notes), "note") + " indexed in " + time.Since(start).Round(time.Millisecond).String()
			for _, p := range a.prefs.openTabs(v.Root) {
				if ix.Notes[p] != nil {
					a.openNote(p, false)
				}
			}
		})
	}()
	a.stopWatch = a.host.Watch(v.Root, func() { a.host.Update(a.rescan) })
}

func plural(n int, w string) string {
	s := itoa(n) + " " + w
	if n != 1 {
		s += "s"
	}
	return s
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

// rescan follows changes made outside Memo: files whose size or time
// changed are read again, on a goroutine, and the index and open tabs
// follow (MEMO-005, MEMO-012).
func (a *app) rescan() {
	if a.v == nil || a.indexing || a.closed {
		return
	}
	if a.rescanning {
		a.rescanAgain = true
		return
	}
	a.rescanning = true
	v, gen := a.v, a.gen
	known := map[string][2]int64{}
	for p, n := range a.ix.Notes {
		known[p] = [2]int64{n.MTime, n.Size}
	}
	go func() {
		entries, err := v.Scan()
		var changed []*vault.Note
		seen := map[string]bool{}
		dirs, images := map[string]bool{}, map[string]bool{}
		for _, e := range entries {
			seen[e.Path] = true
			switch {
			case e.Dir:
				dirs[e.Path] = true
			case vault.IsNote(e.Path):
				if k, ok := known[e.Path]; ok && k == [2]int64{e.MTime, e.Size} {
					continue
				}
				if b, err := v.ReadScanned(e); err == nil {
					changed = append(changed, vault.NoteFrom(e, b))
				}
			default:
				images[e.Path] = true
			}
		}
		a.host.Update(func() {
			a.rescanning = false
			if gen != a.gen || a.closed {
				return
			}
			if err == nil {
				a.applyRescan(changed, seen, dirs, images)
			}
			if a.rescanAgain {
				a.rescanAgain = false
				a.rescan()
			}
		})
	}()
}

func (a *app) applyRescan(changed []*vault.Note, seen, dirs, images map[string]bool) {
	for p := range a.ix.Notes {
		if !seen[p] {
			delete(a.ix.Notes, p)
			if d := a.tabFor(p); d != nil && !d.saving {
				d.conflict = "deleted"
			}
		}
	}
	for _, n := range changed {
		a.ix.Notes[n.Path] = n
		if d := a.tabFor(n.Path); d != nil {
			a.diskChanged(d, n)
		}
	}
	a.ix.Dirs, a.ix.Images = dirs, images
	a.ix.Relink()
}

// diskChanged is a tab's file changing on disk. Without local edits the
// tab shows the new text; with them, the user is asked (MEMO-005).
func (a *app) diskChanged(d *doc, n *vault.Note) {
	if n.Hash == d.diskHash || d.saving {
		return
	}
	if d.buf.Modified() {
		d.conflict = "changed"
		return
	}
	d.buf.Set(n.Text)
	d.buf.MarkSaved()
	d.diskHash = n.Hash
	d.conflict = ""
}

func (a *app) tabFor(p string) *doc {
	for _, d := range a.tabs {
		if d.path == p {
			return d
		}
	}
	return nil
}

// openNote shows a note in a tab, opening one when needed.
func (a *app) openNote(p string, focus bool) *doc {
	for i, d := range a.tabs {
		if d.path == p {
			a.active = i
			a.sel = p
			a.focusE = focus
			return d
		}
	}
	n := a.ix.Notes[p]
	if n == nil {
		return nil
	}
	b, err := a.v.Read(p)
	if err != nil {
		a.report(err)
		return nil
	}
	text, bom := vault.SplitBOM(b)
	d := &doc{path: p, bom: bom, diskHash: vault.HashOf(b), split: 50, styled: ^uint64(0)}
	d.buf = editor.NewBuffer(text)
	d.buf.SetLanguage(editor.LanguageFor("note.md"))
	d.version = d.buf.Version()
	d.st = &editor.State{Buffer: d.buf, SoftWrap: true, NoFolding: false, Label: "Note " + p, Placeholder: "Start writing…"}
	a.setupEditor(d)
	a.setupPreview(d)
	a.tabs = append(a.tabs, d)
	a.active = len(a.tabs) - 1
	a.sel = p
	a.focusE = focus
	for dir := path.Dir(p); dir != "."; dir = path.Dir(dir) {
		a.open[dir] = true
	}
	a.rememberTabs()
	return d
}

func (a *app) rememberTabs() {
	if a.v == nil {
		return
	}
	var ps []string
	for _, d := range a.tabs {
		ps = append(ps, d.path)
	}
	a.prefs.setTabs(a.v.Root, ps)
	a.savePrefs()
}

// closeTab saves and closes a tab.
func (a *app) closeTab(i int) {
	if i < 0 || i >= len(a.tabs) {
		return
	}
	a.save(a.tabs[i])
	a.tabs = append(a.tabs[:i], a.tabs[i+1:]...)
	if a.active >= len(a.tabs) || a.active > i {
		a.active--
	}
	if a.active < 0 && len(a.tabs) > 0 {
		a.active = 0
	}
	a.rememberTabs()
}

// tick runs every half second: tabs idle for a moment after an edit are
// saved.
func (a *app) tick() {
	if a.closed {
		return
	}
	now := time.Now()
	for _, d := range a.tabs {
		if v := d.buf.Version(); v != d.version {
			d.version, d.changed = v, now
		}
		if d.buf.Modified() && now.Sub(d.changed) >= 700*time.Millisecond {
			a.save(d)
		}
	}
}

func (a *app) saveAll() {
	for _, d := range a.tabs {
		a.save(d)
	}
}

// save writes a tab's text if it changed, unless its file changed on
// disk since it was read or last saved (MEMO-005). The write is atomic
// (MEMO-004) and off the UI thread; line endings and the BOM are kept
// (MEMO-011).
func (a *app) save(d *doc) {
	if a.v == nil || d.saving || d.conflict != "" || !d.buf.Modified() {
		return
	}
	snap := d.buf.Snapshot()
	var out bytes.Buffer
	snap.WriteTo(&out)
	data := vault.JoinBOM(out.Bytes(), d.bom)
	v, gen, expect, p := a.v, a.gen, d.diskHash, d.path
	d.saving = true
	done := make(chan struct{})
	go func() {
		defer close(done)
		cur, rerr := v.Read(p)
		var err error
		conflict := ""
		switch {
		case errors.Is(rerr, fs.ErrNotExist):
			conflict = "deleted"
		case rerr != nil:
			err = rerr
		case vault.HashOf(cur) != expect:
			conflict = "changed"
		default:
			err = v.Write(p, data)
		}
		var st os.FileInfo
		if err == nil && conflict == "" {
			if abs, aerr := v.Abs(p); aerr == nil {
				st, _ = os.Stat(abs)
			}
		}
		a.host.Update(func() {
			d.saving = false
			if gen != a.gen {
				return
			}
			if conflict != "" {
				d.conflict = conflict
				return
			}
			if err != nil {
				a.report(err)
				return
			}
			d.diskHash = vault.HashOf(data)
			if d.buf.Version() == snap.Version() {
				d.buf.MarkSaved()
			}
			e := vault.Entry{Path: p}
			if st != nil {
				e.MTime, e.Size = st.ModTime().UnixNano(), st.Size()
			}
			a.ix.Set(vault.NoteFrom(e, data))
		})
	}()
	if a.closed {
		<-done // quitting: the write must finish before the process ends
	}
}

// resolveConflict applies the user's choice for a tab whose file changed
// on disk: "disk" loads the file, "mine" writes the tab over it.
func (a *app) resolveConflict(d *doc, choice string) {
	b, err := a.v.Read(d.path)
	switch {
	case choice == "disk" && err == nil:
		text, bom := vault.SplitBOM(b)
		d.buf.Set(text)
		d.buf.MarkSaved()
		d.bom, d.diskHash, d.conflict = bom, vault.HashOf(b), ""
	case choice == "disk":
		a.closeTabOf(d)
	case choice == "mine":
		if err == nil {
			d.diskHash = vault.HashOf(b)
		} else {
			// Gone from disk: write it back as a new file.
			if werr := a.v.Create(d.path, nil); werr != nil {
				a.report(werr)
				return
			}
			d.diskHash = vault.HashOf(nil)
		}
		d.conflict = ""
		a.save(d)
	}
}

func (a *app) closeTabOf(d *doc) {
	for i, t := range a.tabs {
		if t == d {
			d.conflict = ""
			d.buf.MarkSaved()
			a.closeTab(i)
			return
		}
	}
}

// shutdown runs once the window is gone: unsaved edits are written.
func (a *app) shutdown() {
	if a.closed {
		return
	}
	a.closed = true
	if a.stopWatch != nil {
		a.stopWatch()
	}
	a.saveAll()
	if a.store != nil {
		a.store.writes.Wait()
	}
}

// background runs work off the UI thread and applies its result on it,
// unless the vault changed meanwhile.
func (a *app) background(work func(ctx context.Context) func()) {
	gen := a.gen
	go func() {
		apply := work(context.Background())
		a.host.Update(func() {
			if gen == a.gen && !a.closed && apply != nil {
				apply()
			}
		})
	}()
}

// setTheme saves the choice and gives it to the native menus and dialogs
// (UI-002); the view draws in it from the next frame.
func (a *app) setTheme(t string) {
	a.prefs.Theme = t
	a.host.SetAppearance(t)
	a.savePrefs()
}
