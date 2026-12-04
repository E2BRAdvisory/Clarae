package docx

import "strconv"

// builder makes WordprocessingML elements with the prefixes the part declares.
type builder struct {
	pfx  string // prefix of the elements ("" when w is the default namespace)
	apfx string // prefix of the attributes (never empty)
}

// rootPrefixes finds the prefixes of the w namespace on the root of a part, declaring one when the
// part has none usable for attributes.
func rootPrefixes(root *xnode) builder {
	var b builder
	foundEl := false
	for _, a := range root.Attr {
		if a.Prefix == "xmlns" && a.Value == nsW {
			if b.apfx == "" {
				b.apfx = a.Local
			}
			if !foundEl {
				b.pfx = a.Local
				foundEl = true
			}
		}
		if a.Prefix == "" && a.Local == "xmlns" && a.Value == nsW && !foundEl {
			b.pfx = ""
			foundEl = true
		}
	}
	if b.apfx == "" {
		b.apfx = declarePrefix(root, nsW, "w")
		if !foundEl {
			b.pfx = b.apfx
		}
	}
	return b
}

// declarePrefix adds xmlns:<prefer> (or a variant not yet used) for ns to the root and returns it.
func declarePrefix(root *xnode, ns, prefer string) string {
	used := map[string]bool{}
	for _, a := range root.Attr {
		if a.Prefix == "xmlns" {
			if a.Value == ns {
				return a.Local
			}
			used[a.Local] = true
		}
	}
	p := prefer
	for i := 1; used[p]; i++ {
		p = prefer + strconv.Itoa(i)
	}
	root.Attr = append(root.Attr, xattr{Prefix: "xmlns", Local: p, Value: ns})
	return p
}

// el makes a w: element; kv are attribute name/value pairs of the w namespace.
func (b builder) el(local string, kv ...string) *xnode {
	n := &xnode{Prefix: b.pfx, Local: local, NS: nsW}
	for i := 0; i+1 < len(kv); i += 2 {
		n.Attr = append(n.Attr, xattr{Prefix: b.apfx, Local: kv[i], NS: nsW, Value: kv[i+1]})
	}
	return n
}

func (b builder) with(n *xnode, kids ...*xnode) *xnode {
	n.Kids = append(n.Kids, kids...)
	return n
}

func (b builder) text(local, s string) *xnode {
	n := b.el(local)
	if s != "" {
		n.Kids = []*xnode{{Text: s}}
		if s[0] == ' ' || s[len(s)-1] == ' ' || s[0] == '\t' || s[len(s)-1] == '\t' || s[0] == '\n' || s[len(s)-1] == '\n' {
			n.Attr = append(n.Attr, xattr{Prefix: "xml", Local: "space", NS: nsXML, Value: "preserve"})
		}
	}
	return n
}

// setAttr sets or adds an attribute of a namespace, spelled with prefix.
func setAttr(n *xnode, ns, prefix, local, value string) {
	for i := range n.Attr {
		if n.Attr[i].Local == local && n.Attr[i].NS == ns && n.Attr[i].Prefix != "xmlns" {
			n.Attr[i].Value = value
			return
		}
	}
	n.Attr = append(n.Attr, xattr{Prefix: prefix, Local: local, NS: ns, Value: value})
}
