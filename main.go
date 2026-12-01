package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type desktop struct{ win *mygo.Window }

func (d *desktop) Update(fn func()) {
	if d.win != nil {
		d.win.Update(fn)
	}
}
func (d *desktop) Close() { d.win.Close() }
func (d *desktop) PickFolder() (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: d.win, Title: "Open folder as vault", Directory: true, CreateDirectories: true})
	if len(paths) == 0 {
		return "", err
	}
	return paths[0], err
}
func (d *desktop) Trash(abs string) error { return mygo.Shell.TrashItem(abs) }
func (d *desktop) Reveal(abs string)      { mygo.Shell.ShowItemInFolder(abs) }
func (d *desktop) SetAppearance(theme string) {
	mygo.Theme.SetSource(mygo.ThemeSource(theme))
}

// Watch reports that something under root changed; the app rescans.
func (d *desktop) Watch(root string, changed func()) func() {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		w, err := mygo.WatchFiles(ctx, root, mygo.FileWatchOptions{
			Recursive: true, HintsOnly: true, Debounce: 150 * time.Millisecond,
			Ignore: func(p string, isDir bool) bool {
				return isDir && strings.HasPrefix(filepath.Base(p), ".")
			},
		})
		if err != nil {
			return
		}
		defer w.Close()
		for {
			if _, err := w.Next(ctx); err != nil {
				return
			}
			changed()
		}
	}()
	return cancel
}

var openURL = func(u string) { _ = mygo.Shell.OpenExternal(u) }

func main() {
	d := &desktop{}
	var a *app
	mygo.App.WhenReady(func() {
		dir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			dir = os.TempDir()
		}
		store, p := loadPrefs(filepath.Join(dir, "settings.json"))
		a = newApp(d, store, p)
		d.SetAppearance(p.Theme)
		d.win = mygo.NewWindow(mygo.WindowOptions{
			Title:                "Memo",
			TitleBarStyle:        mygo.TitleBarHidden,
			TitleBarHeight:       headerHeight,
			TrafficLightPosition: trafficLights,
			Width:                1200,
			Height:               780,
			MinWidth:             640,
			MinHeight:            420,
			StateKey:             "main",
			Content:              ui.View(a.view),
		})
		d.win.OnClosed(a.shutdown)
		a.fullScreen = d.win.ToggleFullScreen
		mygo.App.SetMenu(a.menu())
		if len(p.Recent) > 0 {
			if st, err := os.Stat(p.Recent[0]); err == nil && st.IsDir() {
				a.openVault(p.Recent[0])
			}
		}
		go func() {
			for range time.Tick(500 * time.Millisecond) {
				d.Update(a.tick)
			}
		}()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func (a *app) menu() *mygo.Menu {
	item := func(label, accel, id string) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Accelerator: accel, Click: func(*mygo.MenuItem, *mygo.Window) { a.host.Update(func() { a.run(id) }) }}
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "File", Submenu: []*mygo.MenuItem{
			item("New Note", "CmdOrCtrl+N", "new"),
			item("Daily Note", "CmdOrCtrl+D", "daily"),
			item("Open Note…", "CmdOrCtrl+O", "switcher"),
			item("Open Folder as Vault…", "", "vault"),
			item("Close Tab", "CmdOrCtrl+W", "close"),
		}},
		{Role: mygo.RoleEditMenu},
		{Label: "View", Submenu: []*mygo.MenuItem{
			{Label: "Command Palette…", Accelerator: "CmdOrCtrl+P", Click: func(*mygo.MenuItem, *mygo.Window) { a.host.Update(a.openPalette) }},
			item("Toggle Edit / Preview", "CmdOrCtrl+E", "toggle"),
			item("Graph View", "CmdOrCtrl+G", "graph"),
			item("Search in All Notes", "CmdOrCtrl+Shift+F", "search"),
			item("Keyboard Shortcuts", "CmdOrCtrl+/", "help"),
			mygo.Separator(),
			{Role: mygo.RoleToggleFullScreen},
		}},
		{Role: mygo.RoleWindowMenu},
	})
}
