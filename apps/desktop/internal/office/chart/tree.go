package chart

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// The XML of a chart part is read into a small tree that keeps the prefixes as written, every
// namespace declaration (they are plain attributes) and the order of everything, so a part that is
// edited is written back with the elements the model does not know (extLst, mc:AlternateContent,
// c:userShapes, style references, text properties) untouched. A part that is not edited is never
// parsed back to bytes by the callers: they keep the original bytes.

const (
	nsC   = "http://schemas.openxmlformats.org/drawingml/2006/chart"
	nsA   = "http://schemas.openxmlformats.org/drawingml/2006/main"
	nsR   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	nsCX  = "http://schemas.microsoft.com/office/drawing/2014/chartex"
	nsXML = "http://www.w3.org/XML/1998/namespace"

	xmlDecl = "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>\n"

	// Bounds on one chart part (ADR-0081 section 10, ADR-0074 section 12).
	maxXMLPart  = 16 << 20
	maxXMLDepth = 64
	maxXMLNodes = 600_000
)

type nodeKind uint8

const (
	kElem nodeKind = iota
	kText
	kRaw
)

type attr struct{ prefix, local, value string }

type node struct {
	kind                 nodeKind
	space, prefix, local string
	attrs                []attr
	kids                 []*node
	text                 string
}

type nsDecl struct{ prefix, uri string }

// parseXML reads one part. It refuses DTDs and entities (Directive tokens), unbound prefixes,
// mismatched tags and trees beyond the bounds.
func parseXML(data []byte) (*node, error) {
	if len(data) > maxXMLPart {
		return nil, fmt.Errorf("too-large: a chart part of %d bytes (limit %d)", len(data), maxXMLPart)
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	var (
		root  *node
		stack []*node
		marks []int
		decls []nsDecl
		count int
	)
	lookup := func(prefix string) (string, bool) {
		if prefix == "xml" {
			return nsXML, true
		}
		for i := len(decls) - 1; i >= 0; i-- {
			if decls[i].prefix == prefix {
				return decls[i].uri, true
			}
		}
		return "", prefix == ""
	}
	for {
		tok, err := dec.RawToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("invalid-document: chart XML: %w", err)
		}
		if count++; count > maxXMLNodes {
			return nil, fmt.Errorf("too-large: a chart part with more than %d nodes", maxXMLNodes)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if len(stack) >= maxXMLDepth {
				return nil, fmt.Errorf("too-large: chart XML nested deeper than %d levels", maxXMLDepth)
			}
			if root != nil && len(stack) == 0 {
				return nil, errors.New("invalid-document: chart XML has more than one root")
			}
			n := &node{kind: kElem, prefix: t.Name.Space, local: t.Name.Local}
			marks = append(marks, len(decls))
			for _, a := range t.Attr {
				n.attrs = append(n.attrs, attr{prefix: a.Name.Space, local: a.Name.Local, value: a.Value})
				switch {
				case a.Name.Space == "" && a.Name.Local == "xmlns":
					decls = append(decls, nsDecl{"", a.Value})
				case a.Name.Space == "xmlns":
					decls = append(decls, nsDecl{a.Name.Local, a.Value})
				}
			}
			uri, ok := lookup(t.Name.Space)
			if !ok {
				return nil, fmt.Errorf("invalid-document: chart XML prefix %q is not declared", t.Name.Space)
			}
			n.space = uri
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.kids = append(p.kids, n)
			} else {
				root = n
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) == 0 {
				return nil, errors.New("invalid-document: chart XML has an unexpected end tag")
			}
			n := stack[len(stack)-1]
			if n.prefix != t.Name.Space || n.local != t.Name.Local {
				return nil, errors.New("invalid-document: chart XML end tag does not match")
			}
			stack = stack[:len(stack)-1]
			decls = decls[:marks[len(marks)-1]]
			marks = marks[:len(marks)-1]
		case xml.CharData:
			if len(stack) == 0 {
				if len(bytes.TrimSpace(t)) > 0 {
					return nil, errors.New("invalid-document: chart XML has text outside the root")
				}
				continue
			}
			p := stack[len(stack)-1]
			if k := len(p.kids); k > 0 && p.kids[k-1].kind == kText {
				p.kids[k-1].text += string(t)
			} else {
				p.kids = append(p.kids, &node{kind: kText, text: string(t)})
			}
		case xml.Comment:
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.kids = append(p.kids, &node{kind: kRaw, text: "<!--" + string(t) + "-->"})
			}
		case xml.ProcInst:
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.kids = append(p.kids, &node{kind: kRaw, text: "<?" + t.Target + " " + string(t.Inst) + "?>"})
			}
		case xml.Directive:
			return nil, errors.New("invalid-document: a DTD or a directive is not allowed in a chart part")
		}
	}
	if root == nil || len(stack) != 0 {
		return nil, errors.New("invalid-document: chart XML has no root or an element is not closed")
	}
	return root, nil
}

func (n *node) bytes() []byte {
	var b bytes.Buffer
	b.WriteString(xmlDecl)
	n.write(&b)
	return b.Bytes()
}

func (n *node) qname() string {
	if n.prefix != "" {
		return n.prefix + ":" + n.local
	}
	return n.local
}

func (n *node) write(b *bytes.Buffer) {
	switch n.kind {
	case kText:
		escXML(b, n.text, false)
		return
	case kRaw:
		b.WriteString(n.text)
		return
	}
	b.WriteByte('<')
	b.WriteString(n.qname())
	for _, a := range n.attrs {
		b.WriteByte(' ')
		if a.prefix != "" {
			b.WriteString(a.prefix)
			b.WriteByte(':')
		}
		b.WriteString(a.local)
		b.WriteString("=\"")
		escXML(b, a.value, true)
		b.WriteByte('"')
	}
	if len(n.kids) == 0 {
		b.WriteString("/>")
		return
	}
	b.WriteByte('>')
	for _, k := range n.kids {
		k.write(b)
	}
	b.WriteString("</")
	b.WriteString(n.qname())
	b.WriteByte('>')
}

func escXML(b *bytes.Buffer, s string, attrMode bool) {
	for _, r := range s {
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r == '"' && attrMode:
			b.WriteString("&quot;")
		case r == '\t' && attrMode:
			b.WriteString("&#x9;")
		case r == '\n' && attrMode:
			b.WriteString("&#xA;")
		case r == '\r':
			b.WriteString("&#xD;")
		case !validXMLRune(r):
		default:
			b.WriteRune(r)
		}
	}
}

func validXMLRune(r rune) bool {
	return r == 0x9 || r == 0xA || r == 0xD || (r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD) || (r >= 0x10000 && r <= 0x10FFFF)
}

var prefixSpace = map[string]string{"c": nsC, "a": nsA, "r": nsR, "cx": nsCX}

func newElem(prefix, local string, kv ...string) *node {
	n := &node{kind: kElem, space: prefixSpace[prefix], prefix: prefix, local: local}
	for i := 0; i+1 < len(kv); i += 2 {
		n.attrs = append(n.attrs, attr{local: kv[i], value: kv[i+1]})
	}
	return n
}

func newText(s string) *node { return &node{kind: kText, text: s} }

func (n *node) is(space, local string) bool {
	return n != nil && n.kind == kElem && n.local == local && n.space == space
}

func (n *node) add(kids ...*node) *node {
	n.kids = append(n.kids, kids...)
	return n
}

func (n *node) child(space, local string) *node {
	if n == nil {
		return nil
	}
	for _, k := range n.kids {
		if k.is(space, local) {
			return k
		}
	}
	return nil
}

func (n *node) childrenNamed(space, local string) []*node {
	if n == nil {
		return nil
	}
	var out []*node
	for _, k := range n.kids {
		if k.is(space, local) {
			out = append(out, k)
		}
	}
	return out
}

// c follows a chain of children in the chart namespace.
func (n *node) c(names ...string) *node {
	cur := n
	for _, nm := range names {
		if cur == nil {
			return nil
		}
		cur = cur.child(nsC, nm)
	}
	return cur
}

func (n *node) attr(local string) (string, bool) {
	if n == nil {
		return "", false
	}
	for _, a := range n.attrs {
		if a.prefix == "" && a.local == local {
			return a.value, true
		}
	}
	return "", false
}

func (n *node) attrOr(local, def string) string {
	if v, ok := n.attr(local); ok {
		return v
	}
	return def
}

// val is the val attribute of a c: element ("" if absent).
func (n *node) val() string { return n.attrOr("val", "") }

func (n *node) setAttr(local, v string) {
	for i, a := range n.attrs {
		if a.prefix == "" && a.local == local {
			n.attrs[i].value = v
			return
		}
	}
	n.attrs = append(n.attrs, attr{local: local, value: v})
}

func (n *node) textContent() string {
	if n == nil {
		return ""
	}
	if n.kind == kText {
		return n.text
	}
	var sb strings.Builder
	for _, k := range n.kids {
		sb.WriteString(k.textContent())
	}
	return sb.String()
}

// insertOrdered puts c before the first child element whose name ranks after c's in order.
func (n *node) insertOrdered(c *node, order []string) {
	rank := func(l string) int {
		for i, o := range order {
			if o == l {
				return i
			}
		}
		return len(order)
	}
	rc := rank(c.local)
	for i, k := range n.kids {
		if k.kind == kElem && rank(k.local) > rc {
			n.kids = append(n.kids[:i:i], append([]*node{c}, n.kids[i:]...)...)
			return
		}
	}
	n.kids = append(n.kids, c)
}

// replaceChild replaces the first child named local (chart namespace) by c, or inserts c in order. A
// nil c removes it.
func (n *node) replaceChild(local string, c *node, order []string) {
	for i, k := range n.kids {
		if k.is(nsC, local) {
			if c == nil {
				n.kids = append(n.kids[:i:i], n.kids[i+1:]...)
			} else {
				n.kids[i] = c
			}
			return
		}
	}
	if c != nil {
		n.insertOrdered(c, order)
	}
}

// ensureNS declares prefix on the root if the root does not declare it already; it reports false when
// the prefix is declared there for another namespace (the generated elements would then be wrong).
func (n *node) ensureNS(prefix, uri string) bool {
	for _, a := range n.attrs {
		if a.prefix == "xmlns" && a.local == prefix {
			return a.value == uri
		}
	}
	n.attrs = append(n.attrs, attr{prefix: "xmlns", local: prefix, value: uri})
	return true
}
