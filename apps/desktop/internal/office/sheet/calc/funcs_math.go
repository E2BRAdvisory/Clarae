package calc

import (
	"math"
	"math/big"
	"strconv"
)

func registerMath() {
	reg("SUM", 0, -1, func(c *Ctx, a []Value) Value {
		ns, e := c.numbers(a, false)
		if e.K == Err {
			return e
		}
		s := 0.0
		for _, n := range ns {
			s += n
		}
		return numResult(s)
	})
	reg("PRODUCT", 1, -1, func(c *Ctx, a []Value) Value {
		ns, e := c.numbers(a, false)
		if e.K == Err {
			return e
		}
		p := 1.0
		for _, n := range ns {
			p *= n
		}
		return numResult(p)
	})
	reg("SUMPRODUCT", 1, -1, func(c *Ctx, a []Value) Value {
		arrs := make([]*Array, len(a))
		for i, x := range a {
			arrs[i] = c.toArray(x)
			if arrs[i].Rows != arrs[0].Rows || arrs[i].Cols != arrs[0].Cols {
				return Error(ErrValue)
			}
		}
		total := 0.0
		for k := range arrs[0].V {
			p := 1.0
			for _, arr := range arrs {
				v := arr.V[k]
				switch v.K {
				case Err:
					return v
				case Num:
					p *= v.N
				case Bool:
					// A logical inside SUMPRODUCT counts as 0 unless it was coerced by an operator.
					p *= 0
				default:
					p *= 0
				}
			}
			total += p
		}
		return numResult(total)
	})
	reg("SUMSQ", 1, -1, func(c *Ctx, a []Value) Value {
		ns, e := c.numbers(a, false)
		if e.K == Err {
			return e
		}
		s := 0.0
		for _, n := range ns {
			s += n * n
		}
		return numResult(s)
	})
	unary := func(name string, f func(float64) (float64, bool)) {
		reg(name, 1, 1, func(c *Ctx, a []Value) Value {
			return c.mapNum(a[0], func(x float64) Value {
				r, ok := f(x)
				if !ok {
					return Error(ErrNum)
				}
				return numResult(r)
			})
		})
	}
	unary("ABS", func(x float64) (float64, bool) { return math.Abs(x), true })
	unary("SQRT", func(x float64) (float64, bool) { return math.Sqrt(x), x >= 0 })
	unary("EXP", func(x float64) (float64, bool) { return math.Exp(x), true })
	unary("LN", func(x float64) (float64, bool) { return math.Log(x), x > 0 })
	unary("LOG10", func(x float64) (float64, bool) { return math.Log10(x), x > 0 })
	unary("SIN", func(x float64) (float64, bool) { return math.Sin(x), true })
	unary("COS", func(x float64) (float64, bool) { return math.Cos(x), true })
	unary("TAN", func(x float64) (float64, bool) { return math.Tan(x), true })
	unary("ASIN", func(x float64) (float64, bool) { return math.Asin(x), x >= -1 && x <= 1 })
	unary("ACOS", func(x float64) (float64, bool) { return math.Acos(x), x >= -1 && x <= 1 })
	unary("ATAN", func(x float64) (float64, bool) { return math.Atan(x), true })
	unary("DEGREES", func(x float64) (float64, bool) { return x * 180 / math.Pi, true })
	unary("RADIANS", func(x float64) (float64, bool) { return x * math.Pi / 180, true })
	unary("INT", func(x float64) (float64, bool) { return math.Floor(x), true })
	unary("SIGN", func(x float64) (float64, bool) {
		switch {
		case x > 0:
			return 1, true
		case x < 0:
			return -1, true
		}
		return 0, true
	})
	unary("EVEN", func(x float64) (float64, bool) {
		r := math.Ceil(math.Abs(x)/2) * 2
		return math.Copysign(r, x), true
	})
	unary("ODD", func(x float64) (float64, bool) {
		r := math.Ceil((math.Abs(x)-1)/2)*2 + 1
		return math.Copysign(r, x), true
	})
	unary("FACT", func(x float64) (float64, bool) {
		if x < 0 || x > 170 {
			return 0, false
		}
		r := 1.0
		for i := 2.0; i <= math.Floor(x); i++ {
			r *= i
		}
		return r, true
	})
	reg("PI", 0, 0, func(c *Ctx, a []Value) Value { return Number(math.Pi) })
	reg("LOG", 1, 2, func(c *Ctx, a []Value) Value {
		x, e := c.num(a[0])
		if e.K == Err {
			return e
		}
		base := 10.0
		if len(a) > 1 {
			if base, e = c.num(a[1]); e.K == Err {
				return e
			}
		}
		if x <= 0 || base <= 0 || base == 1 {
			return Error(ErrNum)
		}
		return numResult(math.Log(x) / math.Log(base))
	})
	binary := func(name string, f func(x, y float64) (float64, ErrCode)) {
		reg(name, 2, 2, func(c *Ctx, a []Value) Value {
			if c.isMulti(a[0]) || c.isMulti(a[1]) {
				return c.zip2(a[0], a[1], func(x, y Value) Value {
					return c.applyBinary(x, y, f)
				})
			}
			return c.applyBinary(c.scalar(a[0]), c.scalar(a[1]), f)
		})
	}
	binary("MOD", func(x, y float64) (float64, ErrCode) {
		if y == 0 {
			return 0, ErrDiv0
		}
		return x - y*math.Floor(x/y), 0
	})
	binary("POWER", func(x, y float64) (float64, ErrCode) {
		if x == 0 && y == 0 {
			return 0, ErrNum
		}
		r := math.Pow(x, y)
		if math.IsNaN(r) || math.IsInf(r, 0) {
			return 0, ErrNum
		}
		return r, 0
	})
	binary("ATAN2", func(x, y float64) (float64, ErrCode) {
		if x == 0 && y == 0 {
			return 0, ErrDiv0
		}
		return math.Atan2(y, x), 0
	})
	binary("QUOTIENT", func(x, y float64) (float64, ErrCode) {
		if y == 0 {
			return 0, ErrDiv0
		}
		return math.Trunc(x / y), 0
	})
	binary("COMBIN", func(n, k float64) (float64, ErrCode) {
		n, k = math.Trunc(n), math.Trunc(k)
		if n < 0 || k < 0 || k > n {
			return 0, ErrNum
		}
		r := new(big.Int).Binomial(int64(n), int64(k))
		f, _ := new(big.Float).SetInt(r).Float64()
		return f, 0
	})
	round := func(name string, f func(x float64, d int) float64) {
		reg(name, 2, 2, func(c *Ctx, a []Value) Value {
			return c.zip2(a[0], a[1], func(x, y Value) Value {
				return c.applyBinary(x, y, func(v, d float64) (float64, ErrCode) {
					if math.Abs(d) > 300 {
						return 0, ErrNum
					}
					return f(v, int(math.Trunc(d))), 0
				})
			})
		})
	}
	round("ROUND", roundHalfAway)
	round("ROUNDUP", func(x float64, d int) float64 { return roundDir(x, d, true) })
	round("ROUNDDOWN", func(x float64, d int) float64 { return roundDir(x, d, false) })
	reg("TRUNC", 1, 2, func(c *Ctx, a []Value) Value {
		d := optional(a, 1, Number(0))
		return c.zip2(a[0], d, func(x, y Value) Value {
			return c.applyBinary(x, y, func(v, d float64) (float64, ErrCode) { return roundDir(v, int(d), false), 0 })
		})
	})
	multiple := func(name string, up bool) {
		reg(name, 1, 3, func(c *Ctx, a []Value) Value {
			x, e := c.num(a[0])
			if e.K == Err {
				return e
			}
			sig := 1.0
			if x < 0 {
				sig = -1
			}
			if len(a) > 1 && !isMissing(a[1]) {
				if sig, e = c.num(a[1]); e.K == Err {
					return e
				}
			}
			if sig == 0 {
				return Number(0)
			}
			if x/sig < 0 && name != "MROUND" {
				// the legacy functions refuse signs that differ
				return Error(ErrNum)
			}
			if name == "MROUND" {
				return numResult(math.Round(x/sig) * sig)
			}
			if up {
				return numResult(math.Ceil(x/sig) * sig)
			}
			return numResult(math.Floor(x/sig) * sig)
		})
	}
	multiple("CEILING", true)
	multiple("FLOOR", false)
	multiple("MROUND", false)
	multiple("CEILING.MATH", true)
	multiple("FLOOR.MATH", false)
	regVolatile("RAND", 0, 0, func(c *Ctx, a []Value) Value { return Number(c.rand()) })
	regVolatile("RANDBETWEEN", 2, 2, func(c *Ctx, a []Value) Value {
		lo, e := c.num(a[0])
		if e.K == Err {
			return e
		}
		hi, e := c.num(a[1])
		if e.K == Err {
			return e
		}
		lo, hi = math.Ceil(lo), math.Floor(hi)
		if lo > hi {
			return Error(ErrNum)
		}
		return Number(lo + math.Floor(c.rand()*(hi-lo+1)))
	})
	reg("GCD", 1, -1, func(c *Ctx, a []Value) Value {
		ns, e := c.numbers(a, false)
		if e.K == Err {
			return e
		}
		g := int64(0)
		for _, n := range ns {
			if n < 0 {
				return Error(ErrNum)
			}
			g = gcd(g, int64(n))
		}
		return Number(float64(g))
	})
	reg("LCM", 1, -1, func(c *Ctx, a []Value) Value {
		ns, e := c.numbers(a, false)
		if e.K == Err {
			return e
		}
		l := int64(1)
		for _, n := range ns {
			if n < 0 {
				return Error(ErrNum)
			}
			if n == 0 {
				return Number(0)
			}
			g := gcd(l, int64(n))
			l = l / g * int64(n)
			if l > 1<<53 {
				return Error(ErrNum)
			}
		}
		return Number(float64(l))
	})
	reg("SUBTOTAL", 2, -1, func(c *Ctx, a []Value) Value {
		code, e := c.num(a[0])
		if e.K == Err {
			return e
		}
		fn := int(code)
		if fn > 100 {
			fn -= 100
		}
		names := map[int]string{1: "AVERAGE", 2: "COUNT", 3: "COUNTA", 4: "MAX", 5: "MIN", 6: "PRODUCT", 7: "STDEV", 8: "STDEVP", 9: "SUM", 10: "VAR", 11: "VARP"}
		name, ok := names[fn]
		if !ok {
			return Error(ErrValue)
		}
		return funcs[name].fn(c, a[1:])
	})
}

func gcd(a, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func (c *Ctx) rand() float64 {
	if c.Rand != nil {
		return c.Rand()
	}
	return 0.5
}

// roundHalfAway rounds to d decimals, halves away from zero, working on 15 significant digits
// as Excel does so that 2.675 rounds to 2.68.
func roundHalfAway(x float64, d int) float64 {
	if x == 0 || math.IsNaN(x) || math.IsInf(x, 0) || d > 15 {
		return x
	}
	p := math.Pow10(d)
	y := x * p
	if math.IsInf(y, 0) {
		return x
	}
	y15, err := strconv.ParseFloat(strconv.FormatFloat(y, 'g', 15, 64), 64)
	if err == nil {
		y = y15
	}
	return math.Round(y) / p
}

func roundDir(x float64, d int, up bool) float64 {
	if x == 0 || d > 15 {
		return x
	}
	p := math.Pow10(d)
	y := x * p
	// Guard the representation error: 1.1*10 = 11.000000000000002.
	yr := math.Round(y)
	if math.Abs(y-yr) < 1e-9*math.Max(1, math.Abs(y)) {
		y = yr
	}
	if up {
		y = math.Ceil(math.Abs(y))
	} else {
		y = math.Floor(math.Abs(y))
	}
	return math.Copysign(y, x) / p
}

// mapNum applies f to a number, or elementwise to an array.
func (c *Ctx) mapNum(v Value, f func(float64) Value) Value {
	if c.isMulti(v) {
		a := c.toArray(v)
		out := &Array{Rows: a.Rows, Cols: a.Cols, V: make([]Value, len(a.V))}
		for i, e := range a.V {
			out.V[i] = c.mapNum(e, f)
		}
		return ArrayValue(out)
	}
	n, e := c.num(v)
	if e.K == Err {
		return e
	}
	return f(n)
}

func (c *Ctx) applyBinary(x, y Value, f func(a, b float64) (float64, ErrCode)) Value {
	a, e := ToNumber(c.scalar(x))
	if e.K == Err {
		return e
	}
	b, e := ToNumber(c.scalar(y))
	if e.K == Err {
		return e
	}
	r, code := f(a, b)
	if code != 0 {
		return Error(code)
	}
	return numResult(r)
}

// zip2 combines two arguments elementwise when either is an array.
func (c *Ctx) zip2(x, y Value, f func(a, b Value) Value) Value {
	if !c.isMulti(x) && !c.isMulti(y) {
		return f(c.scalar(x), c.scalar(y))
	}
	la, ra := c.toArray(x), c.toArray(y)
	rows, cols := max(la.Rows, ra.Rows), max(la.Cols, ra.Cols)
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
			out.V[i*cols+j] = f(get(la, i, j), get(ra, i, j))
		}
	}
	return ArrayValue(out)
}
