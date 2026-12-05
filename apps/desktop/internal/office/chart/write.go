package chart

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type typeDef struct {
	family   string // bar, line, area, pie, doughnut, scatter
	dir      string
	grouping string
	markers  bool // line: markers; scatter: markers drawn
	scatter  string
	lines    bool // scatter: a line joins the points
	smooth   bool
}

var typeDefs = map[string]typeDef{
	TypeColumn:          {family: "bar", dir: "col", grouping: "clustered"},
	TypeColumnStacked:   {family: "bar", dir: "col", grouping: "stacked"},
	TypeColumnPercent:   {family: "bar", dir: "col", grouping: "percentStacked"},
	TypeBar:             {family: "bar", dir: "bar", grouping: "clustered"},
	TypeBarStacked:      {family: "bar", dir: "bar", grouping: "stacked"},
	TypeBarPercent:      {family: "bar", dir: "bar", grouping: "percentStacked"},
	TypeLine:            {family: "line", grouping: "standard"},
	TypeLineMarkers:     {family: "line", grouping: "standard", markers: true},
	TypeLineStacked:     {family: "line", grouping: "stacked"},
	TypeArea:            {family: "area", grouping: "standard"},
	TypeAreaStacked:     {family: "area", grouping: "stacked"},
	TypeAreaPercent:     {family: "area", grouping: "percentStacked"},
	TypePie:             {family: "pie"},
	TypeDoughnut:        {family: "doughnut"},
	TypeScatter:         {family: "scatter", scatter: "lineMarker", markers: true},
	TypeScatterLines:    {family: "scatter", scatter: "lineMarker", markers: true, lines: true},
	TypeScatterSmooth:   {family: "scatter", scatter: "smoothMarker", markers: true, lines: true, smooth: true},
	TypeScatterNoMarker: {family: "scatter", scatter: "lineMarker", lines: true},
}

// Types lists the type names New and Patch.Type accept.
func Types() []string {
	return []string{TypeColumn, TypeColumnStacked, TypeColumnPercent, TypeBar, TypeBarStacked, TypeBarPercent, TypeLine, TypeLineMarkers, TypeLineStacked,
		TypeArea, TypeAreaStacked, TypeAreaPercent, TypePie, TypeDoughnut, TypeScatter, TypeScatterLines, TypeScatterSmooth, TypeScatterNoMarker}
}

var (
	orderChart = []string{"title", "autoTitleDeleted", "pivotFmts", "view3D", "floor", "sideWall", "backWall", "plotArea", "legend", "plotVisOnly", "dispBlanksAs", "showDLblsOverMax", "extLst"}
	orderLegen = []string{"legendPos", "legendEntry", "layout", "overlay", "spPr", "txPr", "extLst"}
	orderAxis  = []string{"axId", "scaling", "delete", "axPos", "majorGridlines", "minorGridlines", "title", "numFmt", "majorTickMark", "minorTickMark", "tickLblPos", "spPr", "txPr", "crossAx", "crosses", "crossesAt", "auto", "crossBetween", "lblAlgn", "lblOffset", "noMultiLvlLbl", "majorUnit", "minorUnit", "dispUnits", "extLst"}
	orderTitle = []string{"tx", "layout", "overlay", "spPr", "txPr", "extLst"}
	orderSer   = map[string][]string{
		"bar":      {"idx", "order", "tx", "spPr", "invertIfNegative", "pictureOptions", "dPt", "dLbls", "trendline", "errBars", "cat", "val", "shape", "extLst"},
		"line":     {"idx", "order", "tx", "spPr", "marker", "dPt", "dLbls", "trendline", "errBars", "cat", "val", "smooth", "extLst"},
		"area":     {"idx", "order", "tx", "spPr", "pictureOptions", "dPt", "dLbls", "trendline", "errBars", "cat", "val", "extLst"},
		"pie":      {"idx", "order", "tx", "spPr", "explosion", "dPt", "dLbls", "cat", "val", "extLst"},
		"doughnut": {"idx", "order", "tx", "spPr", "explosion", "dPt", "dLbls", "cat", "val", "extLst"},
		"scatter":  {"idx", "order", "tx", "spPr", "marker", "dPt", "dLbls", "trendline", "errBars", "xVal", "yVal", "smooth", "extLst"},
	}
	orderPlot = map[string][]string{
		"bar":      {"barDir", "grouping", "varyColors", "ser", "dLbls", "gapWidth", "overlap", "serLines", "axId", "extLst"},
		"line":     {"grouping", "varyColors", "ser", "dLbls", "dropLines", "hiLowLines", "upDownBars", "marker", "smooth", "axId", "extLst"},
		"area":     {"grouping", "varyColors", "ser", "dLbls", "dropLines", "axId", "extLst"},
		"pie":      {"varyColors", "ser", "dLbls", "firstSliceAng", "extLst"},
		"doughnut": {"varyColors", "ser", "dLbls", "firstSliceAng", "holeSize", "extLst"},
		"scatter":  {"scatterStyle", "varyColors", "ser", "dLbls", "axId", "extLst"},
	}
)

func inList(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func cv(local, val string) *node { return newElem("c", local, "val", val) }

func rgbOK(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	_, err := strconv.ParseUint(s[1:], 16, 32)
	return err == nil
}

// SeriesColors is the automatic palette of a new chart (the Office accent colors), used so that the
// colors of a new chart do not depend on the theme of the workbook.
var SeriesColors = []string{"#4472c4", "#ed7d31", "#a5a5a5", "#ffc000", "#5b9bd5", "#70ad47", "#264478", "#9e480e"}

func isFillFamily(f string) bool { return f == "bar" || f == "area" || f == "pie" || f == "doughnut" }

func solid(rgb string) *node {
	return newElem("a", "solidFill").add(newElem("a", "srgbClr", "val", strings.ToUpper(rgb[1:])))
}

func seriesSpPr(d typeDef, color string) *node {
	sp := newElem("c", "spPr")
	sp.prefix, sp.space = "c", nsC
	switch {
	case isFillFamily(d.family):
		if color != "" {
			sp.add(solid(color))
		}
	case d.family == "scatter" && !d.lines:
		sp.add(newElem("a", "ln", "w", "19050").add(newElem("a", "noFill")))
	default:
		ln := newElem("a", "ln", "w", "28575", "cap", "rnd")
		if color != "" {
			ln.add(solid(color))
		}
		ln.add(newElem("a", "round"))
		sp.add(ln)
	}
	if len(sp.kids) == 0 {
		return nil
	}
	return sp
}

func markerNode(d typeDef, color string) *node {
	if !d.markers {
		return newElem("c", "marker").add(cv("symbol", "none"))
	}
	m := newElem("c", "marker").add(cv("symbol", "circle"), cv("size", "5"))
	if color != "" {
		m.add(newElem("c", "spPr").add(solid(color), newElem("a", "ln", "w", "9525").add(solid(color))))
	}
	return m
}

func numPts(n *node, d *Data) {
	n.add(cv("ptCount", strconv.Itoa(d.Len())))
	if d.Kind == "str" {
		for i, s := range d.Str {
			n.add(newElem("c", "pt", "idx", strconv.Itoa(i)).add(newElem("c", "v").add(newText(s))))
		}
		return
	}
	for i, v := range d.Num {
		if v != nil {
			n.add(newElem("c", "pt", "idx", strconv.Itoa(i)).add(newElem("c", "v").add(newText(strconv.FormatFloat(*v, 'g', -1, 64)))))
		}
	}
}

// dataNode builds the holder element (c:cat, c:val, c:xVal, c:yVal, c:tx) for a sequence.
func dataNode(holder string, d *Data) *node {
	h := newElem("c", holder)
	str := d.Kind == "str"
	switch {
	case d.F != "" && str:
		sc := newElem("c", "strCache")
		numPts(sc, d)
		h.add(newElem("c", "strRef").add(newElem("c", "f").add(newText(d.F)), sc))
	case d.F != "":
		nc := newElem("c", "numCache").add(newElem("c", "formatCode").add(newText(orStr(d.Fmt, "General"))))
		numPts(nc, d)
		h.add(newElem("c", "numRef").add(newElem("c", "f").add(newText(d.F)), nc))
	case str:
		sl := newElem("c", "strLit")
		numPts(sl, d)
		h.add(sl)
	default:
		nl := newElem("c", "numLit").add(newElem("c", "formatCode").add(newText(orStr(d.Fmt, "General"))))
		numPts(nl, d)
		h.add(nl)
	}
	return h
}

func orStr(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func nameNode(name, ref string) *node {
	tx := newElem("c", "tx")
	if ref == "" {
		return tx.add(newElem("c", "v").add(newText(name)))
	}
	sc := newElem("c", "strCache").add(cv("ptCount", "1"), newElem("c", "pt", "idx", "0").add(newElem("c", "v").add(newText(name))))
	return tx.add(newElem("c", "strRef").add(newElem("c", "f").add(newText(ref)), sc))
}

func titleNode(text string, rpr, ppr *node) *node {
	rich := newElem("c", "rich").add(newElem("a", "bodyPr"), newElem("a", "lstStyle"))
	for _, line := range strings.Split(text, "\n") {
		p := newElem("a", "p")
		if ppr != nil {
			p.add(ppr)
		}
		r := newElem("a", "r")
		if rpr != nil {
			r.add(rpr)
		} else {
			r.add(newElem("a", "rPr", "lang", "en-US"))
		}
		p.add(r.add(newElem("a", "t").add(newText(line))))
		rich.add(p)
	}
	return newElem("c", "title").add(newElem("c", "tx").add(rich), cv("overlay", "0"))
}

func axisNode(kind string, id, cross uint32, pos, title string, grid bool, crossBetween string) *node {
	ax := newElem("c", kind)
	ax.add(cv("axId", strconv.FormatUint(uint64(id), 10)), newElem("c", "scaling").add(cv("orientation", "minMax")), cv("delete", "0"), cv("axPos", pos))
	if grid {
		ax.add(newElem("c", "majorGridlines"))
	}
	if title != "" {
		ax.add(titleNode(title, nil, nil))
	}
	ax.add(newElem("c", "numFmt", "formatCode", "General", "sourceLinked", "1"), cv("majorTickMark", "out"), cv("minorTickMark", "none"), cv("tickLblPos", "nextTo"),
		cv("crossAx", strconv.FormatUint(uint64(cross), 10)), cv("crosses", "autoZero"))
	if kind == "catAx" {
		ax.add(cv("auto", "1"), cv("lblAlgn", "ctr"), cv("lblOffset", "100"), cv("noMultiLvlLbl", "0"))
	} else {
		ax.add(cv("crossBetween", crossBetween))
	}
	return ax
}

const (
	axIDa = uint32(500000001)
	axIDb = uint32(500000002)
)

// axesFor builds the axes of a family.
func axesFor(d typeDef, catTitle, valTitle string) []*node {
	switch d.family {
	case "pie", "doughnut":
		return nil
	case "scatter":
		return []*node{axisNode("valAx", axIDa, axIDb, "b", catTitle, false, "midCat"), axisNode("valAx", axIDb, axIDa, "l", valTitle, true, "midCat")}
	}
	catPos, valPos := "b", "l"
	if d.dir == "bar" {
		catPos, valPos = "l", "b"
	}
	return []*node{axisNode("catAx", axIDa, axIDb, catPos, catTitle, false, ""), axisNode("valAx", axIDb, axIDa, valPos, valTitle, true, "between")}
}

type serParts struct {
	name           *node // c:tx
	cat, val       *node // holders, already named for the target family
	spPr           *node
	marker, smooth *node
	keep           []*node // dPt, dLbls, trendline, errBars, extLst...
}

// assembleSeries puts the parts in schema order, dropping what the family does not allow.
func assembleSeries(d typeDef, idx, order int, p serParts) *node {
	ser := newElem("c", "ser")
	ord := orderSer[d.family]
	ser.add(cv("idx", strconv.Itoa(idx)), cv("order", strconv.Itoa(order)))
	put := func(n *node) {
		if n != nil && inList(ord, n.local) {
			ser.insertOrdered(n, ord)
		}
	}
	put(p.name)
	put(p.spPr)
	put(p.marker)
	put(p.smooth)
	for _, k := range p.keep {
		put(k)
	}
	put(p.cat)
	put(p.val)
	if d.family == "bar" {
		ser.insertOrdered(cv("invertIfNegative", "0"), ord)
	}
	return ser
}

func plotShell(d typeDef, axIDs []uint32) *node {
	pl := newElem("c", d.family+"Chart")
	ord := orderPlot[d.family]
	put := func(n *node) { pl.insertOrdered(n, ord) }
	switch d.family {
	case "bar":
		put(cv("barDir", d.dir))
		put(cv("grouping", d.grouping))
		put(cv("varyColors", "0"))
		put(cv("gapWidth", "150"))
		if d.grouping != "clustered" {
			put(cv("overlap", "100"))
		}
	case "line":
		put(cv("grouping", d.grouping))
		put(cv("varyColors", "0"))
		put(cv("marker", "1"))
	case "area":
		put(cv("grouping", d.grouping))
		put(cv("varyColors", "0"))
	case "pie":
		put(cv("varyColors", "1"))
		put(cv("firstSliceAng", "0"))
	case "doughnut":
		put(cv("varyColors", "1"))
		put(cv("firstSliceAng", "0"))
		put(cv("holeSize", "50"))
	case "scatter":
		put(cv("scatterStyle", d.scatter))
		put(cv("varyColors", "0"))
	}
	for _, id := range axIDs {
		put(cv("axId", strconv.FormatUint(uint64(id), 10)))
	}
	return pl
}

// Spec describes a new chart.
type Spec struct {
	Type     string
	Title    string
	CatTitle string
	ValTitle string
	Legend   string // "" none, else r, l, t, b, tr
	Series   []Series
	// PlotVisOnly and DispBlanksAs default to true and "gap".
	ShowHidden bool
}

// seriesFromData builds a series element from a model series with its data already attached.
func seriesFromModel(d typeDef, i int, s Series, color string) (*node, error) {
	p := serParts{}
	if s.Name != "" || s.NameRef != "" {
		p.name = nameNode(s.Name, s.NameRef)
	}
	p.spPr = seriesSpPr(d, color)
	switch d.family {
	case "line":
		p.marker = markerNode(d, color)
		p.smooth = cv("smooth", "0")
	case "scatter":
		p.marker = markerNode(d, color)
		p.smooth = cv("smooth", map[bool]string{true: "1", false: "0"}[d.smooth])
	}
	x, y := s.Cat, s.Val
	if d.family == "scatter" {
		x, y = s.XVal, s.YVal
	}
	if y == nil {
		return nil, errors.New("invalid-document: a series has no values")
	}
	hold := [2]string{"cat", "val"}
	if d.family == "scatter" {
		hold = [2]string{"xVal", "yVal"}
	}
	if x != nil {
		p.cat = dataNode(hold[0], x)
	}
	p.val = dataNode(hold[1], y)
	return assembleSeries(d, i, i, p), nil
}

// New builds a chart part from a Spec.
func New(sp Spec) ([]byte, error) {
	d, ok := typeDefs[sp.Type]
	if !ok {
		return nil, fmt.Errorf("invalid-document: unknown chart type %q", sp.Type)
	}
	if len(sp.Series) == 0 {
		return nil, errors.New("invalid-document: a chart needs at least one series")
	}
	if len(sp.Series) > MaxSeries {
		return nil, fmt.Errorf("too-large: a chart has at most %d series", MaxSeries)
	}
	var ids []uint32
	if d.family != "pie" && d.family != "doughnut" {
		ids = []uint32{axIDa, axIDb}
	}
	plot := plotShell(d, ids)
	n := len(sp.Series)
	if d.family == "pie" || d.family == "doughnut" {
		n = 1
	}
	for i := 0; i < n; i++ {
		s := sp.Series[i]
		col := s.Color
		if !rgbOK(col) {
			col = SeriesColors[i%len(SeriesColors)]
		}
		if d.family == "pie" || d.family == "doughnut" {
			col = ""
		}
		ser, err := seriesFromModel(d, i, s, col)
		if err != nil {
			return nil, err
		}
		plot.insertOrdered(ser, orderPlot[d.family])
	}
	pa := newElem("c", "plotArea").add(newElem("c", "layout"), plot)
	pa.kids = append(pa.kids, axesFor(d, sp.CatTitle, sp.ValTitle)...)
	ch := newElem("c", "chart")
	if sp.Title != "" {
		ch.add(titleNode(sp.Title, nil, nil), cv("autoTitleDeleted", "0"))
	} else {
		ch.add(cv("autoTitleDeleted", "1"))
	}
	ch.add(pa)
	if sp.Legend != "" {
		ch.add(newElem("c", "legend").add(cv("legendPos", legendPos(sp.Legend)), cv("overlay", "0")))
	}
	ch.add(cv("plotVisOnly", map[bool]string{true: "0", false: "1"}[sp.ShowHidden]), cv("dispBlanksAs", "gap"))
	root := newElem("c", "chartSpace", "xmlns:c", nsC)
	root.attrs = []attr{{prefix: "xmlns", local: "c", value: nsC}, {prefix: "xmlns", local: "a", value: nsA}, {prefix: "xmlns", local: "r", value: nsR}}
	root.add(cv("roundedCorners", "0"), ch)
	return root.bytes(), nil
}

func legendPos(p string) string {
	switch p {
	case "r", "l", "t", "b", "tr":
		return p
	}
	return "r"
}

var errUnsupported = errors.New("unsupported: this chart cannot be changed here (it is a combination, a type the editor does not draw, or bound to a pivot table)")

// Apply changes a chart part by patch: the elements the patch names change and everything else is
// written back as it was. resolve (may be nil) supplies the cache of the references the patch
// introduces and refreshes the other caches. Only the c:chartSpace format is changed; a patch that
// changes the type or the series of a chart that is not editable gives an "unsupported:" error.
func Apply(data []byte, p Patch, resolve Resolver) ([]byte, error) {
	root, err := parseXML(data)
	if err != nil {
		return nil, err
	}
	if !root.is(nsC, "chartSpace") {
		return nil, errors.New("unsupported: only a c:chartSpace chart can be changed here")
	}
	ch := root.c("chart")
	if ch == nil {
		return nil, errInvalid("the chart has no c:chart element")
	}
	if !root.ensureNS("c", nsC) || !root.ensureNS("a", nsA) {
		return nil, errors.New("unsupported: the chart binds the prefix c or a to another namespace")
	}
	m := readC(root)
	pa := ch.c("plotArea")
	if p.Type != nil || p.Series != nil {
		if !m.Editable || pa == nil {
			return nil, errUnsupported
		}
		if err := retype(pa, m, p, resolve); err != nil {
			return nil, err
		}
	}
	if p.Title != nil {
		setTitle(ch, *p.Title)
	}
	if p.Legend != nil {
		setLegend(ch, *p.Legend)
	}
	if p.PlotVisOnly != nil {
		ch.replaceChild("plotVisOnly", cv("plotVisOnly", map[bool]string{true: "1", false: "0"}[*p.PlotVisOnly]), orderChart)
	}
	if p.DispBlanksAs != nil {
		switch *p.DispBlanksAs {
		case "gap", "zero", "span":
			ch.replaceChild("dispBlanksAs", cv("dispBlanksAs", *p.DispBlanksAs), orderChart)
		default:
			return nil, fmt.Errorf("invalid-document: dispBlanksAs %q", *p.DispBlanksAs)
		}
	}
	if (p.CatTitle != nil || p.ValTitle != nil) && pa != nil {
		var axes []*node
		for _, k := range pa.kids {
			if k.kind == kElem && k.space == nsC && strings.HasSuffix(k.local, "Ax") {
				axes = append(axes, k)
			}
		}
		if len(axes) >= 1 && p.CatTitle != nil {
			setAxisTitle(axes[0], *p.CatTitle)
		}
		if len(axes) >= 2 && p.ValTitle != nil {
			setAxisTitle(axes[1], *p.ValTitle)
		}
	}
	if resolve != nil && pa != nil {
		refreshCaches(pa, resolve)
	}
	out := root.bytes()
	if _, err := parseXML(out); err != nil {
		return nil, fmt.Errorf("invalid-document: the changed chart does not parse: %w", err)
	}
	return out, nil
}

func setTitle(ch *node, text string) {
	old := ch.c("title")
	if text == "" {
		ch.replaceChild("title", nil, orderChart)
		ch.replaceChild("autoTitleDeleted", cv("autoTitleDeleted", "1"), orderChart)
		return
	}
	var rpr, ppr *node
	if old != nil {
		if p := old.c("tx", "rich"); p != nil {
			if para := p.child(nsA, "p"); para != nil {
				ppr = para.child(nsA, "pPr")
				if r := para.child(nsA, "r"); r != nil {
					rpr = r.child(nsA, "rPr")
				}
			}
		}
	}
	n := titleNode(text, rpr, ppr)
	if old != nil {
		// keep the layout, the shape and the text properties of the title
		for _, k := range old.kids {
			if k.kind == kElem && (k.is(nsC, "layout") || k.is(nsC, "spPr") || k.is(nsC, "txPr") || k.is(nsC, "extLst")) {
				n.insertOrdered(k, orderTitle)
			} else if k.is(nsC, "overlay") {
				n.replaceChild("overlay", k, orderTitle)
			}
		}
	}
	ch.replaceChild("title", n, orderChart)
	if ad := ch.c("autoTitleDeleted"); ad != nil {
		ad.setAttr("val", "0")
	}
}

func setAxisTitle(ax *node, text string) {
	if text == "" {
		ax.replaceChild("title", nil, orderAxis)
		return
	}
	old := ax.c("title")
	var rpr, ppr *node
	if old != nil {
		if para := old.c("tx", "rich").child(nsA, "p"); para != nil {
			ppr = para.child(nsA, "pPr")
			if r := para.child(nsA, "r"); r != nil {
				rpr = r.child(nsA, "rPr")
			}
		}
	}
	ax.replaceChild("title", titleNode(text, rpr, ppr), orderAxis)
}

func setLegend(ch *node, pos string) {
	if pos == "" {
		ch.replaceChild("legend", nil, orderChart)
		return
	}
	pos = legendPos(pos)
	lg := ch.c("legend")
	if lg == nil {
		ch.replaceChild("legend", newElem("c", "legend").add(cv("legendPos", pos), cv("overlay", "0")), orderChart)
		return
	}
	lg.replaceChild("legendPos", cv("legendPos", pos), orderLegen)
}

// retype rebuilds the plot of an editable chart for the new type and/or the new series list.
func retype(pa *node, m *Chart, p Patch, resolve Resolver) error {
	var oldPlot *node
	for _, k := range pa.kids {
		if k.kind == kElem && k.space == nsC && plotFamilies[k.local] {
			oldPlot = k
		}
	}
	if oldPlot == nil || len(m.Plots) != 1 {
		return errUnsupported
	}
	typ := m.Kind
	if p.Type != nil && *p.Type != "" {
		typ = *p.Type
	}
	d, ok := typeDefs[typ]
	if !ok {
		return fmt.Errorf("invalid-document: unknown chart type %q", typ)
	}
	oldSers := oldPlot.childrenNamed(nsC, "ser")
	oldByIdx := map[int]*node{}
	for i, s := range oldSers {
		idx := i
		if v := intVal(s.c("idx")); v != nil {
			idx = *v
		}
		oldByIdx[idx] = s
	}
	var specs []SeriesSpec
	if p.Series != nil {
		specs = *p.Series
	} else {
		for i := range m.Plots[0].Series {
			from := m.Plots[0].Series[i].Idx
			specs = append(specs, SeriesSpec{From: &from})
		}
	}
	if len(specs) == 0 {
		return errors.New("invalid-document: a chart needs at least one series")
	}
	if len(specs) > MaxSeries {
		return fmt.Errorf("too-large: a chart has at most %d series", MaxSeries)
	}
	if (d.family == "pie" || d.family == "doughnut") && len(specs) > 1 {
		specs = specs[:1]
	}
	sameFamily := m.Plots[0].Type == d.family
	// the axes
	var ids []uint32
	var axes []*node
	oldAxes := []*node{}
	for _, k := range pa.kids {
		if k.kind == kElem && k.space == nsC && strings.HasSuffix(k.local, "Ax") {
			oldAxes = append(oldAxes, k)
		}
	}
	famCat := func(f string) bool { return f == "bar" || f == "line" || f == "area" }
	switch {
	case d.family == "pie" || d.family == "doughnut":
	case sameFamily || (famCat(d.family) && famCat(m.Plots[0].Type)):
		ids = m.Plots[0].AxisIDs
		if d.family == "bar" && len(oldAxes) == 2 {
			pos := [2]string{"b", "l"}
			if d.dir == "bar" {
				pos = [2]string{"l", "b"}
			}
			for i, ax := range oldAxes {
				ax.replaceChild("axPos", cv("axPos", pos[i]), orderAxis)
			}
		}
	default:
		axes = axesFor(d, "", "")
		ids = []uint32{axIDa, axIDb}
	}
	// the series
	newPlot := plotShell(d, ids)
	if sameFamily {
		// keep the group-level settings the type does not decide (gap width, labels, extLst...)
		newPlot = oldPlot.shallowCopy()
		newPlot.kids = nil
		for _, k := range oldPlot.kids {
			if k.kind != kElem || !k.is(nsC, k.local) || k.local == "ser" {
				continue
			}
			newPlot.kids = append(newPlot.kids, k)
		}
		setPlotType(newPlot, d)
	}
	for i, sp := range specs {
		var old *node
		if sp.From != nil {
			old = oldByIdx[*sp.From]
			if old == nil {
				return fmt.Errorf("invalid-document: the series %d does not exist", *sp.From)
			}
		}
		ser, err := rebuildSeries(d, m.Plots[0].Type, i, sp, old, resolve)
		if err != nil {
			return err
		}
		newPlot.insertOrdered(ser, orderPlot[d.family])
	}
	// replace in the plot area: the plot takes the place of the old one, the axes follow it
	var kids []*node
	placed := false
	for _, k := range pa.kids {
		switch {
		case k == oldPlot:
			kids = append(kids, newPlot)
			placed = true
		case k.kind == kElem && k.space == nsC && strings.HasSuffix(k.local, "Ax") && axes != nil:
			// dropped: the new axes are added below
		case k.kind == kElem && k.space == nsC && strings.HasSuffix(k.local, "Ax") && (d.family == "pie" || d.family == "doughnut"):
		default:
			kids = append(kids, k)
		}
	}
	if !placed {
		return errUnsupported
	}
	if axes != nil {
		// the axes go after the last plot and before dTable, spPr, extLst
		at := len(kids)
		for i, k := range kids {
			if k.kind == kElem && (k.local == "dTable" || k.local == "spPr" || k.local == "extLst" || k.local == "txPr") {
				at = i
				break
			}
		}
		kids = append(kids[:at:at], append(axes, kids[at:]...)...)
	}
	pa.kids = kids
	return nil
}

func (n *node) shallowCopy() *node {
	c := *n
	c.attrs = append([]attr(nil), n.attrs...)
	return &c
}

// setPlotType sets the type-level elements of an existing plot of the same family.
func setPlotType(pl *node, d typeDef) {
	ord := orderPlot[d.family]
	switch d.family {
	case "bar":
		pl.replaceChild("barDir", cv("barDir", d.dir), ord)
		pl.replaceChild("grouping", cv("grouping", d.grouping), ord)
		if d.grouping == "clustered" {
			if ov := pl.c("overlap"); ov != nil && ov.val() == "100" {
				pl.replaceChild("overlap", nil, ord)
			}
		} else {
			pl.replaceChild("overlap", cv("overlap", "100"), ord)
		}
	case "line", "area":
		pl.replaceChild("grouping", cv("grouping", d.grouping), ord)
	case "scatter":
		pl.replaceChild("scatterStyle", cv("scatterStyle", d.scatter), ord)
	}
}

var hexColorRe = regexp.MustCompile("^#[0-9a-fA-F]{6}$")

// rebuildSeries makes the series element for a spec, taking from old what the spec leaves alone.
func rebuildSeries(d typeDef, oldFamily string, i int, sp SeriesSpec, old *node, resolve Resolver) (*node, error) {
	p := serParts{}
	// name
	switch {
	case sp.NameRef != "":
		name := sp.Name
		if resolve != nil {
			if v, ok := resolve(sp.NameRef, false); ok && len(v.Str) > 0 {
				name = v.Str[0]
			}
		}
		p.name = nameNode(name, sp.NameRef)
	case sp.Name != "":
		p.name = nameNode(sp.Name, "")
	case old != nil && old.c("tx") != nil:
		p.name = old.c("tx")
	}
	// data
	xRef, yRef := sp.Cat, sp.Val
	if d.family == "scatter" {
		xRef, yRef = sp.XVal, sp.YVal
		if xRef == "" {
			xRef = sp.Cat
		}
		if yRef == "" {
			yRef = sp.Val
		}
	} else {
		if xRef == "" {
			xRef = sp.XVal
		}
		if yRef == "" {
			yRef = sp.YVal
		}
	}
	hold := [2]string{"cat", "val"}
	if d.family == "scatter" {
		hold = [2]string{"xVal", "yVal"}
	}
	mk := func(holder, ref string, numeric bool, oldNames ...string) *node {
		if ref != "" {
			dd := Data{F: ref, Kind: map[bool]string{true: "num", false: "str"}[numeric]}
			if resolve != nil {
				if v, ok := resolve(ref, numeric); ok {
					dd = v
					dd.F = ref
				}
			}
			return dataNode(holder, &dd)
		}
		if old != nil {
			for _, on := range oldNames {
				if o := old.c(on); o != nil {
					c := o.deepCopy()
					c.local = holder
					return c
				}
			}
		}
		return nil
	}
	p.cat = mk(hold[0], xRef, d.family == "scatter", "cat", "xVal")
	p.val = mk(hold[1], yRef, true, "val", "yVal")
	if p.val == nil {
		return nil, errors.New("invalid-document: a series has no values")
	}
	// the color and what the type does not decide
	color := ""
	if hexColorRe.MatchString(sp.Color) {
		color = sp.Color
	} else if sp.Color != "" {
		return nil, fmt.Errorf("invalid-document: color %q", sp.Color)
	}
	oldColor := ""
	if old != nil {
		s, _ := readSeries(old, nil)
		oldColor = s.Color
		for _, k := range old.kids {
			if k.kind == kElem && k.space == nsC && (k.local == "dPt" || k.local == "dLbls" || k.local == "trendline" || k.local == "errBars" || k.local == "extLst") {
				p.keep = append(p.keep, k)
			}
		}
	}
	sameClass := old != nil && seriesClass(oldFamily) == seriesClass(d.family) && d.family != "scatter"
	switch {
	case color != "":
		p.spPr = seriesSpPr(d, color)
	case sameClass && old.c("spPr") != nil:
		p.spPr = old.c("spPr")
	default:
		p.spPr = seriesSpPr(d, oldColor)
	}
	mc := color
	if mc == "" {
		mc = oldColor
	}
	switch d.family {
	case "line":
		p.marker = markerNode(d, mc)
		sm := false
		if sp.Smooth != nil {
			sm = *sp.Smooth
		} else if old != nil && old.c("smooth") != nil {
			sm = boolVal(old.c("smooth"), false)
		}
		p.smooth = cv("smooth", map[bool]string{true: "1", false: "0"}[sm])
	case "scatter":
		p.marker = markerNode(d, mc)
		sm := d.smooth
		if sp.Smooth != nil {
			sm = *sp.Smooth
		}
		p.smooth = cv("smooth", map[bool]string{true: "1", false: "0"}[sm])
	}
	return assembleSeries(d, i, i, p), nil
}

func seriesClass(f string) string {
	if isFillFamily(f) {
		return "fill"
	}
	return f
}

func (n *node) deepCopy() *node {
	c := *n
	c.attrs = append([]attr(nil), n.attrs...)
	c.kids = make([]*node, len(n.kids))
	for i, k := range n.kids {
		c.kids[i] = k.deepCopy()
	}
	return &c
}

// refreshCaches rewrites the cache of every sequence that has a reference the resolver resolves.
func refreshCaches(pa *node, resolve Resolver) {
	for _, pl := range pa.kids {
		if pl.kind != kElem || pl.space != nsC || !strings.HasSuffix(pl.local, "Chart") {
			continue
		}
		for _, ser := range pl.childrenNamed(nsC, "ser") {
			for i, k := range ser.kids {
				if k.kind != kElem || k.space != nsC {
					continue
				}
				switch k.local {
				case "cat", "val", "xVal", "yVal", "bubbleSize", "tx":
				default:
					continue
				}
				d := readData(k, nil)
				if d == nil || d.F == "" {
					continue
				}
				if k.c("multiLvlStrRef") != nil {
					continue
				}
				num := d.Kind == "num"
				if k.local == "tx" {
					num = false
				}
				v, ok := resolve(d.F, num)
				if !ok {
					continue
				}
				v.F = d.F
				if v.Fmt == "" {
					v.Fmt = d.Fmt
				}
				nn := dataNode(k.local, &v)
				ser.kids[i] = nn
			}
		}
	}
}
