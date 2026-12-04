package pptx

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

// The XML of the parts a slide deck edits is read into a small tree that keeps what encoding/xml's
// token stream with namespace translation loses: the prefixes as written, every namespace
// declaration (they are plain attributes), comments, processing instructions and the order of
// everything. A part that is edited is written back from this tree, so the elements the engine does
// not model (extLst, mc:AlternateContent, p:transition, p:timing, vendor extensions) survive.
// A part that is not edited is never parsed back to bytes: it is copied raw by package opc.

const (
	nsA   = "http://schemas.openxmlformats.org/drawingml/2006/main"
	nsP   = "http://schemas.openxmlformats.org/presentationml/2006/main"
	nsR   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	nsMC  = "http://schemas.openxmlformats.org/markup-compatibility/2006"
	nsXML = "http://www.w3.org/XML/1998/namespace"

	xmlDecl = "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>\n"

	// Bounds on one XML part (ADR-0074 section 12): the tree costs roughly ten times the bytes.
	maxXMLPart  = 32 << 20
	maxXMLDepth = 128
	maxXMLNodes = 1_500_000
)

type nodeKind uint8

const (
	kElem nodeKind = iota
	kText
	kRaw // comment or processing instruction, kept verbatim in text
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

// parseXML reads one part. It refuses DTDs, unbound prefixes, mismatched tags and trees beyond the bounds.
func parseXML(data []byte) (*node, error) {
	if len(data) > maxXMLPart {
		return nil, tooLargef("an XML part of %d bytes (limit %d)", len(data), maxXMLPart)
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
			return nil, invalidf("XML: %v", err)
		}
		count++
		if count > maxXMLNodes {
			return nil, tooLargef("an XML part with more than %d nodes", maxXMLNodes)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if len(stack) >= maxXMLDepth {
				return nil, tooLargef("XML nested deeper than %d levels", maxXMLDepth)
			}
			if root != nil && len(stack) == 0 {
				return nil, invalidf("XML: more than one root element")
			}
			n := &node{kind: kElem, prefix: t.Name.Space, local: t.Name.Local}
			marks = append(marks, len(decls))
			if len(t.Attr) > 0 {
				n.attrs = make([]attr, 0, len(t.Attr))
			}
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
				return nil, invalidf("XML: the prefix %q is not declared", t.Name.Space)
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
				return nil, invalidf("XML: unexpected end tag")
			}
			n := stack[len(stack)-1]
			if n.prefix != t.Name.Space || n.local != t.Name.Local {
				return nil, invalidf("XML: end tag %s does not match <%s>", t.Name.Local, n.local)
			}
			stack = stack[:len(stack)-1]
			decls = decls[:marks[len(marks)-1]]
			marks = marks[:len(marks)-1]
		case xml.CharData:
			if len(stack) == 0 {
				if len(bytes.TrimSpace(t)) > 0 {
					return nil, invalidf("XML: text outside the root element")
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
			return nil, invalidf("XML: a DTD or a directive is not allowed")
		}
	}
	if root == nil || len(stack) != 0 {
		return nil, invalidf("XML: no root element or an element is not closed")
	}
	return root, nil
}

// bytes serialises the tree as a whole part (with the XML declaration).
func (n *node) bytes() []byte {
	var b bytes.Buffer
	b.WriteString(xmlDecl)
	n.write(&b)
	return b.Bytes()
}

// xmlBytes serialises one element, without declaration.
func (n *node) xmlBytes() []byte {
	var b bytes.Buffer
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
		escText(b, n.text)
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
		escAttr(b, a.value)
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

func escText(b *bytes.Buffer, s string) {
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '\r':
			b.WriteString("&#xD;")
		default:
			b.WriteRune(r)
		}
	}
}

func escAttr(b *bytes.Buffer, s string) {
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		case '\t':
			b.WriteString("&#x9;")
		case '\n':
			b.WriteString("&#xA;")
		case '\r':
			b.WriteString("&#xD;")
		default:
			b.WriteRune(r)
		}
	}
}

// cleanText drops what XML 1.0 cannot carry (control characters, surrogates, U+FFFE/F), so a model
// string can never make a part unparsable.
func cleanText(s string) string {
	ok := true
	for _, r := range s {
		if !validXMLRune(r) {
			ok = false
			break
		}
	}
	if ok {
		return s
	}
	return strings.Map(func(r rune) rune {
		if validXMLRune(r) {
			return r
		}
		return -1
	}, s)
}

func validXMLRune(r rune) bool {
	return r == 0x9 || r == 0xA || r == 0xD || (r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD && r != 0xFFFE) || (r >= 0x10000 && r <= 0x10FFFF)
}

var prefixSpace = map[string]string{"a": nsA, "p": nsP, "r": nsR, "mc": nsMC}

// newElem builds an element with the standard prefixes (a, p, r, mc) and attribute pairs.
func newElem(prefix, local string, kv ...string) *node {
	n := &node{kind: kElem, space: prefixSpace[prefix], prefix: prefix, local: local}
	for i := 0; i+1 < len(kv); i += 2 {
		n.attrs = append(n.attrs, attr{local: kv[i], value: kv[i+1]})
	}
	return n
}

func newText(s string) *node { return &node{kind: kText, text: cleanText(s)} }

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

func (n *node) elems() []*node {
	if n == nil {
		return nil
	}
	var out []*node
	for _, k := range n.kids {
		if k.kind == kElem {
			out = append(out, k)
		}
	}
	return out
}

// path follows a chain of children in the DrawingML (a:) or PresentationML (p:) namespace given
// as "p:spPr", "a:xfrm"...
func (n *node) path(names ...string) *node {
	cur := n
	for _, nm := range names {
		if cur == nil {
			return nil
		}
		sp := nsA
		if strings.HasPrefix(nm, "p:") {
			sp = nsP
		}
		cur = cur.child(sp, nm[2:])
	}
	return cur
}

// attr returns an attribute without namespace.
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

// rattr returns an attribute of the relationships namespace (r:id, r:embed...), resolved by prefix
// through the root declarations.
func (n *node) rattr(local string) string {
	if n == nil {
		return ""
	}
	for _, a := range n.attrs {
		if a.local == local && a.prefix != "" && a.prefix != "xmlns" {
			return a.value
		}
	}
	return ""
}

func (n *node) setAttr(local, v string) {
	for i, a := range n.attrs {
		if a.prefix == "" && a.local == local {
			n.attrs[i].value = v
			return
		}
	}
	n.attrs = append(n.attrs, attr{local: local, value: v})
}

func (n *node) delAttr(local string) {
	for i, a := range n.attrs {
		if a.prefix == "" && a.local == local {
			n.attrs = append(n.attrs[:i:i], n.attrs[i+1:]...)
			return
		}
	}
}

func (n *node) removeKid(k *node) {
	for i, c := range n.kids {
		if c == k {
			n.kids = append(n.kids[:i:i], n.kids[i+1:]...)
			return
		}
	}
}

func (n *node) clone() *node {
	c := *n
	c.attrs = append([]attr(nil), n.attrs...)
	c.kids = make([]*node, len(n.kids))
	for i, k := range n.kids {
		c.kids[i] = k.clone()
	}
	return &c
}

// textContent concatenates the text of the subtree.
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

// insertOrdered inserts c among the children of n at the place the schema sequence order asks for:
// before the first element whose local name ranks after c's.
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

// setChild replaces the children of n named in group (all in space) by c, in schema order. A nil c
// only removes them.
func (n *node) setChild(c *node, group, order []string) {
	kept := make([]*node, 0, len(n.kids))
	for _, k := range n.kids {
		drop := false
		if k.kind == kElem {
			for _, g := range group {
				if k.local == g {
					drop = true
					break
				}
			}
		}
		if !drop {
			kept = append(kept, k)
		}
	}
	n.kids = kept
	if c != nil {
		n.insertOrdered(c, order)
	}
}

// ensureNS declares prefix on the root element if no declaration of it exists there.
func (n *node) ensureNS(prefix, uri string) {
	for _, a := range n.attrs {
		if a.prefix == "xmlns" && a.local == prefix {
			return
		}
	}
	n.attrs = append(n.attrs, attr{prefix: "xmlns", local: prefix, value: uri})
}

var (
	orderSpPr  = []string{"xfrm", "custGeom", "prstGeom", "noFill", "solidFill", "gradFill", "blipFill", "pattFill", "grpFill", "ln", "effectLst", "effectDag", "scene3d", "sp3d", "extLst"}
	fillNames  = []string{"noFill", "solidFill", "gradFill", "blipFill", "pattFill", "grpFill"}
	orderRPr   = []string{"ln", "noFill", "solidFill", "gradFill", "blipFill", "pattFill", "grpFill", "effectLst", "effectDag", "highlight", "uLnTx", "uLn", "uFillTx", "uFill", "latin", "ea", "cs", "sym", "hlinkClick", "hlinkMouseOver", "rtl", "extLst"}
	orderPPr   = []string{"lnSpc", "spcBef", "spcAft", "buClrTx", "buClr", "buSzTx", "buSzPct", "buSzPts", "buFontTx", "buFont", "buNone", "buAutoNum", "buChar", "buBlip", "tabLst", "defRPr", "extLst"}
	bulletKids = []string{"buNone", "buAutoNum", "buChar", "buBlip"}
	orderLn    = []string{"noFill", "solidFill", "gradFill", "pattFill", "prstDash", "custDash", "round", "bevel", "miter", "headEnd", "tailEnd", "extLst"}
	orderCSld  = []string{"bg", "spTree", "custDataLst", "controls", "extLst"}
	orderBody  = []string{"prstTxWarp", "noAutofit", "normAutofit", "spAutoFit", "scene3d", "sp3d", "flatTx", "extLst"}
	autofitSet = []string{"noAutofit", "normAutofit", "spAutoFit"}
)
