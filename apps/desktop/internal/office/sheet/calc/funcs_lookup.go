package calc

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/sheet/formula"
)

// vector returns the elements of a one-dimensional argument.
func (c *Ctx) vector(v Value) ([]Value, bool, Value) {
	if v.K == Err {
		return nil, false, v
	}
	a := c.toArray(v)
	switch {
	case a.Rows == 1:
		return a.V, true, Blank
	case a.Cols == 1:
		return a.V, false, Blank
	}
	return nil, false, Error(ErrNA)
}

func sameType(a, b Value) bool {
	if a.K == Empty || b.K == Empty {
		return false
	}
	return a.K == b.K
}

// findIn returns the index of the lookup value in vec. mode: 0 exact (wildcards for text), 1 the
// largest value <= the lookup (ascending data), -1 the smallest >= (descending data); for XLOOKUP
// the modes are separately handled by findX.
func findIn(look Value, vec []Value, mode int) int {
	switch mode {
	case 0:
		var cr criterion
		pattern := look.K == Str && strings.ContainsAny(look.S, "*?~")
		if pattern {
			cr = criterion{op: "=", str: foldStr(look.S), pattern: true}
		}
		for i, v := range vec {
			if v.K == Empty || v.K == Err && look.K != Err {
				continue
			}
			if pattern {
				if v.K == Str && cr.match(v) {
					return i
				}
				continue
			}
			if sameType(look, v) && compare(look, v) == 0 {
				return i
			}
		}
		return -1
	case 1:
		best := -1
		for i, v := range vec {
			if !sameType(look, v) {
				continue
			}
			if compare(v, look) <= 0 {
				best = i
			} else {
				break
			}
		}
		return best
	}
	best := -1
	for i, v := range vec {
		if !sameType(look, v) {
			continue
		}
		if compare(v, look) >= 0 {
			best = i
		} else {
			break
		}
	}
	return best
}

func (c *Ctx) lookupTable(a []Value, byRow bool) Value {
	look := c.scalar(a[0])
	if look.K == Err {
		return look
	}
	tbl := c.toArray(a[1])
	idx, e := c.num(a[2])
	if e.K == Err {
		return e
	}
	approx := true
	if len(a) > 3 && !isMissing(a[3]) {
		var err Value
		if approx, err = c.boolean(a[3]); err.K == Err {
			return err
		}
	}
	i := int(math.Trunc(idx))
	var vec []Value
	if byRow {
		if i < 1 || i > tbl.Rows {
			return Error(ErrRef)
		}
		vec = tbl.V[:tbl.Cols]
	} else {
		if i < 1 || i > tbl.Cols {
			return Error(ErrRef)
		}
		vec = make([]Value, tbl.Rows)
		for r := 0; r < tbl.Rows; r++ {
			vec[r] = tbl.V[r*tbl.Cols]
		}
	}
	mode := 0
	if approx {
		mode = 1
	}
	pos := findIn(look, vec, mode)
	if pos < 0 {
		return Error(ErrNA)
	}
	var out Value
	if byRow {
		out = tbl.V[(i-1)*tbl.Cols+pos]
	} else {
		out = tbl.V[pos*tbl.Cols+i-1]
	}
	if out.K == Empty {
		return Number(0)
	}
	return out
}

func registerLookup() {
	reg("VLOOKUP", 3, 4, func(c *Ctx, a []Value) Value { return c.lookupTable(a, false) })
	reg("HLOOKUP", 3, 4, func(c *Ctx, a []Value) Value { return c.lookupTable(a, true) })
	reg("MATCH", 2, 3, func(c *Ctx, a []Value) Value {
		look := c.scalar(a[0])
		if look.K == Err {
			return look
		}
		vec, _, e := c.vector(a[1])
		if e.K == Err {
			return e
		}
		t := 1.0
		if len(a) > 2 && !isMissing(a[2]) {
			var err Value
			if t, err = c.num(a[2]); err.K == Err {
				return err
			}
		}
		mode := 0
		switch {
		case t > 0:
			mode = 1
		case t < 0:
			mode = -1
		}
		i := findIn(look, vec, mode)
		if i < 0 {
			return Error(ErrNA)
		}
		return Number(float64(i + 1))
	})
	reg("LOOKUP", 2, 3, func(c *Ctx, a []Value) Value {
		look := c.scalar(a[0])
		if look.K == Err {
			return look
		}
		vec, _, e := c.vector(a[1])
		if e.K == Err {
			return e
		}
		i := findIn(look, vec, 1)
		if i < 0 {
			return Error(ErrNA)
		}
		if len(a) == 3 {
			res, _, e := c.vector(a[2])
			if e.K == Err {
				return e
			}
			if i >= len(res) {
				return Error(ErrNA)
			}
			return res[i]
		}
		return vec[i]
	})
	xfind := func(look Value, vec []Value, matchMode, searchMode int) int {
		order := make([]int, len(vec))
		for i := range order {
			order[i] = i
		}
		if searchMode < 0 {
			for i, j := 0, len(order)-1; i < j; i, j = i+1, j-1 {
				order[i], order[j] = order[j], order[i]
			}
		}
		best := -1
		for _, i := range order {
			v := vec[i]
			if v.K == Empty {
				continue
			}
			if matchMode == 2 && look.K == Str {
				if v.K == Str && wildcard(foldStr(look.S), foldStr(v.S)) {
					return i
				}
				continue
			}
			if !sameType(look, v) {
				continue
			}
			cmp := compare(v, look)
			if cmp == 0 {
				return i
			}
			if matchMode == -1 && cmp < 0 && (best < 0 || compare(v, vec[best]) > 0) {
				best = i
			}
			if matchMode == 1 && cmp > 0 && (best < 0 || compare(v, vec[best]) < 0) {
				best = i
			}
		}
		return best
	}
	reg("XMATCH", 2, 4, func(c *Ctx, a []Value) Value {
		look := c.scalar(a[0])
		if look.K == Err {
			return look
		}
		vec, _, e := c.vector(a[1])
		if e.K == Err {
			return e
		}
		mm, sm := 0, 1
		if len(a) > 2 && !isMissing(a[2]) {
			n, err := c.num(a[2])
			if err.K == Err {
				return err
			}
			mm = int(n)
		}
		if len(a) > 3 && !isMissing(a[3]) {
			n, err := c.num(a[3])
			if err.K == Err {
				return err
			}
			sm = int(n)
		}
		i := xfind(look, vec, mm, sm)
		if i < 0 {
			return Error(ErrNA)
		}
		return Number(float64(i + 1))
	})
	reg("XLOOKUP", 3, 6, func(c *Ctx, a []Value) Value {
		look := c.scalar(a[0])
		if look.K == Err {
			return look
		}
		vec, isRow, e := c.vector(a[1])
		if e.K == Err {
			return e
		}
		mm, sm := 0, 1
		if len(a) > 4 && !isMissing(a[4]) {
			n, err := c.num(a[4])
			if err.K == Err {
				return err
			}
			mm = int(n)
		}
		if len(a) > 5 && !isMissing(a[5]) {
			n, err := c.num(a[5])
			if err.K == Err {
				return err
			}
			sm = int(n)
		}
		i := xfind(look, vec, mm, sm)
		if i < 0 {
			if len(a) > 3 && !isMissing(a[3]) {
				return a[3]
			}
			return Error(ErrNA)
		}
		ret := c.toArray(a[2])
		if isRow {
			if ret.Cols != len(vec) {
				return Error(ErrValue)
			}
			col := &Array{Rows: ret.Rows, Cols: 1, V: make([]Value, ret.Rows)}
			for r := 0; r < ret.Rows; r++ {
				col.V[r] = ret.V[r*ret.Cols+i]
			}
			if ret.Rows == 1 {
				return col.V[0]
			}
			return ArrayValue(col)
		}
		if ret.Rows != len(vec) {
			return Error(ErrValue)
		}
		row := &Array{Rows: 1, Cols: ret.Cols, V: append([]Value(nil), ret.V[i*ret.Cols:(i+1)*ret.Cols]...)}
		if ret.Cols == 1 {
			return row.V[0]
		}
		return ArrayValue(row)
	})
	reg("INDEX", 2, 4, func(c *Ctx, a []Value) Value {
		r, okRef := a[0].Range()
		var rows, cols int
		switch {
		case okRef:
			rows, cols = r.Rows(), r.Cols()
		case a[0].K == Err:
			return a[0]
		default:
			arr := c.toArray(a[0])
			rows, cols = arr.Rows, arr.Cols
		}
		ri, e := c.num(a[1])
		if e.K == Err {
			return e
		}
		ci := 0.0
		if len(a) > 2 && !isMissing(a[2]) {
			if ci, e = c.num(a[2]); e.K == Err {
				return e
			}
		}
		row, col := int(math.Trunc(ri)), int(math.Trunc(ci))
		if len(a) == 2 || (len(a) > 2 && isMissing(a[2])) {
			// A single index on a vector indexes along it.
			if rows == 1 && cols > 1 {
				row, col = 0, row
			}
		}
		if row < 0 || col < 0 || row > rows || col > cols {
			return Error(ErrRef)
		}
		if okRef {
			out := r
			if row > 0 {
				out.R1, out.R2 = r.R1+row-1, r.R1+row-1
			}
			if col > 0 {
				out.C1, out.C2 = r.C1+col-1, r.C1+col-1
			}
			return RefValue(out)
		}
		arr := c.toArray(a[0])
		switch {
		case row > 0 && col > 0:
			return arr.V[(row-1)*arr.Cols+col-1]
		case row > 0:
			return ArrayValue(&Array{Rows: 1, Cols: arr.Cols, V: append([]Value(nil), arr.V[(row-1)*arr.Cols:row*arr.Cols]...)})
		case col > 0:
			out := &Array{Rows: arr.Rows, Cols: 1, V: make([]Value, arr.Rows)}
			for i := 0; i < arr.Rows; i++ {
				out.V[i] = arr.V[i*arr.Cols+col-1]
			}
			return ArrayValue(out)
		}
		return a[0]
	})
	reg("OFFSET", 3, 5, func(c *Ctx, a []Value) Value {
		r, ok := a[0].Range()
		if !ok {
			return Error(ErrValue)
		}
		dr, e := c.num(a[1])
		if e.K == Err {
			return e
		}
		dc, e := c.num(a[2])
		if e.K == Err {
			return e
		}
		h, w := float64(r.Rows()), float64(r.Cols())
		if len(a) > 3 && !isMissing(a[3]) {
			if h, e = c.num(a[3]); e.K == Err {
				return e
			}
		}
		if len(a) > 4 && !isMissing(a[4]) {
			if w, e = c.num(a[4]); e.K == Err {
				return e
			}
		}
		if h < 1 || w < 1 || math.Abs(dr) > 2e6 || math.Abs(dc) > 2e5 {
			return Error(ErrRef)
		}
		out := Range{Sheet: r.Sheet, R1: r.R1 + int(dr), C1: r.C1 + int(dc)}
		out.R2, out.C2 = out.R1+int(h)-1, out.C1+int(w)-1
		if out.R1 < 0 || out.C1 < 0 || out.R2 > formulaMaxRow || out.C2 > formulaMaxCol {
			return Error(ErrRef)
		}
		return RefValue(out)
	})
	reg("INDIRECT", 1, 2, func(c *Ctx, a []Value) Value {
		s, e := c.str(a[0])
		if e.K == Err {
			return e
		}
		if len(a) > 1 {
			if b, err := c.boolean(a[1]); err.K == Err {
				return err
			} else if !b {
				return Error(ErrRef)
			}
		}
		n, err := formula.Parse(s)
		if err != nil {
			return Error(ErrRef)
		}
		switch t := n.(type) {
		case *formula.Ref:
			if t.Book != "" {
				c.External = true
				return Error(ErrRef)
			}
			return c.Eval(n)
		case *formula.Name:
			return c.Eval(n)
		}
		return Error(ErrRef)
	})
	reg("ROW", 0, 1, func(c *Ctx, a []Value) Value {
		if len(a) == 0 {
			return Number(float64(c.Row + 1))
		}
		r, ok := a[0].Range()
		if !ok {
			return Error(ErrValue)
		}
		if r.Rows() == 1 {
			return Number(float64(r.R1 + 1))
		}
		out := &Array{Rows: r.Rows(), Cols: 1}
		for i := r.R1; i <= r.R2; i++ {
			out.V = append(out.V, Number(float64(i+1)))
		}
		return ArrayValue(out)
	})
	reg("COLUMN", 0, 1, func(c *Ctx, a []Value) Value {
		if len(a) == 0 {
			return Number(float64(c.Col + 1))
		}
		r, ok := a[0].Range()
		if !ok {
			return Error(ErrValue)
		}
		if r.Cols() == 1 {
			return Number(float64(r.C1 + 1))
		}
		out := &Array{Rows: 1, Cols: r.Cols()}
		for i := r.C1; i <= r.C2; i++ {
			out.V = append(out.V, Number(float64(i+1)))
		}
		return ArrayValue(out)
	})
	reg("ROWS", 1, 1, func(c *Ctx, a []Value) Value {
		if r, ok := a[0].Range(); ok {
			return Number(float64(r.Rows()))
		}
		return Number(float64(c.toArray(a[0]).Rows))
	})
	reg("COLUMNS", 1, 1, func(c *Ctx, a []Value) Value {
		if r, ok := a[0].Range(); ok {
			return Number(float64(r.Cols()))
		}
		return Number(float64(c.toArray(a[0]).Cols))
	})
	reg("ADDRESS", 2, 5, func(c *Ctx, a []Value) Value {
		row, e := c.num(a[0])
		if e.K == Err {
			return e
		}
		col, e := c.num(a[1])
		if e.K == Err {
			return e
		}
		abs := 1.0
		if len(a) > 2 && !isMissing(a[2]) {
			if abs, e = c.num(a[2]); e.K == Err {
				return e
			}
		}
		if row < 1 || col < 1 || row > formulaMaxRow+1 || col > formulaMaxCol+1 || abs < 1 || abs > 4 {
			return Error(ErrValue)
		}
		rd, cd := "$", "$"
		if abs == 2 || abs == 4 {
			cd = ""
		}
		if abs == 3 || abs == 4 {
			rd = ""
		}
		if abs == 2 {
			rd, cd = "$", ""
		}
		s := cd + formula.ColName(int(col)-1) + rd + strconv.Itoa(int(row))
		if len(a) > 4 && !isMissing(a[4]) {
			sh, e := c.str(a[4])
			if e.K == Err {
				return e
			}
			s = formula.QuoteSheet(sh) + "!" + s
		}
		return Text(s)
	})
	reg("TRANSPOSE", 1, 1, func(c *Ctx, a []Value) Value {
		arr := c.toArray(a[0])
		out := &Array{Rows: arr.Cols, Cols: arr.Rows, V: make([]Value, len(arr.V))}
		for i := 0; i < arr.Rows; i++ {
			for j := 0; j < arr.Cols; j++ {
				out.V[j*out.Cols+i] = arr.V[i*arr.Cols+j]
			}
		}
		return ArrayValue(out)
	})
}

const maxSpillCells = 1_000_000

func registerArrays() {
	reg("SEQUENCE", 1, 4, func(c *Ctx, a []Value) Value {
		rows, e := c.num(a[0])
		if e.K == Err {
			return e
		}
		cols := 1.0
		if len(a) > 1 && !isMissing(a[1]) {
			if cols, e = c.num(a[1]); e.K == Err {
				return e
			}
		}
		start, step := 1.0, 1.0
		if len(a) > 2 && !isMissing(a[2]) {
			if start, e = c.num(a[2]); e.K == Err {
				return e
			}
		}
		if len(a) > 3 && !isMissing(a[3]) {
			if step, e = c.num(a[3]); e.K == Err {
				return e
			}
		}
		r, cc := int(math.Trunc(rows)), int(math.Trunc(cols))
		if r < 1 || cc < 1 {
			return Error(ErrCalc)
		}
		if r*cc > maxSpillCells || r > 1<<20 || cc > 1<<14 {
			return Error(ErrNum)
		}
		out := &Array{Rows: r, Cols: cc, V: make([]Value, r*cc)}
		for i := range out.V {
			out.V[i] = Number(start + float64(i)*step)
		}
		return ArrayValue(out)
	})
	reg("SORT", 1, 4, func(c *Ctx, a []Value) Value {
		arr := c.toArray(a[0])
		idx, ord, byCol := 1.0, 1.0, false
		var e Value
		if len(a) > 1 && !isMissing(a[1]) {
			if idx, e = c.num(a[1]); e.K == Err {
				return e
			}
		}
		if len(a) > 2 && !isMissing(a[2]) {
			if ord, e = c.num(a[2]); e.K == Err {
				return e
			}
		}
		if len(a) > 3 && !isMissing(a[3]) {
			var err Value
			if byCol, err = c.boolean(a[3]); err.K == Err {
				return err
			}
		}
		if byCol {
			arr = transposeArr(arr)
		}
		k := int(idx) - 1
		if k < 0 || k >= arr.Cols || (ord != 1 && ord != -1) {
			return Error(ErrValue)
		}
		order := make([]int, arr.Rows)
		for i := range order {
			order[i] = i
		}
		sort.SliceStable(order, func(x, y int) bool {
			cmp := compare(arr.V[order[x]*arr.Cols+k], arr.V[order[y]*arr.Cols+k])
			if ord < 0 {
				return cmp > 0
			}
			return cmp < 0
		})
		out := &Array{Rows: arr.Rows, Cols: arr.Cols, V: make([]Value, 0, len(arr.V))}
		for _, r := range order {
			out.V = append(out.V, arr.V[r*arr.Cols:(r+1)*arr.Cols]...)
		}
		if byCol {
			out = transposeArr(out)
		}
		return ArrayValue(out)
	})
	reg("UNIQUE", 1, 3, func(c *Ctx, a []Value) Value {
		arr := c.toArray(a[0])
		byCol, once := false, false
		var err Value
		if len(a) > 1 && !isMissing(a[1]) {
			if byCol, err = c.boolean(a[1]); err.K == Err {
				return err
			}
		}
		if len(a) > 2 && !isMissing(a[2]) {
			if once, err = c.boolean(a[2]); err.K == Err {
				return err
			}
		}
		if byCol {
			arr = transposeArr(arr)
		}
		counts := map[string]int{}
		keys := make([]string, arr.Rows)
		for r := 0; r < arr.Rows; r++ {
			var b strings.Builder
			for j := 0; j < arr.Cols; j++ {
				v := arr.V[r*arr.Cols+j]
				b.WriteByte(byte('0' + v.K))
				b.WriteString(foldStr(v.Display(nil)))
				b.WriteByte(0)
			}
			keys[r] = b.String()
			counts[keys[r]]++
		}
		out := &Array{Cols: arr.Cols}
		seen := map[string]bool{}
		for r := 0; r < arr.Rows; r++ {
			if seen[keys[r]] || (once && counts[keys[r]] > 1) {
				continue
			}
			seen[keys[r]] = true
			out.V = append(out.V, arr.V[r*arr.Cols:(r+1)*arr.Cols]...)
			out.Rows++
		}
		if out.Rows == 0 {
			return Error(ErrCalc)
		}
		if byCol {
			out = transposeArr(out)
		}
		return ArrayValue(out)
	})
	reg("FILTER", 2, 3, func(c *Ctx, a []Value) Value {
		arr := c.toArray(a[0])
		inc := c.toArray(a[1])
		byRow := inc.Cols == 1 && inc.Rows == arr.Rows
		byCol := inc.Rows == 1 && inc.Cols == arr.Cols
		if !byRow && !byCol {
			return Error(ErrValue)
		}
		keep := func(v Value) (bool, Value) {
			if v.K == Err {
				return false, v
			}
			b, e := c.boolean(v)
			return b, e
		}
		if byRow {
			out := &Array{Cols: arr.Cols}
			for r := 0; r < arr.Rows; r++ {
				ok, e := keep(inc.V[r])
				if e.K == Err {
					return e
				}
				if ok {
					out.V = append(out.V, arr.V[r*arr.Cols:(r+1)*arr.Cols]...)
					out.Rows++
				}
			}
			if out.Rows == 0 {
				if len(a) > 2 && !isMissing(a[2]) {
					return a[2]
				}
				return Error(ErrCalc)
			}
			return ArrayValue(out)
		}
		t := transposeArr(arr)
		out := &Array{Cols: t.Cols}
		for r := 0; r < t.Rows; r++ {
			ok, e := keep(inc.V[r])
			if e.K == Err {
				return e
			}
			if ok {
				out.V = append(out.V, t.V[r*t.Cols:(r+1)*t.Cols]...)
				out.Rows++
			}
		}
		if out.Rows == 0 {
			if len(a) > 2 && !isMissing(a[2]) {
				return a[2]
			}
			return Error(ErrCalc)
		}
		return ArrayValue(transposeArr(out))
	})
}

func transposeArr(a *Array) *Array {
	out := &Array{Rows: a.Cols, Cols: a.Rows, V: make([]Value, len(a.V))}
	for i := 0; i < a.Rows; i++ {
		for j := 0; j < a.Cols; j++ {
			out.V[j*out.Cols+i] = a.V[i*a.Cols+j]
		}
	}
	return out
}
