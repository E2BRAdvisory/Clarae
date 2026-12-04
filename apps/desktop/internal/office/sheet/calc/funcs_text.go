package calc

import (
	"math"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"clarae/apps/desktop/internal/office/sheet/numfmt"
)

var fmtCache sync.Map // code -> *numfmt.Format
var fmtCacheN int
var fmtCacheMu sync.Mutex

func compileFormat(code string) *numfmt.Format {
	if f, ok := fmtCache.Load(code); ok {
		return f.(*numfmt.Format)
	}
	f := numfmt.Compile(code)
	fmtCacheMu.Lock()
	if fmtCacheN < 512 {
		fmtCacheN++
		fmtCache.Store(code, f)
	}
	fmtCacheMu.Unlock()
	return f
}

// maxTextLen caps the text a function may build (Excel's 32,767 characters per cell).
const maxTextLen = 32767

func tooLong(s string) bool { return len(s) > 4*maxTextLen }

func registerText() {
	reg("CONCATENATE", 1, -1, func(c *Ctx, a []Value) Value {
		var b strings.Builder
		for _, x := range a {
			s, e := c.str(x)
			if e.K == Err {
				return e
			}
			b.WriteString(s)
		}
		return Text(b.String())
	})
	reg("CONCAT", 1, -1, func(c *Ctx, a []Value) Value {
		var b strings.Builder
		var failure Value
		for _, x := range a {
			c.each(x, func(v Value) bool {
				if v.K == Err {
					failure = v
					return false
				}
				b.WriteString(v.Display(c.Src.Locale()))
				return b.Len() < 4*maxTextLen
			})
			if failure.K == Err {
				return failure
			}
		}
		return Text(b.String())
	})
	reg("TEXTJOIN", 3, -1, func(c *Ctx, a []Value) Value {
		delim, e := c.str(a[0])
		if e.K == Err {
			return e
		}
		skip, e := c.boolean(a[1])
		if e.K == Err {
			return e
		}
		var parts []string
		var failure Value
		for _, x := range a[2:] {
			c.each(x, func(v Value) bool {
				if v.K == Err {
					failure = v
					return false
				}
				s := v.Display(c.Src.Locale())
				if skip && s == "" {
					return true
				}
				parts = append(parts, s)
				return true
			})
			if failure.K == Err {
				return failure
			}
		}
		return Text(strings.Join(parts, delim))
	})
	slice := func(name string, f func(r []rune, n int) string) {
		reg(name, 1, 2, func(c *Ctx, a []Value) Value {
			s, e := c.str(a[0])
			if e.K == Err {
				return e
			}
			n := 1.0
			if len(a) > 1 && !isMissing(a[1]) {
				if n, e = c.num(a[1]); e.K == Err {
					return e
				}
			}
			if n < 0 {
				return Error(ErrValue)
			}
			return Text(f([]rune(s), int(math.Min(n, 1<<30))))
		})
	}
	slice("LEFT", func(r []rune, n int) string { return string(r[:min(n, len(r))]) })
	slice("RIGHT", func(r []rune, n int) string { return string(r[max(len(r)-n, 0):]) })
	reg("MID", 3, 3, func(c *Ctx, a []Value) Value {
		s, e := c.str(a[0])
		if e.K == Err {
			return e
		}
		start, e := c.num(a[1])
		if e.K == Err {
			return e
		}
		n, e := c.num(a[2])
		if e.K == Err {
			return e
		}
		if start < 1 || n < 0 {
			return Error(ErrValue)
		}
		r := []rune(s)
		i := int(math.Min(start, 1<<30)) - 1
		if i >= len(r) {
			return Text("")
		}
		return Text(string(r[i:min(i+int(math.Min(n, 1<<30)), len(r))]))
	})
	reg("LEN", 1, 1, func(c *Ctx, a []Value) Value {
		return c.mapStr(a[0], func(s string) Value { return Number(float64(utf8.RuneCountInString(s))) })
	})
	reg("UPPER", 1, 1, func(c *Ctx, a []Value) Value {
		return c.mapStr(a[0], func(s string) Value { return Text(strings.ToUpper(s)) })
	})
	reg("LOWER", 1, 1, func(c *Ctx, a []Value) Value {
		return c.mapStr(a[0], func(s string) Value { return Text(strings.ToLower(s)) })
	})
	reg("PROPER", 1, 1, func(c *Ctx, a []Value) Value {
		return c.mapStr(a[0], func(s string) Value {
			var b strings.Builder
			up := true
			for _, r := range s {
				if unicode.IsLetter(r) {
					if up {
						b.WriteRune(unicode.ToUpper(r))
					} else {
						b.WriteRune(unicode.ToLower(r))
					}
					up = false
				} else {
					b.WriteRune(r)
					up = true
				}
			}
			return Text(b.String())
		})
	})
	reg("TRIM", 1, 1, func(c *Ctx, a []Value) Value {
		return c.mapStr(a[0], func(s string) Value {
			return Text(strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r == ' ' }), " "))
		})
	})
	reg("CLEAN", 1, 1, func(c *Ctx, a []Value) Value {
		return c.mapStr(a[0], func(s string) Value {
			return Text(strings.Map(func(r rune) rune {
				if r < 32 {
					return -1
				}
				return r
			}, s))
		})
	})
	reg("EXACT", 2, 2, func(c *Ctx, a []Value) Value {
		x, e := c.str(a[0])
		if e.K == Err {
			return e
		}
		y, e := c.str(a[1])
		if e.K == Err {
			return e
		}
		return Boolean(x == y)
	})
	reg("REPT", 2, 2, func(c *Ctx, a []Value) Value {
		s, e := c.str(a[0])
		if e.K == Err {
			return e
		}
		n, e := c.num(a[1])
		if e.K == Err {
			return e
		}
		if n < 0 || float64(len(s))*n > float64(4*maxTextLen) {
			return Error(ErrValue)
		}
		return Text(strings.Repeat(s, int(n)))
	})
	reg("CHAR", 1, 1, func(c *Ctx, a []Value) Value {
		n, e := c.num(a[0])
		if e.K == Err {
			return e
		}
		if n < 1 || n > 255 {
			return Error(ErrValue)
		}
		return Text(string(rune(int(n)))) //nolint:gosec // bounded by the grid or XLSX limits
	})
	reg("CODE", 1, 1, func(c *Ctx, a []Value) Value {
		s, e := c.str(a[0])
		if e.K == Err {
			return e
		}
		if s == "" {
			return Error(ErrValue)
		}
		r, _ := utf8.DecodeRuneInString(s)
		return Number(float64(r))
	})
	find := func(name string, fold bool) {
		reg(name, 2, 3, func(c *Ctx, a []Value) Value {
			needle, e := c.str(a[0])
			if e.K == Err {
				return e
			}
			hay, e := c.str(a[1])
			if e.K == Err {
				return e
			}
			start := 1.0
			if len(a) > 2 && !isMissing(a[2]) {
				if start, e = c.num(a[2]); e.K == Err {
					return e
				}
			}
			hr := []rune(hay)
			if start < 1 || int(start) > len(hr)+1 {
				return Error(ErrValue)
			}
			from := int(start) - 1
			if fold {
				nr := []rune(foldStr(needle))
				hl := []rune(foldStr(hay))
				for i := from; i+0 <= len(hl); i++ {
					if searchAt(nr, hl, i) {
						return Number(float64(i + 1))
					}
				}
				return Error(ErrValue)
			}
			nr := []rune(needle)
			for i := from; i+len(nr) <= len(hr); i++ {
				if string(hr[i:i+len(nr)]) == needle {
					return Number(float64(i + 1))
				}
			}
			return Error(ErrValue)
		})
	}
	find("FIND", false)
	find("SEARCH", true)
	reg("SUBSTITUTE", 3, 4, func(c *Ctx, a []Value) Value {
		s, e := c.str(a[0])
		if e.K == Err {
			return e
		}
		old, e := c.str(a[1])
		if e.K == Err {
			return e
		}
		nw, e := c.str(a[2])
		if e.K == Err {
			return e
		}
		if old == "" {
			return Text(s)
		}
		if len(a) < 4 || isMissing(a[3]) {
			out := strings.ReplaceAll(s, old, nw)
			if tooLong(out) {
				return Error(ErrValue)
			}
			return Text(out)
		}
		n, e := c.num(a[3])
		if e.K == Err {
			return e
		}
		if n < 1 {
			return Error(ErrValue)
		}
		idx := -1
		rest := s
		off := 0
		for k := 0; k < int(n); k++ {
			i := strings.Index(rest, old)
			if i < 0 {
				return Text(s)
			}
			idx = off + i
			off += i + len(old)
			rest = s[off:]
		}
		return Text(s[:idx] + nw + s[idx+len(old):])
	})
	reg("REPLACE", 4, 4, func(c *Ctx, a []Value) Value {
		s, e := c.str(a[0])
		if e.K == Err {
			return e
		}
		start, e := c.num(a[1])
		if e.K == Err {
			return e
		}
		n, e := c.num(a[2])
		if e.K == Err {
			return e
		}
		nw, e := c.str(a[3])
		if e.K == Err {
			return e
		}
		if start < 1 || n < 0 {
			return Error(ErrValue)
		}
		r := []rune(s)
		i := min(int(math.Min(start, 1<<30))-1, len(r))
		j := min(i+int(math.Min(n, 1<<30)), len(r))
		return Text(string(r[:i]) + nw + string(r[j:]))
	})
	reg("TEXT", 2, 2, func(c *Ctx, a []Value) Value {
		return c.zip2(a[0], a[1], func(x, y Value) Value {
			code, e := c.str(y)
			if e.K == Err {
				return e
			}
			if x.K == Err {
				return x
			}
			f := compileFormat(code)
			loc := c.Src.Locale()
			switch x.K {
			case Str:
				s, _ := f.Text(x.S, loc)
				return Text(s)
			case Bool:
				return Text(x.Display(loc))
			}
			n, _ := ToNumber(x)
			s, _ := f.Number(n, c.Src.Date1904(), loc)
			return Text(s)
		})
	})
	reg("VALUE", 1, 1, func(c *Ctx, a []Value) Value {
		return c.mapStrV(a[0], func(v Value) Value {
			if v.K == Num {
				return v
			}
			if v.K == Str {
				if n, _, ok := numfmt.ParseInput(v.S, c.Src.Locale(), c.Src.Date1904()); ok {
					return Number(n)
				}
				if n, ok := ParseNumber(v.S); ok {
					return Number(n)
				}
				return Error(ErrValue)
			}
			n, e := ToNumber(v)
			if e.K == Err {
				return e
			}
			return Number(n)
		})
	})
	reg("NUMBERVALUE", 1, 3, func(c *Ctx, a []Value) Value {
		s, e := c.str(a[0])
		if e.K == Err {
			return e
		}
		dec, grp := ".", ","
		if len(a) > 1 && !isMissing(a[1]) {
			if dec, e = c.str(a[1]); e.K == Err {
				return e
			}
		}
		if len(a) > 2 && !isMissing(a[2]) {
			if grp, e = c.str(a[2]); e.K == Err {
				return e
			}
		}
		s = strings.ReplaceAll(strings.ReplaceAll(s, " ", ""), grp, "")
		s = strings.Replace(s, dec, ".", 1)
		n, ok := ParseNumber(s)
		if !ok {
			if strings.TrimSpace(s) == "" {
				return Number(0)
			}
			return Error(ErrValue)
		}
		return Number(n)
	})
}

// searchAt reports whether the folded needle (with ? and * wildcards) matches haystack at i.
func searchAt(needle, hay []rune, i int) bool {
	if !strings.ContainsAny(string(needle), "?*~") {
		if i+len(needle) > len(hay) {
			return false
		}
		return string(hay[i:i+len(needle)]) == string(needle)
	}
	// With wildcards, try every length of the match.
	for j := i; j <= len(hay); j++ {
		if wildcard(string(needle), string(hay[i:j])) {
			return true
		}
	}
	return false
}

// mapStr applies f to the text of a value, elementwise over arrays.
func (c *Ctx) mapStr(v Value, f func(string) Value) Value {
	return c.mapStrV(v, func(x Value) Value {
		if x.K == Err {
			return x
		}
		return f(x.Display(c.Src.Locale()))
	})
}

func (c *Ctx) mapStrV(v Value, f func(Value) Value) Value {
	if c.isMulti(v) {
		a := c.toArray(v)
		out := &Array{Rows: a.Rows, Cols: a.Cols, V: make([]Value, len(a.V))}
		for i, e := range a.V {
			out.V[i] = f(e)
		}
		return ArrayValue(out)
	}
	return f(c.scalar(v))
}
