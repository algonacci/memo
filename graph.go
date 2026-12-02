package main

import (
	"math"
	"math/rand"
	"strings"

	"github.com/algonacci/memo/vault"
	"github.com/egoist/mygo/ui"
)

// graphPrefs are the graph's settings, kept in Memo's settings. Their
// zero values are the defaults the owner chose: ghosts, tags, orphans and
// the mini graph shown; the full graph global; local depth 1.
type graphPrefs struct {
	HideGhosts  bool `json:"hideGhosts"`
	HideTags    bool `json:"hideTags"`
	HideOrphans bool `json:"hideOrphans"`
	HideMini    bool `json:"hideMini"`
	Local       bool `json:"local"`
	Depth       int  `json:"depth"`
}

func (g graphPrefs) depth() int { return max(1, min(3, g.Depth)) }

// graphPane is one drawn graph: the full one or the mini one. Positions
// are kept by node ID, so a rebuild moves only what changed (GRAPH-004).
type graphPane struct {
	g       vault.Graph
	key     string // what g was built for
	pos     map[string]vec
	temp    float64
	running bool
	gen     uint64

	zoom, panX, panY float64
	fitted, userView bool

	hover, drag      int
	pressX, pressY   float32
	lastX, lastY     float32
	pressed, panning bool
	moved            bool
	w, h             float32
	rng              *rand.Rand
}

func newPane() *graphPane {
	return &graphPane{pos: map[string]vec{}, zoom: 1, hover: -1, drag: -1, rng: rand.New(rand.NewSource(1))}
}

func (a *app) graphOptions(center string) vault.GraphOptions {
	gp := a.prefs.Graph
	return vault.GraphOptions{Ghosts: !gp.HideGhosts, Tags: !gp.HideTags, Orphans: !gp.HideOrphans, Center: center, Depth: gp.depth()}
}

// sync rebuilds the pane's graph when the index or the options changed,
// and starts the layout if needed.
func (a *app) syncPane(gp *graphPane, o vault.GraphOptions) {
	key := itoa(int(a.ix.Version)) + "|" + o.Center + "|" + itoa(o.Depth) + boolKey(o.Ghosts, o.Tags, o.Orphans)
	if key == gp.key {
		return
	}
	gp.key = key
	gp.g = a.ix.Graph(o)
	adj := map[int]int{}
	for _, e := range gp.g.Edges {
		adj[e[0]], adj[e[1]] = e[1], e[0]
	}
	spread := springLen * math.Sqrt(float64(len(gp.g.Nodes))+1)
	added := 0
	for i, n := range gp.g.Nodes {
		if _, ok := gp.pos[n.ID]; ok {
			continue
		}
		var near *vec
		if j, ok := adj[i]; ok {
			if v, ok := gp.pos[gp.g.Nodes[j].ID]; ok {
				near = &v
			}
		}
		gp.pos[n.ID] = seed(gp.rng, near, spread)
		added++
	}
	gp.hover, gp.drag = -1, -1
	if added > 0 || !gp.fitted {
		gp.temp = math.Max(gp.temp, springLen*math.Min(1, float64(added+1)/float64(len(gp.g.Nodes)+1)*4))
		a.runLayout(gp)
	}
}

func boolKey(bs ...bool) string {
	s := ""
	for _, b := range bs {
		if b {
			s += "1"
		} else {
			s += "0"
		}
	}
	return s
}

// runLayout relaxes the graph a batch of steps at a time on a goroutine;
// each batch's positions are applied on the UI thread, and it stops once
// the layout cools (GRAPH-003).
func (a *app) runLayout(gp *graphPane) {
	if gp.running || len(gp.g.Nodes) == 0 {
		return
	}
	if gp.temp < 0.5 {
		gp.fitted = true
		return
	}
	gp.running = true
	ids := make([]string, len(gp.g.Nodes))
	pos := make([]vec, len(ids))
	pinned := make([]bool, len(ids))
	for i, n := range gp.g.Nodes {
		ids[i], pos[i] = n.ID, gp.pos[n.ID]
		pinned[i] = i == gp.drag
	}
	edges, temp, gen := gp.g.Edges, gp.temp, gp.gen
	dragID := func() string {
		if gp.drag >= 0 && gp.drag < len(gp.g.Nodes) {
			return gp.g.Nodes[gp.drag].ID
		}
		return ""
	}
	iters := max(1, min(20, 40000/(len(ids)+1)))
	reduce := a.reduceMotion
	go func() {
		out := relax(pos, edges, pinned, temp, iters)
		temp *= math.Pow(0.96, float64(iters))
		// Under Reduce Motion the layout settles here and shows once (UI-007).
		for reduce && temp >= 0.5 {
			out = relax(out, edges, pinned, temp, iters)
			temp *= math.Pow(0.96, float64(iters))
		}
		a.host.Update(func() {
			gp.running = false
			if gen != gp.gen || a.closed {
				return
			}
			held := dragID()
			for i, id := range ids {
				if id != held {
					gp.pos[id] = out[i]
				}
			}
			gp.temp = temp
			if !gp.userView {
				gp.fit()
			}
			a.runLayout(gp)
		})
	}()
}

// fit zooms and centers the view on the nodes.
func (gp *graphPane) fit() {
	if len(gp.g.Nodes) == 0 || gp.w == 0 {
		return
	}
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, n := range gp.g.Nodes {
		v := gp.pos[n.ID]
		minX, minY = math.Min(minX, v.X), math.Min(minY, v.Y)
		maxX, maxY = math.Max(maxX, v.X), math.Max(maxY, v.Y)
	}
	w, h := math.Max(maxX-minX, springLen), math.Max(maxY-minY, springLen)
	gp.zoom = math.Min(1.6, math.Min(float64(gp.w-40)/w, float64(gp.h-40)/h))
	gp.panX, gp.panY = -(minX+maxX)/2*gp.zoom, -(minY+maxY)/2*gp.zoom
}

func (gp *graphPane) screen(v vec) (float32, float32) {
	return float32(v.X*gp.zoom+gp.panX) + gp.w/2, float32(v.Y*gp.zoom+gp.panY) + gp.h/2
}

func (gp *graphPane) world(x, y float32) vec {
	return vec{(float64(x-gp.w/2) - gp.panX) / gp.zoom, (float64(y-gp.h/2) - gp.panY) / gp.zoom}
}

func nodeRadius(n vault.GraphNode, zoom float64) float32 {
	r := 3 + 1.6*math.Sqrt(float64(n.Degree))
	return float32(math.Min(r, 14) * math.Max(0.6, math.Min(zoom, 2)))
}

// nodeAt is the node under a point of the pane, or -1.
func (gp *graphPane) nodeAt(x, y float32) int {
	best, bestD := -1, float32(math.Inf(1))
	for i, n := range gp.g.Nodes {
		sx, sy := gp.screen(gp.pos[n.ID])
		d := float32(math.Hypot(float64(sx-x), float64(sy-y)))
		if d <= nodeRadius(n, gp.zoom)+4 && d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

// input pans, zooms, drags nodes and reports a click on a node.
func (a *app) graphInput(gp *graphPane, click func(i int)) func(ev ui.InputEvent) bool {
	return func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button != 0 {
				return false
			}
			gp.pressed, gp.moved = true, false
			gp.pressX, gp.pressY, gp.lastX, gp.lastY = ev.X, ev.Y, ev.X, ev.Y
			gp.drag = gp.nodeAt(ev.X, ev.Y)
			gp.panning = gp.drag < 0
			return true
		case ui.InputPointerMove:
			if !gp.pressed {
				gp.hover = gp.nodeAt(ev.X, ev.Y)
				return gp.hover >= 0
			}
			if math.Hypot(float64(ev.X-gp.pressX), float64(ev.Y-gp.pressY)) > 3 {
				gp.moved = true
			}
			if gp.drag >= 0 {
				gp.pos[gp.g.Nodes[gp.drag].ID] = gp.world(ev.X, ev.Y)
				gp.userView = true
				gp.temp = math.Max(gp.temp, springLen/3)
				a.runLayout(gp)
			} else if gp.panning {
				gp.panX += float64(ev.X - gp.lastX)
				gp.panY += float64(ev.Y - gp.lastY)
				gp.userView = true
			}
			gp.lastX, gp.lastY = ev.X, ev.Y
			return true
		case ui.InputPointerUp:
			if !gp.pressed {
				return false
			}
			i := gp.drag
			gp.pressed, gp.panning, gp.drag = false, false, -1
			if !gp.moved && !ev.Canceled && i >= 0 {
				click(i)
			}
			return true
		case ui.InputScroll, ui.InputZoom:
			f := ev.Scale
			if ev.Kind == ui.InputScroll {
				f = float32(math.Exp(-float64(ev.DY) * 0.003))
			}
			if f <= 0 {
				return false
			}
			before := gp.world(ev.X, ev.Y)
			gp.zoom = math.Max(0.02, math.Min(8, gp.zoom*float64(f)))
			after := gp.world(ev.X, ev.Y)
			gp.panX += (after.X - before.X) * gp.zoom
			gp.panY += (after.Y - before.Y) * gp.zoom
			gp.userView = true
			return true
		}
		return false
	}
}

// openGraphNode is a click on a node (GRAPH-006): a note opens, a ghost
// is created as a link to it would be, a tag searches for itself.
func (a *app) openGraphNode(gp *graphPane, i int, closeFull bool) {
	n := gp.g.Nodes[i]
	switch n.Kind {
	case vault.NodeNote:
		if closeFull {
			a.graphOpen = false
		}
		a.openNote(n.Path, false)
	case vault.NodeGhost:
		if closeFull {
			a.graphOpen = false
		}
		a.followLink(n.Label, "", "")
	case vault.NodeTag:
		a.search.query = n.Label
		a.left, a.side = true, sideSearch
		a.runSearch()
	}
}

// drawGraph paints a pane: edges, then nodes, then labels.
func (a *app) drawGraph(c *ui.Context, p pal, gp *graphPane, filter string, current string, mini bool) ui.Element {
	box := ui.Box(c).Fill().Background(p.bg).Cursor(ui.CursorPointer).Label("Graph canvas")
	box.HandleInput(a.graphInput(gp, func(i int) { a.openGraphNode(gp, i, !mini) }))
	filter = strings.ToLower(strings.TrimSpace(filter))
	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		if gp.w != r.W || gp.h != r.H {
			gp.w, gp.h = r.W, r.H
			if !gp.userView {
				gp.fit()
			}
		}
		g := gp.g
		focus := gp.hover
		if focus < 0 && gp.drag >= 0 {
			focus = gp.drag
		}
		near := map[int]bool{}
		if focus >= 0 {
			near[focus] = true
			for _, e := range g.Edges {
				if e[0] == focus {
					near[e[1]] = true
				} else if e[1] == focus {
					near[e[0]] = true
				}
			}
		}
		match := func(i int) bool {
			return filter == "" || strings.Contains(strings.ToLower(g.Nodes[i].Label), filter)
		}
		at := func(i int) (float32, float32) {
			x, y := gp.screen(gp.pos[g.Nodes[i].ID])
			return r.X + x, r.Y + y
		}
		var dim, lit ui.Path
		for _, e := range g.Edges {
			x1, y1 := at(e[0])
			x2, y2 := at(e[1])
			if focus >= 0 && (e[0] == focus || e[1] == focus) {
				lit.MoveTo(x1, y1).LineTo(x2, y2)
			} else {
				dim.MoveTo(x1, y1).LineTo(x2, y2)
			}
		}
		edgeCol := p.line
		if focus >= 0 || filter != "" {
			edgeCol = ui.RGBA(128, 128, 128, 0.18)
		}
		pt.StrokePath(&dim, 1, edgeCol)
		pt.StrokePath(&lit, 1.6, p.accent)
		labels := 0
		for i, n := range g.Nodes {
			x, y := at(i)
			if x < r.X-20 || y < r.Y-20 || x > r.X+r.W+20 || y > r.Y+r.H+20 {
				continue
			}
			rad := nodeRadius(n, gp.zoom)
			col := p.muted
			switch n.Kind {
			case vault.NodeGhost:
				col = p.faint
			case vault.NodeTag:
				col = p.warn
			}
			if n.Path != "" && n.Path == current {
				col = p.accent
			}
			faded := (focus >= 0 && !near[i]) || !match(i)
			if faded {
				col = ui.RGBA(128, 128, 128, 0.25)
			} else if focus >= 0 && near[i] && n.Kind == vault.NodeNote && n.Path != current {
				col = p.text
			}
			pt.FillPath((&ui.Path{}).Circle(x, y, rad), col)
			if n.Path != "" && n.Path == current {
				pt.StrokePath((&ui.Path{}).Circle(x, y, rad+3), 1.5, p.accent)
			}
			show := !faded && (near[i] || (filter != "" && match(i)) || gp.zoom >= 1.1 || (n.Degree >= 6 && gp.zoom >= 0.5) || (mini && len(g.Nodes) <= 30))
			if show && labels < 400 {
				labels++
				size := float32(11)
				if mini {
					size = 10
				}
				tc := p.muted
				if i == focus {
					tc = p.text
				}
				w, _ := pt.MeasureText(0, ui.Span{Text: n.Label, Size: size})
				pt.Text(x-w/2, y+rad+3, n.Label, size, tc)
			}
		}
		if len(g.Nodes) == 0 {
			msg := "No links to show"
			w, _ := pt.MeasureText(0, ui.Span{Text: msg, Size: 12})
			pt.Text(r.X+(r.W-w)/2, r.Y+r.H/2-6, msg, 12, p.muted)
		}
	})
	return box
}

// graphView is the full graph in the main area.
func (a *app) graphView(c *ui.Context, p pal) {
	cur := ""
	if d := a.cur(); d != nil {
		cur = d.path
	}
	center := ""
	if a.prefs.Graph.Local {
		center = cur
	}
	a.syncPane(a.fullGraph, a.graphOptions(center))
	col := ui.Column(c).Grow(1).FillWidth().MinHeight(0)
	col.OnShortcut(0, ui.KeyEscape, func() { a.graphOpen = false })
	col.Children(func() {
		ui.Row(c).Height(38).FillWidth().Padding(0, 10).Gap(6).Background(p.panel).BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
			ui.Text(c, "Graph").FontSize(13).FontWeight(700).TextColor(p.text)
			ui.Box(c).Width(6)
			seg := func(label string, on bool, fn func()) {
				b := ui.ButtonBase(c).Height(26).Padding(0, 10).Radius(radius).Label(label).TextColor(p.muted)
				if on {
					b.Background(p.sel).TextColor(p.accent)
				} else if b.Hovered() {
					b.Background(p.hover)
				}
				b.OnClick(fn).Children(func() { ui.Text(c, label).FontSize(12) })
			}
			seg("Global", !a.prefs.Graph.Local, func() { a.setGraph(func(g *graphPrefs) { g.Local = false }) })
			seg("Local", a.prefs.Graph.Local, func() { a.setGraph(func(g *graphPrefs) { g.Local = true }) })
			ui.TextInput(c, &a.graphFilter).Bind(&a.graphFilterField).Placeholder("Filter nodes…").Label("Filter graph").Width(200)
			ui.Spacer(c)
			ui.Text(c, plural(len(a.fullGraph.g.Nodes), "node")+" · "+plural(len(a.fullGraph.g.Edges), "link")).FontSize(11).TextColor(p.muted)
			fit := ui.ButtonBase(c).Height(26).Padding(0, 10).Radius(radius).Label("Fit").TextColor(p.muted)
			if fit.Hovered() {
				fit.Background(p.hover)
			}
			fit.OnClick(func() { a.fullGraph.userView = false; a.fullGraph.fit() }).Children(func() { ui.Text(c, "Fit").FontSize(12) })
			gear := ui.ButtonBase(c).Size(iconButtonSize, iconButtonSize).Center().Radius(radius - 2).Label("Graph settings").Tooltip("Graph settings").TextColor(p.muted)
			if gear.Hovered() {
				gear.Background(p.hover)
			}
			gear.PopoverMenuButton(a.graphMenu).Children(func() { ui.Icon(c, icGear).FontSize(17) })
			iconButton(c, p, icClose, "Close graph", "Esc", false, func() { a.graphOpen = false })
		})
		ui.Box(c).Grow(1).FillWidth().MinHeight(0).Children(func() {
			a.drawGraph(c, p, a.fullGraph, a.graphFilter, cur, false)
		})
	})
}

func (a *app) graphMenu(m *ui.Menu) {
	gp := a.prefs.Graph
	check := func(on bool, label string) string {
		if on {
			return "✓  " + label
		}
		return "     " + label
	}
	if m.Item(check(!gp.HideGhosts, "Ghost notes (links to missing notes)")).Chosen() {
		a.setGraph(func(g *graphPrefs) { g.HideGhosts = !g.HideGhosts })
	}
	if m.Item(check(!gp.HideTags, "Tags")).Chosen() {
		a.setGraph(func(g *graphPrefs) { g.HideTags = !g.HideTags })
	}
	if m.Item(check(!gp.HideOrphans, "Orphans (notes without links)")).Chosen() {
		a.setGraph(func(g *graphPrefs) { g.HideOrphans = !g.HideOrphans })
	}
	m.Separator()
	for d := 1; d <= 3; d++ {
		if m.Item(check(gp.depth() == d, "Local depth "+itoa(d))).Chosen() {
			a.setGraph(func(g *graphPrefs) { g.Depth = d })
		}
	}
	m.Separator()
	if m.Item(check(!gp.HideMini, "Mini local graph in right sidebar")).Chosen() {
		a.setGraph(func(g *graphPrefs) { g.HideMini = !g.HideMini })
	}
}

func (a *app) setGraph(fn func(g *graphPrefs)) {
	fn(&a.prefs.Graph)
	a.savePrefs()
}

func (a *app) toggleGraph() {
	if a.v == nil {
		return
	}
	a.graphOpen = !a.graphOpen
	if a.graphOpen {
		a.fullGraph.userView = false
		a.fullGraph.fitted = false
	}
}

// miniGraph is the local graph of the current note in the right panel.
func (a *app) miniGraph(c *ui.Context, p pal, cur string) {
	a.syncPane(a.mini, a.graphOptions(cur))
	ui.Row(c).FillWidth().Padding(0, 6, 4, 6).Children(func() {
		sectionTitle(c, p, "LOCAL GRAPH")
		ui.Spacer(c)
		b := ui.ButtonBase(c).Height(20).Padding(0, 6).Radius(4).Label("Open full graph").Tooltip("Open graph (" + ui.ShortcutText(ui.Cmd, ui.KeyG) + ")").TextColor(p.muted)
		if b.Hovered() {
			b.Background(p.hover)
		}
		b.OnClick(a.toggleGraph).Children(func() { ui.Text(c, "Expand").FontSize(11) })
	})
	ui.Box(c).Height(220).FillWidth().Radius(8).Clip().Border(1, p.line).Shrink(0).Children(func() {
		a.drawGraph(c, p, a.mini, "", cur, true)
	})
}
