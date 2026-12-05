// Package calc evaluates spreadsheet formulas: values and errors with Excel's coercions, the
// functions of ADR-0075 §2, and the dependency graph that recalculates only what a change reaches.
// It depends on the formula and numfmt packages and on a Source (the workbook, behind an interface),
// never on a file format.
package calc

import (
	"math"
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/sheet/numfmt"
)

// Kind is the type of a Value.
type Kind uint8

// Kinds of value. Ref and Arr only exist while a formula is being evaluated: a cell holds one of
// the first five.
const (
	Empty Kind = iota
	Num
	Str
	Bool
	Err
	Arr
	Ref
	// Fn is a lambda, which only exists while a formula is being evaluated (LAMBDA, LET).
	Fn
)

// ErrCode identifies an error value.
type ErrCode uint8

// Error values. ErrCycle is not an Excel error: it marks a circular reference (there is no
// iterative calculation in v1) and is written to a file as #VALUE!.
const (
	ErrNull ErrCode = iota + 1
	ErrDiv0
	ErrValue
	ErrRef
	ErrName
	ErrNum
	ErrNA
	ErrSpill
	ErrCalc
	ErrCycle
)

var errNames = [...]string{"", "#NULL!", "#DIV/0!", "#VALUE!", "#REF!", "#NAME?", "#NUM!", "#N/A", "#SPILL!", "#CALC!", "#CYCLE!"}

// String is the text of an error code.
func (e ErrCode) String() string {
	if int(e) < len(errNames) {
		return errNames[e]
	}
	return "#VALUE!"
}

// ParseErr is the code of an error literal such as "#N/A".
func ParseErr(s string) (ErrCode, bool) {
	for i := 1; i < len(errNames); i++ {
		if strings.EqualFold(errNames[i], s) {
			return ErrCode(i), true
		}
	}
	return 0, false
}

// Range is a rectangle on a sheet, by the sheet's stable id, 0-based and inclusive.
type Range struct {
	Sheet          int
	R1, C1, R2, C2 int
}

// Rows and Cols are the dimensions of the rectangle.
func (r Range) Rows() int { return r.R2 - r.R1 + 1 }

// Cols is the number of columns.
func (r Range) Cols() int { return r.C2 - r.C1 + 1 }

// Array is a rectangular block of values, row by row.
type Array struct {
	Rows, Cols int
	V          []Value
}

// At is the value at a position.
func (a *Array) At(r, c int) Value { return a.V[r*a.Cols+c] }

type ext struct {
	arr *Array
	ref *Range
	fn  *lambda
}

// Value is a cell value or an intermediate result.
type Value struct {
	K Kind
	N float64 // Num; Bool (0 or 1); Err (the ErrCode)
	S string
	x *ext
}

// Blank is the empty value.
var Blank = Value{}

// Number returns a numeric value.
func Number(f float64) Value { return Value{K: Num, N: f} }

// Text returns a text value.
func Text(s string) Value { return Value{K: Str, S: s} }

// Boolean returns a logical value.
func Boolean(b bool) Value {
	if b {
		return Value{K: Bool, N: 1}
	}
	return Value{K: Bool}
}

// Error returns an error value.
func Error(c ErrCode) Value { return Value{K: Err, N: float64(c)} }

// ArrayValue wraps an array.
func ArrayValue(a *Array) Value { return Value{K: Arr, x: &ext{arr: a}} }

// RefValue wraps a reference.
func RefValue(r Range) Value { return Value{K: Ref, x: &ext{ref: &r}} }

// IsErr tells whether the value is an error.
func (v Value) IsErr() bool { return v.K == Err }

// ErrCode is the code of an error value (0 for any other value).
func (v Value) ErrCode() ErrCode {
	if v.K != Err {
		return 0
	}
	return ErrCode(v.N)
}

// Array returns the array of an Arr value, or nil.
func (v Value) Array() *Array {
	if v.x == nil {
		return nil
	}
	return v.x.arr
}

// Range returns the reference of a Ref value.
func (v Value) Range() (Range, bool) {
	if v.x == nil || v.x.ref == nil {
		return Range{}, false
	}
	return *v.x.ref, true
}

// Equal compares two cell values exactly (kind and content).
func (v Value) Equal(o Value) bool {
	if v.K != o.K {
		return false
	}
	switch v.K {
	case Str:
		return v.S == o.S
	case Num, Bool, Err:
		return v.N == o.N || (math.IsNaN(v.N) && math.IsNaN(o.N))
	}
	return true
}

// Display is the General rendering of the value, as the formula bar and CONCAT would show it.
func (v Value) Display(loc *numfmt.Locale) string {
	if loc == nil {
		loc = numfmt.EN
	}
	switch v.K {
	case Num:
		return numfmt.General(v.N, loc)
	case Str:
		return v.S
	case Bool:
		if v.N != 0 {
			return loc.True
		}
		return loc.False
	case Err:
		return v.ErrCode().String()
	}
	return ""
}

func isNumLike(c byte) bool { return c >= '0' && c <= '9' }

// ParseNumber reads a number the way a coercion does: optional spaces and sign, digits, a point,
// an exponent, or a percentage.
func ParseNumber(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 64 {
		return 0, false
	}
	pct := false
	if s[len(s)-1] == '%' {
		pct = true
		s = strings.TrimSpace(s[:len(s)-1])
	}
	ok := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isNumLike(c) {
			ok = true
			continue
		}
		if c == '.' || c == '-' || c == '+' || c == 'e' || c == 'E' {
			continue
		}
		return 0, false
	}
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
		return 0, false
	}
	if pct {
		f /= 100
	}
	return f, true
}

func foldStr(s string) string { return strings.ToLower(s) }
