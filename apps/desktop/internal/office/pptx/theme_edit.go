package pptx

import (
	"sort"
	"strings"

	"clarae/apps/desktop/internal/office/opc"
)

// Themes (ADR-0080, M45). The theme of a deck is the a:theme part of its slide masters: the color
// scheme (12 named colors) and the font scheme (major and minor Latin typefaces). Slides that use
// scheme colors and theme fonts follow it; a color written as sRGB or a named typeface does not.
// The three operations below change the file the session holds and return the new file and the deck
// read back from it. They apply to the theme of every slide master of the file and leave the notes
// and handout masters alone. Unsaved edits of the frontend are not carried: it saves first, and then
// adopts the deck returned here.

// ThemePreset is a built-in theme: a color scheme and a font scheme. The themes are original to
// Clarae; their names, colors and fonts are not those of any other product.
type ThemePreset struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	MajorFont string            `json:"majorFont"`
	MinorFont string            `json:"minorFont"`
	Colors    map[string]string `json:"colors"` // dk1, lt1, dk2, lt2, accent1..accent6, hlink, folHlink -> "#RRGGBB"
}

// themeColorNames is the order of the color scheme in a:clrScheme.
var themeColorNames = []string{"dk1", "lt1", "dk2", "lt2", "accent1", "accent2", "accent3", "accent4", "accent5", "accent6", "hlink", "folHlink"}

func mkColors(v ...string) map[string]string {
	m := make(map[string]string, len(themeColorNames))
	for i, n := range themeColorNames {
		m[n] = v[i]
	}
	return m
}

var themePresets = []ThemePreset{
	{ID: "aurora", Name: "Aurora", MajorFont: "Georgia", MinorFont: "Verdana",
		Colors: mkColors("#1B2430", "#FFFFFF", "#20466B", "#E8F1F7", "#2A7FBA", "#1FA7A0", "#6C8EAD", "#E2A93B", "#7A5EA8", "#D2574B", "#1F6FB5", "#7A5EA8")},
	{ID: "terra", Name: "Terra", MajorFont: "Palatino Linotype", MinorFont: "Trebuchet MS",
		Colors: mkColors("#2B2118", "#FFFFFF", "#5A3E2B", "#F4EBDD", "#B5532A", "#D89B3A", "#6E8B3D", "#3F7F78", "#8A5A83", "#A8412E", "#A8412E", "#8A5A83")},
	{ID: "granite", Name: "Granite", MajorFont: "Arial", MinorFont: "Arial",
		Colors: mkColors("#111111", "#FFFFFF", "#3A3F45", "#ECEDEE", "#D9363E", "#4A5560", "#8A949E", "#2F6F9F", "#C28A2B", "#5E8C61", "#2F6F9F", "#6B5B8C")},
	{ID: "meadow", Name: "Meadow", MajorFont: "Verdana", MinorFont: "Georgia",
		Colors: mkColors("#17261B", "#FFFFFF", "#234D33", "#EAF3E4", "#3E8E52", "#A5C23A", "#2F7F8F", "#E5B33A", "#C86B3C", "#7B6BA8", "#2F7F8F", "#7B6BA8")},
}

// ThemePresets lists the built-in themes ApplyTheme accepts.
func ThemePresets() []ThemePreset {
	out := make([]ThemePreset, len(themePresets))
	for i, p := range themePresets {
		c := make(map[string]string, len(p.Colors))
		for k, v := range p.Colors {
			c[k] = v
		}
		p.Colors = c
		out[i] = p
	}
	return out
}

// presetOf is the id of the built-in theme whose colors and fonts the theme has exactly, or "".
func presetOf(t Theme) string {
	for _, p := range themePresets {
		if p.MajorFont != t.MajorFont || p.MinorFont != t.MinorFont || len(t.Colors) < len(p.Colors) {
			continue
		}
		ok := true
		for k, v := range p.Colors {
			if t.Colors[k] != v {
				ok = false
				break
			}
		}
		if ok {
			return p.ID
		}
	}
	return ""
}

// themeEdit is what one operation changes in a theme part.
type themeEdit struct {
	name, clrName, fontName string            // "" leaves the name as it is
	colors                  map[string]string // normalized "#RRGGBB" by name; nil leaves the scheme
	major, minor            string            // "" leaves the typeface
}

// ApplyTheme gives the file the colors, the fonts and the names of a built-in theme.
func (d *Doc) ApplyTheme(id string) ([]byte, Deck, error) {
	for _, p := range themePresets {
		if p.ID == id {
			return d.editTheme(themeEdit{name: p.Name, clrName: p.Name, fontName: p.Name, colors: p.Colors, major: p.MajorFont, minor: p.MinorFont})
		}
	}
	return nil, Deck{}, invalidf("unknown theme %q", id)
}

// SetThemeColors changes the named colors of the color scheme (dk1, lt1, dk2, lt2, accent1...accent6,
// hlink, folHlink); the others stay. The scheme is renamed "Custom".
func (d *Doc) SetThemeColors(colors map[string]string) ([]byte, Deck, error) {
	if len(colors) == 0 {
		return nil, Deck{}, invalidf("no color to set")
	}
	norm := map[string]string{}
	for k, v := range colors {
		if !isThemeColor(k) {
			return nil, Deck{}, invalidf("%q is not a theme color name", k)
		}
		h, ok := hexColor(strings.TrimPrefix(strings.TrimSpace(v), "#"))
		if !ok {
			return nil, Deck{}, invalidf("color %q of %s is not #RRGGBB", v, k)
		}
		norm[k] = h
	}
	return d.editTheme(themeEdit{clrName: "Custom", colors: norm})
}

// SetThemeFonts changes the major (headings) and minor (body) Latin typeface; an empty one stays. The
// font scheme is renamed "Custom".
func (d *Doc) SetThemeFonts(major, minor string) ([]byte, Deck, error) {
	major, minor = strings.TrimSpace(major), strings.TrimSpace(minor)
	if major == "" && minor == "" {
		return nil, Deck{}, invalidf("no font to set")
	}
	for _, f := range []string{major, minor} {
		if len(f) > 64 || strings.ContainsFunc(f, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
			return nil, Deck{}, invalidf("a typeface name must be at most 64 bytes without control characters")
		}
	}
	return d.editTheme(themeEdit{fontName: "Custom", major: major, minor: minor})
}

func isThemeColor(n string) bool {
	for _, c := range themeColorNames {
		if c == n {
			return true
		}
	}
	return false
}

// editTheme applies e to the theme part of every slide master and reloads the session from the result.
func (d *Doc) editTheme(e themeEdit) ([]byte, Deck, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ld == nil || d.closed {
		return nil, Deck{}, invalidf("the presentation is closed")
	}
	if d.ld.readOnly {
		return nil, Deck{}, readOnlyf("%s", d.ld.reason)
	}
	pkg, err := opc.Open(d.orig, opc.DefaultLimits())
	if err != nil {
		return nil, Deck{}, fromOPC(err)
	}
	pres, err := readPres(pkg)
	if err != nil {
		return nil, Deck{}, err
	}
	seen := map[string]bool{}
	var parts []string
	for _, mp := range pres.masterParts {
		rels, err := pkg.Rels(mp)
		if err != nil {
			return nil, Deck{}, fromOPC(err)
		}
		tp, ok := relTarget(pkg, mp, rels, relTheme)
		if !ok || seen[strings.ToLower(tp)] {
			continue
		}
		seen[strings.ToLower(tp)] = true
		parts = append(parts, tp)
	}
	if len(parts) == 0 {
		return nil, Deck{}, invalidf("the slide master has no theme")
	}
	sort.Strings(parts)
	for _, tp := range parts {
		data, err := pkg.ReadPart(tp)
		if err != nil {
			return nil, Deck{}, fromOPC(err)
		}
		out, err := editThemeXML(data, e)
		if err != nil {
			return nil, Deck{}, err
		}
		if err := pkg.SetPart(tp, "", out); err != nil {
			return nil, Deck{}, fromOPC(err)
		}
	}
	if err := pkg.Check(); err != nil {
		return nil, Deck{}, fromOPC(err)
	}
	out, err := pkg.Bytes()
	if err != nil {
		return nil, Deck{}, fromOPC(err)
	}
	pkg2, ld2, err := load(out)
	if err != nil {
		return nil, Deck{}, err
	}
	if len(ld2.deck.Slides) != len(d.ld.deck.Slides) {
		return nil, Deck{}, invalidf("internal: the themed file has %d slides, want %d", len(ld2.deck.Slides), len(d.ld.deck.Slides))
	}
	d.orig, d.pkg, d.ld = out, pkg2, ld2
	return out, ld2.deck, nil
}

var orderThemeElements = []string{"clrScheme", "fontScheme", "fmtScheme", "objectDefaults", "extraClrSchemeLst", "extLst"}

// editThemeXML applies e to one a:theme part. A color that already has the value keeps its element
// (a system color stays a system color); the rest of the part stays as it is.
func editThemeXML(data []byte, e themeEdit) ([]byte, error) {
	root, err := parseXML(data)
	if err != nil {
		return nil, err
	}
	if !root.is(nsA, "theme") {
		return nil, invalidf("a theme part has the root %s", root.local)
	}
	te := root.child(nsA, "themeElements")
	if te == nil {
		return nil, invalidf("a theme part has no themeElements")
	}
	if e.name != "" {
		root.setAttr("name", e.name)
	}
	if e.colors != nil || e.clrName != "" {
		cs := te.child(nsA, "clrScheme")
		if cs == nil {
			cs = newElem("a", "clrScheme", "name", "Custom")
			te.insertOrdered(cs, orderThemeElements)
		}
		if e.clrName != "" {
			cs.setAttr("name", e.clrName)
		}
		{
			old := map[string]*node{}
			for _, k := range cs.elems() {
				if k.space == nsA && isThemeColor(k.local) {
					old[k.local] = k
				}
			}
			// an entry the scheme lacks (all of them in a scheme created here) takes the value of the first built-in theme
			colors := map[string]string{}
			for k, v := range e.colors {
				colors[k] = v
			}
			for _, name := range themeColorNames {
				if _, set := colors[name]; !set && old[name] == nil {
					colors[name] = themePresets[0].Colors[name]
				}
			}
			var kids []*node
			for _, name := range themeColorNames {
				cur := old[name]
				hex, set := colors[name]
				switch {
				case cur != nil && (!set || colorElemHex(cur) == hex):
					kids = append(kids, cur)
				case set:
					kids = append(kids, newElem("a", name).add(newElem("a", "srgbClr", "val", strings.TrimPrefix(hex, "#"))))
				}
			}
			for _, k := range cs.kids { // whatever else the scheme holds (the extension list)
				if k.kind == kElem && (k.space != nsA || !isThemeColor(k.local)) {
					kids = append(kids, k)
				}
			}
			cs.kids = kids
		}
	}
	if e.major != "" || e.minor != "" || e.fontName != "" {
		fs := te.child(nsA, "fontScheme")
		if fs == nil {
			fs = newElem("a", "fontScheme", "name", "Custom")
			for _, n := range []string{"majorFont", "minorFont"} {
				face := themePresets[0].MajorFont
				if n == "minorFont" {
					face = themePresets[0].MinorFont
				}
				fs.add(newElem("a", n).add(newElem("a", "latin", "typeface", face), newElem("a", "ea", "typeface", ""), newElem("a", "cs", "typeface", "")))
			}
			te.insertOrdered(fs, orderThemeElements)
		}
		if e.fontName != "" {
			fs.setAttr("name", e.fontName)
		}
		for _, f := range []struct{ el, face string }{{"majorFont", e.major}, {"minorFont", e.minor}} {
			holder := fs.child(nsA, f.el)
			if f.face == "" && holder.child(nsA, "latin") != nil {
				continue
			}
			if f.face == "" { // missing from the scheme: the first built-in theme's typeface
				f.face = themePresets[0].MajorFont
				if f.el == "minorFont" {
					f.face = themePresets[0].MinorFont
				}
			}
			if holder == nil {
				holder = newElem("a", f.el)
				if f.el == "majorFont" {
					fs.kids = append([]*node{holder}, fs.kids...)
				} else {
					fs.add(holder)
				}
			}
			lat := holder.child(nsA, "latin")
			if lat == nil {
				lat = newElem("a", "latin", "typeface", f.face)
				holder.kids = append([]*node{lat}, holder.kids...)
				continue
			}
			if lat.attrOr("typeface", "") != f.face {
				lat.setAttr("typeface", f.face)
				for _, a := range []string{"panose", "pitchFamily", "charset"} { // they described the old typeface
					lat.delAttr(a)
				}
			}
		}
	}
	return root.bytes(), nil
}

// colorElemHex is the hex value of a color scheme entry (srgbClr or sysClr), "" when it has neither.
func colorElemHex(n *node) string {
	for _, c := range n.elems() {
		switch c.local {
		case "srgbClr":
			if v, ok := hexColor(c.attrOr("val", "")); ok {
				return v
			}
		case "sysClr":
			if v, ok := hexColor(c.attrOr("lastClr", "")); ok {
				return v
			}
			return sysColors[c.attrOr("val", "")]
		}
	}
	return ""
}
