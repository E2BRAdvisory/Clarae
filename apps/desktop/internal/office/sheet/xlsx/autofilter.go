package xlsx

import (
	"bytes"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/sheet/formula"
)

// Filter condition operators (FilterCond.Op).
const (
	CondEqual          = "equal"
	CondNotEqual       = "notEqual"
	CondGreater        = "greater"
	CondGreaterOrEqual = "greaterOrEqual"
	CondLess           = "less"
	CondLessOrEqual    = "lessOrEqual"
	CondContains       = "contains"
	CondNotContains    = "notContains"
	CondBeginsWith     = "beginsWith"
	CondEndsWith       = "endsWith"
	CondBlank          = "blank"
	CondNotBlank       = "notBlank"
)

// FilterCond is one condition of a custom filter. Val is the text the user typed: the wildcard
// spelling of the file (*x*, x*, *x, ~ escapes) is only used on disk.
type FilterCond struct {
	Op  string
	Val string
}

// FilterColumn is the criterion of one column of an auto filter. Values (with Blank) is the list of
// the values to show; Conds (one or two, joined by And or by "or") a custom filter. A column whose
// criterion the editor cannot evaluate (top 10, color, date groups, wildcards in the middle of the
// text...) keeps its XML in Raw and is never changed: it is reported as unsupported.
type FilterColumn struct {
	Col          int // absolute column index
	Values       []string
	Blank        bool
	Conds        []FilterCond
	And          bool
	HiddenButton bool
	Raw          []byte
}

// Active tells whether the column filters anything.
func (c FilterColumn) Active() bool {
	return c.Raw != nil || len(c.Values) > 0 || c.Blank || len(c.Conds) > 0
}

// Unsupported tells whether the criterion is kept as XML and cannot be evaluated.
func (c FilterColumn) Unsupported() bool { return c.Raw != nil }

// AutoFilter is the <autoFilter> of a sheet: the range (the header row is the first one) and the
// criteria. Whatever the model does not cover (sortState, extLst, unknown attributes) is kept.
type AutoFilter struct {
	Range     Rect
	Columns   []FilterColumn
	rootAttrs []string // raw attribute text other than ref
	extra     []*rawChild
}

// Column returns the criterion of a column, if any.
func (af *AutoFilter) Column(col int) (FilterColumn, bool) {
	for _, c := range af.Columns {
		if c.Col == col {
			return c, true
		}
	}
	return FilterColumn{}, false
}

// SetColumn replaces the criterion of a column; an inactive one without a hidden button is dropped.
func (af *AutoFilter) SetColumn(fc FilterColumn) {
	kept := af.Columns[:0:0]
	for _, c := range af.Columns {
		if c.Col != fc.Col {
			kept = append(kept, c)
		}
	}
	if fc.Active() || fc.HiddenButton {
		kept = append(kept, fc)
	}
	sort.Slice(kept, func(i, j int) bool { return kept[i].Col < kept[j].Col })
	af.Columns = kept
}

// Retarget moves the filter to another range; the criteria of the columns outside it go.
func (af *AutoFilter) Retarget(r Rect) {
	af.Range = r
	kept := af.Columns[:0:0]
	for _, c := range af.Columns {
		if c.Col >= r.C1 && c.Col <= r.C2 {
			kept = append(kept, c)
		}
	}
	af.Columns = kept
}

// Clone returns a copy that shares no slice with af.
func (af *AutoFilter) Clone() *AutoFilter {
	c := *af
	c.Columns = make([]FilterColumn, len(af.Columns))
	for i, col := range af.Columns {
		col.Values = append([]string(nil), col.Values...)
		col.Conds = append([]FilterCond(nil), col.Conds...)
		col.Raw = append([]byte(nil), col.Raw...)
		if len(col.Raw) == 0 {
			col.Raw = nil
		}
		c.Columns[i] = col
	}
	return &c
}

// MaxFilterValues caps the values of one column criterion read from a file; a criterion with more is
// kept as raw XML (unsupported) so that a hostile file cannot make the model grow.
const MaxFilterValues = 100_000

// unescapeWildcard reads a file value as a plain text, or (lit, kind) when it has a leading and/or
// trailing "*" : kind is "contains", "begins" or "ends". ok is false for any other wildcard use.
func unescapeWildcard(v string) (lit, kind string, ok bool) {
	var b strings.Builder
	stars := []int{} // positions (in v) of unescaped stars
	for i := 0; i < len(v); i++ {
		switch v[i] {
		case '~':
			if i+1 < len(v) {
				i++
				b.WriteByte(v[i])
				continue
			}
			b.WriteByte('~')
		case '*':
			stars = append(stars, i)
		case '?':
			return "", "", false
		default:
			b.WriteByte(v[i])
		}
	}
	lead := len(stars) > 0 && stars[0] == 0
	trail := len(stars) > 0 && stars[len(stars)-1] == len(v)-1
	switch {
	case len(stars) == 0:
		return b.String(), "", true
	case len(v) == 1:
		return "", "", false // "*" alone matches everything
	case len(stars) == 1 && lead:
		return b.String(), "ends", true
	case len(stars) == 1 && trail:
		return b.String(), "begins", true
	case len(stars) == 2 && lead && trail:
		return b.String(), "contains", true
	}
	return "", "", false
}

func escapeWildcard(s string) string {
	if !strings.ContainsAny(s, "*?~") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '*' || s[i] == '?' || s[i] == '~' {
			b.WriteByte('~')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

var relOps = map[string]string{"greaterThan": CondGreater, "greaterThanOrEqual": CondGreaterOrEqual, "lessThan": CondLess, "lessThanOrEqual": CondLessOrEqual}
var relOpsBack = map[string]string{CondGreater: "greaterThan", CondGreaterOrEqual: "greaterThanOrEqual", CondLess: "lessThan", CondLessOrEqual: "lessThanOrEqual"}

func condFromFile(op, val string) (FilterCond, bool) {
	if o, ok := relOps[op]; ok {
		return FilterCond{Op: o, Val: val}, true
	}
	ne := false
	switch op {
	case "", "equal":
	case "notEqual":
		ne = true
	default:
		return FilterCond{}, false
	}
	if val == "" || (ne && val == " ") {
		if ne {
			return FilterCond{Op: CondNotBlank}, true
		}
		return FilterCond{Op: CondBlank}, true
	}
	lit, kind, ok := unescapeWildcard(val)
	if !ok {
		return FilterCond{}, false
	}
	switch {
	case kind == "" && ne:
		return FilterCond{Op: CondNotEqual, Val: lit}, true
	case kind == "":
		return FilterCond{Op: CondEqual, Val: lit}, true
	case kind == "contains" && ne:
		return FilterCond{Op: CondNotContains, Val: lit}, true
	case kind == "contains":
		return FilterCond{Op: CondContains, Val: lit}, true
	case ne:
		return FilterCond{}, false // "does not begin/end with" is not modelled
	case kind == "begins":
		return FilterCond{Op: CondBeginsWith, Val: lit}, true
	}
	return FilterCond{Op: CondEndsWith, Val: lit}, true
}

func condToFile(c FilterCond) (op, val string, err error) {
	if o, ok := relOpsBack[c.Op]; ok {
		return o, c.Val, nil
	}
	switch c.Op {
	case CondEqual:
		return "", escapeWildcard(c.Val), nil
	case CondNotEqual:
		return "notEqual", escapeWildcard(c.Val), nil
	case CondContains:
		return "", "*" + escapeWildcard(c.Val) + "*", nil
	case CondNotContains:
		return "notEqual", "*" + escapeWildcard(c.Val) + "*", nil
	case CondBeginsWith:
		return "", escapeWildcard(c.Val) + "*", nil
	case CondEndsWith:
		return "", "*" + escapeWildcard(c.Val), nil
	case CondNotBlank:
		return "notEqual", " ", nil
	}
	return "", "", fmt.Errorf("invalid-document: unknown filter condition %q", c.Op)
}

// ValidateFilterColumn checks a criterion before it is stored.
func ValidateFilterColumn(c FilterColumn) error {
	if len(c.Values) > MaxFilterValues {
		return fmt.Errorf("too-large: a filter lists more than %d values", MaxFilterValues)
	}
	if len(c.Values) > 0 && len(c.Conds) > 0 {
		return fmt.Errorf("invalid-document: a column filter is a list of values or a condition, not both")
	}
	if c.Blank && len(c.Conds) > 0 {
		return fmt.Errorf("invalid-document: a column filter is a list of values or a condition, not both")
	}
	if len(c.Conds) > 2 {
		return fmt.Errorf("invalid-document: a column filter has at most two conditions")
	}
	for _, v := range c.Values {
		if len(v) > 4*255 {
			return fmt.Errorf("too-large: a filter value is longer than 255 characters")
		}
	}
	for _, cd := range c.Conds {
		if len(cd.Val) > 4*255 {
			return fmt.Errorf("too-large: a filter value is longer than 255 characters")
		}
		if _, _, err := condToFile(cd); err != nil && cd.Op != CondBlank {
			return err
		}
		if cd.Op == CondBlank || cd.Op == CondNotBlank {
			if len(c.Conds) > 1 {
				return fmt.Errorf("invalid-document: blank and non-blank cannot be combined with another condition")
			}
		}
	}
	return nil
}

func parseFilterColumn(raw []byte, rect Rect) FilterColumn {
	attrs := startAttrs(raw)
	id := attrInt(attrs, "colId", -1)
	fc := FilterColumn{Col: rect.C1 + id}
	unsupported := id < 0 || id > MaxColSpan
	keepRaw := func() FilterColumn {
		out := FilterColumn{Col: fc.Col, Raw: append([]byte(nil), raw...)}
		return out
	}
	for _, a := range attrs {
		if a.Name.Space != "" {
			unsupported = true
			continue
		}
		switch a.Name.Local {
		case "colId":
		case "hiddenButton":
			fc.HiddenButton = fc.HiddenButton || a.Value == "1" || a.Value == "true"
		case "showButton":
			if a.Value == "0" || a.Value == "false" {
				fc.HiddenButton = true
			}
		default:
			unsupported = true
		}
	}
	doc, err := splitDoc(raw)
	if err != nil || len(doc.children) > 1 {
		return keepRaw()
	}
	if unsupported {
		return keepRaw()
	}
	if len(doc.children) == 0 {
		return fc
	}
	ch := doc.children[0]
	sub, err := splitDoc(ch.raw)
	if err != nil {
		return keepRaw()
	}
	cattrs := startAttrs(ch.raw)
	switch ch.name {
	case "filters":
		for _, a := range cattrs {
			switch {
			case a.Name.Space == "" && a.Name.Local == "blank":
				fc.Blank = a.Value == "1" || a.Value == "true"
			default:
				return keepRaw()
			}
		}
		for _, it := range sub.children {
			if it.name != "filter" || len(fc.Values) >= MaxFilterValues {
				return keepRaw()
			}
			fa := startAttrs(it.raw)
			val, has := attr(fa, "val")
			if !has || len(fa) != 1 {
				return keepRaw()
			}
			fc.Values = append(fc.Values, val)
		}
		if !fc.Blank && len(fc.Values) == 0 {
			return keepRaw()
		}
	case "customFilters":
		for _, a := range cattrs {
			if a.Name.Space == "" && a.Name.Local == "and" {
				fc.And = a.Value == "1" || a.Value == "true"
				continue
			}
			return keepRaw()
		}
		if len(sub.children) == 0 || len(sub.children) > 2 {
			return keepRaw()
		}
		for _, it := range sub.children {
			if it.name != "customFilter" {
				return keepRaw()
			}
			fa := startAttrs(it.raw)
			for _, a := range fa {
				if a.Name.Space != "" || (a.Name.Local != "operator" && a.Name.Local != "val") {
					return keepRaw()
				}
			}
			op, _ := attr(fa, "operator")
			val, _ := attr(fa, "val")
			cd, ok := condFromFile(op, val)
			if !ok {
				return keepRaw()
			}
			fc.Conds = append(fc.Conds, cd)
		}
		if len(fc.Conds) == 2 && (fc.Conds[0].Op == CondBlank || fc.Conds[0].Op == CondNotBlank || fc.Conds[1].Op == CondBlank || fc.Conds[1].Op == CondNotBlank) {
			return keepRaw()
		}
	default:
		return keepRaw()
	}
	return fc
}

// MaxColSpan bounds a colId read from a file.
const MaxColSpan = 16383

func parseAutoFilter(raw []byte) (*AutoFilter, error) {
	doc, err := splitDoc(raw)
	if err != nil {
		return nil, err
	}
	attrs := startAttrs(doc.rootStart)
	ref, _ := attr(attrs, "ref")
	rect, ok := ParseRange(ref)
	if !ok {
		return nil, unsupportedf("the auto filter has no readable range")
	}
	af := &AutoFilter{Range: rect}
	for _, a := range attrs {
		if a.Name.Local == "ref" && a.Name.Space == "" {
			continue
		}
		af.rootAttrs = append(af.rootAttrs, rawAttrString(a))
	}
	for _, ch := range doc.children {
		if ch.name == "filterColumn" {
			af.Columns = append(af.Columns, parseFilterColumn(ch.raw, rect))
		} else {
			af.extra = append(af.extra, &rawChild{name: ch.name, raw: append([]byte(nil), ch.raw...)})
		}
	}
	sort.SliceStable(af.Columns, func(i, j int) bool { return af.Columns[i].Col < af.Columns[j].Col })
	return af, nil
}

var colIDRe = regexp.MustCompile(`\scolId="\d+"`)

func (af *AutoFilter) bytes() ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("<autoFilter ref=\"" + RangeString(af.Range) + "\"")
	for _, a := range af.rootAttrs {
		b.WriteString(a)
	}
	var body bytes.Buffer
	cols := append([]FilterColumn(nil), af.Columns...)
	sort.SliceStable(cols, func(i, j int) bool { return cols[i].Col < cols[j].Col })
	for _, c := range cols {
		id := c.Col - af.Range.C1
		if id < 0 || c.Col > af.Range.C2 {
			continue // outside the range: the criterion cannot apply
		}
		if c.Raw != nil {
			body.Write(colIDRe.ReplaceAllLiteral(c.Raw, []byte(" colId=\""+strconv.Itoa(id)+"\"")))
			continue
		}
		if !c.Active() && !c.HiddenButton {
			continue
		}
		body.WriteString("<filterColumn colId=\"" + strconv.Itoa(id) + "\"")
		if c.HiddenButton {
			body.WriteString(" hiddenButton=\"1\"")
		}
		switch {
		case len(c.Conds) == 1 && c.Conds[0].Op == CondBlank:
			body.WriteString("><filters blank=\"1\"/></filterColumn>")
		case len(c.Conds) > 0:
			body.WriteString("><customFilters")
			if c.And && len(c.Conds) > 1 {
				body.WriteString(" and=\"1\"")
			}
			body.WriteString(">")
			for _, cd := range c.Conds {
				op, val, err := condToFile(cd)
				if err != nil {
					return nil, err
				}
				body.WriteString("<customFilter")
				if op != "" {
					body.WriteString(" operator=\"" + op + "\"")
				}
				body.WriteString(" val=\"" + escAttr(val) + "\"/>")
			}
			body.WriteString("</customFilters></filterColumn>")
		case c.Active():
			body.WriteString("><filters")
			if c.Blank {
				body.WriteString(" blank=\"1\"")
			}
			if len(c.Values) == 0 {
				body.WriteString("/></filterColumn>")
				break
			}
			body.WriteString(">")
			for _, v := range c.Values {
				body.WriteString("<filter val=\"" + escAttr(v) + "\"/>")
			}
			body.WriteString("</filters></filterColumn>")
		default:
			body.WriteString("/>")
		}
	}
	for _, e := range af.extra {
		body.Write(e.raw)
	}
	if body.Len() == 0 {
		b.WriteString("/>")
		return b.Bytes(), nil
	}
	b.WriteString(">")
	b.Write(body.Bytes())
	b.WriteString("</autoFilter>")
	return b.Bytes(), nil
}

// AutoFilter reads the auto filter of the sheet (nil if there is none). A filter the editor cannot
// read gives an UnsupportedError.
func (s *Sheet) AutoFilter() (*AutoFilter, error) {
	if s.doc == nil {
		return nil, nil
	}
	c := s.doc.child("autoFilter")
	if c == nil {
		return nil, nil
	}
	return parseAutoFilter(c.raw)
}

// AutoFilterRaw returns the XML of the auto filter without copying it (nil if there is none). The
// bytes are replaced, never changed in place; the caller must not modify them.
func (s *Sheet) AutoFilterRaw() []byte {
	if s.doc == nil {
		return nil
	}
	if c := s.doc.child("autoFilter"); c != nil {
		return c.raw
	}
	return nil
}

// SetAutoFilter stores the auto filter of the sheet; nil removes it. The other children of the
// sheet part are not touched.
func (s *Sheet) SetAutoFilter(af *AutoFilter) error {
	if s.doc == nil {
		return invalidDoc("the sheet has no part to hold the auto filter")
	}
	if af == nil {
		s.doc.set("autoFilter", nil, sheetRank)
		s.Dirty = true
		return nil
	}
	raw, err := af.bytes()
	if err != nil {
		return err
	}
	s.doc.set("autoFilter", raw, sheetRank)
	s.Dirty = true
	return nil
}

// RawChild returns the XML of a child of the sheet part that the model keeps raw and that commands can
// change: "sheetPr" and "autoFilter" (nil if absent). It is the unit of the undo snapshot.
func (s *Sheet) RawChild(name string) []byte {
	if s.doc == nil || (name != "sheetPr" && name != "autoFilter") {
		return nil
	}
	if c := s.doc.child(name); c != nil {
		return append([]byte(nil), c.raw...)
	}
	return nil
}

// SetRawChild restores what RawChild returned (nil removes the child).
func (s *Sheet) SetRawChild(name string, raw []byte) {
	if s.doc == nil || (name != "sheetPr" && name != "autoFilter") {
		return
	}
	if raw != nil {
		raw = append([]byte(nil), raw...)
	}
	s.doc.set(name, raw, sheetRank)
	s.Dirty = true
}

var sheetPrRank = map[string]int{"tabColor": 1, "outlinePr": 2, "pageSetUpPr": 3}

// TabColor is the color of the sheet tab as "RRGGBB"; "" if there is none or it is a theme or
// indexed color (kept as it is).
func (s *Sheet) TabColor() string {
	if s.doc == nil {
		return ""
	}
	c := s.doc.child("sheetPr")
	if c == nil {
		return ""
	}
	sub, err := splitDoc(c.raw)
	if err != nil {
		return ""
	}
	for _, ch := range sub.children {
		if ch.name != "tabColor" {
			continue
		}
		rgb, _ := attr(startAttrs(ch.raw), "rgb")
		if len(rgb) == 8 {
			rgb = rgb[2:]
		}
		if len(rgb) == 6 {
			if _, err := strconv.ParseUint(rgb, 16, 32); err == nil {
				return strings.ToUpper(rgb)
			}
		}
	}
	return ""
}

// SetTabColor sets the color of the sheet tab ("#rrggbb" or "rrggbb"); "" removes it.
func (s *Sheet) SetTabColor(hex string) error {
	if s.doc == nil {
		return invalidDoc("the sheet has no part to hold the tab color")
	}
	hex = strings.TrimPrefix(hex, "#")
	var tab []byte
	if hex != "" {
		if RGBColor(hex) == nil {
			return invalidDoc("bad color %q", hex)
		}
		tab = []byte("<tabColor rgb=\"FF" + strings.ToUpper(hex) + "\"/>")
	}
	c := s.doc.child("sheetPr")
	if c == nil {
		if tab != nil {
			s.doc.set("sheetPr", append(append([]byte("<sheetPr>"), tab...), []byte("</sheetPr>")...), sheetRank)
		}
		s.Dirty = true
		return nil
	}
	sub, err := splitDoc(c.raw)
	if err != nil {
		return err
	}
	sub.set("tabColor", tab, sheetPrRank)
	c.raw = sub.bytes()
	s.Dirty = true
	return nil
}

// CheckCellMove reports whether the cells of a range can be moved or removed (sort, remove duplicates)
// without leaving what the model does not understand pointing at the wrong cells: notes and pivot
// tables are anchored to cells.
func (wb *Workbook) CheckCellMove(s *Sheet) error {
	switch {
	case s.hasComments:
		return unsupportedf("the sheet %q has comments or notes anchored to its cells: do it in the system application", s.Name)
	case s.hasPivot:
		return unsupportedf("the sheet %q has a pivot table: do it in the system application", s.Name)
	}
	return nil
}

// TableRanges lists the ranges of the tables of a sheet.
func (wb *Workbook) TableRanges(s *Sheet) []Rect {
	var out []Rect
	for _, tp := range s.tableParts {
		if r, ok := tableRange(wb.tableData(tp)); ok {
			out = append(out, r)
		}
	}
	return out
}

// FilterNameFor is the text of the hidden defined name "_xlnm._FilterDatabase" of a sheet.
func FilterNameFor(sheet string, r Rect) string {
	abs := func(row, col int) string { return "$" + formula.ColName(col) + "$" + strconv.Itoa(row+1) }
	return formula.QuoteSheet(sheet) + "!" + abs(r.R1, r.C1) + ":" + abs(r.R2, r.C2)
}

func shiftSpan(lo, hi, at, count int) (int, int, bool) {
	if count > 0 {
		if lo >= at {
			lo += count
		}
		if hi >= at {
			hi += count
		}
		return lo, hi, true
	}
	n := -count
	end := at + n
	if lo >= at && hi < end {
		return 0, 0, false
	}
	switch {
	case lo >= end:
		lo -= n
	case lo >= at:
		lo = at
	}
	switch {
	case hi >= end:
		hi -= n
	case hi >= at:
		hi = at - 1
	}
	return lo, hi, lo <= hi
}

// adjustAutoFilter rewrites an auto filter after rows or columns were inserted or deleted: the range
// follows, the criteria follow their columns, those of deleted columns go. ok is false if the filter
// is gone (its range was deleted).
func adjustAutoFilter(raw []byte, e formula.Edit, refFn func(string) string, fFn func(string) string) ([]byte, bool) {
	af, err := parseAutoFilter(raw)
	if err != nil {
		out := rewriteRefs(raw, refFn, fFn)
		return out, !emptyRefRe.Match(out)
	}
	nr := refFn(RangeString(af.Range))
	rect, ok := ParseRange(nr)
	if nr == "" || !ok {
		return nil, false
	}
	var cols []FilterColumn
	for _, c := range af.Columns {
		if e.Cols {
			lo, _, keep := shiftSpan(c.Col, c.Col, e.At, e.Count)
			if !keep {
				continue
			}
			c.Col = lo
		}
		if c.Col < rect.C1 || c.Col > rect.C2 {
			continue
		}
		cols = append(cols, c)
	}
	af.Columns, af.Range = cols, rect
	for _, x := range af.extra {
		x.raw = rewriteRefs(x.raw, refFn, fFn)
	}
	out, err := af.bytes()
	if err != nil {
		return raw, true
	}
	return out, true
}

var emptyRefRe = regexp.MustCompile(`\s(?:sqref|ref)=["']["']`)

var tabSelectedRe = regexp.MustCompile(`\stabSelected="(?:1|true)"`)
var activeTabRe = regexp.MustCompile(`(\s(?:activeTab|firstSheet)=")(\d+)(")`)

// visibleTabs makes activeTab and firstSheet of bookViews point at a visible sheet: a hidden sheet
// cannot be the active one.
func (wb *Workbook) visibleTabs(raw []byte) []byte {
	first := 0
	for i, sh := range wb.Sheets {
		if sh.State == "" {
			first = i
			break
		}
	}
	return activeTabRe.ReplaceAllFunc(raw, func(m []byte) []byte {
		sm := activeTabRe.FindSubmatch(m)
		n, err := strconv.Atoi(string(sm[2]))
		if err != nil || n < 0 || n >= len(wb.Sheets) || wb.Sheets[n].State == "" {
			return m
		}
		return []byte(string(sm[1]) + strconv.Itoa(first) + string(sm[3]))
	})
}
