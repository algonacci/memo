package main

import (
	"path"
	"sort"
	"strings"

	"github.com/algonacci/memo/vault"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

func (a *app) view(c *ui.Context) {
	p := paletteFor(isDark(c, a.prefs.Theme))
	c.SetTheme(appTheme(p))
	a.reduceMotion = c.Preferences().ReduceMotion
	a.shortcuts(c)
	// A success shows once as a toast; the view only hands it to MyGo.
	if a.toast != "" {
		c.Toast(a.toast)
		a.toast = ""
	}
	ui.Column(c).Fill().Background(p.bg).Children(func() {
		a.titlebar(c, p)
		if a.err != "" {
			ui.Row(c).FillWidth().Padding(8, 12).Children(func() {
				errorBanner(c, p, a.err, nil, func() { a.err = "" })
			})
		}
		if a.v == nil {
			a.welcome(c, p)
			return
		}
		ui.Row(c).Grow(1).MinHeight(0).FillWidth().AlignItems(ui.Stretch).Children(func() {
			if a.left {
				a.leftPanel(c, p)
			}
			ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Children(func() { a.workspace(c, p) })
			if a.right && a.cur() != nil {
				a.rightPanel(c, p)
			}
		})
		a.statusBar(c, p)
	})
	a.dialogs(c, p)
}

func (a *app) titlebar(c *ui.Context, p pal) {
	w, _ := c.Size()
	header(c).Gap(4).Background(p.bar).BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
		ui.Row(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
			if a.v != nil {
				iconButton(c, p, icLeft, "Toggle left sidebar", ui.ShortcutText(ui.Cmd, ui.KeyB), a.left, func() { a.run("left") })
			}
			vb := ui.ButtonBase(c).Height(controlHeight).Padding(0, 8).Gap(6).Radius(radius).Label("Vaults").Tooltip("Switch vault").TextColor(p.text).MinWidth(0)
			if vb.Hovered() {
				vb.Background(p.hover)
			}
			vb.PopoverMenuButton(func(m *ui.Menu) { a.vaultMenu(m) }).Children(func() {
				ui.Icon(c, icVault).FontSize(16).TextColor(p.accent).Shrink(0)
				name := "Memo"
				if a.v != nil {
					name = vaultName(a.v.Root)
				}
				ui.Text(c, name).FontSize(13).FontWeight(600).SingleLine().MinWidth(0)
			})
		})
		if a.v != nil {
			switchKey := ui.ShortcutText(ui.Cmd, ui.KeyO)
			sb := ui.ButtonBase(c).Width(min(420, max(160, w*0.34))).Height(controlHeight).Padding(0, 10).Gap(6).Radius(radius).
				Border(1, p.line).Background(p.panel).Label("Quick switcher").Tooltip("Open note (" + switchKey + ")").FocusRing(false).Shrink(1).MinWidth(0)
			if sb.Hovered() {
				sb.Background(p.hover)
			}
			sb.OnClick(a.openSwitcher).Children(func() {
				ui.Icon(c, icSearch).FontSize(14).TextColor(p.muted).Shrink(0)
				ui.Text(c, "Search notes…").FontSize(12).TextColor(p.muted).SingleLine().MinWidth(0).Grow(1)
				ui.Text(c, switchKey).FontSize(11).TextColor(p.faint).Shrink(0)
			})
		}
		ui.Row(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Justify(ui.End).Children(func() {
			if a.v != nil {
				modeKey := ui.ShortcutText(ui.Cmd, ui.KeyE)
				iconButton(c, p, icEdit, "Edit", modeKey, a.mode == modeEdit, func() { a.setMode(modeEdit) })
				iconButton(c, p, icSplit, "Edit and preview", "", a.mode == modeSplit, func() { a.setMode(modeSplit) })
				iconButton(c, p, icEye, "Preview", modeKey, a.mode == modePreview, func() { a.setMode(modePreview) })
				ui.Box(c).Width(8)
				iconButton(c, p, icGraph, "Graph view", ui.ShortcutText(ui.Cmd, ui.KeyG), a.graphOpen, a.toggleGraph)
				iconButton(c, p, icRight, "Toggle right sidebar", ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyBackslash), a.right, func() { a.run("right") })
			}
			iconButton(c, p, icCommand, "Commands", paletteKey.text(), a.palette.Open, a.openPalette)
		})
	})
}

func (a *app) vaultMenu(m *ui.Menu) {
	if m.Item("Open folder as vault…").Chosen() {
		a.pickVault()
	}
	if len(a.prefs.Recent) > 0 {
		m.Separator()
	}
	for _, r := range a.prefs.Recent {
		label := vaultName(r) + "  —  " + r
		if a.v != nil && r == a.v.Root {
			label = "✓ " + label
		}
		if m.Item(label).Chosen() {
			a.openVault(r)
		}
	}
	m.Separator()
	if m.Item("Theme: System").Chosen() {
		a.setTheme(themeSystem)
	}
	if m.Item("Theme: Light").Chosen() {
		a.setTheme(themeLight)
	}
	if m.Item("Theme: Dark").Chosen() {
		a.setTheme(themeDark)
	}
}

func (a *app) pickVault() {
	dir, err := a.host.PickFolder()
	if err != nil {
		a.report(err)
		return
	}
	if dir != "" {
		a.openVault(dir)
	}
}

func (a *app) setMode(m string) {
	a.mode = m
	a.focusE = m != modePreview
	a.savePrefs()
}

func (a *app) welcome(c *ui.Context, p pal) {
	ui.Column(c).Grow(1).FillWidth().Center().Gap(14).Padding(24).Children(func() {
		ui.Icon(c, icVault).FontSize(48).TextColor(p.accent)
		ui.Text(c, "Memo").FontSize(26).FontWeight(700).TextColor(p.text)
		ui.Text(c, "Notes as plain Markdown files in a folder, linked with [[wikilinks]].").FontSize(14).TextColor(p.muted).Wrap().TextAlign(ui.Center)
		button(c, p, primary, "Open folder as vault", a.pickVault).AutoFocus()
		if len(a.prefs.Recent) > 0 {
			ui.Box(c).Height(8)
			sectionTitle(c, p, "RECENT VAULTS")
			ui.Column(c).Width(420).Gap(2).Children(func() {
				for _, r := range a.prefs.Recent {
					c.Key(r)
					b := ui.ButtonBase(c).FillWidth().Padding(6, 10).Radius(radius).Justify(ui.Start).Label("Open vault " + r).Column().Gap(2)
					if b.Hovered() || b.FocusVisible() {
						b.Background(p.hover)
					}
					b.ContextMenu(func(m *ui.Menu) {
						if m.Item("Remove from list").Chosen() {
							a.prefs.forgetRecent(r)
							a.savePrefs()
						}
					})
					b.OnClick(func() { a.openVault(r) }).Children(func() {
						ui.Text(c, vaultName(r)).FontSize(13).FontWeight(600).TextColor(p.text).SingleLine()
						ui.Text(c, r).FontSize(11).TextColor(p.muted).SingleLine().MinWidth(0)
					})
				}
			})
		}
	})
}

// ---- left panel ----

func (a *app) leftPanel(c *ui.Context, p pal) {
	ui.Column(c).Width(260).Shrink(0).MinHeight(0).Background(p.panel).BorderWidth(0, 1, 0, 0).BorderColor(p.line).Children(func() {
		ui.Row(c).Height(36).FillWidth().Padding(0, 6).Gap(2).Children(func() {
			iconButton(c, p, icFiles, "Files", "", a.side == sideFiles, func() { a.side = sideFiles })
			iconButton(c, p, icSearch, "Search", ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyF), a.side == sideSearch, func() { a.side = sideSearch })
			iconButton(c, p, icTag, "Tags", "", a.side == sideTags, func() { a.side = sideTags })
			ui.Spacer(c)
			if a.side == sideFiles {
				iconButton(c, p, icNewNote, "New note", ui.ShortcutText(ui.Cmd, ui.KeyN), false, func() { a.newNoteIn(a.targetDir()) })
				iconButton(c, p, icNewFolder, "New folder", "", false, func() { a.startNewFolder(a.targetDir()) })
				iconButton(c, p, icCalendar, "Today's daily note", ui.ShortcutText(ui.Cmd, ui.KeyD), false, a.dailyNote)
			}
		})
		switch a.side {
		case sideSearch:
			a.searchPanel(c, p)
		case sideTags:
			a.tagsPanel(c, p)
		default:
			a.filesPanel(c, p)
		}
	})
}

// targetDir is the folder new notes go in from the files panel: the
// selected folder, or the selected note's.
func (a *app) targetDir() string {
	if a.sel == "" {
		return ""
	}
	if a.ix.Dirs[a.sel] {
		return a.sel
	}
	if d := path.Dir(a.sel); d != "." {
		return d
	}
	return ""
}

type treeItem struct {
	path string
	dir  bool
}

func (a *app) children() map[string][]treeItem {
	kids := map[string][]treeItem{}
	add := func(p string, dir bool) {
		parent := path.Dir(p)
		if parent == "." {
			parent = ""
		}
		kids[parent] = append(kids[parent], treeItem{p, dir})
	}
	for d := range a.ix.Dirs {
		add(d, true)
	}
	for n := range a.ix.Notes {
		add(n, false)
	}
	for i := range a.ix.Images {
		add(i, false)
	}
	for _, list := range kids {
		sort.Slice(list, func(i, j int) bool {
			if list[i].dir != list[j].dir {
				return list[i].dir
			}
			return strings.ToLower(path.Base(list[i].path)) < strings.ToLower(path.Base(list[j].path))
		})
	}
	return kids
}

func (a *app) filesPanel(c *ui.Context, p pal) {
	if a.indexing {
		ui.Text(c, "Indexing…").FontSize(12).TextColor(p.muted).Padding(8, 14)
		return
	}
	kids := a.children()
	scroll := ui.Scroll(c).Grow(1).MinHeight(0).FillWidth().ContextMenu(func(m *ui.Menu) { a.dirMenu(m, "") })
	if scroll.DoubleClicked() {
		a.newNoteIn("")
	}
	scroll.Children(func() {
		ui.Column(c).FillWidth().Padding(2, 6, 24, 6).Children(func() {
			if len(kids[""]) == 0 {
				ui.Text(c, "No notes yet. Double-click here or press "+ui.ShortcutText(ui.Cmd, ui.KeyN)+".").FontSize(12).TextColor(p.muted).Wrap().Padding(8)
			}
			for _, it := range kids[""] {
				a.treeRow(c, p, kids, it, 0)
			}
		})
	})
}

func (a *app) treeRow(c *ui.Context, p pal, kids map[string][]treeItem, it treeItem, depth int) {
	c.Key(it.path)
	name := path.Base(it.path)
	if !it.dir && vault.IsNote(name) {
		name = strings.TrimSuffix(name, path.Ext(name))
	}
	cur := a.cur()
	b := ui.ButtonBase(c).Height(26).FillWidth().Justify(ui.Start).Padding(0, 6, 0, float32(4+depth*14)).Gap(4).Radius(radius).
		Label(map[bool]string{true: "Folder ", false: "Note "}[it.dir] + it.path).Tooltip(it.path).FocusRing(false)
	switch {
	case cur != nil && cur.path == it.path:
		b.Background(p.sel)
	case a.sel == it.path:
		b.Background(p.hover)
	case b.Hovered():
		b.Background(p.hover)
	}
	b.OnShortcut(0, ui.KeyF2, func() { a.startRename(it.path) })
	b.OnShortcut(0, ui.KeyDelete, func() { a.askTrash(it.path) })
	if it.dir {
		b.ContextMenu(func(m *ui.Menu) { a.sel = it.path; a.dirMenu(m, it.path) })
	} else {
		b.ContextMenu(func(m *ui.Menu) { a.sel = it.path; a.fileMenu(m, it.path) })
	}
	b.OnClick(func() {
		a.sel = it.path
		switch {
		case it.dir:
			a.open[it.path] = !a.open[it.path]
		case vault.IsNote(it.path):
			a.openNote(it.path, false)
		default:
			a.revealPath(it.path)
		}
	}).Children(func() {
		switch {
		case it.dir && a.open[it.path]:
			ui.Icon(c, icChevronD).FontSize(14).TextColor(p.muted).Shrink(0)
		case it.dir:
			ui.Icon(c, icChevronR).FontSize(14).TextColor(p.muted).Shrink(0)
		default:
			ui.Box(c).Width(14).Shrink(0)
		}
		col := p.text
		if !it.dir && !vault.IsNote(it.path) {
			col = p.muted
		}
		ui.Text(c, name).FontSize(13).TextColor(col).SingleLine().MinWidth(0)
	})
	if it.dir && a.open[it.path] {
		for _, k := range kids[it.path] {
			a.treeRow(c, p, kids, k, depth+1)
		}
	}
}

func (a *app) dirMenu(m *ui.Menu, dir string) {
	if m.Item("New note").Chosen() {
		a.newNoteIn(dir)
	}
	if m.Item("New folder").Chosen() {
		a.startNewFolder(dir)
	}
	if dir == "" {
		return
	}
	m.Separator()
	if m.Item("Rename…").Chosen() {
		a.startRename(dir)
	}
	if m.Item("Reveal in file manager").Chosen() {
		a.revealPath(dir)
	}
	m.Separator()
	if m.Item("Delete").Chosen() {
		a.askTrash(dir)
	}
}

func (a *app) fileMenu(m *ui.Menu, p string) {
	if vault.IsNote(p) && m.Item("Open").Chosen() {
		a.openNote(p, true)
	}
	if m.Item("Rename…").Chosen() {
		a.startRename(p)
	}
	if m.Item("Reveal in file manager").Chosen() {
		a.revealPath(p)
	}
	m.Separator()
	if m.Item("Delete").Chosen() {
		a.askTrash(p)
	}
}

func (a *app) searchPanel(c *ui.Context, p pal) {
	ui.Column(c).Padding(0, 8, 6, 8).FillWidth().Children(func() {
		in := ui.TextInput(c, &a.search.query).Placeholder("Search in all notes…").Label("Search notes").FillWidth()
		if a.side == sideSearch && a.search.focus {
			in.AutoFocus()
			a.search.focus = false
		}
		if in.Changed() {
			a.runSearch()
		}
	})
	ui.Scroll(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Padding(0, 6, 16, 6).Children(func() {
			if a.search.query != "" && len(a.search.hits) == 0 && !a.search.busy {
				ui.Text(c, "No results").FontSize(12).TextColor(p.muted).Padding(8)
			}
			last := ""
			for i, h := range a.search.hits {
				c.Key(i)
				if h.Path != last {
					last = h.Path
					ui.Text(c, strings.TrimSuffix(h.Path, ".md")).FontSize(12).FontWeight(700).TextColor(p.text).SingleLine().Padding(8, 6, 2, 6)
				}
				if h.Line < 0 {
					continue
				}
				b := ui.ButtonBase(c).FillWidth().Justify(ui.Start).Padding(3, 6, 3, 14).Radius(radius).Label("Result " + h.Path + ":" + itoa(h.Line+1)).FocusRing(false)
				if b.Hovered() {
					b.Background(p.hover)
				}
				b.OnClick(func() {
					if d := a.openNote(h.Path, true); d != nil {
						a.goToLine(d, h.Line)
					}
				}).Children(func() {
					ui.Text(c, h.Text).FontSize(12).TextColor(p.muted).SingleLine().MinWidth(0)
				})
			}
		})
	})
}

func (a *app) tagsPanel(c *ui.Context, p pal) {
	tags := a.ix.Tags()
	ui.Scroll(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Padding(2, 6, 16, 6).Children(func() {
			if len(tags) == 0 {
				ui.Text(c, "No #tags yet.").FontSize(12).TextColor(p.muted).Padding(8)
			}
			for _, t := range tags {
				c.Key(t.Tag)
				open := a.open["#"+t.Tag]
				b := ui.ButtonBase(c).Height(26).FillWidth().Justify(ui.Start).Padding(0, 8, 0, 4).Gap(4).Radius(radius).Label("Tag #" + t.Tag).FocusRing(false)
				if b.Hovered() {
					b.Background(p.hover)
				}
				b.OnClick(func() { a.open["#"+t.Tag] = !open }).Children(func() {
					ic := icChevronR
					if open {
						ic = icChevronD
					}
					ui.Icon(c, ic).FontSize(14).TextColor(p.muted).Shrink(0)
					ui.Text(c, "#"+t.Tag).FontSize(13).TextColor(p.accent).SingleLine().Grow(1).MinWidth(0)
					ui.Text(c, itoa(len(t.Notes))).FontSize(11).TextColor(p.muted)
				})
				if open {
					for _, n := range t.Notes {
						a.noteLink(c, p, n, 22)
					}
				}
			}
		})
	})
}

func (a *app) noteLink(c *ui.Context, p pal, n string, indent float32) {
	c.Key(n)
	b := ui.ButtonBase(c).Height(24).FillWidth().Justify(ui.Start).Padding(0, 6, 0, indent).Radius(radius).Label("Open " + n).Tooltip(n).FocusRing(false)
	if b.Hovered() {
		b.Background(p.hover)
	}
	b.OnClick(func() { a.openNote(n, true) }).Children(func() {
		ui.Text(c, strings.TrimSuffix(path.Base(n), ".md")).FontSize(13).TextColor(p.text).SingleLine().MinWidth(0)
	})
}

// ---- workspace ----

func (a *app) workspace(c *ui.Context, p pal) {
	if a.graphOpen {
		a.graphView(c, p)
		return
	}
	a.tabStrip(c, p)
	d := a.cur()
	if d == nil {
		ui.Column(c).Grow(1).FillWidth().Center().Gap(10).Children(func() {
			ui.Text(c, "No note open").FontSize(16).TextColor(p.muted)
			k := func(key ui.Key) string { return ui.ShortcutText(ui.Cmd, key) }
			ui.Text(c, k(ui.KeyO)+" open a note · "+k(ui.KeyN)+" new note · "+k(ui.KeyD)+" daily note · "+paletteKey.text()+" commands").FontSize(12).TextColor(p.faint)
		})
		return
	}
	if d.conflict != "" {
		a.conflictBar(c, p, d)
	}
	a.headingStyles(d)
	switch a.mode {
	case modePreview:
		a.preview(c, p, d).Grow(1).FillWidth().MinHeight(0)
	case modeSplit:
		ui.SplitPercent(c, &d.split, func() { a.editorView(c, p, d) }, func() { a.preview(c, p, d).Fill() }).Grow(1).FillWidth().MinHeight(0)
	default:
		a.editorView(c, p, d)
	}
}

func (a *app) tabStrip(c *ui.Context, p pal) {
	if len(a.tabs) == 0 {
		return
	}
	ui.ScrollHorizontal(c).Height(34).FillWidth().Shrink(0).Background(p.panel).BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
		ui.Row(c).Height(34).Padding(0, 4).Gap(2).AlignItems(ui.Center).Children(func() {
			for i, d := range a.tabs {
				c.Key(d.path)
				name := strings.TrimSuffix(path.Base(d.path), ".md")
				t := ui.ButtonBase(c).Height(28).Padding(0, 4, 0, 10).Gap(4).Radius(radius).Label("Tab " + name).Tooltip(d.path).FocusRing(false).MaxWidth(220)
				switch {
				case i == a.active:
					t.Background(p.bg).Border(1, p.line)
				case t.Hovered():
					t.Background(p.hover)
				}
				t.ContextMenu(func(m *ui.Menu) {
					if m.Item("Close").Chosen() {
						a.closeTab(i)
					}
					if m.Item("Close others").Chosen() {
						a.closeOthers(i)
					}
					if m.Item("Rename…").Chosen() {
						a.startRename(d.path)
					}
				})
				t.OnClick(func() { a.active = i; a.sel = d.path; a.focusE = true }).Children(func() {
					col := p.muted
					if i == a.active {
						col = p.text
					}
					ui.Text(c, name).FontSize(12).TextColor(col).SingleLine().MinWidth(0)
					mark := "  "
					if d.buf.Modified() {
						mark = "●"
					}
					ui.Text(c, mark).FontSize(9).TextColor(p.muted).Shrink(0)
					x := ui.ButtonBase(c).Size(18, 18).Center().Radius(4).Label("Close " + name).Tooltip("Close " + name).TextColor(p.muted)
					if x.Hovered() {
						x.Background(p.hover)
					}
					x.OnClick(func() { a.closeTab(i) }).Children(func() { ui.Icon(c, icClose).FontSize(12) })
				})
			}
		})
	})
}

func (a *app) closeOthers(keep int) {
	d := a.tabs[keep]
	for i := len(a.tabs) - 1; i >= 0; i-- {
		if a.tabs[i] != d {
			a.closeTab(i)
		}
	}
}

func (a *app) conflictBar(c *ui.Context, p pal, d *doc) {
	msg := "This note changed on disk while you had unsaved edits. Nothing is saved until you choose."
	disk, mine := "Use disk version", "Keep mine"
	if d.conflict == "deleted" {
		msg = "This note was deleted or moved outside Memo."
		disk, mine = "Close tab", "Save mine again"
	}
	ui.Row(c).FillWidth().Padding(8, 12).Gap(8).Background(p.panel).BorderWidth(0, 0, 1, 0).BorderColor(p.warn).Children(func() {
		ui.Text(c, msg).FontSize(12).TextColor(p.warn).Wrap().Grow(1).MinWidth(0)
		button(c, p, secondary, disk, func() { a.resolveConflict(d, "disk") })
		button(c, p, primary, mine, func() { a.resolveConflict(d, "mine") })
	})
}

func (a *app) editorView(c *ui.Context, p pal, d *doc) {
	c.Key("editor:" + d.path)
	e := editor.View(c, d.st).Grow(1).FillWidth().MinHeight(0)
	if a.focusE && a.mode != modePreview {
		e.AutoFocus()
		a.focusE = false
	}
}

func (a *app) preview(c *ui.Context, p pal, d *doc) ui.Element {
	c.Key("preview:" + d.path)
	src := previewSource(d.buf.String())
	if d.md.Theme == nil || d.md.Theme.Link != p.accent {
		d.md.Theme = &markdown.Theme{Link: p.accent}
	}
	return ui.Scroll(c).MinHeight(0).Background(p.bg).Children(func() {
		ui.Column(c).FillWidth().Padding(20, 28, 48, 28).MaxWidth(820).AlignSelf(ui.Center).Children(func() {
			markdown.View(c, src, &d.md)
		})
	})
}

// ---- right panel ----

func (a *app) rightPanel(c *ui.Context, p pal) {
	d := a.cur()
	ui.Column(c).Width(270).Shrink(0).MinHeight(0).Background(p.panel).BorderWidth(0, 0, 0, 1).BorderColor(p.line).Children(func() {
		ui.Scroll(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Padding(10, 8, 24, 8).Gap(4).Children(func() {
				bls := a.ix.Backlinks(d.path)
				sectionTitle(c, p, "BACKLINKS · "+itoa(len(bls))).Padding(0, 6, 4, 6)
				if len(bls) == 0 {
					ui.Text(c, "No other note links here.").FontSize(12).TextColor(p.muted).Padding(0, 6, 8, 6)
				}
				last := ""
				for i, bl := range bls {
					c.Key("bl" + itoa(i))
					if bl.From != last {
						last = bl.From
						a.noteLink(c, p, bl.From, 6)
					}
					snippet := a.lineOf(bl.From, bl.Link.Line)
					b := ui.ButtonBase(c).FillWidth().Justify(ui.Start).Padding(2, 6, 4, 14).Radius(radius).Label("Backlink in " + bl.From).FocusRing(false)
					if b.Hovered() {
						b.Background(p.hover)
					}
					b.OnClick(func() {
						if nd := a.openNote(bl.From, true); nd != nil {
							a.goToLine(nd, bl.Link.Line)
						}
					}).Children(func() {
						ui.Text(c, snippet).FontSize(12).TextColor(p.muted).Wrap().MaxLines(3).MinWidth(0)
					})
				}
				if !a.prefs.Graph.HideMini {
					ui.Box(c).Height(14)
					a.miniGraph(c, p, d.path)
				}
				ui.Box(c).Height(14)
				heads := vault.Parse(d.buf.String()).Headings
				sectionTitle(c, p, "OUTLINE").Padding(0, 6, 4, 6)
				if len(heads) == 0 {
					ui.Text(c, "No headings.").FontSize(12).TextColor(p.muted).Padding(0, 6)
				}
				for i, h := range heads {
					c.Key("h" + itoa(i))
					b := ui.ButtonBase(c).Height(24).FillWidth().Justify(ui.Start).Padding(0, 6, 0, float32(6+(h.Level-1)*12)).Radius(radius).Label("Heading " + h.Text).FocusRing(false)
					if b.Hovered() {
						b.Background(p.hover)
					}
					b.OnClick(func() { a.goToLine(d, h.Line) }).Children(func() {
						ui.Text(c, h.Text).FontSize(12).TextColor(p.text).SingleLine().MinWidth(0)
					})
				}
			})
		})
	})
}

func (a *app) lineOf(p string, line int) string {
	n := a.ix.Notes[p]
	if n == nil {
		return ""
	}
	lines := strings.Split(n.Text, "\n")
	if line < 0 || line >= len(lines) {
		return ""
	}
	return strings.TrimSpace(lines[line])
}

func (a *app) statusBar(c *ui.Context, p pal) {
	ui.Row(c).Height(24).FillWidth().Padding(0, 12).Gap(14).Background(p.bar).BorderWidth(1, 0, 0, 0).BorderColor(p.line).Children(func() {
		ui.Text(c, a.message).FontSize(11).TextColor(p.muted).SingleLine().Grow(1).MinWidth(0)
		if d := a.cur(); d != nil {
			text := d.buf.String()
			ui.Text(c, plural(len(strings.Fields(text)), "word")).FontSize(11).TextColor(p.muted)
			state := "Saved"
			switch {
			case d.conflict != "":
				state = "Not saved: conflict"
			case d.saving:
				state = "Saving…"
			case d.buf.Modified():
				state = "Edited"
			}
			ui.Text(c, state).FontSize(11).TextColor(p.muted)
		}
		ui.Text(c, plural(len(a.ix.Notes), "note")).FontSize(11).TextColor(p.muted)
	})
}
