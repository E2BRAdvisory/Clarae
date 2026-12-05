package xlsx

import (
	"bytes"
	"fmt"
	"maps"
	"math"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"clarae/apps/desktop/internal/office/opc"
	"clarae/apps/desktop/internal/office/sheet/calc"
	"clarae/apps/desktop/internal/office/sheet/formula"
)

var sheetRank = map[string]int{"sheetPr": 1, "dimension": 2, "sheetViews": 3, "sheetFormatPr": 4, "cols": 5, "sheetData": 6, "sheetCalcPr": 7,
	"sheetProtection": 8, "protectedRanges": 9, "scenarios": 10, "autoFilter": 11, "sortState": 12, "dataConsolidate": 13, "customSheetViews": 14,
	"mergeCells": 15, "phoneticPr": 16, "conditionalFormatting": 17, "dataValidations": 18, "hyperlinks": 19, "printOptions": 20, "pageMargins": 21,
	"pageSetup": 22, "headerFooter": 23, "rowBreaks": 24, "colBreaks": 25, "customProperties": 26, "cellWatches": 27, "ignoredErrors": 28,
	"smartTags": 29, "drawing": 30, "legacyDrawing": 31, "legacyDrawingHF": 32, "drawingHF": 33, "picture": 34, "oleObjects": 35, "controls": 36,
	"webPublishItems": 37, "tableParts": 38, "extLst": 39}

var wbRank = map[string]int{"fileVersion": 1, "fileSharing": 2, "workbookPr": 3, "workbookProtection": 4, "bookViews": 5, "sheets": 6, "functionGroups": 7,
	"externalReferences": 8, "definedNames": 9, "calcPr": 10, "oleSize": 11, "customWorkbookViews": 12, "pivotCaches": 13, "extLst": 99}

// Clone returns a copy of the sheet that shares nothing mutable with it: the snapshot of an undo step.
func (s *Sheet) Clone() *Sheet {
	c := *s
	c.Cells = maps.Clone(s.Cells)
	c.Rows = maps.Clone(s.Rows)
	c.Cols = maps.Clone(s.Cols)
	c.Merges = slices.Clone(s.Merges)
	c.tableParts = slices.Clone(s.tableParts)
	c.notes = slices.Clone(s.notes)
	c.dr = s.dr.clone()
	if s.doc != nil {
		d := *s.doc
		d.children = make([]*rawChild, len(s.doc.children))
		for i, ch := range s.doc.children {
			cc := *ch
			d.children[i] = &cc
		}
		c.doc = &d
	}
	return &c
}

// Restore makes s hold what the snapshot holds, keeping the identity of s.
func (s *Sheet) Restore(snap *Sheet) { *s = *snap }

// TableOverrides returns the table parts rewritten by structural operations (name to bytes).
func (wb *Workbook) TableOverrides() map[string][]byte { return maps.Clone(wb.tables) }

// SetTableOverrides restores a snapshot of TableOverrides.
func (wb *Workbook) SetTableOverrides(m map[string][]byte) { wb.tables = maps.Clone(m) }

// numStr writes a number the way a file stores it.
func numStr(f float64) string {
	if f == math.Trunc(f) && math.Abs(f) < 1e15 {
		return strconv.FormatInt(int64(f), 10)
	}
	a := math.Abs(f)
	if a >= 1e-4 && a < 1e15 {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return strconv.FormatFloat(f, 'E', -1, 64)
}

// escapeXText escapes text for an element: markup characters, and the characters XML cannot hold
// as _xHHHH_ (and a literal "_x" that would be read as one).
func escapeXText(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r < 0x20 && r != '\t' && r != '\n' && r != '\r', r == 0xFFFE, r == 0xFFFF:
			fmt.Fprintf(&b, "_x%04X_", r)
		case r == '_' && i+6 < len(s) && s[i+1] == 'x' && isHex4(s[i+2:i+6]) && s[i+6] == '_':
			b.WriteString("_x005F_")
		default:
			b.WriteString(s[i : i+size])
		}
		i += size
	}
	return b.String()
}

func isHex4(s string) bool {
	_, err := strconv.ParseUint(s, 16, 32)
	return err == nil && len(s) == 4
}

func needsPreserve(s string) bool {
	return s != strings.TrimSpace(s) || strings.Contains(s, "\n") || strings.Contains(s, "  ")
}

func (wb *Workbook) sstFor(text string, hint int32) int32 {
	total := len(wb.sst) + len(wb.sstNew)
	if hint > 0 && int(hint-1) < total {
		i := int(hint - 1)
		var cur string
		if i < len(wb.sst) {
			cur = wb.sst[i]
		} else {
			cur = wb.sstNew[i-len(wb.sst)]
		}
		if cur == text {
			return hint - 1
		}
	}
	if wb.sstIndex == nil {
		wb.sstIndex = make(map[string]int32, total)
		for i, s := range wb.sst {
			if _, ok := wb.sstIndex[s]; !ok {
				wb.sstIndex[s] = int32(i)
			}
		}
		for i, s := range wb.sstNew {
			if _, ok := wb.sstIndex[s]; !ok {
				wb.sstIndex[s] = int32(len(wb.sst) + i) //nolint:gosec // bounded by the grid or XLSX limits
			}
		}
	}
	if i, ok := wb.sstIndex[text]; ok {
		return i
	}
	wb.sstNew = append(wb.sstNew, text)
	i := int32(len(wb.sst) + len(wb.sstNew) - 1) //nolint:gosec // bounded by the grid or XLSX limits
	wb.sstIndex[text] = i
	return i
}

func errString(c calc.ErrCode) string {
	if c == calc.ErrCycle || c == 0 {
		return "#VALUE!"
	}
	return c.String()
}

func (wb *Workbook) writeCell(b *bytes.Buffer, row, col int, c Cell, strCount *int) {
	b.WriteString("<c r=\"")
	b.WriteString(formula.CellName(row, col))
	b.WriteByte('"')
	if c.S != 0 {
		b.WriteString(" s=\"" + strconv.Itoa(int(c.S)) + "\"")
	}
	typ := ""
	val := ""
	hasVal := true
	isShared := false
	switch c.V.K {
	case calc.Num:
		val = numStr(c.V.N)
	case calc.Str:
		if c.F != nil {
			typ, val = "str", escapeXText(c.V.S)
		} else {
			typ = "s"
			val = strconv.Itoa(int(wb.sstFor(c.V.S, c.SI)))
			isShared = true
		}
	case calc.Bool:
		typ, val = "b", strconv.Itoa(int(c.V.N))
	case calc.Err:
		typ, val = "e", errString(c.V.ErrCode())
	default:
		hasVal = false
	}
	if typ != "" {
		b.WriteString(" t=\"" + typ + "\"")
	}
	if c.x != nil {
		for _, a := range c.x.attrs {
			b.WriteString(rawAttrString(a))
		}
	}
	if c.F == nil && !hasVal {
		b.WriteString("/>")
		return
	}
	b.WriteByte('>')
	if c.F != nil {
		b.WriteString("<f")
		if c.F.Array != nil {
			b.WriteString(" t=\"array\" ref=\"" + RangeString(*c.F.Array) + "\"")
		}
		b.WriteByte('>')
		text := c.F.Text
		if c.F.Node != nil {
			text = formula.Print(c.F.Node, formula.PrintOptions{File: true})
		}
		b.WriteString(escapeXText(text))
		b.WriteString("</f>")
	}
	if hasVal {
		b.WriteString("<v>" + val + "</v>")
	}
	b.WriteString("</c>")
	if isShared {
		*strCount++
	}
}

func (wb *Workbook) sheetDataBytes(s *Sheet, strCount *int) []byte {
	type kv struct {
		k uint64
		c Cell
	}
	byRow := map[int][]kv{}
	for k, c := range s.Cells {
		r, _ := Unkey(k)
		byRow[r] = append(byRow[r], kv{k, c})
	}
	rows := make([]int, 0, len(byRow)+len(s.Rows))
	for r := range byRow {
		rows = append(rows, r)
	}
	for r := range s.Rows {
		if r < 0 || r > formula.MaxRow {
			continue // never written past the last row of the grid
		}
		if _, ok := byRow[r]; !ok {
			rows = append(rows, r)
		}
	}
	sort.Ints(rows)
	var b bytes.Buffer
	b.WriteString("<sheetData>")
	for _, r := range rows {
		b.WriteString("<row r=\"" + strconv.Itoa(r+1) + "\"")
		if ri, ok := s.Rows[r]; ok {
			if ri.HasStyle {
				b.WriteString(" s=\"" + strconv.Itoa(int(ri.Style)) + "\" customFormat=\"1\"")
			}
			if ri.Height != 0 {
				b.WriteString(" ht=\"" + numStr(ri.Height) + "\"")
			}
			if ri.Custom {
				b.WriteString(" customHeight=\"1\"")
			}
			if ri.Hidden {
				b.WriteString(" hidden=\"1\"")
			}
			for _, a := range ri.Extra {
				b.WriteString(rawAttrString(a))
			}
		}
		cells := byRow[r]
		if len(cells) == 0 {
			b.WriteString("/>")
			continue
		}
		b.WriteByte('>')
		sort.Slice(cells, func(i, j int) bool { return cells[i].k < cells[j].k })
		for _, e := range cells {
			_, col := Unkey(e.k)
			wb.writeCell(&b, r, col, e.c, strCount)
		}
		b.WriteString("</row>")
	}
	b.WriteString("</sheetData>")
	return b.Bytes()
}

func colsBytes(s *Sheet) []byte {
	if len(s.Cols) == 0 {
		return nil
	}
	idx := make([]int, 0, len(s.Cols))
	for i := range s.Cols {
		if i >= 0 && i <= formula.MaxCol { // never written past XFD
			idx = append(idx, i)
		}
	}
	if len(idx) == 0 {
		return nil
	}
	sort.Ints(idx)
	var b bytes.Buffer
	b.WriteString("<cols>")
	for i := 0; i < len(idx); {
		j := i
		for j+1 < len(idx) && idx[j+1] == idx[j]+1 && colEqual(s.Cols[idx[j+1]], s.Cols[idx[i]]) {
			j++
		}
		c := s.Cols[idx[i]]
		b.WriteString("<col min=\"" + strconv.Itoa(idx[i]+1) + "\" max=\"" + strconv.Itoa(idx[j]+1) + "\"")
		w := c.Width
		if w == 0 {
			w = 8.43
			if s.DefaultColWidth > 0 {
				w = s.DefaultColWidth
			}
		}
		b.WriteString(" width=\"" + numStr(w) + "\"")
		if c.HasStyle {
			b.WriteString(" style=\"" + strconv.Itoa(int(c.Style)) + "\"")
		}
		if c.Hidden {
			b.WriteString(" hidden=\"1\"")
		}
		if c.Custom {
			b.WriteString(" customWidth=\"1\"")
		}
		for _, a := range c.Extra {
			b.WriteString(rawAttrString(a))
		}
		b.WriteString("/>")
		i = j + 1
	}
	b.WriteString("</cols>")
	return b.Bytes()
}

func colEqual(a, b ColInfo) bool {
	if a.Width != b.Width || a.Hidden != b.Hidden || a.Custom != b.Custom || a.Style != b.Style || a.HasStyle != b.HasStyle || len(a.Extra) != len(b.Extra) {
		return false
	}
	for i := range a.Extra {
		if a.Extra[i] != b.Extra[i] {
			return false
		}
	}
	return true
}

func mergeBytes(s *Sheet) []byte {
	merges := make([]Rect, 0, len(s.Merges))
	for _, m := range s.Merges {
		if m.R1 >= 0 && m.C1 >= 0 && m.R2 <= formula.MaxRow && m.C2 <= formula.MaxCol {
			merges = append(merges, m) // a merge past the grid is never written
		}
	}
	if len(merges) == 0 {
		return nil
	}
	var b bytes.Buffer
	b.WriteString("<mergeCells count=\"" + strconv.Itoa(len(merges)) + "\">")
	for _, m := range merges {
		b.WriteString("<mergeCell ref=\"" + RangeString(m) + "\"/>")
	}
	b.WriteString("</mergeCells>")
	return b.Bytes()
}

func rebuildViews(existing []byte, rows, cols int) []byte {
	pane := ""
	var sels []string
	if rows > 0 || cols > 0 {
		active := "bottomRight"
		switch {
		case rows > 0 && cols == 0:
			active = "bottomLeft"
		case cols > 0 && rows == 0:
			active = "topRight"
		}
		pane = "<pane"
		if cols > 0 {
			pane += " xSplit=\"" + strconv.Itoa(cols) + "\""
		}
		if rows > 0 {
			pane += " ySplit=\"" + strconv.Itoa(rows) + "\""
		}
		pane += " topLeftCell=\"" + formula.CellName(rows, cols) + "\" activePane=\"" + active + "\" state=\"frozen\"/>"
		cell := formula.CellName(rows, cols)
		if rows > 0 && cols > 0 {
			sels = append(sels, "<selection pane=\"topRight\"/>", "<selection pane=\"bottomLeft\"/>")
		}
		sels = append(sels, "<selection pane=\""+active+"\" activeCell=\""+cell+"\" sqref=\""+cell+"\"/>")
	}
	build := func(view *rawDoc) {
		var kids []*rawChild
		if pane != "" {
			kids = append(kids, &rawChild{name: "pane", raw: []byte(pane)})
			for _, s := range sels {
				kids = append(kids, &rawChild{name: "selection", raw: []byte(s)})
			}
		}
		for _, c := range view.children {
			if c.name != "pane" && c.name != "selection" {
				kids = append(kids, c)
			}
		}
		view.children = kids
	}
	if existing == nil {
		view := &rawDoc{rootStart: []byte("<sheetView workbookViewId=\"0\">"), rootName: "sheetView", tail: []byte("</sheetView>")}
		build(view)
		return append(append([]byte("<sheetViews>"), view.bytes()...), []byte("</sheetViews>")...)
	}
	views, err := splitDoc(existing)
	if err != nil {
		return existing
	}
	if len(views.children) == 0 {
		view := &rawDoc{rootStart: []byte("<sheetView workbookViewId=\"0\">"), rootName: "sheetView", tail: []byte("</sheetView>")}
		build(view)
		views.children = []*rawChild{{name: "sheetView", raw: view.bytes()}}
		views.tail = []byte("</sheetViews>")
		return views.bytes()
	}
	view, err := splitDoc(views.children[0].raw)
	if err != nil {
		return existing
	}
	build(view)
	views.children[0].raw = view.bytes()
	return views.bytes()
}

func (wb *Workbook) sheetBytes(s *Sheet, strCount *int) []byte {
	doc := s.doc
	ur, uc := s.UsedRange()
	dim := "A1"
	if ur >= 0 {
		dim = RangeString(Rect{0, 0, ur, uc})
	}
	doc.set("dimension", []byte("<dimension ref=\""+dim+"\"/>"), sheetRank)
	doc.set("cols", colsBytes(s), sheetRank)
	doc.set("sheetData", wb.sheetDataBytes(s, strCount), sheetRank)
	doc.set("mergeCells", mergeBytes(s), sheetRank)
	if s.State != "" {
		// A hidden sheet is never selected: two selected sheets would be edited together.
		if c := doc.child("sheetViews"); c != nil {
			c.raw = tabSelectedRe.ReplaceAll(c.raw, nil)
		}
	}
	if s.FreezeDirty {
		var existing []byte
		if c := doc.child("sheetViews"); c != nil {
			existing = c.raw
		}
		doc.set("sheetViews", rebuildViews(existing, s.FreezeRows, s.FreezeCols), sheetRank)
	}
	return doc.bytes()
}

const newSheetXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><dimension ref="A1"/><sheetViews><sheetView workbookViewId="0"/></sheetViews><sheetFormatPr defaultRowHeight="15"/><sheetData/><pageMargins left="0.7" right="0.7" top="0.75" bottom="0.75" header="0.3" footer="0.3"/></worksheet>`

// AddSheet adds an empty sheet at the index (appending if out of range). The name must be valid and unused.
func (wb *Workbook) AddSheet(name string, index int) (*Sheet, error) {
	if err := ValidSheetName(name); err != nil {
		return nil, err
	}
	if wb.SheetByName(name) != nil {
		return nil, fmt.Errorf("invalid-document: a sheet named %q exists", name)
	}
	doc, err := splitDoc([]byte(newSheetXML))
	if err != nil {
		return nil, err
	}
	if wb.Strict {
		return nil, fmt.Errorf("unsupported: adding a sheet to a Strict Open XML workbook")
	}
	fid := 0
	for _, s := range wb.Sheets {
		fid = max(fid, s.FileSheetID)
	}
	used := map[string]bool{}
	for _, n := range wb.pkg.Names() {
		used[strings.ToLower(n)] = true
	}
	for _, s := range wb.Sheets {
		used[strings.ToLower(s.Part)] = true
	}
	part := ""
	for i := len(wb.Sheets) + 1; ; i++ {
		part = "xl/worksheets/sheet" + strconv.Itoa(i) + ".xml"
		if !used[part] {
			break
		}
	}
	s := &Sheet{ID: wb.nextID, Name: name, Part: part, FileSheetID: fid + 1, Cells: map[uint64]Cell{}, Rows: map[int]RowInfo{}, Cols: map[int]ColInfo{}, doc: doc, Dirty: true}
	wb.nextID++
	if index < 0 || index > len(wb.Sheets) {
		index = len(wb.Sheets)
	}
	wb.Sheets = slices.Insert(wb.Sheets, index, s)
	wb.wbDirty = true
	return s, nil
}

// ValidSheetName applies the rules of Excel: 1 to 31 characters, none of []:*?/\, no apostrophe at
// either end.
func ValidSheetName(name string) error {
	n := len([]rune(name))
	if n == 0 || n > 31 {
		return fmt.Errorf("invalid-document: a sheet name has 1 to 31 characters")
	}
	if strings.ContainsAny(name, "[]:*?/\\") {
		return fmt.Errorf("invalid-document: a sheet name cannot contain any of [ ] : * ? / \\")
	}
	if strings.HasPrefix(name, "'") || strings.HasSuffix(name, "'") {
		return fmt.Errorf("invalid-document: a sheet name cannot start or end with an apostrophe")
	}
	return nil
}

var sstRootCount = regexp.MustCompile(`\s(count|uniqueCount)="\d+"`)

func (wb *Workbook) sstBytes(pkg *opc.Package, total int) ([]byte, error) {
	var si bytes.Buffer
	for _, s := range wb.sstNew {
		if needsPreserve(s) {
			si.WriteString("<si><t xml:space=\"preserve\">" + escapeXText(s) + "</t></si>")
		} else {
			si.WriteString("<si><t>" + escapeXText(s) + "</t></si>")
		}
	}
	unique := len(wb.sst) + len(wb.sstNew)
	counts := fmt.Sprintf(" count=\"%d\" uniqueCount=\"%d\"", total, unique)
	if wb.sstPart == "" {
		return []byte("<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>\n<sst xmlns=\"" + nsMain + "\"" + counts + ">" + si.String() + "</sst>"), nil
	}
	raw, err := pkg.ReadPart(wb.sstPart)
	if err != nil {
		return nil, err
	}
	doc, err := splitDoc(raw)
	if err != nil {
		return nil, err
	}
	start := sstRootCount.ReplaceAll(doc.rootStart, nil)
	if i := bytes.IndexByte(start, '>'); i > 0 {
		if start[i-1] == '/' {
			return nil, invalidDoc("shared strings part is empty-element")
		}
		start = append(append(append([]byte(nil), start[:i]...), counts...), start[i:]...)
	}
	doc.rootStart = start
	doc.children = append(doc.children, &rawChild{name: "si", raw: si.Bytes()})
	return doc.bytes(), nil
}

func relTarget(from, part string) string {
	return pathRel(path.Dir(from), part)
}

func pathRel(base, target string) string {
	bp := strings.Split(strings.Trim(base, "/"), "/")
	tp := strings.Split(target, "/")
	if base == "." || base == "" {
		bp = nil
	}
	i := 0
	for i < len(bp) && i < len(tp)-1 && bp[i] == tp[i] {
		i++
	}
	return strings.Repeat("../", len(bp)-i) + strings.Join(tp[i:], "/")
}

// Bytes serializes the workbook: untouched parts byte for byte, regenerated ones for sheets, styles,
// shared strings and workbook.xml that changed. It can be called repeatedly (the package is reopened
// from the original bytes each time, so the result never depends on an earlier call).
func (wb *Workbook) Bytes() ([]byte, error) {
	if wb.ReadOnly {
		return nil, fmt.Errorf("read-only: %s", wb.ReadOnlyReason)
	}
	pkg, err := opc.Open(wb.orig, wb.lim)
	if err != nil {
		return nil, err
	}
	anyDirty := wb.wbDirty
	strCount := 0
	for _, s := range wb.Sheets {
		if s.Dirty {
			anyDirty = true
		}
	}
	for _, s := range wb.Sheets {
		if !s.Dirty {
			continue
		}
		saved := s.doc
		if s.dr != nil && s.dr.dirty {
			rid, change, err := wb.writeDrawing(pkg, s)
			if err != nil {
				return nil, err
			}
			if change {
				s.doc = withDrawingElement(s.doc, rid)
			}
		}
		if s.notesDirty {
			rid, err := wb.writeNotes(pkg, s)
			if err != nil {
				return nil, err
			}
			s.doc = withLegacyDrawing(s.doc, rid)
		}
		data := wb.sheetBytes(s, &strCount)
		s.doc = saved
		if err := pkg.SetPart(s.Part, ctWorksheet, data); err != nil {
			return nil, err
		}
	}
	if wb.Styles.dirty {
		if err := pkg.SetPart(wb.Styles.part, ctStyles, wb.Styles.bytes()); err != nil {
			return nil, err
		}
	}
	for name, data := range wb.tables {
		if err := pkg.SetPart(name, "", data); err != nil {
			return nil, err
		}
	}
	wrels, err := pkg.Rels(wb.wbPart)
	if err != nil {
		return nil, err
	}
	relsChanged := false
	if len(wb.sstNew) > 0 {
		// Count the references in all the sheets (those not regenerated too).
		total := 0
		for _, s := range wb.Sheets {
			for _, c := range s.Cells {
				if c.F == nil && c.V.K == calc.Str {
					total++
				}
			}
		}
		data, err := wb.sstBytes(pkg, total)
		if err != nil {
			return nil, err
		}
		part := wb.sstPart
		if part == "" {
			part = path.Join(path.Dir(wb.wbPart), "sharedStrings.xml")
			wrels = append(wrels, opc.Relationship{ID: freeRID(wrels), Type: relSST, Target: relTarget(wb.wbPart, part)})
			relsChanged = true
		}
		if err := pkg.SetPart(part, ctSST, data); err != nil {
			return nil, err
		}
	}
	if anyDirty {
		// New sheets and their relationships.
		have := map[string]bool{}
		for _, s := range wb.Sheets {
			have[strings.ToLower(s.Part)] = true
		}
		ridOf := map[*Sheet]string{}
		for _, s := range wb.Sheets {
			found := false
			for _, r := range wrels {
				if t, ok := opc.ResolveTarget(wb.wbPart, r); ok && strings.EqualFold(t, s.Part) && strings.HasSuffix(r.Type, "/worksheet") {
					ridOf[s] = r.ID
					found = true
				}
			}
			if !found {
				id := freeRID(wrels)
				wrels = append(wrels, opc.Relationship{ID: id, Type: relWorksheet, Target: relTarget(wb.wbPart, s.Part)})
				ridOf[s] = id
				relsChanged = true
			}
		}
		// Sheets that were deleted, and the calculation chain, which no longer matches.
		kept := wrels[:0:0]
		for _, r := range wrels {
			t, ok := opc.ResolveTarget(wb.wbPart, r)
			drop := false
			if ok && strings.HasSuffix(r.Type, "/worksheet") && !have[strings.ToLower(t)] {
				drop = true
				pkg.DeletePart(t)
			}
			if ok && r.Type == relCalcChain {
				drop = true
				pkg.DeletePart(t)
			}
			if drop {
				relsChanged = true
				continue
			}
			kept = append(kept, r)
		}
		wrels = kept
		if err := wb.writePivots(pkg, &wrels, &relsChanged); err != nil {
			return nil, err
		}
		if err := wb.writeWorkbookXML(pkg, ridOf); err != nil {
			return nil, err
		}
	}
	if relsChanged {
		if err := pkg.SetRels(wb.wbPart, wrels); err != nil {
			return nil, err
		}
	}
	if err := pkg.Check(); err != nil {
		return nil, err
	}
	return pkg.Bytes()
}

func freeRID(rels []opc.Relationship) string {
	used := map[string]bool{}
	for _, r := range rels {
		used[r.ID] = true
	}
	for i := 1; ; i++ {
		id := "rId" + strconv.Itoa(i)
		if !used[id] {
			return id
		}
	}
}

var calcPrFull = regexp.MustCompile(`\sfullCalcOnLoad="[^"]*"`)

func (wb *Workbook) writeWorkbookXML(pkg *opc.Package, ridOf map[*Sheet]string) error {
	raw, err := pkg.ReadPart(wb.wbPart)
	if err != nil {
		return err
	}
	doc, err := splitDoc(raw)
	if err != nil {
		return err
	}
	var b bytes.Buffer
	b.WriteString("<sheets")
	if !bytes.Contains(doc.rootStart, []byte("xmlns:r=")) {
		b.WriteString(" xmlns:r=\"" + nsRel + "\"")
	}
	b.WriteByte('>')
	for _, s := range wb.Sheets {
		b.WriteString("<sheet name=\"" + escAttr(s.Name) + "\" sheetId=\"" + strconv.Itoa(s.FileSheetID) + "\"")
		if s.State != "" {
			b.WriteString(" state=\"" + s.State + "\"")
		}
		b.WriteString(" r:id=\"" + ridOf[s] + "\"/>")
	}
	b.WriteString("</sheets>")
	doc.set("sheets", b.Bytes(), wbRank)
	if len(wb.Names) == 0 {
		doc.set("definedNames", nil, wbRank)
	} else {
		var nb bytes.Buffer
		nb.WriteString("<definedNames>")
		for _, n := range wb.Names {
			nb.WriteString("<definedName name=\"" + escAttr(n.Name) + "\"")
			if n.LocalSheet >= 0 {
				if s := wb.SheetByID(n.LocalSheet); s != nil {
					nb.WriteString(" localSheetId=\"" + strconv.Itoa(wb.SheetIndex(s)) + "\"")
				}
			}
			if n.Hidden {
				nb.WriteString(" hidden=\"1\"")
			}
			if n.Comment != "" {
				nb.WriteString(" comment=\"" + escAttr(n.Comment) + "\"")
			}
			for _, a := range n.Extra {
				nb.WriteString(rawAttrString(a))
			}
			text := n.Text
			if n.Node != nil {
				text = formula.Print(n.Node, formula.PrintOptions{File: true})
			}
			nb.WriteString(">" + escapeXText(text) + "</definedName>")
		}
		nb.WriteString("</definedNames>")
		doc.set("definedNames", nb.Bytes(), wbRank)
	}
	if wb.pivotsChanged {
		doc.set("pivotCaches", wb.pivotCachesXML(), wbRank)
	}
	if c := doc.child("bookViews"); c != nil {
		c.raw = wb.visibleTabs(c.raw)
	}
	if c := doc.child("calcPr"); c != nil {
		if bytes.Contains(c.raw, []byte("fullCalcOnLoad")) {
			c.raw = calcPrFull.ReplaceAll(c.raw, []byte(" fullCalcOnLoad=\"1\""))
		} else if i := bytes.Index(c.raw, []byte("calcPr")); i >= 0 {
			c.raw = append(append(append([]byte(nil), c.raw[:i+6]...), []byte(" fullCalcOnLoad=\"1\"")...), c.raw[i+6:]...)
		}
	} else {
		doc.set("calcPr", []byte("<calcPr fullCalcOnLoad=\"1\"/>"), wbRank)
	}
	return pkg.SetPart(wb.wbPart, "", doc.bytes())
}
