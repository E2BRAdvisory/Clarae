package dxf

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Pair is one group code and its value, as text.
type Pair struct {
	Code  int
	Value string
}

// Object is a run of pairs that starts with group code 0 (its type) or, in the HEADER, 9 (the name of
// a variable). Sub holds what belongs to it in a drawing: the VERTEX, ATTRIB and SEQEND objects that
// follow a POLYLINE, or an INSERT with attributes.
type Object struct {
	Pairs []Pair
	Sub   []Object
}

// Type is the value of the first pair: the entity or record type, or the name of a header variable.
func (o *Object) Type() string {
	if len(o.Pairs) == 0 {
		return ""
	}
	return o.Pairs[0].Value
}

// Get returns the first value with the group code.
func (o *Object) Get(code int) (string, bool) {
	for i := range o.Pairs {
		if o.Pairs[i].Code == code {
			return o.Pairs[i].Value, true
		}
	}
	return "", false
}

// Str is Get with a default.
func (o *Object) Str(code int, def string) string {
	if v, ok := o.Get(code); ok {
		return v
	}
	return def
}

// Float is the first value with the code as a finite number, or def.
func (o *Object) Float(code int, def float64) float64 {
	if v, ok := o.Get(code); ok {
		return ParseFloat(v, def)
	}
	return def
}

// Int is the first value with the code as an integer, or def.
func (o *Object) Int(code int, def int) int {
	if v, ok := o.Get(code); ok {
		return ParseInt(v, def)
	}
	return def
}

// All returns every value with the code, in order.
func (o *Object) All(code int) []string {
	var out []string
	for i := range o.Pairs {
		if o.Pairs[i].Code == code {
			out = append(out, o.Pairs[i].Value)
		}
	}
	return out
}

// Floats returns every value with the code as numbers, in order.
func (o *Object) Floats(code int) []float64 {
	var out []float64
	for i := range o.Pairs {
		if o.Pairs[i].Code == code {
			out = append(out, ParseFloat(o.Pairs[i].Value, 0))
		}
	}
	return out
}

// Handle is the entity handle (group code 5; 105 for a DIMSTYLE).
func (o *Object) Handle() string {
	if v, ok := o.Get(5); ok {
		return v
	}
	v, _ := o.Get(105)
	return v
}

// Index returns the position of the n-th (from 0) pair with the code, or -1.
func (o *Object) Index(code, n int) int {
	for i := range o.Pairs {
		if o.Pairs[i].Code == code {
			if n == 0 {
				return i
			}
			n--
		}
	}
	return -1
}

// Set replaces the first value with the code, or inserts a pair at TailIndex.
func (o *Object) Set(code int, v string) {
	if i := o.Index(code, 0); i >= 0 {
		o.Pairs[i].Value = v
		return
	}
	o.insert(o.TailIndex(), Pair{code, v})
}

// TailIndex is where a pair is appended to the data of the object: before the extended data (codes from
// 1000) and the extension dictionary and reactor groups (102) that follow the first subclass marker, or
// at the end. The 102 groups that come before the subclass markers (right after the handle) are part of
// the header of the object: data never goes in front of the markers.
func (o *Object) TailIndex() int {
	start := 1
	for i := range o.Pairs {
		if o.Pairs[i].Code == 100 {
			start = i + 1
			break
		}
	}
	for i := start; i < len(o.Pairs); i++ {
		if o.Pairs[i].Code >= 1000 || o.Pairs[i].Code == 102 {
			return i
		}
	}
	return len(o.Pairs)
}

// SetFloat is Set with a formatted number.
func (o *Object) SetFloat(code int, v float64) { o.Set(code, FormatFloat(v)) }

// SetInt is Set with an integer.
func (o *Object) SetInt(code, v int) { o.Set(code, strconv.Itoa(v)) }

// Remove deletes every pair with the code and reports whether there was one.
func (o *Object) Remove(code int) bool {
	n := 0
	out := o.Pairs[:0]
	for _, p := range o.Pairs {
		if p.Code == code {
			n++
			continue
		}
		out = append(out, p)
	}
	o.Pairs = out
	return n > 0
}

func (o *Object) insert(at int, p Pair) {
	o.Pairs = append(o.Pairs, Pair{})
	copy(o.Pairs[at+1:], o.Pairs[at:])
	o.Pairs[at] = p
}

// Clone is a deep copy: its pairs and its Sub can be edited without touching o.
func (o *Object) Clone() Object {
	c := Object{Pairs: append([]Pair(nil), o.Pairs...)}
	if len(o.Sub) > 0 {
		c.Sub = make([]Object, len(o.Sub))
		for i := range o.Sub {
			c.Sub[i] = o.Sub[i].Clone()
		}
	}
	return c
}

// Section is one SECTION ... ENDSEC.
type Section struct {
	Name    string
	Objects []Object
}

// File is a whole DXF document.
type File struct {
	// Leading holds the comments (group 999) before the first section.
	Leading  []Pair
	Sections []*Section
	// EOL is the line ending the file used ("\n" or "\r\n").
	EOL string
	// Binary is set for a binary DXF; such a File is never written.
	Binary bool
}

// Section returns the section with the name (nil if absent).
func (f *File) Section(name string) *Section {
	for _, s := range f.Sections {
		if s.Name == name {
			return s
		}
	}
	return nil
}

// HeaderVar returns the pairs of a header variable (without the code 9 pair), or nil.
func (f *File) HeaderVar(name string) ([]Pair, bool) {
	h := f.Section("HEADER")
	if h == nil {
		return nil, false
	}
	for i := range h.Objects {
		if h.Objects[i].Type() == name {
			return h.Objects[i].Pairs[1:], true
		}
	}
	return nil, false
}

// HeaderString returns the value of a one-value header variable.
func (f *File) HeaderString(name string) (string, bool) {
	p, ok := f.HeaderVar(name)
	if !ok || len(p) == 0 {
		return "", false
	}
	return p[0].Value, true
}

// Version is $ACADVER ("AC1009" when the header has none: such a file is older than R12's header).
func (f *File) Version() string {
	if v, ok := f.HeaderString("$ACADVER"); ok && v != "" {
		return strings.TrimSpace(v)
	}
	return "AC1009"
}

// SetHeaderVar sets a header variable, creating it (and the HEADER section) if needed.
func (f *File) SetHeaderVar(name string, pairs ...Pair) {
	h := f.Section("HEADER")
	if h == nil {
		h = &Section{Name: "HEADER"}
		f.Sections = append([]*Section{h}, f.Sections...)
	}
	obj := Object{Pairs: append([]Pair{{9, name}}, pairs...)}
	for i := range h.Objects {
		if h.Objects[i].Type() == name {
			h.Objects[i] = obj
			return
		}
	}
	h.Objects = append(h.Objects, obj)
}

// VersionNumber maps "AC1015" to 1015 (0 if it is not an AC version).
func VersionNumber(v string) int {
	if len(v) == 6 && v[:2] == "AC" {
		if n, err := strconv.Atoi(v[2:]); err == nil {
			return n
		}
	}
	return 0
}

// ParseFloat reads a DXF number; anything that is not a finite number gives def.
func ParseFloat(s string, def float64) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return def
	}
	return f
}

// ParseInt reads a DXF integer (a value written as a float, "1.0", is accepted).
func ParseInt(s string, def int) int {
	s = strings.TrimSpace(s)
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && math.Abs(f) < 1e15 {
		return int(f)
	}
	return def
}

// FormatFloat writes a number the way readers expect: the shortest text that parses back to v,
// without an exponent in the usual range.
func FormatFloat(v float64) string {
	if v == 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return "0"
	}
	a := math.Abs(v)
	if a >= 1e-6 && a < 1e15 {
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return strconv.FormatFloat(v, 'E', -1, 64)
}

// Error is a malformed document. Its text starts with the stable prefix "invalid-document:".
type Error struct {
	Line int
	Msg  string
}

func (e *Error) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("invalid-document: dxf line %d: %s", e.Line, e.Msg)
	}
	return "invalid-document: dxf: " + e.Msg
}
