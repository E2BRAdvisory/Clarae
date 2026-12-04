package xlsx

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/sheet/numfmt"
)

// Color is a color as a file gives it.
type Color struct {
	RGB     string // "FFRRGGBB"
	Theme   int    // -1 if none
	Tint    float64
	Indexed int // -1 if none
	Auto    bool
}

// Font is a parsed font.
type Font struct {
	Name      string
	Size      float64
	Bold      bool
	Italic    bool
	Underline bool
	Strike    bool
	Color     *Color
	extra     string // other children, raw
}

// Edge is one side of a border.
type Edge struct {
	Style string
	Color *Color
}

// Border is a parsed border.
type Border struct {
	Left, Right, Top, Bottom Edge
	extra                    string // diagonal and the like, raw
}

// Align is the alignment of an xf.
type Align struct {
	H, V   string
	Wrap   bool
	Indent int
	extra  []xml.Attr
}

// Xf is a cell format record.
type Xf struct {
	NumFmtID, FontID, FillID, BorderID, XfID             int
	Align                                                *Align
	prot                                                 string // raw <protection>
	attrs                                                []xml.Attr
	applyNum, applyFont, applyFill, applyBdr, applyAlign bool
}

// Styles is the style table of a workbook.
type Styles struct {
	part    string
	doc     *rawDoc
	numFmts map[int]string
	fmtIDs  []int // order of the numFmt records
	fonts   [][]byte
	fills   [][]byte
	borders [][]byte
	Xfs     []Xf
	dirty   bool

	compiled map[uint32]*numfmt.Format
}

// Dirty tells whether the table changed since it was read.
func (st *Styles) Dirty() bool { return st.dirty }

var styleRank = map[string]int{"numFmts": 1, "fonts": 2, "fills": 3, "borders": 4, "cellStyleXfs": 5, "cellXfs": 6, "cellStyles": 7, "dxfs": 8, "tableStyles": 9, "colors": 10, "extLst": 11}

const defaultStyles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><fonts count="1"><font><sz val="11"/><name val="Calibri"/><family val="2"/></font></fonts><fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills><borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders><cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs><cellXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/></cellXfs><cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>`

func parseStyles(data []byte, part string) (*Styles, error) {
	if data == nil {
		data = []byte(defaultStyles)
	}
	doc, err := splitDoc(data)
	if err != nil {
		return nil, err
	}
	st := &Styles{part: part, doc: doc, numFmts: map[int]string{}, compiled: map[uint32]*numfmt.Format{}}
	for _, ch := range doc.children {
		switch ch.name {
		case "numFmts":
			sub, err := splitDoc(ch.raw)
			if err != nil {
				return nil, err
			}
			for _, nf := range sub.children {
				a := startAttrs(nf.raw)
				id := attrInt(a, "numFmtId", -1)
				code, _ := attr(a, "formatCode")
				if id >= 0 {
					st.numFmts[id] = code
					st.fmtIDs = append(st.fmtIDs, id)
				}
			}
		case "fonts", "fills", "borders":
			sub, err := splitDoc(ch.raw)
			if err != nil {
				return nil, err
			}
			var items [][]byte
			for _, it := range sub.children {
				items = append(items, it.raw)
			}
			switch ch.name {
			case "fonts":
				st.fonts = items
			case "fills":
				st.fills = items
			default:
				st.borders = items
			}
		case "cellXfs":
			sub, err := splitDoc(ch.raw)
			if err != nil {
				return nil, err
			}
			for _, x := range sub.children {
				st.Xfs = append(st.Xfs, parseXf(x.raw))
			}
		}
	}
	if len(st.Xfs) == 0 {
		st.Xfs = []Xf{{}}
		st.dirty = true
	}
	return st, nil
}

// startAttrs returns the attributes of the first start tag of a fragment.
func startAttrs(raw []byte) []xml.Attr {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := dec.RawToken()
		if err != nil {
			return nil
		}
		if se, ok := tok.(xml.StartElement); ok {
			return se.Attr
		}
	}
}

func parseXf(raw []byte) Xf {
	x := Xf{}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	depth := 0
	for {
		tok, err := dec.RawToken()
		if err != nil {
			return x
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch {
			case depth == 1:
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "numFmtId":
						x.NumFmtID, _ = strconv.Atoi(a.Value)
					case "fontId":
						x.FontID, _ = strconv.Atoi(a.Value)
					case "fillId":
						x.FillID, _ = strconv.Atoi(a.Value)
					case "borderId":
						x.BorderID, _ = strconv.Atoi(a.Value)
					case "xfId":
						x.XfID, _ = strconv.Atoi(a.Value)
					case "applyNumberFormat":
						x.applyNum = a.Value == "1" || a.Value == "true"
					case "applyFont":
						x.applyFont = a.Value == "1" || a.Value == "true"
					case "applyFill":
						x.applyFill = a.Value == "1" || a.Value == "true"
					case "applyBorder":
						x.applyBdr = a.Value == "1" || a.Value == "true"
					case "applyAlignment":
						x.applyAlign = a.Value == "1" || a.Value == "true"
					case "applyProtection":
					default:
						x.attrs = append(x.attrs, a)
					}
				}
			case t.Name.Local == "alignment":
				al := &Align{}
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "horizontal":
						al.H = a.Value
					case "vertical":
						al.V = a.Value
					case "wrapText":
						al.Wrap = a.Value == "1" || a.Value == "true"
					case "indent":
						al.Indent, _ = strconv.Atoi(a.Value)
					default:
						al.extra = append(al.extra, a)
					}
				}
				x.Align = al
			case t.Name.Local == "protection":
				var sb strings.Builder
				sb.WriteString("<protection")
				for _, a := range t.Attr {
					sb.WriteString(rawAttrString(a))
				}
				sb.WriteString("/>")
				x.prot = sb.String()
			}
		case xml.EndElement:
			depth--
		}
	}
}

func parseColor(attrs []xml.Attr) *Color {
	c := &Color{Theme: -1, Indexed: -1}
	for _, a := range attrs {
		switch a.Name.Local {
		case "rgb":
			c.RGB = a.Value
		case "theme":
			c.Theme, _ = strconv.Atoi(a.Value)
		case "tint":
			c.Tint, _ = strconv.ParseFloat(a.Value, 64)
		case "indexed":
			c.Indexed, _ = strconv.Atoi(a.Value)
		case "auto":
			c.Auto = a.Value == "1" || a.Value == "true"
		}
	}
	return c
}

var themeColors = []string{"FFFFFF", "000000", "E7E6E6", "44546A", "4472C4", "ED7D31", "A5A5A5", "FFC000", "5B9BD5", "70AD47", "0563C1", "954F72"}
var indexedColors = []string{"000000", "FFFFFF", "FF0000", "00FF00", "0000FF", "FFFF00", "FF00FF", "00FFFF"}

// Hex resolves the color to "#rrggbb" ("" for automatic or unknown).
func (c *Color) Hex() string {
	if c == nil || c.Auto {
		return ""
	}
	var rgb string
	switch {
	case c.RGB != "":
		rgb = c.RGB
		if len(rgb) == 8 {
			rgb = rgb[2:]
		}
	case c.Theme >= 0 && c.Theme < len(themeColors):
		rgb = themeColors[c.Theme]
	case c.Indexed >= 0 && c.Indexed < len(indexedColors):
		rgb = indexedColors[c.Indexed]
	default:
		return ""
	}
	if len(rgb) != 6 {
		return ""
	}
	if c.Tint != 0 {
		var ch [3]float64
		for i := 0; i < 3; i++ {
			v, err := strconv.ParseUint(rgb[i*2:i*2+2], 16, 8)
			if err != nil {
				return ""
			}
			ch[i] = float64(v)
			if c.Tint > 0 {
				ch[i] = ch[i]*(1-c.Tint) + 255*c.Tint
			} else {
				ch[i] *= 1 + c.Tint
			}
		}
		rgb = fmt.Sprintf("%02X%02X%02X", int(ch[0]+0.5), int(ch[1]+0.5), int(ch[2]+0.5))
	}
	return "#" + strings.ToLower(rgb)
}

func (c *Color) xml(tag string) string {
	if c == nil {
		return ""
	}
	s := "<" + tag
	switch {
	case c.RGB != "":
		s += ` rgb="` + c.RGB + `"`
	case c.Theme >= 0:
		s += ` theme="` + strconv.Itoa(c.Theme) + `"`
	case c.Indexed >= 0:
		s += ` indexed="` + strconv.Itoa(c.Indexed) + `"`
	case c.Auto:
		s += ` auto="1"`
	}
	if c.Tint != 0 {
		s += ` tint="` + strconv.FormatFloat(c.Tint, 'g', -1, 64) + `"`
	}
	return s + "/>"
}

// RGBColor makes a color from "#rrggbb".
func RGBColor(hex string) *Color {
	h := strings.TrimPrefix(hex, "#")
	if len(h) != 6 {
		return nil
	}
	if _, err := strconv.ParseUint(h, 16, 32); err != nil {
		return nil
	}
	return &Color{RGB: "FF" + strings.ToUpper(h), Theme: -1, Indexed: -1}
}

// FontAt parses font i (the default font if out of range).
func (st *Styles) FontAt(i int) Font {
	if i < 0 || i >= len(st.fonts) {
		return Font{Name: "Calibri", Size: 11}
	}
	return parseFont(st.fonts[i])
}

func parseFont(raw []byte) Font {
	f := Font{}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	depth := 0
	var extra strings.Builder
	var cur []byte
	_ = cur
	for {
		before := dec.InputOffset()
		tok, err := dec.RawToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth != 2 {
				continue
			}
			on := func() bool { v, ok := attr(t.Attr, "val"); return !ok || (v != "0" && v != "false") }
			switch t.Name.Local {
			case "b":
				f.Bold = on()
			case "i":
				f.Italic = on()
			case "strike":
				f.Strike = on()
			case "u":
				v, _ := attr(t.Attr, "val")
				f.Underline = v != "none"
			case "sz":
				f.Size = attrFloat(t.Attr, "val")
			case "name":
				f.Name, _ = attr(t.Attr, "val")
			case "color":
				f.Color = parseColor(t.Attr)
			default:
				end := dec.InputOffset()
				extra.Write(raw[before:end])
				if !strings.HasSuffix(string(raw[before:end]), "/>") {
					// copy the element through its end
					d2 := 1
					for d2 > 0 {
						tk, err := dec.RawToken()
						if err != nil {
							break
						}
						switch tk.(type) {
						case xml.StartElement:
							d2++
						case xml.EndElement:
							d2--
						}
					}
					extra.Write(raw[end:dec.InputOffset()])
					depth--
				}
			}
		case xml.EndElement:
			depth--
		}
	}
	f.extra = extra.String()
	return f
}

func (f Font) xml() []byte {
	var b strings.Builder
	b.WriteString("<font>")
	if f.Bold {
		b.WriteString("<b/>")
	}
	if f.Italic {
		b.WriteString("<i/>")
	}
	if f.Strike {
		b.WriteString("<strike/>")
	}
	if f.Underline {
		b.WriteString("<u/>")
	}
	if f.Size > 0 {
		b.WriteString(`<sz val="` + strconv.FormatFloat(f.Size, 'g', -1, 64) + `"/>`)
	}
	b.WriteString(f.Color.xml("color"))
	if f.Name != "" {
		b.WriteString(`<name val="` + escAttr(f.Name) + `"/>`)
	}
	b.WriteString(f.extra)
	b.WriteString("</font>")
	return []byte(b.String())
}

// FillColor returns the solid fill color of fill i ("" for none).
func (st *Styles) FillColor(i int) string {
	if i < 0 || i >= len(st.fills) {
		return ""
	}
	dec := xml.NewDecoder(bytes.NewReader(st.fills[i]))
	solid := false
	for {
		tok, err := dec.RawToken()
		if err != nil {
			return ""
		}
		if t, ok := tok.(xml.StartElement); ok {
			switch t.Name.Local {
			case "patternFill":
				v, _ := attr(t.Attr, "patternType")
				solid = v == "solid"
			case "fgColor":
				if solid {
					return parseColor(t.Attr).Hex()
				}
			}
		}
	}
}

// BorderAt parses border i.
func (st *Styles) BorderAt(i int) Border {
	if i < 0 || i >= len(st.borders) {
		return Border{}
	}
	return parseBorder(st.borders[i])
}

func parseBorder(raw []byte) Border {
	var b Border
	dec := xml.NewDecoder(bytes.NewReader(raw))
	depth := 0
	var edge *Edge
	var extra strings.Builder
	for {
		before := dec.InputOffset()
		tok, err := dec.RawToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch {
			case depth == 2 && (t.Name.Local == "left" || t.Name.Local == "start"):
				edge = &b.Left
			case depth == 2 && (t.Name.Local == "right" || t.Name.Local == "end"):
				edge = &b.Right
			case depth == 2 && t.Name.Local == "top":
				edge = &b.Top
			case depth == 2 && t.Name.Local == "bottom":
				edge = &b.Bottom
			case depth == 2:
				edge = nil
				end := dec.InputOffset()
				extra.Write(raw[before:end])
				if !strings.HasSuffix(string(raw[before:end]), "/>") {
					d2 := 1
					for d2 > 0 {
						tk, err := dec.RawToken()
						if err != nil {
							break
						}
						switch tk.(type) {
						case xml.StartElement:
							d2++
						case xml.EndElement:
							d2--
						}
					}
					extra.Write(raw[end:dec.InputOffset()])
					depth--
				}
				continue
			}
			if depth == 2 && edge != nil {
				edge.Style, _ = attr(t.Attr, "style")
			}
			if depth == 3 && t.Name.Local == "color" && edge != nil {
				edge.Color = parseColor(t.Attr)
			}
		case xml.EndElement:
			depth--
		}
	}
	b.extra = extra.String()
	return b
}

func (b Border) xml() []byte {
	edge := func(tag string, e Edge) string {
		if e.Style == "" {
			return "<" + tag + "/>"
		}
		s := "<" + tag + ` style="` + e.Style + `">`
		if e.Color != nil {
			s += e.Color.xml("color")
		} else {
			s += `<color auto="1"/>`
		}
		return s + "</" + tag + ">"
	}
	extra := b.extra
	if !strings.Contains(extra, "diagonal") {
		extra += "<diagonal/>"
	}
	return []byte("<border>" + edge("left", b.Left) + edge("right", b.Right) + edge("top", b.Top) + edge("bottom", b.Bottom) + extra + "</border>")
}

// NumFmtCode is the format code of an xf's number format.
func (st *Styles) NumFmtCode(id int, loc *numfmt.Locale) string {
	if c, ok := st.numFmts[id]; ok {
		return c
	}
	if id == 14 && loc != nil {
		return loc.ShortDate
	}
	if c, ok := numfmt.BuiltinCode(id); ok {
		return c
	}
	return "General"
}

// Format returns the compiled number format of an xf (cached per xf and locale tag).
func (st *Styles) Format(xf uint32, loc *numfmt.Locale) *numfmt.Format {
	key := xf << 1
	if loc != nil && loc.Tag == "it" {
		key |= 1
	}
	if f, ok := st.compiled[key]; ok {
		return f
	}
	id := 0
	if int(xf) < len(st.Xfs) {
		id = st.Xfs[xf].NumFmtID
	}
	f := numfmt.Compile(st.NumFmtCode(id, loc))
	st.compiled[key] = f
	return f
}

// StylePatch is a partial change of the format of a cell; nil fields are left as they are.
type StylePatch struct {
	Bold, Italic, Underline, Strike *bool
	FontName                        *string
	FontSize                        *float64
	FontColor                       *string // "#rrggbb", "" for automatic
	Fill                            *string // "#rrggbb", "" for none
	NumFmt                          *string // a format code
	HAlign, VAlign                  *string
	Wrap                            *bool
	Indent                          *int
	Border                          *BorderPatch
}

// BorderPatch sets or clears some edges: Edges holds "left", "right", "top", "bottom", "all", "none".
type BorderPatch struct {
	Edges []string
	Style string // "thin", "medium", "thick", "dashed", "dotted", "double", "hair", "" to clear
	Color string
}

func indexOf(list [][]byte, item []byte) int {
	for i, x := range list {
		if bytes.Equal(x, item) {
			return i
		}
	}
	return -1
}

// Apply returns the index of the xf that is base with the patch applied, adding records as needed.
func (st *Styles) Apply(base uint32, p StylePatch) (uint32, error) {
	if int(base) >= len(st.Xfs) {
		base = 0
	}
	xf := st.Xfs[base]
	if xf.Align != nil {
		a := *xf.Align
		xf.Align = &a
	}
	// font
	if p.Bold != nil || p.Italic != nil || p.Underline != nil || p.Strike != nil || p.FontName != nil || p.FontSize != nil || p.FontColor != nil {
		f := st.FontAt(xf.FontID)
		if p.Bold != nil {
			f.Bold = *p.Bold
		}
		if p.Italic != nil {
			f.Italic = *p.Italic
		}
		if p.Underline != nil {
			f.Underline = *p.Underline
		}
		if p.Strike != nil {
			f.Strike = *p.Strike
		}
		if p.FontName != nil && *p.FontName != "" {
			f.Name = *p.FontName
		}
		if p.FontSize != nil && *p.FontSize > 0 && *p.FontSize < 410 {
			f.Size = *p.FontSize
		}
		if p.FontColor != nil {
			if *p.FontColor == "" {
				f.Color = nil
			} else if c := RGBColor(*p.FontColor); c != nil {
				f.Color = c
			} else {
				return 0, fmt.Errorf("invalid-document: bad color %q", *p.FontColor)
			}
		}
		raw := f.xml()
		i := indexOf(st.fonts, raw)
		if i < 0 {
			st.fonts = append(st.fonts, raw)
			i = len(st.fonts) - 1
		}
		xf.FontID, xf.applyFont = i, true
	}
	if p.Fill != nil {
		if *p.Fill == "" {
			xf.FillID = 0
		} else {
			c := RGBColor(*p.Fill)
			if c == nil {
				return 0, fmt.Errorf("invalid-document: bad color %q", *p.Fill)
			}
			raw := []byte(`<fill><patternFill patternType="solid">` + c.xml("fgColor") + `<bgColor indexed="64"/></patternFill></fill>`)
			i := indexOf(st.fills, raw)
			if i < 0 {
				st.fills = append(st.fills, raw)
				i = len(st.fills) - 1
			}
			xf.FillID = i
		}
		xf.applyFill = true
	}
	if p.Border != nil {
		b := st.BorderAt(xf.BorderID)
		var col *Color
		if p.Border.Color != "" {
			if col = RGBColor(p.Border.Color); col == nil {
				return 0, fmt.Errorf("invalid-document: bad color %q", p.Border.Color)
			}
		}
		set := func(e *Edge) {
			e.Style = p.Border.Style
			e.Color = col
			if e.Style == "" {
				e.Color = nil
			}
		}
		for _, name := range p.Border.Edges {
			switch name {
			case "left":
				set(&b.Left)
			case "right":
				set(&b.Right)
			case "top":
				set(&b.Top)
			case "bottom":
				set(&b.Bottom)
			case "all":
				set(&b.Left)
				set(&b.Right)
				set(&b.Top)
				set(&b.Bottom)
			case "none":
				b.Left, b.Right, b.Top, b.Bottom = Edge{}, Edge{}, Edge{}, Edge{}
			default:
				return 0, fmt.Errorf("invalid-document: unknown border edge %q", name)
			}
		}
		raw := b.xml()
		i := indexOf(st.borders, raw)
		if i < 0 {
			st.borders = append(st.borders, raw)
			i = len(st.borders) - 1
		}
		xf.BorderID, xf.applyBdr = i, true
	}
	if p.NumFmt != nil {
		xf.NumFmtID, xf.applyNum = st.numFmtID(*p.NumFmt), true
	}
	if p.HAlign != nil || p.VAlign != nil || p.Wrap != nil || p.Indent != nil {
		if xf.Align == nil {
			xf.Align = &Align{}
		}
		if p.HAlign != nil {
			xf.Align.H = *p.HAlign
		}
		if p.VAlign != nil {
			xf.Align.V = *p.VAlign
		}
		if p.Wrap != nil {
			xf.Align.Wrap = *p.Wrap
		}
		if p.Indent != nil && *p.Indent >= 0 && *p.Indent <= 250 {
			xf.Align.Indent = *p.Indent
		}
		xf.applyAlign = true
	}
	for i, x := range st.Xfs {
		if xfEqual(x, xf) {
			return uint32(i), nil
		}
	}
	if len(st.Xfs) >= 64000 {
		return 0, fmt.Errorf("too-large: too many cell formats")
	}
	st.Xfs = append(st.Xfs, xf)
	st.dirty = true
	return uint32(len(st.Xfs) - 1), nil //nolint:gosec // bounded by the grid or XLSX limits
}

func xfEqual(a, b Xf) bool {
	if a.NumFmtID != b.NumFmtID || a.FontID != b.FontID || a.FillID != b.FillID || a.BorderID != b.BorderID || a.XfID != b.XfID || a.prot != b.prot {
		return false
	}
	if len(a.attrs) != len(b.attrs) {
		return false
	}
	for i := range a.attrs {
		if a.attrs[i] != b.attrs[i] {
			return false
		}
	}
	if (a.Align == nil) != (b.Align == nil) {
		return false
	}
	if a.Align != nil {
		x, y := *a.Align, *b.Align
		if x.H != y.H || x.V != y.V || x.Wrap != y.Wrap || x.Indent != y.Indent || len(x.extra) != len(y.extra) {
			return false
		}
	}
	return true
}

func (st *Styles) numFmtID(code string) int {
	for id, c := range numfmtBuiltinList() {
		if c == code {
			return id
		}
	}
	for _, id := range st.fmtIDs {
		if st.numFmts[id] == code {
			return id
		}
	}
	next := 164
	for id := range st.numFmts {
		if id >= next {
			next = id + 1
		}
	}
	st.numFmts[next] = code
	st.fmtIDs = append(st.fmtIDs, next)
	st.dirty = true
	return next
}

func numfmtBuiltinList() map[int]string {
	out := map[int]string{}
	for id := 0; id <= 49; id++ {
		if c, ok := numfmt.BuiltinCode(id); ok && id != 14 {
			out[id] = c
		}
	}
	return out
}

func (st *Styles) bytes() []byte {
	count := func(n int) string { return ` count="` + strconv.Itoa(n) + `"` }
	extraAttrs := func(tag string) string {
		c := st.doc.child(tag)
		if c == nil {
			return ""
		}
		var s strings.Builder
		for _, a := range startAttrs(c.raw) {
			if a.Name.Local != "count" || a.Name.Space != "" {
				s.WriteString(rawAttrString(a))
			}
		}
		return s.String()
	}
	if len(st.fmtIDs) > 0 {
		ids := append([]int(nil), st.fmtIDs...)
		var b strings.Builder
		b.WriteString("<numFmts" + count(len(ids)) + extraAttrs("numFmts") + ">")
		for _, id := range ids {
			b.WriteString(`<numFmt numFmtId="` + strconv.Itoa(id) + `" formatCode="` + escAttr(st.numFmts[id]) + `"/>`)
		}
		b.WriteString("</numFmts>")
		st.doc.set("numFmts", []byte(b.String()), styleRank)
	}
	list := func(tag string, items [][]byte) {
		var b bytes.Buffer
		b.WriteString("<" + tag + count(len(items)) + extraAttrs(tag) + ">")
		for _, it := range items {
			b.Write(it)
		}
		b.WriteString("</" + tag + ">")
		st.doc.set(tag, b.Bytes(), styleRank)
	}
	list("fonts", st.fonts)
	list("fills", st.fills)
	list("borders", st.borders)
	var b strings.Builder
	b.WriteString("<cellXfs" + count(len(st.Xfs)) + extraAttrs("cellXfs") + ">")
	for _, x := range st.Xfs {
		b.WriteString(`<xf numFmtId="` + strconv.Itoa(x.NumFmtID) + `" fontId="` + strconv.Itoa(x.FontID) + `" fillId="` + strconv.Itoa(x.FillID) + `" borderId="` + strconv.Itoa(x.BorderID) + `" xfId="` + strconv.Itoa(x.XfID) + `"`)
		if x.applyNum {
			b.WriteString(` applyNumberFormat="1"`)
		}
		if x.applyFont {
			b.WriteString(` applyFont="1"`)
		}
		if x.applyFill {
			b.WriteString(` applyFill="1"`)
		}
		if x.applyBdr {
			b.WriteString(` applyBorder="1"`)
		}
		if x.applyAlign {
			b.WriteString(` applyAlignment="1"`)
		}
		for _, a := range x.attrs {
			b.WriteString(rawAttrString(a))
		}
		if x.Align == nil && x.prot == "" {
			b.WriteString("/>")
			continue
		}
		b.WriteString(">")
		if a := x.Align; a != nil {
			b.WriteString("<alignment")
			if a.H != "" {
				b.WriteString(` horizontal="` + a.H + `"`)
			}
			if a.V != "" {
				b.WriteString(` vertical="` + a.V + `"`)
			}
			if a.Wrap {
				b.WriteString(` wrapText="1"`)
			}
			if a.Indent > 0 {
				b.WriteString(` indent="` + strconv.Itoa(a.Indent) + `"`)
			}
			for _, e := range a.extra {
				b.WriteString(rawAttrString(e))
			}
			b.WriteString("/>")
		}
		b.WriteString(x.prot)
		b.WriteString("</xf>")
	}
	b.WriteString("</cellXfs>")
	st.doc.set("cellXfs", []byte(b.String()), styleRank)
	return st.doc.bytes()
}
