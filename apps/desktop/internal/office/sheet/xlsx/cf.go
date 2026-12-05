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

// CFVO is a threshold of a color scale, a data bar or an icon set (ECMA-376 §18.3.1.11).
type CFVO struct {
	Type string // num, percent, percentile, formula, min, max, autoMin, autoMax
	Val  string
	// NotGTE is the file's gte="0": the icon starts above the threshold, not at it.
	NotGTE bool
}

// CFRule is a conditional formatting rule (§18.3.1.10). Only what the evaluator needs is a field; a
// rule keeps the raw XML of its extension list (the x14 part of a data bar, ...) in Ext so that a
// rewrite does not lose it.
type CFRule struct {
	Type       string
	Operator   string
	Text       string
	TimePeriod string
	Priority   int
	DxfID      int // -1 for none
	StopIfTrue bool
	Rank       int
	Percent    bool
	Bottom     bool
	// Below is the file's aboveAverage="0"; EqualAverage includes the average itself; StdDev is
	// the number of standard deviations (0: none).
	Below        bool
	EqualAverage bool
	StdDev       int
	Formulas     []string
	Cfvo         []CFVO
	Colors       []*Color // colorScale colors; the data bar color (one)
	HideValue    bool     // showValue="0"
	MinLength    int      // data bar, percent of the cell width (default 10)
	MaxLength    int      // (default 90)
	IconSet      string
	Reverse      bool
	Ext          []byte
	Extra        []xml.Attr
}

// CFBlock is one conditionalFormatting element: the cells and the rules that apply to them.
type CFBlock struct {
	Ranges []Rect
	Rules  []CFRule
	Extra  []xml.Attr // pivot="1"
	// Dirty makes SetCFBlocks write the block from the model; otherwise the original XML is kept.
	Dirty bool
	raw   []byte
}

// Rule types of the model.
var CFTypes = []string{"cellIs", "expression", "top10", "aboveAverage", "duplicateValues", "uniqueValues", "containsText", "notContainsText",
	"beginsWith", "endsWith", "containsBlanks", "notContainsBlanks", "containsErrors", "notContainsErrors", "timePeriod", "colorScale", "dataBar", "iconSet"}

// MaxCFBlocks caps what a sheet may hold.
const MaxCFBlocks = 20000

func parseCFBlock(raw []byte) (CFBlock, error) {
	b := CFBlock{raw: raw}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var rule *CFRule
	var inScale, inBar, inIcon bool
	var where string
	var text strings.Builder
	extStart := int64(-1)
	extDepth := 0
	for {
		before := dec.InputOffset()
		tok, err := dec.RawToken()
		if errors.Is(err, io.EOF) {
			return b, nil
		}
		if err != nil {
			return b, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if extStart >= 0 {
				extDepth++
				continue
			}
			switch t.Name.Local {
			case "conditionalFormatting":
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "sqref":
						b.Ranges = ParseRanges(a.Value)
					default:
						b.Extra = append(b.Extra, a)
					}
				}
			case "cfRule":
				if len(b.Rules) >= MaxCFBlocks {
					return b, fmt.Errorf("too-large: too many conditional formatting rules")
				}
				r := CFRule{DxfID: -1, MinLength: 10, MaxLength: 90}
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "type":
						r.Type = a.Value
					case "operator":
						r.Operator = a.Value
					case "text":
						r.Text = a.Value
					case "timePeriod":
						r.TimePeriod = a.Value
					case "priority":
						r.Priority, _ = strconv.Atoi(a.Value)
					case "dxfId":
						r.DxfID, _ = strconv.Atoi(a.Value)
					case "stopIfTrue":
						r.StopIfTrue = a.Value == "1" || a.Value == "true"
					case "rank":
						r.Rank, _ = strconv.Atoi(a.Value)
					case "percent":
						r.Percent = a.Value == "1" || a.Value == "true"
					case "bottom":
						r.Bottom = a.Value == "1" || a.Value == "true"
					case "aboveAverage":
						r.Below = a.Value == "0" || a.Value == "false"
					case "equalAverage":
						r.EqualAverage = a.Value == "1" || a.Value == "true"
					case "stdDev":
						r.StdDev, _ = strconv.Atoi(a.Value)
					default:
						r.Extra = append(r.Extra, a)
					}
				}
				rule = &r
			case "formula":
				where = "formula"
				text.Reset()
			case "colorScale":
				inScale = true
			case "dataBar":
				inBar = true
				if rule != nil {
					for _, a := range t.Attr {
						switch a.Name.Local {
						case "minLength":
							rule.MinLength, _ = strconv.Atoi(a.Value)
						case "maxLength":
							rule.MaxLength, _ = strconv.Atoi(a.Value)
						case "showValue":
							rule.HideValue = a.Value == "0" || a.Value == "false"
						}
					}
				}
			case "iconSet":
				inIcon = true
				if rule != nil {
					rule.IconSet = "3TrafficLights1"
					for _, a := range t.Attr {
						switch a.Name.Local {
						case "iconSet":
							rule.IconSet = a.Value
						case "showValue":
							rule.HideValue = a.Value == "0" || a.Value == "false"
						case "reverse":
							rule.Reverse = a.Value == "1" || a.Value == "true"
						}
					}
				}
			case "cfvo":
				if rule != nil && (inScale || inBar || inIcon) {
					v := CFVO{NotGTE: false}
					for _, a := range t.Attr {
						switch a.Name.Local {
						case "type":
							v.Type = a.Value
						case "val":
							v.Val = a.Value
						case "gte":
							v.NotGTE = a.Value == "0" || a.Value == "false"
						}
					}
					rule.Cfvo = append(rule.Cfvo, v)
				}
			case "color":
				if rule != nil && (inScale || inBar) {
					rule.Colors = append(rule.Colors, parseColor(t.Attr))
				}
			case "extLst":
				if rule != nil {
					extStart, extDepth = before, 1
				}
			}
		case xml.CharData:
			if where == "formula" {
				text.Write(t)
			}
		case xml.EndElement:
			if extStart >= 0 {
				extDepth--
				if extDepth == 0 && rule != nil {
					rule.Ext = append([]byte(nil), raw[extStart:dec.InputOffset()]...)
					extStart = -1
				}
				continue
			}
			switch t.Name.Local {
			case "formula":
				if rule != nil {
					rule.Formulas = append(rule.Formulas, text.String())
				}
				where = ""
			case "colorScale":
				inScale = false
			case "dataBar":
				inBar = false
			case "iconSet":
				inIcon = false
			case "cfRule":
				if rule != nil {
					b.Rules = append(b.Rules, *rule)
					rule = nil
				}
			}
		}
	}
}

func (r CFRule) xml() []byte {
	var b bytes.Buffer
	b.WriteString("<cfRule type=\"" + r.Type + "\"")
	if r.DxfID >= 0 {
		b.WriteString(" dxfId=\"" + strconv.Itoa(r.DxfID) + "\"")
	}
	b.WriteString(" priority=\"" + strconv.Itoa(r.Priority) + "\"")
	flag := func(name string, on bool) {
		if on {
			b.WriteString(" " + name + "=\"1\"")
		}
	}
	flag("stopIfTrue", r.StopIfTrue)
	flag("percent", r.Percent)
	flag("bottom", r.Bottom)
	if r.Type == "aboveAverage" && r.Below {
		b.WriteString(" aboveAverage=\"0\"")
	}
	flag("equalAverage", r.EqualAverage)
	if r.Operator != "" {
		b.WriteString(" operator=\"" + escAttr(r.Operator) + "\"")
	}
	if r.Text != "" {
		b.WriteString(" text=\"" + escAttr(r.Text) + "\"")
	}
	if r.TimePeriod != "" {
		b.WriteString(" timePeriod=\"" + escAttr(r.TimePeriod) + "\"")
	}
	if r.Type == "top10" {
		b.WriteString(" rank=\"" + strconv.Itoa(r.Rank) + "\"")
	}
	if r.StdDev != 0 {
		b.WriteString(" stdDev=\"" + strconv.Itoa(r.StdDev) + "\"")
	}
	for _, a := range r.Extra {
		b.WriteString(rawAttrString(a))
	}
	b.WriteByte('>')
	for _, f := range r.Formulas {
		b.WriteString("<formula>" + escapeXText(f) + "</formula>")
	}
	cfvos := func() {
		for _, v := range r.Cfvo {
			b.WriteString("<cfvo type=\"" + escAttr(v.Type) + "\"")
			if v.Val != "" {
				b.WriteString(" val=\"" + escAttr(v.Val) + "\"")
			}
			if v.NotGTE {
				b.WriteString(" gte=\"0\"")
			}
			b.WriteString("/>")
		}
	}
	switch r.Type {
	case "colorScale":
		b.WriteString("<colorScale>")
		cfvos()
		for _, c := range r.Colors {
			b.WriteString(c.xml("color"))
		}
		b.WriteString("</colorScale>")
	case "dataBar":
		b.WriteString("<dataBar")
		if r.MinLength != 10 {
			b.WriteString(" minLength=\"" + strconv.Itoa(r.MinLength) + "\"")
		}
		if r.MaxLength != 90 {
			b.WriteString(" maxLength=\"" + strconv.Itoa(r.MaxLength) + "\"")
		}
		if r.HideValue {
			b.WriteString(" showValue=\"0\"")
		}
		b.WriteByte('>')
		cfvos()
		for _, c := range r.Colors {
			b.WriteString(c.xml("color"))
		}
		b.WriteString("</dataBar>")
	case "iconSet":
		b.WriteString("<iconSet iconSet=\"" + escAttr(r.IconSet) + "\"")
		if r.HideValue {
			b.WriteString(" showValue=\"0\"")
		}
		flag("reverse", r.Reverse)
		b.WriteByte('>')
		cfvos()
		b.WriteString("</iconSet>")
	}
	b.Write(r.Ext)
	b.WriteString("</cfRule>")
	return b.Bytes()
}

func (b CFBlock) xml() []byte {
	var out bytes.Buffer
	out.WriteString("<conditionalFormatting")
	for _, a := range b.Extra {
		out.WriteString(rawAttrString(a))
	}
	out.WriteString(" sqref=\"" + RangesString(b.Ranges) + "\">")
	for _, r := range b.Rules {
		out.Write(r.xml())
	}
	out.WriteString("</conditionalFormatting>")
	return out.Bytes()
}

// CFBlocks reads the conditional formatting of the sheet in document order. The result is shared with
// a cache: use CopyCFBlocks before changing it.
func (s *Sheet) CFBlocks() []CFBlock {
	var sig []cfSig
	for _, c := range s.doc.childrenOf("conditionalFormatting") {
		if len(c.raw) > 0 {
			sig = append(sig, cfSig{&c.raw[0], len(c.raw)})
		}
	}
	if len(sig) == 0 {
		return nil
	}
	if s.cfCache.val != nil && sameSig(s.cfCache.sig, sig) {
		return s.cfCache.val
	}
	var out []CFBlock
	for _, c := range s.doc.childrenOf("conditionalFormatting") {
		if len(out) >= MaxCFBlocks {
			break
		}
		if blk, err := parseCFBlock(c.raw); err == nil {
			out = append(out, blk)
		}
	}
	s.cfCache.sig, s.cfCache.val = sig, out
	return out
}

type cfSig struct {
	p *byte
	n int
}

func sameSig(a, b []cfSig) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (d *rawDoc) childrenOf(name string) []*rawChild {
	if d == nil {
		return nil
	}
	var out []*rawChild
	for _, c := range d.children {
		if c.name == name {
			out = append(out, c)
		}
	}
	return out
}

// CopyCFBlocks is CFBlocks with nothing shared: the blocks and their rules can be edited.
func (s *Sheet) CopyCFBlocks() []CFBlock {
	src := s.CFBlocks()
	out := make([]CFBlock, len(src))
	for i, b := range src {
		nb := b
		nb.Ranges = append([]Rect(nil), b.Ranges...)
		nb.Rules = make([]CFRule, len(b.Rules))
		for j, r := range b.Rules {
			nr := r
			nr.Formulas = append([]string(nil), r.Formulas...)
			nr.Cfvo = append([]CFVO(nil), r.Cfvo...)
			nr.Colors = append([]*Color(nil), r.Colors...)
			nb.Rules[j] = nr
		}
		out[i] = nb
	}
	return out
}

// SetCFBlocks writes the blocks (those with no ranges or rules are dropped). A block that is not Dirty
// keeps its original XML.
func (s *Sheet) SetCFBlocks(blocks []CFBlock) {
	var raws [][]byte
	for _, b := range blocks {
		if len(b.Ranges) == 0 || len(b.Rules) == 0 {
			continue
		}
		if !b.Dirty && b.raw != nil {
			raws = append(raws, b.raw)
		} else {
			raws = append(raws, b.xml())
		}
	}
	s.SetRawChildren("conditionalFormatting", raws)
}

// UnsupportedCF counts the conditional formatting rules of the extension list (x14) the model does not
// read: they stay in the part and are never evaluated.
func (s *Sheet) UnsupportedCF() int {
	return len(extCFRuleRe.FindAll(s.rawFirst("extLst"), -1))
}

var extCFRuleRe = regexp.MustCompile(`<(?:\w+:)?cfRule[\s>]`)

// Dxf is the format of a conditional formatting rule or a table style element.
type Dxf struct {
	FontColor string // "#rrggbb"
	Fill      string
	Bold      bool
	Italic    bool
	Underline bool
	Strike    bool
	NumFmt    string
}

// Dxf reads differential format i of the workbook (zero value if absent).
func (st *Styles) Dxf(i int) Dxf {
	var d Dxf
	c := st.doc.child("dxfs")
	if c == nil || i < 0 {
		return d
	}
	sub, err := splitDoc(c.raw)
	if err != nil || i >= len(sub.children) {
		return d
	}
	dec := xml.NewDecoder(bytes.NewReader(sub.children[i].raw))
	depth := 0
	section := ""
	for {
		tok, err := dec.RawToken()
		if err != nil {
			return d
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth == 2 {
				section = t.Name.Local
				if section == "numFmt" {
					d.NumFmt, _ = attr(t.Attr, "formatCode")
				}
			}
			on := func() bool { v, ok := attr(t.Attr, "val"); return !ok || (v != "0" && v != "false") }
			switch {
			case depth == 3 && section == "font":
				switch t.Name.Local {
				case "b":
					d.Bold = on()
				case "i":
					d.Italic = on()
				case "strike":
					d.Strike = on()
				case "u":
					v, _ := attr(t.Attr, "val")
					d.Underline = v != "none"
				case "color":
					d.FontColor = parseColor(t.Attr).Hex()
				}
			case depth == 3 && section == "fill":
				// the pattern's own children are at depth 4
			case depth == 4 && section == "fill":
				switch t.Name.Local {
				case "bgColor":
					if h := parseColor(t.Attr).Hex(); h != "" {
						d.Fill = h
					}
				case "fgColor":
					if d.Fill == "" {
						d.Fill = parseColor(t.Attr).Hex()
					}
				}
			}
		case xml.EndElement:
			depth--
		}
	}
}

// AddDxf appends a differential format and returns its index.
func (st *Styles) AddDxf(d Dxf) int {
	var b bytes.Buffer
	b.WriteString("<dxf>")
	if d.Bold || d.Italic || d.Underline || d.Strike || d.FontColor != "" {
		b.WriteString("<font>")
		if d.Bold {
			b.WriteString("<b/>")
		}
		if d.Italic {
			b.WriteString("<i/>")
		}
		if d.Strike {
			b.WriteString("<strike/>")
		}
		if d.Underline {
			b.WriteString("<u/>")
		}
		if c := RGBColor(d.FontColor); c != nil {
			b.WriteString(c.xml("color"))
		}
		b.WriteString("</font>")
	}
	if d.NumFmt != "" {
		b.WriteString("<numFmt numFmtId=\"" + strconv.Itoa(st.numFmtID(d.NumFmt)) + "\" formatCode=\"" + escAttr(d.NumFmt) + "\"/>")
	}
	if c := RGBColor(d.Fill); c != nil {
		b.WriteString("<fill><patternFill patternType=\"solid\">" + c.xml("fgColor") + c.xml("bgColor") + "</patternFill></fill>")
	}
	b.WriteString("</dxf>")
	var sub *rawDoc
	if c := st.doc.child("dxfs"); c != nil {
		sub, _ = splitDoc(c.raw)
	}
	if sub == nil {
		sub = &rawDoc{rootStart: []byte("<dxfs count=\"0\">"), rootName: "dxfs", tail: []byte("</dxfs>")}
	}
	if len(sub.rootStart) > 1 && sub.rootStart[len(sub.rootStart)-2] == '/' {
		sub.rootStart = []byte("<dxfs count=\"0\">")
		sub.tail = []byte("</dxfs>")
	}
	sub.children = append(sub.children, &rawChild{name: "dxf", raw: b.Bytes()})
	n := len(sub.children)
	if countAttr.Match(sub.rootStart) {
		sub.rootStart = countAttr.ReplaceAll(sub.rootStart, []byte(" count=\""+strconv.Itoa(n)+"\""))
	} else {
		sub.rootStart = append(append(append([]byte(nil), sub.rootStart[:len(sub.rootStart)-1]...), []byte(" count=\""+strconv.Itoa(n)+"\"")...), '>')
	}
	st.doc.set("dxfs", sub.bytes(), styleRank)
	st.dirty = true
	return n - 1
}
