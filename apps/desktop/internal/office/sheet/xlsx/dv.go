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

// Validation is one data validation rule of a sheet (ECMA-376 §18.3.1.32): the ranges it covers
// and what a cell may hold. Rules in the extension list (x14) are not modelled: they stay in the
// part and are counted by UnsupportedValidations.
type Validation struct {
	Ranges   []Rect
	Type     string // list, whole, decimal, date, time, textLength, custom
	Operator string // between (default), notBetween, equal, notEqual, greaterThan, lessThan, greaterThanOrEqual, lessThanOrEqual
	// Formula1 and Formula2 are the formulas as the file spells them, without "=": a list literal
	// keeps its quotes ("Yes,No").
	Formula1, Formula2 string
	AllowBlank         bool
	// HideDropDown is the file's showDropDown, which means that the arrow is NOT shown.
	HideDropDown     bool
	ShowInputMessage bool
	ShowErrorMessage bool
	ErrorStyle       string // stop (default), warning, information
	ErrorTitle       string
	Error            string
	PromptTitle      string
	Prompt           string
	Extra            []xml.Attr // attributes the model does not know (imeMode, ...)
}

// ValidationTypes and ValidationOperators are what the model accepts.
var (
	ValidationTypes     = []string{"list", "whole", "decimal", "date", "time", "textLength", "custom"}
	ValidationOperators = []string{"between", "notBetween", "equal", "notEqual", "greaterThan", "lessThan", "greaterThanOrEqual", "lessThanOrEqual"}
)

// MaxValidations caps the rules read from a sheet.
const MaxValidations = 20000

// ParseRanges reads a space-separated list of ranges (an sqref).
func ParseRanges(list string) []Rect {
	var out []Rect
	for _, tok := range strings.Fields(list) {
		if r, ok := ParseRange(tok); ok {
			out = append(out, r)
		}
	}
	return out
}

// RangesString writes a list of ranges as an sqref.
func RangesString(rs []Rect) string {
	parts := make([]string, len(rs))
	for i, r := range rs {
		parts[i] = RangeString(r)
	}
	return strings.Join(parts, " ")
}

// Validations reads the data validation rules of the sheet. The result is shared with a cache: do not
// modify it.
func (s *Sheet) Validations() []Validation {
	raw := s.rawFirst("dataValidations")
	if len(raw) == 0 {
		return nil
	}
	if s.dvCache.src != nil && len(s.dvCache.src) == len(raw) && &s.dvCache.src[0] == &raw[0] {
		return s.dvCache.val
	}
	v, _ := parseValidations(raw)
	s.dvCache.src, s.dvCache.val = raw, v
	return v
}

func parseValidations(raw []byte) ([]Validation, error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var out []Validation
	var cur *Validation
	var where string
	var text strings.Builder
	for {
		tok, err := dec.RawToken()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "dataValidation":
				if len(out) >= MaxValidations {
					return out, fmt.Errorf("too-large: more than %d data validations", MaxValidations)
				}
				v := Validation{Type: "", ErrorStyle: "", AllowBlank: attrBool(t.Attr, "allowBlank"), HideDropDown: attrBool(t.Attr, "showDropDown"),
					ShowInputMessage: attrBool(t.Attr, "showInputMessage"), ShowErrorMessage: attrBool(t.Attr, "showErrorMessage")}
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "type":
						v.Type = a.Value
					case "operator":
						v.Operator = a.Value
					case "errorStyle":
						v.ErrorStyle = a.Value
					case "errorTitle":
						v.ErrorTitle = a.Value
					case "error":
						v.Error = a.Value
					case "promptTitle":
						v.PromptTitle = a.Value
					case "prompt":
						v.Prompt = a.Value
					case "sqref":
						v.Ranges = ParseRanges(a.Value)
					case "allowBlank", "showDropDown", "showInputMessage", "showErrorMessage":
					default:
						v.Extra = append(v.Extra, a)
					}
				}
				cur = &v
			case "formula1", "formula2":
				where = t.Name.Local
				text.Reset()
			}
		case xml.CharData:
			if where != "" {
				text.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "formula1":
				if cur != nil {
					cur.Formula1 = text.String()
				}
				where = ""
			case "formula2":
				if cur != nil {
					cur.Formula2 = text.String()
				}
				where = ""
			case "dataValidation":
				if cur != nil {
					out = append(out, *cur)
					cur = nil
				}
			}
		}
	}
}

func (v Validation) xml() []byte {
	var b bytes.Buffer
	b.WriteString("<dataValidation")
	if v.Type != "" && v.Type != "none" {
		b.WriteString(" type=\"" + v.Type + "\"")
	}
	if v.ErrorStyle != "" && v.ErrorStyle != "stop" {
		b.WriteString(" errorStyle=\"" + v.ErrorStyle + "\"")
	}
	if v.Operator != "" && v.Operator != "between" {
		b.WriteString(" operator=\"" + v.Operator + "\"")
	}
	flag := func(name string, on bool) {
		if on {
			b.WriteString(" " + name + "=\"1\"")
		}
	}
	flag("allowBlank", v.AllowBlank)
	flag("showDropDown", v.HideDropDown)
	flag("showInputMessage", v.ShowInputMessage)
	flag("showErrorMessage", v.ShowErrorMessage)
	str := func(name, val string) {
		if val != "" {
			b.WriteString(" " + name + "=\"" + escAttr(val) + "\"")
		}
	}
	str("errorTitle", v.ErrorTitle)
	str("error", v.Error)
	str("promptTitle", v.PromptTitle)
	str("prompt", v.Prompt)
	for _, a := range v.Extra {
		b.WriteString(rawAttrString(a))
	}
	b.WriteString(" sqref=\"" + RangesString(v.Ranges) + "\">")
	if v.Formula1 != "" {
		b.WriteString("<formula1>" + escapeXText(v.Formula1) + "</formula1>")
	}
	if v.Formula2 != "" {
		b.WriteString("<formula2>" + escapeXText(v.Formula2) + "</formula2>")
	}
	b.WriteString("</dataValidation>")
	return b.Bytes()
}

// SetValidations writes the rules as the dataValidations element (none removes it); the attributes of
// the existing element (disablePrompts, xWindow...) are kept.
func (s *Sheet) SetValidations(vs []Validation) {
	var kept []Validation
	for _, v := range vs {
		if len(v.Ranges) > 0 {
			kept = append(kept, v)
		}
	}
	if len(kept) == 0 {
		s.SetRawChildren("dataValidations", nil)
		return
	}
	root := "<dataValidations"
	if old := s.rawFirst("dataValidations"); old != nil {
		for _, a := range startAttrs(old) {
			if a.Name.Local != "count" {
				root += rawAttrString(a)
			}
		}
	}
	var b bytes.Buffer
	b.WriteString(root + " count=\"" + strconv.Itoa(len(kept)) + "\">")
	for _, v := range kept {
		b.Write(v.xml())
	}
	b.WriteString("</dataValidations>")
	s.SetRawChildren("dataValidations", [][]byte{b.Bytes()})
}

// UnsupportedValidations counts the x14 data validations of the extension list (kept untouched).
func (s *Sheet) UnsupportedValidations() int {
	return len(extDataValidationRe.FindAll(s.rawFirst("extLst"), -1))
}

var extDataValidationRe = regexp.MustCompile(`<(?:\w+:)?dataValidation[\s>]`)

// SubtractRect returns what is left of r after cutting out cut (up to four rectangles).
func SubtractRect(r, cut Rect) []Rect {
	if !r.Intersects(cut) {
		return []Rect{r}
	}
	var out []Rect
	if cut.R1 > r.R1 {
		out = append(out, Rect{r.R1, r.C1, cut.R1 - 1, r.C2})
	}
	if cut.R2 < r.R2 {
		out = append(out, Rect{cut.R2 + 1, r.C1, r.R2, r.C2})
	}
	r1, r2 := max(r.R1, cut.R1), min(r.R2, cut.R2)
	if cut.C1 > r.C1 {
		out = append(out, Rect{r1, r.C1, r2, cut.C1 - 1})
	}
	if cut.C2 < r.C2 {
		out = append(out, Rect{r1, cut.C2 + 1, r2, r.C2})
	}
	return out
}

// Subtract removes the area of cut from every range of the list.
func Subtract(rs []Rect, cut Rect) []Rect {
	var out []Rect
	for _, r := range rs {
		out = append(out, SubtractRect(r, cut)...)
	}
	return out
}
