package pptx

import (
	"strconv"
	"strings"
)

const (
	maxGradStops = 256
	maxAdjust    = 256
	maxAdjFmla   = 512
)

func (t *theme) readFill(parent *node) *Fill {
	for _, k := range parent.elems() {
		if k.space != nsA {
			continue
		}
		switch k.local {
		case "noFill":
			return &Fill{Type: "none"}
		case "solidFill":
			return &Fill{Type: "solid", Color: t.readColor(k)}
		case "gradFill":
			if g := t.readGradient(k); g != nil {
				return &Fill{Type: "gradient", Gradient: g}
			}
			return &Fill{Type: "other"}
		case "blipFill", "pattFill", "grpFill":
			return &Fill{Type: "other"}
		}
	}
	return nil
}

// readGradient reads a:gradFill. A gradient the model cannot carry whole (no stops, a stop whose color
// the reader does not know, too many stops) is nil and stays an "other" fill, kept as it is.
func (t *theme) readGradient(gf *node) *Gradient {
	gs := gf.child(nsA, "gsLst").childrenNamed(nsA, "gs")
	if len(gs) < 2 || len(gs) > maxGradStops {
		return nil
	}
	g := &Gradient{Kind: GradLinear, Stops: make([]GradientStop, 0, len(gs))}
	for _, s := range gs {
		pos, ok := intAttr(s, "pos")
		if !ok || pos < 0 || pos > 100000 {
			return nil
		}
		c := t.readColor(s)
		if c == nil {
			return nil
		}
		g.Stops = append(g.Stops, GradientStop{Pos: int(pos), Color: c})
	}
	g.RotWithShape = boolAttr(gf, "rotWithShape")
	if lin := gf.child(nsA, "lin"); lin != nil {
		g.Angle, _ = intAttr(lin, "ang")
		g.Scaled = boolAttr(lin, "scaled")
	}
	if p := gf.child(nsA, "path"); p != nil {
		switch p.attrOr("path", "") {
		case "circle":
			g.Kind = GradRadial
		case "rect":
			g.Kind = GradRect
		case "shape":
			g.Kind = GradShape
		default:
			return nil
		}
		g.Angle = 0
		if fr := p.child(nsA, "fillToRect"); fr != nil {
			v := func(l string) int { x, _ := intAttr(fr, l); return int(x) }
			g.Focus = &Crop{L: v("l"), T: v("t"), R: v("r"), B: v("b")}
		}
	}
	return g
}

func (t *theme) readLine(ln *node) *Line {
	if ln == nil {
		return nil
	}
	l := &Line{}
	l.Width, _ = intAttr(ln, "w")
	if ln.child(nsA, "noFill") != nil {
		l.None = true
	}
	if f := ln.child(nsA, "solidFill"); f != nil {
		l.Color = t.readColor(f)
	}
	l.Dash = ln.child(nsA, "prstDash").attrOr("val", "")
	l.Cap = ln.attrOr("cap", "")
	for _, k := range ln.elems() {
		if k.space == nsA && (k.local == "round" || k.local == "bevel" || k.local == "miter") {
			l.Join = k.local
			break
		}
	}
	he, te := ln.child(nsA, "headEnd"), ln.child(nsA, "tailEnd")
	l.Head, l.HeadW, l.HeadLen = he.attrOr("type", ""), he.attrOr("w", ""), he.attrOr("len", "")
	l.Tail, l.TailW, l.TailLen = te.attrOr("type", ""), te.attrOr("w", ""), te.attrOr("len", "")
	return l
}

// readAdj reads the a:gd children of the a:avLst of a prstGeom.
func readAdj(g *node) []Adjust {
	av := g.child(nsA, "avLst")
	if av == nil {
		return nil
	}
	var out []Adjust
	for _, gd := range av.childrenNamed(nsA, "gd") {
		if len(out) >= maxAdjust {
			break
		}
		a := Adjust{Name: gd.attrOr("name", "")}
		f := gd.attrOr("fmla", "")
		if rest, ok := strings.CutPrefix(f, "val "); ok {
			if v, err := strconv.ParseInt(strings.TrimSpace(rest), 10, 64); err == nil {
				a.Val = &v
				out = append(out, a)
				continue
			}
		}
		a.Fmla = f
		out = append(out, a)
	}
	return out
}

var cellBorderNames = [...]string{"lnL", "lnR", "lnT", "lnB", "lnTlToBr", "lnBlToTr"}

func (c *CellBorders) slot(name string) **Line {
	switch name {
	case "lnL":
		return &c.L
	case "lnR":
		return &c.R
	case "lnT":
		return &c.T
	case "lnB":
		return &c.B
	case "lnTlToBr":
		return &c.TlToBr
	}
	return &c.BlToTr
}

// readCellPr reads the fill and the borders of a cell (a:tcPr).
func (t *theme) readCellPr(cell *TableCell, pr *node) {
	if pr == nil {
		return
	}
	cell.Fill = t.readFill(pr)
	var b CellBorders
	has := false
	for _, name := range cellBorderNames {
		if ln := pr.child(nsA, name); ln != nil {
			*b.slot(name) = t.readLine(ln)
			has = true
		}
	}
	if has {
		cell.Borders = &b
	}
}
