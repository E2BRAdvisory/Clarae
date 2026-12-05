package calc

import (
	"math"
	"sort"

	"clarae/apps/desktop/internal/office/sheet/formula"
)

type fnDef struct {
	min, max int // max < 0: no upper bound
	fn       func(c *Ctx, a []Value) Value
	lazy     func(c *Ctx, a []formula.Node) Value
	volatile bool
	never    bool // WEBSERVICE and friends: never evaluated
}

var funcs = map[string]*fnDef{}

func reg(name string, min, max int, fn func(c *Ctx, a []Value) Value) {
	funcs[name] = &fnDef{min: min, max: max, fn: fn}
}

func regLazy(name string, min, max int, fn func(c *Ctx, a []formula.Node) Value) {
	funcs[name] = &fnDef{min: min, max: max, lazy: fn}
}

func regVolatile(name string, min, max int, fn func(c *Ctx, a []Value) Value) {
	funcs[name] = &fnDef{min: min, max: max, fn: fn, volatile: true}
}

func sortStrings(s []string) { sort.Strings(s) }

func init() {
	registerLogic()
	registerMath()
	registerStat()
	registerText()
	registerDate()
	registerLookup()
	registerArrays()
	registerLambda()
	registerFinance()
	registerArrays2()
	registerStat2()
	for _, n := range []string{"WEBSERVICE", "FILTERXML"} {
		funcs[n] = &fnDef{min: 0, max: -1, never: true}
	}
	for _, n := range []string{"OFFSET", "INDIRECT", "NOW", "TODAY", "RAND", "RANDBETWEEN", "RANDARRAY"} {
		if f, ok := funcs[n]; ok {
			f.volatile = true
		}
	}
}

// each visits the elements of a reference or an array (a scalar is its own single element), stopping
// when fn returns false. A reference is read up to the used range.
func (c *Ctx) each(v Value, fn func(Value) bool) {
	switch v.K {
	case Ref:
		r, _ := v.Range()
		r = c.clamp(r)
		for row := r.R1; row <= r.R2; row++ {
			for col := r.C1; col <= r.C2; col++ {
				if !fn(c.Src.Cell(r.Sheet, row, col)) {
					return
				}
			}
		}
	case Arr:
		for _, e := range v.Array().V {
			if !fn(e) {
				return
			}
		}
	default:
		fn(v)
	}
}

// numbers gathers the numbers of the arguments the way SUM does: a scalar argument is coerced
// (text that reads as a number, logicals), the elements of a reference or an array count only if they
// are numbers; with withText the logicals and text of references count too (AVERAGEA, MAXA).
func (c *Ctx) numbers(args []Value, withText bool) ([]float64, Value) {
	var out []float64
	var failure Value
	for _, a := range args {
		if a.K == Ref || a.K == Arr {
			c.each(a, func(v Value) bool {
				switch v.K {
				case Num:
					out = append(out, v.N)
				case Err:
					failure = v
					return false
				case Bool:
					if withText {
						out = append(out, v.N)
					}
				case Str:
					if withText {
						out = append(out, 0)
					}
				}
				return true
			})
			if failure.K == Err {
				return nil, failure
			}
			continue
		}
		if isMissing(a) {
			continue
		}
		if a.K == Empty {
			continue
		}
		n, e := ToNumber(a)
		if e.K == Err {
			return nil, e
		}
		out = append(out, n)
	}
	return out, Blank
}

// optional returns the argument i, or def if it is absent or omitted.
func optional(a []Value, i int, def Value) Value {
	if i >= len(a) || isMissing(a[i]) {
		return def
	}
	return a[i]
}

func registerLogic() {
	regLazy("IF", 2, 3, func(c *Ctx, a []formula.Node) Value {
		cond := c.Eval(a[0])
		if c.isMulti(cond) {
			// Elementwise IF over an array condition.
			ca := c.toArray(cond)
			out := &Array{Rows: ca.Rows, Cols: ca.Cols, V: make([]Value, len(ca.V))}
			tv, fv := c.scalar(c.Eval(a[1])), Boolean(false)
			if len(a) > 2 {
				fv = c.scalar(c.Eval(a[2]))
			}
			for i, e := range ca.V {
				b, err := c.boolean(e)
				switch {
				case err.K == Err:
					out.V[i] = err
				case b:
					out.V[i] = tv
				default:
					out.V[i] = fv
				}
			}
			return ArrayValue(out)
		}
		b, err := c.boolean(cond)
		if err.K == Err {
			return err
		}
		if b {
			if _, miss := a[1].(*formula.Missing); miss {
				return Number(0)
			}
			return c.Eval(a[1])
		}
		if len(a) < 3 {
			return Boolean(false)
		}
		if _, miss := a[2].(*formula.Missing); miss {
			return Number(0)
		}
		return c.Eval(a[2])
	})
	regLazy("IFS", 2, -1, func(c *Ctx, a []formula.Node) Value {
		if len(a)%2 != 0 {
			return Error(ErrValue)
		}
		for i := 0; i < len(a); i += 2 {
			b, err := c.boolean(c.Eval(a[i]))
			if err.K == Err {
				return err
			}
			if b {
				return c.Eval(a[i+1])
			}
		}
		return Error(ErrNA)
	})
	regLazy("IFERROR", 2, 2, func(c *Ctx, a []formula.Node) Value {
		v := c.Eval(a[0])
		if s := c.scalar(v); s.K == Err {
			return c.Eval(a[1])
		}
		return v
	})
	regLazy("IFNA", 2, 2, func(c *Ctx, a []formula.Node) Value {
		v := c.Eval(a[0])
		if s := c.scalar(v); s.K == Err && s.ErrCode() == ErrNA {
			return c.Eval(a[1])
		}
		return v
	})
	regLazy("CHOOSE", 2, -1, func(c *Ctx, a []formula.Node) Value {
		n, err := c.num(c.Eval(a[0]))
		if err.K == Err {
			return err
		}
		i := int(math.Floor(n))
		if i < 1 || i >= len(a) {
			return Error(ErrValue)
		}
		return c.Eval(a[i])
	})
	regLazy("SWITCH", 3, -1, func(c *Ctx, a []formula.Node) Value {
		x := c.scalar(c.Eval(a[0]))
		if x.K == Err {
			return x
		}
		rest := a[1:]
		for len(rest) >= 2 {
			v := c.scalar(c.Eval(rest[0]))
			if v.K != Err && compare(x, v) == 0 && (x.K == v.K || x.K == Empty || v.K == Empty) {
				return c.Eval(rest[1])
			}
			rest = rest[2:]
		}
		if len(rest) == 1 {
			return c.Eval(rest[0])
		}
		return Error(ErrNA)
	})
	logical := func(name string, init bool, combine func(acc, b bool) bool) {
		reg(name, 1, -1, func(c *Ctx, a []Value) Value {
			acc := init
			seen := false
			for _, x := range a {
				if x.K == Ref || x.K == Arr {
					var failure Value
					c.each(x, func(v Value) bool {
						switch v.K {
						case Err:
							failure = v
							return false
						case Num, Bool:
							acc = combine(acc, v.N != 0)
							seen = true
						}
						return true
					})
					if failure.K == Err {
						return failure
					}
					continue
				}
				b, err := c.boolean(x)
				if err.K == Err {
					return err
				}
				acc = combine(acc, b)
				seen = true
			}
			if !seen {
				return Error(ErrValue)
			}
			return Boolean(acc)
		})
	}
	logical("AND", true, func(acc, b bool) bool { return acc && b })
	logical("OR", false, func(acc, b bool) bool { return acc || b })
	logical("XOR", false, func(acc, b bool) bool { return acc != b })
	reg("NOT", 1, 1, func(c *Ctx, a []Value) Value {
		b, err := c.boolean(a[0])
		if err.K == Err {
			return err
		}
		return Boolean(!b)
	})
	reg("TRUE", 0, 0, func(c *Ctx, a []Value) Value { return Boolean(true) })
	reg("FALSE", 0, 0, func(c *Ctx, a []Value) Value { return Boolean(false) })
	reg("NA", 0, 0, func(c *Ctx, a []Value) Value { return Error(ErrNA) })
	is := func(name string, f func(c *Ctx, v Value) bool) {
		reg(name, 1, 1, func(c *Ctx, a []Value) Value {
			if c.isMulti(a[0]) {
				arr := c.toArray(a[0])
				out := &Array{Rows: arr.Rows, Cols: arr.Cols, V: make([]Value, len(arr.V))}
				for i, e := range arr.V {
					out.V[i] = Boolean(f(c, e))
				}
				return ArrayValue(out)
			}
			return Boolean(f(c, c.scalar(a[0])))
		})
	}
	is("ISBLANK", func(c *Ctx, v Value) bool { return v.K == Empty })
	is("ISERROR", func(c *Ctx, v Value) bool { return v.K == Err })
	is("ISERR", func(c *Ctx, v Value) bool { return v.K == Err && v.ErrCode() != ErrNA })
	is("ISNA", func(c *Ctx, v Value) bool { return v.K == Err && v.ErrCode() == ErrNA })
	is("ISNUMBER", func(c *Ctx, v Value) bool { return v.K == Num })
	is("ISTEXT", func(c *Ctx, v Value) bool { return v.K == Str })
	is("ISNONTEXT", func(c *Ctx, v Value) bool { return v.K != Str })
	is("ISLOGICAL", func(c *Ctx, v Value) bool { return v.K == Bool })
	is("ISEVEN", func(c *Ctx, v Value) bool { n, e := ToNumber(v); return e.K != Err && math.Mod(math.Trunc(n), 2) == 0 })
	is("ISODD", func(c *Ctx, v Value) bool { n, e := ToNumber(v); return e.K != Err && math.Mod(math.Trunc(n), 2) != 0 })
	reg("ISREF", 1, 1, func(c *Ctx, a []Value) Value { return Boolean(a[0].K == Ref) })
	reg("N", 1, 1, func(c *Ctx, a []Value) Value {
		v := c.scalar(a[0])
		switch v.K {
		case Num, Err:
			return v
		case Bool:
			return Number(v.N)
		}
		return Number(0)
	})
	reg("T", 1, 1, func(c *Ctx, a []Value) Value {
		v := c.scalar(a[0])
		if v.K == Str || v.K == Err {
			return v
		}
		return Text("")
	})
}
