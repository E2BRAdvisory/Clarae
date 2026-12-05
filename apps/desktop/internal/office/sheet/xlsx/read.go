package xlsx

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/opc"
	"clarae/apps/desktop/internal/office/sheet/calc"
	"clarae/apps/desktop/internal/office/sheet/formula"
	"clarae/apps/desktop/internal/office/sheet/numfmt"
)

// UnsupportedError is returned by Open for a file that is not an XLSX the editor can open at all
// (XLS, XLSB, ODS, an encrypted package). Its text starts with "unsupported:".
type UnsupportedError struct{ Reason string }

func (e *UnsupportedError) Error() string { return "unsupported: " + e.Reason }

const (
	// MaxCells is the hard cap on the cells Open will load; ReadOnlyCells the operating cap above which
	// the workbook opens read-only (ADR-0075 §6).
	MaxCells      = 8_000_000
	ReadOnlyCells = 2_000_000
	// MaxArrayCells caps one array formula's declared area and MaxArrayBudget the sum over a workbook:
	// beyond them the workbook opens read-only (the file declares the area, a few bytes can ask for
	// millions of cells).
	MaxArrayCells  = 1_000_000
	MaxArrayBudget = 4_000_000
)

const (
	relOfficeDoc = "/officeDocument"
	ctMainXlsx   = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"
	ctMainXltx   = "application/vnd.openxmlformats-officedocument.spreadsheetml.template.main+xml"
	ctMainXlsm   = "application/vnd.ms-excel.sheet.macroEnabled.main+xml"
	ctMainXltm   = "application/vnd.ms-excel.template.macroEnabled.main+xml"
	ctMainXlsb   = "application/vnd.ms-excel.sheet.binary.macroEnabled.main"
	ctWorksheet  = "application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"
	ctSST        = "application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"
	ctStyles     = "application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"
	relWorksheet = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet"
	relSST       = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings"
	relStyles    = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles"
	relCalcChain = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/calcChain"
	nsMain       = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
	nsRel        = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	nsMainStrict = "http://purl.oclc.org/ooxml/spreadsheetml/main"
	nsRelStrict  = "http://purl.oclc.org/ooxml/officeDocument/relationships"
)

// Open parses a workbook. The data must not be modified afterwards. Hostile input gives an error
// ("invalid-document:", "too-large:", "unsupported:"), never a panic.
func Open(data []byte, lim opc.Limits) (*Workbook, error) {
	if len(data) >= 8 && bytes.Equal(data[:8], []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}) {
		return nil, &UnsupportedError{Reason: "this is an XLS file or a password-protected workbook, not an XLSX"}
	}
	pkg, err := opc.Open(data, lim)
	if err != nil {
		if errors.Is(err, opc.ErrLimit) {
			return nil, fmt.Errorf("too-large: %w", err)
		}
		if bytes.HasPrefix(data, []byte("PK")) && bytes.Contains(data[:min(len(data), 200)], []byte("mimetype")) {
			return nil, &UnsupportedError{Reason: "this looks like an OpenDocument spreadsheet (ODS), not an XLSX"}
		}
		return nil, err
	}
	return openPackage(pkg, data, lim)
}

func openPackage(pkg *opc.Package, orig []byte, lim opc.Limits) (*Workbook, error) {
	wb := &Workbook{pkg: pkg, orig: orig, lim: lim}
	rels, err := pkg.Rels("")
	if err != nil {
		return nil, err
	}
	main := ""
	for _, r := range rels {
		if strings.HasSuffix(r.Type, relOfficeDoc) {
			if t, ok := opc.ResolveTarget("", r); ok {
				main = t
			}
		}
	}
	if main == "" || !pkg.Has(main) {
		return nil, invalidDoc("the package has no workbook part")
	}
	switch ct := pkg.ContentType(main); ct {
	case ctMainXlsx, ctMainXltx, ctMainXlsm, ctMainXltm:
	case ctMainXlsb:
		return nil, &UnsupportedError{Reason: "this is an XLSB workbook, not an XLSX"}
	default:
		return nil, &UnsupportedError{Reason: "the main part has the content type " + ct}
	}
	wb.wbPart = main
	raw, err := pkg.ReadPart(main)
	if err != nil {
		return nil, err
	}
	if wb.wbDoc, err = splitDoc(raw); err != nil {
		return nil, err
	}
	wb.Strict = bytes.Contains(wb.wbDoc.rootStart, []byte(nsMainStrict))
	wrels, err := pkg.Rels(main)
	if err != nil {
		return nil, err
	}
	relByID := map[string]opc.Relationship{}
	for _, r := range wrels {
		relByID[r.ID] = r
		if t, ok := opc.ResolveTarget(main, r); ok {
			switch {
			case strings.HasSuffix(r.Type, "/sharedStrings"):
				wb.sstPart = t
			case strings.HasSuffix(r.Type, "/person"):
				wb.personsPart = t
			case strings.HasSuffix(r.Type, "/styles"):
				if wb.Styles == nil {
					sd, err := pkg.ReadPart(t)
					if err != nil {
						return nil, err
					}
					if wb.Styles, err = parseStyles(sd, t); err != nil {
						return nil, err
					}
				}
			}
		}
	}
	if wb.Styles == nil {
		if wb.Styles, err = parseStyles(nil, "xl/styles.xml"); err != nil {
			return nil, err
		}
		wb.Styles.dirty = true
	}
	for _, name := range pkg.Names() {
		if strings.HasPrefix(strings.ToLower(name), "_xmlsignatures/") {
			wb.setReadOnly(ReasonSigned + ": the workbook is digitally signed")
		}
	}
	if wb.sstPart != "" {
		sd, err := pkg.ReadPart(wb.sstPart)
		if err != nil {
			return nil, err
		}
		if wb.sst, err = parseSST(sd); err != nil {
			return nil, err
		}
	}
	// workbook.xml
	for _, ch := range wb.wbDoc.children {
		switch ch.name {
		case "workbookPr":
			wb.Date1904 = attrBool(startAttrs(ch.raw), "date1904")
		case "workbookProtection":
			a := startAttrs(ch.raw)
			for _, k := range []string{"workbookPassword", "workbookHashValue", "revisionsPassword", "revisionsHashValue"} {
				if v, ok := attr(a, k); ok && v != "" {
					wb.setReadOnly(ReasonProtected + ": the workbook structure is protected with a password")
				}
			}
		case "sheets":
			sub, err := splitDoc(ch.raw)
			if err != nil {
				return nil, err
			}
			for _, sh := range sub.children {
				a := startAttrs(sh.raw)
				name, _ := attr(a, "name")
				rid, _ := attr(a, "id")
				rel, ok := relByID[rid]
				if !ok {
					return nil, invalidDoc("sheet %q has no relationship %q", name, rid)
				}
				target, ok := opc.ResolveTarget(main, rel)
				if !ok || !pkg.Has(target) {
					return nil, invalidDoc("sheet %q points to the missing part %q", name, rel.Target)
				}
				if ct := pkg.ContentType(target); ct != ctWorksheet {
					// A chart sheet, a dialog sheet or a macro sheet: kept as it is, not shown.
					wb.setReadOnly(ReasonFeature + ": the workbook has a sheet that is not a worksheet (" + name + ")")
					continue
				}
				s := &Sheet{ID: wb.nextID, Name: name, Part: target, RID: rid, FileSheetID: attrInt(a, "sheetId", wb.nextID+1)}
				s.State, _ = attr(a, "state")
				wb.nextID++
				wb.Sheets = append(wb.Sheets, s)
			}
		}
	}
	if len(wb.Sheets) == 0 {
		return nil, invalidDoc("the workbook has no worksheet")
	}
	// Defined names need the sheets for localSheetId.
	if ch := wb.wbDoc.child("definedNames"); ch != nil {
		sub, err := splitDoc(ch.raw)
		if err != nil {
			return nil, err
		}
		for _, dn := range sub.children {
			a := startAttrs(dn.raw)
			name, _ := attr(a, "name")
			dname := &DefinedName{Name: name, LocalSheet: -1, Text: textOf(dn.raw), Hidden: attrBool(a, "hidden")}
			if v, ok := attr(a, "localSheetId"); ok {
				if i, err := strconv.Atoi(v); err == nil && i >= 0 && i < len(wb.Sheets) {
					dname.LocalSheet = wb.Sheets[i].ID
				}
			}
			for _, x := range a {
				switch x.Name.Local {
				case "name", "localSheetId", "hidden":
				case "comment":
					dname.Comment = x.Value
				default:
					dname.Extra = append(dname.Extra, x)
				}
			}
			if n, err := formula.Parse(dname.Text); err == nil {
				dname.Node = n
			}
			wb.Names = append(wb.Names, dname)
		}
	}
	for _, s := range wb.Sheets {
		sd, err := pkg.ReadPart(s.Part)
		if err != nil {
			return nil, err
		}
		if err := wb.loadSheet(s, sd); err != nil {
			return nil, fmt.Errorf("sheet %q: %w", s.Name, err)
		}
		srels, err := pkg.Rels(s.Part)
		if err != nil {
			return nil, err
		}
		for _, r := range srels {
			t, _ := opc.ResolveTarget(s.Part, r)
			switch {
			case strings.HasSuffix(r.Type, "/table"):
				s.tableParts = append(s.tableParts, t)
			case strings.HasSuffix(r.Type, "/pivotTable"):
				s.hasPivot = true
			case strings.HasSuffix(r.Type, "/comments"), strings.HasSuffix(r.Type, "/vmlDrawing"):
				s.hasComments = true
			case strings.HasSuffix(r.Type, "/drawing"):
				s.hasDrawing = true
			}
		}
		wb.loadDrawing(s, srels)
		wb.loadNotes(s, srels)
		if s.nst != nil && s.nst.why == "" && !s.hasThreads {
			// the notes are read and kept up to date by the structural operations
			s.hasComments = false
		}
	}
	wb.loadPivots()
	wb.markArrays()
	wb.checkPrefixes()
	if wb.cellCount > ReadOnlyCells {
		wb.setReadOnly(fmt.Sprintf("%s: the workbook has %d cells (the limit for editing is %d)", ReasonTooLarge, wb.cellCount, ReadOnlyCells))
	}
	return wb, nil
}

func (wb *Workbook) setReadOnly(reason string) {
	if !wb.ReadOnly {
		wb.ReadOnly, wb.ReadOnlyReason = true, reason
	}
}

// textOf concatenates the character data of a fragment.
func textOf(raw []byte) string {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var b strings.Builder
	for {
		tok, err := dec.RawToken()
		if err != nil {
			return b.String()
		}
		if cd, ok := tok.(xml.CharData); ok {
			b.Write(cd)
		}
	}
}

// unescapeX decodes the _xHHHH_ sequences of SpreadsheetML text.
func unescapeX(s string) string {
	if !strings.Contains(s, "_x") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		if i+7 <= len(s) && s[i] == '_' && s[i+1] == 'x' && s[i+6] == '_' {
			if n, err := strconv.ParseUint(s[i+2:i+6], 16, 32); err == nil {
				b.WriteRune(rune(n)) //nolint:gosec // bounded by the grid or XLSX limits
				i += 7
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func parseSST(data []byte) ([]string, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var out []string
	var cur strings.Builder
	inSI, inT, phDepth, depth := false, false, 0, 0
	for {
		tok, err := dec.RawToken()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, invalidDoc("shared strings: %v", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "si":
				inSI = true
				cur.Reset()
			case "t":
				inT = inSI
			case "rPh":
				phDepth++
			}
		case xml.EndElement:
			depth--
			switch t.Name.Local {
			case "si":
				out = append(out, unescapeX(cur.String()))
				inSI = false
				if len(out) > MaxCells {
					return nil, fmt.Errorf("too-large: too many shared strings")
				}
			case "t":
				inT = false
			case "rPh":
				phDepth--
			}
		case xml.CharData:
			if inT && phDepth == 0 {
				cur.Write(t)
			}
		}
	}
}

// ParseRef reads an A1 reference without dollars: row and column 0-based.
func ParseRef(s string) (row, col int, ok bool) {
	s = strings.ReplaceAll(s, "$", "")
	i := 0
	for i < len(s) && (s[i] >= 'A' && s[i] <= 'Z' || s[i] >= 'a' && s[i] <= 'z') {
		i++
	}
	c, ok := formula.ParseCol(s[:i])
	if !ok || i == len(s) || len(s)-i > 7 {
		return 0, 0, false
	}
	r, err := strconv.Atoi(s[i:])
	if err != nil || r < 1 || r > formula.MaxRow+1 {
		return 0, 0, false
	}
	return r - 1, c, true
}

// ParseRange reads "A1" or "A1:B2".
func ParseRange(s string) (Rect, bool) {
	a, b, two := strings.Cut(s, ":")
	r1, c1, ok := ParseRef(a)
	if !ok {
		return Rect{}, false
	}
	if !two {
		return Rect{r1, c1, r1, c1}, true
	}
	r2, c2, ok := ParseRef(b)
	if !ok {
		return Rect{}, false
	}
	return Rect{min(r1, r2), min(c1, c2), max(r1, r2), max(c1, c2)}, true
}

// RangeString is the A1 text of a rectangle.
func RangeString(r Rect) string {
	if r.R1 == r.R2 && r.C1 == r.C2 {
		return formula.CellName(r.R1, r.C1)
	}
	return formula.CellName(r.R1, r.C1) + ":" + formula.CellName(r.R2, r.C2)
}

type sharedF struct {
	node     formula.Node
	text     string
	row, col int
}

func (wb *Workbook) loadSheet(s *Sheet, data []byte) error {
	doc, err := splitDoc(data)
	if err != nil {
		return err
	}
	s.doc = doc
	s.Cells = map[uint64]Cell{}
	s.Rows = map[int]RowInfo{}
	s.Cols = map[int]ColInfo{}
	for _, ch := range doc.children {
		switch ch.name {
		case "sheetData":
			if err := wb.parseSheetData(s, ch.raw); err != nil {
				return err
			}
		case "cols":
			sub, err := splitDoc(ch.raw)
			if err != nil {
				return err
			}
			for _, c := range sub.children {
				a := startAttrs(c.raw)
				lo, hi := attrInt(a, "min", 0)-1, attrInt(a, "max", 0)-1
				if lo < 0 || lo > formula.MaxCol || hi < lo {
					continue
				}
				hi = min(hi, formula.MaxCol) // a span past XFD is clipped, never dropped
				ci := ColInfo{Width: attrFloat(a, "width"), Hidden: attrBool(a, "hidden"), Custom: attrBool(a, "customWidth")}
				if v, ok := attr(a, "style"); ok {
					n, _ := strconv.Atoi(v)
					ci.Style, ci.HasStyle = uint32(max(n, 0)), true //nolint:gosec // bounded by the grid or XLSX limits
				}
				for _, x := range a {
					switch x.Name.Local {
					case "min", "max", "width", "hidden", "customWidth", "style":
					default:
						ci.Extra = append(ci.Extra, x)
					}
				}
				for i := lo; i <= hi; i++ {
					s.Cols[i] = ci
				}
			}
		case "mergeCells":
			sub, err := splitDoc(ch.raw)
			if err != nil {
				return err
			}
			for _, m := range sub.children {
				ref, _ := attr(startAttrs(m.raw), "ref")
				if r, ok := ParseRange(ref); ok && (r.R1 != r.R2 || r.C1 != r.C2) {
					s.Merges = append(s.Merges, r)
				}
			}
		case "sheetViews":
			sub, err := splitDoc(ch.raw)
			if err != nil {
				return err
			}
			if len(sub.children) > 0 {
				view, err := splitDoc(sub.children[0].raw)
				if err != nil {
					return err
				}
				for _, p := range view.children {
					if p.name != "pane" {
						continue
					}
					a := startAttrs(p.raw)
					if st, _ := attr(a, "state"); st == "frozen" || st == "frozenSplit" {
						s.FreezeCols = attrInt(a, "xSplit", 0)
						s.FreezeRows = attrInt(a, "ySplit", 0)
					}
				}
			}
		case "sheetFormatPr":
			a := startAttrs(ch.raw)
			s.DefaultRowHeight = attrFloat(a, "defaultRowHeight")
			s.DefaultColWidth = attrFloat(a, "defaultColWidth")
		case "sheetProtection":
			a := startAttrs(ch.raw)
			for _, k := range []string{"password", "hashValue", "saltValue"} {
				if v, ok := attr(a, k); ok && v != "" {
					s.protected = true
					wb.setReadOnly(ReasonProtected + ": sheet " + s.Name + " is protected with a password")
				}
			}
		case "drawing", "legacyDrawing", "legacyDrawingHF", "picture", "oleObjects", "controls":
			s.hasDrawing = s.hasDrawing || ch.name == "drawing" || ch.name == "oleObjects" || ch.name == "controls"
			s.hasComments = s.hasComments || ch.name == "legacyDrawing"
			if ch.name == "legacyDrawing" {
				s.legacyRID = attrString(startAttrs(ch.raw), "id")
			}
		case "rowBreaks":
			s.hasBreaksRows = true
		case "colBreaks":
			s.hasBreaksCols = true
		case "extLst":
			s.hasExtRefs = extRefsUnmovable(ch.raw)
		}
	}
	return nil
}

func (wb *Workbook) parseSheetData(s *Sheet, raw []byte) error {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	shared := map[int]*sharedF{}
	curRow, nextCol := -1, 0
	for {
		tok, err := dec.RawToken()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return invalidDoc("sheet data: %v", err)
		}
		t, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch t.Name.Local {
		case "row":
			if v, ok := attr(t.Attr, "r"); ok {
				n, err := strconv.Atoi(v)
				if err != nil || n < 1 || n > formula.MaxRow+1 {
					return invalidDoc("bad row number %q", v)
				}
				curRow = n - 1
			} else {
				curRow++
			}
			if curRow > formula.MaxRow {
				return invalidDoc("row beyond the grid")
			}
			nextCol = 0
			ri := RowInfo{Height: attrFloat(t.Attr, "ht"), Hidden: attrBool(t.Attr, "hidden"), Custom: attrBool(t.Attr, "customHeight")}
			if attrBool(t.Attr, "customFormat") {
				ri.Style, ri.HasStyle = uint32(max(attrInt(t.Attr, "s", 0), 0)), true //nolint:gosec // bounded by the grid or XLSX limits
			}
			for _, x := range t.Attr {
				switch x.Name.Local {
				case "r", "ht", "hidden", "customHeight", "customFormat", "s", "spans":
				default:
					ri.Extra = append(ri.Extra, x)
				}
			}
			if ri.Height != 0 || ri.Hidden || ri.Custom || ri.HasStyle || len(ri.Extra) > 0 {
				s.Rows[curRow] = ri
			}
		case "c":
			row, col := curRow, nextCol
			if v, ok := attr(t.Attr, "r"); ok {
				r, c, ok := ParseRef(v)
				if !ok {
					return invalidDoc("bad cell reference %q", v)
				}
				row, col = r, c
			}
			if row < 0 || col > formula.MaxCol {
				return invalidDoc("cell outside the grid")
			}
			nextCol = col + 1
			cell, err := wb.readCell(dec, t, row, col, shared)
			if err != nil {
				return err
			}
			if !cell.IsEmpty() {
				if _, dup := s.Cells[Key(row, col)]; !dup {
					wb.cellCount++
					if wb.cellCount > MaxCells {
						return fmt.Errorf("too-large: more than %d cells", MaxCells)
					}
				}
				s.Cells[Key(row, col)] = cell
			}
		}
	}
}

func (wb *Workbook) readCell(dec *xml.Decoder, start xml.StartElement, row, col int, shared map[int]*sharedF) (Cell, error) {
	var cell Cell
	typ, _ := attr(start.Attr, "t")
	if v, ok := attr(start.Attr, "s"); ok {
		n, _ := strconv.Atoi(v)
		cell.S = uint32(max(n, 0)) //nolint:gosec // bounded by the grid or XLSX limits
	}
	for _, x := range start.Attr {
		switch x.Name.Local {
		case "r", "t", "s":
		default:
			if cell.x == nil {
				cell.x = &cellExtra{}
			}
			cell.x.attrs = append(cell.x.attrs, x)
		}
	}
	var v, f, is strings.Builder
	var fAttrs []xml.Attr
	hasV, hasF := false, false
	depth := 1
	where := ""
	inT, ph := false, 0
	for depth > 0 {
		tok, err := dec.RawToken()
		if err != nil {
			return cell, invalidDoc("cell %s: %v", formula.CellName(row, col), err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "v":
				where, hasV = "v", true
			case "f":
				where, hasF = "f", true
				fAttrs = t.Attr
			case "is":
				where = "is"
			case "t":
				inT = where == "is"
			case "rPh":
				ph++
			}
		case xml.EndElement:
			depth--
			switch t.Name.Local {
			case "v", "f":
				where = ""
			case "is":
				where = ""
			case "t":
				inT = false
			case "rPh":
				ph--
			}
		case xml.CharData:
			switch {
			case where == "v":
				v.Write(t)
			case where == "f":
				f.Write(t)
			case where == "is" && inT && ph == 0:
				is.Write(t)
			}
		}
	}
	vs := v.String()
	switch typ {
	case "s":
		n, err := strconv.Atoi(strings.TrimSpace(vs))
		if err == nil && n >= 0 && n < len(wb.sst) {
			cell.V = calc.Text(wb.sst[n])
			cell.SI = int32(n) + 1 //nolint:gosec // bounded by the grid or XLSX limits
		}
	case "str":
		cell.V = calc.Text(unescapeX(vs))
	case "inlineStr":
		cell.V = calc.Text(unescapeX(is.String()))
	case "b":
		cell.V = calc.Boolean(strings.TrimSpace(vs) == "1")
	case "e":
		e, ok := calc.ParseErr(strings.TrimSpace(vs))
		if !ok {
			e = calc.ErrValue
		}
		cell.V = calc.Error(e)
	case "d":
		if n, _, ok := numfmt.ParseInput(strings.TrimSpace(vs), numfmt.EN, wb.Date1904); ok {
			cell.V = calc.Number(n)
		}
	default:
		if strings.TrimSpace(vs) != "" {
			n, err := strconv.ParseFloat(strings.TrimSpace(vs), 64)
			if err == nil && !(n != n) {
				cell.V = calc.Number(n)
			}
		}
	}
	if hasF {
		ftype, _ := attr(fAttrs, "t")
		text := f.String()
		fm := &Formula{Text: text}
		switch ftype {
		case "dataTable":
			wb.setReadOnly(ReasonFeature + ": the workbook has a data table (what-if analysis)")
			fm.Text = text
		case "shared":
			si := attrInt(fAttrs, "si", -1)
			if strings.TrimSpace(text) != "" {
				n, err := formula.Parse(text)
				if err == nil {
					fm.Node = n
				}
				shared[si] = &sharedF{node: fm.Node, text: text, row: row, col: col}
			} else if m := shared[si]; m != nil {
				if m.node != nil {
					fm.Node = formula.Translate(m.node, row-m.row, col-m.col)
					fm.Text = formula.Print(fm.Node, formula.PrintOptions{File: true})
				} else {
					// The anchor does not parse, so the dependents cannot be shifted: the workbook is
					// never rewritten (a dependent must not take the anchor's text unshifted).
					wb.setReadOnly(ReasonFeature + ": a shared formula whose first cell cannot be read")
					fm.Text = m.text
				}
			}
		default:
			if strings.TrimSpace(text) != "" {
				if n, err := formula.Parse(text); err == nil {
					fm.Node = n
				}
			}
			if ftype == "array" {
				if rg, ok := ParseRange(attrString(fAttrs, "ref")); ok {
					fm.Array = &rg
					if rg.Area() > MaxArrayCells {
						wb.setReadOnly(fmt.Sprintf("%s: an array formula covers more than %d cells", ReasonTooLarge, MaxArrayCells))
					}
				}
			}
		}
		if cell.x != nil {
			for _, a := range cell.x.attrs {
				if a.Name.Local == "cm" && fm.Array != nil {
					fm.Dynamic = true
				}
			}
		}
		cell.F = fm
		if !hasV {
			cell.Flags |= FlagNeedCalc
		}
	}
	return cell, nil
}

func attrString(a []xml.Attr, k string) string { v, _ := attr(a, k); return v }

// markArrays flags the cells covered by an array formula as spilled values.
func (wb *Workbook) markArrays() {
	budget := MaxArrayBudget
	for _, s := range wb.Sheets {
		for k, c := range s.Cells {
			if c.F == nil || c.F.Array == nil {
				continue
			}
			row, col := Unkey(k)
			a := *c.F.Array
			area := a.Area()
			if area > MaxArrayCells {
				continue
			}
			if budget -= area; budget < 0 {
				wb.setReadOnly(fmt.Sprintf("%s: the array formulas cover more than %d cells in all", ReasonTooLarge, MaxArrayBudget))
				return
			}
			for r := a.R1; r <= a.R2; r++ {
				for cc := a.C1; cc <= a.C2; cc++ {
					if r == row && cc == col {
						continue
					}
					kk := Key(r, cc)
					if x, ok := s.Cells[kk]; ok && x.F == nil {
						x.Flags |= FlagSpilled
						s.Cells[kk] = x
					}
				}
			}
		}
	}
}

var _ = path.Join

// checkPrefixes makes a workbook whose rewritten parts use a prefixed main namespace read-only: the
// generated elements are written without a prefix.
func (wb *Workbook) checkPrefixes() {
	bad := wb.wbDoc.prefix != "" || (wb.Styles.doc != nil && wb.Styles.doc.prefix != "")
	for _, s := range wb.Sheets {
		if s.doc != nil && s.doc.prefix != "" {
			bad = true
		}
	}
	if bad {
		wb.setReadOnly(ReasonFeature + ": the parts use a prefixed XML namespace")
	}
}
