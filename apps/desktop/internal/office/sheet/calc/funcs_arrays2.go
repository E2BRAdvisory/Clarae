package calc

import (
	"math"
	"sort"
	"strings"
)

// delims reads a delimiter argument: a text or an array of texts.
func (c *Ctx) delims(v Value) ([]string, Value) {
	var out []string
	var fail Value
	c.each(v, func(e Value) bool {
		if e.K == Err {
			fail = e
			return false
		}
		out = append(out, e.Display(c.Src.Locale()))
		return true
	})
	return out, fail
}

type span struct{ from, to int } // byte offsets of one delimiter in a text

// occurrences lists the non-overlapping delimiters of s from the left (the earliest match at each
// position, the first delimiter of the list winning a tie).
func occurrences(s string, ds []string, fold bool) []span {
	hay := s
	if fold {
		hay = strings.ToLower(s)
	}
	var out []span
	for i := 0; i < len(hay); {
		matched := -1
		for _, d := range ds {
			if d == "" {
				continue
			}
			if fold {
				d = strings.ToLower(d)
			}
			if strings.HasPrefix(hay[i:], d) {
				matched = len(d)
				break
			}
		}
		if matched > 0 {
			out = append(out, span{i, i + matched})
			i += matched
		} else {
			i++
		}
	}
	return out
}

func (c *Ctx) intArg(a []Value, i int, def int) (int, Value) {
	if i >= len(a) || isMissing(a[i]) {
		return def, Blank
	}
	n, e := c.num(a[i])
	if e.K == Err {
		return 0, e
	}
	// a huge number is clamped: the products of sizes below must not wrap
	return int(math.Max(-1e9, math.Min(n, 1e9))), Blank
}

func padValue(a []Value, i int) Value {
	if i < len(a) && !isMissing(a[i]) {
		return a[i]
	}
	return Error(ErrNA)
}

// splitKeep splits s at the delimiters; with ignoreEmpty the empty pieces are dropped.
func splitAt(s string, ds []string, fold, ignoreEmpty bool) []string {
	occ := occurrences(s, ds, fold)
	var out []string
	prev := 0
	for _, o := range occ {
		out = append(out, s[prev:o.from])
		prev = o.to
	}
	out = append(out, s[prev:])
	if ignoreEmpty {
		kept := out[:0]
		for _, p := range out {
			if p != "" {
				kept = append(kept, p)
			}
		}
		out = kept
	}
	return out
}

func registerArrays2() {
	reg("TEXTSPLIT", 2, 6, func(c *Ctx, a []Value) Value {
		text, e := c.str(a[0])
		if e.K == Err {
			return e
		}
		cd, e := c.delims(a[1])
		if e.K == Err {
			return e
		}
		var rd []string
		if len(a) > 2 && !isMissing(a[2]) {
			if rd, e = c.delims(a[2]); e.K == Err {
				return e
			}
		}
		ignore := false
		if len(a) > 3 && !isMissing(a[3]) {
			var err Value
			if ignore, err = c.boolean(a[3]); err.K == Err {
				return err
			}
		}
		mm, e := c.intArg(a, 4, 0)
		if e.K == Err {
			return e
		}
		pad := padValue(a, 5)
		if len(cd) == 0 && len(rd) == 0 {
			return Error(ErrValue)
		}
		for _, d := range append(append([]string(nil), cd...), rd...) {
			if d == "" {
				return Error(ErrValue)
			}
		}
		fold := mm == 1
		var lines []string
		if len(rd) > 0 {
			lines = splitAt(text, rd, fold, ignore)
		} else {
			lines = []string{text}
		}
		var table [][]string
		width := 0
		for _, ln := range lines {
			cells := []string{ln}
			if len(cd) > 0 {
				cells = splitAt(ln, cd, fold, ignore)
			}
			if len(cells) == 0 && ignore {
				continue
			}
			table = append(table, cells)
			width = max(width, len(cells))
		}
		if len(table) == 0 || width == 0 || len(table)*width > maxMakeArray {
			return Error(ErrCalc)
		}
		out := &Array{Rows: len(table), Cols: width, V: make([]Value, len(table)*width)}
		for i, row := range table {
			for j := 0; j < width; j++ {
				if j < len(row) {
					out.V[i*width+j] = Text(row[j])
				} else {
					out.V[i*width+j] = pad
				}
			}
		}
		return ArrayValue(out)
	})
	between := func(name string, after bool) {
		reg(name, 2, 6, func(c *Ctx, a []Value) Value {
			text, e := c.str(a[0])
			if e.K == Err {
				return e
			}
			ds, e := c.delims(a[1])
			if e.K == Err {
				return e
			}
			inst, e := c.intArg(a, 2, 1)
			if e.K == Err {
				return e
			}
			mm, e := c.intArg(a, 3, 0)
			if e.K == Err {
				return e
			}
			me, e := c.intArg(a, 4, 0)
			if e.K == Err {
				return e
			}
			nf := padValue(a, 5)
			if inst == 0 || inst > len(text)+1 || -inst > len(text)+1 {
				return Error(ErrValue)
			}
			allEmpty := true
			for _, d := range ds {
				allEmpty = allEmpty && d == ""
			}
			var occ []span
			if allEmpty {
				// an empty delimiter matches at the start (from the left) or at the end (from the right)
				occ = []span{{0, 0}}
				if inst < 0 {
					occ = []span{{len(text), len(text)}}
				}
			} else {
				occ = occurrences(text, ds, mm == 1)
				if me != 0 {
					if inst > 0 {
						occ = append(occ, span{len(text), len(text)})
					} else {
						occ = append([]span{{0, 0}}, occ...)
					}
				}
			}
			var pick span
			switch {
			case inst > 0 && inst <= len(occ):
				pick = occ[inst-1]
			case inst < 0 && -inst <= len(occ):
				pick = occ[len(occ)+inst]
			default:
				return nf
			}
			if after {
				return Text(text[pick.to:])
			}
			return Text(text[:pick.from])
		})
	}
	between("TEXTBEFORE", false)
	between("TEXTAFTER", true)

	reg("VSTACK", 1, -1, func(c *Ctx, a []Value) Value {
		arrs := make([]*Array, len(a))
		width := 0
		rows := 0
		for i, x := range a {
			if x.K == Err {
				return x
			}
			arrs[i] = c.toArray(x)
			width = max(width, arrs[i].Cols)
			rows += arrs[i].Rows
		}
		if rows*width > maxMakeArray {
			return Error(ErrCalc)
		}
		out := &Array{Rows: rows, Cols: width, V: make([]Value, 0, rows*width)}
		for _, ar := range arrs {
			for i := 0; i < ar.Rows; i++ {
				for j := 0; j < width; j++ {
					if j < ar.Cols {
						out.V = append(out.V, ar.V[i*ar.Cols+j])
					} else {
						out.V = append(out.V, Error(ErrNA))
					}
				}
			}
		}
		return ArrayValue(out)
	})
	reg("HSTACK", 1, -1, func(c *Ctx, a []Value) Value {
		arrs := make([]*Array, len(a))
		height, cols := 0, 0
		for i, x := range a {
			if x.K == Err {
				return x
			}
			arrs[i] = c.toArray(x)
			height = max(height, arrs[i].Rows)
			cols += arrs[i].Cols
		}
		if height*cols > maxMakeArray {
			return Error(ErrCalc)
		}
		out := &Array{Rows: height, Cols: cols, V: make([]Value, height*cols)}
		off := 0
		for _, ar := range arrs {
			for i := 0; i < height; i++ {
				for j := 0; j < ar.Cols; j++ {
					if i < ar.Rows {
						out.V[i*cols+off+j] = ar.V[i*ar.Cols+j]
					} else {
						out.V[i*cols+off+j] = Error(ErrNA)
					}
				}
			}
			off += ar.Cols
		}
		return ArrayValue(out)
	})
	sub := func(ar *Array, r1, r2, c1, c2 int) *Array {
		out := &Array{Rows: r2 - r1, Cols: c2 - c1, V: make([]Value, 0, (r2-r1)*(c2-c1))}
		for i := r1; i < r2; i++ {
			out.V = append(out.V, ar.V[i*ar.Cols+c1:i*ar.Cols+c2]...)
		}
		return out
	}
	reg("TAKE", 2, 3, func(c *Ctx, a []Value) Value {
		ar := c.toArray(a[0])
		rn, e := c.intArg(a, 1, 0)
		if e.K == Err {
			return e
		}
		cn, e := c.intArg(a, 2, 0)
		if e.K == Err {
			return e
		}
		r1, r2, c1, c2 := 0, ar.Rows, 0, ar.Cols
		if len(a) > 1 && !isMissing(a[1]) {
			if rn == 0 {
				return Error(ErrCalc)
			}
			if rn > 0 {
				r2 = min(rn, ar.Rows)
			} else {
				r1 = max(ar.Rows+rn, 0)
			}
		}
		if len(a) > 2 && !isMissing(a[2]) {
			if cn == 0 {
				return Error(ErrCalc)
			}
			if cn > 0 {
				c2 = min(cn, ar.Cols)
			} else {
				c1 = max(ar.Cols+cn, 0)
			}
		}
		return ArrayValue(sub(ar, r1, r2, c1, c2))
	})
	reg("DROP", 2, 3, func(c *Ctx, a []Value) Value {
		ar := c.toArray(a[0])
		rn, e := c.intArg(a, 1, 0)
		if e.K == Err {
			return e
		}
		cn, e := c.intArg(a, 2, 0)
		if e.K == Err {
			return e
		}
		r1, r2, c1, c2 := 0, ar.Rows, 0, ar.Cols
		if rn > 0 {
			r1 = min(rn, ar.Rows)
		} else {
			r2 = max(ar.Rows+rn, 0)
		}
		if cn > 0 {
			c1 = min(cn, ar.Cols)
		} else {
			c2 = max(ar.Cols+cn, 0)
		}
		if r2 <= r1 || c2 <= c1 {
			return Error(ErrCalc)
		}
		return ArrayValue(sub(ar, r1, r2, c1, c2))
	})
	choose := func(name string, byCol bool) {
		reg(name, 2, -1, func(c *Ctx, a []Value) Value {
			ar := c.toArray(a[0])
			if byCol {
				ar = transposeArr(ar)
			}
			var idx []int
			for _, x := range a[1:] {
				var fail Value
				c.each(x, func(v Value) bool {
					n, e := ToNumber(v)
					if e.K == Err {
						fail = e
						return false
					}
					idx = append(idx, int(n))
					return true
				})
				if fail.K == Err {
					return fail
				}
			}
			out := &Array{Rows: len(idx), Cols: ar.Cols, V: make([]Value, 0, len(idx)*ar.Cols)}
			for _, k := range idx {
				if k < 0 {
					k = ar.Rows + k + 1
				}
				if k < 1 || k > ar.Rows {
					return Error(ErrValue)
				}
				out.V = append(out.V, ar.V[(k-1)*ar.Cols:k*ar.Cols]...)
			}
			if len(out.V) > maxMakeArray {
				return Error(ErrCalc)
			}
			if byCol {
				out = transposeArr(out)
			}
			return ArrayValue(out)
		})
	}
	choose("CHOOSEROWS", false)
	choose("CHOOSECOLS", true)
	flat := func(name string, row bool) {
		reg(name, 1, 3, func(c *Ctx, a []Value) Value {
			ar := c.toArray(a[0])
			ignore, e := c.intArg(a, 1, 0)
			if e.K == Err {
				return e
			}
			byCol := false
			if len(a) > 2 && !isMissing(a[2]) {
				var err Value
				if byCol, err = c.boolean(a[2]); err.K == Err {
					return err
				}
			}
			var vals []Value
			visit := func(v Value) {
				blank := v.K == Empty
				isErr := v.K == Err
				if (ignore == 1 || ignore == 3) && blank || (ignore == 2 || ignore == 3) && isErr {
					return
				}
				vals = append(vals, blankToZero(v))
			}
			if byCol {
				for j := 0; j < ar.Cols; j++ {
					for i := 0; i < ar.Rows; i++ {
						visit(ar.V[i*ar.Cols+j])
					}
				}
			} else {
				for _, v := range ar.V {
					visit(v)
				}
			}
			if len(vals) == 0 {
				return Error(ErrCalc)
			}
			if row {
				return ArrayValue(&Array{Rows: 1, Cols: len(vals), V: vals})
			}
			return ArrayValue(&Array{Rows: len(vals), Cols: 1, V: vals})
		})
	}
	flat("TOCOL", false)
	flat("TOROW", true)
	wrap := func(name string, byRow bool) {
		reg(name, 2, 3, func(c *Ctx, a []Value) Value {
			ar := c.toArray(a[0])
			if ar.Rows != 1 && ar.Cols != 1 {
				return Error(ErrValue)
			}
			n, e := c.intArg(a, 1, 0)
			if e.K == Err {
				return e
			}
			if n < 1 {
				return Error(ErrNum)
			}
			pad := padValue(a, 2)
			total := len(ar.V)
			lines := (total + n - 1) / n
			if lines*n > maxMakeArray {
				return Error(ErrCalc)
			}
			get := func(k int) Value {
				if k < total {
					return ar.V[k]
				}
				return pad
			}
			if byRow {
				out := &Array{Rows: lines, Cols: n, V: make([]Value, lines*n)}
				for k := range out.V {
					out.V[k] = get(k)
				}
				return ArrayValue(out)
			}
			out := &Array{Rows: n, Cols: lines, V: make([]Value, lines*n)}
			for l := 0; l < lines; l++ {
				for i := 0; i < n; i++ {
					out.V[i*lines+l] = get(l*n + i)
				}
			}
			return ArrayValue(out)
		})
	}
	wrap("WRAPROWS", true)
	wrap("WRAPCOLS", false)
	reg("EXPAND", 2, 4, func(c *Ctx, a []Value) Value {
		ar := c.toArray(a[0])
		rows, e := c.intArg(a, 1, ar.Rows)
		if e.K == Err {
			return e
		}
		cols, e := c.intArg(a, 2, ar.Cols)
		if e.K == Err {
			return e
		}
		if rows < ar.Rows || cols < ar.Cols {
			return Error(ErrValue)
		}
		if rows*cols > maxMakeArray {
			return Error(ErrCalc)
		}
		pad := padValue(a, 3)
		out := &Array{Rows: rows, Cols: cols, V: make([]Value, rows*cols)}
		for i := 0; i < rows; i++ {
			for j := 0; j < cols; j++ {
				if i < ar.Rows && j < ar.Cols {
					out.V[i*cols+j] = ar.V[i*ar.Cols+j]
				} else {
					out.V[i*cols+j] = pad
				}
			}
		}
		return ArrayValue(out)
	})
	reg("SORTBY", 2, -1, func(c *Ctx, a []Value) Value {
		ar := c.toArray(a[0])
		type key struct {
			v    []Value
			desc bool
		}
		var keys []key
		byCol := false
		for i := 1; i < len(a); i += 2 {
			if a[i].K == Err {
				return a[i]
			}
			by := c.toArray(a[i])
			desc := false
			if i+1 < len(a) && !isMissing(a[i+1]) {
				o, e := c.num(a[i+1])
				if e.K == Err {
					return e
				}
				if o != 1 && o != -1 {
					return Error(ErrValue)
				}
				desc = o < 0
			}
			col := false
			switch {
			case by.Cols == 1 && by.Rows == ar.Rows:
			case by.Rows == 1 && by.Cols == ar.Cols:
				col = true
			default:
				return Error(ErrValue)
			}
			if len(keys) > 0 && col != byCol {
				return Error(ErrValue)
			}
			byCol = col
			keys = append(keys, key{by.V, desc})
		}
		work := ar
		if byCol {
			work = transposeArr(ar)
		}
		order := make([]int, work.Rows)
		for i := range order {
			order[i] = i
		}
		sort.SliceStable(order, func(x, y int) bool {
			for _, k := range keys {
				cmp := compare(k.v[order[x]], k.v[order[y]])
				if cmp == 0 {
					continue
				}
				if k.desc {
					return cmp > 0
				}
				return cmp < 0
			}
			return false
		})
		out := &Array{Rows: work.Rows, Cols: work.Cols, V: make([]Value, 0, len(work.V))}
		for _, r := range order {
			out.V = append(out.V, work.V[r*work.Cols:(r+1)*work.Cols]...)
		}
		if byCol {
			out = transposeArr(out)
		}
		return ArrayValue(out)
	})
}
