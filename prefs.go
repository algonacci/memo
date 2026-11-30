package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

const (
	themeSystem = "system"
	themeLight  = "light"
	themeDark   = "dark"
)

// prefs are Memo's own settings, in the app's config folder: nothing of
// them goes in a vault (MEMO-002).
type prefs struct {
	Theme     string              `json:"theme"`
	Mode      string              `json:"mode"`
	HideLeft  bool                `json:"hideLeft"`
	HideRight bool                `json:"hideRight"`
	Recent    []string            `json:"recent"` // vault roots, latest first
	Tabs      map[string][]string `json:"tabs"`   // root → open notes
}

func (p *prefs) addRecent(root string) {
	out := []string{root}
	for _, r := range p.Recent {
		if r != root && len(out) < 10 {
			out = append(out, r)
		}
	}
	p.Recent = out
}

func (p *prefs) forgetRecent(root string) {
	out := p.Recent[:0]
	for _, r := range p.Recent {
		if r != root {
			out = append(out, r)
		}
	}
	p.Recent = out
}

func (p *prefs) openTabs(root string) []string { return p.Tabs[root] }

func (p *prefs) setTabs(root string, tabs []string) {
	if p.Tabs == nil {
		p.Tabs = map[string][]string{}
	}
	p.Tabs[root] = tabs
}

func normalizePrefs(p prefs) prefs {
	switch p.Theme {
	case themeLight, themeDark:
	default:
		p.Theme = themeSystem
	}
	switch p.Mode {
	case modeEdit, modePreview, modeSplit:
	default:
		p.Mode = modeEdit
	}
	return p
}

type prefsStore struct {
	path    string
	mu      sync.Mutex
	version uint64
	writes  sync.WaitGroup
}

func loadPrefs(path string) (*prefsStore, prefs) {
	s := &prefsStore{path: path}
	var p prefs
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &p)
	}
	return s, normalizePrefs(p)
}

func (s *prefsStore) save(version uint64, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if version < s.version {
		return nil
	}
	s.version = version
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (a *app) savePrefs() {
	if a.store == nil {
		return
	}
	a.prefs.Mode = a.mode
	a.prefs.HideLeft, a.prefs.HideRight = !a.left, !a.right
	data, err := json.MarshalIndent(a.prefs, "", "  ")
	if err != nil {
		return
	}
	a.prefsVer++
	version, store := a.prefsVer, a.store
	store.writes.Add(1)
	go func() {
		defer store.writes.Done()
		if err := store.save(version, data); err != nil {
			a.host.Update(func() { a.report(err) })
		}
	}()
}
