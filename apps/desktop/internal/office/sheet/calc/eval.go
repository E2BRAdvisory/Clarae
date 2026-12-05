package calc

import (
	"math"
	"strings"
	"time"

	"clarae/apps/desktop/internal/office/sheet/formula"
	"clarae/apps/desktop/internal/office/sheet/numfmt"
)

// Source is the workbook as the evaluator sees it. Sheets are named by a stable id.
type Source interface {
	// Cell is the value of a cell (never a Ref or an Arr); Blank for a cell that is not there.
	Cell(sheet, row, col int) Value
	// SheetID resolves a sheet name, ignoring case.
	SheetID(name string) (int, bool)
	// UsedRange is the last row and column that hold something (-1, -1 for an empty sheet).
	UsedRange(sheet int) (row, col int)
	// DefinedName resolves a name, first in the scope of the sheet, then in the workbook. It returns
	// the parsed definition and the sheet it must be read on.
	DefinedName(name string, sheet int) (formula.Node, int, bool)
	// Date1904 tells which date system the workbook uses.
	Date1904() bool
	// Now is the clock; volatile functions read it.
	Now() time.Time
	// Locale is the language of text conversions.
	Locale() *numfmt.Locale
}

// Ctx is the context of one evaluation: where the formula lives and what it met.
type Ctx struct {
	Src   Source
	Sheet int // the sheet of the formula
	Row   int
	Col   int
	// Rand is the source of RAND; nil uses a fixed generator.
	Rand func() float64

	// Unsupported is set when the formula called a function this engine does not implement, uses a
	// structured reference or a 3-D reference.
	Unsupported bool
	// External is set when the formula reads another workbook or calls WEBSERVICE or FILTERXML: its
	// cached value is kept and the formula is never evaluated.
	External bool

	depth int
	// scopes are the variables of LET and the parameters of the lambdas being evaluated, innermost last;
	// steps counts the lambda calls of this evaluation.
	scopes []map[string]Value
	steps  int
	// lambdaDepth is the nesting of lambda calls.
	lambdaDepth int
}

const maxEvalDepth = 200

// EvalFormula evaluates a formula tree to a value for a cell: a reference is read, an array is cut
// to its first element (the spill is the caller's business, see EvalArray).
func EvalFormula(c *Ctx, n formula.Node) Value {
	v := c.scalar(c.Eval(n))
	if v.K == Fn {
		return Error(ErrCalc)
	}
	return v
}

// EvalArray evaluates a formula that may return an array and returns it as a value of kind Arr
// when it is one (a reference to several cells is read into an array).
func EvalArray(c *Ctx, n formula.Node) Value {
	v := c.Eval(n)
	if v.K == Fn {
		return Error(ErrCalc)
	}
	if v.K == Ref {
		r, _ := v.Range()
		if r.Rows()*r.Cols() > 1 {
			return ArrayValue(c.toArray(v))
		}
		return c.scalar(v)
	}
	return v
}

// Eval evaluates a node. The result may be a Ref or an Arr.
func (c *Ctx) Eval(n formula.Node) Value {
	c.depth++
	defer func() { c.depth-- }()
	if c.depth > maxEvalDepth {
		return Error(ErrCalc)
	}
	switch t := n.(type) {
	case *formula.Number:
		return Number(t.V)
	case *formula.String:
		return Text(t.V)
	case *formula.Bool:
		return Boolean(t.V)
	case *formula.ErrorLit:
		if e, ok := ParseErr(t.Code); ok {
			return Error(e)
		}
		return Error(ErrValue)
	case *formula.Missing:
		return Blank
	case *formula.Paren:
		return c.Eval(t.X)
	case *formula.Ref:
		return c.evalRef(t)
	case *formula.Name:
		return c.evalName(t)
	case *formula.Struct:
		c.Unsupported = true
		return Error(ErrName)
	case *formula.Unary:
		v := c.Eval(t.X)
		if t.Op == '+' {
			return v
		}
		return c.mapUnary(v, func(f float64) float64 { return -f })
	case *formula.Percent:
		return c.mapUnary(c.Eval(t.X), func(f float64) float64 { return f / 100 })
	case *formula.Binary:
		return c.evalBinary(t)
	case *formula.Call:
		return c.call(t)
	case *formula.Invoke:
		return c.evalInvoke(t)
	case *formula.Array:
		return c.evalArrayLit(t)
	}
	return Error(ErrValue)
}

func (c *Ctx) evalArrayLit(t *formula.Array) Value {
	rows := len(t.Rows)
	cols := len(t.Rows[0])
	a := &Array{Rows: rows, Cols: cols, V: make([]Value, 0, rows*cols)}
	for _, row := range t.Rows {
		for _, e := range row {
			a.V = append(a.V, c.scalar(c.Eval(e)))
		}
	}
	return ArrayValue(a)
}

func (c *Ctx) evalRef(r *formula.Ref) Value {
	if r.Book != "" {
		c.External = true
		return Error(ErrRef)
	}
	if r.Sheet2 != "" {
		c.Unsupported = true
		return Error(ErrRef)
	}
	sheet := c.Sheet
	if r.HasSheet {
		id, ok := c.Src.SheetID(r.Sheet)
		if !ok {
			return Error(ErrRef)
		}
		sheet = id
	}
	return RefValue(Range{Sheet: sheet, R1: r.R1, C1: r.C1, R2: r.R2, C2: r.C2})
}

func (c *Ctx) evalName(t *formula.Name) Value {
	if !t.HasSheet {
		if v, ok := c.variable(t.Name); ok {
			return v
		}
	}
	sheet := c.Sheet
	if t.HasSheet {
		id, ok := c.Src.SheetID(t.Sheet)
		if !ok {
			return Error(ErrRef)
		}
		sheet = id
	}
	def, host, ok := c.Src.DefinedName(t.Name, sheet)
	if !ok {
		// A name that is not defined: #NAME?, which is a real error and not an unsupported feature.
		return Error(ErrName)
	}
	if c.depth > 50 {
		return Error(ErrCalc)
	}
	// A name is defined outside the formula that uses it: it does not see the variables of its caller.
	save, scopes := c.Sheet, c.scopes
	c.Sheet, c.scopes = host, nil
	v := c.Eval(def)
	c.Sheet, c.scopes = save, scopes
	return v
}

// scalar reduces a value to a single cell value: a reference is read (a range by implicit
// intersection with the cell of the formula), an array gives its first element.
func (c *Ctx) scalar(v Value) Value {
	switch v.K {
	case Ref:
		r, _ := v.Range()
		if r.R1 == r.R2 && r.C1 == r.C2 {
			return c.Src.Cell(r.Sheet, r.R1, r.C1)
		}
		// Implicit intersection.
		switch {
		case r.C1 == r.C2 && c.Row >= r.R1 && c.Row <= r.R2:
			return c.Src.Cell(r.Sheet, c.Row, r.C1)
		case r.R1 == r.R2 && c.Col >= r.C1 && c.Col <= r.C2:
			return c.Src.Cell(r.Sheet, r.R1, c.Col)
		case r.Sheet == c.Sheet && c.Row >= r.R1 && c.Row <= r.R2 && c.Col >= r.C1 && c.Col <= r.C2:
			return c.Src.Cell(r.Sheet, c.Row, c.Col)
		}
		return Error(ErrValue)
	case Arr:
		a := v.Array()
		if a == nil || len(a.V) == 0 {
			return Error(ErrValue)
		}
		return a.V[0]
	}
	return v
}

// clamp cuts a rectangle that runs to the end of the grid at the used range.
func (c *Ctx) clamp(r Range) Range {
	ur, uc := c.Src.UsedRange(r.Sheet)
	if r.R2 > ur {
		r.R2 = max(ur, r.R1)
		if ur < r.R1 {
			r.R2 = r.R1
		}
	}
	if r.C2 > uc {
		r.C2 = max(uc, r.C1)
		if uc < r.C1 {
			r.C2 = r.C1
		}
	}
	return r
}

// toArray reads a reference into an array (clamped at the used range); an array is returned as is
// and a scalar becomes a 1x1 array.
func (c *Ctx) toArray(v Value) *Array {
	switch v.K {
	case Arr:
		return v.Array()
	case Ref:
		r, _ := v.Range()
		r = c.clamp(r)
		a := &Array{Rows: r.Rows(), Cols: r.Cols()}
		a.V = make([]Value, 0, a.Rows*a.Cols)
		for row := r.R1; row <= r.R2; row++ {
			for col := r.C1; col <= r.C2; col++ {
				a.V = append(a.V, c.Src.Cell(r.Sheet, row, col))
			}
		}
		return a
	}
	return &Array{Rows: 1, Cols: 1, V: []Value{v}}
}

func (c *Ctx) isMulti(v Value) bool {
	switch v.K {
	case Arr:
		return true
	case Ref:
		r, _ := v.Range()
		return r.Rows()*r.Cols() > 1
	}
	return false
}

// ToNumber coerces a scalar to a number; the second result is the error value if it cannot.
func ToNumber(v Value) (float64, Value) {
	switch v.K {
	case Num, Bool:
		return v.N, Blank
	case Empty:
		return 0, Blank
	case Str:
		if f, ok := ParseNumber(v.S); ok {
			return f, Blank
		}
		if d, ok := parseDateText(v.S); ok {
			return d, Blank
		}
		return 0, Error(ErrValue)
	case Err:
		return 0, v
	}
	return 0, Error(ErrValue)
}

func parseDateText(s string) (float64, bool) {
	v, _, ok := numfmt.ParseInput(s, numfmt.EN, false)
	if !ok {
		return 0, false
	}
	return v, true
}

func (c *Ctx) num(v Value) (float64, Value) { return ToNumber(c.scalar(v)) }

func (c *Ctx) str(v Value) (string, Value) {
	v = c.scalar(v)
	if v.K == Err {
		return "", v
	}
	return v.Display(c.Src.Locale()), Blank
}

func (c *Ctx) boolean(v Value) (bool, Value) {
	v = c.scalar(v)
	switch v.K {
	case Bool, Num:
		return v.N != 0, Blank
	case Empty:
		return false, Blank
	case Str:
		switch strings.ToUpper(strings.TrimSpace(v.S)) {
		case "TRUE", "VERO":
			return true, Blank
		case "FALSE", "FALSO":
			return false, Blank
		}
		return false, Error(ErrValue)
	case Err:
		return false, v
	}
	return false, Error(ErrValue)
}

func (c *Ctx) mapUnary(v Value, f func(float64) float64) Value {
	if c.isMulti(v) {
		a := c.toArray(v)
		out := &Array{Rows: a.Rows, Cols: a.Cols, V: make([]Value, len(a.V))}
		for i, e := range a.V {
			out.V[i] = c.mapUnary(e, f)
		}
		return ArrayValue(out)
	}
	n, err := c.num(v)
	if err.K == Err {
		return err
	}
	return numResult(f(n))
}

func numResult(f float64) Value {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return Error(ErrNum)
	}
	return Number(f)
}

func (c *Ctx) evalBinary(t *formula.Binary) Value {
	switch t.Op {
	case ":":
		return c.rangeOp(c.Eval(t.L), c.Eval(t.R))
	case " ":
		return c.intersect(c.Eval(t.L), c.Eval(t.R))
	case ",":
		l, r := c.Eval(t.L), c.Eval(t.R)
		la, ra := c.toArray(l), c.toArray(r)
		out := &Array{Rows: len(la.V) + len(ra.V), Cols: 1}
		out.V = append(append(out.V, la.V...), ra.V...)
		return ArrayValue(out)
	}
	l, r := c.Eval(t.L), c.Eval(t.R)
	if c.isMulti(l) || c.isMulti(r) {
		return c.broadcast(l, r, t.Op)
	}
	return c.binScalar(c.scalar(l), c.scalar(r), t.Op)
}

func (c *Ctx) broadcast(l, r Value, op string) Value {
	la, ra := c.toArray(l), c.toArray(r)
	rows, cols := max(la.Rows, ra.Rows), max(la.Cols, ra.Cols)
	if la.Rows == 1 && ra.Rows != 1 {
		rows = ra.Rows
	}
	out := &Array{Rows: rows, Cols: cols, V: make([]Value, rows*cols)}
	get := func(a *Array, i, j int) Value {
		if a.Rows == 1 {
			i = 0
		}
		if a.Cols == 1 {
			j = 0
		}
		if i >= a.Rows || j >= a.Cols {
			return Error(ErrNA)
		}
		return a.V[i*a.Cols+j]
	}
	for i := 0; i < rows; i++ {
		for j := 0; j < cols; j++ {
			out.V[i*cols+j] = c.binScalar(get(la, i, j), get(ra, i, j), op)
		}
	}
	return ArrayValue(out)
}

func (c *Ctx) binScalar(l, r Value, op string) Value {
	if l.K == Err {
		return l
	}
	if r.K == Err {
		return r
	}
	switch op {
	case "&":
		ls, _ := c.str(l)
		rs, _ := c.str(r)
		return Text(ls + rs)
	case "=", "<>", "<", ">", "<=", ">=":
		cmp := compare(l, r)
		var b bool
		switch op {
		case "=":
			b = cmp == 0
		case "<>":
			b = cmp != 0
		case "<":
			b = cmp < 0
		case ">":
			b = cmp > 0
		case "<=":
			b = cmp <= 0
		case ">=":
			b = cmp >= 0
		}
		return Boolean(b)
	}
	a, e := ToNumber(l)
	if e.K == Err {
		return e
	}
	b, e := ToNumber(r)
	if e.K == Err {
		return e
	}
	switch op {
	case "+":
		return numResult(a + b)
	case "-":
		return numResult(a - b)
	case "*":
		return numResult(a * b)
	case "/":
		if b == 0 {
			return Error(ErrDiv0)
		}
		return numResult(a / b)
	case "^":
		if a == 0 && b == 0 {
			return Error(ErrNum)
		}
		return numResult(math.Pow(a, b))
	}
	return Error(ErrValue)
}

// compare orders two scalars as Excel does: numbers before text before logicals; text ignoring
// case; a blank equals 0, "" and FALSE.
func compare(l, r Value) int {
	if l.K == Empty {
		switch r.K {
		case Str:
			l = Text("")
		case Bool:
			l = Boolean(false)
		default:
			l = Number(0)
		}
	}
	if r.K == Empty {
		switch l.K {
		case Str:
			r = Text("")
		case Bool:
			r = Boolean(false)
		default:
			r = Number(0)
		}
	}
	rank := func(k Kind) int {
		switch k {
		case Num:
			return 0
		case Str:
			return 1
		case Bool:
			return 2
		}
		return 3
	}
	if rl, rr := rank(l.K), rank(r.K); rl != rr {
		if rl < rr {
			return -1
		}
		return 1
	}
	switch l.K {
	case Str:
		return strings.Compare(foldStr(l.S), foldStr(r.S))
	default:
		switch {
		case l.N < r.N:
			return -1
		case l.N > r.N:
			return 1
		}
	}
	return 0
}

func (c *Ctx) rangeOp(l, r Value) Value {
	if l.K == Err {
		return l
	}
	if r.K == Err {
		return r
	}
	a, ok1 := l.Range()
	b, ok2 := r.Range()
	if !ok1 || !ok2 || a.Sheet != b.Sheet {
		return Error(ErrValue)
	}
	return RefValue(Range{Sheet: a.Sheet, R1: min(a.R1, b.R1), C1: min(a.C1, b.C1), R2: max(a.R2, b.R2), C2: max(a.C2, b.C2)})
}

func (c *Ctx) intersect(l, r Value) Value {
	a, ok1 := l.Range()
	b, ok2 := r.Range()
	if !ok1 || !ok2 || a.Sheet != b.Sheet {
		return Error(ErrValue)
	}
	out := Range{Sheet: a.Sheet, R1: max(a.R1, b.R1), C1: max(a.C1, b.C1), R2: min(a.R2, b.R2), C2: min(a.C2, b.C2)}
	if out.R1 > out.R2 || out.C1 > out.C2 {
		return Error(ErrNull)
	}
	return RefValue(out)
}

func (c *Ctx) call(t *formula.Call) Value {
	if v, ok := c.variable(t.Name); ok && t.Spelling == "" {
		return c.invokeValue(v, t.Args)
	}
	def, ok := funcs[t.Name]
	if !ok {
		if t.Spelling == "" {
			// A defined name that holds a lambda is called like a function.
			if def, host, found := c.Src.DefinedName(t.Name, c.Sheet); found {
				save, scopes := c.Sheet, c.scopes
				c.Sheet, c.scopes = host, nil
				fv := c.Eval(def)
				c.Sheet, c.scopes = save, scopes
				if fv.K == Fn {
					return c.invokeValue(fv, t.Args)
				}
				if fv.K == Err {
					return fv
				}
				return Error(ErrValue)
			}
		}
		c.Unsupported = true
		return Error(ErrName)
	}
	if def.never {
		c.External = true
		return Error(ErrNA)
	}
	if len(t.Args) < def.min || (def.max >= 0 && len(t.Args) > def.max) {
		return Error(ErrValue)
	}
	if def.lazy != nil {
		return def.lazy(c, t.Args)
	}
	args := make([]Value, len(t.Args))
	for i, a := range t.Args {
		if _, miss := a.(*formula.Missing); miss {
			args[i] = Value{K: Empty, S: "\x00missing"}
			continue
		}
		args[i] = c.Eval(a)
	}
	return def.fn(c, args)
}

// IsMissing tells whether an argument was omitted: IF(A1,,2).
func isMissing(v Value) bool { return v.K == Empty && v.S == "\x00missing" }

// IsVolatile tells whether a function result changes without any of its inputs changing.
func IsVolatile(name string) bool {
	d, ok := funcs[name]
	return ok && d.volatile
}

// Known tells whether the engine implements a function.
func Known(name string) bool { _, ok := funcs[name]; return ok }

// FunctionNames lists the implemented functions, sorted.
func FunctionNames() []string {
	out := make([]string, 0, len(funcs))
	for k := range funcs {
		out = append(out, k)
	}
	sortStrings(out)
	return out
}

// Compare orders two scalar values as the sort and the lookups do: numbers before text before
// logicals, text ignoring case; a blank counts as 0 or "".
func Compare(a, b Value) int { return compare(a, b) }

// Classify tells, without evaluating, whether a formula uses a function the engine does not know (or
// a structured or 3-D reference) and whether it reads another workbook or calls WEBSERVICE or
// FILTERXML. A file opens with these flags set so that the cells show their warning at once.
func Classify(n formula.Node) (unsupported, external bool) {
	return ClassifyIn(nil, 0, n)
}

// ClassifyIn is Classify for a formula on the sheet host of a workbook: a call to a defined name (a
// lambda) or to a variable of LET is a known function.
func ClassifyIn(src Source, host int, n formula.Node) (unsupported, external bool) {
	var vars map[string]bool // the variables and parameters of LET and LAMBDA, read when a call is not built in
	isVar := func(name string) bool {
		if vars == nil {
			vars = map[string]bool{}
			formula.Walk(n, func(x formula.Node) {
				if c, ok := x.(*formula.Call); ok && (c.Name == "LET" || c.Name == "LAMBDA") {
					for i, a := range c.Args {
						if nm, ok := a.(*formula.Name); ok && (c.Name == "LAMBDA" || i%2 == 0) {
							vars[strings.ToUpper(strings.TrimPrefix(nm.Name, formula.ParamPrefix))] = true
						}
					}
				}
			})
		}
		return vars[name]
	}
	formula.Walk(n, func(x formula.Node) {
		switch t := x.(type) {
		case *formula.Call:
			if d, ok := funcs[t.Name]; !ok {
				if isVar(t.Name) {
					return
				}
				if src != nil && t.Spelling == "" {
					if _, _, found := src.DefinedName(t.Name, host); found {
						return
					}
				}
				unsupported = true
			} else if d.never {
				external = true
			}
		case *formula.Struct:
			unsupported = true
		case *formula.Ref:
			if t.Book != "" {
				external = true
			} else if t.Sheet2 != "" {
				unsupported = true
			}
		}
	})
	return unsupported, external
}
