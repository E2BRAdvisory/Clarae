package opc

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"
)

const (
	nsContentTypes = "http://schemas.openxmlformats.org/package/2006/content-types"
	nsRels         = "http://schemas.openxmlformats.org/package/2006/relationships"
	xmlDecl        = "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>\n"
)

// Default maps a file extension to a content type; Override maps one part.
type Default struct{ Extension, ContentType string }

// Override is the content type of one part, by part name with the leading slash, as the file has it.
type Override struct{ PartName, ContentType string }

// ContentTypes is the parsed [Content_Types].xml.
type ContentTypes struct {
	Defaults  []Default
	Overrides []Override
}

// Relationship is one entry of a relationships part. Attributes the package does not know are kept
// in Extra and written back.
type Relationship struct {
	ID         string
	Type       string
	Target     string
	TargetMode string // "" (internal) or "External"
	Extra      []xml.Attr
}

func parseContentTypes(data []byte) (*ContentTypes, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	ct := &ContentTypes{}
	depth := 0
	sawRoot := false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, invalidWrap(err, "%s is not well-formed", ContentTypesName)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth == 1 {
				if t.Name.Local != "Types" {
					return nil, invalid("%s: the root element is %q, want Types", ContentTypesName, t.Name.Local)
				}
				sawRoot = true
				continue
			}
			if depth != 2 {
				continue
			}
			var a, b string
			for _, at := range t.Attr {
				switch at.Name.Local {
				case "Extension", "PartName":
					a = at.Value
				case "ContentType":
					b = at.Value
				}
			}
			switch t.Name.Local {
			case "Default":
				if a == "" || b == "" {
					return nil, invalid("%s: a Default without Extension or ContentType", ContentTypesName)
				}
				ct.Defaults = append(ct.Defaults, Default{Extension: a, ContentType: b})
			case "Override":
				if a == "" || b == "" {
					return nil, invalid("%s: an Override without PartName or ContentType", ContentTypesName)
				}
				ct.Overrides = append(ct.Overrides, Override{PartName: a, ContentType: b})
			}
		case xml.EndElement:
			depth--
		}
	}
	if !sawRoot {
		return nil, invalid("%s has no root element", ContentTypesName)
	}
	return ct, nil
}

func escAttr(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	// EscapeText leaves quotes as &#34;: fine inside an attribute. Newlines become &#xA;.
	return b.String()
}

func (ct *ContentTypes) bytes() []byte {
	var b bytes.Buffer
	b.WriteString(xmlDecl)
	b.WriteString("<Types xmlns=\"" + nsContentTypes + "\">")
	for _, d := range ct.Defaults {
		b.WriteString("<Default Extension=\"" + escAttr(d.Extension) + "\" ContentType=\"" + escAttr(d.ContentType) + "\"/>")
	}
	for _, o := range ct.Overrides {
		b.WriteString("<Override PartName=\"" + escAttr(o.PartName) + "\" ContentType=\"" + escAttr(o.ContentType) + "\"/>")
	}
	b.WriteString("</Types>")
	return b.Bytes()
}

func parseRels(data []byte) ([]Relationship, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	var rels []Relationship
	depth := 0
	sawRoot := false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, invalidWrap(err, "relationships part is not well-formed")
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth == 1 {
				if t.Name.Local != "Relationships" {
					return nil, invalid("relationships part: the root element is %q", t.Name.Local)
				}
				sawRoot = true
				continue
			}
			if depth != 2 || t.Name.Local != "Relationship" {
				continue
			}
			var r Relationship
			for _, at := range t.Attr {
				switch {
				case at.Name.Space == "" && at.Name.Local == "Id":
					r.ID = at.Value
				case at.Name.Space == "" && at.Name.Local == "Type":
					r.Type = at.Value
				case at.Name.Space == "" && at.Name.Local == "Target":
					r.Target = at.Value
				case at.Name.Space == "" && at.Name.Local == "TargetMode":
					r.TargetMode = at.Value
				case at.Name.Space == "xmlns" || (at.Name.Space == "" && at.Name.Local == "xmlns"):
					// a namespace declaration: the writer declares what it needs
				default:
					r.Extra = append(r.Extra, at)
				}
			}
			if r.ID == "" {
				return nil, invalid("a relationship without Id")
			}
			rels = append(rels, r)
		case xml.EndElement:
			depth--
		}
	}
	if !sawRoot {
		return nil, invalid("relationships part has no root element")
	}
	return rels, nil
}

func relsBytes(rels []Relationship) []byte {
	var b bytes.Buffer
	b.WriteString(xmlDecl)
	b.WriteString("<Relationships xmlns=\"" + nsRels + "\">")
	for _, r := range rels {
		b.WriteString("<Relationship Id=\"" + escAttr(r.ID) + "\" Type=\"" + escAttr(r.Type) + "\" Target=\"" + escAttr(r.Target) + "\"")
		if r.TargetMode != "" {
			b.WriteString(" TargetMode=\"" + escAttr(r.TargetMode) + "\"")
		}
		// Unknown attributes keep their namespace under a prefix the writer declares on the element.
		prefixes := map[string]string{}
		for _, at := range r.Extra {
			name := at.Name.Local
			if at.Name.Space != "" {
				p, ok := prefixes[at.Name.Space]
				if !ok {
					p = "ns" + strconv.Itoa(len(prefixes)+1)
					prefixes[at.Name.Space] = p
					b.WriteString(" xmlns:" + p + "=\"" + escAttr(at.Name.Space) + "\"")
				}
				name = p + ":" + name
			}
			b.WriteString(" " + name + "=\"" + escAttr(at.Value) + "\"")
		}
		b.WriteString("/>")
	}
	b.WriteString("</Relationships>")
	return b.Bytes()
}
