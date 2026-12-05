package docx

import (
	"math"
	"regexp"
	"strconv"
)

// Modelled paragraph and run properties shared by the reader, the writer and the styles (schema.md).

const (
	maxTwips     = 31680
	maxTabStops  = 256
	maxTabPos    = 1_000_000
	maxBorderSz  = 255
	maxBorderSpc = 31
)

var patternRe = regexp.MustCompile(`^[A-Za-z]{1,40}$`)

var tabAligns = map[string]bool{"left": true, "center": true, "right": true, "decimal": true, "bar": true, "clear": true}
var tabLeaders = map[string]bool{"none": true, "dot": true, "hyphen": true, "underscore": true, "heavy": true, "middleDot": true}
var borderSides = []string{"top", "left", "bottom", "right", "between", "bar"}

// numAny reads a number from an attribute value that came from the reader (int) or from JSON (float64).
func numAny(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return 0, false
		}
		return x, true
	case int:
		return float64(x), true
	}
	return 0, false
}

// intIn reads an integer attribute in [lo, hi].
func intIn(v any, lo, hi int) (int, bool) {
	f, ok := numAny(v)
	if !ok || f < float64(lo) || f > float64(hi) {
		return 0, false
	}
	return int(math.Round(f)), true
}

func isColorOrAuto(s string) bool { return s == "auto" || isHexColor(s) }

// parseSpacing models w:spacing when it only has before, after, line and lineRule.
func parseSpacing(c *xnode) (map[string]any, bool) {
	if len(c.Kids) > 0 || extraAttrs(c, "before", "after", "line", "lineRule") {
		return nil, false
	}
	out := map[string]any{}
	for _, k := range []string{"before", "after", "line"} {
		if v, ok := c.wattr(k); ok {
			n, ok := atoiStrict(v)
			if !ok || n < 0 || n > maxTwips {
				return nil, false
			}
			out[k] = n
		}
	}
	if v, ok := c.wattr("lineRule"); ok {
		switch v {
		case "auto", "exact", "atLeast":
			out["lineRule"] = v
		default:
			return nil, false
		}
	}
	return out, len(out) > 0
}

// parseFlag models a toggle property that is on (no val, or a true one).
func parseFlag(c *xnode) bool {
	if len(c.Kids) > 0 || extraAttrs(c, "val") {
		return false
	}
	v, has := c.wattr("val")
	return !has || isTrue(v)
}

func parseTabs(c *xnode) ([]any, bool) {
	if extraAttrs(c) || len(c.Kids) == 0 {
		return nil, false
	}
	var out []any
	for _, k := range c.Kids {
		if k.isText() || !k.is(nsW, "tab") || len(k.Kids) > 0 || extraAttrs(k, "val", "pos", "leader") {
			return nil, false
		}
		val, _ := k.wattr("val")
		if !tabAligns[val] {
			return nil, false
		}
		pv, ok := k.wattr("pos")
		pos, ok2 := atoiStrict(pv)
		if !ok || !ok2 || pos < 0 || pos > maxTabPos {
			return nil, false
		}
		t := map[string]any{"pos": pos, "align": val}
		if l, has := k.wattr("leader"); has {
			if !tabLeaders[l] {
				return nil, false
			}
			if l != "none" {
				t["leader"] = l
			}
		}
		out = append(out, t)
		if len(out) > maxTabStops {
			return nil, false
		}
	}
	return out, true
}

func parseBorders(c *xnode) (map[string]any, bool) {
	if extraAttrs(c) || len(c.Kids) == 0 {
		return nil, false
	}
	out := map[string]any{}
	for _, k := range c.Kids {
		if k.isText() || k.NS != nsW || len(k.Kids) > 0 || extraAttrs(k, "val", "sz", "space", "color") {
			return nil, false
		}
		known := false
		for _, s := range borderSides {
			if k.Local == s {
				known = true
			}
		}
		if _, dup := out[k.Local]; !known || dup {
			return nil, false
		}
		val, _ := k.wattr("val")
		if !patternRe.MatchString(val) {
			return nil, false
		}
		b := map[string]any{"style": val}
		if v, ok := k.wattr("sz"); ok {
			n, ok := atoiStrict(v)
			if !ok || n < 0 || n > maxBorderSz {
				return nil, false
			}
			b["size"] = n
		}
		if v, ok := k.wattr("space"); ok {
			n, ok := atoiStrict(v)
			if !ok || n < 0 || n > maxBorderSpc {
				return nil, false
			}
			b["space"] = n
		}
		if v, ok := k.wattr("color"); ok {
			if !isColorOrAuto(v) {
				return nil, false
			}
			if v != "auto" {
				v = upperHex(v)
			}
			b["color"] = v
		}
		out[k.Local] = b
	}
	return out, true
}

func upperHex(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'f' {
			b[i] = c - 32
		}
	}
	return string(b)
}

func parseShading(c *xnode) (map[string]any, bool) {
	if len(c.Kids) > 0 || extraAttrs(c, "val", "color", "fill") {
		return nil, false
	}
	val, _ := c.wattr("val")
	if !patternRe.MatchString(val) {
		return nil, false
	}
	out := map[string]any{"pattern": val}
	for _, k := range []string{"color", "fill"} {
		if v, ok := c.wattr(k); ok {
			if !isColorOrAuto(v) {
				return nil, false
			}
			if v != "auto" {
				v = upperHex(v)
			}
			out[k] = v
		}
	}
	return out, true
}

// pPrAttrs is the map of the modelled paragraph attributes (what a node and a style carry).
func (pp pprops) attrMap() map[string]any {
	out := map[string]any{}
	if pp.align != "" {
		out["align"] = pp.align
	}
	if pp.indent != nil {
		out["indent"] = pp.indent
	}
	for k, v := range pp.extra {
		out[k] = v
	}
	return out
}

// styleRest is the children of a style's w:pPr the model does not own: the ones parsePPr left over
// plus numbering and style references, which a style keeps as they are.
func (pp pprops) styleRest() []*xnode {
	rest := append([]*xnode(nil), pp.rest...)
	if pp.numNode != nil {
		rest = append(rest, pp.numNode)
	}
	if pp.styleNode != nil {
		rest = append(rest, pp.styleNode)
	}
	return rest
}

// buildPPr makes the pPr children for the modelled attributes. wrote names the elements written
// (their local names), so that an unknown variant of the same element kept elsewhere is dropped.
func buildPPr(b builder, attrs map[string]any) (kids []ranked, wrote map[string]bool) {
	wrote = map[string]bool{}
	add := func(x *xnode) {
		kids = append(kids, ranked{pPrRank.of(x), x})
		wrote[x.Local] = true
	}
	attr := func(x *xnode, k string, v int) {
		x.Attr = append(x.Attr, xattr{Prefix: b.apfx, Local: k, NS: nsW, Value: strconv.Itoa(v)})
	}
	if ind, ok := attrs["indent"].(map[string]any); ok {
		x := b.el("ind")
		_, hanging := ind["hanging"]
		for _, k := range []string{"left", "right", "firstLine", "hanging"} {
			if k == "firstLine" && hanging {
				continue
			}
			if v, ok := intIn(ind[k], 0, maxTwips); ok {
				attr(x, k, v)
			}
		}
		if len(x.Attr) > 0 {
			add(x)
		}
	}
	if a, _ := attrs["align"].(string); a != "" {
		if v := map[string]string{"left": "left", "center": "center", "right": "right", "justify": "both"}[a]; v != "" {
			add(b.el("jc", "val", v))
		}
	}
	if sp, ok := attrs["spacing"].(map[string]any); ok {
		x := b.el("spacing")
		for _, k := range []string{"before", "after", "line"} {
			if v, ok := intIn(sp[k], 0, maxTwips); ok {
				attr(x, k, v)
			}
		}
		if r, _ := sp["lineRule"].(string); r == "auto" || r == "exact" || r == "atLeast" {
			x.Attr = append(x.Attr, xattr{Prefix: b.apfx, Local: "lineRule", NS: nsW, Value: r})
		}
		if len(x.Attr) > 0 {
			add(x)
		}
	}
	for _, k := range []string{"keepNext", "keepLines", "pageBreakBefore"} {
		if v, _ := attrs[k].(bool); v {
			add(b.el(k))
		}
	}
	if tabs, ok := attrs["tabs"].([]any); ok {
		x := b.el("tabs")
		for _, t := range tabs {
			m, ok := t.(map[string]any)
			if !ok || len(x.Kids) >= maxTabStops {
				continue
			}
			al, _ := m["align"].(string)
			pos, ok := intIn(m["pos"], 0, maxTabPos)
			if !tabAligns[al] || !ok {
				continue
			}
			tab := b.el("tab", "val", al)
			if l, _ := m["leader"].(string); l != "" && l != "none" && tabLeaders[l] {
				tab.Attr = append(tab.Attr, xattr{Prefix: b.apfx, Local: "leader", NS: nsW, Value: l})
			}
			attr(tab, "pos", pos)
			x.Kids = append(x.Kids, tab)
		}
		if len(x.Kids) > 0 {
			add(x)
		}
	}
	if bd, ok := attrs["borders"].(map[string]any); ok {
		x := b.el("pBdr")
		for _, side := range borderSides {
			m, ok := bd[side].(map[string]any)
			if !ok {
				continue
			}
			st, _ := m["style"].(string)
			if !patternRe.MatchString(st) {
				continue
			}
			e := b.el(side, "val", st)
			if v, ok := intIn(m["size"], 0, maxBorderSz); ok {
				attr(e, "sz", v)
			}
			if v, ok := intIn(m["space"], 0, maxBorderSpc); ok {
				attr(e, "space", v)
			}
			if c, _ := m["color"].(string); isColorOrAuto(c) {
				e.Attr = append(e.Attr, xattr{Prefix: b.apfx, Local: "color", NS: nsW, Value: upperIfHex(c)})
			}
			x.Kids = append(x.Kids, e)
		}
		if len(x.Kids) > 0 {
			add(x)
		}
	}
	if sh, ok := attrs["shading"].(map[string]any); ok {
		p, _ := sh["pattern"].(string)
		if patternRe.MatchString(p) {
			x := b.el("shd", "val", p)
			for _, k := range []string{"color", "fill"} {
				if c, _ := sh[k].(string); isColorOrAuto(c) {
					x.Attr = append(x.Attr, xattr{Prefix: b.apfx, Local: k, NS: nsW, Value: upperIfHex(c)})
				}
			}
			add(x)
		}
	}
	return kids, wrote
}

func upperIfHex(s string) string {
	if s == "auto" {
		return s
	}
	return upperHex(s)
}

// parseRPr is the strict reading of a style's w:rPr: a property becomes a key of the map only when
// the engine can write it back exactly; the rest is returned for the style to keep.
func parseRPr(rpr *xnode) (map[string]any, []*xnode) {
	out := map[string]any{}
	var rest []*xnode
	if rpr == nil {
		return out, nil
	}
	for _, c := range rpr.elems() {
		key, val, ok := "", any(nil), false
		if c.NS == nsW {
			switch c.Local {
			case "b", "i", "strike":
				if parseFlag(c) {
					key, val, ok = map[string]string{"b": "bold", "i": "italic", "strike": "strike"}[c.Local], true, true
				}
			case "u":
				if v := c.wval(); validUnderline[v] && len(c.Kids) == 0 && !extraAttrs(c, "val") {
					key, val, ok = "underline", v, true
				}
			case "vertAlign":
				if v := c.wval(); (v == "superscript" || v == "subscript") && len(c.Kids) == 0 && !extraAttrs(c, "val") {
					key, val, ok = "vertAlign", v, true
				}
			case "color":
				if v := c.wval(); isHexColor(v) && len(c.Kids) == 0 && !extraAttrs(c, "val") {
					key, val, ok = "color", upperHex(v), true
				}
			case "highlight":
				if v := c.wval(); validHighlight[v] && len(c.Kids) == 0 && !extraAttrs(c, "val") {
					key, val, ok = "highlight", v, true
				}
			case "sz":
				if v, good := atoiStrict(c.wval()); good && v >= 1 && v <= 3276 && len(c.Kids) == 0 && !extraAttrs(c, "val") {
					key, val, ok = "fontSize", float64(v)/2, true
				}
			case "rFonts":
				if v, good := simpleFont(c); good {
					key, val, ok = "fontFamily", v, true
				}
			case "lang":
				if v := c.wval(); v != "" && len(c.Kids) == 0 && !extraAttrs(c, "val") {
					key, val, ok = "lang", v, true
				}
			}
		}
		if _, dup := out[key]; !ok || dup {
			rest = append(rest, c)
			continue
		}
		out[key] = val
	}
	return out, rest
}

// simpleFont reads a w:rFonts whose names are all the same (what the writer produces).
func simpleFont(c *xnode) (string, bool) {
	if len(c.Kids) > 0 || extraAttrs(c, "ascii", "hAnsi", "cs") {
		return "", false
	}
	v, _ := c.wattr("ascii")
	for _, k := range []string{"hAnsi", "cs"} {
		if o, has := c.wattr(k); has && (v == "" || o != v) {
			return "", false
		}
	}
	return v, v != ""
}

// buildRPr makes the rPr children for the modelled keys of a style.
func buildRPr(b builder, m map[string]any) (kids []ranked, wrote map[string]bool) {
	wrote = map[string]bool{}
	add := func(x *xnode) {
		kids = append(kids, ranked{rPrRank.of(x), x})
		wrote[x.Local] = true
	}
	for _, k := range []string{"bold", "italic", "strike"} {
		if v, _ := m[k].(bool); v {
			add(b.el(map[string]string{"bold": "b", "italic": "i", "strike": "strike"}[k]))
		}
	}
	if v, _ := m["underline"].(string); validUnderline[v] {
		add(b.el("u", "val", v))
	}
	if v, _ := m["vertAlign"].(string); v == "superscript" || v == "subscript" {
		add(b.el("vertAlign", "val", v))
	}
	if v, _ := m["color"].(string); isHexColor(v) {
		add(b.el("color", "val", upperHex(v)))
	}
	if v, _ := m["highlight"].(string); validHighlight[v] {
		add(b.el("highlight", "val", v))
	}
	if f, ok := numAny(m["fontSize"]); ok {
		add(b.el("sz", "val", strconv.Itoa(min(max(int(math.Round(f*2)), 1), 3276))))
	}
	if v, _ := m["fontFamily"].(string); v != "" && len(v) <= 255 && !hasControl(v) {
		add(b.el("rFonts", "ascii", v, "hAnsi", v, "cs", v))
	}
	if v, _ := m["lang"].(string); v != "" && len(v) <= 64 && !hasControl(v) {
		add(b.el("lang", "val", v))
	}
	return kids, wrote
}
