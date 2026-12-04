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
		b.WriteString(t.Name)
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
