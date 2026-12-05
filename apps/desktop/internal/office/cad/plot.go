package cad

import (
	"fmt"
	"math"
	"strings"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
)

// PlotRequest asks for a drawing on a sheet at scale (ADR-0084 §3). Source is "layout" (the sheet of
// Layout: its paper, its viewports at their own scales and its own entities) or "model" (an Area of
// model space on a Paper at a Scale). Area is extents, limits, display (the last view the client
// queried) or window (Window: x1 y1 x2 y2 in drawing units). Scale is the plot scale, num mm of paper =
// den drawing units converted to millimetres by $INSUNITS (1:50 is {1, 50}); nil or {0, 0} fits the area
// to the paper. Orientation is portrait or landscape (empty: by the shape of the area). Margins (left,
// bottom, right, top) bound the printable area, which clips the plot; Center (default true) centres the
// area in it and Offset (x y, mm) moves it. Lineweights false draws every stroke as thin as MinLineMM
// (default 0.05); Color is color, gray or mono (all black). For a layout, Paper, Orientation, Scale and
// Area are those of the layout and the request only overrides Margins, the stroke options and Color.
type PlotRequest struct {
	Source      string     `json:"source"`
	Layout      string     `json:"layout,omitempty"`
	Area        string     `json:"area,omitempty"`
	Window      []float64  `json:"window,omitempty"`
	Paper       *PaperSpec `json:"paper,omitempty"`
	Orientation string     `json:"orientation,omitempty"`
	Margins     []float64  `json:"margins,omitempty"`
	Scale       *Scale     `json:"scale,omitempty"`
	Center      *bool      `json:"center,omitempty"`
	Offset      []float64  `json:"offset,omitempty"`
	Lineweights *bool      `json:"lineweights,omitempty"`
	MinLineMM   float64    `json:"minLineMM,omitempty"`
	Color       string     `json:"color,omitempty"`
}

// unitsMM is the length of one drawing unit in millimetres for each value of $INSUNITS (0, unitless, is
// taken as millimetres).
var unitsMM = []float64{1, 25.4, 304.8, 1609344, 1, 10, 1000, 1e6, 25.4e-6, 0.0254, 914.4, 1e-7, 1e-6, 1e-3, 100, 1e4, 1e5, 1e12,
	1.495978707e14, 9.4607e18, 3.0857e19, 304.8006, 25.4000508, 914.4018, 1609347.2}

func unitMM(u int) float64 {
	if u > 0 && u < len(unitsMM) {
		return unitsMM[u]
	}
	return 1
}

type plotOpts struct {
	lineweights bool
	minLine     float64
	color       string
	defLW       float64 // $LWDEFAULT in millimetres
}

func (d *Drawing) plotOpts(req PlotRequest) (plotOpts, error) {
	po := plotOpts{lineweights: true, minLine: 0.05, color: "color", defLW: 0.25}
	if req.Lineweights != nil {
		po.lineweights = *req.Lineweights
	}
	if req.MinLineMM != 0 {
		if !finiteAll(req.MinLineMM) || req.MinLineMM < 0 || req.MinLineMM > 5 {
			return po, fmt.Errorf("invalid: minimum line weight (0 to 5 mm)")
		}
		po.minLine = req.MinLineMM
	}
	switch req.Color {
	case "", "color":
	case "gray", "mono":
		po.color = req.Color
	default:
		return po, fmt.Errorf("invalid: color %q (color, gray or mono)", req.Color)
	}
	if v, ok := d.file.HeaderString("$LWDEFAULT"); ok {
		if n := dxf.ParseInt(v, -1); n > 0 && n <= 211 {
			po.defLW = float64(n) / 100
		}
	}
	return po, nil
}

// width is the stroke in millimetres for a line weight in hundredths of a millimetre (negative: the
// default one).
func (po plotOpts) width(lw int16) float64 {
	if !po.lineweights {
		return po.minLine
	}
	mm := po.defLW
	if lw >= 0 {
		mm = float64(lw) / 100
	}
	return math.Max(mm, po.minLine)
}

func (po plotOpts) colorOf(st Style) string {
	if po.color == "mono" {
		return "#000000"
	}
	col := st.Color
	if st.ACI == 7 {
		col = 0
	}
	if po.color == "gray" {
		r, g, b := float64(col>>16&0xff), float64(col>>8&0xff), float64(col&0xff)
		y := uint32(math.Round(0.299*r + 0.587*g + 0.114*b))
		col = y<<16 | y<<8 | y
	}
	return fmt.Sprintf("#%06x", col)
}

type plotSVG struct {
	d     *Drawing
	po    plotOpts
	defs  strings.Builder
	body  strings.Builder
	clips int
}

func plotNum(v float64) string { return dxf.FormatFloat(math.Round(v*1e4) / 1e4) }

// group writes primitives in sheet coordinates (y up: the group is flipped by its parent), with the
// dashes scaled by dash and, when clip is given, cut to that convex polygon by an SVG clip path.
func (ps *plotSVG) group(prims []RenderPrimitive, dash float64, clip *convex) {
	if len(prims) == 0 {
		return
	}
	d := ps.d
	if clip != nil {
		id := fmt.Sprintf("c%d", ps.clips)
		ps.clips++
		var pts []string
		for _, p := range clip.pts {
			pts = append(pts, plotNum(p.X)+","+plotNum(-p.Y))
		}
		fmt.Fprintf(&ps.defs, "<clipPath id=\"%s\"><polygon points=\"%s\"/></clipPath>\n", id, strings.Join(pts, " "))
		fmt.Fprintf(&ps.body, "<g clip-path=\"url(#%s)\">\n", id)
	}
	for _, p := range prims {
		if p.Style < 0 || p.Style >= len(d.styles) {
			continue
		}
		st := d.styles[p.Style]
		lw := int16(-3)
		if p.Style < len(d.styleLW) {
			lw = d.styleLW[p.Style]
		}
		sw := ps.po.width(lw)
		color := ps.po.colorOf(st)
		stroke := fmt.Sprintf("stroke=\"%s\" stroke-width=\"%s\" fill=\"none\" stroke-linecap=\"round\" stroke-linejoin=\"round\"", color, plotNum(sw))
		if len(st.Dash) > 0 {
			ds := make([]string, len(st.Dash))
			for i, v := range st.Dash {
				ds[i] = plotNum(math.Max(v*dash, sw*0.1))
			}
			stroke += " stroke-dasharray=\"" + strings.Join(ds, " ") + "\""
		}
		writeSVGPrim(&ps.body, p, plotNum, stroke, color, sw)
	}
	if clip != nil {
		ps.body.WriteString("</g>\n")
	}
}

// finish assembles the document: a page of W x H millimetres whose content (sheet coordinates, origin at
// the bottom left of the unrotated sheet w x h) is rotated by rot degrees counter-clockwise and cut to the
// printable rectangle.
func (ps *plotSVG) finish(w, h float64, rot int, printable geom.BBox, note string) string {
	pw, ph := w, h
	var tr string
	switch rot {
	case 90:
		pw, ph = h, w
		tr = fmt.Sprintf(" transform=\"translate(0 %s) rotate(-90)\"", plotNum(w))
	case 180:
		tr = fmt.Sprintf(" transform=\"translate(%s %s) rotate(180)\"", plotNum(w), plotNum(h))
	case 270:
		pw, ph = h, w
		tr = fmt.Sprintf(" transform=\"translate(%s 0) rotate(90)\"", plotNum(h))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"%smm\" height=\"%smm\" viewBox=\"0 0 %s %s\">\n", plotNum(pw), plotNum(ph), plotNum(pw), plotNum(ph))
	if note != "" {
		b.WriteString("<!-- " + note + " -->\n")
	}
	fmt.Fprintf(&b, "<rect x=\"0\" y=\"0\" width=\"%s\" height=\"%s\" fill=\"#ffffff\"/>\n", plotNum(pw), plotNum(ph))
	fmt.Fprintf(&b, "<defs>\n<clipPath id=\"page\"><rect x=\"%s\" y=\"%s\" width=\"%s\" height=\"%s\"/></clipPath>\n%s</defs>\n",
		plotNum(printable.MinX), plotNum(h-printable.MaxY), plotNum(printable.Width()), plotNum(printable.Height()), ps.defs.String())
	fmt.Fprintf(&b, "<g%s>\n<g clip-path=\"url(#page)\">\n<g transform=\"translate(0 %s)\">\n", tr, plotNum(h))
	b.WriteString(ps.body.String())
	b.WriteString("</g>\n</g>\n</g>\n</svg>\n")
	return b.String()
}

// Plot draws a layout or an area of the model on a sheet, as an SVG document in millimetres (width and
// height in mm, the viewBox in mm) that the print layer puts on a page of the same size. Strokes are
// physical (line weights in millimetres), not scaled; the dashes follow the scale. A plot that runs
// over the limits of a query fails with "too-large" and produces no file.
func (d *Drawing) Plot(req PlotRequest) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return "", ErrClosed
	}
	po, err := d.plotOpts(req)
	if err != nil {
		return "", err
	}
	switch req.Source {
	case "layout":
		return d.plotLayout(req, po)
	case "model", "":
		return d.plotModel(req, po)
	}
	return "", fmt.Errorf("invalid: source %q (layout or model)", req.Source)
}

func requestMargins(m []float64, w, h float64) (Margins, error) {
	if len(m) != 4 {
		return Margins{}, fmt.Errorf("invalid: margins are left, bottom, right, top")
	}
	for _, v := range m {
		if !finiteAll(v) || v < 0 {
			return Margins{}, fmt.Errorf("invalid: margin")
		}
	}
	mg := Margins{m[0], m[1], m[2], m[3]}
	if mg.Left+mg.Right >= w || mg.Top+mg.Bottom >= h {
		return Margins{}, fmt.Errorf("invalid: the margins leave no printable area")
	}
	return mg, nil
}

func (d *Drawing) plotRC() *rctx {
	const ppu = 100 // a sagitta of 0.0035 mm on paper
	return &rctx{d: d, ppu: ppu, tol: 0.35 / ppu, noLOD: true, budget: maxPrimitives, visits: maxVisits, hatch: true}
}

func (d *Drawing) plotLayout(req PlotRequest, po plotOpts) (string, error) {
	r, err := d.layoutNamed(req.Layout)
	if err != nil {
		return "", err
	}
	li := d.layoutInfo(r)
	w, h := li.Paper.W, li.Paper.H
	mg := li.Paper.Margins
	if req.Margins != nil {
		if mg, err = requestMargins(req.Margins, w, h); err != nil {
			return "", err
		}
	}
	printable := geom.BBox{MinX: mg.Left, MinY: mg.Bottom, MaxX: w - mg.Right, MaxY: h - mg.Top}
	sheet := geom.BBox{MinX: 0, MinY: 0, MaxX: w, MaxY: h}
	rc := d.plotRC()
	rc.view = sheet
	ps := &plotSVG{d: d, po: po}
	vps := d.viewportsOf(r)
	for _, v := range vps {
		if v.info.System || !v.info.On || v.info.Frame {
			continue
		}
		if l := d.layerFor(v.pe.e.layer); l != nil && !l.visible() {
			continue
		}
		rc.out, rc.paperOK = nil, false
		d.renderViewport(rc, v, sheet)
		clip := v.clip
		ps.group(rc.out, v.info.Scale, &clip)
	}
	rc.out, rc.paperOK, rc.frozen = nil, true, nil
	clips := clipRefs(vps)
	for _, pe := range d.layoutEnts(r) {
		if clips[pe.e.handle] || pe.e.obj.Type() == "VIEWPORT" {
			continue
		}
		rc.id, rc.hash = pe.e.handle, 0
		rc.renderEnt(pe.e, geom.Identity, nil, 0)
	}
	if sectionOf(&r.obj, markPlot).int(70, 0)&1 != 0 { // the layout asks for the frames of its viewports
		for _, v := range vps {
			if !v.info.System && !strings.EqualFold(v.info.Layer, "Defpoints") {
				if l := d.layerFor(v.pe.e.layer); l == nil || l.visible() {
					rc.poly(v.border(), true, d.styleIndex(d.resolve(v.pe.e, nil)))
				}
			}
		}
	}
	if rc.cut {
		return "", codedf("too-large", "the layout has more to draw than a plot can hold")
	}
	ps.group(rc.out, 1, nil)
	return ps.finish(w, h, li.Rotation, printable, ""), nil
}

func (d *Drawing) plotArea(req PlotRequest) (geom.BBox, error) {
	ext := d.extents()
	if !ext.Finite() || ext.Empty() {
		ext = geom.BBox{MinX: 0, MinY: 0, MaxX: 100, MaxY: 100}
	}
	var a geom.BBox
	switch req.Area {
	case "", "extents":
		a = ext
	case "limits":
		lo, ok1 := d.file.HeaderVar("$LIMMIN")
		hi, ok2 := d.file.HeaderVar("$LIMMAX")
		a = ext
		if ok1 && ok2 && len(lo) >= 2 && len(hi) >= 2 {
			l := geom.BoxOf(geom.Pt{X: dxf.ParseFloat(lo[0].Value, 0), Y: dxf.ParseFloat(lo[1].Value, 0)}, geom.Pt{X: dxf.ParseFloat(hi[0].Value, 0), Y: dxf.ParseFloat(hi[1].Value, 0)})
			if l.Finite() && !l.Empty() && l.Width() > 0 && l.Height() > 0 {
				a = l
			}
		}
	case "display":
		a = ext
		if d.view.valid {
			if v := boxOfQuery(d.view.q); v.Finite() && !v.Empty() && v.Width() > 0 && v.Height() > 0 {
				a = v
			}
		}
	case "window":
		if len(req.Window) != 4 || !finiteAll(req.Window...) {
			return a, fmt.Errorf("invalid: window is x1 y1 x2 y2")
		}
		a = geom.BoxOf(geom.Pt{X: req.Window[0], Y: req.Window[1]}, geom.Pt{X: req.Window[2], Y: req.Window[3]})
	default:
		return a, fmt.Errorf("invalid: area %q (extents, limits, display or window)", req.Area)
	}
	if !(a.Width() > 0) {
		a.MinX, a.MaxX = a.MinX-0.5, a.MaxX+0.5
	}
	if !(a.Height() > 0) {
		a.MinY, a.MaxY = a.MinY-0.5, a.MaxY+0.5
	}
	if a.Width() < minDim || a.Height() < minDim || a.Width() > 1e15 || a.Height() > 1e15 {
		return a, fmt.Errorf("invalid: plot area out of range")
	}
	return a, nil
}

func (d *Drawing) plotModel(req PlotRequest, po plotOpts) (string, error) {
	area, err := d.plotArea(req)
	if err != nil {
		return "", err
	}
	aw, ah := area.Width(), area.Height()
	w, h := 297.0, 210.0
	if req.Paper != nil {
		var ok bool
		if w, h, ok = req.Paper.dims(); !ok {
			return "", fmt.Errorf("invalid: paper size (a name of the list or sides from %g mm to %g m)", minPaperMM, maxPaperMM/1000)
		}
	}
	switch req.Orientation {
	case "landscape":
		w, h = math.Max(w, h), math.Min(w, h)
	case "portrait":
		w, h = math.Min(w, h), math.Max(w, h)
	case "":
		if ah > aw {
			w, h = math.Min(w, h), math.Max(w, h)
		} else {
			w, h = math.Max(w, h), math.Min(w, h)
		}
	default:
		return "", fmt.Errorf("invalid: orientation %q (portrait or landscape)", req.Orientation)
	}
	mg := Margins{}
	if req.Margins != nil {
		if mg, err = requestMargins(req.Margins, w, h); err != nil {
			return "", err
		}
	}
	printable := geom.BBox{MinX: mg.Left, MinY: mg.Bottom, MaxX: w - mg.Right, MaxY: h - mg.Top}
	pw, ph := printable.Width(), printable.Height()
	var k float64
	note := ""
	if sc := req.Scale; sc == nil || (sc.Num == 0 && sc.Den == 0) {
		k = math.Min(pw/aw, ph/ah)
	} else {
		if !finiteAll(sc.Num, sc.Den) || !(sc.Num > 0) || !(sc.Den > 0) {
			return "", fmt.Errorf("invalid: scale (num and den above zero)")
		}
		k = sc.Num / sc.Den * unitMM(d.units)
		if d.units == 0 {
			note = "the drawing has no units: a drawing unit is taken as one millimetre"
		}
	}
	if !(k > 0) || k-k != 0 || k*math.Max(aw, ah) > 1e9 || k*math.Max(aw, ah) < 1e-9 {
		return "", fmt.Errorf("invalid: scale out of range")
	}
	center := req.Center == nil || *req.Center
	ox, oy := printable.MinX, printable.MinY
	if center {
		ox += (pw - aw*k) / 2
		oy += (ph - ah*k) / 2
	}
	if req.Offset != nil {
		if len(req.Offset) != 2 || !finiteAll(req.Offset...) {
			return "", fmt.Errorf("invalid: offset is x y in millimetres")
		}
		ox += req.Offset[0]
		oy += req.Offset[1]
	}
	xf := geom.Translate(-area.MinX, -area.MinY).Then(geom.ScaleAbout(k, k, geom.Pt{})).Then(geom.Translate(ox, oy))
	clipBox := geom.BBox{MinX: ox, MinY: oy, MaxX: ox + aw*k, MaxY: oy + ah*k}
	rc := d.plotRC()
	rc.view = clipBox
	for _, rid := range d.visibleRids(area.Expand(1e-6)) {
		e := d.byRid[rid]
		if l := d.layerFor(e.layer); l != nil && !l.visible() {
			continue
		}
		rc.id, rc.hash = e.handle, 0
		rc.renderEnt(e, xf, nil, 0)
		if rc.budget <= 0 {
			break
		}
	}
	if rc.cut {
		return "", codedf("too-large", "the drawing has more to draw than a plot can hold")
	}
	ps := &plotSVG{d: d, po: po}
	cl, _ := newConvex([]geom.Pt{{X: clipBox.MinX, Y: clipBox.MinY}, {X: clipBox.MaxX, Y: clipBox.MinY}, {X: clipBox.MaxX, Y: clipBox.MaxY}, {X: clipBox.MinX, Y: clipBox.MaxY}})
	ps.group(rc.out, k, &cl)
	return ps.finish(w, h, 0, printable, note), nil
}
