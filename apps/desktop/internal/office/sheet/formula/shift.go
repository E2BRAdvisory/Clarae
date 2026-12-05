package formula

import "strings"

// Edit describes a structural change to one sheet: rows or columns inserted (Count > 0) or deleted
// (Count < 0) at the 0-based index At.
type Edit struct {
	Sheet string // the sheet that changed
	Cols  bool   // columns rather than rows
	At    int
	Count int
}

var refErr = &ErrorLit{Code: "#REF!"}

// Translate returns the tree as if it had been copied dRow rows and dCol columns away: the relative
// parts of every reference move, the absolute ones stay. A reference pushed off the grid becomes #REF!.
// External references and sheet-qualified ones move like the others.
func Translate(n Node, dRow, dCol int) Node {
	if dRow == 0 && dCol == 0 {
		return n
	}
	return Transform(n, func(x Node) Node {
		r, ok := x.(*Ref)
		if !ok || r.Book != "" {
			return x
		}
		out := *r
		if r.Whole != WholeRows {
			if !r.C1Abs {
				out.C1 += dCol
			}
			if !r.C2Abs {
				out.C2 += dCol
			}
		}
		if r.Whole != WholeCols {
			if !r.R1Abs {
				out.R1 += dRow
			}
			if !r.R2Abs {
				out.R2 += dRow
			}
		}
		if out.R1 < 0 || out.C1 < 0 || out.R2 > MaxRow || out.C2 > MaxCol || out.R1 > MaxRow || out.C1 > MaxCol || out.R2 < 0 || out.C2 < 0 {
			return refErr
		}
		return &out
	})
}

// ApplyEdit rewrites the references of a formula that lives on the sheet host after e. References to
// other sheets are left alone, as are 3-D and external ones.
func ApplyEdit(n Node, host string, e Edit) Node {
	return Transform(n, func(x Node) Node {
		r, ok := x.(*Ref)
		if !ok || r.Book != "" || r.Sheet2 != "" {
			return x
		}
		sheet := host
		if r.HasSheet {
			sheet = r.Sheet
		}
		if !SameSheet(sheet, e.Sheet) {
			return x
		}
		if (e.Cols && r.Whole == WholeRows) || (!e.Cols && r.Whole == WholeCols) {
			return x
		}
		out := *r
		lo, hi := &out.R1, &out.R2
		max := MaxRow
		if e.Cols {
			lo, hi = &out.C1, &out.C2
			max = MaxCol
		}
		if e.Count > 0 {
			if *lo >= e.At {
				*lo += e.Count
			}
			if *hi >= e.At {
				*hi += e.Count
			}
			if *lo > max {
				return refErr
			}
			if *hi > max {
				*hi = max
			}
			return &out
		}
		cnt := -e.Count
		end := e.At + cnt // first row after the deleted block
		if *lo >= e.At && *hi < end {
			return refErr
		}
		nlo, nhi := *lo, *hi
		if *lo >= end {
			nlo = *lo - cnt
		} else if *lo >= e.At {
			nlo = e.At
		}
		if *hi >= end {
			nhi = *hi - cnt
		} else if *hi >= e.At {
			nhi = e.At - 1
		}
		if nlo > nhi {
			return refErr
		}
		*lo, *hi = nlo, nhi
		return &out
	})
}

// RenameSheet rewrites the references that name oldName to newName.
func RenameSheet(n Node, oldName, newName string) Node {
	return Transform(n, func(x Node) Node {
		switch t := x.(type) {
		case *Ref:
			if t.HasSheet && t.Book == "" && (SameSheet(t.Sheet, oldName) || (t.Sheet2 != "" && SameSheet(t.Sheet2, oldName))) {
				out := *t
				if SameSheet(t.Sheet, oldName) {
					out.Sheet = newName
				}
				if t.Sheet2 != "" && SameSheet(t.Sheet2, oldName) {
					out.Sheet2 = newName
				}
				return &out
			}
		case *Name:
			if t.HasSheet && SameSheet(t.Sheet, oldName) {
				return &Name{Sheet: newName, HasSheet: true, Name: t.Name}
			}
		}
		return x
	})
}

// DeleteSheet rewrites the references to a deleted sheet as #REF!. An unqualified reference is
// taken to be on host.
func DeleteSheet(n Node, host, deleted string) Node {
	return Transform(n, func(x Node) Node {
		t, ok := x.(*Ref)
		if !ok || t.Book != "" {
			return x
		}
		sheet := host
		if t.HasSheet {
			sheet = t.Sheet
		}
		if SameSheet(sheet, deleted) || (t.Sheet2 != "" && SameSheet(t.Sheet2, deleted)) {
			return refErr
		}
		return x
	})
}

// RenameName rewrites the uses of the defined name oldName (an unqualified name, or one qualified by
// sheet when sheet is not empty) to newName, including a lambda called by that name.
func RenameName(n Node, oldName, newName, sheet string, isBuiltin func(string) bool) Node {
	return Transform(n, func(x Node) Node {
		switch t := x.(type) {
		case *Name:
			if strings.EqualFold(t.Name, oldName) && (t.HasSheet == (sheet != "")) && (sheet == "" || SameSheet(t.Sheet, sheet)) {
				return &Name{Sheet: t.Sheet, HasSheet: t.HasSheet, Name: newName}
			}
		case *Call:
			if sheet == "" && strings.EqualFold(t.Name, oldName) && t.Spelling == "" && (isBuiltin == nil || !isBuiltin(strings.ToUpper(t.Name))) {
				return &Call{Name: strings.ToUpper(newName), Args: t.Args}
			}
		}
		return x
	})
}

// ValidName checks a defined name against the rules of the file format: it starts with a letter,
// an underscore or a backslash, goes on with letters, digits, underscores, periods and backslashes
// (a question mark too), is at most 255 characters, does not read as a cell reference (A1, R1C1, R, C)
// and is not TRUE or FALSE.
func ValidName(name string) error {
	if name == "" || len(name) > 255 {
		return &SyntaxError{Msg: "a name has 1 to 255 characters"}
	}
	for i, r := range name {
		if i == 0 && !isNameStart(r) {
			return &SyntaxError{Msg: "a name starts with a letter, an underscore or a backslash"}
		}
		if !isNameChar(r) && r != '?' {
			return &SyntaxError{Msg: "a name cannot contain " + string(r)}
		}
	}
	up := strings.ToUpper(name)
	if up == "TRUE" || up == "FALSE" || up == "R" || up == "C" {
		return &SyntaxError{Msg: "this name is reserved"}
	}
	pp := &parser{s: name}
	if r := pp.cell(); r != nil && pp.i == len(name) {
		return &SyntaxError{Msg: "a name cannot look like a cell reference"}
	}
	if len(up) > 1 && (up[0] == 'R' || up[0] == 'C') && isRC1C1(up) {
		return &SyntaxError{Msg: "a name cannot look like a cell reference"}
	}
	return nil
}

// isRC1C1 tells whether the text reads as R1C1, R1, C1, RC2 and the like.
func isRC1C1(u string) bool {
	i := 0
	seen := 0
	for i < len(u) {
		if u[i] != 'R' && u[i] != 'C' {
			return false
		}
		i++
		if i < len(u) && u[i] == '[' {
			j := strings.IndexByte(u[i:], ']')
			if j < 0 {
				return false
			}
			i += j + 1
		} else {
			for i < len(u) && u[i] >= '0' && u[i] <= '9' {
				i++
			}
		}
		seen++
	}
	return seen > 0 && seen <= 2
}

// References returns every reference of the tree in order, with the defined names it uses.
func References(n Node) (refs []*Ref, names []*Name) {
	Walk(n, func(x Node) {
		switch t := x.(type) {
		case *Ref:
			refs = append(refs, t)
		case *Name:
			names = append(names, t)
		}
	})
	return refs, names
}

// ShiftString applies Translate to the text of a formula; it returns the text unchanged if it does
// not parse.
func ShiftString(src string, dRow, dCol int) string {
	n, err := Parse(src)
	if err != nil {
		return src
	}
	return Print(Translate(n, dRow, dCol), PrintOptions{})
}
