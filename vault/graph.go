package vault

import (
	"path"
	"sort"
	"strings"
)

// NodeKind is what a graph node stands for.
type NodeKind uint8

const (
	NodeNote  NodeKind = iota
	NodeGhost          // a link target no file has
	NodeTag
)

// GraphNode is a note, a ghost or a tag. ID is stable across rebuilds:
// "n:"+path, "g:"+lower(target) or "t:"+lower(tag).
type GraphNode struct {
	ID     string
	Kind   NodeKind
	Label  string
	Path   string // the note's path, for NodeNote
	Degree int
}

// Graph is nodes and undirected edges between their indexes.
type Graph struct {
	Nodes []GraphNode
	Edges [][2]int
}

// GraphOptions chooses what a graph shows.
type GraphOptions struct {
	Ghosts  bool
	Tags    bool
	Orphans bool   // notes with no edge (in the kinds shown)
	Center  string // a note path: show only what is within Depth of it
	Depth   int
}

// Graph builds the graph of links (GRAPH-001): one edge per pair of
// nodes linked either way, from the same resolution as backlinks; ghosts
// and tags as the options say (GRAPH-007); local to Center when set
// (GRAPH-002).
func (ix *Index) Graph(o GraphOptions) Graph {
	ids := map[string]int{}
	var g Graph
	add := func(n GraphNode) int {
		if i, ok := ids[n.ID]; ok {
			return i
		}
		ids[n.ID] = len(g.Nodes)
		g.Nodes = append(g.Nodes, n)
		return len(g.Nodes) - 1
	}
	for _, p := range ix.NotePaths() {
		add(GraphNode{ID: "n:" + p, Kind: NodeNote, Label: noteName(p), Path: p})
	}
	seen := map[[2]int]bool{}
	edge := func(a, b int) {
		if a == b {
			return
		}
		if a > b {
			a, b = b, a
		}
		if !seen[[2]int{a, b}] {
			seen[[2]int{a, b}] = true
			g.Edges = append(g.Edges, [2]int{a, b})
		}
	}
	for _, p := range ix.NotePaths() {
		from := ids["n:"+p]
		n := ix.Notes[p]
		for _, l := range n.Parsed.Links {
			if l.Target == "" {
				continue
			}
			r := ix.Resolve(l.Target, p)
			switch {
			case r.OK && IsNote(r.Path):
				edge(from, ids["n:"+r.Path])
			case !r.OK && o.Ghosts && !IsImage(l.Target):
				t := strings.TrimSuffix(strings.TrimSpace(l.Target), ".md")
				edge(from, add(GraphNode{ID: "g:" + strings.ToLower(t), Kind: NodeGhost, Label: path.Base(t)}))
			}
		}
		if o.Tags {
			for _, t := range n.Parsed.Tags {
				edge(from, add(GraphNode{ID: "t:" + strings.ToLower(t), Kind: NodeTag, Label: "#" + t}))
			}
		}
	}
	for _, e := range g.Edges {
		g.Nodes[e[0]].Degree++
		g.Nodes[e[1]].Degree++
	}
	keep := make([]bool, len(g.Nodes))
	if c, ok := ids["n:"+o.Center]; ok && o.Center != "" {
		adj := make([][]int, len(g.Nodes))
		for _, e := range g.Edges {
			adj[e[0]] = append(adj[e[0]], e[1])
			adj[e[1]] = append(adj[e[1]], e[0])
		}
		dist := map[int]int{c: 0}
		queue := []int{c}
		for len(queue) > 0 {
			x := queue[0]
			queue = queue[1:]
			keep[x] = true
			if dist[x] == max(o.Depth, 1) {
				continue
			}
			for _, y := range adj[x] {
				if _, ok := dist[y]; !ok {
					dist[y] = dist[x] + 1
					queue = append(queue, y)
				}
			}
		}
	} else {
		for i, n := range g.Nodes {
			keep[i] = o.Orphans || n.Degree > 0
		}
	}
	return g.subset(keep)
}

func (g Graph) subset(keep []bool) Graph {
	idx := make([]int, len(g.Nodes))
	var out Graph
	for i, n := range g.Nodes {
		idx[i] = -1
		if keep[i] {
			idx[i] = len(out.Nodes)
			out.Nodes = append(out.Nodes, n)
		}
	}
	for _, e := range g.Edges {
		if a, b := idx[e[0]], idx[e[1]]; a >= 0 && b >= 0 {
			out.Edges = append(out.Edges, [2]int{a, b})
		}
	}
	sort.Slice(out.Edges, func(i, j int) bool {
		if out.Edges[i][0] != out.Edges[j][0] {
			return out.Edges[i][0] < out.Edges[j][0]
		}
		return out.Edges[i][1] < out.Edges[j][1]
	})
	return out
}
