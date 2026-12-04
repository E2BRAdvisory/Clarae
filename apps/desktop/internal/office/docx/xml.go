package docx

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

// Namespaces of the parts the engine reads (ECMA-376 Transitional).
const (
	nsW   = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	nsR   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	nsWP  = "http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"
	nsA   = "http://schemas.openxmlformats.org/drawingml/2006/main"
	nsPic = "http://schemas.openxmlformats.org/drawingml/2006/picture"
	nsM   = "http://schemas.openxmlformats.org/officeDocument/2006/math"
	nsWPS = "http://schemas.microsoft.com/office/word/2010/wordprocessingShape"
	nsV   = "urn:schemas-microsoft-com:vml"
	nsXML = "http://www.w3.org/XML/1998/namespace"
)

// maxXMLDepth bounds the nesting of the elements the parser accepts.
const maxXMLDepth = 256

// xattr is an attribute as written: Prefix is the prefix in the file ("xmlns" for a namespace
// declaration, "" for none), NS the namespace it resolves to.
type xattr struct{ Prefix, Local, NS, Value string }

// xnode is an element (Local != "") or a text node (Local == "") of a small DOM that keeps the
// prefixes and the declarations of the file, so that a fragment it does not model is written back as
// it was read.
type xnode struct {
	Prefix, Local, NS string
	Attr              []xattr
	Kids              []*xnode
	Text              string
}

func (n *xnode) isText() bool { return n.Local == "" }

func (n *xnode) is(ns, local string) bool { return n != nil && n.Local == local && n.NS == ns }

// child returns the first child element with the name.
func (n *xnode) child(ns, local string) *xnode {
	if n == nil {
		return nil
	}
	for _, k := range n.Kids {
		if k.Local == local && k.NS == ns {
			return k
		}
	}
	return nil
}

// elems returns the child elements (no text nodes).
func (n *xnode) elems() []*xnode {
	var out []*xnode
	for _, k := range n.Kids {
		if !k.isText() {
			out = append(out, k)
		}
	}
	return out
}

// attr returns the value of an attribute of the given namespace ("" for an unprefixed one).
func (n *xnode) attr(ns, local string) (string, bool) {
	if n == nil {
		return "", false
	}
	for _, a := range n.Attr {
		if a.Local == local && a.NS == ns && a.Prefix != "xmlns" {
			return a.Value, true
		}
	}
	return "", false
}

// wattr is attr for a WordprocessingML attribute: w:val, tolerating a producer that left the prefix out.
func (n *xnode) wattr(local string) (string, bool) {
	if n == nil {
		return "", false
	}
	for _, a := range n.Attr {
		if a.Local == local && (a.NS == nsW || a.NS == "") && a.Prefix != "xmlns" {
			return a.Value, true
		}
	}
	return "", false
}

func (n *xnode) wval() string {
	v, _ := n.wattr("val")
	return v
}

func (n *xnode) clone() *xnode {
	c := *n
	c.Attr = append([]xattr(nil), n.Attr...)
	if n.Kids != nil {
		c.Kids = make([]*xnode, len(n.Kids))
		for i, k := range n.Kids {
			c.Kids[i] = k.clone()
		}
	}
	return &c
}

// walk calls f for every element of the subtree, the root included, in document order.
func (n *xnode) walk(f func(*xnode)) {
	if n == nil || n.isText() {
		return
	}
	f(n)
	for _, k := range n.Kids {
		k.walk(f)
	}
}

type scope struct {
	parent *scope
	decl   map[string]string
}

func (s *scope) lookup(prefix string) string {
	for ; s != nil; s = s.parent {
		if v, ok := s.decl[prefix]; ok {
			return v
		}
	}
	return ""
}

func xmlErr(format string, a ...any) error {
	return &Error{Kind: ErrInvalid, Reason: sprintf(format, a...)}
}

// parseXML reads a part into the DOM. It refuses a DTD (no entity is ever expanded), a document
// deeper than maxXMLDepth and one with more than maxNodes nodes. Comments and processing
// instructions are dropped; whitespace between elements is dropped.
func parseXML(data []byte, maxNodes int) (*xnode, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	var root *xnode
	var stack []*xnode
	var scopes []*scope
	cur := (*scope)(nil)
	count := 0
	for {
		tok, err := dec.RawToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, &Error{Kind: ErrInvalid, Reason: "XML is not well-formed", Err: err}
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if root != nil && len(stack) == 0 {
				return nil, xmlErr("more than one root element")
			}
			if len(stack) >= maxXMLDepth {
				return nil, xmlErr("XML is nested deeper than %d levels", maxXMLDepth)
			}
			count++
			if count > maxNodes {
				return nil, &Error{Kind: ErrTooLarge, Reason: sprintf("XML has more than %d nodes", maxNodes)}
			}
			n := &xnode{Prefix: t.Name.Space, Local: t.Name.Local}
			var decl map[string]string
			n.Attr = make([]xattr, 0, len(t.Attr))
			for _, a := range t.Attr {
				xa := xattr{Prefix: a.Name.Space, Local: a.Name.Local, Value: a.Value}
				switch {
				case a.Name.Space == "xmlns":
					if decl == nil {
						decl = map[string]string{}
					}
					decl[a.Name.Local] = a.Value
				case a.Name.Space == "" && a.Name.Local == "xmlns":
					if decl == nil {
						decl = map[string]string{}
					}
					decl[""] = a.Value
				}
				n.Attr = append(n.Attr, xa)
			}
			if decl != nil {
				cur = &scope{parent: cur, decl: decl}
			}
			scopes = append(scopes, cur)
			switch n.Prefix {
			case "xml":
				n.NS = nsXML
			default:
				n.NS = cur.lookup(n.Prefix)
			}
			for i := range n.Attr {
				a := &n.Attr[i]
				switch a.Prefix {
				case "", "xmlns":
				case "xml":
					a.NS = nsXML
				default:
					a.NS = cur.lookup(a.Prefix)
				}
			}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.Kids = append(p.Kids, n)
			} else {
				root = n
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) == 0 {
				return nil, xmlErr("unexpected closing tag")
			}
			n := stack[len(stack)-1]
			if n.Local != t.Name.Local || n.Prefix != t.Name.Space {
				return nil, xmlErr("closing tag %q does not match %q", t.Name.Local, n.Local)
			}
			stack = stack[:len(stack)-1]
			scopes = scopes[:len(scopes)-1]
			if len(scopes) > 0 {
				cur = scopes[len(scopes)-1]
			} else {
				cur = nil
			}
			dropBlankText(n)
		case xml.CharData:
			if len(stack) == 0 {
				if len(bytes.TrimSpace(t)) > 0 {
					return nil, xmlErr("text outside the root element")
				}
				continue
			}
			p := stack[len(stack)-1]
			if k := len(p.Kids); k > 0 && p.Kids[k-1].isText() {
				p.Kids[k-1].Text += string(t)
				continue
			}
			count++
			if count > maxNodes {
				return nil, &Error{Kind: ErrTooLarge, Reason: sprintf("XML has more than %d nodes", maxNodes)}
			}
			p.Kids = append(p.Kids, &xnode{Text: string(t)})
		case xml.Directive:
			return nil, xmlErr("a DTD or declaration is not allowed")
		}
	}
	if root == nil {
		return nil, xmlErr("no root element")
	}
	if len(stack) != 0 {
		return nil, xmlErr("unexpected end of XML")
	}
	return root, nil
}

// dropBlankText removes the whitespace-only text nodes of an element that has child elements:
// they are formatting, never content, in the parts this package reads.
func dropBlankText(n *xnode) {
	hasElem := false
	for _, k := range n.Kids {
		if !k.isText() {
			hasElem = true
			break
		}
	}
	if !hasElem {
		return
	}
	kept := n.Kids[:0]
	for _, k := range n.Kids {
		if k.isText() && strings.TrimSpace(k.Text) == "" {
			continue
		}
		kept = append(kept, k)
	}
	n.Kids = kept
}

const xmlDecl = "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>\r\n"

// serialize writes the element with its declaration.
func serialize(root *xnode) []byte {
	var b bytes.Buffer
	b.WriteString(xmlDecl)
	root.writeTo(&b)
	return b.Bytes()
}

func (n *xnode) writeTo(b *bytes.Buffer) {
	if n.isText() {
		escapeText(b, n.Text)
		return
	}
	b.WriteByte('<')
	writeName(b, n.Prefix, n.Local)
	for _, a := range n.Attr {
		b.WriteByte(' ')
		writeName(b, a.Prefix, a.Local)
		b.WriteString("=\"")
		escapeAttr(b, a.Value)
		b.WriteByte('"')
	}
	if len(n.Kids) == 0 {
		b.WriteString("/>")
		return
	}
	b.WriteByte('>')
	for _, k := range n.Kids {
		k.writeTo(b)
	}
	b.WriteString("</")
	writeName(b, n.Prefix, n.Local)
	b.WriteByte('>')
}

func writeName(b *bytes.Buffer, prefix, local string) {
	if prefix != "" {
		b.WriteString(prefix)
		b.WriteByte(':')
	}
	b.WriteString(local)
}

func escapeText(b *bytes.Buffer, s string) {
	for _, r := range s {
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r == '\r':
			b.WriteString("&#xD;")
		case validXMLRune(r):
			b.WriteRune(r)
		}
	}
}

func escapeAttr(b *bytes.Buffer, s string) {
	for _, r := range s {
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r == '"':
			b.WriteString("&quot;")
		case r == '\t':
			b.WriteString("&#x9;")
		case r == '\n':
			b.WriteString("&#xA;")
		case r == '\r':
			b.WriteString("&#xD;")
		case validXMLRune(r):
			b.WriteRune(r)
		}
	}
}

// validXMLRune is the Char production of XML 1.0: anything else cannot be written.
func validXMLRune(r rune) bool {
	return r == '\t' || r == '\n' || r == '\r' || (r >= 0x20 && r <= 0xD7FF) ||
		(r >= 0xE000 && r <= 0xFFFD && r != 0xFFFE) || (r >= 0x10000 && r <= 0x10FFFF)
}

// textOf concatenates the text of the w:t, w:delText and w:instrText descendants.
func textOf(n *xnode, instr bool) string {
	var sb strings.Builder
	n.walk(func(e *xnode) {
		if e.NS != nsW {
			return
		}
		if e.Local == "t" || e.Local == "delText" || (instr && e.Local == "instrText") {
			for _, k := range e.Kids {
				if k.isText() {
					sb.WriteString(k.Text)
				}
			}
		}
	})
	return sb.String()
}
