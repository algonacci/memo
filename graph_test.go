package main

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/algonacci/memo/vault"
	"github.com/egoist/mygo/ui"
)

func indexFrom(t *testing.T, files map[string]string) *vault.Index {
	t.Helper()
	dir := t.TempDir()
	writeFiles(t, dir, files)
	v, _ := vault.Open(dir)
	ix, err := vault.Load(v)
	if err != nil {
		t.Fatal(err)
	}
	return ix
}

func edgeNames(g vault.Graph) []string {
	var out []string
	for _, e := range g.Edges {
		a, b := g.Nodes[e[0]].ID, g.Nodes[e[1]].ID
		if a > b {
			a, b = b, a
		}
		out = append(out, a+"—"+b)
	}
	sort.Strings(out)
	return out
}

// GRAPH-001: one edge per pair of notes linked either way.
func TestGraphEdgesMatchLinks(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	names := []string{"A", "B", "C", "D", "E", "x/F", "x/A"}
	for iter := 0; iter < 100; iter++ {
		files := map[string]string{}
		for _, n := range names {
			if r.Intn(4) > 0 {
				var b strings.Builder
				for j := 0; j < r.Intn(5); j++ {
					fmt.Fprintf(&b, "[[%s]] ", names[r.Intn(len(names))])
				}
				files[n+".md"] = b.String()
			}
		}
		ix := indexFrom(t, files)
		g := ix.Graph(vault.GraphOptions{Orphans: true})
		want := map[string]bool{}
		for p, n := range ix.Notes {
			for _, l := range n.Parsed.Links {
				if res := ix.Resolve(l.Target, p); res.OK && res.Path != p {
					a, b := "n:"+p, "n:"+res.Path
					if a > b {
						a, b = b, a
					}
					want[a+"—"+b] = true
				}
			}
		}
		var w []string
		for k := range want {
			w = append(w, k)
		}
		sort.Strings(w)
		if got := edgeNames(g); strings.Join(got, ",") != strings.Join(w, ",") {
			t.Fatalf("iter %d: edges %v, want %v", iter, got, w)
		}
		if len(g.Nodes) != len(ix.Notes) {
			t.Fatalf("nodes %d, notes %d", len(g.Nodes), len(ix.Notes))
		}
	}
}

// GRAPH-002, GRAPH-007
func TestGraphLocalAndToggles(t *testing.T) {
	ix := indexFrom(t, map[string]string{
		"A.md": "[[B]] #t", "B.md": "[[C]]", "C.md": "[[D]] [[Ghost]]", "D.md": "", "Lone.md": "",
	})
	ids := func(g vault.Graph) string {
		var s []string
		for _, n := range g.Nodes {
			s = append(s, n.ID)
		}
		sort.Strings(s)
		return strings.Join(s, " ")
	}
	all := vault.GraphOptions{Ghosts: true, Tags: true, Orphans: true}
	if got := ids(ix.Graph(all)); got != "g:ghost n:A.md n:B.md n:C.md n:D.md n:Lone.md t:t" {
		t.Errorf("all: %s", got)
	}
	if got := ids(ix.Graph(vault.GraphOptions{Tags: true})); got != "n:A.md n:B.md n:C.md n:D.md t:t" {
		t.Errorf("no ghosts/orphans: %s", got)
	}
	if got := ids(ix.Graph(vault.GraphOptions{Ghosts: true, Orphans: true})); got != "g:ghost n:A.md n:B.md n:C.md n:D.md n:Lone.md" {
		t.Errorf("no tags: %s", got)
	}
	notesOnly := ix.Graph(vault.GraphOptions{Orphans: true})
	withAll := ix.Graph(all)
	var noteEdges []string
	for _, e := range edgeNames(withAll) {
		if !strings.Contains(e, "g:") && !strings.Contains(e, "t:") {
			noteEdges = append(noteEdges, e)
		}
	}
	if strings.Join(noteEdges, ",") != strings.Join(edgeNames(notesOnly), ",") {
		t.Errorf("toggles changed note edges")
	}
	local := func(c string, d int) string {
		return ids(ix.Graph(vault.GraphOptions{Ghosts: true, Center: c, Depth: d}))
	}
	if got := local("B.md", 1); got != "n:A.md n:B.md n:C.md" {
		t.Errorf("B depth 1: %s", got)
	}
	if got := local("B.md", 2); got != "g:ghost n:A.md n:B.md n:C.md n:D.md" {
		t.Errorf("B depth 2: %s", got)
	}
	if got := local("Lone.md", 2); got != "n:Lone.md" {
		t.Errorf("lone: %s", got)
	}
}

func graphApp(t *testing.T, files map[string]string) (*app, *fakeHost, *ui.Tester, string) {
	a, h, tt, dir := setup(t, files)
	return a, h, tt, dir
}

func settleLayout(t *testing.T, a *app, h *fakeHost, gp *graphPane) {
	h.settle(t, func() bool { return !gp.running })
}

// GRAPH-003, GRAPH-004, GRAPH-005, GRAPH-006
func TestGraphViewLayoutAndClick(t *testing.T) {
	files := map[string]string{"A.md": "[[B]] [[C]]", "B.md": "[[C]]", "C.md": "#tag", "Lone.md": ""}
	a, h, tt, dir := graphApp(t, files)
	before := snapshotDir(t, dir)
	a.toggleGraph()
	tt.Frame()
	gp := a.fullGraph
	if len(gp.g.Nodes) != 5 {
		t.Fatalf("nodes %d", len(gp.g.Nodes))
	}
	for i := 0; i < 500 && (gp.running || gp.temp >= 0.5); i++ {
		h.settle(t, nil)
		tt.Frame()
	}
	if gp.running || gp.temp >= 0.5 {
		t.Fatalf("layout did not stop: temp %v", gp.temp)
	}
	// Positions survive an index change (GRAPH-004).
	posA := gp.pos["n:A.md"]
	a.createNote("D.md", "[[A]]")
	a.graphOpen = true
	tt.Frame()
	if len(gp.g.Nodes) != 6 {
		t.Fatalf("after new note: %d nodes", len(gp.g.Nodes))
	}
	if gp.pos["n:A.md"] != posA {
		t.Errorf("A moved on rebuild: %v → %v", posA, gp.pos["n:A.md"])
	}
	settleLayout(t, a, h, gp)
	for gp.running || gp.temp >= 0.5 {
		h.settle(t, nil)
		tt.Frame()
	}
	tt.Frame()
	// Click node B (GRAPH-006).
	box, ok := tt.Find("Graph canvas")
	if !ok {
		t.Fatal("no graph canvas")
	}
	var bi int
	for i, n := range gp.g.Nodes {
		if n.Path == "B.md" {
			bi = i
		}
	}
	x, y := gp.screen(gp.pos[gp.g.Nodes[bi].ID])
	tt.ClickAt(box.X+x, box.Y+y)
	tt.Frame()
	if a.graphOpen || a.cur() == nil || a.cur().path != "B.md" {
		t.Fatalf("click opened %v (graph open %v)", a.cur(), a.graphOpen)
	}
	// The graph wrote nothing (GRAPH-005); D.md is the only new file.
	after := snapshotDir(t, dir)
	delete(after, "D.md")
	if fmt.Sprint(before) != fmt.Sprint(after) {
		t.Fatalf("vault changed:\n%v\n%v", before, after)
	}
}

func snapshotDir(t *testing.T, dir string) map[string]string {
	out := map[string]string{}
	filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			b, _ := os.ReadFile(p)
			rel, _ := filepath.Rel(dir, p)
			out[filepath.ToSlash(rel)] = string(b)
		}
		return nil
	})
	return out
}

// GRAPH-003 at scale: frames keep coming while 5,000 nodes lay out.
func TestGraphLargeLayoutOffUIThread(t *testing.T) {
	files := map[string]string{}
	for i := 0; i < 5000; i++ {
		files[fmt.Sprintf("d%02d/N%d.md", i%50, i)] = fmt.Sprintf("[[N%d]] [[N%d]]", (i+1)%5000, (i*7)%5000)
	}
	a, h, tt, _ := graphApp(t, files)
	start := time.Now()
	a.toggleGraph()
	tt.Frame()
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("first graph frame took %v", took)
	}
	gp := a.fullGraph
	if !gp.running {
		t.Fatal("layout should run in background")
	}
	frame := time.Now()
	tt.Frame()
	if took := time.Since(frame); took > 500*time.Millisecond {
		t.Errorf("frame during layout took %v", took)
	}
	deadline := time.Now().Add(2 * time.Minute)
	for gp.running || gp.temp >= 0.5 {
		h.settle(t, nil)
		if time.Now().After(deadline) {
			t.Fatalf("layout still running, temp %v", gp.temp)
		}
	}
}
