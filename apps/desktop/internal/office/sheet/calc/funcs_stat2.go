package calc

import (
	"math"
	"sort"

	"clarae/apps/desktop/internal/office/sheet/formula"
)

// Visibility is implemented by a Source that knows which rows are hidden and which cells hold a
// SUBTOTAL or AGGREGATE (SUBTOTAL and AGGREGATE skip them). A Source without it shows everything.
type Visibility interface {
	// RowHidden tells whether the row is hidden by the user or by a filter; RowFiltered only by a filter.
	RowHidden(sheet, row int) bool
	RowFiltered(sheet, row int) bool
	// IsSubtotal tells whether the cell holds a formula that calls SUBTOTAL or AGGREGATE.
	IsSubtotal(sheet, row, col int) bool
}

// IsSubtotalFormula tells whether a formula calls SUBTOTAL or AGGREGATE.
func IsSubtotalFormula(n formula.Node) bool {
	found := false
	formula.Walk(n, func(x formula.Node) {
		if c, ok := x.(*formula.Call); ok && (c.Name == "SUBTOTAL" || c.Name == "AGGREGATE") {
			found = true
		}
	})
	return found
}

type skipRules struct{ hidden, filtered, errs, nested bool }

// visible reads the references among the arguments into arrays that leave out what the rules skip;
// the other arguments are returned as they are.
func (c *Ctx) visible(args []Value, r skipRules) []Value {
	vis, _ := c.Src.(Visibility)
	out := make([]Value, len(args))
	for i, a := range args {
		if a.K == Arr && r.errs {
			var vals []Value
			for _, v := range a.Array().V {
				if v.K != Err {
					vals = append(vals, v)
				}
			}
			if len(vals) == 0 {
				vals = []Value{Blank}
			}
			out[i] = ArrayValue(&Array{Rows: len(vals), Cols: 1, V: vals})
			continue
		}
		if a.K != Ref {
			out[i] = a
			continue
		}
		rg, _ := a.Range()
		rg = c.clamp(rg)
		var vals []Value
		for row := rg.R1; row <= rg.R2; row++ {
			if vis != nil && ((r.hidden && vis.RowHidden(rg.Sheet, row)) || (r.filtered && vis.RowFiltered(rg.Sheet, row))) {
				continue
			}
			for col := rg.C1; col <= rg.C2; col++ {
				if vis != nil && r.nested && vis.IsSubtotal(rg.Sheet, row, col) {
					continue
				}
				v := c.Src.Cell(rg.Sheet, row, col)
				if r.errs && v.K == Err {
					continue
				}
				vals = append(vals, v)
			}
		}
		if len(vals) == 0 {
			vals = []Value{Blank}
		}
		out[i] = ArrayValue(&Array{Rows: len(vals), Cols: 1, V: vals})
	}
	return out
}

var aggNames = map[int]string{1: "AVERAGE", 2: "COUNT", 3: "COUNTA", 4: "MAX", 5: "MIN", 6: "PRODUCT", 7: "STDEV", 8: "STDEVP", 9: "SUM", 10: "VAR", 11: "VARP"}

// sortedNums reads the numbers of an argument in ascending order.
func (c *Ctx) sortedNums(v Value) ([]float64, Value) {
	ns, e := c.numbers([]Value{v}, false)
	if e.K == Err {
		return nil, e
	}
	sort.Float64s(ns)
	return ns, Blank
}

func percentileExc(ns []float64, k float64) (float64, bool) {
	n := float64(len(ns))
	if n == 0 || k <= 0 || k >= 1 || k < 1/(n+1) || k > n/(n+1) {
		return 0, false
	}
	pos := k * (n + 1)
	lo := math.Floor(pos)
	if lo < 1 {
		return ns[0], true
	}
	if int(lo) >= len(ns) {
		return ns[len(ns)-1], true
	}
	return ns[int(lo)-1] + (pos-lo)*(ns[int(lo)]-ns[int(lo)-1]), true
}

func percentileInc(ns []float64, k float64) (float64, bool) {
	if len(ns) == 0 || k < 0 || k > 1 {
		return 0, false
	}
	pos := k * float64(len(ns)-1)
	lo, hi := int(math.Floor(pos)), int(math.Ceil(pos))
	return ns[lo] + (ns[hi]-ns[lo])*(pos-float64(lo)), true
}

// pairs reads two equally shaped data sets and keeps the positions where both are numbers.
func (c *Ctx) pairs(y, x Value) (ys, xs []float64, e Value) {
	if y.K == Err {
		return nil, nil, y
	}
	if x.K == Err {
		return nil, nil, x
	}
	ya, xa := c.toArray(y), c.toArray(x)
	if len(ya.V) != len(xa.V) {
		return nil, nil, Error(ErrNA)
	}
	for i := range ya.V {
		a, b := ya.V[i], xa.V[i]
		if a.K == Err {
			return nil, nil, a
		}
		if b.K == Err {
			return nil, nil, b
		}
		if a.K == Num && b.K == Num {
			ys = append(ys, a.N)
			xs = append(xs, b.N)
		}
	}
	return ys, xs, Blank
}

func regress(ys, xs []float64) (slope, intercept, r float64, ok bool) {
	n := float64(len(ys))
	if n < 2 {
		return 0, 0, 0, false
	}
	var sx, sy float64
	for i := range ys {
		sx += xs[i]
		sy += ys[i]
	}
	mx, my := sx/n, sy/n
	var sxy, sxx, syy float64
	for i := range ys {
		sxy += (xs[i] - mx) * (ys[i] - my)
		sxx += (xs[i] - mx) * (xs[i] - mx)
		syy += (ys[i] - my) * (ys[i] - my)
	}
	if sxx == 0 {
		return 0, 0, 0, false
	}
	slope = sxy / sxx
	intercept = my - slope*mx
	if syy > 0 {
		r = sxy / math.Sqrt(sxx*syy)
	}
	return slope, intercept, r, true
}

func registerStat2() {
	reg("PERCENTILE.EXC", 2, 2, func(c *Ctx, a []Value) Value {
		ns, e := c.sortedNums(a[0])
		if e.K == Err {
			return e
		}
		k, e := c.num(a[1])
		if e.K == Err {
			return e
		}
		v, ok := percentileExc(ns, k)
		if !ok {
			return Error(ErrNum)
		}
		return numResult(v)
	})
	reg("QUARTILE.EXC", 2, 2, func(c *Ctx, a []Value) Value {
		ns, e := c.sortedNums(a[0])
		if e.K == Err {
			return e
		}
		q, e := c.num(a[1])
		if e.K == Err {
			return e
		}
		if q != math.Trunc(q) || q < 1 || q > 3 {
			return Error(ErrNum)
		}
		v, ok := percentileExc(ns, q/4)
		if !ok {
			return Error(ErrNum)
		}
		return numResult(v)
	})
	reg("RANK.AVG", 2, 3, func(c *Ctx, a []Value) Value {
		x, e := c.num(a[0])
		if e.K == Err {
			return e
		}
		ns, e := c.numbers(a[1:2], false)
		if e.K == Err {
			return e
		}
		asc := false
		if len(a) > 2 && !isMissing(a[2]) {
			o, e := c.num(a[2])
			if e.K == Err {
				return e
			}
			asc = o != 0
		}
		rank, ties := 1, 0
		for _, n := range ns {
			if n == x {
				ties++
			}
			if (asc && n < x) || (!asc && n > x) {
				rank++
			}
		}
		if ties == 0 {
			return Error(ErrNA)
		}
		return numResult(float64(rank) + float64(ties-1)/2)
	})
	reg("CORREL", 2, 2, func(c *Ctx, a []Value) Value {
		ys, xs, e := c.pairs(a[0], a[1])
		if e.K == Err {
			return e
		}
		_, _, r, ok := regress(ys, xs)
		if !ok {
			return Error(ErrDiv0)
		}
		return numResult(r)
	})
	reg("SLOPE", 2, 2, func(c *Ctx, a []Value) Value {
		ys, xs, e := c.pairs(a[0], a[1])
		if e.K == Err {
			return e
		}
		s, _, _, ok := regress(ys, xs)
		if !ok {
			return Error(ErrDiv0)
		}
		return numResult(s)
	})
	reg("INTERCEPT", 2, 2, func(c *Ctx, a []Value) Value {
		ys, xs, e := c.pairs(a[0], a[1])
		if e.K == Err {
			return e
		}
		_, b, _, ok := regress(ys, xs)
		if !ok {
			return Error(ErrDiv0)
		}
		return numResult(b)
	})
	forecast := func(c *Ctx, a []Value) Value {
		x, e := c.num(a[0])
		if e.K == Err {
			return e
		}
		ys, xs, e := c.pairs(a[1], a[2])
		if e.K == Err {
			return e
		}
		s, b, _, ok := regress(ys, xs)
		if !ok {
			return Error(ErrDiv0)
		}
		return numResult(b + s*x)
	}
	reg("FORECAST.LINEAR", 3, 3, forecast)
	reg("FORECAST", 3, 3, forecast)

	reg("SUBTOTAL", 2, -1, func(c *Ctx, a []Value) Value {
		code, e := c.num(a[0])
		if e.K == Err {
			return e
		}
		fn := int(code)
		manual := false // 101..111 also leave out the rows hidden by hand
		if fn > 100 {
			fn -= 100
			manual = true
		}
		name, ok := aggNames[fn]
		if !ok || code != math.Trunc(code) {
			return Error(ErrValue)
		}
		args := c.visible(a[1:], skipRules{hidden: manual, filtered: true, nested: true})
		return funcs[name].fn(c, args)
	})
	reg("AGGREGATE", 3, -1, func(c *Ctx, a []Value) Value {
		fn, e := c.num(a[0])
		if e.K == Err {
			return e
		}
		opt, e := c.num(a[1])
		if e.K == Err {
			return e
		}
		f, o := int(fn), int(opt)
		if f < 1 || f > 19 || o < 0 || o > 7 || fn != math.Trunc(fn) || opt != math.Trunc(opt) {
			return Error(ErrValue)
		}
		rules := skipRules{nested: o <= 3, hidden: o == 1 || o == 3 || o == 5 || o == 7, filtered: o == 1 || o == 3 || o == 5 || o == 7,
			errs: o == 2 || o == 3 || o == 6 || o == 7}
		if f >= 14 {
			if len(a) != 4 {
				return Error(ErrValue)
			}
			args := c.visible(a[2:3], rules)
			ns, e := c.sortedNums(args[0])
			if e.K == Err {
				return e
			}
			k, e := c.num(a[3])
			if e.K == Err {
				return e
			}
			var v float64
			ok := true
			switch f {
			case 14, 15:
				ki := int(math.Ceil(k))
				if ki < 1 || ki > len(ns) {
					return Error(ErrNum)
				}
				if f == 14 {
					v = ns[len(ns)-ki]
				} else {
					v = ns[ki-1]
				}
			case 16:
				v, ok = percentileInc(ns, k)
			case 17:
				if k != math.Trunc(k) || k < 0 || k > 4 {
					return Error(ErrNum)
				}
				v, ok = percentileInc(ns, k/4)
			case 18:
				v, ok = percentileExc(ns, k)
			case 19:
				if k != math.Trunc(k) || k < 1 || k > 3 {
					return Error(ErrNum)
				}
				v, ok = percentileExc(ns, k/4)
			}
			if !ok {
				return Error(ErrNum)
			}
			return numResult(v)
		}
		names := map[int]string{1: "AVERAGE", 2: "COUNT", 3: "COUNTA", 4: "MAX", 5: "MIN", 6: "PRODUCT", 7: "STDEV.S", 8: "STDEV.P", 9: "SUM", 10: "VAR.S", 11: "VAR.P", 12: "MEDIAN", 13: "MODE.SNGL"}
		return funcs[names[f]].fn(c, c.visible(a[2:], rules))
	})
}
