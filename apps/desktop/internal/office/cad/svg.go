package cad

import (
	"fmt"
	"math"
	"strings"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
)

// ExportSVG draws model space as an SVG document: a white page, the colors of the layers (the color
// index 7 is black, as on paper), the line weights and linetypes, text as <text>. The y axis is
// flipped so the drawing is upright.
func (d *Drawing) ExportSVG() (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return "", ErrClosed
	}
	ext := d.extents()
	if !ext.Finite() || ext.Width() == 0 && ext.Height() == 0 {
		ext = geom.BBox{MinX: 0, MinY: 0, MaxX: 100, MaxY: 100}
	}
	w, h := math.Max(ext.Width(), 1e-6), math.Max(ext.Height(), 1e-6)
	pad := math.Max(w, h) * 0.02
	ppu := 4000 / math.Max(w, h)
	rc := &rctx{d: d, ppu: ppu, tol: 0.25 / ppu, noView: true, noLOD: true, budget: maxPrimitives, visits: maxVisits, hatch: true, view: ext.Expand(pad)} // view: where the construction lines are cut
	for _, e := range d.sortedEnts() {
		if e.paper {
			continue
		}
		if l := d.layerFor(e.layer); l != nil && !l.visible() {
			continue
		}
		rc.id = e.handle
		rc.renderEnt(e, geom.Identity, nil, 0)
	}
	base := math.Hypot(w, h) / 1500
	var b strings.Builder
	f := func(v float64) string { return dxf.FormatFloat(math.Round(v*1e6) / 1e6) }
	vbW, vbH := w+2*pad, h+2*pad
	fmt.Fprintf(&b, "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"%s %s %s %s\" width=\"%s\" height=\"%s\">\n",
		f(ext.MinX-pad), f(-ext.MaxY-pad), f(vbW), f(vbH), f(math.Round(vbW*ppu)), f(math.Round(vbH*ppu)))
	fmt.Fprintf(&b, "<rect x=\"%s\" y=\"%s\" width=\"%s\" height=\"%s\" fill=\"#ffffff\"/>\n", f(ext.MinX-pad), f(-ext.MaxY-pad), f(vbW), f(vbH))
	for _, p := range rc.out {
		st := d.styles[p.Style]
		col := st.Color
		if st.ACI == 7 {
			col = 0
		}
		color := fmt.Sprintf("#%06x", col)
		sw := base
		if st.Weight > 0 {
			sw = base * math.Max(st.Weight, 0.13) / 0.25
		}
		stroke := fmt.Sprintf("stroke=\"%s\" stroke-width=\"%s\" fill=\"none\" stroke-linecap=\"round\" stroke-linejoin=\"round\"", color, f(sw))
		if len(st.Dash) > 0 {
			ds := make([]string, len(st.Dash))
			for i, v := range st.Dash {
				ds[i] = f(math.Max(v, sw*0.1))
			}
			stroke += " stroke-dasharray=\"" + strings.Join(ds, " ") + "\""
		}
		writeSVGPrim(&b, p, f, stroke, color, sw)
	}
	if rc.cut {
		b.WriteString("<!-- truncated: the drawing nests blocks too deeply to draw it whole -->\n")
	}
	b.WriteString("</svg>\n")
	return b.String(), nil
}

func xmlEscape(s string) string {
	var b strings.Builder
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
		case r < 0x20 && r != '\t':
			// control characters are not valid in XML 1.0
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// writeSVGPrim writes one primitive as SVG, y flipped. stroke is the attribute text of the line style,
// color the fill of text and points, sw the stroke width (the radius of a point is 1.5 times it).
func writeSVGPrim(b *strings.Builder, p RenderPrimitive, f func(float64) string, stroke, color string, sw float64) {
	v := p.Pts
	switch p.Kind {
	case KindLine:
		fmt.Fprintf(b, "<line x1=\"%s\" y1=\"%s\" x2=\"%s\" y2=\"%s\" %s/>\n", f(v[0]), f(-v[1]), f(v[2]), f(-v[3]), stroke)
	case KindPolyline:
		var pts []string
		for i := 0; i+1 < len(v); i += 2 {
			pts = append(pts, f(v[i])+","+f(-v[i+1]))
		}
		tag := "polyline"
		if p.Closed {
			tag = "polygon"
		}
		fmt.Fprintf(b, "<%s points=\"%s\" %s/>\n", tag, strings.Join(pts, " "), stroke)
	case KindCircle:
		fmt.Fprintf(b, "<circle cx=\"%s\" cy=\"%s\" r=\"%s\" %s/>\n", f(v[0]), f(-v[1]), f(v[2]), stroke)
	case KindArc:
		a := geom.Arc{C: geom.Pt{X: v[0], Y: v[1]}, R: v[2], A0: v[3], A1: v[4]}
		if a.IsFull() {
			fmt.Fprintf(b, "<circle cx=\"%s\" cy=\"%s\" r=\"%s\" %s/>\n", f(v[0]), f(-v[1]), f(v[2]), stroke)
			break
		}
		s, e := a.Start(), a.End()
		large := 0
		if a.Sweep() > math.Pi {
			large = 1
		}
		fmt.Fprintf(b, "<path d=\"M%s %s A%s %s 0 %d 0 %s %s\" %s/>\n", f(s.X), f(-s.Y), f(a.R), f(a.R), large, f(e.X), f(-e.Y), stroke)
	case KindEllipse:
		el := geom.Ellipse{C: geom.Pt{X: v[0], Y: v[1]}, Major: geom.Polar(geom.Pt{}, v[2], v[4]), Ratio: v[3] / v[2], T0: v[5], T1: v[6]}
		rot := f(-geom.Deg(v[4]))
		if el.Sweep() >= 2*math.Pi-1e-9 {
			fmt.Fprintf(b, "<ellipse cx=\"%s\" cy=\"%s\" rx=\"%s\" ry=\"%s\" transform=\"rotate(%s %s %s)\" %s/>\n", f(v[0]), f(-v[1]), f(v[2]), f(v[3]), rot, f(v[0]), f(-v[1]), stroke)
			break
		}
		s, e := el.At(el.T0), el.At(el.T0+el.Sweep())
		large := 0
		if el.Sweep() > math.Pi {
			large = 1
		}
		fmt.Fprintf(b, "<path d=\"M%s %s A%s %s %s %d 0 %s %s\" %s/>\n", f(s.X), f(-s.Y), f(v[2]), f(v[3]), rot, large, f(e.X), f(-e.Y), stroke)
	case KindPoint, KindLODPoint:
		fmt.Fprintf(b, "<circle cx=\"%s\" cy=\"%s\" r=\"%s\" fill=\"%s\"/>\n", f(v[0]), f(-v[1]), f(sw*1.5), color)
	case KindFill:
		var path strings.Builder
		off := 0
		for _, cnt := range p.Rings {
			for i := 0; i < cnt; i++ {
				c := "L"
				if i == 0 {
					c = "M"
				}
				fmt.Fprintf(&path, "%s%s %s ", c, f(v[2*(off+i)]), f(-v[2*(off+i)+1]))
			}
			path.WriteString("Z ")
			off += cnt
		}
		fmt.Fprintf(b, "<path d=\"%s\" fill=\"%s\" fill-rule=\"evenodd\"/>\n", strings.TrimSpace(path.String()), color)
	case KindText:
		anchor := []string{"start", "middle", "end"}[int(v[5])%3]
		base := "alphabetic"
		switch int(v[6]) {
		case 2:
			base = "central"
		case 3:
			base = "hanging"
		}
		lines := strings.Split(p.Text, "\n")
		fmt.Fprintf(b, "<text x=\"%s\" y=\"%s\" font-size=\"%s\" font-family=\"sans-serif\" fill=\"%s\" text-anchor=\"%s\" dominant-baseline=\"%s\" transform=\"rotate(%s %s %s)\">",
			f(v[0]), f(-v[1]), f(v[2]), color, anchor, base, f(-geom.Deg(v[3])), f(v[0]), f(-v[1]))
		for i, l := range lines {
			if i == 0 {
				b.WriteString(xmlEscape(l))
			} else {
				fmt.Fprintf(b, "<tspan x=\"%s\" dy=\"%s\">%s</tspan>", f(v[0]), f(v[2]*1.2), xmlEscape(l))
			}
		}
		b.WriteString("</text>\n")
	}
}
