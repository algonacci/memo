package main

import (
	"context"
	"path"
	"runtime"
	"sort"
	"strings"

	"github.com/algonacci/memo/vault"
	"github.com/egoist/mygo/ui"
)

type command struct {
	id, label, keys string
	enabled         bool
	run             func()
}

// commands is the one catalog behind shortcuts, the palette and the
// shortcuts help.
func (a *app) commands() []command {
	hasVault, hasDoc := a.v != nil, a.cur() != nil
	cur := func() string {
		if d := a.cur(); d != nil {
			return d.path
		}
		return ""
	}
	return []command{
		{"switcher", "Open note (quick switcher)", keyHint("O"), hasVault, a.openSwitcher},
		{"new", "New note", keyHint("N"), hasVault, func() { a.newNoteIn(a.targetDir()) }},
		{"daily", "Open today's daily note", keyHint("D"), hasVault, a.dailyNote},
		{"search", "Search in all notes", keyHint("Shift+F"), hasVault, a.showSearch},
		{"graph", "Open / close graph view", keyHint("G"), hasVault, a.toggleGraph},
		{"toggle", "Toggle edit / preview", keyHint("E"), hasDoc, a.toggleMode},
		{"split", "Edit and preview side by side", "", hasDoc, func() { a.setMode(modeSplit) }},
		{"left", "Toggle left sidebar", keyHint("\\"), hasVault, func() { a.left = !a.left; a.savePrefs() }},
		{"right", "Toggle right sidebar (backlinks, outline)", keyHint("Shift+\\"), hasVault, func() { a.right = !a.right; a.savePrefs() }},
		{"rename", "Rename current note", "F2", hasDoc, func() { a.startRename(cur()) }},
		{"delete", "Delete current note", "", hasDoc, func() { a.askTrash(cur()) }},
		{"reveal", "Reveal current note in file manager", "", hasDoc, func() { a.revealPath(cur()) }},
		{"close", "Close tab", keyHint("W"), hasDoc, func() { a.closeTab(a.active) }},
		{"next", "Next tab", "Ctrl+Tab", len(a.tabs) > 1, func() { a.cycleTab(1) }},
		{"prev", "Previous tab", "Ctrl+Shift+Tab", len(a.tabs) > 1, func() { a.cycleTab(-1) }},
		{"vault", "Open folder as vault…", "", true, a.pickVault},
		{"theme-system", "Theme: System", "", true, func() { a.setTheme(themeSystem) }},
		{"theme-light", "Theme: Light", "", true, func() { a.setTheme(themeLight) }},
		{"theme-dark", "Theme: Dark", "", true, func() { a.setTheme(themeDark) }},
		{"fullscreen", "Enter or exit full screen", fullScreenHint(), a.fullScreen != nil, func() { a.fullScreen() }},
		{"help", "Keyboard shortcuts", keyHint("/"), true, func() { a.help = true }},
	}
}

func (a *app) modal() bool {
	return a.switcher.open || a.palette.open || a.rename.open || a.newEntry.open || a.trash.open || a.help
}

func (a *app) run(id string) {
	for _, cmd := range a.commands() {
		if cmd.id == id && cmd.enabled {
			cmd.run()
			return
		}
	}
}

func (a *app) shortcuts(c *ui.Context) {
	if a.modal() {
		return
	}
	bind := func(m ui.Modifiers, k ui.Key, id string) { c.OnShortcut(m, k, func() { a.run(id) }) }
	bind(ui.Cmd, ui.KeyO, "switcher")
	bind(ui.Cmd, ui.KeyN, "new")
	bind(ui.Cmd, ui.KeyD, "daily")
	bind(ui.Cmd|ui.Shift, ui.KeyF, "search")
	bind(ui.Cmd, ui.KeyE, "toggle")
	bind(ui.Cmd, ui.KeyG, "graph")
	bind(ui.Cmd, ui.KeyBackslash, "left")
	bind(ui.Cmd|ui.Shift, ui.KeyBackslash, "right")
	bind(ui.Cmd, ui.KeyW, "close")
	bind(ui.Ctrl, ui.KeyTab, "next")
	bind(ui.Ctrl|ui.Shift, ui.KeyTab, "prev")
	bind(ui.Cmd, ui.KeySlash, "help")
	bind(0, ui.KeyF2, "rename")
	// On macOS the View menu's role has Control+Command+F.
	if runtime.GOOS != "darwin" {
		bind(0, ui.KeyF11, "fullscreen")
	}
	c.OnShortcut(ui.Cmd, ui.KeyP, a.openPalette)
	c.OnShortcut(ui.Cmd, ui.KeyS, a.saveAll)
}

func (a *app) toggleMode() {
	if a.mode == modePreview {
		a.setMode(modeEdit)
	} else {
		a.setMode(modePreview)
	}
}

func (a *app) cycleTab(step int) {
	if n := len(a.tabs); n > 0 {
		a.active = ((a.active+step)%n + n) % n
		a.sel = a.tabs[a.active].path
		a.focusE = true
	}
}

func (a *app) showSearch() {
	a.left, a.side, a.search.focus = true, sideSearch, true
	if d := a.cur(); d != nil {
		if s := strings.TrimSpace(d.st.SelectedText()); s != "" && !strings.Contains(s, "\n") {
			a.search.query = s
			a.runSearch()
		}
	}
}

// runSearch searches on a goroutine; a later query supersedes it.
func (a *app) runSearch() {
	a.search.gen++
	gen, q := a.search.gen, a.search.query
	if strings.TrimSpace(q) == "" {
		a.search.hits, a.search.busy = nil, false
		return
	}
	docs := make([]vault.Doc, 0, len(a.ix.Notes))
	for p, n := range a.ix.Notes {
		docs = append(docs, vault.Doc{Path: p, Text: n.Text})
	}
	a.search.busy = true
	a.background(func(ctx context.Context) func() {
		hits := vault.Search(ctx, docs, q, 500)
		return func() {
			if gen == a.search.gen {
				a.search.hits, a.search.busy = hits, false
			}
		}
	})
}

func (a *app) openSwitcher() {
	if a.v == nil || a.modal() {
		return
	}
	a.switcher.open, a.switcher.query, a.switcher.sel = true, "", 0
}

func (a *app) openPalette() {
	if a.modal() {
		return
	}
	a.palette.open, a.palette.query, a.palette.sel = true, "", 0
}

func (a *app) startRename(p string) {
	if p == "" || a.v == nil {
		return
	}
	name := path.Base(p)
	if vault.IsNote(name) {
		name = strings.TrimSuffix(name, path.Ext(name))
	}
	a.rename.open, a.rename.from, a.rename.name, a.rename.dir = true, p, name, a.ix.Dirs[p]
}

func (a *app) startNewFolder(dir string) {
	a.newEntry.open, a.newEntry.dir, a.newEntry.name, a.newEntry.folder = true, dir, "", true
}

func (a *app) askTrash(p string) {
	if p != "" {
		a.trash.open, a.trash.path = true, p
	}
}

type match struct {
	path  string
	score int
}

// switcherMatches ranks notes by name and path, recent tabs first when
// nothing is typed.
func (a *app) switcherMatches() []match {
	q := strings.TrimSpace(a.switcher.query)
	var out []match
	if q == "" {
		for i := len(a.tabs) - 1; i >= 0; i-- {
			out = append(out, match{a.tabs[i].path, 0})
		}
		seen := map[string]bool{}
		for _, m := range out {
			seen[m.path] = true
		}
		for _, p := range a.ix.NotePaths() {
			if !seen[p] && len(out) < 200 {
				out = append(out, match{p, 0})
			}
		}
		return out
	}
	for p, n := range a.ix.Notes {
		best := -1 << 30
		if s, ok := vault.Fuzzy(q, n.Name); ok {
			best = s + 20 // the name counts more than the folder
		}
		cands := append([]string{strings.TrimSuffix(p, ".md")}, n.Parsed.Aliases...)
		for _, s := range cands {
			if sc, ok := vault.Fuzzy(q, s); ok && sc > best {
				best = sc
			}
		}
		if best > -1<<30 {
			out = append(out, match{p, best})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].score != out[j].score {
			return out[i].score > out[j].score
		}
		return out[i].path < out[j].path
	})
	return out[:min(len(out), 200)]
}

func (a *app) dialogs(c *ui.Context, p pal) {
	w, _ := c.Size()
	panel := func(panel ui.Element, width float32) {
		panel.Width(min(width, w-32)).Padding(14).Gap(8).Radius(10).Background(p.panel).Border(1, p.line)
	}
	backdrop := func(b ui.Element) { b.Background(ui.RGBA(0, 0, 0, 0.45)) }

	ui.DialogBase(c, &a.switcher.open, func(bd, pn ui.Element) {
		backdrop(bd)
		panel(pn, 560)
		matches := a.switcherMatches()
		q := strings.TrimSpace(a.switcher.query)
		create := q != "" && invalidName(q) == "" && a.ix.Resolve(q, "").Path == ""
		count := len(matches)
		if create {
			count++
		}
		in := ui.TextInputBase(c, &a.switcher.query).Label("Find or create a note").Placeholder("Find or create a note…").FillWidth().AutoFocus().Padding(6, 8).Radius(6).Background(p.bg).Border(1, p.line)
		if in.Changed() {
			a.switcher.sel = 0
		}
		a.switcher.sel = max(0, min(a.switcher.sel, count-1))
		choose := func(i int) {
			a.switcher.open = false
			if i < len(matches) {
				a.openNote(matches[i].path, true)
			} else if create {
				a.createNote(q+".md", "")
			}
		}
		listKeys(in, &a.switcher.sel, count, func() { choose(a.switcher.sel) })
		ui.Scroll(c).MaxHeight(380).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				for i, m := range matches {
					c.Key(m.path)
					name := strings.TrimSuffix(path.Base(m.path), ".md")
					row(c, p, i == a.switcher.sel, "Open "+m.path, func() { choose(i) }, func() {
						ui.Text(c, name).FontSize(13).TextColor(p.text).SingleLine().MinWidth(0)
						if dir := path.Dir(m.path); dir != "." {
							ui.Text(c, dir).FontSize(11).TextColor(p.muted).SingleLine().MinWidth(0)
						}
					})
				}
				if create {
					c.Key("create")
					row(c, p, a.switcher.sel == len(matches), "Create "+q, func() { choose(len(matches)) }, func() {
						ui.Text(c, "Create note \""+q+"\"").FontSize(13).TextColor(p.accent).SingleLine().MinWidth(0)
					})
				}
			})
		})
		ui.Text(c, "↑↓ choose · Enter open · Esc close").FontSize(11).TextColor(p.faint)
	})

	ui.DialogBase(c, &a.palette.open, func(bd, pn ui.Element) {
		backdrop(bd)
		panel(pn, 520)
		var cmds []command
		for _, cmd := range a.commands() {
			if _, ok := vault.Fuzzy(a.palette.query, cmd.label); ok && cmd.enabled {
				cmds = append(cmds, cmd)
			}
		}
		in := ui.TextInputBase(c, &a.palette.query).Label("Search commands").Placeholder("Type a command…").FillWidth().AutoFocus().Padding(6, 8).Radius(6).Background(p.bg).Border(1, p.line)
		if in.Changed() {
			a.palette.sel = 0
		}
		a.palette.sel = max(0, min(a.palette.sel, len(cmds)-1))
		choose := func(i int) {
			a.palette.open = false
			if i < len(cmds) {
				cmds[i].run()
			}
		}
		listKeys(in, &a.palette.sel, len(cmds), func() { choose(a.palette.sel) })
		ui.Scroll(c).MaxHeight(380).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				for i, cmd := range cmds {
					c.Key(cmd.id)
					row(c, p, i == a.palette.sel, cmd.label, func() { choose(i) }, func() {
						ui.Text(c, cmd.label).FontSize(13).TextColor(p.text).SingleLine().Grow(1).MinWidth(0)
						if cmd.keys != "" {
							ui.Text(c, cmd.keys).FontSize(11).TextColor(p.muted).Shrink(0)
						}
					})
				}
				if len(cmds) == 0 {
					ui.Text(c, "No matching commands").FontSize(12).TextColor(p.muted).Padding(6)
				}
			})
		})
	})

	ui.DialogBase(c, &a.rename.open, func(bd, pn ui.Element) {
		backdrop(bd)
		panel(pn, 440)
		ui.Text(c, "Rename").FontSize(15).FontWeight(700).TextColor(p.text)
		if !a.rename.dir && vault.IsNote(a.rename.from) {
			ui.Text(c, "Links to this note in other notes are updated.").FontSize(12).TextColor(p.muted).Wrap()
		}
		submit := func() {
			name := strings.TrimSpace(a.rename.name)
			if msg := invalidName(name); msg != "" {
				a.message = msg
				return
			}
			from := a.rename.from
			to := joinRel(dirOf(from), name)
			if !a.rename.dir && vault.IsNote(from) {
				to += ".md"
			} else if !a.rename.dir {
				to = joinRel(dirOf(from), name)
			}
			a.rename.open = false
			a.renameTo(from, to)
		}
		in := ui.TextInputBase(c, &a.rename.name).Label("New name").FillWidth().AutoFocus().Padding(6, 8).Radius(6).Background(p.bg).Border(1, p.line)
		in.OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyEnter && k.Mods == 0 {
				submit()
				return true
			}
			return false
		})
		if msg := invalidName(a.rename.name); msg != "" {
			ui.Text(c, msg).FontSize(12).TextColor(p.warn)
		}
		ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
			textButton(c, p, "Cancel", false, func() { a.rename.open = false })
			textButton(c, p, "Rename", true, submit)
		})
	})

	ui.DialogBase(c, &a.newEntry.open, func(bd, pn ui.Element) {
		backdrop(bd)
		panel(pn, 420)
		ui.Text(c, "New folder").FontSize(15).FontWeight(700).TextColor(p.text)
		submit := func() {
			a.newEntry.open = false
			a.newFolderIn(a.newEntry.dir, a.newEntry.name)
		}
		in := ui.TextInputBase(c, &a.newEntry.name).Label("Folder name").Placeholder("Folder name").FillWidth().AutoFocus().Padding(6, 8).Radius(6).Background(p.bg).Border(1, p.line)
		in.OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyEnter && k.Mods == 0 {
				submit()
				return true
			}
			return false
		})
		ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
			textButton(c, p, "Cancel", false, func() { a.newEntry.open = false })
			textButton(c, p, "Create", true, submit)
		})
	})

	ui.DialogBase(c, &a.trash.open, func(bd, pn ui.Element) {
		backdrop(bd)
		panel(pn, 420)
		ui.Text(c, "Delete "+path.Base(a.trash.path)+"?").FontSize(15).FontWeight(700).TextColor(p.text).Wrap()
		ui.Text(c, "It moves to the system trash, where you can restore it.").FontSize(12).TextColor(p.muted).Wrap()
		ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
			textButton(c, p, "Cancel", false, func() { a.trash.open = false }).AutoFocus()
			textButton(c, p, "Move to trash", true, func() { a.trash.open = false; a.trashPath(a.trash.path) })
		})
	})

	ui.DialogBase(c, &a.help, func(bd, pn ui.Element) {
		backdrop(bd)
		panel(pn, 480)
		ui.Text(c, "Keyboard shortcuts").FontSize(15).FontWeight(700).TextColor(p.text)
		rows := [][2]string{{keyHint("P"), "Command palette"}}
		for _, cmd := range a.commands() {
			if cmd.keys != "" {
				rows = append(rows, [2]string{cmd.keys, cmd.label})
			}
		}
		rows = append(rows, [2]string{keyHint("click") + " on [[link]]", "Follow link in the editor"}, [2]string{"[[", "Link to a note (suggestions)"})
		for _, r := range rows {
			ui.Row(c).FillWidth().Gap(12).Children(func() {
				ui.Text(c, r[0]).FontSize(12).TextColor(p.accent).Width(150).Shrink(0)
				ui.Text(c, r[1]).FontSize(12).TextColor(p.text).Wrap().MinWidth(0)
			})
		}
		textButton(c, p, "Close", false, func() { a.help = false }).AutoFocus()
	})
}

func dirOf(p string) string {
	if d := path.Dir(p); d != "." {
		return d
	}
	return ""
}

// listKeys gives a dialog's input ↑↓ and Enter over its list.
func listKeys(in ui.Element, sel *int, n int, enter func()) {
	in.OnTextKey(func(k ui.TextKey) bool {
		if k.Mods != 0 {
			return false
		}
		switch k.Key {
		case ui.KeyDown:
			*sel = min(*sel+1, max(0, n-1))
		case ui.KeyUp:
			*sel = max(0, *sel-1)
		case ui.KeyEnter:
			if n > 0 {
				enter()
			}
		default:
			return false
		}
		return true
	})
}

func row(c *ui.Context, p pal, selected bool, label string, fn func(), body func()) {
	b := ui.ButtonBase(c).FillWidth().Justify(ui.Start).Padding(6, 8).Gap(8).Radius(6).Label(label).FocusRing(false)
	switch {
	case selected:
		b.Background(p.sel).ScrollIntoView()
	case b.Hovered():
		b.Background(p.hover)
	}
	b.OnClick(fn).Children(body)
}
