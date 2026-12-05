package chart

import (
	"fmt"
	"strconv"
	"strings"
)

var plotFamilies = map[string]bool{"barChart": true, "lineChart": true, "areaChart": true, "pieChart": true, "doughnutChart": true, "scatterChart": true}

// drawnFamilies are the families the interface draws (alone or in a combination).
var drawnFamilies = map[string]bool{"bar": true, "line": true, "area": true, "pie": true, "doughnut": true, "scatter": true}

// Parse reads a chart part. Hostile input gives an error ("invalid-document:", "too-large:"), never a
// panic. The values come from the cache of the part; Resolve replaces them.
func Parse(data []byte) (*Chart, error) {
	root, err := parseXML(data)
	if err != nil {
		return nil, err
	}
	switch {
	case root.is(nsC, "chartSpace"):
		return readC(root), nil
	case root.is(nsCX, "chartSpace"):
		return readCX(root), nil
	}
	return nil, errInvalid("the part is not a chart")
}

type chartErr string

func (e chartErr) Error() string { return string(e) }

func errInvalid(msg string) error { return chartErr("invalid-document: " + msg) }

func boolVal(n *node, def bool) bool {
	if n == nil {
		return def
	}
	switch strings.ToLower(n.val()) {
	case "0", "false":
		return false
	}
	return true
}

func intVal(n *node) *int {
	if n == nil {
		return nil
	}
	v, err := strconv.Atoi(strings.TrimSpace(n.val()))
	if err != nil {
		return nil
	}
	return &v
}

func floatVal(n *node) *float64 {
	if n == nil {
		return nil
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(n.val()), 64)
	if err != nil || v != v {
		return nil
	}
	return &v
}

// richText joins the text of a rich text body: the runs of a paragraph, the paragraphs with a newline.
func richText(rich *node) string {
	var paras []string
	for _, p := range rich.childrenNamed(nsA, "p") {
		var sb strings.Builder
		for _, r := range p.kids {
			switch {
			case r.is(nsA, "r"):
				sb.WriteString(r.child(nsA, "t").textContent())
			case r.is(nsA, "br"):
				sb.WriteByte('\n')
			case r.is(nsA, "fld"):
				sb.WriteString(r.child(nsA, "t").textContent())
			}
		}
		paras = append(paras, sb.String())
	}
	return strings.Join(paras, "\n")
}

func titleText(t *node) string {
	if t == nil {
		return ""
	}
	tx := t.c("tx")
	if tx == nil {
		return ""
	}
	if rich := tx.c("rich"); rich != nil {
		return richText(rich)
	}
	if sr := tx.c("strRef"); sr != nil {
		return readData(tx, nil).firstStr()
	}
	return tx.c("v").textContent()
}

func (d *Data) firstStr() string {
	if d != nil && len(d.Str) > 0 {
		return d.Str[0]
	}
	return ""
}

func readCache(cache *node, d *Data, num bool, b *budget) {
	if cache == nil {
		return
	}
	count := 0
	if p := intVal(cache.c("ptCount")); p != nil && *p > 0 {
		count = *p
	}
	if count > MaxPoints {
		count = MaxPoints
	}
	if !b.take(count) {
		count = 0 // over the budget of the chart: nothing is allocated for it
	}
	if num {
		d.Kind = "num"
		d.Fmt = cache.c("formatCode").textContent()
		d.Num = make([]*float64, count)
	} else {
		d.Kind = "str"
		d.Str = make([]string, count)
	}
	for _, pt := range cache.childrenNamed(nsC, "pt") {
		i, err := strconv.Atoi(pt.attrOr("idx", ""))
		if err != nil || i < 0 || i >= count {
			continue
		}
		v := pt.c("v").textContent()
		if num {
			if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && f == f {
				d.Num[i] = &f
			}
		} else {
			d.Str[i] = v
		}
	}
}

// readData reads the sequence inside a holder element (c:cat, c:val, c:xVal, c:tx...).
func readData(holder *node, b *budget) *Data {
	if holder == nil {
		return nil
	}
	for _, k := range holder.kids {
		if k.kind != kElem || k.space != nsC {
			continue
		}
		d := &Data{}
		switch k.local {
		case "numRef":
			d.F = k.c("f").textContent()
			readCache(k.c("numCache"), d, true, b)
		case "numLit":
			readCache(k, d, true, b)
		case "strRef":
			d.F = k.c("f").textContent()
			readCache(k.c("strCache"), d, false, b)
		case "strLit":
			readCache(k, d, false, b)
		case "multiLvlStrRef":
			d.F = k.c("f").textContent()
			if mc := k.c("multiLvlStrCache"); mc != nil {
				lvls := mc.childrenNamed(nsC, "lvl")
				d.Levels = len(lvls)
				d.Kind = "str"
				if len(lvls) > 0 {
					inner := &Data{}
					readCache(&node{kind: kElem, kids: append([]*node{mc.c("ptCount")}, lvls[0].kids...)}, inner, false, b)
					d.Str = inner.Str
				}
			}
		default:
			continue
		}
		if d.Kind == "" && d.F != "" {
			d.Kind = "num"
		}
		return d
	}
	return nil
}

// colorOf reads the color of a fill element holder (a:solidFill).
func colorOf(fill *node) (rgb, scheme string) {
	if fill == nil {
		return "", ""
	}
	if c := fill.child(nsA, "srgbClr"); c != nil {
		if v := c.val(); len(v) == 6 {
			return "#" + strings.ToLower(v), ""
		}
	}
	if c := fill.child(nsA, "schemeClr"); c != nil {
		return "", c.val()
	}
	if c := fill.child(nsA, "sysClr"); c != nil {
		if v := c.attrOr("lastClr", ""); len(v) == 6 {
			return "#" + strings.ToLower(v), ""
		}
	}
	return "", ""
}

func readSeries(ser *node, b *budget) (Series, bool) {
	s := Series{}
	if p := intVal(ser.c("idx")); p != nil {
		s.Idx = *p
	}
	if p := intVal(ser.c("order")); p != nil {
		s.Order = *p
	}
	if tx := ser.c("tx"); tx != nil {
		if d := readData(tx, b); d != nil {
			s.NameRef, s.Name = d.F, d.firstStr()
		} else {
			s.Name = tx.c("v").textContent()
		}
	}
	s.Cat = readData(ser.c("cat"), b)
	s.Val = readData(ser.c("val"), b)
	s.XVal = readData(ser.c("xVal"), b)
	s.YVal = readData(ser.c("yVal"), b)
	s.Size = readData(ser.c("bubbleSize"), b)
	noLine := false
	if sp := ser.c("spPr"); sp != nil {
		s.Color, s.Scheme = colorOf(sp.child(nsA, "solidFill"))
		if ln := sp.child(nsA, "ln"); ln != nil {
			if ln.child(nsA, "noFill") != nil {
				noLine = true
			}
			if s.Color == "" && s.Scheme == "" {
				s.Color, s.Scheme = colorOf(ln.child(nsA, "solidFill"))
			}
		}
	}
	if m := ser.c("marker"); m != nil {
		s.Marker = m.c("symbol").val()
		if s.Color == "" && s.Scheme == "" {
			s.Color, s.Scheme = colorOf(m.c("spPr").child(nsA, "solidFill"))
		}
	}
	if sm := ser.c("smooth"); sm != nil {
		s.Smooth = boolVal(sm, true)
	}
	if dl := ser.c("dLbls"); dl != nil {
		s.Labels = boolVal(dl.c("showVal"), false)
	}
	for _, dp := range ser.childrenNamed(nsC, "dPt") {
		i := intVal(dp.c("idx"))
		if i == nil || *i < 0 || *i > MaxPoints {
			continue
		}
		col := ""
		if sp := dp.c("spPr"); sp != nil {
			col, _ = colorOf(sp.child(nsA, "solidFill"))
		}
		for len(s.Points) <= *i {
			s.Points = append(s.Points, "")
		}
		s.Points[*i] = col
	}
	return s, noLine
}

func readC(root *node) *Chart {
	b := &budget{left: MaxChartPoints}
	c := &Chart{Format: "c", PlotVisOnly: true, Drawn: true, Editable: true}
	ch := root.c("chart")
	if ch == nil {
		c.Drawn, c.Editable, c.Kind, c.Reason = false, false, "other", "no-chart"
		return c
	}
	c.Rounded = boolVal(root.c("roundedCorners"), false)
	c.Title = titleText(ch.c("title"))
	c.AutoTitleDel = boolVal(ch.c("autoTitleDeleted"), false)
	c.PlotVisOnly = boolVal(ch.c("plotVisOnly"), true)
	c.DispBlanksAs = ch.c("dispBlanksAs").val()
	if lg := ch.c("legend"); lg != nil {
		pos := "r"
		if p := lg.c("legendPos"); p != nil && p.val() != "" {
			pos = p.val()
		}
		c.Legend = &Legend{Pos: pos, Overlay: boolVal(lg.c("overlay"), false)}
	}
	pa := ch.c("plotArea")
	noLines := map[int]bool{} // per plot index: every series has no line (scatter markers only)
	total := 0
	if pa != nil {
		for _, k := range pa.kids {
			if k.kind != kElem || k.space != nsC {
				continue
			}
			switch k.local {
			case "catAx", "valAx", "dateAx", "serAx":
				c.Axes = append(c.Axes, readAxis(k))
			case "layout", "spPr", "dTable", "extLst", "txPr":
			default:
				if !strings.HasSuffix(k.local, "Chart") {
					continue
				}
				family := strings.TrimSuffix(k.local, "Chart")
				p := Plot{Type: family, Series: []Series{}}
				if plotFamilies[k.local] {
					// supported
				} else {
					c.Drawn = false
					c.Reason = "unsupported-type: " + family
				}
				p.Dir = k.c("barDir").val()
				p.Grouping = k.c("grouping").val()
				p.Overlap = intVal(k.c("overlap"))
				p.GapWidth = intVal(k.c("gapWidth"))
				p.Hole = intVal(k.c("holeSize"))
				p.Vary = boolVal(k.c("varyColors"), false)
				p.Markers = boolVal(k.c("marker"), false)
				p.Style = k.c("scatterStyle").val()
				for _, a := range k.childrenNamed(nsC, "axId") {
					if v, err := strconv.ParseUint(a.val(), 10, 32); err == nil {
						p.AxisIDs = append(p.AxisIDs, uint32(v))
					}
				}
				allNoLine := true
				for _, ser := range k.childrenNamed(nsC, "ser") {
					if total >= MaxSeries {
						c.Truncated = true
						continue
					}
					total++
					s, nl := readSeries(ser, b)
					allNoLine = allNoLine && nl
					p.Series = append(p.Series, s)
				}
				noLines[len(c.Plots)] = allNoLine && len(p.Series) > 0
				c.Plots = append(c.Plots, p)
			}
		}
	}
	if root.c("chart", "pivotSource") != nil || root.c("pivotSource") != nil {
		c.Editable, c.Reason = false, "pivot-chart"
	}
	if b.over {
		c.Truncated = true
	}
	c.Kind = kindOf(c, noLines)
	if len(c.Plots) == 0 {
		c.Drawn = false
	}
	if c.Drawn && len(c.Plots) > 1 {
		for _, p := range c.Plots {
			if !drawnFamilies[p.Type] {
				c.Drawn = false
			}
		}
	}
	switch {
	case !c.Drawn || c.Truncated:
		c.Editable = false
		if b.over {
			c.Drawn, c.Reason = false, fmt.Sprintf("too-large: the chart has more than %d points", MaxChartPoints)
			c.DropData()
		} else if c.Reason == "" {
			c.Reason = "truncated"
		}
	case c.Kind == "combo":
		c.Editable, c.Reason = false, "combination"
	case c.Kind == "other":
		c.Editable = false
		if c.Reason == "" {
			c.Reason = "unsupported-type"
		}
	}
	return c
}

func kindOf(c *Chart, noLines map[int]bool) string {
	if len(c.Plots) == 0 {
		return "other"
	}
	if len(c.Plots) > 1 {
		return "combo"
	}
	p := c.Plots[0]
	switch p.Type {
	case "bar":
		pre := TypeColumn
		if p.Dir == "bar" {
			pre = TypeBar
		}
		switch p.Grouping {
		case "stacked":
			return pre + "Stacked"
		case "percentStacked":
			return pre + "Percent"
		case "clustered", "standard", "":
			return pre
		}
	case "line":
		markers := false
		for _, s := range p.Series {
			if s.Marker == "" && p.Markers || s.Marker != "" && s.Marker != "none" {
				markers = true
			}
		}
		switch p.Grouping {
		case "stacked":
			return TypeLineStacked
		case "standard", "":
			if markers {
				return TypeLineMarkers
			}
			return TypeLine
		}
	case "area":
		switch p.Grouping {
		case "stacked":
			return TypeAreaStacked
		case "percentStacked":
			return TypeAreaPercent
		case "standard", "":
			return TypeArea
		}
	case "pie":
		return TypePie
	case "doughnut":
		return TypeDoughnut
	case "scatter":
		smooth, none := false, true
		for _, s := range p.Series {
			smooth = smooth || s.Smooth
			none = none && s.Marker == "none"
		}
		switch {
		case noLines[0]:
			return TypeScatter
		case smooth:
			return TypeScatterSmooth
		case none:
			return TypeScatterNoMarker
		}
		return TypeScatterLines
	}
	return "other"
}

func readAxis(n *node) Axis {
	a := Axis{Kind: strings.TrimSuffix(n.local, "Ax")}
	if v, err := strconv.ParseUint(n.c("axId").val(), 10, 32); err == nil {
		a.ID = uint32(v)
	}
	if v, err := strconv.ParseUint(n.c("crossAx").val(), 10, 32); err == nil {
		a.Cross = uint32(v)
	}
	a.Pos = n.c("axPos").val()
	a.Title = titleText(n.c("title"))
	a.Deleted = boolVal(n.c("delete"), false)
	a.Gridlines = n.c("majorGridlines") != nil
	a.NumFmt = n.c("numFmt").attrOr("formatCode", "")
	if sc := n.c("scaling"); sc != nil {
		a.Min = floatVal(sc.c("min"))
		a.Max = floatVal(sc.c("max"))
		a.Reverse = sc.c("orientation").val() == "maxMin"
		a.Log = sc.c("logBase") != nil
	}
	return a
}

// readCX reads what a chartex part (waterfall, funnel, histogram, treemap...) says about its type,
// title and data. Nothing else is read and the part is never rewritten.
func readCX(root *node) *Chart {
	b := &budget{left: MaxChartPoints}
	c := &Chart{Format: "cx", PlotVisOnly: true, Kind: "other", Reason: "chartex"}
	ch := root.child(nsCX, "chart")
	if ch == nil {
		return c
	}
	if t := ch.child(nsCX, "title"); t != nil {
		c.Title = t.child(nsCX, "tx").child(nsCX, "txData").child(nsCX, "v").textContent()
	}
	// the data blocks, by id
	data := map[string]*node{}
	if cd := root.child(nsCX, "chartData"); cd != nil {
		for _, d := range cd.childrenNamed(nsCX, "data") {
			data[d.attrOr("id", "")] = d
		}
	}
	readDim := func(d *node) *Data {
		out := &Data{F: d.child(nsCX, "f").textContent()}
		if d.local == "numDim" {
			out.Kind = "num"
		} else {
			out.Kind = "str"
		}
		for _, lvl := range d.childrenNamed(nsCX, "lvl") {
			cnt := 0
			if v, err := strconv.Atoi(lvl.attrOr("ptCount", "0")); err == nil && v > 0 && v <= MaxPoints && b.take(v) {
				cnt = v
			}
			if out.Kind == "num" {
				out.Num = make([]*float64, cnt)
			} else {
				out.Str = make([]string, cnt)
			}
			for _, pt := range lvl.childrenNamed(nsCX, "pt") {
				i, err := strconv.Atoi(pt.attrOr("idx", ""))
				if err != nil || i < 0 || i >= cnt {
					continue
				}
				if out.Kind == "num" {
					if f, err := strconv.ParseFloat(strings.TrimSpace(pt.textContent()), 64); err == nil && f == f {
						out.Num[i] = &f
					}
				} else {
					out.Str[i] = pt.textContent()
				}
			}
			break
		}
		return out
	}
	if pa := ch.child(nsCX, "plotArea"); pa != nil {
		if reg := pa.child(nsCX, "plotAreaRegion"); reg != nil {
			for _, ser := range reg.childrenNamed(nsCX, "series") {
				if len(c.Plots) >= MaxSeries {
					c.Truncated = true
					break
				}
				p := Plot{Type: ser.attrOr("layoutId", "chartex"), Series: []Series{{}}}
				s := &p.Series[0]
				if tx := ser.child(nsCX, "tx").child(nsCX, "txData"); tx != nil {
					s.Name = tx.child(nsCX, "v").textContent()
					s.NameRef = tx.child(nsCX, "f").textContent()
				}
				if id := ser.child(nsCX, "dataId"); id != nil {
					if d := data[id.val()]; d != nil {
						for _, k := range d.kids {
							if k.kind != kElem || (k.local != "numDim" && k.local != "strDim") {
								continue
							}
							if k.local == "numDim" && s.Val == nil {
								s.Val = readDim(k)
							} else if k.local == "strDim" && s.Cat == nil {
								s.Cat = readDim(k)
							}
						}
					}
				}
				c.Plots = append(c.Plots, p)
			}
		}
	}
	return c
}

// Resolve replaces the cached values of the series by what resolve gives for their references; a
// reference that does not resolve keeps its cache. Series names come the same way.
func (c *Chart) Resolve(resolve Resolver) {
	if resolve == nil {
		return
	}
	fill := func(d *Data, num bool) {
		if d == nil || d.F == "" {
			return
		}
		if v, ok := resolve(d.F, num); ok {
			v.F = d.F
			if v.Fmt == "" {
				v.Fmt = d.Fmt
			}
			*d = v
		}
	}
	for pi := range c.Plots {
		scatter := c.Plots[pi].Type == "scatter" || c.Plots[pi].Type == "bubble"
		for si := range c.Plots[pi].Series {
			s := &c.Plots[pi].Series[si]
			fill(s.Cat, false)
			fill(s.Val, true)
			fill(s.XVal, scatter)
			fill(s.YVal, true)
			fill(s.Size, true)
			if s.NameRef != "" {
				if v, ok := resolve(s.NameRef, false); ok && len(v.Str) > 0 {
					s.Name = v.Str[0]
				}
			}
		}
	}
}

// budget counts the points a chart part may allocate (ADR-0081 section 10): a few bytes of XML can ask
// for millions of points in hundreds of series.
type budget struct {
	left int
	over bool
}

func (b *budget) take(n int) bool {
	if b == nil {
		return true
	}
	if n > b.left {
		b.over = true
		return false
	}
	b.left -= n
	return true
}

// Points is the number of data points the model holds.
func (c *Chart) Points() int {
	n := 0
	for _, p := range c.Plots {
		for _, s := range p.Series {
			for _, d := range []*Data{s.Cat, s.Val, s.XVal, s.YVal, s.Size} {
				n += d.Len()
			}
		}
	}
	return n
}

// DropData removes the values of every series (the references stay), for a chart too large to report.
func (c *Chart) DropData() {
	for pi := range c.Plots {
		for si := range c.Plots[pi].Series {
			s := &c.Plots[pi].Series[si]
			for _, d := range []*Data{s.Cat, s.Val, s.XVal, s.YVal, s.Size} {
				if d != nil {
					d.Num, d.Str = nil, nil
				}
			}
		}
	}
}
