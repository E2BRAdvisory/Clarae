package calc

import (
	"math"
	"strings"
	"time"

	"clarae/apps/desktop/internal/office/sheet/numfmt"
)

func (c *Ctx) serialParts(v Value) (y, m, d, wd int, frac float64, e Value) {
	n, err := c.num(v)
	if err.K == Err {
		return 0, 0, 0, 0, 0, err
	}
	if n < 0 {
		return 0, 0, 0, 0, 0, Error(ErrNum)
	}
	y, m, d, wd, ok := numfmt.FromSerial(n, c.Src.Date1904())
	if !ok {
		return 0, 0, 0, 0, 0, Error(ErrNum)
	}
	return y, m, d, wd, n - math.Floor(n), Blank
}

func nowSerial(c *Ctx) float64 {
	t := c.Src.Now()
	local := time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
	days := numfmt.ToSerial(t.Year(), int(t.Month()), t.Day(), c.Src.Date1904())
	secs := float64(local.Hour()*3600+local.Minute()*60+local.Second()) / 86400
	return days + secs
}

func registerDate() {
	part := func(name string, f func(y, m, d, wd int, frac float64) float64) {
		reg(name, 1, 1, func(c *Ctx, a []Value) Value {
			return c.mapStrV(a[0], func(x Value) Value {
				y, m, d, wd, frac, e := c.serialParts(x)
				if e.K == Err {
					return e
				}
				return Number(f(y, m, d, wd, frac))
			})
		})
	}
	part("YEAR", func(y, m, d, wd int, f float64) float64 { return float64(y) })
	part("MONTH", func(y, m, d, wd int, f float64) float64 { return float64(m) })
	part("DAY", func(y, m, d, wd int, f float64) float64 { return float64(d) })
	secs := func(f float64) int { return int(math.Round(f * 86400)) }
	part("HOUR", func(y, m, d, wd int, f float64) float64 { return float64(secs(f) / 3600 % 24) })
	part("MINUTE", func(y, m, d, wd int, f float64) float64 { return float64(secs(f) / 60 % 60) })
	part("SECOND", func(y, m, d, wd int, f float64) float64 { return float64(secs(f) % 60) })
	reg("DATE", 3, 3, func(c *Ctx, a []Value) Value {
		y, e := c.num(a[0])
		if e.K == Err {
			return e
		}
		m, e := c.num(a[1])
		if e.K == Err {
			return e
		}
		d, e := c.num(a[2])
		if e.K == Err {
			return e
		}
		y, m, d = math.Trunc(y), math.Trunc(m), math.Trunc(d)
		if y < 0 || y > 9999 {
			return Error(ErrNum)
		}
		if y < 1900 && !c.Src.Date1904() {
			y += 1900
		}
		if math.Abs(m) > 1e6 || math.Abs(d) > 1e7 {
			return Error(ErrNum)
		}
		s := numfmt.ToSerial(int(y), int(m), int(d), c.Src.Date1904())
		if s < 0 && !c.Src.Date1904() {
			return Error(ErrNum)
		}
		return Number(s)
	})
	reg("TIME", 3, 3, func(c *Ctx, a []Value) Value {
		h, e := c.num(a[0])
		if e.K == Err {
			return e
		}
		m, e := c.num(a[1])
		if e.K == Err {
			return e
		}
		s, e := c.num(a[2])
		if e.K == Err {
			return e
		}
		t := math.Trunc(h)*3600 + math.Trunc(m)*60 + math.Trunc(s)
		if t < 0 {
			return Error(ErrNum)
		}
		return Number(math.Mod(t, 86400) / 86400)
	})
	regVolatile("TODAY", 0, 0, func(c *Ctx, a []Value) Value { return Number(math.Floor(nowSerial(c))) })
	regVolatile("NOW", 0, 0, func(c *Ctx, a []Value) Value { return Number(nowSerial(c)) })
	reg("WEEKDAY", 1, 2, func(c *Ctx, a []Value) Value {
		_, _, _, wd, _, e := c.serialParts(a[0])
		if e.K == Err {
			return e
		}
		kind := 1.0
		if len(a) > 1 && !isMissing(a[1]) {
			var err Value
			if kind, err = c.num(a[1]); err.K == Err {
				return err
			}
		}
		switch int(kind) {
		case 1:
			return Number(float64(wd + 1))
		case 2:
			return Number(float64((wd+6)%7 + 1))
		case 3:
			return Number(float64((wd + 6) % 7))
		}
		return Error(ErrNum)
	})
	reg("WEEKNUM", 1, 2, func(c *Ctx, a []Value) Value {
		y, m, d, _, _, e := c.serialParts(a[0])
		if e.K == Err {
			return e
		}
		t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
		jan1 := time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC)
		return Number(float64((t.YearDay()-1+int(jan1.Weekday()))/7 + 1))
	})
	reg("ISOWEEKNUM", 1, 1, func(c *Ctx, a []Value) Value {
		y, m, d, _, _, e := c.serialParts(a[0])
		if e.K == Err {
			return e
		}
		_, w := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC).ISOWeek()
		return Number(float64(w))
	})
	addMonths := func(c *Ctx, start, months Value, eom bool) Value {
		y, m, d, _, _, e := c.serialParts(start)
		if e.K == Err {
			return e
		}
		n, e := c.num(months)
		if e.K == Err {
			return e
		}
		n = math.Trunc(n)
		if math.Abs(n) > 1e5 {
			return Error(ErrNum)
		}
		total := y*12 + (m - 1) + int(n)
		ny, nm := total/12, total%12+1
		if total < 0 {
			return Error(ErrNum)
		}
		if eom {
			return Number(numfmt.ToSerial(ny, nm+1, 0, c.Src.Date1904()))
		}
		last := int(numfmt.ToSerial(ny, nm+1, 0, c.Src.Date1904()) - numfmt.ToSerial(ny, nm, 0, c.Src.Date1904()))
		return Number(numfmt.ToSerial(ny, nm, min(d, last), c.Src.Date1904()))
	}
	reg("EDATE", 2, 2, func(c *Ctx, a []Value) Value { return addMonths(c, a[0], a[1], false) })
	reg("EOMONTH", 2, 2, func(c *Ctx, a []Value) Value { return addMonths(c, a[0], a[1], true) })
	reg("DAYS", 2, 2, func(c *Ctx, a []Value) Value {
		end, e := c.num(a[0])
		if e.K == Err {
			return e
		}
		start, e := c.num(a[1])
		if e.K == Err {
			return e
		}
		return Number(math.Trunc(end) - math.Trunc(start))
	})
	reg("DATEVALUE", 1, 1, func(c *Ctx, a []Value) Value {
		s, e := c.str(a[0])
		if e.K == Err {
			return e
		}
		v, _, ok := numfmt.ParseInput(strings.TrimSpace(s), c.Src.Locale(), c.Src.Date1904())
		if !ok {
			return Error(ErrValue)
		}
		return Number(math.Floor(v))
	})
	reg("TIMEVALUE", 1, 1, func(c *Ctx, a []Value) Value {
		s, e := c.str(a[0])
		if e.K == Err {
			return e
		}
		v, _, ok := numfmt.ParseInput(strings.TrimSpace(s), c.Src.Locale(), c.Src.Date1904())
		if !ok {
			return Error(ErrValue)
		}
		return Number(v - math.Floor(v))
	})
	reg("DATEDIF", 3, 3, func(c *Ctx, a []Value) Value {
		s, e := c.num(a[0])
		if e.K == Err {
			return e
		}
		en, e := c.num(a[1])
		if e.K == Err {
			return e
		}
		unit, e := c.str(a[2])
		if e.K == Err {
			return e
		}
		if s > en {
			return Error(ErrNum)
		}
		y1, m1, d1, _, ok1 := numfmt.FromSerial(s, c.Src.Date1904())
		y2, m2, d2, _, ok2 := numfmt.FromSerial(en, c.Src.Date1904())
		if !ok1 || !ok2 {
			return Error(ErrNum)
		}
		months := (y2-y1)*12 + (m2 - m1)
		if d2 < d1 {
			months--
		}
		switch strings.ToUpper(unit) {
		case "Y":
			return Number(float64(months / 12))
		case "M":
			return Number(float64(months))
		case "D":
			return Number(math.Trunc(en) - math.Trunc(s))
		case "MD":
			days := d2 - d1
			if days < 0 {
				pm, py := m2-1, y2
				if pm == 0 {
					pm, py = 12, y2-1
				}
				days += int(numfmt.ToSerial(py, pm+1, 0, false) - numfmt.ToSerial(py, pm, 0, false))
			}
			return Number(float64(days))
		case "YM":
			return Number(float64(months % 12))
		case "YD":
			t1 := time.Date(y2, time.Month(m1), min(d1, 28), 0, 0, 0, 0, time.UTC)
			t1 = t1.AddDate(0, 0, d1-min(d1, 28))
			if t1.After(time.Date(y2, time.Month(m2), d2, 0, 0, 0, 0, time.UTC)) {
				t1 = t1.AddDate(-1, 0, 0)
			}
			return Number(math.Round(time.Date(y2, time.Month(m2), d2, 0, 0, 0, 0, time.UTC).Sub(t1).Hours() / 24))
		}
		return Error(ErrNum)
	})
	holidays := func(c *Ctx, v Value) (map[int]bool, Value) {
		h := map[int]bool{}
		if v.K == Empty && isMissing(v) {
			return h, Blank
		}
		var failure Value
		c.each(v, func(x Value) bool {
			if x.K == Err {
				failure = x
				return false
			}
			if x.K == Num {
				h[int(math.Floor(x.N))] = true
			}
			return true
		})
		return h, failure
	}
	workdays := func(c *Ctx, a []Value) Value {
		s, e := c.num(a[0])
		if e.K == Err {
			return e
		}
		en, e := c.num(a[1])
		if e.K == Err {
			return e
		}
		h, e := holidays(c, optional(a, 2, Value{K: Empty, S: "\x00missing"}))
		if e.K == Err {
			return e
		}
		sign := 1
		lo, hi := int(math.Floor(s)), int(math.Floor(en))
		if lo > hi {
			lo, hi, sign = hi, lo, -1
		}
		if hi-lo > 3_000_000 {
			return Error(ErrNum)
		}
		n := 0
		for d := lo; d <= hi; d++ {
			_, _, _, wd, ok := numfmt.FromSerial(float64(d), c.Src.Date1904())
			if !ok {
				return Error(ErrNum)
			}
			if wd != 0 && wd != 6 && !h[d] {
				n++
			}
		}
		return Number(float64(n * sign))
	}
	reg("NETWORKDAYS", 2, 3, workdays)
	reg("WORKDAY", 2, 3, func(c *Ctx, a []Value) Value {
		s, e := c.num(a[0])
		if e.K == Err {
			return e
		}
		n, e := c.num(a[1])
		if e.K == Err {
			return e
		}
		h, e := holidays(c, optional(a, 2, Value{K: Empty, S: "\x00missing"}))
		if e.K == Err {
			return e
		}
		step := 1
		if n < 0 {
			step = -1
		}
		d := int(math.Floor(s))
		left := int(math.Abs(math.Trunc(n)))
		if left > 1_000_000 {
			return Error(ErrNum)
		}
		for left > 0 {
			d += step
			_, _, _, wd, ok := numfmt.FromSerial(float64(d), c.Src.Date1904())
			if !ok {
				return Error(ErrNum)
			}
			if wd != 0 && wd != 6 && !h[d] {
				left--
			}
		}
		return Number(float64(d))
	})
}
