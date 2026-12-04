package rtree

import (
	"math/rand"
	"sort"
	"testing"
)

func rnd(rng *rand.Rand) Rect {
	x, y := rng.Float64()*1000, rng.Float64()*1000
	return Rect{x, y, x + rng.Float64()*20, y + rng.Float64()*20}
}

func brute(items map[int]Rect, q Rect) []int {
	var out []int
	for id, r := range items {
		if r.intersects(q) {
			out = append(out, id)
		}
	}
	sort.Ints(out)
	return out
}

func searchIDs(t *Tree, q Rect) []int {
	var out []int
	t.Search(q, func(id int, _ Rect) bool { out = append(out, id); return true })
	sort.Ints(out)
	return out
}

func equal(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// check verifies the structure: every node holds the MBR of its children and parents point back.
func check(t *testing.T, tr *Tree) {
	t.Helper()
	count := 0
	var visit func(n *node, depth int) int
	leafDepth := -1
	visit = func(n *node, depth int) int {
		if n.leaf {
			if leafDepth < 0 {
				leafDepth = depth
			} else if leafDepth != depth {
				t.Fatal("leaves at different depths")
			}
			count += len(n.entries)
			return len(n.entries)
		}
		for _, e := range n.entries {
			if e.child.parent != n {
				t.Fatal("parent pointer")
			}
			if len(e.child.entries) > 0 && e.rect != e.child.mbr() {
				t.Fatal("stale rectangle")
			}
			visit(e.child, depth+1)
		}
		return 0
	}
	visit(tr.root, 0)
	if count != tr.Len() {
		t.Fatalf("count %d, size %d", count, tr.Len())
	}
}

func TestInsertSearchDelete(t *testing.T) {
	rng := rand.New(rand.NewSource(7)) //nolint:gosec // deterministic test data
	tr := New()
	items := map[int]Rect{}
	for i := 0; i < 3000; i++ {
		r := rnd(rng)
		tr.Insert(i, r)
		items[i] = r
	}
	check(t, tr)
	for i := 0; i < 200; i++ {
		q := rnd(rng)
		q.MaxX += 100
		q.MaxY += 100
		if !equal(searchIDs(tr, q), brute(items, q)) {
			t.Fatal("search differs from brute force")
		}
	}
	for i := 0; i < 2900; i += 1 {
		if !tr.Delete(i, items[i]) {
			t.Fatalf("delete %d", i)
		}
		delete(items, i)
		if i%300 == 0 {
			check(t, tr)
		}
	}
	check(t, tr)
	if tr.Delete(5, Rect{}) || tr.Delete(2999, Rect{1, 1, 2, 2}) {
		t.Fatal("deleting something absent")
	}
	q := Rect{0, 0, 2000, 2000}
	if !equal(searchIDs(tr, q), brute(items, q)) || tr.Len() != 100 {
		t.Fatal("after deletes")
	}
	for id, r := range items {
		tr.Delete(id, r)
	}
	if tr.Len() != 0 {
		t.Fatal("empty")
	}
	if _, ok := tr.Bounds(); ok {
		t.Fatal("bounds of an empty tree")
	}
	tr.Insert(1, Rect{0, 0, 1, 1})
	if b, ok := tr.Bounds(); !ok || b != (Rect{0, 0, 1, 1}) {
		t.Fatal("bounds")
	}
}

func TestBulkLoad(t *testing.T) {
	rng := rand.New(rand.NewSource(3)) //nolint:gosec // deterministic test data
	var its []Item
	items := map[int]Rect{}
	for i := 0; i < 20000; i++ {
		r := rnd(rng)
		its = append(its, Item{i, r})
		items[i] = r
	}
	tr := BulkLoad(its)
	check(t, tr)
	for i := 0; i < 100; i++ {
		q := rnd(rng)
		q.MaxX += 50
		if !equal(searchIDs(tr, q), brute(items, q)) {
			t.Fatal("bulk search")
		}
	}
	// a bulk-loaded tree takes inserts and deletes
	for i := 0; i < 500; i++ {
		tr.Insert(100000+i, Rect{float64(i), 0, float64(i) + 1, 1})
		items[100000+i] = Rect{float64(i), 0, float64(i) + 1, 1}
	}
	for i := 0; i < 5000; i++ {
		tr.Delete(i, items[i])
		delete(items, i)
	}
	check(t, tr)
	q := Rect{-1, -1, 2000, 2000}
	if !equal(searchIDs(tr, q), brute(items, q)) {
		t.Fatal("after mutation")
	}
	if BulkLoad(nil).Len() != 0 {
		t.Fatal("empty bulk load")
	}
	if BulkLoad([]Item{{1, Rect{0, 0, 1, 1}}}).Len() != 1 {
		t.Fatal("one item")
	}
}

func TestSearchStopsEarly(t *testing.T) {
	tr := New()
	for i := 0; i < 100; i++ {
		tr.Insert(i, Rect{0, 0, 1, 1})
	}
	n := 0
	tr.Search(Rect{0, 0, 1, 1}, func(int, Rect) bool { n++; return n < 5 })
	if n != 5 {
		t.Fatal(n)
	}
}

func TestDuplicateRectangles(t *testing.T) {
	tr := New()
	r := Rect{5, 5, 6, 6}
	for i := 0; i < 200; i++ {
		tr.Insert(i, r)
	}
	for i := 0; i < 200; i++ {
		if !tr.Delete(i, r) {
			t.Fatal(i)
		}
	}
	if tr.Len() != 0 {
		t.Fatal("left over")
	}
}
