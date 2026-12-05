package formula

import (
	"strconv"
	"strings"
	"unicode"
)

// PrintOptions control Print.
type PrintOptions struct {
	// File writes the text the way a file stores it: the _xlfn. prefix on the functions that need it.
	File bool
}

// Print returns the text of a formula, without the leading "=". Spaces are not kept except in the
// intersection operator; the text of a cell is kept as typed and printed only when it is rewritten.
func Print(n Node, opt PrintOptions) string {
	var b strings.Builder
	if opt.File {
		n = fileParams(n)
	}
	printNode(&b, n, opt)
	return b.String()
}

func printNode(b *strings.Builder, n Node, opt PrintOptions) {
	switch t := n.(type) {
	case nil:
	case *Number:
		b.WriteString(formatNumber(t.V))
	case *String:
		b.WriteByte('"')
		b.WriteString(strings.ReplaceAll(t.V, "\"", "\"\""))
		b.WriteByte('"')
	case *Bool:
		if t.V {
			b.WriteString("TRUE")
		} else {
			b.WriteString("FALSE")
		}
	case *ErrorLit:
		b.WriteString(t.Code)
	case *Missing:
	case *Ref:
		printRef(b, t)
	case *Name:
		if t.HasSheet {
			b.WriteString(QuoteSheet(t.Sheet))
			b.WriteByte('!')
		}
		if opt.File {
			b.WriteString(t.Name)
		} else {
			b.WriteString(strings.TrimPrefix(t.Name, ParamPrefix))
		}
	case *Invoke:
		printOperand(b, t.Fn, opt)
		b.WriteByte('(')
		for i, a := range t.Args {
			if i > 0 {
				b.WriteByte(',')
			}
			printNode(b, a, opt)
		}
		b.WriteByte(')')
	case *Unary:
		b.WriteByte(t.Op)
		printNode(b, t.X, opt)
	case *Percent:
		printNode(b, t.X, opt)
		b.WriteByte('%')
	case *Paren:
		b.WriteByte('(')
		printNode(b, t.X, opt)
		b.WriteByte(')')
	case *Binary:
		if t.Op == ":" || t.Op == " " {
			// Column letters used as a name would read as a column range next to a colon.
			printOperand(b, t.L, opt)
			b.WriteString(t.Op)
			printOperand(b, t.R, opt)
			return
		}
		printNode(b, t.L, opt)
		b.WriteString(t.Op)
		printNode(b, t.R, opt)
	case *Call:
		switch {
		case opt.File && t.Spelling != "":
			b.WriteString(t.Spelling)
		case opt.File:
			b.WriteString(futureFuncs[t.Name])
			b.WriteString(t.Name)
		default:
			b.WriteString(t.Name)
		}
		b.WriteByte('(')
		for i, a := range t.Args {
			if i > 0 {
				b.WriteByte(',')
			}
			printNode(b, a, opt)
		}
		b.WriteByte(')')
	case *Array:
		b.WriteByte('{')
		for i, row := range t.Rows {
			if i > 0 {
				b.WriteByte(';')
			}
			for j, e := range row {
				if j > 0 {
					b.WriteByte(',')
				}
				printNode(b, e, opt)
			}
		}
		b.WriteByte('}')
	case *Struct:
		b.WriteString(t.Text)
	}
}

// fileParams puts the _xlpm. prefix, which a file wants, on the variables of LET and the parameters of
// LAMBDA and on their uses. A tree without either is returned as it is.
func fileParams(n Node) Node {
	has := false
	Walk(n, func(x Node) {
		if c, ok := x.(*Call); ok && (c.Name == "LET" || c.Name == "LAMBDA") {
			has = true
		}
	})
	if !has {
		return n
	}
	return prefixScope(n, nil)
}

func prefixScope(n Node, scope map[string]bool) Node {
	pre := func(name string) string {
		if strings.HasPrefix(strings.ToLower(name), ParamPrefix) {
			return name
		}
		return ParamPrefix + name
	}
	key := func(name string) string { return strings.ToUpper(strings.TrimPrefix(name, ParamPrefix)) }
	with := func(names ...string) map[string]bool {
		out := make(map[string]bool, len(scope)+len(names))
		for k := range scope {
			out[k] = true
		}
		for _, nm := range names {
			out[key(nm)] = true
		}
		return out
	}
	switch t := n.(type) {
	case *Name:
		if !t.HasSheet && scope[key(t.Name)] {
			return &Name{Name: pre(t.Name)}
		}
		return n
	case *Call:
		args := make([]Node, len(t.Args))
		sc := scope
		switch t.Name {
		case "LET":
			for i, a := range t.Args {
				if i%2 == 0 && i < len(t.Args)-1 {
					if nm, ok := a.(*Name); ok && !nm.HasSheet {
						args[i] = &Name{Name: pre(nm.Name)}
						// the value is read before the variable exists; the next ones see it
						if i+1 < len(t.Args) {
							args[i+1] = prefixScope(t.Args[i+1], sc)
						}
						sc = withScope(sc, key(nm.Name))
						continue
					}
				}
				if args[i] == nil {
					args[i] = prefixScope(a, sc)
				}
			}
		case "LAMBDA":
			var names []string
			for i, a := range t.Args {
				if nm, ok := a.(*Name); ok && i < len(t.Args)-1 && !nm.HasSheet {
					names = append(names, nm.Name)
				}
			}
			inner := with(names...)
			for i, a := range t.Args {
				if nm, ok := a.(*Name); ok && i < len(t.Args)-1 && !nm.HasSheet {
					args[i] = &Name{Name: pre(nm.Name)}
				} else {
					args[i] = prefixScope(a, inner)
				}
			}
		default:
			for i, a := range t.Args {
				args[i] = prefixScope(a, scope)
			}
		}
		out := &Call{Name: t.Name, Args: args, Spelling: t.Spelling}
		if scope[key(t.Name)] {
			out.Spelling = pre(strings.ToLower(t.Name))
		}
		return out
	case *Invoke:
		args := make([]Node, len(t.Args))
		for i, a := range t.Args {
			args[i] = prefixScope(a, scope)
		}
		return &Invoke{Fn: prefixScope(t.Fn, scope), Args: args}
	case *Unary:
		return &Unary{Op: t.Op, X: prefixScope(t.X, scope)}
	case *Percent:
		return &Percent{X: prefixScope(t.X, scope)}
	case *Paren:
		return &Paren{X: prefixScope(t.X, scope)}
	case *Binary:
		return &Binary{Op: t.Op, L: prefixScope(t.L, scope), R: prefixScope(t.R, scope)}
	case *Array:
		rows := make([][]Node, len(t.Rows))
		for i, row := range t.Rows {
			rows[i] = make([]Node, len(row))
			for j, e := range row {
				rows[i][j] = prefixScope(e, scope)
			}
		}
		return &Array{Rows: rows}
	}
	return n
}

func withScope(scope map[string]bool, name string) map[string]bool {
	out := make(map[string]bool, len(scope)+1)
	for k := range scope {
		out[k] = true
	}
	out[name] = true
	return out
}

func formatNumber(v float64) string {
	s := strconv.FormatFloat(v, 'g', -1, 64)
	if strings.ContainsAny(s, "e") {
		s = strings.Replace(s, "e", "E", 1)
	}
	return s
}

func printRef(b *strings.Builder, r *Ref) {
	if r.Book != "" {
		b.WriteString("[" + r.Book + "]")
	}
	if r.HasSheet {
		if r.Sheet2 != "" {
			q1, q2 := QuoteSheet(r.Sheet), QuoteSheet(r.Sheet2)
			if q1[0] == '\'' || q2[0] == '\'' {
				b.WriteString("'" + strings.ReplaceAll(r.Sheet, "'", "''") + ":" + strings.ReplaceAll(r.Sheet2, "'", "''") + "'")
			} else {
				b.WriteString(q1 + ":" + q2)
			}
		} else {
			b.WriteString(QuoteSheet(r.Sheet))
		}
		b.WriteByte('!')
	}
	dollar := func(abs bool) {
		if abs {
			b.WriteByte('$')
		}
	}
	switch r.Whole {
	case WholeCols:
		dollar(r.C1Abs)
		b.WriteString(ColName(r.C1))
		b.WriteByte(':')
		dollar(r.C2Abs)
		b.WriteString(ColName(r.C2))
		return
	case WholeRows:
		dollar(r.R1Abs)
		b.WriteString(itoa(r.R1 + 1))
		b.WriteByte(':')
		dollar(r.R2Abs)
		b.WriteString(itoa(r.R2 + 1))
		return
	}
	dollar(r.C1Abs)
	b.WriteString(ColName(r.C1))
	dollar(r.R1Abs)
	b.WriteString(itoa(r.R1 + 1))
	if r.Range {
		b.WriteByte(':')
		dollar(r.C2Abs)
		b.WriteString(ColName(r.C2))
		dollar(r.R2Abs)
		b.WriteString(itoa(r.R2 + 1))
	}
}

// QuoteSheet returns the sheet name as a formula writes it: in single quotes unless it is a plain
// identifier.
func QuoteSheet(name string) string {
	if name == "" {
		return "''"
	}
	plain := true
	for i, r := range name {
		if r == '_' || unicode.IsLetter(r) || (i > 0 && (unicode.IsDigit(r) || r == '.')) {
			continue
		}
		plain = false
		break
	}
	if plain {
		// A name that reads as a cell reference, R1C1 or a boolean must be quoted.
		pp := &parser{s: name}
		if r := pp.cell(); r != nil && pp.i == len(name) {
			plain = false
		} else if u := strings.ToUpper(name); u == "TRUE" || u == "FALSE" || (len(u) > 1 && u[0] == 'R' && strings.ContainsAny(u, "C") && isRC(u)) {
			plain = false
		}
	}
	if plain {
		return name
	}
	return "'" + strings.ReplaceAll(name, "'", "''") + "'"
}

func isRC(u string) bool {
	// R1C1, RC, R[1]C: quote anything of the shape R<digits>C<digits>.
	i := 1
	for i < len(u) && u[i] >= '0' && u[i] <= '9' {
		i++
	}
	if i >= len(u) || u[i] != 'C' {
		return false
	}
	for i++; i < len(u); i++ {
		if u[i] < '0' || u[i] > '9' {
			return false
		}
	}
	return true
}

func printOperand(b *strings.Builder, n Node, opt PrintOptions) {
	wrap := false
	switch t := n.(type) {
	case *Ref:
		wrap = t.Whole != WholeNone
	case *Name:
		_, wrap = ParseCol(t.Name)
	case *Call, *Paren, *Struct:
	case *Binary:
		wrap = t.Op != " "
	default:
		wrap = true
	}
	if wrap {
		b.WriteString("(")
	}
	printNode(b, n, opt)
	if wrap {
		b.WriteString(")")
	}
}
