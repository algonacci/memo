package main

import (
	"context"
	"path"
	"sort"
	"strings"

	"github.com/algonacci/memo/vault"
	"github.com/egoist/mygo/ui"
)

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
	// The quick switcher finds notes; it is not the command palette.
	ui.DialogBase(c, &a.switcher.open, func(bd, pn ui.Element) {
		dialogPanel(c, p, bd, pn, 560)
		pn.Gap(8)
		matches := a.switcherMatches()
		q := strings.TrimSpace(a.switcher.query)
		create := q != "" && invalidName(q) == "" && a.ix.Resolve(q, "").Path == ""
		count := len(matches)
		if create {
			count++
		}
		in := textField(c, p, &a.switcher.query, "Find or create a note").Placeholder("Find or create a note…").AutoFocus()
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

	dialog(c, p, &a.rename.open, formWidth, "Rename", func() {
		if !a.rename.dir && vault.IsNote(a.rename.from) {
			ui.Text(c, "Links to this note in other notes are updated.").FontSize(hintFontSize).TextColor(p.muted).Wrap()
		}
		submit := func() {
			name := strings.TrimSpace(a.rename.name)
			if invalidName(name) != "" {
				return // the field says why
			}
			from := a.rename.from
			to := joinRel(dirOf(from), name)
			if !a.rename.dir && vault.IsNote(from) {
				to += ".md"
			}
			a.rename.open = false
			a.renameTo(from, to)
		}
		in := textField(c, p, &a.rename.name, "New name").AutoFocus()
		in.OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyEnter && k.Mods == 0 {
				submit()
				return true
			}
			return false
		})
		if msg := invalidName(a.rename.name); msg != "" {
			ui.Text(c, msg).FontSize(hintFontSize).TextColor(p.danger).Wrap()
		}
		ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
			button(c, p, secondary, "Cancel", func() { a.rename.open = false })
			button(c, p, primary, "Rename", submit)
		})
	})

	dialog(c, p, &a.newEntry.open, formWidth, "New folder", func() {
		submit := func() {
			a.newEntry.open = false
			a.newFolderIn(a.newEntry.dir, a.newEntry.name)
		}
		in := textField(c, p, &a.newEntry.name, "Folder name").Placeholder("Folder name").AutoFocus()
		in.OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyEnter && k.Mods == 0 {
				submit()
				return true
			}
			return false
		})
		ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
			button(c, p, secondary, "Cancel", func() { a.newEntry.open = false })
			button(c, p, primary, "Create", submit)
		})
	})

	if confirm(c, &a.trash.open, "Delete "+path.Base(a.trash.path)+"?",
		"It moves to the system trash, where you can restore it.", "Move to trash") {
		a.trashPath(a.trash.path)
	}

	a.commandDialogs(c, p)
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
	b := ui.ButtonBase(c).FillWidth().Justify(ui.Start).Padding(6, 8).Gap(8).Radius(radius).Label(label).FocusRing(false)
	switch {
	case selected:
		b.Background(p.sel).ScrollIntoView()
	case b.Hovered():
		b.Background(p.hover)
	}
	b.OnClick(fn).Children(body)
}
