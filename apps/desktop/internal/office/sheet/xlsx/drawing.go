package xlsx

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/opc"
)

// Charts of a sheet (ADR-0081). The drawing part of a sheet (xdr:wsDr) is kept as raw anchors; the
// anchors that hold a chart are known by the chart part they point to. Everything else in the drawing
// (pictures, shapes, slicers) stays in its anchor, untouched. Chart parts and the drawing part are
// rewritten by Bytes only when a command changed them; the state lives in the sheet so that the undo
// snapshot of a sheet carries it.

const (
	// MaxChartsPerSheet caps the charts of a sheet the editor lists and edits; the rest stay in the
	// drawing, kept as they are.
	MaxChartsPerSheet = 500

	ctDrawing  = "application/vnd.openxmlformats-officedocument.drawing+xml"
	ctChart    = "application/vnd.openxmlformats-officedocument.drawingml.chart+xml"
	relDrawing = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/drawing"
	relChart   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/chart"
	nsXDR      = "http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing"
	nsDrawA    = "http://schemas.openxmlformats.org/drawingml/2006/main"
	nsChart    = "http://schemas.openxmlformats.org/drawingml/2006/chart"
)

// CellPos is a position inside a cell: the cell and the offset from its corner in EMU.
type CellPos struct {
	Col    int   `json:"col"`
	ColOff int64 `json:"colOff,omitempty"`
	Row    int   `json:"row"`
	RowOff int64 `json:"rowOff,omitempty"`
}

// EMUPoint is an absolute position in EMU (914400 per inch, 9525 per pixel).
type EMUPoint struct {
	X int64 `json:"x"`
	Y int64 `json:"y"`
}

// EMUSize is a size in EMU.
type EMUSize struct {
	CX int64 `json:"cx"`
	CY int64 `json:"cy"`
}

// Anchor says where a drawing object sits. Kind "twoCell" uses From and To, "oneCell" From and Ext,
// "absolute" Pos and Ext.
type Anchor struct {
	Kind   string    `json:"kind"`
	From   *CellPos  `json:"from,omitempty"`
	To     *CellPos  `json:"to,omitempty"`
	Pos    *EMUPoint `json:"pos,omitempty"`
	Ext    *EMUSize  `json:"ext,omitempty"`
	EditAs string    `json:"editAs,omitempty"`
}

type chartRef struct {
	part   string // the chart part: also the id of the chart
	rid    string // the relationship id in the drawing part
	anchor *rawChild
	data   []byte // nil: the part of the package, unchanged
	isNew  bool
}

type drawState struct {
	part     string // the drawing part (named when the first chart of a sheet without a drawing is added)
	sheetRID string // relationship id of the drawing in the sheet rels ("" until written for a new drawing)
	doc      *rawDoc
	charts   []*chartRef
	removed  []*chartRef
	dirty    bool
	bad      string // why the drawing is not edited (it did not parse)
}

func (d *drawState) clone() *drawState {
	if d == nil {
		return nil
	}
	c := *d
	byOld := map[*rawChild]*rawChild{}
	if d.doc != nil {
		nd := *d.doc
		nd.children = make([]*rawChild, len(d.doc.children))
		for i, ch := range d.doc.children {
			cc := *ch
			nd.children[i] = &cc
			byOld[ch] = &cc
		}
		c.doc = &nd
	}
	c.charts = make([]*chartRef, len(d.charts))
	for i, r := range d.charts {
		rr := *r
		rr.anchor = byOld[r.anchor]
		c.charts[i] = &rr
	}
	c.removed = slices.Clone(d.removed)
	return &c
}

// DrawingSnap is the chart state of a sheet as an undo step keeps it.
type DrawingSnap struct {
	d          *drawState
	hasDrawing bool
}

// SnapDrawing captures the chart state of the sheet.
func (s *Sheet) SnapDrawing() *DrawingSnap {
	return &DrawingSnap{d: s.dr.clone(), hasDrawing: s.hasDrawing}
}

// RestoreDrawing puts the chart state back. The sheet is marked dirty.
func (s *Sheet) RestoreDrawing(snap *DrawingSnap) {
	if snap == nil {
		return
	}
	s.dr, s.hasDrawing = snap.d.clone(), snap.hasDrawing
	s.Dirty = true
}

// Equal tells whether two snapshots hold the same charts (so that an undo step does not rewrite them).
func (d *DrawingSnap) SameAs(o *DrawingSnap) bool {
	if d == nil || o == nil {
		return d == o
	}
	if d.hasDrawing != o.hasDrawing || (d.d == nil) != (o.d == nil) {
		return false
	}
	if d.d == nil {
		return true
	}
	if len(d.d.charts) != len(o.d.charts) || len(d.d.removed) != len(o.d.removed) || d.d.dirty != o.d.dirty {
		return false
	}
	for i, c := range d.d.charts {
		x := o.d.charts[i]
		if c.part != x.part || !bytes.Equal(c.data, x.data) || !bytes.Equal(c.anchor.raw, x.anchor.raw) {
			return false
		}
	}
	return true
}

func (wb *Workbook) loadDrawing(s *Sheet, srels []opc.Relationship) {
	for _, r := range srels {
		if !strings.HasSuffix(r.Type, "/relationships/drawing") {
			continue
		}
		t, ok := opc.ResolveTarget(s.Part, r)
		if !ok || !wb.pkg.Has(t) {
			return
		}
		d := &drawState{part: t, sheetRID: r.ID}
		s.dr = d
		raw, err := wb.pkg.ReadPart(t)
		if err != nil {
			d.bad = "the drawing cannot be read"
			return
		}
		if d.doc, err = splitDoc(raw); err != nil {
			d.bad = "the drawing is not well-formed"
			return
		}
		drels, err := wb.pkg.Rels(t)
		if err != nil {
			d.bad = "the drawing relationships cannot be read"
			return
		}
		byID := map[string]opc.Relationship{}
		for _, dr := range drels {
			byID[dr.ID] = dr
		}
		for _, ch := range d.doc.children {
			switch ch.name {
			case "twoCellAnchor", "oneCellAnchor", "absoluteAnchor":
			default:
				continue
			}
			_, rid := scanAnchor(ch.raw)
			if rid == "" {
				continue
			}
			rel, ok := byID[rid]
			if !ok || (!strings.HasSuffix(rel.Type, "/chart") && !strings.HasSuffix(rel.Type, "/chartEx")) {
				continue
			}
			ct, ok := opc.ResolveTarget(t, rel)
			if !ok || !wb.pkg.Has(ct) || len(d.charts) >= MaxChartsPerSheet {
				continue
			}
			d.charts = append(d.charts, &chartRef{part: ct, rid: rid, anchor: ch})
		}
		return
	}
}

// ChartEntry is a chart of a sheet: its id (the chart part name) and where it sits.
type ChartEntry struct {
	ID     string
	Anchor Anchor
}

// SheetCharts lists the charts of the sheet in drawing order.
func (wb *Workbook) SheetCharts(s *Sheet) []ChartEntry {
	if s.dr == nil {
		return nil
	}
	out := make([]ChartEntry, 0, len(s.dr.charts))
	for _, c := range s.dr.charts {
		a, _ := scanAnchor(c.anchor.raw)
		out = append(out, ChartEntry{ID: c.part, Anchor: a})
	}
	return out
}

// FindChart finds the sheet that holds the chart.
func (wb *Workbook) FindChart(id string) (*Sheet, bool) {
	for _, s := range wb.Sheets {
		if s.chart(id) != nil {
			return s, true
		}
	}
	return nil, false
}

func (s *Sheet) chart(id string) *chartRef {
	if s.dr != nil {
		for _, c := range s.dr.charts {
			if c.part == id {
				return c
			}
		}
	}
	return nil
}

// ChartBytes is the current chart part (the package's, or what a command wrote).
func (wb *Workbook) ChartBytes(s *Sheet, id string) ([]byte, error) {
	c := s.chart(id)
	if c == nil {
		return nil, fmt.Errorf("invalid-document: there is no chart %q on the sheet", id)
	}
	if c.data != nil {
		return c.data, nil
	}
	return wb.pkg.ReadPart(c.part)
}

// ChartsBad tells why the charts of the sheet cannot be edited ("" if they can).
func (s *Sheet) ChartsBad() string {
	if s.dr != nil {
		return s.dr.bad
	}
	return ""
}

// SetChartBytes replaces the chart part.
func (wb *Workbook) SetChartBytes(s *Sheet, id string, data []byte) error {
	c := s.chart(id)
	if c == nil {
		return fmt.Errorf("invalid-document: there is no chart %q on the sheet", id)
	}
	c.data = data
	s.dr.dirty, s.Dirty = true, true
	return nil
}

func (wb *Workbook) usedPartNames() map[string]bool {
	used := map[string]bool{}
	for _, n := range wb.pkg.Names() {
		used[strings.ToLower(n)] = true
	}
	for _, p := range append(slices.Clone(wb.pivots), wb.pivotRemoved...) {
		used[strings.ToLower(p.Part)] = true
	}
	for _, c := range append(slices.Clone(wb.caches), wb.cacheRemoved...) {
		used[strings.ToLower(c.DefPart)] = true
		used[strings.ToLower(c.RecPart)] = true
	}
	for _, s := range wb.Sheets {
		if s.dr == nil {
			continue
		}
		if s.dr.part != "" {
			used[strings.ToLower(s.dr.part)] = true
		}
		for _, c := range s.dr.charts {
			used[strings.ToLower(c.part)] = true
		}
		for _, c := range s.dr.removed {
			used[strings.ToLower(c.part)] = true
		}
	}
	return used
}

func freeName(used map[string]bool, format string) string {
	for i := 1; ; i++ {
		n := fmt.Sprintf(format, i)
		if !used[strings.ToLower(n)] {
			return n
		}
	}
}

const newDrawingXML = `<xdr:wsDr xmlns:xdr="` + nsXDR + `" xmlns:a="` + nsDrawA + `"></xdr:wsDr>`

var cNvPrID = regexp.MustCompile(`<(?:\w+:)?cNvPr\b[^>]*?\sid="(\d+)"`)

func (d *drawState) nextShapeID() int {
	next := 2
	if d.doc == nil {
		return next
	}
	for _, ch := range d.doc.children {
		for _, m := range cNvPrID.FindAllSubmatch(ch.raw, -1) {
			if n, err := strconv.Atoi(string(m[1])); err == nil && n >= next && n < 1<<30 {
				next = n + 1
			}
		}
	}
	return next
}

var anchorNames = map[string]string{"twoCell": "twoCellAnchor", "oneCell": "oneCellAnchor", "absolute": "absoluteAnchor"}

// AddChart adds a chart part and its anchor to the sheet, creating the drawing if the sheet has none.
func (wb *Workbook) AddChart(s *Sheet, data []byte, a Anchor) (string, error) {
	if err := checkAnchor(&a); err != nil {
		return "", err
	}
	if s.dr != nil && s.dr.bad != "" {
		return "", unsupportedf("%s: charts cannot be added to this sheet", s.dr.bad)
	}
	if s.dr != nil && len(s.dr.charts) >= MaxChartsPerSheet {
		return "", fmt.Errorf("too-large: a sheet has at most %d charts", MaxChartsPerSheet)
	}
	if wb.Strict {
		return "", unsupportedf("adding a chart to a Strict Open XML workbook")
	}
	used := wb.usedPartNames()
	if s.dr == nil {
		if s.hasDrawing {
			return "", unsupportedf("the sheet %q has a drawing the editor cannot read: add the chart in the system application", s.Name)
		}
		doc, err := splitDoc([]byte(newDrawingXML))
		if err != nil {
			return "", err
		}
		s.dr = &drawState{part: freeName(used, "xl/drawings/drawing%d.xml"), doc: doc}
		used[strings.ToLower(s.dr.part)] = true
	}
	d := s.dr
	rids := map[string]bool{}
	if wb.pkg.Has(d.part) {
		if rels, err := wb.pkg.Rels(d.part); err == nil {
			for _, r := range rels {
				rids[r.ID] = true
			}
		}
	}
	for _, c := range d.charts {
		rids[c.rid] = true
	}
	for _, c := range d.removed {
		rids[c.rid] = true
	}
	rid := ""
	for i := 1; ; i++ {
		if r := "rId" + strconv.Itoa(i); !rids[r] {
			rid = r
			break
		}
	}
	part := freeName(used, "xl/charts/chart%d.xml")
	ch := &rawChild{name: anchorNames[a.Kind], raw: buildAnchor(a, rid, d.nextShapeID())}
	d.doc.children = append(d.doc.children, ch)
	d.charts = append(d.charts, &chartRef{part: part, rid: rid, anchor: ch, data: data, isNew: true})
	d.dirty, s.Dirty, s.hasDrawing = true, true, true
	return part, nil
}

// MoveChart changes where the chart sits (same kind of anchor).
func (wb *Workbook) MoveChart(s *Sheet, id string, a Anchor) error {
	c := s.chart(id)
	if c == nil {
		return fmt.Errorf("invalid-document: there is no chart %q on the sheet", id)
	}
	if err := checkAnchor(&a); err != nil {
		return err
	}
	raw, err := rewriteAnchor(c.anchor.raw, a)
	if err != nil {
		return err
	}
	c.anchor.raw = raw
	s.dr.dirty, s.Dirty = true, true
	return nil
}

// DeleteChart removes the chart, its anchor and (on save) its part.
func (wb *Workbook) DeleteChart(s *Sheet, id string) error {
	c := s.chart(id)
	if c == nil {
		return fmt.Errorf("invalid-document: there is no chart %q on the sheet", id)
	}
	d := s.dr
	d.charts = slices.DeleteFunc(d.charts, func(x *chartRef) bool { return x == c })
	d.doc.children = slices.DeleteFunc(d.doc.children, func(x *rawChild) bool { return x == c.anchor })
	if !c.isNew {
		d.removed = append(d.removed, c)
	}
	d.dirty, s.Dirty = true, true
	return nil
}

func checkAnchor(a *Anchor) error {
	pos := func(p *CellPos) error {
		if p == nil || p.Col < 0 || p.Col > 16383 || p.Row < 0 || p.Row > 1048575 || p.ColOff < 0 || p.RowOff < 0 || p.ColOff > 1<<32 || p.RowOff > 1<<32 {
			return errors.New("invalid-document: the chart anchor is outside the grid")
		}
		return nil
	}
	size := func(e *EMUSize) error {
		if e == nil || e.CX <= 0 || e.CY <= 0 || e.CX > 1<<34 || e.CY > 1<<34 {
			return errors.New("invalid-document: the chart size is not valid")
		}
		return nil
	}
	switch a.Kind {
	case "twoCell":
		if err := pos(a.From); err != nil {
			return err
		}
		if err := pos(a.To); err != nil {
			return err
		}
		if a.To.Col < a.From.Col || a.To.Row < a.From.Row || (a.To.Col == a.From.Col && a.To.Row == a.From.Row && a.To.ColOff <= a.From.ColOff && a.To.RowOff <= a.From.RowOff) {
			return errors.New("invalid-document: the chart anchor ends before it starts")
		}
	case "oneCell":
		if err := pos(a.From); err != nil {
			return err
		}
		if err := size(a.Ext); err != nil {
			return err
		}
	case "absolute":
		if a.Pos == nil || a.Pos.X < 0 || a.Pos.Y < 0 || a.Pos.X > 1<<36 || a.Pos.Y > 1<<36 {
			return errors.New("invalid-document: the chart position is not valid")
		}
		if err := size(a.Ext); err != nil {
			return err
		}
	default:
		return fmt.Errorf("invalid-document: unknown anchor kind %q", a.Kind)
	}
	switch a.EditAs {
	case "", "twoCell", "oneCell", "absolute":
	default:
		return fmt.Errorf("invalid-document: unknown editAs %q", a.EditAs)
	}
	return nil
}

func posXML(p, tag string, c *CellPos) string {
	return "<" + p + tag + "><" + p + "col>" + strconv.Itoa(c.Col) + "</" + p + "col><" + p + "colOff>" + strconv.FormatInt(c.ColOff, 10) + "</" + p + "colOff><" + p + "row>" + strconv.Itoa(c.Row) + "</" + p + "row><" + p + "rowOff>" + strconv.FormatInt(c.RowOff, 10) + "</" + p + "rowOff></" + p + tag + ">"
}

func extXML(p string, e *EMUSize) string {
	return "<" + p + "ext cx=\"" + strconv.FormatInt(e.CX, 10) + "\" cy=\"" + strconv.FormatInt(e.CY, 10) + "\"/>"
}

func posAbsXML(p string, e *EMUPoint) string {
	return "<" + p + "pos x=\"" + strconv.FormatInt(e.X, 10) + "\" y=\"" + strconv.FormatInt(e.Y, 10) + "\"/>"
}

func buildAnchor(a Anchor, rid string, id int) []byte {
	const p = "xdr:"
	var b strings.Builder
	name := anchorNames[a.Kind]
	b.WriteString("<" + p + name)
	if a.Kind == "twoCell" {
		ea := a.EditAs
		if ea == "" {
			ea = "oneCell"
		}
		b.WriteString(" editAs=\"" + ea + "\"")
	}
	b.WriteString(" xmlns:xdr=\"" + nsXDR + "\" xmlns:a=\"" + nsDrawA + "\">")
	switch a.Kind {
	case "twoCell":
		b.WriteString(posXML(p, "from", a.From) + posXML(p, "to", a.To))
	case "oneCell":
		b.WriteString(posXML(p, "from", a.From) + extXML(p, a.Ext))
	case "absolute":
		b.WriteString(posAbsXML(p, a.Pos) + extXML(p, a.Ext))
	}
	b.WriteString("<xdr:graphicFrame macro=\"\"><xdr:nvGraphicFramePr><xdr:cNvPr id=\"" + strconv.Itoa(id) + "\" name=\"Chart " + strconv.Itoa(id-1) + "\"/><xdr:cNvGraphicFramePr/></xdr:nvGraphicFramePr>")
	b.WriteString("<xdr:xfrm><a:off x=\"0\" y=\"0\"/><a:ext cx=\"0\" cy=\"0\"/></xdr:xfrm><a:graphic><a:graphicData uri=\"" + nsChart + "\">")
	b.WriteString("<c:chart xmlns:c=\"" + nsChart + "\" xmlns:r=\"" + nsRel + "\" r:id=\"" + rid + "\"/></a:graphicData></a:graphic></xdr:graphicFrame><xdr:clientData/></" + p + name + ">")
	return []byte(b.String())
}

var (
	anchorStart = regexp.MustCompile(`^<(\w+:)?(twoCellAnchor|oneCellAnchor|absoluteAnchor)\b`)
	editAsAttr  = regexp.MustCompile(`\seditAs="[^"]*"`)
)

// rewriteAnchor puts the new position in an existing anchor of the same kind, leaving the rest of the
// anchor (the frame, the chart reference, client data, mc:AlternateContent) as it was.
func rewriteAnchor(raw []byte, a Anchor) ([]byte, error) {
	m := anchorStart.FindSubmatch(raw)
	if m == nil {
		return nil, errors.New("invalid-document: the drawing anchor cannot be read")
	}
	p := string(m[1])
	kind := map[string]string{"twoCellAnchor": "twoCell", "oneCellAnchor": "oneCell", "absoluteAnchor": "absolute"}[string(m[2])]
	if a.Kind != kind {
		return nil, fmt.Errorf("invalid-document: the chart has a %s anchor, not %s", kind, a.Kind)
	}
	qp := regexp.QuoteMeta(p)
	repl := func(src []byte, tag, with string) ([]byte, error) {
		re := regexp.MustCompile("(?s)<" + qp + tag + `\b[^>]*?(?:/>|>.*?</` + qp + tag + ">)")
		loc := re.FindIndex(src)
		if loc == nil {
			return nil, fmt.Errorf("invalid-document: the anchor has no %s", tag)
		}
		return append(append(append([]byte(nil), src[:loc[0]]...), with...), src[loc[1]:]...), nil
	}
	steps := map[string][][2]string{
		"twoCell":  {{"from", posXML(p, "from", a.From)}, {"to", posXML(p, "to", a.To)}},
		"oneCell":  nil,
		"absolute": nil,
	}
	switch kind {
	case "oneCell":
		steps[kind] = [][2]string{{"from", posXML(p, "from", a.From)}, {"ext", extXML(p, a.Ext)}}
	case "absolute":
		steps[kind] = [][2]string{{"pos", posAbsXML(p, a.Pos)}, {"ext", extXML(p, a.Ext)}}
	}
	var err error
	for _, st := range steps[kind] {
		if raw, err = repl(raw, st[0], st[1]); err != nil {
			return nil, err
		}
	}
	if kind == "twoCell" && a.EditAs != "" {
		end := bytes.IndexByte(raw, '>')
		head := editAsAttr.ReplaceAll(raw[:end+1], nil)
		i := len(head) - 1
		head = append(append(append([]byte(nil), head[:i]...), []byte(" editAs=\""+a.EditAs+"\"")...), head[i:]...)
		raw = append(head, raw[end+1:]...)
	}
	return raw, nil
}

// scanAnchor reads the position of an anchor and the relationship id of the chart it holds ("" if it
// holds no chart).
func scanAnchor(raw []byte) (a Anchor, chartRID string) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	depth := 0
	var cur *CellPos
	var field string
	for {
		tok, err := dec.RawToken()
		if err != nil {
			return a, chartRID
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch {
			case depth == 1:
				switch t.Name.Local {
				case "twoCellAnchor":
					a.Kind = "twoCell"
				case "oneCellAnchor":
					a.Kind = "oneCell"
				case "absoluteAnchor":
					a.Kind = "absolute"
				}
				a.EditAs, _ = attr(t.Attr, "editAs")
			case depth == 2 && (t.Name.Local == "from" || t.Name.Local == "to"):
				cur = &CellPos{}
				if t.Name.Local == "from" {
					a.From = cur
				} else {
					a.To = cur
				}
			case depth == 2 && t.Name.Local == "pos":
				a.Pos = &EMUPoint{X: int64(attrFloat(t.Attr, "x")), Y: int64(attrFloat(t.Attr, "y"))}
			case depth == 2 && t.Name.Local == "ext":
				a.Ext = &EMUSize{CX: int64(attrFloat(t.Attr, "cx")), CY: int64(attrFloat(t.Attr, "cy"))}
			case depth == 3 && cur != nil:
				field = t.Name.Local
			}
			if t.Name.Local == "chart" && chartRID == "" {
				for _, x := range t.Attr {
					if x.Name.Local == "id" && x.Name.Space != "" && x.Name.Space != "xmlns" {
						chartRID = x.Value
					}
				}
			}
		case xml.EndElement:
			if depth == 2 {
				cur = nil
			}
			if depth == 3 {
				field = ""
			}
			depth--
		case xml.CharData:
			if cur != nil && field != "" && depth == 3 {
				n, err := strconv.ParseInt(strings.TrimSpace(string(t)), 10, 64)
				if err != nil {
					break
				}
				switch field {
				case "col":
					cur.Col = int(n)
				case "colOff":
					cur.ColOff = n
				case "row":
					cur.Row = int(n)
				case "rowOff":
					cur.RowOff = n
				}
			}
		}
	}
}

// writeDrawing writes the drawing part, the chart parts and their relationships into pkg. It returns
// the relationship id of the drawing in the sheet rels ("" if the sheet no longer has a drawing) and
// whether the <drawing> element of the sheet must be set or removed.
func (wb *Workbook) writeDrawing(pkg *opc.Package, s *Sheet) (rid string, change bool, err error) {
	d := s.dr
	rid = d.sheetRID
	var drels []opc.Relationship
	if pkg.Has(d.part) {
		if drels, err = pkg.Rels(d.part); err != nil {
			return "", false, err
		}
	}
	for _, c := range d.removed {
		drels = slices.DeleteFunc(drels, func(r opc.Relationship) bool { return r.ID == c.rid })
		deleteChartParts(pkg, c.part)
	}
	for _, c := range d.charts {
		if c.data == nil {
			continue
		}
		ct := ""
		if c.isNew {
			ct = ctChart
			drels = append(drels, opc.Relationship{ID: c.rid, Type: relChart, Target: relTarget(d.part, c.part)})
		}
		if err := pkg.SetPart(c.part, ct, c.data); err != nil {
			return "", false, err
		}
	}
	srels, err := pkg.Rels(s.Part)
	if err != nil {
		return "", false, err
	}
	if len(d.doc.children) == 0 {
		// nothing left in the drawing: the drawing, its relationship and the element go
		pkg.DeletePart(d.part)
		had := d.sheetRID != ""
		srels = slices.DeleteFunc(srels, func(r opc.Relationship) bool { return had && r.ID == d.sheetRID })
		if err := pkg.SetRels(s.Part, srels); err != nil {
			return "", false, err
		}
		return "", had, nil
	}
	ct := ""
	if !pkg.Has(d.part) {
		ct = ctDrawing
	}
	if err := pkg.SetPart(d.part, ct, d.doc.bytes()); err != nil {
		return "", false, err
	}
	if err := pkg.SetRels(d.part, drels); err != nil {
		return "", false, err
	}
	if rid == "" {
		rid = freeRID(srels)
		srels = append(srels, opc.Relationship{ID: rid, Type: relDrawing, Target: relTarget(s.Part, d.part)})
		if err := pkg.SetRels(s.Part, srels); err != nil {
			return "", false, err
		}
		change = true
	}
	return rid, change, nil
}

// deleteChartParts removes a chart part and the parts only it used (style, colors, embedded workbook).
func deleteChartParts(pkg *opc.Package, part string) {
	rels, _ := pkg.Rels(part)
	self := opc.RelsName(part)
	var targets []string
	for _, r := range rels {
		if t, ok := opc.ResolveTarget(part, r); ok && pkg.Has(t) {
			targets = append(targets, t)
		}
	}
	pkg.DeletePart(part)
	for _, t := range targets {
		if !referencedElsewhere(pkg, t, self) {
			pkg.DeletePart(t)
		}
	}
}

func referencedElsewhere(pkg *opc.Package, target, exceptRels string) bool {
	for _, n := range pkg.Names() {
		if !strings.HasSuffix(strings.ToLower(n), ".rels") || strings.EqualFold(n, exceptRels) {
			continue
		}
		src, ok := opc.SourceOfRels(n)
		if !ok {
			continue
		}
		rels, err := pkg.Rels(src)
		if err != nil {
			continue
		}
		for _, r := range rels {
			if t, ok := opc.ResolveTarget(src, r); ok && strings.EqualFold(t, target) {
				return true
			}
		}
	}
	return false
}

// withDrawingElement returns the sheet document with its <drawing> element set (rid != "") or removed.
func withDrawingElement(doc *rawDoc, rid string) *rawDoc {
	c := *doc
	c.children = make([]*rawChild, len(doc.children))
	for i, ch := range doc.children {
		cc := *ch
		c.children[i] = &cc
	}
	if rid == "" {
		c.set("drawing", nil, sheetRank)
		return &c
	}
	c.set("drawing", []byte("<drawing xmlns:r=\""+nsRel+"\" r:id=\""+rid+"\"/>"), sheetRank)
	return &c
}

// chartPartsText returns the chart parts that commands wrote (for the sheet-name checks).
func (wb *Workbook) chartPartsText() [][]byte {
	var out [][]byte
	for _, s := range wb.Sheets {
		if s.dr == nil {
			continue
		}
		for _, c := range s.dr.charts {
			if c.data != nil {
				out = append(out, c.data)
			}
		}
	}
	return out
}
