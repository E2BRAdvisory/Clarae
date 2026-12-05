package xlsx

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/opc"
	"clarae/apps/desktop/internal/office/sheet/formula"
	"clarae/apps/desktop/internal/office/sheet/numfmt"
)

// Pivot tables (ADR-0082). The three parts of a pivot (the table definition of a sheet, the cache
// definition and the cache records of the workbook) are read into a model; a pivot the engine does not
// recompute (ReadOnlyReason set) keeps its parts byte for byte. The model objects are never mutated in
// place by commands (they are replaced), so an undo step is a copy of the lists.

// Limits (ADR-0082 section 7). Beyond them the pivot is kept as a read-only table.
const (
	MaxPivotFields     = 256
	MaxPivotItems      = 100_000
	MaxPivotRecords    = 1_000_000
	MaxPivotsPerBook   = 64
	MaxPivotAxisFields = 8
)

const (
	ctPivotTable = "application/vnd.openxmlformats-officedocument.spreadsheetml.pivotTable+xml"
	ctPivotCache = "application/vnd.openxmlformats-officedocument.spreadsheetml.pivotCacheDefinition+xml"
	ctPivotRecs  = "application/vnd.openxmlformats-officedocument.spreadsheetml.pivotCacheRecords+xml"
	relPivotTbl  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/pivotTable"
	relPivotCDef = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/pivotCacheDefinition"
	relPivotRecs = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/pivotCacheRecords"
)

// CacheVal is a value of the pivot cache: K is 'n' number, 's' text, 'b' logical (N is 0 or 1), 'e' error
// (S is the text), 'd' date (S is the ISO text of the file) or 'm' blank.
type CacheVal struct {
	K byte
	N float64
	S string
}

// CacheField is a field of the cache: the name of the source column and the shared items it lists.
type CacheField struct {
	Name      string
	Shared    []CacheVal // the shared items, in file order; indexes are what pivot fields and records use
	HasShared bool       // the field lists shared items (axis fields must)
	attrs     []xml.Attr // numFmtId, databaseField... as the file wrote them
	extra     []byte     // children of the cacheField other than sharedItems (fieldGroup...), raw
	Grouped   bool       // a fieldGroup or a formula: the engine does not recompute it
}

// Cache is a pivot cache: where its data come from and what it held at the last refresh.
type Cache struct {
	ID          int
	DefPart     string
	RecPart     string
	SourceSheet string
	SourceRef   string
	SourceName  string // a defined name instead of a range
	Fields      []CacheField
	Records     [][]CacheVal // nil if the records were not read (too many) or are absent
	RecordCount int
	def         []byte // the definition as the file has it ("" for a new cache)
	isNew       bool   // needs its part names
	fresh       bool   // not in the package the workbook was opened from
	Reason      string // why the cache cannot be recomputed
}

// PivotField is a field of the table.
type PivotField struct {
	Name      string
	Axis      string   // "row", "col", "page", or "" (a field that is only used as a value)
	Items     []string // display labels in item order (axis fields)
	ItemIdx   []int    // shared item index of each item
	Hidden    []string // labels of the hidden items
	Sort      string   // "asc", "desc" or "" (source order)
	Subtotals bool
	attrs     []xml.Attr // attributes the model does not know
	extra     []byte     // children other than items
}

// PivotPage is a page (report filter) field with the selected item (nil: all).
type PivotPage struct {
	Field int
	Item  *string
}

// PivotData is a value field.
type PivotData struct {
	Field  int
	Fn     string // sum, count, average, min, max
	Name   string
	NumFmt string // a format code, "" for General
	fmtID  int
}

// Pivot is a pivot table of a sheet.
type Pivot struct {
	Part     string // the table part: the id
	Sheet    string // the sheet that holds it
	Name     string
	Location Rect
	CacheID  int
	Fields   []PivotField
	Rows     []int
	Cols     []int
	Pages    []PivotPage
	Data     []PivotData
	RowGrand bool // a grand total column (rowGrandTotals)
	ColGrand bool // a grand total row (colGrandTotals)
	Layout   string
	// Reason is why the engine does not recompute the pivot ("" if it does).
	Reason string

	def   []byte
	isNew bool // needs its part names (not yet allocated)
	fresh bool // not in the package the workbook was opened from
	dirty bool
}

// PivotSnap is the pivot state as an undo step keeps it.
type PivotSnap struct {
	pivots  []*Pivot
	caches  []*Cache
	removed []*Pivot
	oldC    []*Cache
}

func (wb *Workbook) PivotSnapshot() *PivotSnap {
	return &PivotSnap{pivots: slices.Clone(wb.pivots), caches: slices.Clone(wb.caches), removed: slices.Clone(wb.pivotRemoved), oldC: slices.Clone(wb.cacheRemoved)}
}

// RestorePivots puts the pivot state back.
func (wb *Workbook) RestorePivots(sn *PivotSnap) {
	if sn == nil {
		return
	}
	wb.pivots, wb.caches, wb.pivotRemoved, wb.cacheRemoved = slices.Clone(sn.pivots), slices.Clone(sn.caches), slices.Clone(sn.removed), slices.Clone(sn.oldC)
	wb.wbDirty, wb.pivotsChanged = true, true
	for _, s := range wb.Sheets {
		s.Dirty = true
	}
}

// Pivots lists the pivot tables of the workbook.
func (wb *Workbook) Pivots() []*Pivot { return slices.Clone(wb.pivots) }

// PivotByID finds a pivot.
func (wb *Workbook) PivotByID(id string) *Pivot {
	for _, p := range wb.pivots {
		if p.Part == id {
			return p
		}
	}
	return nil
}

// CacheOf returns the cache of a pivot.
func (wb *Workbook) CacheOf(p *Pivot) *Cache {
	for _, c := range wb.caches {
		if c.ID == p.CacheID {
			return c
		}
	}
	return nil
}

// PivotsOnSheet lists the pivots whose table is on the sheet.
func (wb *Workbook) PivotsOnSheet(name string) []*Pivot {
	var out []*Pivot
	for _, p := range wb.pivots {
		if formula.SameSheet(p.Sheet, name) {
			out = append(out, p)
		}
	}
	return out
}

// PivotsOfSource lists the pivots (and caches) that read the sheet.
func (wb *Workbook) pivotsReadSheet(name string) bool {
	for _, c := range wb.caches {
		if formula.SameSheet(c.SourceSheet, name) {
			return true
		}
	}
	return false
}

// PivotAreaAt returns the pivot whose table (or page filters) covers the cell.
func (wb *Workbook) PivotAreaAt(sheet string, row, col int) *Pivot {
	for _, p := range wb.pivots {
		if !formula.SameSheet(p.Sheet, sheet) {
			continue
		}
		if p.Area().Contains(row, col) {
			return p
		}
	}
	return nil
}

// Area is the table and its page filter cells.
func (p *Pivot) Area() Rect {
	r := p.Location
	if n := len(p.Pages); n > 0 {
		r.R1 = max(0, r.R1-n-1)
	}
	return r
}

// ---- reading ----

func (wb *Workbook) loadPivots() {
	var tables []string
	sheetOf := map[string]*Sheet{}
	for _, s := range wb.Sheets {
		rels, err := wb.pkg.Rels(s.Part)
		if err != nil {
			continue
		}
		for _, r := range rels {
			if !strings.HasSuffix(r.Type, "/pivotTable") {
				continue
			}
			if t, ok := opc.ResolveTarget(s.Part, r); ok && wb.pkg.Has(t) {
				tables = append(tables, t)
				sheetOf[t] = s
			}
		}
	}
	if len(tables) == 0 {
		return
	}
	// the caches, by id, from workbook.xml
	cacheParts := map[int]string{}
	if ch := wb.wbDoc.child("pivotCaches"); ch != nil {
		sub, err := splitDoc(ch.raw)
		if err == nil {
			wrels, _ := wb.pkg.Rels(wb.wbPart)
			byID := map[string]opc.Relationship{}
			for _, r := range wrels {
				byID[r.ID] = r
			}
			for _, c := range sub.children {
				a := startAttrs(c.raw)
				id := attrInt(a, "cacheId", -1)
				if rel, ok := byID[attrString(a, "id")]; ok && id >= 0 {
					if t, ok := opc.ResolveTarget(wb.wbPart, rel); ok && wb.pkg.Has(t) {
						cacheParts[id] = t
					}
				}
			}
		}
	}
	slicers := false
	for _, n := range wb.pkg.Names() {
		if strings.HasPrefix(strings.ToLower(n), "xl/slicercaches/") || strings.HasPrefix(strings.ToLower(n), "xl/timelinecaches/") {
			slicers = true
		}
	}
	for _, t := range tables {
		if len(wb.pivots) >= MaxPivotsPerBook {
			break
		}
		p := wb.readPivot(t, sheetOf[t], cacheParts)
		if p == nil {
			continue
		}
		if slicers && p.Reason == "" {
			p.Reason = "slicers: a slicer or a timeline reads the items of the pivot tables"
		}
		wb.pivots = append(wb.pivots, p)
	}
	wb.pivotsLoaded = true
}

var pivotDefOK = map[string]bool{"location": true, "pivotFields": true, "rowFields": true, "rowItems": true, "colFields": true, "colItems": true,
	"pageFields": true, "dataFields": true, "formats": true, "pivotTableStyleInfo": true, "extLst": true, "chartFormats": true, "conditionalFormats": true}

func (wb *Workbook) readPivot(part string, host *Sheet, cacheParts map[int]string) *Pivot {
	raw, err := wb.pkg.ReadPart(part)
	if err != nil {
		return nil
	}
	doc, err := splitDoc(raw)
	if err != nil || doc.rootName == "" || !strings.HasSuffix(doc.rootName, "pivotTableDefinition") {
		return nil
	}
	root := startAttrs(doc.rootStart)
	p := &Pivot{Part: part, Sheet: host.Name, Name: attrString(root, "name"), def: raw, Layout: "compact", RowGrand: true, ColGrand: true}
	p.CacheID = attrInt(root, "cacheId", -1)
	if v, ok := attr(root, "rowGrandTotals"); ok {
		p.RowGrand = v != "0" && v != "false"
	}
	if v, ok := attr(root, "colGrandTotals"); ok {
		p.ColGrand = v != "0" && v != "false"
	}
	if v, ok := attr(root, "compact"); ok && (v == "0" || v == "false") {
		p.Layout = "outline"
		if o, ok := attr(root, "outline"); ok && (o == "0" || o == "false") {
			p.Layout = "tabular"
		}
	}
	if attrBool(root, "dataOnRows") {
		p.reason("data-on-rows: the values are laid out on the rows")
	}
	if p.Layout != "compact" {
		p.reason("layout: only the compact layout is recomputed (this one is " + p.Layout + ")")
	}
	cache := wb.cacheFor(p.CacheID, cacheParts)
	if cache == nil {
		p.reason("cache: the pivot cache cannot be read")
	} else if cache.Reason != "" {
		p.reason(cache.Reason)
	}
	for _, ch := range doc.children {
		switch ch.name {
		case "location":
			if r, ok := ParseRange(attrString(startAttrs(ch.raw), "ref")); ok {
				p.Location = r
			} else {
				p.reason("location: the area cannot be read")
			}
		case "pivotFields":
			sub, err := splitDoc(ch.raw)
			if err != nil {
				p.reason("pivotFields: not well-formed")
				continue
			}
			if len(sub.children) > MaxPivotFields {
				p.reason("too-large: more fields than the limit")
				continue
			}
			for i, f := range sub.children {
				pf := wb.readPivotField(f.raw, cache, i)
				if pf.Axis == "bad" {
					pf.Axis = ""
					p.reason("pivotField: an item or a sort order the engine cannot read or recompute")
				}
				p.Fields = append(p.Fields, pf)
			}
		case "rowFields", "colFields":
			sub, err := splitDoc(ch.raw)
			if err != nil {
				p.reason(ch.name + ": not well-formed")
				continue
			}
			for _, f := range sub.children {
				x := attrInt(startAttrs(f.raw), "x", -9)
				switch {
				case x == -2 && ch.name == "rowFields":
					p.reason("data-on-rows: the values are laid out on the rows")
				case x == -2:
				case x < 0:
					p.reason(ch.name + ": a field the engine does not know")
				case ch.name == "rowFields":
					p.Rows = append(p.Rows, x)
				default:
					p.Cols = append(p.Cols, x)
				}
			}
		case "pageFields":
			sub, err := splitDoc(ch.raw)
			if err != nil {
				p.reason("pageFields: not well-formed")
				continue
			}
			for _, f := range sub.children {
				a := startAttrs(f.raw)
				pg := PivotPage{Field: attrInt(a, "fld", -1)}
				if v, ok := attr(a, "item"); ok {
					pg.Item = new(string)
					*pg.Item = "\x00" + v // resolved to a label below, once the fields are known
				}
				if v, ok := attr(a, "hier"); ok && v != "-1" && v != "" {
					p.reason("olap: a page field of a hierarchy")
				}
				p.Pages = append(p.Pages, pg)
			}
		case "dataFields":
			sub, err := splitDoc(ch.raw)
			if err != nil {
				p.reason("dataFields: not well-formed")
				continue
			}
			for _, f := range sub.children {
				a := startAttrs(f.raw)
				d := PivotData{Field: attrInt(a, "fld", -1), Fn: "sum", Name: attrString(a, "name")}
				if v, ok := attr(a, "subtotal"); ok {
					d.Fn = v
					if !slices.Contains([]string{"sum", "count", "average", "min", "max"}, v) {
						p.reason("function: the value function " + v + " is not recomputed")
					}
				}
				if v, ok := attr(a, "showDataAs"); ok && v != "normal" {
					p.reason("show-as: a value shown as " + v)
				}
				d.fmtID = attrInt(a, "numFmtId", 0)
				if d.fmtID != 0 {
					d.NumFmt = wb.Styles.NumFmtCode(d.fmtID, numfmt.EN)
				}
				p.Data = append(p.Data, d)
			}
		case "calculatedItems", "filters", "pivotHierarchies", "rowHierarchiesUsage", "colHierarchiesUsage":
			p.reason(ch.name + ": the pivot has " + ch.name + " the engine does not recompute")
		default:
			if !pivotDefOK[ch.name] {
				p.reason(ch.name + ": not known")
			}
		}
	}
	if len(p.Data) == 0 {
		p.reason("no-values: the pivot has no value field")
	}
	if len(p.Cols) > 1 {
		p.reason("nested-columns: the engine recomputes one column field")
	}
	if len(p.Rows) > MaxPivotAxisFields || len(p.Cols) > MaxPivotAxisFields || len(p.Data) > MaxPivotAxisFields {
		p.reason("too-large: more fields on an axis than the limit")
	}
	for _, pg := range p.Pages {
		if pg.Field < 0 || pg.Field >= len(p.Fields) {
			p.reason("pageFields: a field that does not exist")
			continue
		}
		if pg.Item != nil {
			idx, _ := strconv.Atoi((*pg.Item)[1:])
			f := &p.Fields[pg.Field]
			found := false
			for i, ix := range f.ItemIdx {
				if ix == idx && i < len(f.Items) {
					*pg.Item = f.Items[i]
					found = true
				}
			}
			if !found {
				pg.Item = nil
				p.reason("pageFields: the selected item does not exist")
			}
		}
	}
	for _, pg := range p.Pages {
		if pg.Field >= 0 && pg.Field < len(p.Fields) && len(p.Fields[pg.Field].Hidden) > 0 {
			p.reason("pageFields: a page filter with several items selected")
		}
	}
	if cache != nil && len(p.Fields) != len(cache.Fields) {
		p.reason("cache: the table and its cache have a different number of fields")
	}
	for _, i := range append(append([]int(nil), p.Rows...), p.Cols...) {
		if i < 0 || i >= len(p.Fields) {
			p.reason("fields: a row or column field that does not exist")
		}
	}
	for _, d := range p.Data {
		if d.Field < 0 || d.Field >= len(p.Fields) {
			p.reason("fields: a value field that does not exist")
		}
	}
	for i, f := range p.Fields {
		switch f.Axis {
		case "row", "col", "page":
			if cache != nil && i < len(cache.Fields) && !cache.Fields[i].HasShared {
				p.reason("cache: an axis field without shared items")
			}
		}
	}
	if cache != nil && p.Reason == "" && cache.SourceSheet != "" && wb.SheetByName(cache.SourceSheet) == nil {
		p.reason("source-missing: the source sheet does not exist")
	}
	return p
}

func (p *Pivot) reason(r string) {
	if p.Reason == "" {
		p.Reason = r
	}
}

func (wb *Workbook) cacheFor(id int, cacheParts map[int]string) *Cache {
	for _, c := range wb.caches {
		if c.ID == id {
			return c
		}
	}
	part, ok := cacheParts[id]
	if !ok {
		return nil
	}
	c := wb.readCache(id, part)
	if c != nil {
		wb.caches = append(wb.caches, c)
	}
	return c
}

func cacheValOf(n string, a []xml.Attr) (CacheVal, bool) {
	v := attrString(a, "v")
	switch n {
	case "s":
		return CacheVal{K: 's', S: v}, true
	case "n":
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil || f != f {
			return CacheVal{}, false
		}
		return CacheVal{K: 'n', N: f}, true
	case "b":
		if v == "1" || v == "true" {
			return CacheVal{K: 'b', N: 1}, true
		}
		return CacheVal{K: 'b'}, true
	case "e":
		return CacheVal{K: 'e', S: v}, true
	case "d":
		return CacheVal{K: 'd', S: v}, true
	case "m":
		return CacheVal{K: 'm'}, true
	}
	return CacheVal{}, false
}

func (wb *Workbook) readCache(id int, part string) *Cache {
	raw, err := wb.pkg.ReadPart(part)
	if err != nil {
		return nil
	}
	doc, err := splitDoc(raw)
	if err != nil || !strings.HasSuffix(doc.rootName, "pivotCacheDefinition") {
		return nil
	}
	root := startAttrs(doc.rootStart)
	c := &Cache{ID: id, DefPart: part, def: raw, RecordCount: attrInt(root, "recordCount", 0)}
	if v, ok := attr(root, "id"); ok {
		rels, _ := wb.pkg.Rels(part)
		for _, r := range rels {
			if r.ID == v {
				if t, ok := opc.ResolveTarget(part, r); ok && wb.pkg.Has(t) {
					c.RecPart = t
				}
			}
		}
	}
	for _, ch := range doc.children {
		switch ch.name {
		case "cacheSource":
			a := startAttrs(ch.raw)
			if t := attrString(a, "type"); t != "worksheet" {
				c.Reason = "external-source: the pivot reads " + t + " data"
			}
			if attr0(a, "connectionId") != "" {
				c.Reason = "connection: the pivot reads a connection"
			}
			sub, err := splitDoc(ch.raw)
			if err != nil || len(sub.children) == 0 {
				c.Reason = orFirst(c.Reason, "source: the cache source cannot be read")
				continue
			}
			ws := startAttrs(sub.children[0].raw)
			if attrString(ws, "id") != "" {
				c.Reason = orFirst(c.Reason, "external-source: the source is in another workbook")
			}
			c.SourceSheet, c.SourceRef, c.SourceName = attrString(ws, "sheet"), attrString(ws, "ref"), attrString(ws, "name")
			if c.SourceName != "" && c.SourceRef == "" {
				c.resolveName(wb)
			}
			if c.SourceRef != "" {
				if _, ok := ParseRange(c.SourceRef); !ok {
					c.Reason = orFirst(c.Reason, "source: the source range cannot be read")
				}
			} else {
				c.Reason = orFirst(c.Reason, "source: the source is a table or a name the engine cannot resolve")
			}
		case "cacheFields":
			sub, err := splitDoc(ch.raw)
			if err != nil || len(sub.children) > MaxPivotFields {
				c.Reason = orFirst(c.Reason, "cache: the fields cannot be read")
				continue
			}
			for _, f := range sub.children {
				c.Fields = append(c.Fields, readCacheField(f.raw))
				if c.Fields[len(c.Fields)-1].Grouped {
					c.Reason = orFirst(c.Reason, "grouping: a field is grouped or calculated")
				}
			}
		case "cacheHierarchies", "kpis", "tupleCache", "calculatedItems", "calculatedMembers", "dimensions", "measureGroups", "maps":
			c.Reason = orFirst(c.Reason, "olap: the cache has "+ch.name)
		}
	}
	if c.RecPart != "" && c.RecordCount <= MaxPivotRecords {
		c.Records = wb.readRecords(c)
	}
	return c
}

func attr0(a []xml.Attr, k string) string { v, _ := attr(a, k); return v }

func orFirst(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (c *Cache) resolveName(wb *Workbook) {
	for _, n := range wb.Names {
		if n.LocalSheet == -1 && strings.EqualFold(n.Name, c.SourceName) && n.Node != nil {
			if r, ok := n.Node.(*formula.Ref); ok && r.HasSheet && !r.IsExternal() && r.Sheet2 == "" && r.Whole == formula.WholeNone {
				c.SourceSheet = r.Sheet
				c.SourceRef = RangeString(Rect{r.R1, r.C1, r.R2, r.C2})
			}
		}
	}
}

func readCacheField(raw []byte) CacheField {
	f := CacheField{}
	doc, err := splitDoc(raw)
	if err != nil {
		f.Grouped = true
		return f
	}
	for _, a := range startAttrs(doc.rootStart) {
		switch a.Name.Local {
		case "name":
			f.Name = a.Value
		case "formula":
			f.Grouped = true
			f.attrs = append(f.attrs, a)
		default:
			f.attrs = append(f.attrs, a)
		}
	}
	var extra bytes.Buffer
	for _, ch := range doc.children {
		switch ch.name {
		case "sharedItems":
			sub, err := splitDoc(ch.raw)
			if err != nil {
				f.Grouped = true
				continue
			}
			for _, it := range sub.children {
				if len(f.Shared) >= MaxPivotItems {
					f.Grouped = true
					break
				}
				if v, ok := cacheValOf(it.name, startAttrs(it.raw)); ok {
					f.Shared = append(f.Shared, v)
				}
			}
			f.HasShared = len(sub.children) > 0
		case "fieldGroup":
			f.Grouped = true
			extra.Write(ch.raw)
		default:
			extra.Write(ch.raw)
		}
	}
	f.extra = extra.Bytes()
	return f
}

func (wb *Workbook) readRecords(c *Cache) [][]CacheVal {
	raw, err := wb.pkg.ReadPart(c.RecPart)
	if err != nil {
		return nil
	}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var out [][]CacheVal
	var cur []CacheVal
	in := false
	for {
		tok, err := dec.RawToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "r" {
				in, cur = true, make([]CacheVal, 0, len(c.Fields))
				continue
			}
			if !in {
				continue
			}
			if t.Name.Local == "x" {
				i := attrInt(t.Attr, "v", -1)
				k := len(cur)
				if k < len(c.Fields) && i >= 0 && i < len(c.Fields[k].Shared) {
					cur = append(cur, c.Fields[k].Shared[i])
				} else {
					cur = append(cur, CacheVal{K: 'm'})
				}
				continue
			}
			if v, ok := cacheValOf(t.Name.Local, t.Attr); ok {
				cur = append(cur, v)
			}
		case xml.EndElement:
			if t.Name.Local == "r" && in {
				in = false
				out = append(out, cur)
				if len(out) > MaxPivotRecords {
					return nil
				}
			}
		}
	}
	return out
}

func (wb *Workbook) readPivotField(raw []byte, cache *Cache, idx int) PivotField {
	f := PivotField{Subtotals: true}
	if cache != nil && idx < len(cache.Fields) {
		f.Name = cache.Fields[idx].Name
	}
	doc, err := splitDoc(raw)
	if err != nil {
		f.Axis = "bad"
		return f
	}
	subtotal := true
	for _, a := range startAttrs(doc.rootStart) {
		switch a.Name.Local {
		case "axis":
			switch a.Value {
			case "axisRow":
				f.Axis = "row"
			case "axisCol":
				f.Axis = "col"
			case "axisPage":
				f.Axis = "page"
			default:
				f.attrs = append(f.attrs, a)
			}
		case "sortType":
			switch a.Value {
			case "ascending":
				f.Sort = "asc"
			case "descending":
				f.Sort = "desc"
			}
		case "defaultSubtotal":
			subtotal = a.Value != "0" && a.Value != "false"
		case "dataField", "showAll":
		default:
			f.attrs = append(f.attrs, a)
		}
	}
	f.Subtotals = subtotal
	var extra bytes.Buffer
	for _, ch := range doc.children {
		if ch.name == "autoSortScope" {
			f.Axis = "bad" // sorted by a value: the engine sorts by label only
		}
		if ch.name != "items" {
			extra.Write(ch.raw)
			continue
		}
		sub, err := splitDoc(ch.raw)
		if err != nil {
			f.Axis = "bad"
			continue
		}
		for _, it := range sub.children {
			a := startAttrs(it.raw)
			if t := attrString(a, "t"); t != "" {
				continue // default (subtotal), sum, count...: the totals row
			}
			x := attrInt(a, "x", -1)
			label := ""
			if cache != nil && idx < len(cache.Fields) && x >= 0 && x < len(cache.Fields[idx].Shared) {
				label = CacheLabel(cache.Fields[idx].Shared[x])
			} else {
				f.Axis = "bad"
			}
			f.Items = append(f.Items, label)
			f.ItemIdx = append(f.ItemIdx, x)
			if attrBool(a, "h") {
				f.Hidden = append(f.Hidden, label)
			}
		}
	}
	f.extra = extra.Bytes()
	return f
}

// CacheLabel is the text of a cache value, as a pivot shows it.
func CacheLabel(v CacheVal) string {
	switch v.K {
	case 'n':
		return numStr(v.N)
	case 's', 'e', 'd':
		return v.S
	case 'b':
		if v.N != 0 {
			return "TRUE"
		}
		return "FALSE"
	}
	return "(blank)"
}

// ---- writing ----

func attrsString(a []xml.Attr) string {
	var b strings.Builder
	for _, x := range a {
		b.WriteString(rawAttrString(x))
	}
	return b.String()
}

func cacheValXML(v CacheVal) string {
	switch v.K {
	case 'n':
		return "<n v=\"" + numStr(v.N) + "\"/>"
	case 's':
		return "<s v=\"" + escAttr(v.S) + "\"/>"
	case 'b':
		return "<b v=\"" + strconv.Itoa(int(v.N)) + "\"/>"
	case 'e':
		return "<e v=\"" + escAttr(v.S) + "\"/>"
	case 'd':
		return "<d v=\"" + escAttr(v.S) + "\"/>"
	}
	return "<m/>"
}

// sharedItemsXML writes a sharedItems element: the list (if listed) and the flags that describe the field.
func sharedItemsXML(f CacheField, vals []CacheVal) string {
	var str, num, blank, mixed, boolv, errv, date bool
	allInt := true
	minV, maxV := 0.0, 0.0
	first := true
	for _, v := range vals {
		switch v.K {
		case 's':
			str = true
		case 'n':
			num = true
			if v.N != float64(int64(v.N)) {
				allInt = false
			}
			if first || v.N < minV {
				minV = v.N
			}
			if first || v.N > maxV {
				maxV = v.N
			}
			first = false
		case 'm':
			blank = true
		case 'b':
			boolv = true
		case 'e':
			errv = true
		case 'd':
			date = true
		}
	}
	mixed = (str && (num || boolv)) || (num && boolv)
	var b strings.Builder
	b.WriteString("<sharedItems")
	if !str && !blank && !errv && (num || boolv || date) {
		b.WriteString(" containsSemiMixedTypes=\"0\"")
	}
	if !str {
		b.WriteString(" containsString=\"0\"")
	}
	if blank {
		b.WriteString(" containsBlank=\"1\"")
	}
	if num {
		b.WriteString(" containsNumber=\"1\"")
		if allInt {
			b.WriteString(" containsInteger=\"1\"")
		}
		b.WriteString(" minValue=\"" + numStr(minV) + "\" maxValue=\"" + numStr(maxV) + "\"")
	}
	if mixed {
		b.WriteString(" containsMixedTypes=\"1\"")
	}
	if !f.HasShared {
		b.WriteString("/>")
		return b.String()
	}
	b.WriteString(" count=\"" + strconv.Itoa(len(f.Shared)) + "\">")
	for _, v := range f.Shared {
		b.WriteString(cacheValXML(v))
	}
	b.WriteString("</sharedItems>")
	return b.String()
}

var recordCountRe = regexp.MustCompile(`\srecordCount="[^"]*"`)
var refreshOnLoadRe = regexp.MustCompile(`\srefreshOnLoad="[^"]*"`)

func setRootAttr(start []byte, re *regexp.Regexp, name, val string) []byte {
	start = re.ReplaceAll(start, nil)
	i := bytes.IndexByte(start, '>')
	if i < 0 {
		return start
	}
	if i > 0 && start[i-1] == '/' {
		i--
	}
	return append(append(append([]byte(nil), start[:i]...), []byte(" "+name+"=\""+escAttr(val)+"\"")...), start[i:]...)
}

// cacheDefBytes writes the cache definition: the one of the file with the fields (and the record count)
// rewritten, or a new one.
func (c *Cache) cacheDefBytes(recRID string, vals [][]CacheVal) ([]byte, error) {
	var fields strings.Builder
	fields.WriteString("<cacheFields count=\"" + strconv.Itoa(len(c.Fields)) + "\">")
	for i, f := range c.Fields {
		col := make([]CacheVal, 0, len(vals))
		for _, r := range vals {
			if i < len(r) {
				col = append(col, r[i])
			}
		}
		fields.WriteString("<cacheField name=\"" + escAttr(f.Name) + "\"" + attrsString(f.attrs) + ">")
		fields.WriteString(sharedItemsXML(f, col))
		fields.Write(f.extra)
		fields.WriteString("</cacheField>")
	}
	fields.WriteString("</cacheFields>")
	src := "<cacheSource type=\"worksheet\"><worksheetSource ref=\"" + escAttr(c.SourceRef) + "\" sheet=\"" + escAttr(c.SourceSheet) + "\"/></cacheSource>"
	if c.def == nil {
		var b strings.Builder
		b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>\n<pivotCacheDefinition xmlns=\"" + nsMain + "\" xmlns:r=\"" + nsRel + "\" r:id=\"" + recRID + "\" refreshOnLoad=\"1\" refreshedBy=\"Clarae\" refreshedDate=\"45000\" createdVersion=\"6\" refreshedVersion=\"6\" minRefreshableVersion=\"3\" recordCount=\"" + strconv.Itoa(len(vals)) + "\">")
		b.WriteString(src + fields.String() + "</pivotCacheDefinition>")
		return []byte(b.String()), nil
	}
	doc, err := splitDoc(c.def)
	if err != nil {
		return nil, err
	}
	doc.rootStart = setRootAttr(doc.rootStart, recordCountRe, "recordCount", strconv.Itoa(len(vals)))
	doc.rootStart = setRootAttr(doc.rootStart, refreshOnLoadRe, "refreshOnLoad", "1")
	for _, ch := range doc.children {
		if ch.name == "cacheFields" {
			ch.raw = []byte(fields.String())
		}
	}
	return doc.bytes(), nil
}

func (c *Cache) recordsBytes(vals [][]CacheVal) []byte {
	idx := make([]map[CacheVal]int, len(c.Fields))
	for i, f := range c.Fields {
		if f.HasShared {
			idx[i] = make(map[CacheVal]int, len(f.Shared))
			for j, v := range f.Shared {
				idx[i][v] = j
			}
		}
	}
	var b bytes.Buffer
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>\n<pivotCacheRecords xmlns=\"" + nsMain + "\" xmlns:r=\"" + nsRel + "\" count=\"" + strconv.Itoa(len(vals)) + "\">")
	for _, r := range vals {
		b.WriteString("<r>")
		for i, v := range r {
			if i < len(idx) && idx[i] != nil {
				if j, ok := idx[i][v]; ok {
					b.WriteString("<x v=\"" + strconv.Itoa(j) + "\"/>")
					continue
				}
			}
			b.WriteString(cacheValXML(v))
		}
		b.WriteString("</r>")
	}
	b.WriteString("</pivotCacheRecords>")
	return b.Bytes()
}

// PivotItem is one entry of rowItems or colItems.
type PivotItem struct {
	Repeat int    // r: items repeated from the previous one
	Type   string // "" data, "grand"
	DataIx int    // i: the value field of the entry
	Idx    []int  // x values: indexes into the items of the fields
}

func itemsXML(tag string, items []PivotItem) string {
	var b strings.Builder
	b.WriteString("<" + tag + " count=\"" + strconv.Itoa(len(items)) + "\">")
	for _, it := range items {
		b.WriteString("<i")
		if it.Type != "" {
			b.WriteString(" t=\"" + it.Type + "\"")
		}
		if it.Repeat > 0 {
			b.WriteString(" r=\"" + strconv.Itoa(it.Repeat) + "\"")
		}
		if it.DataIx > 0 {
			b.WriteString(" i=\"" + strconv.Itoa(it.DataIx) + "\"")
		}
		if len(it.Idx) == 0 {
			b.WriteString("/>")
			continue
		}
		b.WriteByte('>')
		for _, x := range it.Idx {
			if x == 0 {
				b.WriteString("<x/>")
			} else {
				b.WriteString("<x v=\"" + strconv.Itoa(x) + "\"/>")
			}
		}
		b.WriteString("</i>")
	}
	b.WriteString("</" + tag + ">")
	return b.String()
}

var fnAttr = map[string]string{"sum": "", "count": "count", "average": "average", "min": "min", "max": "max"}

// PivotLayout is what a refresh computes about the shape of the result, for the definition.
type PivotLayout struct {
	Location   Rect
	HeaderRows int
	RowItems   []PivotItem
	ColItems   []PivotItem
	ColFields  []int // the column fields, with -2 for the value fields placed on columns
	PageRows   int
}

// definitionBytes writes the table definition of a pivot from its model and layout. An existing
// definition keeps what the model does not cover (style, formats, extension list).
func (p *Pivot) definitionBytes(cacheRID string, lay PivotLayout, wbCacheID int) ([]byte, error) {
	var pf strings.Builder
	pf.WriteString("<pivotFields count=\"" + strconv.Itoa(len(p.Fields)) + "\">")
	dataOf := map[int]bool{}
	for _, d := range p.Data {
		dataOf[d.Field] = true
	}
	for i, f := range p.Fields {
		pf.WriteString("<pivotField")
		switch f.Axis {
		case "row":
			pf.WriteString(" axis=\"axisRow\"")
		case "col":
			pf.WriteString(" axis=\"axisCol\"")
		case "page":
			pf.WriteString(" axis=\"axisPage\"")
		}
		if dataOf[i] {
			pf.WriteString(" dataField=\"1\"")
		}
		pf.WriteString(attrsString(f.attrs))
		switch f.Sort {
		case "asc":
			pf.WriteString(" sortType=\"ascending\"")
		case "desc":
			pf.WriteString(" sortType=\"descending\"")
		}
		pf.WriteString(" showAll=\"0\"")
		if !f.Subtotals {
			pf.WriteString(" defaultSubtotal=\"0\"")
		}
		if f.Axis == "" || len(f.ItemIdx) == 0 {
			if len(f.extra) == 0 {
				pf.WriteString("/>")
				continue
			}
			pf.WriteString(">" + string(f.extra) + "</pivotField>")
			continue
		}
		pf.WriteString("><items count=\"" + strconv.Itoa(len(f.ItemIdx)+1) + "\">")
		for k, ix := range f.ItemIdx {
			pf.WriteString("<item")
			if k < len(f.Items) && slices.Contains(f.Hidden, f.Items[k]) {
				pf.WriteString(" h=\"1\"")
			}
			pf.WriteString(" x=\"" + strconv.Itoa(ix) + "\"/>")
		}
		pf.WriteString("<item t=\"default\"/></items>" + string(f.extra) + "</pivotField>")
	}
	pf.WriteString("</pivotFields>")
	fieldList := func(tag string, idx []int, dataMark bool) string {
		if len(idx) == 0 && !dataMark {
			return ""
		}
		var b strings.Builder
		b.WriteString("<" + tag + " count=\"" + strconv.Itoa(len(idx)) + "\">")
		for _, x := range idx {
			b.WriteString("<field x=\"" + strconv.Itoa(x) + "\"/>")
		}
		b.WriteString("</" + tag + ">")
		return b.String()
	}
	rowFields := fieldList("rowFields", p.Rows, false)
	colFields := fieldList("colFields", lay.ColFields, false)
	var pages string
	if len(p.Pages) > 0 {
		var b strings.Builder
		b.WriteString("<pageFields count=\"" + strconv.Itoa(len(p.Pages)) + "\">")
		for _, pg := range p.Pages {
			b.WriteString("<pageField fld=\"" + strconv.Itoa(pg.Field) + "\"")
			if pg.Item != nil {
				f := p.Fields[pg.Field]
				for k, l := range f.Items {
					if l == *pg.Item && k < len(f.ItemIdx) {
						b.WriteString(" item=\"" + strconv.Itoa(k) + "\"")
						break
					}
				}
			}
			b.WriteString(" hier=\"-1\"/>")
		}
		b.WriteString("</pageFields>")
		pages = b.String()
	}
	var df strings.Builder
	df.WriteString("<dataFields count=\"" + strconv.Itoa(len(p.Data)) + "\">")
	for _, d := range p.Data {
		df.WriteString("<dataField name=\"" + escAttr(d.Name) + "\" fld=\"" + strconv.Itoa(d.Field) + "\"")
		if a := fnAttr[d.Fn]; a != "" {
			df.WriteString(" subtotal=\"" + a + "\"")
		}
		df.WriteString(" baseField=\"0\" baseItem=\"0\"")
		if d.fmtID != 0 {
			df.WriteString(" numFmtId=\"" + strconv.Itoa(d.fmtID) + "\"")
		}
		df.WriteString("/>")
	}
	df.WriteString("</dataFields>")
	firstHeader := 0
	if len(p.Cols) > 0 {
		firstHeader = 1
	}
	loc := fmt.Sprintf("<location ref=\"%s\" firstHeaderRow=\"%d\" firstDataRow=\"%d\" firstDataCol=\"1\"", RangeString(lay.Location), firstHeader, lay.HeaderRows)
	if lay.PageRows > 0 {
		loc += fmt.Sprintf(" rowPageCount=\"%d\" colPageCount=\"1\"", lay.PageRows)
	}
	loc += "/>"
	parts := map[string]string{"location": loc, "pivotFields": pf.String(), "rowFields": rowFields, "rowItems": itemsXML("rowItems", lay.RowItems),
		"colFields": colFields, "colItems": itemsXML("colItems", lay.ColItems), "pageFields": pages, "dataFields": df.String()}
	order := []string{"location", "pivotFields", "rowFields", "rowItems", "colFields", "colItems", "pageFields", "dataFields", "formats", "conditionalFormats", "chartFormats", "pivotTableStyleInfo", "filters", "rowHierarchiesUsage", "colHierarchiesUsage", "extLst"}
	rank := map[string]int{}
	for i, n := range order {
		rank[n] = i + 1
	}
	boolAttr := func(b bool) string {
		if b {
			return "1"
		}
		return "0"
	}
	if p.def == nil {
		start := "<pivotTableDefinition xmlns=\"" + nsMain + "\" name=\"" + escAttr(p.Name) + "\" cacheId=\"" + strconv.Itoa(wbCacheID) + "\" applyNumberFormats=\"0\" applyBorderFormats=\"0\" applyFontFormats=\"0\" applyPatternFormats=\"0\" applyAlignmentFormats=\"0\" applyWidthHeightFormats=\"1\" dataCaption=\"Values\" updatedVersion=\"6\" minRefreshableVersion=\"3\" useAutoFormatting=\"1\" itemPrintTitles=\"1\" createdVersion=\"6\" indent=\"0\" outline=\"1\" outlineData=\"1\" multipleFieldFilters=\"0\" rowGrandTotals=\"" + boolAttr(p.RowGrand) + "\" colGrandTotals=\"" + boolAttr(p.ColGrand) + "\">"
		var b strings.Builder
		b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>\n" + start)
		for _, n := range order {
			if s, ok := parts[n]; ok && s != "" {
				b.WriteString(s)
			}
			if n == "pivotTableStyleInfo" {
				b.WriteString("<pivotTableStyleInfo name=\"PivotStyleLight16\" showRowHeaders=\"1\" showColHeaders=\"1\" showRowStripes=\"0\" showColStripes=\"0\" showLastColumn=\"1\"/>")
			}
		}
		b.WriteString("</pivotTableDefinition>")
		_ = cacheRID
		return []byte(b.String()), nil
	}
	doc, err := splitDoc(p.def)
	if err != nil {
		return nil, err
	}
	doc.rootStart = setRootAttr(doc.rootStart, nameAttrRe, "name", p.Name)
	doc.rootStart = setRootAttr(doc.rootStart, rowGrandRe, "rowGrandTotals", boolAttr(p.RowGrand))
	doc.rootStart = setRootAttr(doc.rootStart, colGrandRe, "colGrandTotals", boolAttr(p.ColGrand))
	for _, n := range order {
		s, ok := parts[n]
		if !ok {
			continue
		}
		if s == "" {
			doc.set(n, nil, rank)
		} else {
			doc.set(n, []byte(s), rank)
		}
	}
	return doc.bytes(), nil
}

var (
	nameAttrRe = regexp.MustCompile(`\sname="[^"]*"`)
	rowGrandRe = regexp.MustCompile(`\srowGrandTotals="[^"]*"`)
	colGrandRe = regexp.MustCompile(`\scolGrandTotals="[^"]*"`)
)

// ---- editing (used by the session) ----

// NumFmtID returns the number format id for a code, adding it to the styles if needed.
func (wb *Workbook) NumFmtID(code string) (int, error) {
	if code == "" {
		return 0, nil
	}
	xf, err := wb.Styles.Apply(0, StylePatch{NumFmt: &code})
	if err != nil {
		return 0, err
	}
	if int(xf) < len(wb.Styles.Xfs) {
		return wb.Styles.Xfs[xf].NumFmtID, nil
	}
	return 0, nil
}

// SetPivotData replaces the number format id of a data field (after NumFmtID).
func (d *PivotData) SetFmtID(id int) { d.fmtID = id }

// FmtID is the number format id of the field.
func (d PivotData) FmtID() int { return d.fmtID }

// NewCacheFields builds the fields of a cache from header names.
func NewCacheFields(names []string) []CacheField {
	out := make([]CacheField, len(names))
	for i, n := range names {
		out[i] = CacheField{Name: n}
	}
	return out
}

// PivotUpdate is what a refresh or an edit hands to PutPivot.
type PivotUpdate struct {
	Pivot  *Pivot
	Cache  *Cache
	Values [][]CacheVal
	Layout PivotLayout
}

// PutPivot stores a pivot and its cache after an edit or a refresh (the model objects are copied, never
// mutated in place). A new pivot needs a host sheet that exists.
func (wb *Workbook) PutPivot(u PivotUpdate) error {
	p, c := *u.Pivot, *u.Cache
	host := wb.SheetByName(p.Sheet)
	if host == nil {
		return fmt.Errorf("invalid-document: there is no sheet named %q", p.Sheet)
	}
	if len(wb.pivots) >= MaxPivotsPerBook && p.isNew {
		return fmt.Errorf("too-large: a workbook has at most %d pivot tables", MaxPivotsPerBook)
	}
	wasNew := p.isNew
	if p.isNew {
		used := wb.usedPartNames()
		p.Part = freeName(used, "xl/pivotTables/pivotTable%d.xml")
		if c.isNew {
			used[strings.ToLower(p.Part)] = true
			c.DefPart = freeName(used, "xl/pivotCache/pivotCacheDefinition%d.xml")
			used[strings.ToLower(c.DefPart)] = true
			c.RecPart = freeName(used, "xl/pivotCache/pivotCacheRecords%d.xml")
			id := 1
			for _, x := range wb.caches {
				id = max(id, x.ID+1)
			}
			c.ID = id
		}
		p.CacheID = c.ID
		p.isNew, c.isNew = false, false
	}
	_ = wasNew
	// the cache first: the definition of the table names it
	recRID := "rId1"
	def, err := c.cacheDefBytes(recRID, u.Values)
	if err != nil {
		return err
	}
	c.def, c.Records, c.RecordCount = def, u.Values, len(u.Values)
	def2, err := p.definitionBytes("", u.Layout, c.ID)
	if err != nil {
		return err
	}
	p.def, p.dirty, p.Location = def2, true, u.Layout.Location
	p.Reason = ""
	pcopy, ccopy := &p, &c
	replaced := false
	for i, x := range wb.pivots {
		if x.Part == p.Part {
			wb.pivots[i] = pcopy
			replaced = true
		}
	}
	if !replaced {
		wb.pivots = append(wb.pivots, pcopy)
	}
	found := false
	for i, x := range wb.caches {
		if x.ID == c.ID {
			wb.caches[i] = ccopy
			found = true
		}
	}
	if !found {
		wb.caches = append(wb.caches, ccopy)
	}
	wb.wbDirty, wb.pivotsChanged = true, true
	host.Dirty = true
	return nil
}

// NewPivot returns an empty model for a new pivot on the sheet, with its new cache.
func NewPivot(sheet, name string) (*Pivot, *Cache) {
	return &Pivot{Sheet: sheet, Name: name, isNew: true, fresh: true, RowGrand: true, ColGrand: true, Layout: "compact"}, &Cache{isNew: true, fresh: true}
}

// DeletePivot removes a pivot (its parts are removed on save; the cache goes with the last pivot that
// reads it).
func (wb *Workbook) DeletePivot(id string) error {
	for i, p := range wb.pivots {
		if p.Part != id {
			continue
		}
		wb.pivots = slices.Delete(slices.Clone(wb.pivots), i, i+1)
		if !p.fresh {
			wb.pivotRemoved = append(slices.Clone(wb.pivotRemoved), p)
		}
		used := false
		for _, x := range wb.pivots {
			used = used || x.CacheID == p.CacheID
		}
		if !used {
			for j, c := range wb.caches {
				if c.ID == p.CacheID {
					wb.caches = slices.Delete(slices.Clone(wb.caches), j, j+1)
					if !c.fresh {
						wb.cacheRemoved = append(slices.Clone(wb.cacheRemoved), c)
					}
					break
				}
			}
		}
		wb.wbDirty, wb.pivotsChanged = true, true
		if h := wb.SheetByName(p.Sheet); h != nil {
			h.Dirty = true
		}
		return nil
	}
	return fmt.Errorf("invalid-document: there is no pivot table %q", id)
}

// writePivots writes the pivot parts, their relationships and the cache list of the workbook.
func (wb *Workbook) writePivots(pkg *opc.Package, wrels *[]opc.Relationship, relsChanged *bool) error {
	wb.pcRIDs = map[int]string{}
	if !wb.pivotsChanged {
		return nil
	}
	// removed pivots and caches
	for _, p := range wb.pivotRemoved {
		for _, s := range wb.Sheets {
			rels, err := pkg.Rels(s.Part)
			if err != nil {
				continue
			}
			kept := slices.DeleteFunc(slices.Clone(rels), func(r opc.Relationship) bool {
				t, ok := opc.ResolveTarget(s.Part, r)
				return ok && strings.EqualFold(t, p.Part)
			})
			if len(kept) != len(rels) {
				if err := pkg.SetRels(s.Part, kept); err != nil {
					return err
				}
			}
		}
		pkg.DeletePart(p.Part)
	}
	for _, c := range wb.cacheRemoved {
		pkg.DeletePart(c.DefPart)
		if c.RecPart != "" {
			pkg.DeletePart(c.RecPart)
		}
		*wrels = slices.DeleteFunc(*wrels, func(r opc.Relationship) bool {
			t, ok := opc.ResolveTarget(wb.wbPart, r)
			return ok && strings.EqualFold(t, c.DefPart)
		})
		*relsChanged = true
	}
	for _, c := range wb.caches {
		rid := ""
		for _, r := range *wrels {
			if t, ok := opc.ResolveTarget(wb.wbPart, r); ok && strings.EqualFold(t, c.DefPart) {
				rid = r.ID
			}
		}
		dirty := c.fresh
		for _, p := range wb.pivots {
			dirty = dirty || (p.CacheID == c.ID && p.dirty)
		}
		if rid == "" {
			rid = freeRID(*wrels)
			*wrels = append(*wrels, opc.Relationship{ID: rid, Type: relPivotCDef, Target: relTarget(wb.wbPart, c.DefPart)})
			*relsChanged = true
		}
		wb.pcRIDs[c.ID] = rid
		if !dirty {
			continue
		}
		if c.def == nil {
			continue
		}
		ct := ""
		if !pkg.Has(c.DefPart) {
			ct = ctPivotCache
		}
		if err := pkg.SetPart(c.DefPart, ct, c.def); err != nil {
			return err
		}
		if c.RecPart != "" {
			ct := ""
			if !pkg.Has(c.RecPart) {
				ct = ctPivotRecs
			}
			if err := pkg.SetPart(c.RecPart, ct, c.recordsBytes(c.Records)); err != nil {
				return err
			}
			rels, err := pkg.Rels(c.DefPart)
			if err != nil {
				return err
			}
			// the definition names its records by r:id
			rrid := ""
			if m := rootRIDRe.FindSubmatch(c.def); m != nil {
				rrid = string(m[1])
			}
			have := false
			for _, r := range rels {
				if r.ID == rrid {
					have = true
				}
			}
			if !have && rrid != "" {
				rels = append(rels, opc.Relationship{ID: rrid, Type: relPivotRecs, Target: relTarget(c.DefPart, c.RecPart)})
				if err := pkg.SetRels(c.DefPart, rels); err != nil {
					return err
				}
			}
		}
	}
	for _, p := range wb.pivots {
		if !p.dirty {
			continue
		}
		ct := ""
		if !pkg.Has(p.Part) {
			ct = ctPivotTable
		}
		if err := pkg.SetPart(p.Part, ct, p.def); err != nil {
			return err
		}
		host := wb.SheetByName(p.Sheet)
		if host == nil {
			continue
		}
		srels, err := pkg.Rels(host.Part)
		if err != nil {
			return err
		}
		has := false
		for _, r := range srels {
			if t, ok := opc.ResolveTarget(host.Part, r); ok && strings.EqualFold(t, p.Part) {
				has = true
			}
		}
		if !has {
			srels = append(srels, opc.Relationship{ID: freeRID(srels), Type: relPivotTbl, Target: relTarget(host.Part, p.Part)})
			if err := pkg.SetRels(host.Part, srels); err != nil {
				return err
			}
		}
		var cdef string
		for _, c := range wb.caches {
			if c.ID == p.CacheID {
				cdef = c.DefPart
			}
		}
		prels, err := pkg.Rels(p.Part)
		if err != nil {
			return err
		}
		hasC := false
		for _, r := range prels {
			if t, ok := opc.ResolveTarget(p.Part, r); ok && strings.EqualFold(t, cdef) {
				hasC = true
			}
		}
		if !hasC && cdef != "" {
			prels = append(prels, opc.Relationship{ID: freeRID(prels), Type: relPivotCDef, Target: relTarget(p.Part, cdef)})
			if err := pkg.SetRels(p.Part, prels); err != nil {
				return err
			}
		}
	}
	return nil
}

var rootRIDRe = regexp.MustCompile(`<pivotCacheDefinition[^>]*?\sr:id="([^"]+)"`)

// pivotCachesXML is the <pivotCaches> element for the workbook.xml, or nil if there is none.
func (wb *Workbook) pivotCachesXML() []byte {
	if len(wb.caches) == 0 {
		return nil
	}
	ids := make([]int, 0, len(wb.caches))
	for _, c := range wb.caches {
		ids = append(ids, c.ID)
	}
	slices.Sort(ids)
	var b bytes.Buffer
	b.WriteString("<pivotCaches xmlns:r=\"" + nsRel + "\">")
	for _, id := range ids {
		b.WriteString("<pivotCache cacheId=\"" + strconv.Itoa(id) + "\" r:id=\"" + wb.pcRIDs[id] + "\"/>")
	}
	b.WriteString("</pivotCaches>")
	return b.Bytes()
}

// pivotPartModeled tells whether a pivot part of the package is one the model read.
func (wb *Workbook) pivotPartModeled(name string) bool {
	for _, p := range wb.pivots {
		if strings.EqualFold(p.Part, name) {
			return true
		}
	}
	for _, c := range wb.caches {
		if strings.EqualFold(c.DefPart, name) || strings.EqualFold(c.RecPart, name) {
			return true
		}
	}
	return false
}

// RenamePivotHost makes the pivots that sit on the sheet old follow it to its new name. The pivot objects
// are replaced, never changed in place, so a snapshot taken before keeps the old name (undo).
func (wb *Workbook) RenamePivotHost(old, name string) {
	changed := false
	list := slices.Clone(wb.pivots)
	for i, p := range list {
		if formula.SameSheet(p.Sheet, old) {
			c := *p
			c.Sheet = name
			list[i] = &c
			changed = true
		}
	}
	if changed {
		wb.pivots = list
		wb.pivotsChanged = true
	}
}
