package calc

import (
	"math"
	"strings"

	"clarae/apps/desktop/internal/office/sheet/formula"
)

// lambda is a function value: the parameters, the body and the variables visible where it was made.
type lambda struct {
	params []string
	body   formula.Node
	env    []map[string]Value
}

const (
	maxLambdaSteps = 2_000_000 // calls of lambdas in one evaluation
	maxLambdaDepth = 400       // nested calls of lambdas
	maxMakeArray   = 1_000_000 // cells MAKEARRAY and friends build
)

func varKey(name string) string {
	return strings.ToUpper(strings.TrimPrefix(name, formula.ParamPrefix))
}

// variable looks a LET variable or lambda parameter up, innermost scope first.
func (c *Ctx) variable(name string) (Value, bool) {
	if len(c.scopes) == 0 {
		return Value{}, false
	}
	k := varKey(name)
	for i := len(c.scopes) - 1; i >= 0; i-- {
		if v, ok := c.scopes[i][k]; ok {
			return v, true
		}
	}
	return Value{}, false
}

func (c *Ctx) bind(name string, v Value) {
	c.scopes = append(c.scopes, map[string]Value{varKey(name): v})
}

// invokeValue calls a lambda value with unevaluated arguments.
func (c *Ctx) invokeValue(fv Value, args []formula.Node) Value {
	if fv.K == Err {
		return fv
	}
	if fv.K != Fn {
		return Error(ErrValue)
	}
	vals := make([]Value, len(args))
	for i, a := range args {
		if _, miss := a.(*formula.Missing); miss {
			vals[i] = Value{K: Empty, S: "\x00missing"}
			continue
		}
		vals[i] = c.Eval(a)
	}
	return c.apply(fv.x.fn, vals)
}

func (c *Ctx) evalInvoke(t *formula.Invoke) Value {
	return c.invokeValue(c.Eval(t.Fn), t.Args)
}

// apply runs a lambda on evaluated arguments. A parameter that got no argument is omitted
// (ISOMITTED); more arguments than parameters is an error.
func (c *Ctx) apply(l *lambda, args []Value) Value {
	if len(args) > len(l.params) {
		return Error(ErrValue)
	}
	c.steps++
	if c.steps > maxLambdaSteps || c.lambdaDepth >= maxLambdaDepth {
		return Error(ErrCalc)
	}
	// Lambda calls have their own, higher limit of nesting: the recursion of a lambda is not a formula
	// nested too deeply.
	c.lambdaDepth++
	saveDepth := c.depth
	c.depth = 0
	defer func() { c.lambdaDepth--; c.depth = saveDepth }()
	scope := make(map[string]Value, len(l.params))
	for i, p := range l.params {
		if i < len(args) {
			scope[varKey(p)] = args[i]
		} else {
			scope[varKey(p)] = Value{K: Empty, S: "\x00missing"}
		}
	}
	save := c.scopes
	c.scopes = append(append([]map[string]Value(nil), l.env...), scope)
	v := c.Eval(l.body)
	c.scopes = save
	return v
}

// call1 applies a lambda to evaluated arguments and reduces the result to one cell value.
func (c *Ctx) callFn(fv Value, args ...Value) Value {
	if fv.K != Fn {
		if fv.K == Err {
			return fv
		}
		return Error(ErrValue)
	}
	r := c.apply(fv.x.fn, args)
	if r.K == Ref {
		r = c.scalarOrArray(r)
	}
	return r
}

// scalarOrArray reads a reference: one cell as its value, several as an array.
func (c *Ctx) scalarOrArray(v Value) Value {
	if v.K != Ref {
		return v
	}
	if rg, _ := v.Range(); rg.Rows()*rg.Cols() > 1 {
		return ArrayValue(c.toArray(v))
	}
	return c.scalar(v)
}

func registerLambda() {
	regLazy("LET", 3, -1, func(c *Ctx, a []formula.Node) Value {
		if len(a)%2 == 0 {
			return Error(ErrValue)
		}
		save := c.scopes
		defer func() { c.scopes = save }()
		for i := 0; i+1 < len(a); i += 2 {
			nm, ok := a[i].(*formula.Name)
			if !ok || nm.HasSheet {
				return Error(ErrName)
			}
			v := c.Eval(a[i+1])
			c.bind(nm.Name, v)
		}
		return c.Eval(a[len(a)-1])
	})
	regLazy("LAMBDA", 1, -1, func(c *Ctx, a []formula.Node) Value {
		l := &lambda{body: a[len(a)-1], env: append([]map[string]Value(nil), c.scopes...)}
		for _, p := range a[:len(a)-1] {
			nm, ok := p.(*formula.Name)
			if !ok || nm.HasSheet {
				return Error(ErrValue)
			}
			l.params = append(l.params, nm.Name)
		}
		return Value{K: Fn, x: &ext{fn: l}}
	})
	regLazy("ISOMITTED", 1, 1, func(c *Ctx, a []formula.Node) Value {
		nm, ok := a[0].(*formula.Name)
		if !ok {
			return Error(ErrValue)
		}
		v, found := c.variable(nm.Name)
		return Boolean(found && isMissing(v))
	})
	reg("MAP", 2, -1, func(c *Ctx, a []Value) Value {
		fv := a[len(a)-1]
		arrs := make([]*Array, len(a)-1)
		rows, cols := 0, 0
		for i, x := range a[:len(a)-1] {
			if x.K == Err {
				return x
			}
			arrs[i] = c.toArray(x)
			rows, cols = max(rows, arrs[i].Rows), max(cols, arrs[i].Cols)
		}
		if rows*cols > maxMakeArray {
			return Error(ErrCalc)
		}
		out := &Array{Rows: rows, Cols: cols, V: make([]Value, rows*cols)}
		for i := 0; i < rows; i++ {
			for j := 0; j < cols; j++ {
				args := make([]Value, len(arrs))
				for k, ar := range arrs {
					if i < ar.Rows && j < ar.Cols {
						args[k] = ar.V[i*ar.Cols+j]
					} else {
						args[k] = Error(ErrNA)
					}
				}
				r := c.callFn(fv, args...)
				if r.K == Arr || r.K == Fn {
					return Error(ErrCalc)
				}
				out.V[i*cols+j] = blankToZero(r)
			}
		}
		return ArrayValue(out)
	})
	scan := func(name string, keep bool) {
		reg(name, 3, 3, func(c *Ctx, a []Value) Value {
			acc := c.scalarOrArray(a[0])
			if acc.K == Err {
				return acc
			}
			arr := c.toArray(a[1])
			out := &Array{Rows: arr.Rows, Cols: arr.Cols, V: make([]Value, len(arr.V))}
			for i, e := range arr.V {
				acc = c.callFn(a[2], acc, e)
				if acc.K == Fn {
					return Error(ErrCalc)
				}
				out.V[i] = blankToZero(acc)
			}
			if keep {
				return ArrayValue(out)
			}
			return acc
		})
	}
	scan("REDUCE", false)
	scan("SCAN", true)
	reg("BYROW", 2, 2, func(c *Ctx, a []Value) Value {
		arr := c.toArray(a[0])
		out := &Array{Rows: arr.Rows, Cols: 1, V: make([]Value, arr.Rows)}
		for i := 0; i < arr.Rows; i++ {
			row := &Array{Rows: 1, Cols: arr.Cols, V: arr.V[i*arr.Cols : (i+1)*arr.Cols]}
			r := c.callFn(a[1], ArrayValue(row))
			if r.K == Arr || r.K == Fn {
				return Error(ErrCalc)
			}
			out.V[i] = blankToZero(r)
		}
		return ArrayValue(out)
	})
	reg("BYCOL", 2, 2, func(c *Ctx, a []Value) Value {
		arr := c.toArray(a[0])
		out := &Array{Rows: 1, Cols: arr.Cols, V: make([]Value, arr.Cols)}
		for j := 0; j < arr.Cols; j++ {
			col := &Array{Rows: arr.Rows, Cols: 1, V: make([]Value, arr.Rows)}
			for i := 0; i < arr.Rows; i++ {
				col.V[i] = arr.V[i*arr.Cols+j]
			}
			r := c.callFn(a[1], ArrayValue(col))
			if r.K == Arr || r.K == Fn {
				return Error(ErrCalc)
			}
			out.V[j] = blankToZero(r)
		}
		return ArrayValue(out)
	})
	reg("MAKEARRAY", 3, 3, func(c *Ctx, a []Value) Value {
		rn, e := c.num(a[0])
		if e.K == Err {
			return e
		}
		cn, e := c.num(a[1])
		if e.K == Err {
			return e
		}
		rn, cn = math.Trunc(rn), math.Trunc(cn)
		if !(rn >= 1 && cn >= 1) {
			return Error(ErrValue)
		}
		if !(rn*cn <= maxMakeArray) { // as floats: the product of two huge numbers must not wrap
			return Error(ErrCalc)
		}
		rows, cols := int(rn), int(cn)
		out := &Array{Rows: rows, Cols: cols, V: make([]Value, rows*cols)}
		for i := 0; i < rows; i++ {
			for j := 0; j < cols; j++ {
				r := c.callFn(a[2], Number(float64(i+1)), Number(float64(j+1)))
				if r.K == Arr || r.K == Fn {
					return Error(ErrCalc)
				}
				out.V[i*cols+j] = blankToZero(r)
			}
		}
		return ArrayValue(out)
	})
}

func blankToZero(v Value) Value {
	if v.K == Empty {
		return Number(0)
	}
	return v
}
