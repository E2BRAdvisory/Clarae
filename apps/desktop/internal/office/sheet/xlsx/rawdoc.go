package xlsx

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// rawDoc is an XML part split at the top level: the bytes before the root element, the root start
// tag, its children as raw fragments, and the rest. Writing it back with unchanged children gives
// the same bytes (but for comments and whitespace between the children).
type rawDoc struct {
	prolog    []byte
	rootStart []byte
	rootName  string // as written, with its prefix
	prefix    string // "x:" or ""
	children  []*rawChild
	tail      []byte
}

type rawChild struct {
	name string // local name
	raw  []byte
}

func invalidDoc(format string, a ...any) error {
	return fmt.Errorf("invalid-document: "+format, a...)
}

func splitDoc(data []byte) (*rawDoc, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	d := &rawDoc{}
	depth := 0
	var childStart int64
	var childName string
	for {
		before := dec.InputOffset()
		tok, err := dec.RawToken()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, invalidDoc("XML ends before the root element is closed")
			}
			return nil, invalidDoc("malformed XML: %v", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch depth {
			case 0:
				d.prolog = data[:before]
				d.rootStart = data[before:dec.InputOffset()]
				d.rootName = t.Name.Local
				if t.Name.Space != "" {
					d.rootName = t.Name.Space + ":" + t.Name.Local
					d.prefix = t.Name.Space + ":"
				}
			case 1:
				childStart = before
				childName = t.Name.Local
			}
			depth++
		case xml.EndElement:
			depth--
			switch {
			case depth == 1:
				d.children = append(d.children, &rawChild{name: childName, raw: data[childStart:dec.InputOffset()]})
			case depth == 0:
				d.tail = data[before:]
				if len(d.rootStart) > 1 && d.rootStart[len(d.rootStart)-2] == '/' {
					// a self-closing root has no children and its end tag is the start tag
					d.tail = nil
				}
				return d, nil
			case depth < 0:
				return nil, invalidDoc("unbalanced XML")
			}
		}
	}
}

func (d *rawDoc) child(name string) *rawChild {
	for _, c := range d.children {
		if c.name == name {
			return c
		}
	}
	return nil
}

// bytes writes the document.
func (d *rawDoc) bytes() []byte {
	var b bytes.Buffer
	b.Write(d.prolog)
	root := d.rootStart
	if len(root) > 1 && root[len(root)-2] == '/' && len(d.children) > 0 {
		// reopen a self-closing root that gained children
		root = append(append([]byte(nil), root[:len(root)-2]...), '>')
		d.tail = []byte("</" + d.rootName + ">")
	}
	b.Write(root)
	for _, c := range d.children {
		b.Write(c.raw)
	}
	if len(d.tail) == 0 && len(d.children) == 0 {
		return b.Bytes()
	}
	b.Write(d.tail)
	return b.Bytes()
}

// set replaces the raw bytes of the child (nil removes it); if there is none and raw is not nil it is
// inserted before the first child whose rank is higher.
func (d *rawDoc) set(name string, raw []byte, rank map[string]int) {
	for i, c := range d.children {
		if c.name == name {
			if raw == nil {
				d.children = append(d.children[:i:i], d.children[i+1:]...)
			} else {
				c.raw = raw
			}
			return
		}
	}
	if raw == nil {
		return
	}
	nc := &rawChild{name: name, raw: raw}
	r := rank[name]
	for i, c := range d.children {
		if rr, ok := rank[c.name]; ok && rr > r {
			d.children = append(d.children[:i], append([]*rawChild{nc}, d.children[i:]...)...)
			return
		}
	}
	d.children = append(d.children, nc)
}

// attr reads an attribute of a start tag.
func attr(attrs []xml.Attr, local string) (string, bool) {
	for _, a := range attrs {
		if a.Name.Local == local && (a.Name.Space == "" || a.Name.Space == "r") {
			return a.Value, true
		}
	}
	return "", false
}

func attrInt(attrs []xml.Attr, local string, def int) int {
	v, ok := attr(attrs, local)
	if !ok {
		return def
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return def
	}
	return n
}

func attrBool(attrs []xml.Attr, local string) bool {
	v, _ := attr(attrs, local)
	return v == "1" || v == "true"
}

func attrFloat(attrs []xml.Attr, local string) float64 {
	v, _ := attr(attrs, local)
	f, _ := strconv.ParseFloat(strings.TrimSpace(v), 64)
	return f
}

// rawAttr is an attribute as written back: the prefix is kept with the local name.
func rawAttrString(a xml.Attr) string {
	name := a.Name.Local
	if a.Name.Space != "" {
		name = a.Name.Space + ":" + name
	}
	return " " + name + "=\"" + escAttr(a.Value) + "\""
}

func escAttr(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return strings.NewReplacer("\"", "&quot;").Replace(b.String())
}

func escText(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

var refAttrRe = regexp.MustCompile(`(\s(?:sqref|ref)=)(["'])([^"']*)(["'])`)
var formulaElRe = regexp.MustCompile(`(<(?:\w+:)?formula[12]?>)([^<]*)(</)`)

// rewriteRefs rewrites the sqref/ref attributes and the formula elements of a raw fragment: refFn
// maps the text of a range list ("A1:B2 D4") and fFn the text of a formula (escaped XML text).
func rewriteRefs(raw []byte, refFn func(string) string, fFn func(string) string) []byte {
	out := raw
	if refFn != nil {
		out = refAttrRe.ReplaceAllFunc(raw, func(m []byte) []byte {
			sm := refAttrRe.FindSubmatch(m)
			return []byte(string(sm[1]) + string(sm[2]) + refFn(string(sm[3])) + string(sm[4]))
		})
	}
	if fFn != nil {
		out = formulaElRe.ReplaceAllFunc(out, func(m []byte) []byte {
			sm := formulaElRe.FindSubmatch(m)
			return []byte(string(sm[1]) + escText(fFn(unescText(string(sm[2])))) + string(sm[3]))
		})
	}
	return out
}

func unescText(s string) string {
	if !strings.Contains(s, "&") {
		return s
	}
	var b strings.Builder
	dec := xml.NewDecoder(strings.NewReader("<a>" + s + "</a>"))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if cd, ok := tok.(xml.CharData); ok {
			b.Write(cd)
		}
	}
	return b.String()
}
