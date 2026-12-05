package calc

import (
	"clarae/apps/desktop/internal/office/sheet/formula"
)

// CellID names a formula cell: the stable id of its sheet, then row and column (0-based).
type CellID struct {
	Sheet, Row, Col int32
}

// NewCellID makes a CellID from ints; sheet ids, rows and columns are far below 2^31.
func NewCellID(sheet, row, col int) CellID {
	return CellID{Sheet: int32(sheet), Row: int32(row), Col: int32(col)} //nolint:gosec // bounded by the grid
}

// Rect is a rectangle a formula reads.
type Rect struct {
	Sheet          int32
	R1, C1, R2, C2 int32
}

// Deps are the cells and rectangles a formula reads.
type Deps struct {
	Cells  []CellID
	Ranges []Rect
}

// Extract collects what a formula tree reads on the host sheet, following defined names. volatile is
// true if the formula calls a function whose result changes by itself (NOW, RAND, OFFSET, INDIRECT).
func Extract(src Source, host int, n formula.Node) (d Deps, volatile bool) {
	extract(src, host, n, &d, &volatile, 0)
	return d, volatile
}

func extract(src Source, host int, n formula.Node, d *Deps, vol *bool, depth int) {
	if depth > 8 {
		return
	}
	formula.Walk(n, func(x formula.Node) {
		switch t := x.(type) {
		case *formula.Call:
			if IsVolatile(t.Name) {
				*vol = true
			}
			if t.Spelling == "" && !Known(t.Name) {
				// a lambda held in a defined name: what its body reads is a dependency
				if def, h, ok := src.DefinedName(t.Name, host); ok {
					extract(src, h, def, d, vol, depth+1)
				}
			}
		case *formula.Ref:
			if t.Book != "" || t.Sheet2 != "" {
				return
			}
			sheet := host
			if t.HasSheet {
				id, ok := src.SheetID(t.Sheet)
				if !ok {
					return
				}
				sheet = id
			}
			if t.R1 == t.R2 && t.C1 == t.C2 {
				d.Cells = append(d.Cells, CellID{int32(sheet), int32(t.R1), int32(t.C1)}) //nolint:gosec // bounded by the grid or XLSX limits
			} else {
				d.Ranges = append(d.Ranges, Rect{int32(sheet), int32(t.R1), int32(t.C1), int32(t.R2), int32(t.C2)}) //nolint:gosec // bounded by the grid or XLSX limits
			}
		case *formula.Name:
			sheet := host
			if t.HasSheet {
				id, ok := src.SheetID(t.Sheet)
				if !ok {
					return
				}
				sheet = id
			}
			if def, h, ok := src.DefinedName(t.Name, sheet); ok {
				extract(src, h, def, d, vol, depth+1)
			}
		}
	})
}

type edge struct {
	id  CellID
	gen uint32
}

type rangeEdge struct {
	id  CellID
	gen uint32
	r   Rect
}

type gnode struct {
	gen   uint32
	cells []CellID
	rects []Rect
	vol   bool
}

const (
	blockShift = 6 // 64 rows per bucket
	maxBuckets = 256
)

type bucketKey struct {
	sheet int32
	col   int32
	block int32
}

// Graph is the dependency graph of the formula cells of a workbook. Edges are kept from a
// precedent to its dependents; an edge left behind by a changed formula is recognised by its
// generation and dropped the next time it is met.
type Graph struct {
	nodes    map[CellID]*gnode
	gen      uint32
	cellDeps map[CellID][]edge
	buckets  map[bucketKey][]rangeEdge
	wide     map[int32][]rangeEdge
	volatile map[CellID]struct{}
}

// NewGraph returns an empty graph.
func NewGraph() *Graph {
	return &Graph{
		nodes:    map[CellID]*gnode{},
		cellDeps: map[CellID][]edge{},
		buckets:  map[bucketKey][]rangeEdge{},
		wide:     map[int32][]rangeEdge{},
		volatile: map[CellID]struct{}{},
	}
}

// Len is the number of formula cells.
func (g *Graph) Len() int { return len(g.nodes) }

// Has tells whether the cell is a formula cell of the graph.
func (g *Graph) Has(id CellID) bool { _, ok := g.nodes[id]; return ok }

// Remove drops a formula cell.
func (g *Graph) Remove(id CellID) {
	delete(g.nodes, id)
	delete(g.volatile, id)
}

// Set registers (or replaces) the dependencies of a formula cell.
func (g *Graph) Set(id CellID, d Deps, volatile bool) {
	g.gen++
	nd := &gnode{gen: g.gen, cells: d.Cells, rects: d.Ranges, vol: volatile}
	g.nodes[id] = nd
	for _, p := range d.Cells {
		g.cellDeps[p] = append(g.cellDeps[p], edge{id, nd.gen})
	}
	for _, r := range d.Ranges {
		re := rangeEdge{id, nd.gen, r}
		b0, b1 := r.R1>>blockShift, r.R2>>blockShift
		blocks := int(b1-b0+1) * int(r.C2-r.C1+1)
		if blocks > maxBuckets {
			g.wide[r.Sheet] = append(g.wide[r.Sheet], re)
			continue
		}
		for col := r.C1; col <= r.C2; col++ {
			for b := b0; b <= b1; b++ {
				k := bucketKey{r.Sheet, col, b}
				g.buckets[k] = append(g.buckets[k], re)
			}
		}
	}
	if volatile {
		g.volatile[id] = struct{}{}
	} else {
		delete(g.volatile, id)
	}
}

// Volatile lists the volatile formula cells.
func (g *Graph) Volatile() []CellID {
	out := make([]CellID, 0, len(g.volatile))
	for id := range g.volatile {
		out = append(out, id)
	}
	return out
}

// dependents appends the live dependents of a cell to out, compacting stale edges.
func (g *Graph) dependents(p CellID, out []CellID, seen map[CellID]struct{}) []CellID {
	add := func(id CellID) {
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	if es, ok := g.cellDeps[p]; ok {
		live := es[:0]
		for _, e := range es {
			if n, ok := g.nodes[e.id]; ok && n.gen == e.gen {
				live = append(live, e)
				add(e.id)
			}
		}
		if len(live) == 0 {
			delete(g.cellDeps, p)
		} else {
			g.cellDeps[p] = live
		}
	}
	scan := func(es []rangeEdge) []rangeEdge {
		live := es[:0]
		for _, e := range es {
			n, ok := g.nodes[e.id]
			if !ok || n.gen != e.gen {
				continue
			}
			live = append(live, e)
			if p.Sheet == e.r.Sheet && p.Row >= e.r.R1 && p.Row <= e.r.R2 && p.Col >= e.r.C1 && p.Col <= e.r.C2 {
				add(e.id)
			}
		}
		return live
	}
	k := bucketKey{p.Sheet, p.Col, p.Row >> blockShift}
	if es, ok := g.buckets[k]; ok {
		if live := scan(es); len(live) == 0 {
			delete(g.buckets, k)
		} else {
			g.buckets[k] = live
		}
	}
	if es, ok := g.wide[p.Sheet]; ok {
		g.wide[p.Sheet] = scan(es)
	}
	return out
}

// Plan returns the formula cells to evaluate, in an order in which every cell comes after the cells
// it reads: the roots (formula cells that must be evaluated: a new formula, a volatile one) and every
// formula cell that depends, directly or not, on a root or on a changed cell. cyclic holds the cells
// that are part of a cycle or read one: they have no order and must be marked as errors.
func (g *Graph) Plan(roots, changed []CellID, withVolatile bool) (order, cyclic []CellID) {
	seen := map[CellID]struct{}{}
	var dirty []CellID
	adj := map[CellID][]CellID{}
	mark := func(id CellID) bool {
		if !g.Has(id) {
			return false
		}
		if _, ok := seen[id]; ok {
			return false
		}
		seen[id] = struct{}{}
		dirty = append(dirty, id)
		return true
	}
	// seen doubles as the dedupe for dependents(): use a per-call set instead.
	var queue []CellID
	for _, r := range roots {
		if mark(r) {
			queue = append(queue, r)
		}
	}
	if withVolatile {
		for id := range g.volatile {
			if mark(id) {
				queue = append(queue, id)
			}
		}
	}
	for _, ch := range changed {
		deps := g.dependents(ch, nil, map[CellID]struct{}{})
		for _, d := range deps {
			if mark(d) {
				queue = append(queue, d)
			}
		}
	}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if len(queue) > 1<<12 && cap(queue) > 4*len(queue) {
			queue = append([]CellID(nil), queue...)
		}
		deps := g.dependents(p, nil, map[CellID]struct{}{})
		adj[p] = deps
		for _, d := range deps {
			if mark(d) {
				queue = append(queue, d)
			}
		}
	}
	indeg := make(map[CellID]int, len(dirty))
	for _, id := range dirty {
		indeg[id] += 0
	}
	for p, ds := range adj {
		_ = p
		for _, d := range ds {
			indeg[d]++
		}
	}
	var ready []CellID
	for _, id := range dirty {
		if indeg[id] == 0 {
			ready = append(ready, id)
		}
	}
	order = make([]CellID, 0, len(dirty))
	for len(ready) > 0 {
		id := ready[len(ready)-1]
		ready = ready[:len(ready)-1]
		order = append(order, id)
		for _, d := range adj[id] {
			indeg[d]--
			if indeg[d] == 0 {
				ready = append(ready, d)
			}
		}
	}
	if len(order) < len(dirty) {
		done := make(map[CellID]struct{}, len(order))
		for _, id := range order {
			done[id] = struct{}{}
		}
		for _, id := range dirty {
			if _, ok := done[id]; !ok {
				cyclic = append(cyclic, id)
			}
		}
	}
	return order, cyclic
}
