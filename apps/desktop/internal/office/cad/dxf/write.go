package dxf

import (
	"strconv"
	"strings"
)

// Write serializes the file as ASCII DXF. A file older than AutoCAD 2007 (AC1021) is written in
// ASCII only: characters outside it become U+XXXX escapes. A binary File cannot be written.
func Write(f *File) (string, error) {
	if f.Binary {
		return "", &Error{Msg: "a binary DXF is read-only"}
	}
	eol := f.EOL
	if eol == "" {
		eol = "\n"
	}
	esc := VersionNumber(f.Version()) < 1021
	var b strings.Builder
	n := 0
	for _, s := range f.Sections {
		for i := range s.Objects {
			n += 2*len(s.Objects[i].Pairs) + 1
		}
	}
	b.Grow(n * 8)
	put := func(code int, v string) {
		c := strconv.Itoa(code)
		for i := len(c); i < 3; i++ {
			b.WriteByte(' ')
		}
		b.WriteString(c)
		b.WriteString(eol)
		if esc {
			v = escapeASCII(v)
		}
		b.WriteString(v)
		b.WriteString(eol)
	}
	var obj func(o *Object)
	obj = func(o *Object) {
		for _, p := range o.Pairs {
			put(p.Code, p.Value)
		}
		for i := range o.Sub {
			obj(&o.Sub[i])
		}
	}
	for _, p := range f.Leading {
		put(p.Code, p.Value)
	}
	for _, s := range f.Sections {
		put(0, "SECTION")
		put(2, s.Name)
		for i := range s.Objects {
			obj(&s.Objects[i])
		}
		put(0, "ENDSEC")
	}
	put(0, "EOF")
	return b.String(), nil
}
