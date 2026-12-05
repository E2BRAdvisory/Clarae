package pptx

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// theme is what a master's theme gives the color and font names of its slides.
type theme struct {
	colors map[string]string // dk1, lt1, accent1... -> "#RRGGBB"
	major  string
	minor  string
	name   string            // a:theme name
	clrMap map[string]string // bg1 -> lt1...
}

func parseTheme(root *node) *theme {
	t := &theme{colors: map[string]string{}}
	if root == nil {
		return t
	}
	t.name = root.attrOr("name", "")
	te := root.child(nsA, "themeElements")
	if cs := te.child(nsA, "clrScheme"); cs != nil {
		for _, k := range cs.elems() {
			if k.space != nsA {
				continue
			}
			for _, c := range k.elems() {
				switch c.local {
				case "srgbClr":
					if v, ok := hexColor(c.attrOr("val", "")); ok {
						t.colors[k.local] = v
					}
				case "sysClr":
					if v, ok := hexColor(c.attrOr("lastClr", "")); ok {
						t.colors[k.local] = v
					} else if v, ok := sysColors[c.attrOr("val", "")]; ok {
						t.colors[k.local] = v
					}
				}
			}
		}
	}
	if fs := te.child(nsA, "fontScheme"); fs != nil {
		t.major, _ = fs.child(nsA, "majorFont").child(nsA, "latin").attr("typeface")
		t.minor, _ = fs.child(nsA, "minorFont").child(nsA, "latin").attr("typeface")
	}
	return t
}

var sysColors = map[string]string{"windowText": "#000000", "window": "#FFFFFF"}

var prstColors = map[string]string{
	"black": "#000000", "white": "#FFFFFF", "red": "#FF0000", "green": "#008000", "blue": "#0000FF",
	"yellow": "#FFFF00", "gray": "#808080", "grey": "#808080", "orange": "#FFA500", "purple": "#800080",
	"cyan": "#00FFFF", "magenta": "#FF00FF", "silver": "#C0C0C0", "navy": "#000080", "maroon": "#800000",
	"teal": "#008080", "lime": "#00FF00", "olive": "#808000", "pink": "#FFC0CB", "brown": "#A52A2A",
}

func hexColor(s string) (string, bool) {
	if len(s) != 6 {
		return "", false
	}
	if _, err := strconv.ParseUint(s, 16, 32); err != nil {
		return "", false
	}
	return "#" + strings.ToUpper(s), true
}

// scheme resolves a scheme color name (bg1, tx1, accent2...) through the color map.
func (t *theme) scheme(name string) string {
	if t == nil {
		return ""
	}
	if m, ok := t.clrMap[name]; ok {
		name = m
	} else {
		switch name { // the default map when the master has none
		case "bg1":
			name = "lt1"
		case "tx1":
			name = "dk1"
		case "bg2":
			name = "lt2"
		case "tx2":
			name = "dk2"
		}
	}
	return t.colors[name]
}

// readColor reads the color choice that is a child of parent (solidFill, a color element's
// holder), with the lumMod, lumOff, shade and tint modifiers applied to the hex value.
func (t *theme) readColor(parent *node) *Color {
	for _, c := range parent.elems() {
		if c.space != nsA {
			continue
		}
		var col Color
		switch c.local {
		case "srgbClr":
			col.Hex, _ = hexColor(c.attrOr("val", ""))
		case "schemeClr":
			col.Scheme = c.attrOr("val", "")
			col.Hex = t.scheme(col.Scheme)
		case "sysClr":
			col.Hex, _ = hexColor(c.attrOr("lastClr", ""))
			if col.Hex == "" {
				col.Hex = sysColors[c.attrOr("val", "")]
			}
		case "prstClr":
			col.Hex = prstColors[c.attrOr("val", "")]
		default:
			continue
		}
		if col.Hex != "" {
			col.Hex = applyMods(col.Hex, c)
		}
		for _, m := range c.elems() {
			if m.space == nsA && m.local == "alpha" {
				if v, err := strconv.Atoi(m.attrOr("val", "")); err == nil && v >= 0 && v <= 100000 {
					col.Alpha = &v
				}
				break
			}
		}
		return &col
	}
	return nil
}

func applyMods(hexv string, c *node) string {
	var lumMod, lumOff, shade, tint = -1.0, 0.0, -1.0, -1.0
	for _, m := range c.elems() {
		v, err := strconv.ParseFloat(m.attrOr("val", ""), 64)
		if err != nil {
			continue
		}
		switch m.local {
		case "lumMod":
			lumMod = v / 100000
		case "lumOff":
			lumOff = v / 100000
		case "shade":
			shade = v / 100000
		case "tint":
			tint = v / 100000
		}
	}
	if lumMod < 0 && lumOff == 0 && shade < 0 && tint < 0 {
		return hexv
	}
	r, g, b := rgbOf(hexv)
	if lumMod >= 0 || lumOff != 0 {
		h, s, l := rgbToHSL(r, g, b)
		if lumMod >= 0 {
			l *= lumMod
		}
		l += lumOff
		l = math.Max(0, math.Min(1, l))
		r, g, b = hslToRGB(h, s, l)
	}
	if shade >= 0 {
		r, g, b = r*shade, g*shade, b*shade
	}
	if tint >= 0 {
		r, g, b = r*tint+(1-tint), g*tint+(1-tint), b*tint+(1-tint)
	}
	return fmt.Sprintf("#%02X%02X%02X", clamp8(r), clamp8(g), clamp8(b))
}

func clamp8(f float64) int { return int(math.Round(math.Max(0, math.Min(1, f)) * 255)) }

func rgbOf(h string) (float64, float64, float64) {
	v, _ := strconv.ParseUint(strings.TrimPrefix(h, "#"), 16, 32)
	return float64(v>>16&0xff) / 255, float64(v>>8&0xff) / 255, float64(v&0xff) / 255
}

func rgbToHSL(r, g, b float64) (h, s, l float64) {
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	l = (mx + mn) / 2
	if mx == mn {
		return 0, 0, l
	}
	d := mx - mn
	if l > 0.5 {
		s = d / (2 - mx - mn)
	} else {
		s = d / (mx + mn)
	}
	switch mx {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h / 6, s, l
}

func hslToRGB(h, s, l float64) (float64, float64, float64) {
	if s == 0 {
		return l, l, l
	}
	var q float64
	if l < 0.5 {
		q = l * (1 + s)
	} else {
		q = l + s - l*s
	}
	p := 2*l - q
	f := func(t float64) float64 {
		if t < 0 {
			t++
		}
		if t > 1 {
			t--
		}
		switch {
		case t < 1.0/6:
			return p + (q-p)*6*t
		case t < 0.5:
			return q
		case t < 2.0/3:
			return p + (q-p)*(2.0/3-t)*6
		}
		return p
	}
	return f(h + 1.0/3), f(h), f(h - 1.0/3)
}

// font resolves a theme font token (+mj-lt, +mn-lt) to the typeface; other values are returned as they are.
func (t *theme) font(face string) string {
	switch face {
	case "+mj-lt":
		return t.major
	case "+mn-lt":
		return t.minor
	}
	return face
}
