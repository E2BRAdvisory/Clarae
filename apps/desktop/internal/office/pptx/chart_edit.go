package pptx

import (
	"regexp"
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/blank"
	"clarae/apps/desktop/internal/office/chart"
	"clarae/apps/desktop/internal/office/opc"
)

// Charts in slides (ADR-0081, deck part). A graphicFrame with a:graphicData of the chart namespace is a
// shape of kind "chart": its model is the one of package chart (read from the chart part), and its data
// are the cache of that part (the engine of the spreadsheet is not used: the cache is what every
// reader of the file shows, and the two engines stay independent). A chart that does not parse stays an
// opaque shape. A change of type, title, axis titles or legend is a chart.Patch on the part (what the
// model does not carry is kept by the package); a change of the data table writes the cells the series
// refer to in the embedded workbook and the cache of the chart together. A new chart is a chart part, a
// minimal embedded workbook with the table and the relationships.

const (
	nsChart    = "http://schemas.openxmlformats.org/drawingml/2006/chart"
	ctChart    = "application/vnd.openxmlformats-officedocument.drawingml.chart+xml"
	ctXlsx     = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	relChart   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/chart"
	relPackage = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/package"

	maxTablePoints = 20000 // cells of the data table a save writes
	maxChartTitle  = 1024
	maxChartName   = 255
)

// Chart is a chart shape (kind "chart"). Model is read-only context (the whole chart model with the
// data of the cache); Kind, Title, CatTitle, ValTitle, Legend and Table are what a save writes.
type Chart struct {
	RID      string `json:"rId,omitempty"` // relationship of the slide to the chart part
	Kind     string `json:"kind"`          // column, columnStacked, bar, line, pie, doughnut, scatter... (chart.Types), combo or other when read
	Title    string `json:"title,omitempty"`
	CatTitle string `json:"catTitle,omitempty"` // title of the first axis
	ValTitle string `json:"valTitle,omitempty"` // title of the second axis
	Legend   string `json:"legend,omitempty"`   // "" none, r, l, t, b, tr
	Drawn    bool   `json:"drawn"`              // the interface draws it
	Editable bool   `json:"editable"`           // its type and data can be changed
	Reason   string `json:"reason,omitempty"`   // why it is not drawn or not editable
	Workbook bool   `json:"workbook"`           // an embedded workbook the table can be written to
	// Table is the data in table form: nil when the chart has no single editable plot, more than
	// 20000 values, or no workbook. On a write, nil leaves the data as they are.
	Table *ChartTable  `json:"table,omitempty"`
	Model *chart.Chart `json:"model,omitempty"` // read-only
}

// ChartTable is the data table of a chart: one category per row and one series per column, or, for a
// scatter chart, the X values of each series (X) and no categories.
type ChartTable struct {
	Categories []string      `json:"categories,omitempty"`
	Series     []TableSeries `json:"series"`
}

// TableSeries is one series of the table; a nil value is a blank point.
type TableSeries struct {
	Name   string     `json:"name,omitempty"`
	Values []*float64 `json:"values"`
	X      []*float64 `json:"x,omitempty"`
}

var refRe = regexp.MustCompile(`^(?:'((?:[^']|'')+)'|([^'!]+))!\$?([A-Z]{1,3})\$?([0-9]{1,7})(?::\$?([A-Z]{1,3})\$?([0-9]{1,7}))?$`)

type cellRef struct {
	sheet       string
	col, r1, r2 int  // 0-based column, 1-based rows
	single      bool // one column
}

func colIndex(s string) int {
	n := 0
	for _, c := range s {
		n = n*26 + int(c-'A') + 1
	}
	return n - 1
}

func colName(i int) string {
	s := ""
	for i++; i > 0; i = (i - 1) / 26 {
		s = string(rune('A'+(i-1)%26)) + s
	}
	return s
}

func parseRef(f string) (cellRef, bool) {
	m := refRe.FindStringSubmatch(f)
	if m == nil {
		return cellRef{}, false
	}
	sheet := m[2]
	if m[1] != "" {
		sheet = strings.ReplaceAll(m[1], "''", "'")
	}
	r := cellRef{sheet: sheet, col: colIndex(m[3])}
	r.r1, _ = strconv.Atoi(m[4])
	r.r2 = r.r1
	r.single = true
	if m[5] != "" {
		r.r2, _ = strconv.Atoi(m[6])
		r.single = colIndex(m[5]) == r.col
	}
	if r.r2 < r.r1 || r.col > 16383 || r.r2 > 1048576 || r.r1 < 1 {
		return cellRef{}, false
	}
	return r, true
}

func quoteSheet(n string) string {
	for _, c := range n {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '_' {
			return "'" + strings.ReplaceAll(n, "'", "''") + "'"
		}
	}
	return n
}

func mkRef(sheet string, col, r1, r2 int) string {
	c := "$" + colName(col) + "$"
	if r1 == r2 {
		return quoteSheet(sheet) + "!" + c + strconv.Itoa(r1)
	}
	return quoteSheet(sheet) + "!" + c + strconv.Itoa(r1) + ":" + c + strconv.Itoa(r2)
}

// chartWorkbook finds the embedded workbook of a chart part.
func chartWorkbook(pkg *opc.Package, chartPart string) (string, bool) {
	rels, err := pkg.Rels(chartPart)
	if err != nil {
		return "", false
	}
	for _, rl := range rels {
		if relKind(rl.Type) != "package" || strings.EqualFold(rl.TargetMode, "External") {
			continue
		}
		if t, ok := opc.ResolveTarget(chartPart, rl); ok && pkg.Has(t) && strings.Contains(pkg.ContentType(t), "spreadsheetml") {
			return t, true
		}
	}
	return "", false
}

// ---- reading ----

// readChart reads a graphicFrame as a chart shape; nil when it is not a chart the model reads.
func (e *mediaEnv) readChart(gf *node) *Chart {
	gd := gf.child(nsA, "graphic").child(nsA, "graphicData")
	if gd == nil || gd.attrOr("uri", "") != nsChart || e.nCharts >= chart.MaxChartsPerPart {
		return nil
	}
	var cc *node
	for _, k := range gd.elems() {
		if k.space == nsChart && k.local == "chart" {
			cc = k
		}
	}
	rl, ok := e.rel(cc.rattr("id"))
	if !ok || relKind(rl.Type) != "chart" {
		return nil
	}
	part, ok := e.target(rl)
	if !ok {
		return nil
	}
	if sz, ok := e.pkg.PartSize(part); !ok || sz > maxXMLPart {
		return nil
	}
	data, err := e.pkg.ReadPart(part)
	if err != nil {
		return nil
	}
	m, err := chart.Parse(data)
	if err != nil {
		return nil
	}
	e.nCharts++
	c := &Chart{RID: rl.ID, Kind: m.Kind, Title: m.Title, Drawn: m.Drawn, Editable: m.Editable, Reason: m.Reason, Model: m}
	if m.Legend != nil {
		c.Legend = m.Legend.Pos
	}
	if len(m.Axes) > 0 {
		c.CatTitle = m.Axes[0].Title
	}
	if len(m.Axes) > 1 {
		c.ValTitle = m.Axes[1].Title
	}
	_, c.Workbook = chartWorkbook(e.pkg, part)
	if c.Workbook && m.Editable && len(m.Plots) == 1 && !m.Truncated {
		c.Table = tableOf(m)
	}
	return c
}

func tableOf(m *chart.Chart) *ChartTable {
	pl := m.Plots[0]
	if len(pl.Series) == 0 || len(pl.Series) > chart.MaxSeries {
		return nil
	}
	t := &ChartTable{Series: []TableSeries{}}
	total := 0
	for i, s := range pl.Series {
		ts := TableSeries{Name: s.Name}
		y := s.Val
		if pl.Type == "scatter" {
			y = s.YVal
			if s.XVal != nil {
				ts.X = s.XVal.Num
			}
		} else if i == 0 && s.Cat != nil {
			if s.Cat.Kind == "str" {
				t.Categories = s.Cat.Str
			} else {
				for _, v := range s.Cat.Num {
					if v == nil {
						t.Categories = append(t.Categories, "")
					} else {
						t.Categories = append(t.Categories, strconv.FormatFloat(*v, 'g', -1, 64))
					}
				}
			}
		}
		if y != nil {
			ts.Values = y.Num
		}
		if ts.Values == nil {
			ts.Values = []*float64{}
		}
		total += len(ts.Values) + len(ts.X)
		t.Series = append(t.Series, ts)
	}
	if total > maxTablePoints {
		return nil
	}
	return t
}

// ---- the workbook ----

type cellVal struct {
	num   *float64
	str   string
	isStr bool
}

type cellKey struct{ row, col int } // 1-based row, 0-based column

// setWorkbookCells writes cells into a sheet of an xlsx package: numbers as values, text as inline
// strings, blanks as empty cells. The rest of the sheet and of the workbook is kept.
func setWorkbookCells(wb []byte, sheet string, cells map[cellKey]cellVal) ([]byte, error) {
	pkg, err := opc.Open(wb, opc.DefaultLimits())
	if err != nil {
		return nil, fromOPC(err)
	}
	rootRels, err := pkg.Rels("")
	if err != nil {
		return nil, fromOPC(err)
	}
	main, ok := relTarget(pkg, "", rootRels, relOfficeDocument)
	if !ok {
		return nil, unsupportedf("the embedded workbook has no workbook part")
	}
	wbData, err := pkg.ReadPart(main)
	if err != nil {
		return nil, fromOPC(err)
	}
	wroot, err := parseXML(wbData)
	if err != nil {
		return nil, err
	}
	var rid string
	for _, sh := range wroot.elems() {
		if sh.local != "sheets" {
			continue
		}
		for _, s := range sh.elems() {
			if s.local == "sheet" && s.attrOr("name", "") == sheet {
				rid = s.rattr("id")
			}
		}
	}
	rels, err := pkg.Rels(main)
	if err != nil {
		return nil, fromOPC(err)
	}
	part := ""
	for _, rl := range rels {
		if rl.ID == rid && relKind(rl.Type) == "worksheet" {
			if t, ok := opc.ResolveTarget(main, rl); ok && pkg.Has(t) {
				part = t
			}
		}
	}
	if part == "" {
		return nil, unsupportedf("the embedded workbook has no sheet %q", sheet)
	}
	data, err := pkg.ReadPart(part)
	if err != nil {
		return nil, fromOPC(err)
	}
	root, err := parseXML(data)
	if err != nil {
		return nil, err
	}
	var sd *node
	for _, k := range root.elems() {
		if k.local == "sheetData" {
			sd = k
		}
	}
	if sd == nil {
		return nil, unsupportedf("the sheet %q has no sheetData", sheet)
	}
	// rows and cells without r take the position after the previous one; out of order is refused
	lastRow := 0
	for _, row := range sd.elems() {
		if row.local != "row" {
			continue
		}
		rn := lastRow + 1
		if v, ok := row.attr("r"); ok {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 {
				return nil, unsupportedf("the sheet %q has a row with the number %q", sheet, v)
			}
			rn = n
		} else {
			row.setAttr("r", strconv.Itoa(rn))
		}
		if rn <= lastRow || rn > 1048576 {
			return nil, unsupportedf("the rows of the sheet %q are not in order", sheet)
		}
		lastRow = rn
		lastCol := -1
		for _, c := range row.elems() {
			if c.local != "c" {
				continue
			}
			col := lastCol + 1
			if v, ok := c.attr("r"); ok {
				r, cc := splitCell(v)
				if r != rn || (cc == 0 && !strings.HasPrefix(v, "A")) {
					return nil, unsupportedf("the sheet %q has a cell %q in row %d", sheet, v, rn)
				}
				col = cc
			} else {
				c.setAttr("r", colName(col)+strconv.Itoa(rn))
			}
			if col <= lastCol || col > 16383 {
				return nil, unsupportedf("the cells of row %d of the sheet %q are not in order", rn, sheet)
			}
			lastCol = col
		}
	}
	sp, pf := sd.space, sd.prefix
	mk := func(local string, kv ...string) *node {
		n := &node{kind: kElem, space: sp, prefix: pf, local: local}
		for i := 0; i+1 < len(kv); i += 2 {
			n.attrs = append(n.attrs, attr{local: kv[i], value: kv[i+1]})
		}
		return n
	}
	rowOf := func(r int) *node {
		at := len(sd.kids)
		for i, k := range sd.kids {
			if k.kind != kElem || k.local != "row" {
				continue
			}
			v, _ := strconv.Atoi(k.attrOr("r", "0"))
			if v == r {
				return k
			}
			if v > r {
				at = i
				break
			}
		}
		n := mk("row", "r", strconv.Itoa(r))
		sd.kids = append(sd.kids[:at:at], append([]*node{n}, sd.kids[at:]...)...)
		return n
	}
	cellOf := func(row *node, ref string, col int) *node {
		at := len(row.kids)
		for i, k := range row.kids {
			if k.kind != kElem || k.local != "c" {
				continue
			}
			_, kc := splitCell(k.attrOr("r", ""))
			if kc == col {
				return k
			}
			if kc > col {
				at = i
				break
			}
		}
		n := mk("c", "r", ref)
		row.kids = append(row.kids[:at:at], append([]*node{n}, row.kids[at:]...)...)
		return n
	}
	for k, v := range cells {
		row := rowOf(k.row)
		row.delAttr("spans")
		c := cellOf(row, colName(k.col)+strconv.Itoa(k.row), k.col)
		c.kids = nil
		c.delAttr("t")
		switch {
		case v.isStr && v.str != "":
			c.setAttr("t", "inlineStr")
			t := mk("t")
			if v.str != strings.TrimSpace(v.str) {
				t.attrs = append(t.attrs, attr{prefix: "xml", local: "space", value: "preserve"})
			}
			t.add(newText(v.str))
			c.add(mk("is").add(t))
		case !v.isStr && v.num != nil:
			c.add(mk("v").add(newText(strconv.FormatFloat(*v.num, 'g', -1, 64))))
		}
	}
	// the used area
	minR, minC, maxR, maxC := 1<<30, 1<<30, 0, 0
	for _, row := range sd.elems() {
		for _, c := range row.elems() {
			rr, cc := splitCell(c.attrOr("r", ""))
			minR, maxR = min(minR, rr), max(maxR, rr)
			minC, maxC = min(minC, cc), max(maxC, cc)
		}
	}
	for _, k := range root.elems() {
		if k.local == "dimension" && maxR > 0 {
			k.setAttr("ref", colName(minC)+strconv.Itoa(minR)+":"+colName(maxC)+strconv.Itoa(maxR))
		}
	}
	if err := pkg.SetPart(part, "", root.bytes()); err != nil {
		return nil, fromOPC(err)
	}
	out, err := pkg.Bytes()
	return out, fromOPC(err)
}

// splitCell splits "B12" into its row (1-based) and column (0-based); (0, 0) for anything else.
func splitCell(ref string) (row, col int) {
	j := 0
	for j < len(ref) && ref[j] >= 'A' && ref[j] <= 'Z' {
		j++
	}
	row, _ = strconv.Atoi(ref[j:])
	if j == 0 || row <= 0 {
		return 0, 0
	}
	return row, colIndex(ref[:j])
}

// ---- the table of a chart ----

// tablePlan is what a change of the data table writes.
type tablePlan struct {
	sheet string
	specs []chart.SeriesSpec
	cells map[cellKey]cellVal
}

func fromChart(err error) error {
	if err == nil {
		return nil
	}
	s := err.Error()
	for _, p := range []struct {
		prefix string
		f      func(string, ...any) error
	}{{"invalid-document: ", invalidf}, {"unsupported: ", unsupportedf}, {"too-large: ", tooLargef}} {
		if strings.HasPrefix(s, p.prefix) {
			return p.f("%s", strings.TrimPrefix(s, p.prefix))
		}
	}
	return invalidf("%s", s)
}

func checkTable(t *ChartTable, scatter bool) (int, error) {
	if len(t.Series) == 0 || len(t.Series) > chart.MaxSeries {
		return 0, invalidf("a chart table needs between 1 and %d series", chart.MaxSeries)
	}
	n := len(t.Categories)
	total := n
	for _, s := range t.Series {
		n = max(n, len(s.Values), len(s.X))
		total += len(s.Values) + len(s.X)
		if len(s.Name) > maxChartName {
			return 0, invalidf("a series name is longer than %d characters", maxChartName)
		}
		if !scatter && len(s.X) > 0 {
			return 0, invalidf("only a scatter chart has X values")
		}
	}
	if n == 0 || total > maxTablePoints || n*len(t.Series) > maxTablePoints {
		return 0, tooLargef("a chart table has between 1 and %d values", maxTablePoints)
	}
	return n, nil
}

func num(v *float64) cellVal { return cellVal{num: v} }

type oldSeries struct {
	name, val, cat  cellRef
	hasName, hasCat bool
}

// planTable maps a new table to the cells of the workbook and the series of the chart: the existing
// series keep their columns (lengthened or cut to the new number of points), new ones take the next
// free columns.
func planTable(m *chart.Chart, n *ChartTable) (*tablePlan, error) {
	pl := m.Plots[0]
	scatter := pl.Type == "scatter"
	N, err := checkTable(n, scatter)
	if err != nil {
		return nil, err
	}
	if (pl.Type == "pie" || pl.Type == "doughnut") && len(n.Series) > 1 {
		return nil, invalidf("a pie chart has one series")
	}
	p := &tablePlan{cells: map[cellKey]cellVal{}}
	var olds []oldSeries
	maxCol, startRow := -1, 0
	for i, s := range pl.Series {
		var o oldSeries
		y, x := s.Val, s.Cat
		if scatter {
			y, x = s.YVal, s.XVal
		}
		if y == nil {
			return nil, unsupportedf("a series has no data reference")
		}
		r, ok := parseRef(y.F)
		if !ok || !r.single {
			return nil, unsupportedf("the series are not in one column each (%q)", y.F)
		}
		o.val = r
		if p.sheet == "" {
			p.sheet = r.sheet
		}
		if r.sheet != p.sheet {
			return nil, unsupportedf("the series are in more than one sheet")
		}
		if i == 0 {
			startRow = r.r1
		}
		maxCol = max(maxCol, r.col)
		if s.NameRef != "" {
			if nr, ok := parseRef(s.NameRef); ok && nr.r1 == nr.r2 && nr.sheet == p.sheet {
				o.name, o.hasName = nr, true
				maxCol = max(maxCol, nr.col)
			}
		}
		if x != nil && x.F != "" {
			xr, ok := parseRef(x.F)
			if !ok || !xr.single || xr.sheet != p.sheet {
				return nil, unsupportedf("the categories are not in one column (%q)", x.F)
			}
			o.cat, o.hasCat = xr, true
			maxCol = max(maxCol, xr.col)
		}
		olds = append(olds, o)
	}
	if startRow == 0 {
		return nil, unsupportedf("the chart has no series")
	}
	next := maxCol + 1
	var cat cellRef
	hasCat := false
	if !scatter && len(olds) > 0 && olds[0].hasCat {
		cat, hasCat = olds[0].cat, true
	} else if !scatter && len(n.Categories) > 0 {
		cat, hasCat = cellRef{sheet: p.sheet, col: next, r1: startRow, r2: startRow + N - 1}, true
		next++
	}
	clear := func(r cellRef) {
		for row := r.r1 + N; row <= r.r2; row++ {
			p.cells[cellKey{row, r.col}] = cellVal{}
		}
	}
	for i, s := range n.Series {
		var o oldSeries
		if i < len(olds) {
			o = olds[i]
		} else {
			o.val = cellRef{sheet: p.sheet, col: next, r1: startRow}
			next++
			if startRow > 1 {
				o.name, o.hasName = cellRef{sheet: p.sheet, col: o.val.col, r1: startRow - 1, r2: startRow - 1}, true
			}
			if scatter {
				o.cat, o.hasCat = cellRef{sheet: p.sheet, col: next, r1: startRow}, true
				next++
			}
		}
		spec := chart.SeriesSpec{Name: cleanLabel(s.Name, maxChartName)}
		if i < len(pl.Series) {
			from := pl.Series[i].Idx
			spec.From = &from
		}
		if o.hasName {
			spec.NameRef = mkRef(p.sheet, o.name.col, o.name.r1, o.name.r1)
			p.cells[cellKey{o.name.r1, o.name.col}] = cellVal{str: spec.Name, isStr: true}
		}
		vals := make([]*float64, N)
		copy(vals, s.Values)
		for j, v := range vals {
			p.cells[cellKey{startRow + j, o.val.col}] = num(v)
		}
		clear(o.val)
		valRef := mkRef(p.sheet, o.val.col, startRow, startRow+N-1)
		if scatter {
			spec.XVal, spec.YVal = mkRef(p.sheet, o.cat.col, startRow, startRow+N-1), valRef
			xs := make([]*float64, N)
			copy(xs, s.X)
			for j, v := range xs {
				p.cells[cellKey{startRow + j, o.cat.col}] = num(v)
			}
			clear(o.cat)
		} else {
			spec.Val = valRef
			if hasCat {
				spec.Cat = mkRef(p.sheet, cat.col, startRow, startRow+N-1)
			}
		}
		p.specs = append(p.specs, spec)
	}
	for i := len(n.Series); i < len(olds); i++ { // the series the table drops leave no data behind
		o := olds[i]
		refs := []cellRef{o.val}
		if o.hasName {
			refs = append(refs, o.name)
		}
		if scatter && o.hasCat {
			refs = append(refs, o.cat)
		}
		for _, r := range refs {
			for row := r.r1; row <= r.r2; row++ {
				p.cells[cellKey{row, r.col}] = cellVal{}
			}
		}
	}
	if hasCat {
		for j := 0; j < N; j++ {
			c := ""
			if j < len(n.Categories) {
				c = n.Categories[j]
			}
			p.cells[cellKey{startRow + j, cat.col}] = cellVal{str: c, isStr: true}
		}
		clear(cat)
	}
	return p, nil
}

// resolver serves the references of the plan from its cells, for the caches of the chart.
func (p *tablePlan) resolver() chart.Resolver {
	return func(ref string, isNum bool) (chart.Data, bool) {
		r, ok := parseRef(ref)
		if !ok || r.sheet != p.sheet || !r.single {
			return chart.Data{}, false
		}
		d := chart.Data{Kind: "str"}
		if isNum {
			d.Kind = "num"
		}
		for row := r.r1; row <= r.r2; row++ {
			c := p.cells[cellKey{row, r.col}]
			switch {
			case isNum:
				d.Num = append(d.Num, c.num)
			case c.isStr:
				d.Str = append(d.Str, c.str)
			case c.num != nil:
				d.Str = append(d.Str, strconv.FormatFloat(*c.num, 'g', -1, 64))
			default:
				d.Str = append(d.Str, "")
			}
		}
		return d, true
	}
}

// ---- writing ----

func checkLegend(l string) error {
	switch l {
	case "", "r", "l", "t", "b", "tr":
		return nil
	}
	return invalidf("unknown legend position %q", l)
}

func validChartType(k string) bool {
	for _, t := range chart.Types() {
		if t == k {
			return true
		}
	}
	return false
}

func (pc *patchCtx) chartPart(rid string) (string, error) {
	for _, rl := range pc.rels {
		if rl.ID == rid && relKind(rl.Type) == "chart" && !strings.EqualFold(rl.TargetMode, "External") {
			if t, ok := opc.ResolveTarget(pc.part, rl); ok && pc.pkg.Has(t) {
				return t, nil
			}
		}
	}
	return "", invalidf("the slide has no chart relationship %q", rid)
}

// patchChart writes the changes to a chart the file has.
func (pc *patchCtx) patchChart(id int, o, n *Chart) error {
	if err := checkLegend(n.Legend); err != nil {
		return err
	}
	var p chart.Patch
	changed := false
	if n.Kind != o.Kind && n.Kind != "" {
		if !validChartType(n.Kind) {
			return invalidf("shape %d: unknown chart type %q", id, n.Kind)
		}
		p.Type, changed = &n.Kind, true
	}
	str := func(dst **string, v, ov string, max int) {
		if v != ov {
			v = cleanLabel(v, max)
			*dst, changed = &v, true
		}
	}
	str(&p.Title, n.Title, o.Title, maxChartTitle)
	str(&p.CatTitle, n.CatTitle, o.CatTitle, maxChartTitle)
	str(&p.ValTitle, n.ValTitle, o.ValTitle, maxChartTitle)
	str(&p.Legend, n.Legend, o.Legend, 2)
	table := n.Table != nil && !same(o.Table, n.Table)
	if !changed && !table {
		return nil
	}
	part, err := pc.chartPart(o.RID)
	if err != nil {
		return err
	}
	data, err := pc.pkg.ReadPart(part)
	if err != nil {
		return fromOPC(err)
	}
	var plan *tablePlan
	var res chart.Resolver
	var wbPart string
	if table {
		m, err := chart.Parse(data)
		if err != nil {
			return fromChart(err)
		}
		var ok bool
		if wbPart, ok = chartWorkbook(pc.pkg, part); !ok || !m.Editable || len(m.Plots) != 1 {
			return unsupportedf("shape %d: the data of this chart cannot be edited (no embedded workbook, a combination or a type the editor does not draw)", id)
		}
		if plan, err = planTable(m, n.Table); err != nil {
			return err
		}
		p.Series, res = &plan.specs, plan.resolver()
	}
	out, err := chart.Apply(data, p, res)
	if err != nil {
		return fromChart(err)
	}
	grown := int64(len(out) - len(data))
	var newWB []byte
	if plan != nil {
		wb, err := pc.pkg.ReadPart(wbPart)
		if err != nil {
			return fromOPC(err)
		}
		if newWB, err = setWorkbookCells(wb, plan.sheet, plan.cells); err != nil {
			return err
		}
		grown += int64(len(newWB) - len(wb))
	}
	if pc.s != nil && grown > 0 {
		if int64(len(pc.s.d.orig))+pc.s.added+grown > maxDeckBytes {
			return tooLargef("the presentation would be larger than %d bytes with this chart", maxDeckBytes)
		}
		pc.s.added += grown
	}
	if newWB != nil {
		if err := pc.pkg.SetPart(wbPart, "", newWB); err != nil {
			return fromOPC(err)
		}
	}
	return fromOPC(pc.pkg.SetPart(part, "", out))
}

// createChart builds the frame of a chart the slide does not have: a new chart (Kind and Table), or one
// whose relationship the slide still has (the frontend's undo of a deletion: RID, no Table).
func (pc *patchCtx) createChart(n Shape) (*node, error) {
	c := n.Chart
	if c == nil {
		return nil, invalidf("chart shape %d has no chart data", n.ID)
	}
	rid := c.RID
	if nid, ok, err := pc.restoreRel(rid, false, "chart"); err != nil {
		return nil, err
	} else if ok {
		rid = nid
	}
	if _, err := pc.chartPart(rid); err != nil {
		// not a chart of this slide (a copy pasted from another one): a new chart from its table
		if c.Table == nil {
			return nil, unsupportedf("chart shape %d refers to a chart of another slide and has no table to build a new one from", n.ID)
		}
		if rid, err = pc.newChart(c); err != nil {
			return nil, err
		}
	}
	gf := newElem("p", "graphicFrame")
	gf.add(newElem("p", "nvGraphicFramePr").add(cNvPr(n.ID, n.Name, n.Hidden), newElem("p", "cNvGraphicFramePr"), newElem("p", "nvPr")))
	if n.Xfrm != nil {
		setXfrmOne(gf, n.Xfrm)
	} else {
		gf.add(newElem("p", "xfrm").add(newElem("a", "off", "x", "0", "y", "0"), newElem("a", "ext", "cx", "0", "cy", "0")))
	}
	cc := &node{kind: kElem, space: nsChart, prefix: "c", local: "chart", attrs: []attr{{prefix: "xmlns", local: "c", value: nsChart}, {prefix: "r", local: "id", value: rid}}}
	gd := newElem("a", "graphicData", "uri", nsChart).add(cc)
	gf.add(newElem("a", "graphic").add(gd))
	return gf, nil
}

func (pc *patchCtx) newChart(c *Chart) (string, error) {
	if !validChartType(c.Kind) {
		return "", invalidf("unknown chart type %q", c.Kind)
	}
	if err := checkLegend(c.Legend); err != nil {
		return "", err
	}
	scatter := strings.HasPrefix(c.Kind, "scatter")
	N, err := checkTable(c.Table, scatter)
	if err != nil {
		return "", err
	}
	if (c.Kind == chart.TypePie || c.Kind == chart.TypeDoughnut) && len(c.Table.Series) > 1 {
		return "", invalidf("a pie chart has one series")
	}
	if countCharts(pc.root)+pc.chartsNew >= chart.MaxChartsPerPart {
		return "", tooLargef("more than %d charts in a slide", chart.MaxChartsPerPart)
	}
	const sheet = "Sheet1"
	cells := map[cellKey]cellVal{}
	spec := chart.Spec{Type: c.Kind, Title: cleanLabel(c.Title, maxChartTitle), CatTitle: cleanLabel(c.CatTitle, maxChartTitle), ValTitle: cleanLabel(c.ValTitle, maxChartTitle), Legend: c.Legend}
	catData := func(col int) *chart.Data {
		d := &chart.Data{F: mkRef(sheet, col, 2, N+1), Kind: "str", Str: make([]string, N)}
		copy(d.Str, c.Table.Categories)
		for j, s := range d.Str {
			cells[cellKey{2 + j, col}] = cellVal{str: s, isStr: true}
		}
		return d
	}
	numData := func(col int, vals []*float64) *chart.Data {
		d := &chart.Data{F: mkRef(sheet, col, 2, N+1), Kind: "num", Num: make([]*float64, N), Fmt: "General"}
		copy(d.Num, vals)
		for j, v := range d.Num {
			cells[cellKey{2 + j, col}] = num(v)
		}
		return d
	}
	for i, ts := range c.Table.Series {
		name := cleanLabel(ts.Name, maxChartName)
		s := chart.Series{Name: name}
		if scatter {
			s.XVal, s.YVal = numData(2*i, ts.X), numData(2*i+1, ts.Values)
			s.NameRef = mkRef(sheet, 2*i+1, 1, 1)
			cells[cellKey{1, 2*i + 1}] = cellVal{str: name, isStr: true}
		} else {
			if i == 0 {
				s.Cat = catData(0)
			} else {
				s.Cat = spec.Series[0].Cat
			}
			s.Val = numData(i+1, ts.Values)
			s.NameRef = mkRef(sheet, i+1, 1, 1)
			cells[cellKey{1, i + 1}] = cellVal{str: name, isStr: true}
		}
		spec.Series = append(spec.Series, s)
	}
	cdata, err := chart.New(spec)
	if err != nil {
		return "", fromChart(err)
	}
	root, err := parseXML(cdata)
	if err != nil {
		return "", err
	}
	ext := &node{kind: kElem, space: nsChart, prefix: "c", local: "externalData", attrs: []attr{{prefix: "r", local: "id", value: "rId1"}}}
	ext.add(&node{kind: kElem, space: nsChart, prefix: "c", local: "autoUpdate", attrs: []attr{{local: "val", value: "0"}}})
	root.add(ext)
	root.ensureNS("r", nsR)
	cdata = root.bytes()
	wb, _, err := blank.Blank("sheet")
	if err != nil {
		return "", invalidf("%v", err)
	}
	if wb, err = setWorkbookCells(wb, sheet, cells); err != nil {
		return "", err
	}
	if pc.s != nil {
		size := int64(len(wb) + len(cdata))
		if int64(len(pc.s.d.orig))+pc.s.added+size > maxDeckBytes {
			return "", tooLargef("the presentation would be larger than %d bytes with this chart", maxDeckBytes)
		}
		pc.s.added += size
	}
	pc.chartsNew++
	cp := nextPart(pc.pkg, "ppt/charts/chart%d.xml")
	wp := nextPart(pc.pkg, "ppt/embeddings/Microsoft_Excel_Sheet%d.xlsx")
	pc.pkg.AddDefault("xlsx", ctXlsx)
	if err := pc.pkg.SetPart(wp, ctXlsx, wb); err != nil {
		return "", fromOPC(err)
	}
	if err := pc.pkg.SetPart(cp, ctChart, cdata); err != nil {
		return "", fromOPC(err)
	}
	if err := pc.pkg.SetRels(cp, []opc.Relationship{{ID: "rId1", Type: relPackage, Target: relPath(cp, wp)}}); err != nil {
		return "", fromOPC(err)
	}
	return pc.addRel(relChart, relPath(pc.part, cp)), nil
}

func countCharts(root *node) int {
	n := 0
	var walk func(x *node, depth int)
	walk = func(x *node, depth int) {
		if x.kind != kElem || depth > maxXMLDepth {
			return
		}
		if x.is(nsA, "graphicData") && x.attrOr("uri", "") == nsChart {
			n++
			return
		}
		for _, k := range x.kids {
			walk(k, depth+1)
		}
	}
	walk(root, 0)
	return n
}
