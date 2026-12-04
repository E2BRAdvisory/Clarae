package calc

import (
	"math"
	"sort"
	"strings"
)

type criterion struct {
	op      string // "=", "<>", "<", "<=", ">", ">="
	isNum   bool
	num     float64
	isBool  bool
	b       bool
	str     string
	pattern bool // the text has wildcards
	blank   bool // "=" alone: matches empty cells
}

func parseCriterion(v Value) criterion {
	cr := criterion{op: "="}
	switch v.K {
	case Num:
		cr.isNum, cr.num = true, v.N
		return cr
	case Bool:
		cr.isBool, cr.b = true, v.N != 0
		return cr
	case Empty:
		cr.isNum, cr.num = true, 0
		return cr
	case Err:
		cr.str = v.ErrCode().String()
		return cr
	}
	s := v.S
	for _, op := range []string{"<>", "<=", ">=", "<", ">", "="} {
		if strings.HasPrefix(s, op) {
			cr.op = op
			s = s[len(op):]
			break
		}
	}
	if s == "" && cr.op != "=" {
		cr.str = ""
		cr.blank = cr.op == "<>"
		return cr
	}
	if s == "" && cr.op == "=" {
		cr.blank = true
		return cr
	}
	if f, ok := ParseNumber(s); ok {
		cr.isNum, cr.num = true, f
		return cr
	}
	switch strings.ToUpper(s) {
	case "TRUE":
		cr.isBool, cr.b = true, true
		return cr
	case "FALSE":
		cr.isBool = true
		return cr
	}
	cr.str = foldStr(s)
	cr.pattern = strings.ContainsAny(s, "*?~")
	return cr
}

func (cr criterion) match(v Value) bool {
	switch {
	case cr.blank:
		if cr.op == "<>" {
			return v.K != Empty && (v.K != Str || v.S != "")
		}
		return v.K == Empty || (v.K == Str && v.S == "")
	case cr.isNum:
		var n float64
		switch v.K {
		case Num:
			n = v.N
		case Str:
			f, ok := ParseNumber(v.S)
			if !ok {
				return cr.op == "<>"
			}
			n = f
		default:
			return cr.op == "<>"
		}
		switch cr.op {
		case "=":
			return n == cr.num
		case "<>":
			return n != cr.num
		case "<":
			return n < cr.num
		case "<=":
			return n <= cr.num
		case ">":
			return n > cr.num
		default:
			return n >= cr.num
		}
	case cr.isBool:
		eq := v.K == Bool && (v.N != 0) == cr.b
		if cr.op == "<>" {
			return !eq
		}
		return eq
	}
	if v.K != Str {
		if v.K == Err {
			return cr.op == "=" && foldStr(v.ErrCode().String()) == cr.str
		}
		return cr.op == "<>"
	}
	s := foldStr(v.S)
	switch cr.op {
	case "=", "<>":
		var eq bool
		if cr.pattern {
			eq = wildcard(cr.str, s)
		} else {
			eq = s == cr.str
		}
		if cr.op == "<>" {
			return !eq
		}
		return eq
	case "<":
		return s < cr.str
	case "<=":
		return s <= cr.str
	case ">":
		return s > cr.str
	}
	return s >= cr.str
}

// wildcard matches s against a pattern with * and ? (and ~ to escape), both already folded.
func wildcard(pat, s string) bool {
	p, t := []rune(pat), []rune(s)
	var pi, ti int
	star, mark := -1, 0
	for ti < len(t) {
		switch {
		case pi < len(p) && p[pi] == '~' && pi+1 < len(p):
			if p[pi+1] == t[ti] {
				pi += 2
				ti++
				continue
			}
		case pi < len(p) && p[pi] == '*':
			star, mark = pi, ti
			pi++
			continue
		case pi < len(p) && (p[pi] == '?' || p[pi] == t[ti]):
			pi++
			ti++
			continue
		}
		if star < 0 {
			return false
		}
		pi = star + 1
		mark++
		ti = mark
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}

// critMatch evaluates the (range, criterion) pairs and returns, for the cells of the first range, a
// mask of those that satisfy all of them.
func (c *Ctx) critMatch(pairs []Value) ([]bool, int, int, Value) {
	if len(pairs) == 0 || len(pairs)%2 != 0 {
		return nil, 0, 0, Error(ErrValue)
	}
	var mask []bool
	rows, cols := 0, 0
	for i := 0; i < len(pairs); i += 2 {
		rng := pairs[i]
		if rng.K != Ref && rng.K != Arr {
			return nil, 0, 0, Error(ErrValue)
		}
		arr := c.toArray(rng)
		if mask == nil {
			rows, cols = arr.Rows, arr.Cols
			mask = make([]bool, len(arr.V))
			for k := range mask {
				mask[k] = true
			}
		} else if arr.Rows != rows || arr.Cols != cols {
			return nil, 0, 0, Error(ErrValue)
		}
		crv := c.scalar(pairs[i+1])
		if crv.K == Err {
			return nil, 0, 0, crv
		}
		cr := parseCriterion(crv)
		for k, v := range arr.V {
			if mask[k] && !cr.match(v) {
				mask[k] = false
			}
		}
	}
	return mask, rows, cols, Blank
}

// sumRange resizes a sum range to the shape of the criteria range, from its top-left cell.
func (c *Ctx) shaped(v Value, rows, cols int) (*Array, Value) {
	if v.K == Ref {
		r, _ := v.Range()
		r.R2, r.C2 = r.R1+rows-1, r.C1+cols-1
		if r.R2 > formulaMaxRow || r.C2 > formulaMaxCol {
			return nil, Error(ErrRef)
		}
		return c.toArray(RefValue(r)), Blank
	}
	a := c.toArray(v)
	if a.Rows != rows || a.Cols != cols {
		return nil, Error(ErrValue)
	}
	return a, Blank
}

const (
	formulaMaxRow = 1048575
	formulaMaxCol = 16383
)

func (c *Ctx) condAgg(a []Value, hasSum bool, agg func(vals []float64) Value, skipFirst bool) Value {
	var sumArg Value
	pairs := a
	switch {
	case hasSum && skipFirst: // *IFS: sum range first
		sumArg, pairs = a[0], a[1:]
	case hasSum:
		// SUMIF(range, criteria, [sum_range])
		pairs = a[:2]
		if len(a) > 2 {
			sumArg = a[2]
		} else {
			sumArg = a[0]
		}
	}
	mask, rows, cols, err := c.critMatch(pairs)
	if err.K == Err {
		return err
	}
	var arr *Array
	if hasSum {
		var e Value
		arr, e = c.shaped(sumArg, rows, cols)
		if e.K == Err {
			return e
		}
	} else {
		arr = &Array{Rows: rows, Cols: cols, V: make([]Value, len(mask))}
	}
	var vals []float64
	for i, ok := range mask {
		if !ok {
			continue
		}
		v := arr.V[i]
		if !hasSum {
			vals = append(vals, 1)
			continue
		}
		switch v.K {
		case Num:
			vals = append(vals, v.N)
		case Err:
			return v
		}
	}
	return agg(vals)
}

func sumOf(v []float64) float64 {
	s := 0.0
	for _, x := range v {
		s += x
	}
	return s
}

func registerStat() {
	reg("SUMIF", 2, 3, func(c *Ctx, a []Value) Value {
		return c.condAgg(a, true, func(v []float64) Value { return numResult(sumOf(v)) }, false)
	})
	reg("SUMIFS", 3, -1, func(c *Ctx, a []Value) Value {
		return c.condAgg(a, true, func(v []float64) Value { return numResult(sumOf(v)) }, true)
	})
	reg("COUNTIF", 2, 2, func(c *Ctx, a []Value) Value {
		return c.condAgg(a, false, func(v []float64) Value { return Number(float64(len(v))) }, false)
	})
	reg("COUNTIFS", 2, -1, func(c *Ctx, a []Value) Value {
		return c.condAgg(a, false, func(v []float64) Value { return Number(float64(len(v))) }, false)
	})
	avg := func(v []float64) Value {
		if len(v) == 0 {
			return Error(ErrDiv0)
		}
		return numResult(sumOf(v) / float64(len(v)))
	}
	reg("AVERAGEIF", 2, 3, func(c *Ctx, a []Value) Value { return c.condAgg(a, true, avg, false) })
	reg("AVERAGEIFS", 3, -1, func(c *Ctx, a []Value) Value { return c.condAgg(a, true, avg, true) }) //nolint:misspell // bounded by the grid or XLSX limits
	reg("MAXIFS", 3, -1, func(c *Ctx, a []Value) Value {
		return c.condAgg(a, true, func(v []float64) Value {
			if len(v) == 0 {
				return Number(0)
			}
			m := v[0]
			for _, x := range v {
				m = math.Max(m, x)
			}
			return Number(m)
		}, true)
	})
	reg("MINIFS", 3, -1, func(c *Ctx, a []Value) Value {
		return c.condAgg(a, true, func(v []float64) Value {
			if len(v) == 0 {
				return Number(0)
			}
			m := v[0]
			for _, x := range v {
				m = math.Min(m, x)
			}
			return Number(m)
		}, true)
	})
	reg("AVERAGE", 1, -1, func(c *Ctx, a []Value) Value {
		ns, e := c.numbers(a, false)
		if e.K == Err {
			return e
		}
		return avg(ns)
	})
	reg("AVERAGEA", 1, -1, func(c *Ctx, a []Value) Value {
		ns, e := c.numbers(a, true)
		if e.K == Err {
			return e
		}
		return avg(ns)
	})
	reg("COUNT", 0, -1, func(c *Ctx, a []Value) Value {
		n := 0
		for _, x := range a {
			if x.K == Ref || x.K == Arr {
				c.each(x, func(v Value) bool {
					if v.K == Num {
						n++
					}
					return true
				})
			} else if !isMissing(x) {
				if _, e := ToNumber(x); e.K != Err && x.K != Empty {
					n++
				}
			}
		}
		return Number(float64(n))
	})
	reg("COUNTA", 0, -1, func(c *Ctx, a []Value) Value {
		n := 0
		for _, x := range a {
			if x.K == Ref || x.K == Arr {
				c.each(x, func(v Value) bool {
					if v.K != Empty {
						n++
					}
					return true
				})
			} else if !isMissing(x) {
				n++
			}
		}
		return Number(float64(n))
	})
	reg("COUNTBLANK", 1, 1, func(c *Ctx, a []Value) Value {
		if a[0].K != Ref {
			return Error(ErrValue)
		}
		r, _ := a[0].Range()
		total := r.Rows() * r.Cols()
		filled := 0
		c.each(a[0], func(v Value) bool {
			if v.K != Empty && (v.K != Str || v.S != "") {
				filled++
			}
			return true
		})
		// The cells beyond the used range are blank too: count them from the size.
		cl := c.clamp(r)
		_ = cl
		return Number(float64(total - filled))
	})
	extreme := func(name string, withText bool, pick func(a, b float64) float64) {
		reg(name, 0, -1, func(c *Ctx, a []Value) Value {
			ns, e := c.numbers(a, withText)
			if e.K == Err {
				return e
			}
			if len(ns) == 0 {
				return Number(0)
			}
			m := ns[0]
			for _, x := range ns[1:] {
				m = pick(m, x)
			}
			return Number(m)
		})
	}
	extreme("MAX", false, math.Max)
	extreme("MIN", false, math.Min)
	extreme("MAXA", true, math.Max)
	extreme("MINA", true, math.Min)
	reg("MEDIAN", 1, -1, func(c *Ctx, a []Value) Value {
		ns, e := c.numbers(a, false)
		if e.K == Err {
			return e
		}
		if len(ns) == 0 {
			return Error(ErrNum)
		}
		sort.Float64s(ns)
		n := len(ns)
		if n%2 == 1 {
			return Number(ns[n/2])
		}
		return Number((ns[n/2-1] + ns[n/2]) / 2)
	})
	mode := func(c *Ctx, a []Value) Value {
		ns, e := c.numbers(a, false)
		if e.K == Err {
			return e
		}
		counts := map[float64]int{}
		best, bestN := 0.0, 1
		for _, x := range ns {
			counts[x]++
		}
		for _, x := range ns { // first value reaching the highest count, in input order
			if counts[x] > bestN {
				best, bestN = x, counts[x]
			}
		}
		if bestN < 2 {
			return Error(ErrNA)
		}
		return Number(best)
	}
	reg("MODE", 1, -1, mode)
	reg("MODE.SNGL", 1, -1, mode)
	variance := func(name string, sample, sqrt bool) {
		reg(name, 1, -1, func(c *Ctx, a []Value) Value {
			ns, e := c.numbers(a, false)
			if e.K == Err {
				return e
			}
			n := float64(len(ns))
			if (sample && n < 2) || n < 1 {
				return Error(ErrDiv0)
			}
			mean := sumOf(ns) / n
			ss := 0.0
			for _, x := range ns {
				ss += (x - mean) * (x - mean)
			}
			d := n
			if sample {
				d = n - 1
			}
			v := ss / d
			if sqrt {
				v = math.Sqrt(v)
			}
			return numResult(v)
		})
	}
	variance("VAR", true, false)
	variance("VAR.S", true, false)
	variance("VARP", false, false)
	variance("VAR.P", false, false)
	variance("STDEV", true, true)
	variance("STDEV.S", true, true)
	variance("STDEVP", false, true)
	variance("STDEV.P", false, true)
	nth := func(name string, large bool) {
		reg(name, 2, 2, func(c *Ctx, a []Value) Value {
			ns, e := c.numbers(a[:1], false)
			if e.K == Err {
				return e
			}
			k, e := c.num(a[1])
			if e.K == Err {
				return e
			}
			ki := int(math.Ceil(k))
			if ki < 1 || ki > len(ns) {
				return Error(ErrNum)
			}
			sort.Float64s(ns)
			if large {
				return Number(ns[len(ns)-ki])
			}
			return Number(ns[ki-1])
		})
	}
	nth("LARGE", true)
	nth("SMALL", false)
	reg("RANK", 2, 3, func(c *Ctx, a []Value) Value {
		x, e := c.num(a[0])
		if e.K == Err {
			return e
		}
		ns, e := c.numbers(a[1:2], false)
		if e.K == Err {
			return e
		}
		asc := false
		if len(a) > 2 {
			o, e := c.num(a[2])
			if e.K == Err {
				return e
			}
			asc = o != 0
		}
		rank, found := 1, false
		for _, n := range ns {
			if n == x {
				found = true
			}
			if (asc && n < x) || (!asc && n > x) {
				rank++
			}
		}
		if !found {
			return Error(ErrNA)
		}
		return Number(float64(rank))
	})
	funcs["RANK.EQ"] = funcs["RANK"]
	pct := func(name string, quart bool) {
		reg(name, 2, 2, func(c *Ctx, a []Value) Value {
			ns, e := c.numbers(a[:1], false)
			if e.K == Err {
				return e
			}
			k, e := c.num(a[1])
			if e.K == Err {
				return e
			}
			if quart {
				k /= 4
			}
			if len(ns) == 0 || k < 0 || k > 1 {
				return Error(ErrNum)
			}
			sort.Float64s(ns)
			pos := k * float64(len(ns)-1)
			lo := int(math.Floor(pos))
			hi := int(math.Ceil(pos))
			return numResult(ns[lo] + (ns[hi]-ns[lo])*(pos-float64(lo)))
		})
	}
	pct("PERCENTILE", false)
	pct("PERCENTILE.INC", false)
	pct("QUARTILE", true)
	pct("QUARTILE.INC", true)
}
