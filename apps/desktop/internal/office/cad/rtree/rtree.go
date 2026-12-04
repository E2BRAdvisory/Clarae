// Package rtree is a two-dimensional R-tree (Guttman, quadratic split) over integer ids, with a
// sort-tile-recursive bulk loader for the load of a large drawing. The technical-drawing engine
// (ADR-0078 §3) uses it for the culling of the viewport, the picking and the snaps. It is not safe
// for concurrent use.
package rtree

import (
	"math"
	"sort"
)

// Rect is an axis-aligned rectangle.
type Rect struct{ MinX, MinY, MaxX, MaxY float64 }

func (r Rect) area() float64 { return (r.MaxX - r.MinX) * (r.MaxY - r.MinY) }

func (r Rect) union(o Rect) Rect {
	return Rect{math.Min(r.MinX, o.MinX), math.Min(r.MinY, o.MinY), math.Max(r.MaxX, o.MaxX), math.Max(r.MaxY, o.MaxY)}
}

func (r Rect) intersects(o Rect) bool {
	return r.MinX <= o.MaxX && o.MinX <= r.MaxX && r.MinY <= o.MaxY && o.MinY <= r.MaxY
}

func (r Rect) contains(o Rect) bool {
	return r.MinX <= o.MinX && o.MaxX <= r.MaxX && r.MinY <= o.MinY && o.MaxY <= r.MaxY
}

func (r Rect) enlargement(o Rect) float64 { return r.union(o).area() - r.area() }

const (
	maxEntries = 16
	minEntries = 6
)

type entry struct {
	rect  Rect
	id    int   // leaf entries
	child *node // inner entries
}

type node struct {
	leaf    bool
	entries []entry
	parent  *node
}

func (n *node) mbr() Rect {
	r := n.entries[0].rect
	for _, e := range n.entries[1:] {
		r = r.union(e.rect)
	}
	return r
}

// Tree is the index.
type Tree struct {
	root *node
	size int
}

// New returns an empty tree.
func New() *Tree { return &Tree{root: &node{leaf: true}} }

// Item is an id with its rectangle, for BulkLoad.
type Item struct {
	ID   int
	Rect Rect
}

// Len is the number of items.
func (t *Tree) Len() int { return t.size }

// Bounds is the box of everything in the tree; ok is false when it is empty.
func (t *Tree) Bounds() (Rect, bool) {
	if t.size == 0 || len(t.root.entries) == 0 {
		return Rect{}, false
	}
	return t.root.mbr(), true
}

// BulkLoad builds a tree from the items (sort-tile-recursive packing). It is much faster than
// inserting one by one and gives a better tree.
func BulkLoad(items []Item) *Tree {
	t := New()
	if len(items) == 0 {
		return t
	}
	level := make([]entry, len(items))
	for i, it := range items {
		level[i] = entry{rect: it.Rect, id: it.ID}
	}
	t.size = len(items)
	leaf := true
	for {
		nodes := pack(level, leaf)
		if len(nodes) == 1 {
			t.root = nodes[0]
			return t
		}
		level = make([]entry, len(nodes))
		for i, n := range nodes {
			level[i] = entry{rect: n.mbr(), child: n}
		}
		leaf = false
	}
}

func pack(es []entry, leaf bool) []*node {
	n := len(es)
	pages := (n + maxEntries - 1) / maxEntries
	slices := int(math.Ceil(math.Sqrt(float64(pages))))
	sort.Slice(es, func(i, j int) bool { return es[i].rect.MinX+es[i].rect.MaxX < es[j].rect.MinX+es[j].rect.MaxX })
	per := slices * maxEntries
	var out []*node
	for s := 0; s < n; s += per {
		end := s + per
		if end > n {
			end = n
		}
		strip := es[s:end]
		sort.Slice(strip, func(i, j int) bool {
			return strip[i].rect.MinY+strip[i].rect.MaxY < strip[j].rect.MinY+strip[j].rect.MaxY
		})
		for k := 0; k < len(strip); k += maxEntries {
			e := k + maxEntries
			if e > len(strip) {
				e = len(strip)
			}
			nd := &node{leaf: leaf, entries: append([]entry(nil), strip[k:e]...)}
			if !leaf {
				for i := range nd.entries {
					nd.entries[i].child.parent = nd
				}
			}
			out = append(out, nd)
		}
	}
	return out
}

// Insert adds the id with its rectangle.
func (t *Tree) Insert(id int, r Rect) {
	leaf := t.chooseLeaf(r)
	leaf.entries = append(leaf.entries, entry{rect: r, id: id})
	t.size++
	t.adjust(leaf)
}

func (t *Tree) chooseLeaf(r Rect) *node {
	n := t.root
	for !n.leaf {
		best := 0
		bestEnl, bestArea := math.Inf(1), math.Inf(1)
		for i, e := range n.entries {
			enl := e.rect.enlargement(r)
			a := e.rect.area()
			if enl < bestEnl || (enl == bestEnl && a < bestArea) {
				best, bestEnl, bestArea = i, enl, a
			}
		}
		n = n.entries[best].child
	}
	return n
}

// adjust splits overfull nodes upwards and refreshes the rectangles on the path to the root.
func (t *Tree) adjust(n *node) {
	for n != nil {
		var sibling *node
		if len(n.entries) > maxEntries {
			sibling = t.split(n)
		}
		p := n.parent
		if p == nil {
			if sibling != nil {
				root := &node{}
				root.entries = []entry{{rect: n.mbr(), child: n}, {rect: sibling.mbr(), child: sibling}}
				n.parent, sibling.parent = root, root
				t.root = root
			}
			return
		}
		for i := range p.entries {
			if p.entries[i].child == n {
				p.entries[i].rect = n.mbr()
				break
			}
		}
		if sibling != nil {
			sibling.parent = p
			p.entries = append(p.entries, entry{rect: sibling.mbr(), child: sibling})
		}
		n = p
	}
}

// split divides the overfull node n (quadratic split) and returns the new sibling.
func (t *Tree) split(n *node) *node {
	es := n.entries
	// Seeds: the pair that wastes the most area together.
	s1, s2 := 0, 1
	worst := math.Inf(-1)
	for i := 0; i < len(es); i++ {
		for j := i + 1; j < len(es); j++ {
			w := es[i].rect.union(es[j].rect).area() - es[i].rect.area() - es[j].rect.area()
			if w > worst {
				worst, s1, s2 = w, i, j
			}
		}
	}
	g1 := []entry{es[s1]}
	g2 := []entry{es[s2]}
	r1, r2 := es[s1].rect, es[s2].rect
	rest := make([]entry, 0, len(es)-2)
	for i, e := range es {
		if i != s1 && i != s2 {
			rest = append(rest, e)
		}
	}
	for len(rest) > 0 {
		if len(g1)+len(rest) == minEntries {
			g1 = append(g1, rest...)
			break
		}
		if len(g2)+len(rest) == minEntries {
			g2 = append(g2, rest...)
			break
		}
		// Pick the entry with the strongest preference for one group.
		bi, bd := 0, math.Inf(-1)
		for i, e := range rest {
			d := math.Abs(r1.enlargement(e.rect) - r2.enlargement(e.rect))
			if d > bd {
				bi, bd = i, d
			}
		}
		e := rest[bi]
		rest = append(rest[:bi], rest[bi+1:]...)
		e1, e2 := r1.enlargement(e.rect), r2.enlargement(e.rect)
		toFirst := e1 < e2 || (e1 == e2 && (r1.area() < r2.area() || (r1.area() == r2.area() && len(g1) <= len(g2))))
		if toFirst {
			g1 = append(g1, e)
			r1 = r1.union(e.rect)
		} else {
			g2 = append(g2, e)
			r2 = r2.union(e.rect)
		}
	}
	n.entries = g1
	sib := &node{leaf: n.leaf, entries: g2}
	if !n.leaf {
		for i := range n.entries {
			n.entries[i].child.parent = n
		}
		for i := range sib.entries {
			sib.entries[i].child.parent = sib
		}
	}
	return sib
}

// Search calls fn for every item whose rectangle intersects r, until fn returns false.
func (t *Tree) Search(r Rect, fn func(id int, rect Rect) bool) {
	if t.size == 0 {
		return
	}
	search(t.root, r, fn)
}

func search(n *node, r Rect, fn func(int, Rect) bool) bool {
	for i := range n.entries {
		e := &n.entries[i]
		if !e.rect.intersects(r) {
			continue
		}
		if n.leaf {
			if !fn(e.id, e.rect) {
				return false
			}
		} else if !search(e.child, r, fn) {
			return false
		}
	}
	return true
}

// Delete removes the item with the id and the rectangle it was inserted with; it reports whether
// it was there.
func (t *Tree) Delete(id int, r Rect) bool {
	leaf, idx := findLeaf(t.root, id, r)
	if leaf == nil {
		return false
	}
	leaf.entries = append(leaf.entries[:idx], leaf.entries[idx+1:]...)
	t.size--
	t.condense(leaf)
	return true
}

func findLeaf(n *node, id int, r Rect) (*node, int) {
	for i := range n.entries {
		e := &n.entries[i]
		if n.leaf {
			if e.id == id && e.rect == r {
				return n, i
			}
		} else if e.rect.contains(r) {
			if l, j := findLeaf(e.child, id, r); l != nil {
				return l, j
			}
		}
	}
	return nil, 0
}

// condense removes underfull nodes on the path to the root and reinserts their entries.
func (t *Tree) condense(n *node) {
	var orphans []*node
	for n.parent != nil {
		p := n.parent
		if len(n.entries) < minEntries {
			for i := range p.entries {
				if p.entries[i].child == n {
					p.entries = append(p.entries[:i], p.entries[i+1:]...)
					break
				}
			}
			orphans = append(orphans, n)
		} else {
			for i := range p.entries {
				if p.entries[i].child == n {
					p.entries[i].rect = n.mbr()
					break
				}
			}
		}
		n = p
	}
	if len(t.root.entries) == 0 {
		t.root = &node{leaf: true}
	}
	for _, o := range orphans {
		t.reinsert(o)
	}
	for !t.root.leaf && len(t.root.entries) == 1 {
		t.root = t.root.entries[0].child
		t.root.parent = nil
	}
}

func (t *Tree) reinsert(n *node) {
	if n.leaf {
		for _, e := range n.entries {
			t.size-- // Insert counts it again
			t.Insert(e.id, e.rect)
		}
		return
	}
	for _, e := range n.entries {
		t.reinsert(e.child)
	}
}
