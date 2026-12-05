package calc

import (
	"math"
)

// The financial functions follow the sign convention of the spreadsheet: money paid out is
// negative, money received positive. The formulas are the closed forms of the annuity equation
//
//	pv*(1+r)^n + pmt*(1+r*type)*((1+r)^n-1)/r + fv = 0
//
// (with r = 0 the limit pv + pmt*n + fv = 0).

func annuityFV(rate, nper, pmt, pv, typ float64) float64 {
	if rate == 0 {
		return -(pv + pmt*nper)
	}
	p := math.Pow(1+rate, nper)
	return -(pv*p + pmt*(1+rate*typ)*(p-1)/rate)
}

func annuityPV(rate, nper, pmt, fv, typ float64) float64 {
	if rate == 0 {
		return -(fv + pmt*nper)
	}
	p := math.Pow(1+rate, nper)
	return -(fv + pmt*(1+rate*typ)*(p-1)/rate) / p
}

func annuityPMT(rate, nper, pv, fv, typ float64) float64 {
	if rate == 0 {
		return -(pv + fv) / nper
	}
	p := math.Pow(1+rate, nper)
	return -(rate * (pv*p + fv)) / ((1 + rate*typ) * (p - 1))
}

// nums reads the scalar numeric arguments a[from:] with defaults for the omitted ones.
func (c *Ctx) nums(a []Value, defs ...float64) ([]float64, Value) {
	out := make([]float64, len(defs))
	for i := range defs {
		if i >= len(a) || isMissing(a[i]) {
			out[i] = defs[i]
			continue
		}
		n, e := c.num(a[i])
		if e.K == Err {
			return nil, e
		}
		out[i] = n
	}
	return out, Blank
}

func timing(t float64) float64 {
	if t != 0 {
		return 1
	}
	return 0
}

// cashflows reads a range or array of numbers (text and blanks of a reference are ignored).
func (c *Ctx) cashflows(v Value) ([]float64, Value) {
	if v.K == Err {
		return nil, v
	}
	return c.numbers([]Value{v}, false)
}

// irrOf finds the rate that makes the discounted flows sum to zero. t holds the time of each flow in
// periods (years for XIRR); Newton's method from the guess, then bisection over a bracket.
func irrOf(flows, t []float64, guess float64) (float64, bool) {
	f := func(r float64) float64 {
		s := 0.0
		for i, v := range flows {
			s += v / math.Pow(1+r, t[i])
		}
		return s
	}
	df := func(r float64) float64 {
		s := 0.0
		for i, v := range flows {
			s -= t[i] * v / math.Pow(1+r, t[i]+1)
		}
		return s
	}
	scale := 0.0
	for _, v := range flows {
		scale += math.Abs(v)
	}
	r := guess
	for i := 0; i < 100; i++ {
		fv, d := f(r), df(r)
		if math.IsNaN(fv) || d == 0 || math.IsNaN(d) {
			break
		}
		nr := r - fv/d
		if nr <= -1 {
			nr = (r - 1) / 2
		}
		// A step that stops moving is a root only if the function is small there; near -1 it can
		// stop because the iteration is crushed against the pole.
		if math.Abs(nr-r) < 1e-12 {
			if nr > -1 && !math.IsNaN(nr) && !math.IsInf(nr, 0) && math.Abs(f(nr)) <= 1e-7*(1+scale) {
				return nr, true
			}
			break
		}
		r = nr
	}
	// Bisection over the rates the flows can have.
	lo, hi := -0.999999, 1.0
	flo := f(lo)
	for hi < 1e6 && math.Signbit(f(hi)) == math.Signbit(flo) {
		hi *= 2
	}
	fhi := f(hi)
	if math.IsNaN(flo) || math.IsNaN(fhi) || math.Signbit(flo) == math.Signbit(fhi) {
		return 0, false
	}
	for i := 0; i < 300; i++ {
		mid := (lo + hi) / 2
		fm := f(mid)
		if math.Signbit(fm) == math.Signbit(flo) {
			lo, flo = mid, fm
		} else {
			hi = mid
		}
		if hi-lo < 1e-14 {
			break
		}
	}
	return (lo + hi) / 2, true
}

func hasSignChange(v []float64) bool {
	pos, neg := false, false
	for _, x := range v {
		pos = pos || x > 0
		neg = neg || x < 0
	}
	return pos && neg
}

// maxDepreciationPeriods bounds the loop of DDB and DB (the life is a number a hostile file can make huge).
const maxDepreciationPeriods = 1_000_000

func registerFinance() {
	reg("PMT", 3, 5, func(c *Ctx, a []Value) Value {
		n, e := c.nums(a, 0, 0, 0, 0, 0)
		if e.K == Err {
			return e
		}
		if n[1] == 0 {
			return Error(ErrNum)
		}
		return numResult(annuityPMT(n[0], n[1], n[2], n[3], timing(n[4])))
	})
	reg("FV", 3, 5, func(c *Ctx, a []Value) Value {
		n, e := c.nums(a, 0, 0, 0, 0, 0)
		if e.K == Err {
			return e
		}
		return numResult(annuityFV(n[0], n[1], n[2], n[3], timing(n[4])))
	})
	reg("PV", 3, 5, func(c *Ctx, a []Value) Value {
		n, e := c.nums(a, 0, 0, 0, 0, 0)
		if e.K == Err {
			return e
		}
		return numResult(annuityPV(n[0], n[1], n[2], n[3], timing(n[4])))
	})
	reg("NPER", 3, 5, func(c *Ctx, a []Value) Value {
		n, e := c.nums(a, 0, 0, 0, 0, 0)
		if e.K == Err {
			return e
		}
		rate, pmt, pv, fv, typ := n[0], n[1], n[2], n[3], timing(n[4])
		if rate == 0 {
			if pmt == 0 {
				return Error(ErrNum)
			}
			return numResult(-(pv + fv) / pmt)
		}
		z := pmt * (1 + rate*typ) / rate
		if (z+pv) == 0 || (z-fv)/(z+pv) <= 0 || rate <= -1 {
			return Error(ErrNum)
		}
		return numResult(math.Log((z-fv)/(z+pv)) / math.Log(1+rate))
	})
	reg("RATE", 3, 6, func(c *Ctx, a []Value) Value {
		n, e := c.nums(a, 0, 0, 0, 0, 0, 0.1)
		if e.K == Err {
			return e
		}
		nper, pmt, pv, fv, typ, guess := n[0], n[1], n[2], n[3], timing(n[4]), n[5]
		if nper <= 0 {
			return Error(ErrNum)
		}
		f := func(r float64) float64 {
			if math.Abs(r) < 1e-12 {
				return pv + pmt*nper + fv
			}
			p := math.Pow(1+r, nper)
			return pv*p + pmt*(1+r*typ)*(p-1)/r + fv
		}
		tol := 1e-7 * (1 + math.Abs(pv) + math.Abs(fv) + math.Abs(pmt)*nper)
		r := guess
		for i := 0; i < 200; i++ {
			fr := f(r)
			h := 1e-7 * math.Max(1, math.Abs(r))
			d := (f(r+h) - f(r-h)) / (2 * h)
			if d == 0 || math.IsNaN(d) || math.IsNaN(fr) {
				break
			}
			nr := r - fr/d
			if nr <= -1 {
				nr = (r - 1) / 2
			}
			if math.Abs(nr-r) < 1e-10 {
				// accept a root, not a stall near the pole at -1
				if nr > -1 && math.Abs(f(nr)) <= tol {
					return numResult(nr)
				}
				break
			}
			r = nr
		}
		// Newton failed: look for a sign change between -0.999999 and a large rate.
		lo, hi := -0.999999, 1.0
		flo := f(lo)
		for hi < 1e6 && math.Signbit(f(hi)) == math.Signbit(flo) {
			hi *= 2
		}
		fhi := f(hi)
		if math.IsNaN(flo) || math.IsNaN(fhi) || math.Signbit(flo) == math.Signbit(fhi) {
			return Error(ErrNum)
		}
		for i := 0; i < 300 && hi-lo > 1e-14; i++ {
			mid := (lo + hi) / 2
			if fm := f(mid); math.Signbit(fm) == math.Signbit(flo) {
				lo, flo = mid, fm
			} else {
				hi = mid
			}
		}
		return numResult((lo + hi) / 2)
	})
	ipmt := func(rate, per, nper, pv, fv, typ float64) float64 {
		pmt := annuityPMT(rate, nper, pv, fv, typ)
		var k float64
		switch {
		case per == 1:
			if typ != 0 {
				return 0
			}
			return -pv * rate
		case typ != 0:
			k = annuityFV(rate, per-2, pmt, pv, 1) - pmt
		default:
			k = annuityFV(rate, per-1, pmt, pv, 0)
		}
		return k * rate
	}
	pmtPer := func(c *Ctx, a []Value, principal bool) Value {
		n, e := c.nums(a, 0, 0, 0, 0, 0, 0)
		if e.K == Err {
			return e
		}
		rate, per, nper, pv, fv, typ := n[0], math.Trunc(n[1]), n[2], n[3], n[4], timing(n[5])
		if per < 1 || per > nper || nper <= 0 {
			return Error(ErrNum)
		}
		i := ipmt(rate, per, nper, pv, fv, typ)
		if principal {
			return numResult(annuityPMT(rate, nper, pv, fv, typ) - i)
		}
		return numResult(i)
	}
	reg("IPMT", 4, 6, func(c *Ctx, a []Value) Value { return pmtPer(c, a, false) })
	reg("PPMT", 4, 6, func(c *Ctx, a []Value) Value { return pmtPer(c, a, true) })
	reg("NPV", 2, -1, func(c *Ctx, a []Value) Value {
		rate, e := c.num(a[0])
		if e.K == Err {
			return e
		}
		if rate == -1 {
			return Error(ErrDiv0)
		}
		vals, e := c.numbers(a[1:], false)
		if e.K == Err {
			return e
		}
		s := 0.0
		for i, v := range vals {
			s += v / math.Pow(1+rate, float64(i+1))
		}
		return numResult(s)
	})
	datesOf := func(c *Ctx, v Value, n int) ([]float64, Value) {
		ds, e := c.cashflows(v)
		if e.K == Err {
			return nil, e
		}
		if len(ds) != n {
			return nil, Error(ErrNum)
		}
		for _, x := range ds {
			if x < ds[0] {
				return nil, Error(ErrNum)
			}
		}
		return ds, Blank
	}
	reg("XNPV", 3, 3, func(c *Ctx, a []Value) Value {
		rate, e := c.num(a[0])
		if e.K == Err {
			return e
		}
		vals, e := c.cashflows(a[1])
		if e.K == Err {
			return e
		}
		ds, e := datesOf(c, a[2], len(vals))
		if e.K == Err {
			return e
		}
		if rate <= -1 || len(vals) == 0 {
			return Error(ErrNum)
		}
		s := 0.0
		for i, v := range vals {
			s += v / math.Pow(1+rate, (ds[i]-ds[0])/365)
		}
		return numResult(s)
	})
	reg("IRR", 1, 2, func(c *Ctx, a []Value) Value {
		vals, e := c.cashflows(a[0])
		if e.K == Err {
			return e
		}
		g, e := c.nums(a[1:], 0.1)
		if e.K == Err {
			return e
		}
		if !hasSignChange(vals) {
			return Error(ErrNum)
		}
		t := make([]float64, len(vals))
		for i := range t {
			t[i] = float64(i)
		}
		r, ok := irrOf(vals, t, g[0])
		if !ok {
			return Error(ErrNum)
		}
		return numResult(r)
	})
	reg("XIRR", 2, 3, func(c *Ctx, a []Value) Value {
		vals, e := c.cashflows(a[0])
		if e.K == Err {
			return e
		}
		ds, e := datesOf(c, a[1], len(vals))
		if e.K == Err {
			return e
		}
		g, e := c.nums(a[2:], 0.1)
		if e.K == Err {
			return e
		}
		if !hasSignChange(vals) {
			return Error(ErrNum)
		}
		t := make([]float64, len(vals))
		for i := range t {
			t[i] = (ds[i] - ds[0]) / 365
		}
		r, ok := irrOf(vals, t, g[0])
		if !ok {
			return Error(ErrNum)
		}
		return numResult(r)
	})
	reg("MIRR", 3, 3, func(c *Ctx, a []Value) Value {
		vals, e := c.cashflows(a[0])
		if e.K == Err {
			return e
		}
		n, e := c.nums(a[1:], 0, 0)
		if e.K == Err {
			return e
		}
		fin, re := n[0], n[1]
		var pos, neg float64
		count := float64(len(vals))
		for i, v := range vals {
			if v > 0 {
				pos += v * math.Pow(1+re, count-1-float64(i))
			} else {
				neg += v / math.Pow(1+fin, float64(i))
			}
		}
		if !hasSignChange(vals) || neg == 0 || count < 2 {
			return Error(ErrDiv0)
		}
		return numResult(math.Pow(-pos/neg, 1/(count-1)) - 1)
	})
	reg("SLN", 3, 3, func(c *Ctx, a []Value) Value {
		n, e := c.nums(a, 0, 0, 0)
		if e.K == Err {
			return e
		}
		if n[2] == 0 {
			return Error(ErrDiv0)
		}
		return numResult((n[0] - n[1]) / n[2])
	})
	reg("SYD", 4, 4, func(c *Ctx, a []Value) Value {
		n, e := c.nums(a, 0, 0, 0, 0)
		if e.K == Err {
			return e
		}
		cost, salvage, life, per := n[0], n[1], n[2], n[3]
		if life <= 0 || per < 1 || per > life || salvage < 0 {
			return Error(ErrNum)
		}
		return numResult((cost - salvage) * (life - per + 1) * 2 / (life * (life + 1)))
	})
	reg("DDB", 4, 5, func(c *Ctx, a []Value) Value {
		n, e := c.nums(a, 0, 0, 0, 0, 2)
		if e.K == Err {
			return e
		}
		cost, salvage, life, period, factor := n[0], n[1], n[2], n[3], n[4]
		if cost < 0 || salvage < 0 || life <= 0 || period < 1 || period > life || factor <= 0 || period > maxDepreciationPeriods {
			return Error(ErrNum)
		}
		total, dep := 0.0, 0.0
		for i := 1; i <= int(math.Ceil(period)); i++ {
			dep = math.Min((cost-total)*factor/life, math.Max(cost-salvage-total, 0))
			total += dep
		}
		return numResult(dep)
	})
	reg("DB", 4, 5, func(c *Ctx, a []Value) Value {
		n, e := c.nums(a, 0, 0, 0, 0, 12)
		if e.K == Err {
			return e
		}
		cost, salvage, life, period, month := n[0], n[1], n[2], n[3], math.Trunc(n[4])
		if cost < 0 || salvage < 0 || life <= 0 || period < 1 || month < 1 || month > 12 || period > life+1 || period > maxDepreciationPeriods {
			return Error(ErrNum)
		}
		if cost == 0 {
			return Number(0)
		}
		rate := math.Round((1-math.Pow(salvage/cost, 1/life))*1000) / 1000
		total, dep := 0.0, 0.0
		for i := 1; i <= int(period); i++ {
			switch {
			case i == 1:
				dep = cost * rate * month / 12
			case float64(i) == life+1:
				dep = (cost - total) * rate * (12 - month) / 12
			default:
				dep = (cost - total) * rate
			}
			total += dep
		}
		return numResult(dep)
	})
	reg("EFFECT", 2, 2, func(c *Ctx, a []Value) Value {
		n, e := c.nums(a, 0, 0)
		if e.K == Err {
			return e
		}
		p := math.Trunc(n[1])
		if n[0] <= 0 || p < 1 {
			return Error(ErrNum)
		}
		return numResult(math.Pow(1+n[0]/p, p) - 1)
	})
	reg("NOMINAL", 2, 2, func(c *Ctx, a []Value) Value {
		n, e := c.nums(a, 0, 0)
		if e.K == Err {
			return e
		}
		p := math.Trunc(n[1])
		if n[0] <= 0 || p < 1 {
			return Error(ErrNum)
		}
		return numResult(p * (math.Pow(1+n[0], 1/p) - 1))
	})
}
