package main

import (
	"errors"
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// UI-003, NAV: Primary+K opens the command palette and Primary+P still
// does; Enter runs the chosen command through the same guard.
func TestPaletteOnBothKeys(t *testing.T) {
	a, _, tt, _ := setup(t, map[string]string{"a.md": ""})
	for _, key := range []ui.Key{ui.KeyK, ui.KeyP} {
		tt.Key(ui.Cmd, key)
		tt.Frame()
		if !a.palette.Open {
			t.Fatalf("%s did not open the palette", ui.ShortcutText(ui.Cmd, key))
		}
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
	}
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Type("graph view")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.palette.Open || !a.graphOpen {
		t.Fatalf("palette open %v, graph open %v", a.palette.Open, a.graphOpen)
	}
}

// UI-004: every catalog shortcut is in the help, in the OS's key names.
func TestHelpListsCatalogShortcuts(t *testing.T) {
	a, _, tt, _ := setup(t, map[string]string{"a.md": ""})
	tt.Key(ui.Cmd, ui.KeySlash)
	tt.Frame()
	for _, k := range a.commands() {
		if k.keys.key == ui.KeyUnknown {
			continue
		}
		if !tt.HasText(k.label) || !strings.Contains(strings.Join(tt.Texts(), "\n"), k.keys.text()) {
			t.Errorf("help misses %q (%s)", k.label, k.keys.text())
		}
	}
}

// UI-011: the native menu holds Commands… on Primary+K and the shortcut list.
func TestMenuHasCommandsAndHelp(t *testing.T) {
	a, _, _, _ := setup(t, map[string]string{"a.md": ""})
	var commands, help bool
	for _, top := range a.menu().Items() {
		for _, it := range top.Submenu {
			commands = commands || (it.Label == "Commands…" && it.Accelerator == "CmdOrCtrl+K")
			help = help || (top.Label == "Help" && it.Label == "Keyboard shortcuts")
		}
	}
	if !commands || !help {
		t.Fatalf("commands %v, help %v", commands, help)
	}
}

// NAV: Primary+B hides the left sidebar like Primary+\ (UI-012: and it stays
// hidden after a restart).
func TestSidebarKeysAndPersistence(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"a.md": ""})
	path := filepath.Join(t.TempDir(), "settings.json")
	store, p := loadPrefs(path)
	h := &fakeHost{}
	a := newApp(h, store, p)
	a.openVault(dir)
	h.settle(t, func() bool { return !a.indexing })
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Frame()
	if a.left {
		t.Fatal("Primary+B did not hide the left sidebar")
	}
	tt.Key(ui.Cmd, ui.KeyBackslash)
	tt.Frame()
	if !a.left {
		t.Fatal("Primary+\\ no longer toggles the left sidebar")
	}
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Frame()
	store.writes.Wait()
	if _, again := loadPrefs(path); !again.HideLeft {
		t.Fatal("hidden sidebar not saved")
	}
}

// UI-002: the appearance choice survives a restart and draws the frame.
func TestThemeChoicePersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store, p := loadPrefs(path)
	a := newApp(&fakeHost{}, store, p)
	tt := ui.NewTester(a.view, 800, 520)
	a.run("theme-light")
	tt.Frame()
	store.writes.Wait()
	if _, again := loadPrefs(path); again.Theme != themeLight {
		t.Fatalf("restart has theme %q", again.Theme)
	}
	r, g, b, _ := tt.Image().At(400, 400).RGBA()
	if want := paletteFor(false).bg; uint8(r>>8) != want.R || uint8(g>>8) != want.G || uint8(b>>8) != want.B {
		t.Fatalf("background %d,%d,%d is not the light palette's", r>>8, g>>8, b>>8)
	}
}

// NAV: Primary+F finds in the current view; Primary+Shift+F searches all.
func TestFindKeys(t *testing.T) {
	a, _, tt, _ := setup(t, map[string]string{"a.md": ""})
	a.left = false
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if !a.left || a.side != sideSearch {
		t.Fatal("Primary+F without a note did not show search")
	}
	a.side = sideFiles
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	tt.Frame()
	if a.side != sideSearch {
		t.Fatal("Primary+Shift+F did not show search")
	}
}

// UI-005: Enter in the delete confirmation keeps the note.
func TestTrashConfirmEnterCancels(t *testing.T) {
	a, h, tt, _ := setup(t, map[string]string{"A.md": ""})
	a.openNote("A.md", false)
	a.run("delete")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(h.trashed) != 0 || a.trash.open {
		t.Fatalf("Enter trashed %v (open %v)", h.trashed, a.trash.open)
	}
}

// UI-006: an error stays until it is dismissed; a success is a toast.
func TestErrorStaysUntilDismissed(t *testing.T) {
	a, _, tt, _ := setup(t, map[string]string{"a.md": ""})
	a.report(errors.New("disk full"))
	tt.Frame()
	tt.Advance(15 * time.Second)
	tt.Frame()
	if !tt.HasText("disk full") {
		t.Fatal("error went away by itself")
	}
	if err := tt.Click("Dismiss"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("disk full") || a.err != "" {
		t.Fatal("Dismiss left the error")
	}
}

// UI-007: under Reduce Motion the graph settles before it is drawn.
func TestGraphSettlesAtOnceUnderReduceMotion(t *testing.T) {
	a, h, _, _ := setup(t, map[string]string{"a.md": "[[b]] [[c]]", "b.md": "[[c]]", "c.md": ""})
	tt := ui.NewTesterWith(a.view, 1200, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	a.run("graph")
	tt.Frame()
	h.settle(t, func() bool { return !a.fullGraph.running })
	if a.fullGraph.temp >= 0.5 {
		t.Fatalf("graph still moving: temp %v", a.fullGraph.temp)
	}
}

// UI-013: key names come from ui.ShortcutText, never a hand-written Mac
// glyph or "Cmd" that Linux and Windows would show as is.
func TestNoHandWrittenMacKeyNames(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		fset := token.NewFileSet()
		var s scanner.Scanner
		s.Init(fset.AddFile(name, -1, len(src)), src, nil, 0)
		for {
			pos, tok, lit := s.Scan()
			if tok == token.EOF {
				break
			}
			if tok == token.STRING && (strings.ContainsAny(lit, "⌘⌃⌥⇧") || strings.Contains(lit, "Cmd+")) {
				t.Errorf("%s: hand-written key name %s", fset.Position(pos), lit)
			}
		}
	}
}
