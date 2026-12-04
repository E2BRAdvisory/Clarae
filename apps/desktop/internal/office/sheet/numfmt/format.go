package numfmt

import (
	"math"
	"strconv"
	"strings"
	"unicode"
)

type tokKind uint8

const (
	tLit tokKind = iota
	tDigit
	tPoint
	tComma
	tPercent
	tExp
	tSlash
	tText
	tGeneral
	tYear
	tMonth
	tDay
	tHour
	tSec
	tAMPM
	tElapsed
	tSub
)

type tok struct {
	k tokKind
	s string // literal, or the run for date tokens ("mmm"), or the placeholder char
	n int
}

type cond struct {
	op  string
	val float64
}

type section struct {
	cond    *cond
	color   string
	toks    []tok
	isDate  bool
	general bool
	hasText bool
	ampm    bool
	subSec  int
	// numeric analysis
	pct      int
	thousand bool
	scale    int
	sci      bool
	fraction bool
}

// Format is a compiled format code.
type Format struct {
	code     string
	sections []*section
}

// Code is the text the format was compiled from.
func (f *Format) Code() string { return f.code }

var builtin = map[int]string{
	0: "General", 1: "0", 2: "0.00", 3: "#,##0", 4: "#,##0.00", 9: "0%", 10: "0.00%", 11: "0.00E+00", 12: "# ?/?", 13: "# ??/??",
	14: "m/d/yyyy", 15: "d-mmm-yy", 16: "d-mmm", 17: "mmm-yy", 18: "h:mm AM/PM", 19: "h:mm:ss AM/PM", 20: "h:mm", 21: "h:mm:ss",
	22: "m/d/yyyy h:mm", 37: "#,##0 ;(#,##0)", 38: "#,##0 ;[Red](#,##0)", 39: "#,##0.00;(#,##0.00)", 40: "#,##0.00;[Red](#,##0.00)",
	41: "_(* #,##0_);_(* (#,##0);_(* \"-\"_);_(@_)", 42: "_($* #,##0_);_($* (#,##0);_($* \"-\"_);_(@_)",
	43: "_(* #,##0.00_);_(* (#,##0.00);_(* \"-\"??_);_(@_)", 44: "_($* #,##0.00_);_($* (#,##0.00);_($* \"-\"??_);_(@_)",
	45: "mm:ss", 46: "[h]:mm:ss", 47: "mmss.0", 48: "##0.0E+0", 49: "@",
}

// BuiltinCode returns the format code of a built-in number format id (0..49).
func BuiltinCode(id int) (string, bool) {
	c, ok := builtin[id]
	return c, ok
}

// Compile parses a format code. It never fails: a code that cannot be understood formats as text.
func Compile(code string) *Format {
	f := &Format{code: code}
	for _, part := range splitSections(code) {
		f.sections = append(f.sections, parseSection(part))
	}
	if len(f.sections) == 0 {
		f.sections = []*section{{general: true, toks: []tok{{k: tGeneral}}}}
	}
	return f
}

func splitSections(code string) []string {
	var out []string
	var cur strings.Builder
	inQuote, inBracket := false, false
	for i := 0; i < len(code); i++ {
		c := code[i]
		switch {
		case inQuote:
			if c == '"' {
				inQuote = false
			}
		case c == '"':
			inQuote = true
		case c == '\\' && i+1 < len(code):
			cur.WriteByte(c)
			i++
			c = code[i]
		case c == '[':
			inBracket = true
		case c == ']':
			inBracket = false
		case c == ';' && !inBracket:
			out = append(out, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	out = append(out, cur.String())
	if len(out) > 4 {
		out = out[:4]
	}
	return out
}

var colorNames = map[string]string{"black": "black", "blue": "blue", "cyan": "cyan", "green": "green", "magenta": "magenta", "red": "red", "white": "white", "yellow": "yellow"}

func parseSection(s string) *section {
	sec := &section{}
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		switch {
		case c == '"':
			j := i + 1
			for j < len(rs) && rs[j] != '"' {
				j++
			}
			sec.toks = append(sec.toks, tok{k: tLit, s: string(rs[i+1 : min(j, len(rs))])})
			i = j
		case c == '\\' && i+1 < len(rs):
			i++
			sec.toks = append(sec.toks, tok{k: tLit, s: string(rs[i])})
		case c == '_' && i+1 < len(rs):
			i++
			sec.toks = append(sec.toks, tok{k: tLit, s: " "})
		case c == '*' && i+1 < len(rs):
			i++
		case c == '[':
			j := i + 1
			for j < len(rs) && rs[j] != ']' {
				j++
			}
			inner := string(rs[i+1 : min(j, len(rs))])
			i = j
			low := strings.ToLower(inner)
			switch {
			case colorNames[low] != "":
				sec.color = colorNames[low]
			case strings.HasPrefix(low, "color"):
				sec.color = low
			case strings.HasPrefix(inner, "$"):
				if k := strings.IndexByte(inner, '-'); k > 1 {
					sec.toks = append(sec.toks, tok{k: tLit, s: inner[1:k]})
				} else if k < 0 && len(inner) > 1 {
					sec.toks = append(sec.toks, tok{k: tLit, s: inner[1:]})
				}
			case inner != "" && (inner[0] == '<' || inner[0] == '>' || inner[0] == '='):
				sec.cond = parseCond(inner)
			case low != "" && strings.Trim(low, "h") == "" || strings.Trim(low, "m") == "" && low != "" || strings.Trim(low, "s") == "" && low != "":
				sec.toks = append(sec.toks, tok{k: tElapsed, s: low[:1], n: len(low)})
			}
		case c == '0' || c == '#' || c == '?':
			sec.toks = append(sec.toks, tok{k: tDigit, s: string(c)})
		case c == '.':
			sec.toks = append(sec.toks, tok{k: tPoint})
		case c == ',':
			sec.toks = append(sec.toks, tok{k: tComma})
		case c == '%':
			sec.toks = append(sec.toks, tok{k: tPercent})
			sec.pct++
		case (c == 'E' || c == 'e') && i+1 < len(rs) && (rs[i+1] == '+' || rs[i+1] == '-'):
			sec.toks = append(sec.toks, tok{k: tExp, s: string(rs[i+1])})
			sec.sci = true
			i++
		case c == '/':
			sec.toks = append(sec.toks, tok{k: tSlash})
		case c == '@':
			sec.toks = append(sec.toks, tok{k: tText})
			sec.hasText = true
		case (c == 'G' || c == 'g') && strings.EqualFold(string(rs[i:min(i+7, len(rs))]), "general"):
			sec.toks = append(sec.toks, tok{k: tGeneral})
			sec.general = true
			i += 6
		case (c == 'A' || c == 'a') && strings.EqualFold(string(rs[i:min(i+5, len(rs))]), "am/pm"):
			sec.toks = append(sec.toks, tok{k: tAMPM, s: "AM/PM"})
			sec.ampm = true
			i += 4
		case (c == 'A' || c == 'a') && strings.EqualFold(string(rs[i:min(i+3, len(rs))]), "a/p"):
			sec.toks = append(sec.toks, tok{k: tAMPM, s: "A/P"})
			sec.ampm = true
			i += 2
		case strings.ContainsRune("ymdhsYMDHS", c):
			j := i
			lc := unicode.ToLower(c)
			for j+1 < len(rs) && unicode.ToLower(rs[j+1]) == lc {
				j++
			}
			kind := map[rune]tokKind{'y': tYear, 'm': tMonth, 'd': tDay, 'h': tHour, 's': tSec}[lc]
			sec.toks = append(sec.toks, tok{k: kind, s: string(lc), n: j - i + 1})
			i = j
		default:
			sec.toks = append(sec.toks, tok{k: tLit, s: string(c)})
		}
	}
	sec.analyse()
	return sec
}

func parseCond(s string) *cond {
	op := s[:1]
	rest := s[1:]
	if len(rest) > 0 && (rest[0] == '=' || rest[0] == '>') {
		op += rest[:1]
		rest = rest[1:]
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(rest), 64)
	if err != nil {
		return nil
	}
	return &cond{op: op, val: v}
}

func (c *cond) test(v float64) bool {
	switch c.op {
	case "<":
		return v < c.val
	case "<=":
		return v <= c.val
	case ">":
		return v > c.val
	case ">=":
		return v >= c.val
	case "=":
		return v == c.val
	case "<>":
		return v != c.val
	}
	return false
}

// analyse classifies the tokens of a section.
func (s *section) analyse() {
	for _, t := range s.toks {
		if t.k == tSlash {
			s.fraction = true
		}
	}
	for _, t := range s.toks {
		switch t.k {
		case tYear, tMonth, tDay, tHour, tSec, tAMPM, tElapsed:
			s.isDate = true
		}
	}
	if s.isDate {
		s.fraction = false
		// Resolve m: minutes when next to h or s; sub-seconds after s.
		prev := -1
		for i, t := range s.toks {
			switch t.k {
			case tHour, tElapsed:
				if (t.k == tHour && t.s != "min") || (t.k == tElapsed && t.s == "h") {
					prev = i
				}
			case tMonth:
				minute := false
				if prev >= 0 && onlyLits(s.toks[prev+1:i]) {
					minute = true
				}
				for j := i + 1; j < len(s.toks); j++ {
					if s.toks[j].k == tLit || s.toks[j].k == tComma {
						continue
					}
					minute = minute || s.toks[j].k == tSec
					break
				}
				if minute {
					s.toks[i].k = tHour // reused: a minute is flagged by s=="min"
					s.toks[i].s = "min"
				}
				prev = -1
			case tSec:
				prev = -1
			}
		}
		for i := 0; i+2 < len(s.toks)+0 && i < len(s.toks); i++ {
			if s.toks[i].k == tSec && i+2 < len(s.toks) && s.toks[i+1].k == tPoint && s.toks[i+2].k == tDigit {
				n := 0
				j := i + 2
				for j < len(s.toks) && s.toks[j].k == tDigit {
					n++
					j++
				}
				s.subSec = min(n, 3)
				s.toks = append(append(s.toks[:i+1:i+1], tok{k: tSub, n: s.subSec}), s.toks[j:]...)
				break
			}
		}
		return
	}
	// A comma between two placeholders is a thousands separator; commas right after the last
	// placeholder each divide by 1000.
	first, last := -1, -1
	for i, t := range s.toks {
		if t.k == tDigit {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	for i, t := range s.toks {
		if t.k != tComma || last < 0 {
			continue
		}
		switch {
		case i > first && i < last:
			s.thousand = true
		case i > last:
			contiguous := true
			for j := last + 1; j < i; j++ {
				if s.toks[j].k != tComma {
					contiguous = false
				}
			}
			if contiguous {
				s.scale++
			}
		}
	}
}

func onlyLits(ts []tok) bool {
	for _, t := range ts {
		if t.k != tLit && t.k != tComma {
			return false
		}
	}
	return true
}

// Number formats a number. date1904 selects the date system. color is "" or a color name.
func (f *Format) Number(v float64, date1904 bool, loc *Locale) (text, color string) {
	if loc == nil {
		loc = EN
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "#NUM!", ""
	}
	sec, neg := f.pick(v)
	if sec == nil {
		return "", ""
	}
	abs := math.Abs(v)
	if sec.isDate {
		if v < 0 && !date1904 {
			return strings.Repeat("#", 10), sec.color
		}
		return formatDate(sec, v, date1904, loc), sec.color
	}
	if (sec.general || sec.hasText) && !hasDigits(sec) {
		out := General(abs, loc)
		if neg {
			out = "-" + out
		}
		return fillGeneral(sec, out), sec.color
	}
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	if sec.fraction && formatFraction(&b, sec, abs) {
		return b.String(), sec.color
	}
	formatNumber(&b, sec, abs, loc)
	return b.String(), sec.color
}

func hasDigits(s *section) bool {
	for _, t := range s.toks {
		if t.k == tDigit {
			return true
		}
	}
	return false
}

func fillGeneral(sec *section, num string) string {
	var b strings.Builder
	for _, t := range sec.toks {
		switch t.k {
		case tGeneral, tText:
			b.WriteString(num)
		case tLit:
			b.WriteString(t.s)
		}
	}
	return b.String()
}

// pick chooses the section for a number and tells whether the minus sign must be printed.
func (f *Format) pick(v float64) (*section, bool) {
	n := len(f.sections)
	// Sections that only hold text (a fourth section) are not for numbers.
	numeric := f.sections
	if n == 4 {
		numeric = f.sections[:3]
	}
	hasCond := false
	for _, s := range numeric {
		if s.cond != nil {
			hasCond = true
		}
	}
	if hasCond {
		for i, s := range numeric {
			if s.cond != nil && s.cond.test(v) {
				return s, v < 0 && !(i == 1 && (s.cond.op == "<" || s.cond.op == "<=") && s.cond.val <= 0) && !(s.cond.op == "<" && s.cond.val <= 0)
			}
		}
		// The first section without a condition takes the rest.
		for i, s := range numeric {
			if s.cond == nil {
				return s, v < 0 && i == 0
			}
		}
		return numeric[len(numeric)-1], v < 0
	}
	switch len(numeric) {
	case 1:
		return numeric[0], v < 0
	case 2:
		if v < 0 {
			return numeric[1], false
		}
		return numeric[0], false
	default:
		switch {
		case v > 0:
			return numeric[0], false
		case v < 0:
			return numeric[1], false
		}
		return numeric[2], false
	}
}

// Text formats a string.
func (f *Format) Text(s string, loc *Locale) (text, color string) {
	var sec *section
	switch {
	case len(f.sections) == 4:
		sec = f.sections[3]
	case len(f.sections) == 1 && f.sections[0].hasText:
		sec = f.sections[0]
	default:
		for _, x := range f.sections {
			if x.hasText {
				sec = x
			}
		}
	}
	if sec == nil {
		return s, ""
	}
	var b strings.Builder
	for _, t := range sec.toks {
		switch t.k {
		case tText:
			b.WriteString(s)
		case tLit:
			b.WriteString(t.s)
		}
	}
	return b.String(), sec.color
}

// IsDate tells whether the format shows a date or a time (its first section).
func (f *Format) IsDate() bool { return len(f.sections) > 0 && f.sections[0].isDate }

// IsText tells whether the format is the text format "@".
func (f *Format) IsText() bool {
	return len(f.sections) == 1 && f.sections[0].hasText && len(f.sections[0].toks) == 1
}

// IsPercent tells whether the format is a percentage.
func (f *Format) IsPercent() bool { return len(f.sections) > 0 && f.sections[0].pct > 0 }

// General formats a number the way the General format does: up to 11 characters, switching to
// scientific notation for the very large and the very small.
func General(v float64, loc *Locale) string {
	if loc == nil {
		loc = EN
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "#NUM!"
	}
	if v == 0 {
		return "0"
	}
	neg := v < 0
	a := math.Abs(v)
	var s string
	if a >= 1e11 || a < 1e-9 {
		s = strconv.FormatFloat(a, 'E', 5, 64)
		mant, exp, _ := strings.Cut(s, "E")
		if strings.Contains(mant, ".") {
			mant = strings.TrimRight(strings.TrimRight(mant, "0"), ".")
		}
		sign := exp[:1]
		digits := strings.TrimLeft(exp[1:], "0")
		for len(digits) < 2 {
			digits = "0" + digits
		}
		s = mant + "E" + sign + digits
	} else {
		digits, pos := decimalDigits(a)
		ip, fp := roundAt(digits, pos, max(0, 10-max(pos, 1)))
		if pos <= 0 {
			// 10 significant digits after the leading zeros.
			ip, fp = roundAt(digits, pos, min(-pos+10, 15))
		}
		fp = strings.TrimRight(fp, "0")
		s = ip
		if fp != "" {
			s += "." + fp
		}
	}
	if loc.Decimal != "." {
		s = strings.Replace(s, ".", loc.Decimal, 1)
	}
	if neg {
		s = "-" + s
	}
	return s
}

// decimalDigits returns the 15 significant digits of a positive number and the position of the
// decimal point relative to the first digit (the number is 0.d1d2... x 10^pos).
func decimalDigits(a float64) ([]byte, int) {
	s := strconv.FormatFloat(a, 'e', 14, 64) // d.dddddddddddddde+XX
	mant, exp, _ := strings.Cut(s, "e")
	e, _ := strconv.Atoi(exp)
	digits := []byte(mant[:1] + mant[2:])
	return digits, e + 1
}

// roundAt rounds half away from zero at fd digits after the point and returns the integer and
// fractional digit strings.
func roundAt(digits []byte, pos, fd int) (string, string) {
	var all []byte
	point := pos
	switch {
	case pos <= 0:
		all = append(bytesOf('0', -pos), digits...)
		point = 0
	default:
		all = append([]byte(nil), digits...)
		for len(all) < pos {
			all = append(all, '0')
		}
	}
	keep := point + fd
	if keep < len(all) {
		up := all[keep] >= '5'
		all = all[:keep]
		if up {
			i := len(all) - 1
			for i >= 0 {
				if all[i] == '9' {
					all[i] = '0'
					i--
					continue
				}
				all[i]++
				break
			}
			if i < 0 {
				all = append([]byte{'1'}, all...)
				point++
			}
		}
	} else {
		for len(all) < keep {
			all = append(all, '0')
		}
	}
	ip := string(all[:point])
	if ip == "" {
		ip = "0"
	}
	return ip, string(all[point:])
}

func bytesOf(c byte, n int) []byte {
	b := make([]byte, max(n, 0))
	for i := range b {
		b[i] = c
	}
	return b
}

func formatNumber(b *strings.Builder, sec *section, abs float64, loc *Locale) {
	for i := 0; i < sec.pct; i++ {
		abs *= 100
	}
	for i := 0; i < sec.scale; i++ {
		abs /= 1000
	}
	// Split the placeholders.
	pointAt := -1
	expAt := -1
	for i, t := range sec.toks {
		if t.k == tPoint && pointAt < 0 && expAt < 0 {
			pointAt = i
		}
		if t.k == tExp && expAt < 0 {
			expAt = i
		}
	}
	var intPH, fracPH []int // token indexes
	for i, t := range sec.toks {
		if t.k != tDigit || (expAt >= 0 && i > expAt) {
			continue
		}
		if pointAt >= 0 && i > pointAt {
			fracPH = append(fracPH, i)
		} else {
			intPH = append(intPH, i)
		}
	}
	var intStr, fracStr string
	expText := ""
	if sec.sci && expAt >= 0 {
		digits, pos := decimalDigits(abs)
		exp10 := pos - 1
		if abs == 0 {
			exp10 = 0
		}
		ni := max(len(intPH), 1)
		e := int(math.Floor(float64(exp10)/float64(ni))) * ni
		ip, fp := roundAt(digits, pos-e, len(fracPH))
		if abs == 0 {
			ip, fp = "0", string(bytesOf('0', len(fracPH)))
			e = 0
		}
		if len(ip) > ni {
			e += ni
			ip, fp = roundAt(digits, pos-e, len(fracPH))
		}
		intStr, fracStr = ip, fp
		nd := 0
		for _, t := range sec.toks[expAt+1:] {
			if t.k == tDigit {
				nd++
			}
		}
		ae := e
		sign := ""
		if e < 0 {
			ae = -e
			sign = "-"
		} else if sec.toks[expAt].s == "+" {
			sign = "+"
		}
		es := strconv.Itoa(ae)
		for len(es) < nd {
			es = "0" + es
		}
		expText = "E" + sign + es
	} else {
		digits, pos := decimalDigits(abs)
		if abs == 0 {
			intStr, fracStr = "0", string(bytesOf('0', len(fracPH)))
		} else {
			intStr, fracStr = roundAt(digits, pos, len(fracPH))
		}
	}
	intDigits := intStr
	if strings.Trim(intDigits, "0") == "" {
		intDigits = ""
	}
	// Digits for the integer placeholders, right to left.
	slots := make([]string, len(intPH))
	rem := intDigits
	for k := len(intPH) - 1; k >= 0; k-- {
		ph := sec.toks[intPH[k]].s
		if rem != "" {
			slots[k] = rem[len(rem)-1:]
			rem = rem[:len(rem)-1]
			continue
		}
		switch ph {
		case "0":
			slots[k] = "0"
		case "?":
			slots[k] = " "
		}
	}
	prefix := rem // digits beyond the placeholders go before the first one
	if len(intPH) == 0 {
		prefix = intDigits
	}
	// Thousands separators over the real digits.
	totalDigits := len(prefix)
	for _, s := range slots {
		if s != "" && s != " " {
			totalDigits++
		}
	}
	sep := func(remaining int) string {
		if sec.thousand && remaining > 0 && remaining%3 == 0 {
			return loc.Thousand
		}
		return ""
	}
	// Fraction digits.
	fslots := make([]string, len(fracPH))
	for k := range fracPH {
		d := byte('0')
		if k < len(fracStr) {
			d = fracStr[k]
		}
		fslots[k] = string(d)
	}
	for k := len(fracPH) - 1; k >= 0; k-- {
		ph := sec.toks[fracPH[k]].s
		if ph != "0" && fslots[k] == "0" {
			if ph == "?" {
				fslots[k] = " "
			} else {
				fslots[k] = ""
			}
			continue
		}
		break
	}
	dropPoint := pointAt >= 0 && len(fracPH) > 0
	allGone := true
	for _, s := range fslots {
		if s != "" {
			allGone = false
		}
	}
	// Emit.
	remaining := totalDigits
	ii, fi := 0, 0
	for i, t := range sec.toks {
		switch t.k {
		case tDigit:
			if expAt >= 0 && i > expAt {
				continue // the exponent digits are in expText
			}
			if pointAt >= 0 && i > pointAt {
				b.WriteString(fslots[fi])
				fi++
				continue
			}
			if ii == 0 && prefix != "" {
				for _, ch := range prefix {
					b.WriteRune(ch)
					remaining--
					b.WriteString(sep(remaining))
				}
			}
			s := slots[ii]
			ii++
			b.WriteString(s)
			if s != "" && s != " " {
				remaining--
				b.WriteString(sep(remaining))
			}
		case tPoint:
			if i == pointAt {
				if dropPoint && allGone && !hasFracZero(sec, fracPH) {
					continue
				}
				if dropPoint || len(fracPH) == 0 {
					if len(fracPH) > 0 {
						b.WriteString(loc.Decimal)
					} else {
						b.WriteString(".")
					}
				}
			} else {
				b.WriteString(".")
			}
		case tComma:
			// Separators and scaling commas print nothing.
		case tPercent:
			b.WriteByte('%')
		case tExp:
			b.WriteString(expText)
		case tLit:
			b.WriteString(t.s)
		case tText:
			b.WriteString("")
		case tGeneral:
			b.WriteString(General(abs, loc))
		case tSlash:
			b.WriteByte('/')
		}
	}
}

func hasFracZero(sec *section, ph []int) bool {
	for _, i := range ph {
		if sec.toks[i].s == "0" {
			return true
		}
	}
	return false
}

func formatFraction(b *strings.Builder, sec *section, abs float64) bool {
	slash := -1
	for i, t := range sec.toks {
		if t.k == tSlash {
			slash = i
		}
	}
	if slash < 0 {
		return false
	}
	// numerator placeholders before the slash, denominator after it
	numStart := slash
	for numStart > 0 && sec.toks[numStart-1].k == tDigit {
		numStart--
	}
	nNum := slash - numStart
	denEnd := slash + 1
	for denEnd < len(sec.toks) && sec.toks[denEnd].k == tDigit {
		denEnd++
	}
	nDen := denEnd - slash - 1
	fixed := 0
	if nDen == 0 && denEnd < len(sec.toks) && sec.toks[denEnd].k == tLit {
		if v, err := strconv.Atoi(sec.toks[denEnd].s); err == nil && v > 0 {
			fixed = v
			denEnd++
		}
	}
	if nNum == 0 || (nDen == 0 && fixed == 0) {
		return false
	}
	mixed := numStart > 0
	ip := math.Floor(abs)
	frac := abs - ip
	if !mixed {
		frac = abs
		ip = 0
	}
	maxDen := 1
	for i := 0; i < nDen; i++ {
		maxDen *= 10
	}
	maxDen--
	bestP, bestQ := 0, 1
	if fixed > 0 {
		bestQ = fixed
		bestP = int(math.Round(frac * float64(fixed)))
	} else {
		bestErr := math.Inf(1)
		for q := 1; q <= maxDen; q++ {
			p := int(math.Round(frac * float64(q)))
			if e := math.Abs(frac - float64(p)/float64(q)); e < bestErr-1e-12 {
				bestErr, bestP, bestQ = e, p, q
			}
		}
	}
	if mixed && bestP == bestQ {
		ip++
		bestP = 0
	}
	for i := 0; i < numStart; i++ {
		t := sec.toks[i]
		switch t.k {
		case tDigit:
			if i == 0 {
				if ip == 0 && t.s != "0" && bestP != 0 {
					continue
				}
				b.WriteString(strconv.FormatFloat(ip, 'f', 0, 64))
			}
		case tLit:
			if ip == 0 && bestP != 0 {
				// the separator before a fraction without an integer part is dropped
				if t.s == " " {
					continue
				}
			}
			b.WriteString(t.s)
		}
	}
	if bestP == 0 && mixed {
		pad := nNum + 1 + max(nDen, len(strconv.Itoa(fixed)))
		b.WriteString(strings.Repeat(" ", pad))
		return true
	}
	num := strconv.Itoa(bestP)
	den := strconv.Itoa(bestQ)
	for len(num) < nNum {
		num = " " + num
	}
	for len(den) < nDen {
		den += " "
	}
	b.WriteString(num + "/" + den)
	for i := denEnd; i < len(sec.toks); i++ {
		if sec.toks[i].k == tLit {
			b.WriteString(sec.toks[i].s)
		}
	}
	return true
}

func formatDate(sec *section, v float64, date1904 bool, loc *Locale) string {
	sd := sec.subSec
	unit := int64(1)
	for i := 0; i < sd; i++ {
		unit *= 10
	}
	day := math.Floor(v)
	ticks := int64(math.Round((v - day) * 86400 * float64(unit)))
	perDay := 86400 * unit
	if ticks >= perDay {
		ticks -= perDay
		day++
	}
	y, m, d, wd, ok := FromSerial(day, date1904)
	if !ok {
		return strings.Repeat("#", 10)
	}
	hour := int(ticks / (3600 * unit))
	minute := int(ticks / (60 * unit) % 60)
	second := int(ticks / unit % 60)
	sub := int(ticks % unit)
	totalSecs := int64(math.Round(v * 86400))
	var b strings.Builder
	pad := func(n, w int) string {
		s := strconv.Itoa(n)
		for len(s) < w {
			s = "0" + s
		}
		return s
	}
	for _, t := range sec.toks {
		switch t.k {
		case tLit:
			b.WriteString(t.s)
		case tYear:
			if t.n <= 2 {
				b.WriteString(pad(y%100, 2))
			} else {
				b.WriteString(pad(y, 4))
			}
		case tMonth:
			mi := max(m-1, 0)
			switch t.n {
			case 1:
				b.WriteString(strconv.Itoa(m))
			case 2:
				b.WriteString(pad(m, 2))
			case 3:
				b.WriteString(loc.MonthsShort[mi%12])
			case 4:
				b.WriteString(loc.Months[mi%12])
			default:
				b.WriteString(string([]rune(loc.Months[mi%12])[:1]))
			}
		case tDay:
			switch t.n {
			case 1:
				b.WriteString(strconv.Itoa(d))
			case 2:
				b.WriteString(pad(d, 2))
			case 3:
				b.WriteString(loc.DaysShort[wd%7])
			default:
				b.WriteString(loc.Days[wd%7])
			}
		case tHour:
			if t.s == "min" {
				b.WriteString(pad(minute, min(t.n, 2)))
				continue
			}
			h := hour
			if sec.ampm {
				h %= 12
				if h == 0 {
					h = 12
				}
			}
			b.WriteString(pad(h, min(t.n, 2)))
		case tSec:
			b.WriteString(pad(second, min(t.n, 2)))
		case tSub:
			s := pad(sub, sd)
			b.WriteString(loc.Decimal + s)
		case tAMPM:
			pm := hour >= 12
			switch {
			case t.s == "AM/PM" && pm:
				b.WriteString(loc.PM)
			case t.s == "AM/PM":
				b.WriteString(loc.AM)
			case pm:
				b.WriteString("P")
			default:
				b.WriteString("A")
			}
		case tElapsed:
			var n int64
			switch t.s {
			case "h":
				n = totalSecs / 3600
			case "m":
				n = totalSecs / 60
			default:
				n = totalSecs
			}
			b.WriteString(pad(int(n), t.n))
		case tPoint:
			b.WriteString(".")
		case tComma:
			b.WriteString(",")
		case tSlash:
			b.WriteString("/")
		case tPercent:
			b.WriteString("%")
		}
	}
	return b.String()
}
