package dxf

import (
	"bytes"
	"errors"
	"strings"
	"unicode/utf8"
)

// Limits bound what the parser accepts (ADR-0078 §6, ADR-0074 §12). Zero means the default.
type Limits struct {
	MaxBytes int // size of the input: 32 MiB
	MaxPairs int // group-code/value pairs: 6 million
}

// DefaultLimits are the limits of the editor.
func DefaultLimits() Limits { return Limits{MaxBytes: 32 << 20, MaxPairs: 6_000_000} }

func (l Limits) withDefaults() Limits {
	d := DefaultLimits()
	if l.MaxBytes <= 0 {
		l.MaxBytes = d.MaxBytes
	}
	if l.MaxPairs <= 0 {
		l.MaxPairs = d.MaxPairs
	}
	return l
}

// ErrTooLarge is wrapped by the errors that refuse an input over a limit.
var ErrTooLarge = errors.New("too-large: the drawing is over the limits")

const bom = "\xef\xbb\xbf"

var binarySignature = []byte("AutoCAD Binary DXF\r\n\x1a\x00")

// IsBinary reports whether data starts with the signature of a binary DXF.
func IsBinary(data []byte) bool { return bytes.HasPrefix(data, binarySignature) }

// Parse reads a DXF given as text that is already decoded (no code page is applied).
func Parse(text string, lim Limits) (*File, error) {
	lim = lim.withDefaults()
	if len(text) > lim.MaxBytes {
		return nil, tooLarge("the file is over %d bytes", lim.MaxBytes)
	}
	text = strings.TrimPrefix(text, bom)
	pairs, eol, err := lex(text, lim.MaxPairs)
	if err != nil {
		return nil, err
	}
	f, err := structure(pairs)
	if err != nil {
		return nil, err
	}
	f.EOL = eol
	return f, nil
}

// ParseBytes reads a DXF from raw bytes: ASCII text decoded with the $DWGCODEPAGE (before AC1021)
// or as UTF-8, or the binary variant. Text the code page cannot decode is kept as ISO 8859-1 and
// reported in the second result (the drawing must then be treated as read-only: a write would
// change those strings).
func ParseBytes(data []byte, lim Limits) (f *File, lossy string, err error) {
	lim = lim.withDefaults()
	if len(data) > lim.MaxBytes {
		return nil, "", tooLarge("the file is over %d bytes", lim.MaxBytes)
	}
	if IsBinary(data) {
		f, err = parseBinary(data, lim)
		if err != nil {
			return nil, "", err
		}
		return f, recode(f, nil), nil
	}
	data = bytes.TrimPrefix(data, []byte(bom))
	pairs, eol, err := lex(string(data), lim.MaxPairs)
	if err != nil {
		return nil, "", err
	}
	f, err = structure(pairs)
	if err != nil {
		return nil, "", err
	}
	f.EOL = eol
	return f, recode(f, data), nil
}

func tooLarge(format string, a ...any) error {
	return &wrapErr{ErrTooLarge, sprintf(format, a...)}
}

type wrapErr struct {
	err error
	msg string
}

func (e *wrapErr) Error() string { return e.err.Error() + " (" + e.msg + ")" }
func (e *wrapErr) Unwrap() error { return e.err }

// lex splits the text into pairs. Lines end at \n; a trailing \r is dropped.
func lex(s string, maxPairs int) ([]Pair, string, error) {
	eol := "\n"
	if i := strings.IndexByte(s, '\n'); i > 0 && s[i-1] == '\r' {
		eol = "\r\n"
	}
	pairs := make([]Pair, 0, strings.Count(s, "\n")/2+1)
	line := 0
	pos := 0
	next := func() (string, bool) {
		if pos >= len(s) {
			return "", false
		}
		end := strings.IndexByte(s[pos:], '\n')
		var l string
		if end < 0 {
			l = s[pos:]
			pos = len(s)
		} else {
			l = s[pos : pos+end]
			pos += end + 1
		}
		line++
		if n := len(l); n > 0 && l[n-1] == '\r' {
			l = l[:n-1]
		}
		return l, true
	}
	for {
		cl, ok := next()
		if !ok {
			break
		}
		if strings.TrimSpace(cl) == "" && pos >= len(s) {
			break // trailing blank line
		}
		code, okc := atoiFast(cl)
		if !okc {
			return nil, "", &Error{Line: line, Msg: "group code is not a number"}
		}
		val, ok := next()
		if !ok {
			return nil, "", &Error{Line: line, Msg: "group code without a value"}
		}
		if len(pairs) >= maxPairs {
			return nil, "", tooLarge("more than %d pairs", maxPairs)
		}
		pairs = append(pairs, Pair{code, val})
	}
	return pairs, eol, nil
}

func atoiFast(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 9 {
		return 0, false
	}
	neg := false
	if s[0] == '-' || s[0] == '+' {
		neg = s[0] == '-'
		s = s[1:]
		if s == "" {
			return 0, false
		}
	}
	n := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	if neg {
		n = -n
	}
	return n, true
}

// structure builds the sections and objects from the flat list of pairs.
func structure(pairs []Pair) (*File, error) {
	f := &File{}
	i := 0
	for i < len(pairs) && pairs[i].Code == 999 {
		f.Leading = append(f.Leading, pairs[i])
		i++
	}
	for i < len(pairs) {
		p := pairs[i]
		if p.Code == 999 {
			i++
			continue
		}
		if p.Code != 0 {
			return nil, &Error{Msg: "pair outside any section"}
		}
		switch strings.TrimSpace(p.Value) {
		case "EOF":
			i = len(pairs)
		case "SECTION":
			if i+1 >= len(pairs) || pairs[i+1].Code != 2 {
				return nil, &Error{Msg: "SECTION without a name"}
			}
			sec := &Section{Name: strings.TrimSpace(pairs[i+1].Value)}
			i += 2
			start := i
			end := -1
			for j := i; j < len(pairs); j++ {
				if pairs[j].Code == 0 && strings.TrimSpace(pairs[j].Value) == "ENDSEC" {
					end = j
					break
				}
			}
			if end < 0 {
				return nil, &Error{Msg: "section " + sec.Name + " is not closed"}
			}
			sec.Objects = split(pairs[start:end], sec.Name == "HEADER")
			if sec.Name == "ENTITIES" || sec.Name == "BLOCKS" {
				sec.Objects = group(sec.Objects)
			}
			f.Sections = append(f.Sections, sec)
			i = end + 1
		default:
			return nil, &Error{Msg: "unexpected " + p.Value + " between sections"}
		}
	}
	if len(f.Sections) == 0 {
		return nil, &Error{Msg: "no section"}
	}
	return f, nil
}

// split cuts the pairs of a section into objects at group code 0 (9 in the HEADER).
func split(pairs []Pair, header bool) []Object {
	start := 0
	delim := 0
	if header {
		delim = 9
	}
	var objs []Object
	for i := range pairs {
		if pairs[i].Code == delim && i > start {
			objs = append(objs, Object{Pairs: pairs[start:i:i]})
			start = i
		}
	}
	if len(pairs) > start {
		objs = append(objs, Object{Pairs: pairs[start:len(pairs):len(pairs)]})
	}
	return objs
}

// group attaches the VERTEX/ATTRIB/SEQEND objects to their POLYLINE or INSERT.
func group(objs []Object) []Object {
	out := make([]Object, 0, len(objs))
	for i := 0; i < len(objs); i++ {
		o := objs[i]
		t := o.Type()
		if t == "POLYLINE" || (t == "INSERT" && o.Int(66, 0) == 1) {
			j := i + 1
			for j < len(objs) {
				st := objs[j].Type()
				if st != "VERTEX" && st != "ATTRIB" && st != "SEQEND" {
					break
				}
				j++
				if st == "SEQEND" {
					break
				}
			}
			if j > i+1 {
				o.Sub = append([]Object(nil), objs[i+1:j]...)
				i = j - 1
			}
		}
		out = append(out, o)
	}
	return out
}

// recode decodes the strings of a file read from bytes. raw is the original text (nil for the
// binary reader, whose strings are bytes already). It returns a non-empty note when it could not
// decode faithfully.
func recode(f *File, raw []byte) string {
	ver := VersionNumber(f.Version())
	high := raw == nil
	for _, b := range raw {
		if b >= 0x80 {
			high = true
			break
		}
	}
	if !high {
		return ""
	}
	if ver >= 1021 {
		if allValid(f) {
			return ""
		}
		mapStrings(f, decodeCP("ANSI_1252"))
		return "invalid UTF-8 in a 2007+ file, read as Windows-1252"
	}
	cp, _ := f.HeaderString("$DWGCODEPAGE")
	cp = strings.ToUpper(strings.TrimSpace(cp))
	if cp == "UTF-8" || cp == "UTF8" {
		if allValid(f) {
			return ""
		}
	}
	dec := decodeCP(cp)
	if dec == nil {
		mapStrings(f, decodeCP("ISO8859-1"))
		return "unsupported code page " + cp
	}
	mapStrings(f, dec)
	return ""
}

func allValid(f *File) bool {
	ok := true
	walk(f, func(p *Pair) {
		if ok && !utf8.ValidString(p.Value) {
			ok = false
		}
	})
	return ok
}

func mapStrings(f *File, dec func(string) string) {
	walk(f, func(p *Pair) { p.Value = dec(p.Value) })
}

func walk(f *File, fn func(*Pair)) {
	var visit func(o *Object)
	visit = func(o *Object) {
		for i := range o.Pairs {
			fn(&o.Pairs[i])
		}
		for i := range o.Sub {
			visit(&o.Sub[i])
		}
	}
	for _, s := range f.Sections {
		for i := range s.Objects {
			visit(&s.Objects[i])
		}
	}
	for i := range f.Leading {
		fn(&f.Leading[i])
	}
}
