package main

import (
	"math"
	"math/rand"
)

type vec struct{ X, Y float64 }

const springLen = 60.0 // ideal edge length, world units

// relax runs iters steps of a Fruchterman-Reingold layout on its own
// copy of the positions: repulsion between nodes in neighbouring grid
// cells, springs along edges, a weak pull to the origin. Each node moves
// at most temp per step. Pinned nodes stay. It is pure, so it runs on a
// goroutine (GRAPH-003).
func relax(pos []vec, edges [][2]int, pinned []bool, temp float64, iters int) []vec {
	n := len(pos)
	p := append([]vec(nil), pos...)
	disp := make([]vec, n)
	k := springLen
	cell := 2 * k
	for it := 0; it < iters; it++ {
		for i := range disp {
			disp[i] = vec{}
		}
		grid := map[[2]int][]int{}
		for i, v := range p {
			c := [2]int{int(math.Floor(v.X / cell)), int(math.Floor(v.Y / cell))}
			grid[c] = append(grid[c], i)
		}
		for c, members := range grid {
			for dx := -1; dx <= 1; dx++ {
				for dy := -1; dy <= 1; dy++ {
					others := grid[[2]int{c[0] + dx, c[1] + dy}]
					for _, i := range members {
						// Each side of a pair pushes itself away; the pair is
						// seen from both of its cells.
						for _, j := range others {
							if j == i {
								continue
							}
							d := vec{p[i].X - p[j].X, p[i].Y - p[j].Y}
							dist := math.Hypot(d.X, d.Y)
							if dist < 0.01 {
								d, dist = vec{float64(i%7) - 3, float64(j%5) - 2}, 1
							}
							if dist > cell {
								continue
							}
							f := k * k / dist
							disp[i].X += d.X / dist * f
							disp[i].Y += d.Y / dist * f
						}
					}
				}
			}
		}
		for _, e := range edges {
			a, b := e[0], e[1]
			d := vec{p[a].X - p[b].X, p[a].Y - p[b].Y}
			dist := math.Max(math.Hypot(d.X, d.Y), 0.01)
			f := dist * dist / k
			fx, fy := d.X/dist*f, d.Y/dist*f
			disp[a].X -= fx
			disp[a].Y -= fy
			disp[b].X += fx
			disp[b].Y += fy
		}
		for i := range p {
			if pinned != nil && pinned[i] {
				continue
			}
			disp[i].X -= p[i].X * 0.02 * k / 10
			disp[i].Y -= p[i].Y * 0.02 * k / 10
			l := math.Hypot(disp[i].X, disp[i].Y)
			if l > 0 {
				m := math.Min(l, temp)
				p[i].X += disp[i].X / l * m
				p[i].Y += disp[i].Y / l * m
			}
		}
		temp *= 0.96
	}
	return p
}

// seed places a new node near a placed neighbour, else on a ring.
func seed(r *rand.Rand, near *vec, spread float64) vec {
	if near != nil {
		return vec{near.X + (r.Float64()-0.5)*springLen, near.Y + (r.Float64()-0.5)*springLen}
	}
	a := r.Float64() * 2 * math.Pi
	d := spread * math.Sqrt(r.Float64())
	return vec{math.Cos(a) * d, math.Sin(a) * d}
}
