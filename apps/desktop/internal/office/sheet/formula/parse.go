package formula

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limits on the formulas the parser accepts: Excel's own 8,192 characters, doubled for the formulas
// of other producers, and a nesting depth that a hostile file cannot use to exhaust the stack.
const (
	MaxFormulaLen = 16384
	maxDepth      = 128
)

// SyntaxError is the error of Parse.
type SyntaxError struct {
	Pos int // byte offset in the text
	Msg string
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("invalid-document: formula syntax error at %d: %s", e.Pos, e.Msg)
}

// futureFuncs are the functions that a file spells with a prefix (_xlfn., _xlws.). The parser drops
// the prefix; the printer in file mode puts it back.
var futureFuncs = map[string]string{
	"IFS": "_xlfn.", "SWITCH": "_xlfn.", "CONCAT": "_xlfn.", "TEXTJOIN": "_xlfn.", "MAXIFS": "_xlfn.", "MINIFS": "_xlfn.",
	"XLOOKUP": "_xlfn.", "XMATCH": "_xlfn.", "UNIQUE": "_xlfn.", "SEQUENCE": "_xlfn.", "XOR": "_xlfn.", "IFNA": "_xlfn.",
	"FILTER": "_xlfn._xlws.", "SORT": "_xlfn._xlws.", "DAYS": "_xlfn.", "STDEV.S": "_xlfn.", "STDEV.P": "_xlfn.",
	"VAR.S": "_xlfn.", "VAR.P": "_xlfn.", "RANDARRAY": "_xlfn.", "SORTBY": "_xlfn._xlws.", "ISOWEEKNUM": "_xlfn.",
	"CEILING.MATH": "_xlfn.", "FLOOR.MATH": "_xlfn.", "NUMBERVALUE": "_xlfn.", "TEXTBEFORE": "_xlfn.", "TEXTAFTER": "_xlfn.",
	"MODE.SNGL": "_xlfn.", "PERCENTILE.INC": "_xlfn.", "PERCENTILE.EXC": "_xlfn.", "QUARTILE.INC": "_xlfn.",
	"RANK.EQ": "_xlfn.", "RANK.AVG": "_xlfn.", "STDEVA": "", "COUNTIFS": "", "SUMIFS": "", "AVERAGEIFS": "", "IFERROR": "",
	"CONCATENATE": "", "LET": "_xlfn.", "LAMBDA": "_xlfn.", "WEBSERVICE": "_xlfn.", "FILTERXML": "_xlfn.",
	"ARRAYTOTEXT": "_xlfn.", "TAKE": "_xlfn.", "DROP": "_xlfn.", "VSTACK": "_xlfn.", "HSTACK": "_xlfn.", "TOCOL": "_xlfn.",
	"TOROW": "_xlfn.", "CHOOSECOLS": "_xlfn.", "CHOOSEROWS": "_xlfn.", "EXPAND": "_xlfn.", "WRAPROWS": "_xlfn.", "WRAPCOLS": "_xlfn.",
	"TEXTSPLIT": "_xlfn.", "MAP": "_xlfn.", "REDUCE": "_xlfn.", "SCAN": "_xlfn.", "BYROW": "_xlfn.", "BYCOL": "_xlfn.",
	"MAKEARRAY": "_xlfn.", "ISOMITTED": "_xlfn.", "QUARTILE.EXC": "_xlfn.", "FORECAST.LINEAR": "_xlfn.",
}

// ParamPrefix is how a file spells the parameters and variables of LET and LAMBDA.
const ParamPrefix = "_xlpm."

// FuturePrefix is the prefix a file puts before the function ("" if it has none).
func FuturePrefix(name string) string { return futureFuncs[name] }

type parser struct {
	s     string
	i     int
	depth int
}

type parseFail struct{ err *SyntaxError }

func (p *parser) fail(msg string) {
	panic(parseFail{&SyntaxError{Pos: p.i, Msg: msg}})
}

// Parse parses a formula. A leading "=" is accepted and ignored. It never panics: malformed text
// gives a *SyntaxError.
func Parse(src string) (n Node, err error) {
	if len(src) > MaxFormulaLen {
		return nil, &SyntaxError{Msg: "formula too long"}
	}
	src = strings.TrimSpace(src)
	src = strings.TrimPrefix(src, "=")
	defer func() {
		if r := recover(); r != nil {
			pf, ok := r.(parseFail)
			if !ok {
				err = &SyntaxError{Pos: 0, Msg: fmt.Sprint("internal error: ", r)}
				n = nil
				return
			}
			n, err = nil, pf.err
		}
	}()
	if strings.TrimSpace(src) == "" {
		return nil, &SyntaxError{Msg: "empty formula"}
	}
	p := &parser{s: src}
	n = p.compare()
	p.skip()
	if p.i < len(p.s) {
		p.fail("unexpected " + strconv.Quote(string(p.s[p.i])))
	}
	return n, nil
}

func (p *parser) skip() bool {
	start := p.i
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\t' || p.s[p.i] == '\n' || p.s[p.i] == '\r') {
		p.i++
	}
	return p.i > start
}

func (p *parser) peek() byte {
	if p.i < len(p.s) {
		return p.s[p.i]
	}
	return 0
}

func (p *parser) has(op string) bool { return strings.HasPrefix(p.s[p.i:], op) }

func (p *parser) enter() {
	p.depth++
	if p.depth > maxDepth {
		p.fail("formula nested too deeply")
	}
}

func (p *parser) leave() { p.depth-- }

func (p *parser) compare() Node {
	p.enter()
	defer p.leave()
	l := p.concat()
	for {
		p.skip()
		var op string
		switch {
		case p.has("<>"), p.has("<="), p.has(">="):
			op = p.s[p.i : p.i+2]
		case p.has("="), p.has("<"), p.has(">"):
			op = p.s[p.i : p.i+1]
		default:
			return l
		}
		p.i += len(op)
		r := p.concat()
		l = &Binary{Op: op, L: l, R: r}
	}
}

func (p *parser) concat() Node {
	l := p.add()
	for {
		p.skip()
		if p.peek() != '&' {
			return l
		}
		p.i++
		l = &Binary{Op: "&", L: l, R: p.add()}
	}
}

func (p *parser) add() Node {
	l := p.mul()
	for {
		p.skip()
		c := p.peek()
		if c != '+' && c != '-' {
			return l
		}
		p.i++
		l = &Binary{Op: string(c), L: l, R: p.mul()}
	}
}

func (p *parser) mul() Node {
	l := p.pow()
	for {
		p.skip()
		c := p.peek()
		if c != '*' && c != '/' {
			return l
		}
		p.i++
		l = &Binary{Op: string(c), L: l, R: p.pow()}
	}
}

func (p *parser) pow() Node {
	l := p.percent()
	for {
		p.skip()
		if p.peek() != '^' {
			return l
		}
		p.i++
		l = &Binary{Op: "^", L: l, R: p.percent()}
	}
}

func (p *parser) percent() Node {
	x := p.unary()
	for {
		p.skip()
		if p.peek() != '%' {
			return x
		}
		p.i++
		x = &Percent{X: x}
	}
}

func (p *parser) unary() Node {
	p.skip()
	if c := p.peek(); c == '-' || c == '+' {
		p.i++
		p.enter()
		defer p.leave()
		return &Unary{Op: c, X: p.unary()}
	}
	return p.rangeOps()
}

func isRefLike(n Node) bool {
	switch t := n.(type) {
	case *Ref, *Name, *Paren:
		return true
	case *Call:
		return true
	case *Binary:
		return t.Op == ":" || t.Op == " " || t.Op == ","
	}
	return false
}

func (p *parser) rangeOps() Node {
	l := p.primary()
	for {
		save := p.i
		space := p.skip()
		c := p.peek()
		switch {
		case c == ':':
			p.i++
			p.skip()
			r := p.primary()
			switch t := r.(type) {
			case *Ref:
				if t.HasSheet {
					p.fail("a range operator cannot join a sheet-qualified reference")
				}
			case *Name:
				if t.HasSheet {
					p.fail("a range operator cannot join a sheet-qualified name")
				}
			}
			l = foldRange(&Binary{Op: ":", L: l, R: r})
			continue
		case space && isRefLike(l) && (c == '(' || c == '$' || c == '\'' || isNameStart(p.runeAt()) || (c >= '0' && c <= '9')):
			// Intersection: two references separated by a space.
			l = &Binary{Op: " ", L: l, R: p.primary()}
			continue
		}
		p.i = save
		return l
	}
}

func (p *parser) runeAt() rune {
	r, _ := utf8.DecodeRuneInString(p.s[p.i:])
	return r
}

func isNameStart(r rune) bool {
	return r == '_' || r == '\\' || unicode.IsLetter(r)
}

func isNameChar(r rune) bool {
	return r == '_' || r == '.' || r == '\\' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func (p *parser) scanName() string {
	start := p.i
	for p.i < len(p.s) {
		r, w := utf8.DecodeRuneInString(p.s[p.i:])
		if !isNameChar(r) {
			break
		}
		p.i += w
	}
	return p.s[start:p.i]
}

var errorNames = []string{"#NULL!", "#DIV/0!", "#VALUE!", "#REF!", "#NAME?", "#NUM!", "#N/A", "#SPILL!", "#CALC!",
	"#GETTING_DATA", "#FIELD!", "#CONNECT!", "#BLOCKED!", "#UNKNOWN!", "#EXTERNAL!", "#CYCLE!"}

func (p *parser) primary() Node {
	p.skip()
	if p.i >= len(p.s) {
		p.fail("unexpected end of formula")
	}
	c := p.s[p.i]
	switch {
	case c == '(':
		p.i++
		p.enter()
		defer p.leave()
		x := p.compare()
		for {
			p.skip()
			if p.peek() != ',' {
				break
			}
			p.i++
			x = &Binary{Op: ",", L: x, R: p.compare()}
		}
		p.skip()
		if p.peek() != ')' {
			p.fail("missing )")
		}
		p.i++
		return &Paren{X: x}
	case c == '"':
		return &String{V: p.str()}
	case c == '{':
		return p.array()
	case c == '#':
		for _, e := range errorNames {
			if len(p.s)-p.i >= len(e) && strings.EqualFold(p.s[p.i:p.i+len(e)], e) {
				p.i += len(e)
				return &ErrorLit{Code: e}
			}
		}
		p.fail("unknown error literal")
	case c == '\'':
		name := p.quoted()
		if i := strings.IndexByte(name, ':'); i > 0 && i < len(name)-1 {
			return p.afterSheet(name[:i], name[i+1:], "") // a quoted 3-D reference: 'Sheet1:Sheet3'!A1
		}
		return p.afterSheet(name, "", "")
	case c == '[':
		return p.bracket()
	case c >= '0' && c <= '9' || c == '.':
		return p.number()
	case c == '$':
		if r := p.refPart(""); r != nil {
			return r
		}
		p.fail("bad reference")
	}
	if !isNameStart(p.runeAt()) {
		p.fail("unexpected " + strconv.Quote(string(p.runeAt())))
	}
	start := p.i
	name := p.scanName()
	switch p.peek() {
	case '(':
		n := p.call(name)
		for p.peek() == '(' { // LAMBDA(x,x+1)(3)
			n = p.invoke(n)
		}
		return n
	case '!':
		p.i++
		return p.afterSheet(name, "", "")
	case ':':
		// A 3-D reference: Sheet1:Sheet3!A1.
		save := p.i
		p.i++
		if isNameStart(p.runeAt()) {
			n2 := p.scanName()
			if p.peek() == '!' {
				p.i++
				return p.afterSheet(name, n2, "")
			}
		}
		p.i = save
	}
	p.i = start
	if r := p.refPart(""); r != nil {
		return r
	}
	p.i = start + len(name)
	switch strings.ToUpper(name) {
	case "TRUE":
		return &Bool{V: true}
	case "FALSE":
		return &Bool{V: false}
	}
	if p.peek() == '[' {
		return p.structRef(name)
	}
	return &Name{Name: name}
}

func (p *parser) str() string {
	p.i++ // the opening quote
	var b strings.Builder
	for {
		if p.i >= len(p.s) {
			p.fail("unterminated string")
		}
		c := p.s[p.i]
		if c == '"' {
			if p.i+1 < len(p.s) && p.s[p.i+1] == '"' {
				b.WriteByte('"')
				p.i += 2
				continue
			}
			p.i++
			return b.String()
		}
		b.WriteByte(c)
		p.i++
	}
}

func (p *parser) quoted() string {
	p.i++
	var b strings.Builder
	for {
		if p.i >= len(p.s) {
			p.fail("unterminated sheet name")
		}
		c := p.s[p.i]
		if c == '\'' {
			if p.i+1 < len(p.s) && p.s[p.i+1] == '\'' {
				b.WriteByte('\'')
				p.i += 2
				continue
			}
			p.i++
			break
		}
		b.WriteByte(c)
		p.i++
	}
	return b.String()
}

func (p *parser) number() Node {
	start := p.i
	// A whole-row reference starts with digits: 1:3.
	if r := p.rowRange(""); r != nil {
		return r
	}
	p.i = start
	for p.i < len(p.s) && p.s[p.i] >= '0' && p.s[p.i] <= '9' {
		p.i++
	}
	if p.peek() == '.' {
		p.i++
		for p.i < len(p.s) && p.s[p.i] >= '0' && p.s[p.i] <= '9' {
			p.i++
		}
	}
	if c := p.peek(); c == 'e' || c == 'E' {
		j := p.i + 1
		if j < len(p.s) && (p.s[j] == '+' || p.s[j] == '-') {
			j++
		}
		if j < len(p.s) && p.s[j] >= '0' && p.s[j] <= '9' {
			for j < len(p.s) && p.s[j] >= '0' && p.s[j] <= '9' {
				j++
			}
			p.i = j
		}
	}
	v, err := strconv.ParseFloat(p.s[start:p.i], 64)
	if err != nil {
		p.i = start
		if errors.Is(err, strconv.ErrRange) {
			p.fail("number out of range")
		}
		p.fail("bad number")
	}
	return &Number{V: v}
}

func (p *parser) bracket() Node {
	// [1]Sheet1!A1 is an external reference; [@Col] or [Col] a structured one.
	j := p.i + 1
	for j < len(p.s) && p.s[j] >= '0' && p.s[j] <= '9' {
		j++
	}
	if j > p.i+1 && j < len(p.s) && p.s[j] == ']' {
		book := p.s[p.i+1 : j]
		p.i = j + 1
		var sheet string
		if p.peek() == '\'' {
			sheet = p.quoted()
		} else {
			sheet = p.scanName()
		}
		if p.peek() == '!' {
			p.i++
			return p.afterSheet(sheet, "", book)
		}
		p.fail("bad external reference")
	}
	return p.structRef("")
}

func (p *parser) structRef(prefix string) Node {
	start := p.i
	depth := 0
	for p.i < len(p.s) {
		switch p.s[p.i] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				p.i++
				return &Struct{Text: prefix + p.s[start:p.i]}
			}
		}
		p.i++
	}
	p.fail("unterminated structured reference")
	return nil
}

// afterSheet parses what follows "Sheet!".
func (p *parser) afterSheet(sheet, sheet2, book string) Node {
	if p.peek() == '!' {
		p.i++
	} else if book == "" && sheet2 == "" && p.s[p.i-1] != '!' {
		p.fail("missing ! after the sheet name")
	}
	start := p.i
	if r := p.refPart(sheet); r != nil {
		r.Sheet2, r.Book = sheet2, book
		return r
	}
	p.i = start
	if p.peek() == '#' {
		for _, e := range errorNames {
			if len(p.s)-p.i >= len(e) && strings.EqualFold(p.s[p.i:p.i+len(e)], e) {
				p.i += len(e)
				return &ErrorLit{Code: e}
			}
		}
	}
	if sheet2 != "" || book != "" {
		p.fail("bad reference after the sheet range or workbook")
	}
	if isNameStart(p.runeAt()) {
		name := p.scanName()
		if p.peek() == '(' {
			p.fail("a function cannot follow a sheet name")
		}
		return &Name{Sheet: sheet, HasSheet: true, Name: name}
	}
	p.fail("bad reference after the sheet name")
	return nil
}

func (p *parser) call(name string) Node {
	p.i++ // (
	p.enter()
	defer p.leave()
	up := strings.ToUpper(name)
	spelling := ""
	if strings.HasPrefix(up, "_XLPM.") {
		up = up[len(ParamPrefix):] // a lambda held in a LET variable or parameter, called by name
	}
	for _, pre := range []string{"_XLFN._XLWS.", "_XLFN.", "_XLWS."} {
		if strings.HasPrefix(up, pre) {
			if _, ok := futureFuncs[up[len(pre):]]; ok {
				up = up[len(pre):]
			} else {
				// A prefixed function this package does not know is kept exactly as written.
				spelling = name
			}
			break
		}
	}
	c := &Call{Name: up, Spelling: spelling}
	p.skip()
	if p.peek() == ')' {
		p.i++
		return c
	}
	for {
		p.skip()
		switch p.peek() {
		case ',', ';':
			c.Args = append(c.Args, &Missing{})
		case ')':
			c.Args = append(c.Args, &Missing{})
		default:
			c.Args = append(c.Args, p.compare())
			p.skip()
		}
		switch p.peek() {
		case ',', ';':
			p.i++
			continue
		case ')':
			p.i++
			return c
		}
		p.fail("expected , or ) in the arguments of " + up)
	}
}

// invoke parses the arguments of a call applied to the result of an expression.
func (p *parser) invoke(fn Node) Node {
	c := p.call("")
	call := c.(*Call)
	return &Invoke{Fn: fn, Args: call.Args}
}

func (p *parser) array() Node {
	p.i++ // {
	p.enter()
	defer p.leave()
	a := &Array{}
	var row []Node
	for {
		p.skip()
		row = append(row, p.compare())
		p.skip()
		switch p.peek() {
		case ',':
			p.i++
		case ';':
			p.i++
			a.Rows = append(a.Rows, row)
			row = nil
		case '}':
			p.i++
			a.Rows = append(a.Rows, row)
			w := len(a.Rows[0])
			for _, r := range a.Rows {
				if len(r) != w {
					p.fail("the rows of an array constant must have the same length")
				}
			}
			return a
		default:
			p.fail("bad array constant")
		}
	}
}

// refPart parses a cell, a rectangle, whole columns or whole rows at the cursor and returns nil
// (leaving the cursor undefined) if the text is not one.
func (p *parser) refPart(sheet string) *Ref {
	start := p.i
	r := p.cell()
	if r != nil {
		// A cell, possibly the first corner of a rectangle.
		save := p.i
		if p.peek() == ':' {
			p.i++
			if r2 := p.cell(); r2 != nil {
				out := &Ref{R1: r.R1, C1: r.C1, R1Abs: r.R1Abs, C1Abs: r.C1Abs, R2: r2.R1, C2: r2.C1, R2Abs: r2.R1Abs, C2Abs: r2.C1Abs, Range: true}
				normalise(out)
				p.setSheet(out, sheet)
				return out
			}
			p.i = save
		}
		p.setSheet(r, sheet)
		return r
	}
	p.i = start
	if r := p.colRange(sheet); r != nil {
		return r
	}
	p.i = start
	if r := p.rowRange(sheet); r != nil {
		return r
	}
	p.i = start
	return nil
}

func (p *parser) setSheet(r *Ref, sheet string) {
	if sheet != "" {
		r.Sheet, r.HasSheet = sheet, true
	}
}

func normalise(r *Ref) {
	if r.R1 > r.R2 {
		r.R1, r.R2 = r.R2, r.R1
		r.R1Abs, r.R2Abs = r.R2Abs, r.R1Abs
	}
	if r.C1 > r.C2 {
		r.C1, r.C2 = r.C2, r.C1
		r.C1Abs, r.C2Abs = r.C2Abs, r.C1Abs
	}
}

// cell parses [$]COL[$]ROW and requires that no name character follows.
func (p *parser) cell() *Ref {
	start := p.i
	cabs := false
	if p.peek() == '$' {
		cabs = true
		p.i++
	}
	ls := p.i
	for p.i < len(p.s) && (p.s[p.i] >= 'A' && p.s[p.i] <= 'Z' || p.s[p.i] >= 'a' && p.s[p.i] <= 'z') {
		p.i++
	}
	col, ok := ParseCol(p.s[ls:p.i])
	if !ok {
		p.i = start
		return nil
	}
	rabs := false
	if p.peek() == '$' {
		rabs = true
		p.i++
	}
	ds := p.i
	for p.i < len(p.s) && p.s[p.i] >= '0' && p.s[p.i] <= '9' {
		p.i++
	}
	if p.i == ds || p.i-ds > 7 {
		p.i = start
		return nil
	}
	row, _ := strconv.Atoi(p.s[ds:p.i])
	if row < 1 || row > MaxRow+1 {
		p.i = start
		return nil
	}
	if p.i < len(p.s) {
		r, _ := utf8.DecodeRuneInString(p.s[p.i:])
		if isNameChar(r) || p.s[p.i] == '(' {
			p.i = start
			return nil
		}
	}
	return &Ref{R1: row - 1, C1: col, R2: row - 1, C2: col, R1Abs: rabs, C1Abs: cabs, R2Abs: rabs, C2Abs: cabs}
}

func (p *parser) colOnly() (int, bool, bool) {
	cabs := false
	if p.peek() == '$' {
		cabs = true
		p.i++
	}
	ls := p.i
	for p.i < len(p.s) && (p.s[p.i] >= 'A' && p.s[p.i] <= 'Z' || p.s[p.i] >= 'a' && p.s[p.i] <= 'z') {
		p.i++
	}
	col, ok := ParseCol(p.s[ls:p.i])
	return col, cabs, ok
}

func (p *parser) colRange(sheet string) *Ref {
	c1, a1, ok := p.colOnly()
	if !ok || p.peek() != ':' {
		return nil
	}
	p.i++
	c2, a2, ok := p.colOnly()
	if !ok {
		return nil
	}
	if p.i < len(p.s) {
		if r, _ := utf8.DecodeRuneInString(p.s[p.i:]); isNameChar(r) || p.s[p.i] == '(' {
			return nil
		}
	}
	out := &Ref{R1: 0, R2: MaxRow, C1: c1, C2: c2, C1Abs: a1, C2Abs: a2, Range: true, Whole: WholeCols}
	normalise(out)
	p.setSheet(out, sheet)
	return out
}

func (p *parser) rowOnly() (int, bool, bool) {
	rabs := false
	if p.peek() == '$' {
		rabs = true
		p.i++
	}
	ds := p.i
	for p.i < len(p.s) && p.s[p.i] >= '0' && p.s[p.i] <= '9' {
		p.i++
	}
	if p.i == ds || p.i-ds > 7 {
		return 0, false, false
	}
	row, _ := strconv.Atoi(p.s[ds:p.i])
	if row < 1 || row > MaxRow+1 {
		return 0, false, false
	}
	return row - 1, rabs, true
}

func (p *parser) rowRange(sheet string) *Ref {
	r1, a1, ok := p.rowOnly()
	if !ok || p.peek() != ':' {
		return nil
	}
	p.i++
	r2, a2, ok := p.rowOnly()
	if !ok {
		return nil
	}
	if c := p.peek(); c == '.' || c == 'e' || c == 'E' {
		return nil
	}
	out := &Ref{R1: r1, R2: r2, C1: 0, C2: MaxCol, R1Abs: a1, R2Abs: a2, Range: true, Whole: WholeRows}
	normalise(out)
	p.setSheet(out, sheet)
	return out
}

// foldRange turns "B1: A1" or "1: 3" (a range operator with spaces around) into the range reference it means, so that the text prints and parses back the same.
func foldRange(b *Binary) Node {
	if l, ok := b.L.(*Ref); ok && l.Book == "" && l.Sheet2 == "" && !l.Range && l.Whole == WholeNone {
		if r, ok := b.R.(*Ref); ok && r.Book == "" && r.Sheet2 == "" && !r.Range && r.Whole == WholeNone && !r.HasSheet {
			out := &Ref{Sheet: l.Sheet, HasSheet: l.HasSheet, R1: l.R1, C1: l.C1, R1Abs: l.R1Abs, C1Abs: l.C1Abs,
				R2: r.R1, C2: r.C1, R2Abs: r.R1Abs, C2Abs: r.C1Abs, Range: true}
			normalise(out)
			return out
		}
	}
	if l, ok := b.L.(*Number); ok {
		if r, ok := b.R.(*Number); ok && l.V == float64(int(l.V)) && r.V == float64(int(r.V)) && l.V >= 1 && r.V >= 1 && l.V <= MaxRow+1 && r.V <= MaxRow+1 {
			out := &Ref{R1: int(l.V) - 1, R2: int(r.V) - 1, C1: 0, C2: MaxCol, Range: true, Whole: WholeRows}
			normalise(out)
			return out
		}
	}
	return b
}
