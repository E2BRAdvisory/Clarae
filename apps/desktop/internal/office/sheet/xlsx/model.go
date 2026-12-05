// Package xlsx reads and writes SpreadsheetML workbooks (ECMA-376 Part 1 §18) on top of the OPC
// package. The workbook is a model of what the editor understands (cells, formulas, styles, sizes,
// merges, names) plus raw fragments of everything it does not: a part that was not modified is written
// back byte for byte, and in a rewritten sheet the elements the model does not cover are kept as raw
// XML in their place (ADR-0075 §1, ADR-0074 §8).
package xlsx

import (
	"encoding/xml"

	"clarae/apps/desktop/internal/office/opc"
	"clarae/apps/desktop/internal/office/sheet/calc"
	"clarae/apps/desktop/internal/office/sheet/formula"
)

// Rect is a rectangle of cells, 0-based and inclusive.
type Rect struct{ R1, C1, R2, C2 int }

// Area is the number of cells the rectangle covers (0 for an empty or inverted one).
func (r Rect) Area() int {
	if r.R2 < r.R1 || r.C2 < r.C1 {
		return 0
	}
	return (r.R2 - r.R1 + 1) * (r.C2 - r.C1 + 1)
}

// Contains tells whether the cell is inside.
func (r Rect) Contains(row, col int) bool {
	return row >= r.R1 && row <= r.R2 && col >= r.C1 && col <= r.C2
}

// Intersects tells whether two rectangles share a cell.
func (r Rect) Intersects(o Rect) bool {
	return r.R1 <= o.R2 && o.R1 <= r.R2 && r.C1 <= o.C2 && o.C1 <= r.C2
}

// Key packs a cell position for the cell map.
func Key(row, col int) uint64 { return uint64(row)<<14 | uint64(col) } //nolint:gosec // bounded by the grid or XLSX limits

// Unkey is the inverse of Key.
func Unkey(k uint64) (row, col int) { return int(k >> 14), int(k & 0x3fff) }

// Formula is the formula of a cell. Text is how the file spells it (no leading "="); Node is the
// parsed tree, nil if the text did not parse (the formula is then kept as text and its cached value is
// never recalculated).
type Formula struct {
	Text string
	Node formula.Node
	// Array is the extent of an array formula (the formula is in the first cell). With Dynamic it is a
	// spill whose size follows the result; without it a legacy fixed array.
	Array   *Rect
	Dynamic bool
}

// Warnings a cell can carry after a calculation.
const (
	WarnNone uint8 = iota
	WarnUnsupported
	WarnExternal
	WarnCycle
)

// Cell flags.
const (
	FlagNeedCalc uint8 = 1 << iota // a formula with no cached value
	FlagSpilled                    // a value written by an array formula elsewhere
)

type cellExtra struct {
	attrs []xml.Attr // attributes of <c> the model does not know (cm, vm, ph...)
}

// Cell is a cell. It is a value type: copying it is a snapshot.
type Cell struct {
	V     calc.Value
	F     *Formula
	S     uint32 // index into cellXfs
	SI    int32  // shared string index + 1 of a text cell as read or written, 0 if none
	Flags uint8
	Warn  uint8
	x     *cellExtra
}

// IsEmpty tells whether the cell holds nothing (no value, no formula) and has the default style.
func (c Cell) IsEmpty() bool { return c.V.K == calc.Empty && c.F == nil && c.S == 0 && c.x == nil }

// RowInfo is what a row says besides its cells.
type RowInfo struct {
	Height   float64 // points; 0 for the default
	Hidden   bool
	Custom   bool // customHeight
	Style    uint32
	HasStyle bool
	Extra    []xml.Attr
}

// ColInfo is what a column says.
type ColInfo struct {
	Width    float64 // characters; 0 for the default
	Hidden   bool
	Custom   bool
	Style    uint32
	HasStyle bool
	Extra    []xml.Attr
}

// Sheet is a worksheet.
type Sheet struct {
	ID    int // stable inside the session; not the sheetId of the file
	Name  string
	State string // "", "hidden" or "veryHidden"

	Part string // the part name in the package
	RID  string // the relationship id in workbook.xml.rels
	// FileSheetID is the sheetId attribute.
	FileSheetID int

	Cells map[uint64]Cell
	Rows  map[int]RowInfo
	Cols  map[int]ColInfo

	Merges     []Rect
	FreezeRows int
	FreezeCols int

	DefaultRowHeight float64
	DefaultColWidth  float64

	// Dirty means the sheet part must be regenerated; FreezeDirty that the panes changed.
	Dirty       bool
	FreezeDirty bool

	doc     *rawDoc
	dvCache struct {
		src []byte
		val []Validation
	}
	cfCache struct {
		sig []cfSig
		val []CFBlock
	}
	// Comments (legacy notes) and what the sheet remembers about their parts.
	notes      []Note
	notesDirty bool
	nst        *notesState
	legacyRID  string
	hasThreads bool
	// Features found in the raw part, for the structural operations.
	hasDrawing, hasComments, hasPivot, hasBreaksRows, hasBreaksCols, hasExtRefs bool
	dr                                                                          *drawState // the charts of the sheet (drawing.go)
	tableParts                                                                  []string   // table part names
	protected                                                                   bool
}

// DefinedName is a name of the workbook.
type DefinedName struct {
	Name       string
	LocalSheet int // sheet ID, -1 for the workbook scope
	Text       string
	Node       formula.Node
	Hidden     bool
	Comment    string
	Extra      []xml.Attr
}

// ReadOnlyReason values (the first token of the reason is stable and the UI branches on it).
const (
	ReasonProtected = "protected"
	ReasonSigned    = "signed"
	ReasonTooLarge  = "too-large"
	ReasonFeature   = "unsupported-feature"
)

// Workbook is an open workbook.
type Workbook struct {
	Date1904 bool
	Strict   bool
	Sheets   []*Sheet
	Names    []*DefinedName
	Styles   *Styles

	// ReadOnly is set by Open when the workbook must not be edited, with the reason.
	ReadOnly       bool
	ReadOnlyReason string

	nextID int
	orig   []byte
	lim    opc.Limits
	tables map[string][]byte
	pkg    *opc.Package

	personsPart string // the part that names the authors of threaded comments

	sst      []string
	sstNew   []string
	sstIndex map[string]int32
	sstPart  string

	// pivot tables (pivot.go)
	pivots        []*Pivot
	caches        []*Cache
	pivotRemoved  []*Pivot
	cacheRemoved  []*Cache
	pivotsLoaded  bool
	pivotsChanged bool
	pcRIDs        map[int]string

	wbDoc     *rawDoc
	wbPart    string
	wbDirty   bool
	cellCount int
}

// CellCount is the number of non-empty cells.
func (wb *Workbook) CellCount() int { return wb.cellCount }

// SheetByID finds a sheet by its stable id.
func (wb *Workbook) SheetByID(id int) *Sheet {
	for _, s := range wb.Sheets {
		if s.ID == id {
			return s
		}
	}
	return nil
}

// SheetByName finds a sheet by name, ignoring case.
func (wb *Workbook) SheetByName(name string) *Sheet {
	for _, s := range wb.Sheets {
		if formula.SameSheet(s.Name, name) {
			return s
		}
	}
	return nil
}

// SheetIndex is the position of a sheet in the workbook, -1 if absent.
func (wb *Workbook) SheetIndex(s *Sheet) int {
	for i, x := range wb.Sheets {
		if x == s {
			return i
		}
	}
	return -1
}

// MarkDirty makes the workbook.xml part be regenerated on the next Bytes.
func (wb *Workbook) MarkDirty() { wb.wbDirty = true }

// UsedRange is the last row and column that hold a cell, (-1,-1) for an empty sheet.
func (s *Sheet) UsedRange() (row, col int) {
	row, col = -1, -1
	for k := range s.Cells {
		r, c := Unkey(k)
		if r > row {
			row = r
		}
		if c > col {
			col = c
		}
	}
	return row, col
}
