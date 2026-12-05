// Package formula parses, prints and rewrites spreadsheet formulas (ECMA-376 Part 1 §18.17). It knows
// nothing about values or workbooks: the evaluator lives in the calc package, the references are
// shifted here. A parsed formula is an immutable tree: the transformations return new trees and share
// the subtrees they do not change, so a cell may keep its tree through an undo snapshot for free.
//
// Rows and columns are 0-based in the trees (A1 is row 0, column 0); the text is 1-based as in a file.
package formula

import (
	"strings"
)

// Limits of the grid, as in XLSX (1,048,576 rows by 16,384 columns), as 0-based maxima.
const (
	MaxRow = 1048575
	MaxCol = 16383
)

// Node is a node of a formula tree. The concrete types are the pointer types below.
type Node interface{ isNode() }

type (
	// Number is a numeric literal.
	Number struct{ V float64 }
	// String is a text literal (without the quotes).
	String struct{ V string }
	// Bool is TRUE or FALSE.
	Bool struct{ V bool }
	// ErrorLit is an error literal such as #N/A or #REF!.
	ErrorLit struct{ Code string }
	// Missing is an omitted argument: IF(A1,,2).
	Missing struct{}

	// Ref is a reference to a cell, a rectangle, whole columns or whole rows, optionally on another
	// sheet or in another workbook. The corners are normalised (R1 <= R2, C1 <= C2); each absolute
	// flag follows its corner.
	Ref struct {
		Book     string // an external workbook ("1" for [1], or a file name); empty for this one
		Sheet    string // the sheet, as written, unquoted
		Sheet2   string // the last sheet of a 3-D reference (Sheet1:Sheet3!A1)
		HasSheet bool
		R1, C1   int
		R2, C2   int
		R1Abs    bool
		C1Abs    bool
		R2Abs    bool
		C2Abs    bool
		Range    bool // written with a colon, even if both corners are equal
		Whole    byte // WholeNone, WholeCols (A:B) or WholeRows (1:2)
	}

	// Name is a defined name, optionally scoped by a sheet prefix.
	Name struct {
		Sheet    string
		HasSheet bool
		Name     string
	}
	// Unary is a prefix + or -.
	Unary struct {
		Op byte
		X  Node
	}
	// Percent is the postfix %.
	Percent struct{ X Node }
	// Binary is an infix operator: + - * / ^ & = <> < > <= >=, the range operator ":", the union ","
	// and the intersection " ".
	Binary struct {
		Op   string
		L, R Node
	}
	// Call is a function call; Name is upper case, without the _xlfn. prefix of a function this
	// package knows to need it.
	Call struct {
		Name string
		Args []Node
		// Spelling is the name exactly as a file wrote it, set only for a function with a prefix
		// (_xlfn., _xlws.) that this package does not know, so that a rewrite keeps it byte for byte.
		Spelling string
	}
	// Array is an array constant {1,2;3,4}.
	Array struct{ Rows [][]Node }
	// Paren is a parenthesised expression, kept so that printing never changes the precedence.
	Paren struct{ X Node }
	// Struct is a structured table reference (Table1[Col], [@Col]) kept as written. It parses but
	// the evaluator does not support it.
	Struct struct{ Text string }
	// Invoke calls the result of an expression: LAMBDA(x,x+1)(3). Fn is a Call (or any expression that
	// gives a lambda) and Args the arguments of the call.
	Invoke struct {
		Fn   Node
		Args []Node
	}
)

// Values of Ref.Whole.
const (
	WholeNone byte = iota
	WholeCols
	WholeRows
)

func (*Number) isNode()   {}
func (*String) isNode()   {}
func (*Bool) isNode()     {}
func (*ErrorLit) isNode() {}
func (*Missing) isNode()  {}
func (*Ref) isNode()      {}
func (*Name) isNode()     {}
func (*Unary) isNode()    {}
func (*Percent) isNode()  {}
func (*Binary) isNode()   {}
func (*Call) isNode()     {}
func (*Array) isNode()    {}
func (*Paren) isNode()    {}
func (*Struct) isNode()   {}
func (*Invoke) isNode()   {}

// IsExternal tells whether the reference points into another workbook.
func (r *Ref) IsExternal() bool { return r.Book != "" }

// ColName is the letters of a 0-based column: 0 is A, 25 is Z, 26 is AA.
func ColName(c int) string {
	if c < 0 {
		return ""
	}
	var b [8]byte
	i := len(b)
	for c >= 0 {
		i--
		b[i] = byte('A' + c%26)
		c = c/26 - 1
	}
	return string(b[i:])
}

// ParseCol is the 0-based column of letters (case-insensitive), or false if they are not a column
// within A..XFD.
func ParseCol(s string) (int, bool) {
	if s == "" || len(s) > 3 {
		return 0, false
	}
	c := 0
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch >= 'A' && ch <= 'Z':
		case ch >= 'a' && ch <= 'z':
			ch -= 'a' - 'A'
		default:
			return 0, false
		}
		c = c*26 + int(ch-'A') + 1
	}
	c--
	if c > MaxCol {
		return 0, false
	}
	return c, true
}

// CellName is the A1 text of a cell, with no dollars: "B7".
func CellName(row, col int) string {
	return ColName(col) + itoa(row+1)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// SameSheet compares sheet names the way a workbook does: ignoring case.
func SameSheet(a, b string) bool { return strings.EqualFold(a, b) }

// Transform rebuilds the tree bottom-up: fn receives every node after its children were rebuilt and
// returns it or a replacement. Unchanged subtrees are shared with the input.
func Transform(n Node, fn func(Node) Node) Node {
	if n == nil {
		return nil
	}
	switch t := n.(type) {
	case *Unary:
		if x := Transform(t.X, fn); x != t.X {
			return fn(&Unary{Op: t.Op, X: x})
		}
	case *Percent:
		if x := Transform(t.X, fn); x != t.X {
			return fn(&Percent{X: x})
		}
	case *Paren:
		if x := Transform(t.X, fn); x != t.X {
			return fn(&Paren{X: x})
		}
	case *Binary:
		l, r := Transform(t.L, fn), Transform(t.R, fn)
		if l != t.L || r != t.R {
			return fn(&Binary{Op: t.Op, L: l, R: r})
		}
	case *Call:
		var args []Node
		for i, a := range t.Args {
			na := Transform(a, fn)
			if na != a && args == nil {
				args = append([]Node(nil), t.Args...)
			}
			if args != nil {
				args[i] = na
			}
		}
		if args != nil {
			return fn(&Call{Name: t.Name, Args: args, Spelling: t.Spelling})
		}
	case *Invoke:
		callee := Transform(t.Fn, fn)
		var args []Node
		for i, a := range t.Args {
			na := Transform(a, fn)
			if na != a && args == nil {
				args = append([]Node(nil), t.Args...)
			}
			if args != nil {
				args[i] = na
			}
		}
		if callee != t.Fn || args != nil {
			if args == nil {
				args = t.Args
			}
			return fn(&Invoke{Fn: callee, Args: args})
		}
	case *Array:
		changed := false
		rows := make([][]Node, len(t.Rows))
		for i, row := range t.Rows {
			rows[i] = make([]Node, len(row))
			for j, e := range row {
				rows[i][j] = Transform(e, fn)
				if rows[i][j] != e {
					changed = true
				}
			}
		}
		if changed {
			return fn(&Array{Rows: rows})
		}
	}
	return fn(n)
}

// Walk calls fn for every node, parents before children.
func Walk(n Node, fn func(Node)) {
	if n == nil {
		return
	}
	fn(n)
	switch t := n.(type) {
	case *Unary:
		Walk(t.X, fn)
	case *Percent:
		Walk(t.X, fn)
	case *Paren:
		Walk(t.X, fn)
	case *Binary:
		Walk(t.L, fn)
		Walk(t.R, fn)
	case *Call:
		for _, a := range t.Args {
			Walk(a, fn)
		}
	case *Invoke:
		Walk(t.Fn, fn)
		for _, a := range t.Args {
			Walk(a, fn)
		}
	case *Array:
		for _, row := range t.Rows {
			for _, e := range row {
				Walk(e, fn)
			}
		}
	}
}
