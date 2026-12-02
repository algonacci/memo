package main

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
	"github.com/egoist/mygo/ui/editor"
)

type shortcut struct {
	mods ui.Modifiers
	key  ui.Key
}

func (s shortcut) text() string { return ui.ShortcutText(s.mods, s.key) }

// cmd is one entry of the catalog behind shortcuts, the palette, the
// shortcut list and the native menu (UI-004).
type cmd struct {
	id, label string
	keys      shortcut
	// alt is an older key kept working beside keys (NAV-006).
	alt shortcut
	// keyName is the native menu's accelerator key; empty leaves the item
	// without one, so the editor keeps the key while it has the focus.
	keyName string
	enabled bool
	run     func()
}

var (
	paletteKey    = shortcut{ui.Cmd, ui.KeyK}
	paletteKeyOld = shortcut{ui.Cmd, ui.KeyP}
)

func (a *app) commands() []cmd {
	hasVault, hasDoc := a.v != nil, a.cur() != nil
	cur := func() string {
		if d := a.cur(); d != nil {
			return d.path
		}
		return ""
	}
	none := shortcut{}
	list := []cmd{
		{"switcher", "Open note (quick switcher)", shortcut{ui.Cmd, ui.KeyO}, none, "O", hasVault, a.openSwitcher},
		{"new", "New note", shortcut{ui.Cmd, ui.KeyN}, none, "N", hasVault, func() { a.newNoteIn(a.targetDir()) }},
		{"daily", "Open today's daily note", shortcut{ui.Cmd, ui.KeyD}, none, "D", hasVault, a.dailyNote},
		{"find", "Find in current view", shortcut{ui.Cmd, ui.KeyF}, none, "", hasVault, a.find},
		{"search", "Search in all notes", shortcut{ui.Cmd | ui.Shift, ui.KeyF}, none, "F", hasVault, a.showSearch},
		{"graph", "Open / close graph view", shortcut{ui.Cmd, ui.KeyG}, none, "G", hasVault, a.toggleGraph},
		{"toggle", "Toggle edit / preview", shortcut{ui.Cmd, ui.KeyE}, none, "E", hasDoc, a.toggleMode},
		{"split", "Edit and preview side by side", none, none, "", hasDoc, func() { a.setMode(modeSplit) }},
		{"left", "Toggle left sidebar", shortcut{ui.Cmd, ui.KeyB}, shortcut{ui.Cmd, ui.KeyBackslash}, "B", hasVault, a.toggleLeft},
		{"right", "Toggle right sidebar (backlinks, outline)", shortcut{ui.Cmd | ui.Shift, ui.KeyBackslash}, none, "", hasVault, a.toggleRight},
		{"rename", "Rename current note", shortcut{0, ui.KeyF2}, none, "", hasDoc, func() { a.startRename(cur()) }},
		{"delete", "Delete current note", none, none, "", hasDoc, func() { a.askTrash(cur()) }},
		{"reveal", "Reveal current note in file manager", none, none, "", hasDoc, func() { a.revealPath(cur()) }},
		{"close", "Close tab", shortcut{ui.Cmd, ui.KeyW}, none, "W", hasDoc, func() { a.closeTab(a.active) }},
		{"next", "Next tab", shortcut{ui.Ctrl, ui.KeyTab}, none, "", len(a.tabs) > 1, func() { a.cycleTab(1) }},
		{"prev", "Previous tab", shortcut{ui.Ctrl | ui.Shift, ui.KeyTab}, none, "", len(a.tabs) > 1, func() { a.cycleTab(-1) }},
		{"vault", "Open folder as vault…", none, none, "", true, a.pickVault},
		{"theme-system", "Theme: System", none, none, "", a.prefs.Theme != themeSystem, func() { a.setTheme(themeSystem) }},
		{"theme-light", "Theme: Light", none, none, "", a.prefs.Theme != themeLight, func() { a.setTheme(themeLight) }},
		{"theme-dark", "Theme: Dark", none, none, "", a.prefs.Theme != themeDark, func() { a.setTheme(themeDark) }},
		{"fullscreen", "Enter or exit full screen", fullScreenKey(), none, "", a.fullScreen != nil, func() { a.fullScreen() }},
		{"help", "Keyboard shortcuts", shortcut{ui.Cmd, ui.KeySlash}, none, "/", true, func() { a.help = true }},
	}
	return list
}

// fullScreenKey is the native role's key: Ctrl+Cmd+F on a Mac, F11 elsewhere.
func fullScreenKey() shortcut {
	if runtime.GOOS == "darwin" {
		return shortcut{ui.Ctrl | ui.Cmd, ui.KeyF}
	}
	return shortcut{0, ui.KeyF11}
}

// accelerator is the native menu's form of a catalog key.
func (k cmd) accelerator() string {
	if k.keyName == "" {
		return ""
	}
	s := ""
	if k.keys.mods&ui.Cmd != 0 {
		s += "CmdOrCtrl+"
	}
	if k.keys.mods&ui.Shift != 0 {
		s += "Shift+"
	}
	return s + k.keyName
}

func (a *app) modal() bool {
	return a.switcher.open || a.palette.Open || a.rename.open || a.newEntry.open || a.trash.open || a.help
}

// run is every way of running a command: shortcut, palette, menu. A dialog
// holds them, except full screen (NAV-003, NAV-004).
func (a *app) run(id string) {
	if a.closed || (a.modal() && id != "fullscreen") {
		return
	}
	for _, k := range a.commands() {
		if k.id == id && k.enabled {
			k.run()
			return
		}
	}
}

func (a *app) shortcuts(c *ui.Context) {
	// On macOS the View menu's role has Control+Command+F.
	if fs := fullScreenKey(); runtime.GOOS != "darwin" {
		c.OnShortcut(fs.mods, fs.key, func() { a.run("fullscreen") })
	}
	if a.modal() {
		return
	}
	c.OnShortcut(paletteKey.mods, paletteKey.key, a.openPalette)
	c.OnShortcut(paletteKeyOld.mods, paletteKeyOld.key, a.openPalette)
	c.OnShortcut(ui.Cmd, ui.KeyS, a.saveAll)
	for _, k := range a.commands() {
		if k.id == "fullscreen" {
			continue
		}
		for _, s := range []shortcut{k.keys, k.alt} {
			if s.key != ui.KeyUnknown {
				c.OnShortcut(s.mods, s.key, func() { a.run(k.id) })
			}
		}
	}
}

// editorBindings give app keys back from the editor's own bindings while
// it has the focus. Cmd+F stays the editor's find: the find of that view.
var editorBindings = []editor.Binding{
	{Mods: paletteKey.mods, Key: paletteKey.key, Command: editor.NoCommand},
	{Mods: paletteKeyOld.mods, Key: paletteKeyOld.key, Command: editor.NoCommand},
	{Mods: ui.Cmd, Key: ui.KeyO, Command: editor.NoCommand},
	{Mods: ui.Cmd, Key: ui.KeyD, Command: editor.NoCommand},
	{Mods: ui.Cmd, Key: ui.KeyE, Command: editor.NoCommand},
	{Mods: ui.Cmd, Key: ui.KeyG, Command: editor.NoCommand},
	{Mods: ui.Cmd, Key: ui.KeyN, Command: editor.NoCommand},
	{Mods: ui.Cmd, Key: ui.KeyW, Command: editor.NoCommand},
	{Mods: ui.Cmd, Key: ui.KeyB, Command: editor.NoCommand},
}

func (a *app) openPalette() {
	if a.closed || a.modal() {
		return
	}
	a.palette.Open = true
}

// find searches where the user is: the graph's filter, the note's editor,
// else the vault's search field.
func (a *app) find() {
	switch d := a.cur(); {
	case a.graphOpen:
		a.graphFilterField.Focus()
	case d != nil && a.mode != modePreview:
		d.st.Run(editor.Find)
	default:
		a.showSearch()
	}
}

func (a *app) toggleLeft() {
	a.left = !a.left
	a.savePrefs()
}

func (a *app) toggleRight() {
	a.right = !a.right
	a.savePrefs()
}

func (a *app) commandDialogs(c *ui.Context, p pal) {
	var items []command.Item
	for _, k := range a.commands() {
		items = append(items, command.Item{ID: k.id, Title: k.label,
			Shortcut: command.Shortcut{Mods: k.keys.mods, Key: k.keys.key}, Disabled: !k.enabled})
	}
	if id, ok := command.Palette(c, &a.palette, items); ok {
		a.run(id)
	}

	_, h := c.Size()
	dialog(c, p, &a.help, formWidth, "Keyboard shortcuts", func() {
		row := func(label, keys string) {
			ui.Row(c).FillWidth().Gap(12).Children(func() {
				ui.Text(c, label).TextColor(p.text).Grow(1).MinWidth(0).Wrap()
				ui.Text(c, keys).TextColor(p.muted).FontSize(hintFontSize).Shrink(0)
			})
		}
		ui.Scroll(c).FillWidth().MaxHeight(max(160, h-220)).Children(func() {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				row("Commands", paletteKey.text()+" / "+paletteKeyOld.text())
				for _, k := range a.commands() {
					if k.keys.key == ui.KeyUnknown {
						continue
					}
					keys := k.keys.text()
					if k.alt.key != ui.KeyUnknown {
						keys += " / " + k.alt.text()
					}
					row(k.label, keys)
				}
				row("Save now", ui.ShortcutText(ui.Cmd, ui.KeyS))
				// The modifier alone: "⌘" on a Mac, "Ctrl+" elsewhere.
				mod := strings.TrimSuffix(ui.ShortcutText(ui.Cmd, ui.KeyA), "A")
				row("Follow [[link]] in the editor", mod+"click")
				row("Link to a note (suggestions)", "[[")
				row("Move focus", "Tab / Shift+Tab")
				row("Close dialog", "Esc")
			})
		})
		ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
			button(c, p, secondary, "Close", func() { a.help = false }).AutoFocus()
		})
	})
}

// menu is installed on every OS (UI-011). Its items go through run, so a
// dialog holds them as it holds shortcuts (NAV-003, NAV-004).
func (a *app) menu() *mygo.Menu {
	item := func(id string) *mygo.MenuItem {
		for _, k := range a.commands() {
			if k.id == id {
				return &mygo.MenuItem{Label: k.label, Accelerator: k.accelerator(),
					Click: func(*mygo.MenuItem, *mygo.Window) { a.host.Update(func() { a.run(id) }) }}
			}
		}
		panic("menu: unknown command " + id)
	}
	commands := &mygo.MenuItem{Label: "Commands…", Accelerator: "CmdOrCtrl+K",
		Click: func(*mygo.MenuItem, *mygo.Window) { a.host.Update(a.openPalette) }}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "File", Submenu: []*mygo.MenuItem{item("new"), item("daily"), item("switcher"), item("vault"), item("close")}},
		{Role: mygo.RoleEditMenu},
		{Label: "View", Submenu: []*mygo.MenuItem{
			commands, item("toggle"), item("graph"), item("search"), item("left"),
			mygo.Separator(),
			// Not RoleViewMenu: it brings Reload on Cmd+R.
			{Role: mygo.RoleToggleFullScreen},
		}},
		{Role: mygo.RoleWindowMenu},
		{Label: "Help", Submenu: []*mygo.MenuItem{item("help")}},
	})
}
