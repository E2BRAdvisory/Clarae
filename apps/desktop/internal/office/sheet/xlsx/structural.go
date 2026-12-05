package xlsx

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"clarae/apps/desktop/internal/office/sheet/formula"
)

func unsupportedf(format string, a ...any) error {
	return &UnsupportedError{Reason: fmt.Sprintf(format, a...)}
}

// ProtectedParts lists the kinds of part under xl/ that name sheets or cells in a way the editor
// cannot keep up to date when a sheet is renamed or deleted.
func (wb *Workbook) referencesSheetName(name string) bool {
	quoted := []byte(formula.QuoteSheet(name) + "!")
	plain := []byte(name + "!")
	for _, part := range wb.chartPartsText() {
		low := bytes.ToLower(part)
		if bytes.Contains(low, bytes.ToLower(quoted)) || bytes.Contains(low, bytes.ToLower(plain)) {
			return true
		}
	}
	if wb.pivotsReadSheet(name) {
		return true
	}
	for _, p := range wb.pkg.Names() {
		lp := strings.ToLower(p)
		isRelevant := (strings.HasPrefix(lp, "xl/charts/") || strings.HasPrefix(lp, "xl/pivottables/") || strings.HasPrefix(lp, "xl/pivotcache/") ||
			strings.HasPrefix(lp, "xl/drawings/") || strings.HasPrefix(lp, "xl/slicers") || strings.HasPrefix(lp, "xl/timelines")) && strings.HasSuffix(lp, ".xml")
		if !isRelevant {
			continue
		}
		data, ok := wb.pkg.Part(p)
		if !ok {
			continue
		}
		low := bytes.ToLower(data)
		if strings.Contains(lp, "pivot") {
			// the pivots the model reads are checked by their source (below); a part it does not read
			// may cite any sheet
			if !wb.pivotsLoaded || !wb.pivotPartModeled(p) {
				return true
			}
			continue
		}
		if bytes.Contains(low, bytes.ToLower(quoted)) || bytes.Contains(low, bytes.ToLower(plain)) {
			return true
		}
	}
	return false
}

// CheckSheetOp reports whether a sheet can be renamed or deleted without leaving charts, pivot
// tables or slicers pointing at a name that is gone.
func (wb *Workbook) CheckSheetOp(s *Sheet, what string) error {
	if len(wb.PivotsOnSheet(s.Name)) > 0 && strings.Contains(what, "delet") {
		return unsupportedf("%s: the sheet %q holds a pivot table; delete the pivot table first", what, s.Name)
	}
	if wb.referencesSheetName(s.Name) {
		return unsupportedf("%s: charts, pivot tables or slicers refer to the sheet %q; do it in the system application", what, s.Name)
	}
	return nil
}

func tableRange(data []byte) (Rect, bool) {
	ref, _ := attr(startAttrs(data), "ref")
	return ParseRange(ref)
}

// CheckStructural reports whether rows or columns can be inserted or deleted (count < 0) on the
// sheet without breaking what the model does not understand: drawings, comments, pivot tables,
// page breaks, extension lists with ranges, and tables that the change would cut.
func (wb *Workbook) CheckStructural(s *Sheet, cols bool, at, count int) error {
	what := "rows"
	if cols {
		what = "columns"
	}
	switch {
	case s.hasDrawing:
		return unsupportedf("the sheet %q has drawings, charts or images anchored to cells: change %s in the system application", s.Name, what)
	case s.hasComments:
		return unsupportedf("the sheet %q has comments or notes: change %s in the system application", s.Name, what)
	case s.hasPivot:
		return unsupportedf("the sheet %q has a pivot table: change %s in the system application", s.Name, what)
	case wb.pivotsReadSheet(s.Name):
		return unsupportedf("the sheet %q is the source of a pivot table: change %s in the system application", s.Name, what)
	case s.hasExtRefs:
		return unsupportedf("the sheet %q has conditional formatting, validation or sparklines in an extension list that cannot be moved: change %s in the system application", s.Name, what)
	case cols && s.hasBreaksCols, !cols && s.hasBreaksRows:
		return unsupportedf("the sheet %q has page breaks: change %s in the system application", s.Name, what)
	}
	if wb.referencesSheetName(s.Name) {
		return unsupportedf("charts or slicers refer to the sheet %q: change %s in the system application", s.Name, what)
	}
	if ext := s.rawFirst("extLst"); len(ext) > 0 && count < 0 {
		refFn, fFn := editFns(formula.Edit{Sheet: s.Name, Cols: cols, At: at, Count: count})
		if _, emptied := rewriteExt(ext, refFn, fFn); emptied {
			return unsupportedf("the sheet %q has a conditional formatting rule, validation or sparkline of the extension list on the %s to delete: do it in the system application", s.Name, what)
		}
	}
	end := at + abs(count) - 1
	for _, tp := range s.tableParts {
		data := wb.tableData(tp)
		r, ok := tableRange(data)
		if !ok {
			return unsupportedf("a table of the sheet %q has no readable range", s.Name)
		}
		lo, hi := r.R1, r.R2
		if cols {
			lo, hi = r.C1, r.C2
		}
		if count > 0 {
			if cols && at > lo && at <= hi {
				return unsupportedf("columns cannot be inserted inside a table of the sheet %q: do it in the system application", s.Name)
			}
			continue
		}
		if cols && at <= hi && end >= lo {
			return unsupportedf("columns of a table of the sheet %q cannot be deleted: do it in the system application", s.Name)
		}
		if !cols && at <= r.R1 && end >= r.R1 {
			return unsupportedf("the header row of a table of the sheet %q cannot be deleted: do it in the system application", s.Name)
		}
	}
	return nil
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (wb *Workbook) tableData(part string) []byte {
	if d, ok := wb.tables[part]; ok {
		return d
	}
	d, _ := wb.pkg.Part(part)
	return d
}

var itemContainers = map[string]bool{"dataValidations": true, "hyperlinks": true, "ignoredErrors": true, "protectedRanges": true}
var countAttr = regexp.MustCompile(`\scount="\d+"`)

// AdjustRaw rewrites the ranges and formulas of the raw parts of the sheet after a structural change:
// conditional formatting, data validation, hyperlinks, the auto filter, ignored errors, protected
// ranges and the tables. Items that point at deleted cells are dropped.
// editFns returns the functions that rewrite a range list (an sqref) and the text of a formula after a
// structural edit.
func editFns(e formula.Edit) (refFn func(string) string, fFn func(string) string) {
	refFn = func(list string) string {
		var out []string
		for _, tok := range strings.Fields(list) {
			n, err := formula.Parse(tok)
			if err != nil {
				out = append(out, tok)
				continue
			}
			r, ok := formula.ApplyEdit(n, e.Sheet, e).(*formula.Ref)
			if !ok {
				continue // #REF!: the range is gone
			}
			out = append(out, formula.Print(r, formula.PrintOptions{}))
		}
		return strings.Join(out, " ")
	}
	fFn = func(text string) string {
		n, err := formula.Parse(text)
		if err != nil {
			return text
		}
		return formula.Print(formula.ApplyEdit(n, e.Sheet, e), formula.PrintOptions{File: true})
	}
	return refFn, fFn
}

var (
	extSqrefRe = regexp.MustCompile(`(<(?:\w+:)?sqref>)([^<]*)(</)`)
	extFRe     = regexp.MustCompile(`(<(?:\w+:)?f>)([^<]*)(</)`)
	// the containers of those elements: they name no cell themselves (sparklineGroups holds the groups)
	extWrapperRe = regexp.MustCompile(`</?(?:\w+:)?(?:sparklineGroups|conditionalFormattings|dataValidations)\b[^>]*>`)
	// the extension elements whose ranges and formulas the editor knows how to move
	extKnownRe = regexp.MustCompile(`(?s)<(?:\w+:)?(?:conditionalFormatting|dataValidation|sparklineGroup)\b.*?</(?:\w+:)?(?:conditionalFormatting|dataValidation|sparklineGroup)>`)
)

// extRefsUnmovable tells whether an extension list names cells in a way other than the x14 conditional
// formatting, data validation and sparklines, whose xm:sqref and xm:f are rewritten by structural edits.
func extRefsUnmovable(raw []byte) bool {
	rest := extKnownRe.ReplaceAll(raw, nil)
	rest = extWrapperRe.ReplaceAll(rest, nil)
	s := string(rest)
	return strings.Contains(s, "sqref>") || strings.Contains(s, ":f>") || strings.Contains(s, "sparkline")
}

// rewriteExt rewrites the xm:sqref and xm:f of an extension list; emptied tells whether a range list
// lost all its ranges (the item it belongs to would name no cell).
func rewriteExt(raw []byte, refFn, fFn func(string) string) (out []byte, emptied bool) {
	out = extSqrefRe.ReplaceAllFunc(raw, func(m []byte) []byte {
		sm := extSqrefRe.FindSubmatch(m)
		list := refFn(unescText(string(sm[2])))
		if strings.TrimSpace(list) == "" && strings.TrimSpace(unescText(string(sm[2]))) != "" {
			emptied = true
			return m
		}
		return []byte(string(sm[1]) + escText(list) + string(sm[3]))
	})
	out = extFRe.ReplaceAllFunc(out, func(m []byte) []byte {
		sm := extFRe.FindSubmatch(m)
		return []byte(string(sm[1]) + escText(fFn(unescText(string(sm[2])))) + string(sm[3]))
	})
	return out, emptied
}

func (wb *Workbook) AdjustRaw(s *Sheet, e formula.Edit) {
	refFn, fFn := editFns(e)
	emptyRef := regexp.MustCompile(`\s(?:sqref|ref)=["']["']`)
	var kept []*rawChild
	for _, ch := range s.doc.children {
		switch ch.name {
		case "extLst":
			raw, _ := rewriteExt(ch.raw, refFn, fFn)
			kept = append(kept, &rawChild{name: ch.name, raw: raw})
			continue
		case "sheetData", "cols", "mergeCells", "sheetViews", "sheetFormatPr", "dimension", "drawing", "legacyDrawing", "tableParts":
			kept = append(kept, ch)
			continue
		}
		if itemContainers[ch.name] {
			sub, err := splitDoc(ch.raw)
			if err != nil {
				kept = append(kept, ch)
				continue
			}
			var items []*rawChild
			for _, it := range sub.children {
				raw := rewriteRefs(it.raw, refFn, fFn)
				if emptyRef.Match(raw) {
					continue
				}
				items = append(items, &rawChild{name: it.name, raw: raw})
			}
			if len(items) == 0 {
				continue
			}
			sub.children = items
			if countAttr.Match(sub.rootStart) {
				sub.rootStart = countAttr.ReplaceAll(sub.rootStart, []byte(fmt.Sprintf(" count=\"%d\"", len(items))))
			}
			ch = &rawChild{name: ch.name, raw: sub.bytes()}
			kept = append(kept, ch)
			continue
		}
		if ch.name == "autoFilter" {
			if raw, ok := adjustAutoFilter(ch.raw, e, refFn, fFn); ok {
				kept = append(kept, &rawChild{name: ch.name, raw: raw})
			}
			continue
		}
		raw := rewriteRefs(ch.raw, refFn, fFn)
		if emptyRef.Match(raw) && (ch.name == "conditionalFormatting" || ch.name == "sortState") {
			continue
		}
		kept = append(kept, &rawChild{name: ch.name, raw: raw})
	}
	s.doc.children = kept
	if wb.tables == nil {
		wb.tables = map[string][]byte{}
	}
	for _, tp := range s.tableParts {
		data := wb.tableData(tp)
		wb.tables[tp] = rewriteRefs(data, refFn, nil)
	}
	s.Dirty = true
}

var locationAttr = regexp.MustCompile(`(\slocation=)(["'])([^"']*)(["'])`)

// RewriteRaw applies fFn to the formulas kept as raw XML (conditional formatting, data validation) of
// every sheet and locFn to the location of the hyperlinks (a sheet name change or a deleted sheet).
func (wb *Workbook) RewriteRaw(fFn func(string) string, locFn func(string) string) {
	for _, s := range wb.Sheets {
		if s.doc == nil {
			continue
		}
		for _, ch := range s.doc.children {
			switch ch.name {
			case "sheetData", "cols", "mergeCells", "sheetViews", "sheetFormatPr", "dimension", "drawing", "legacyDrawing", "tableParts":
				continue
			}
			raw := rewriteRefs(ch.raw, nil, fFn)
			if locFn != nil {
				raw = locationAttr.ReplaceAllFunc(raw, func(m []byte) []byte {
					sm := locationAttr.FindSubmatch(m)
					return []byte(string(sm[1]) + string(sm[2]) + locFn(string(sm[3])) + string(sm[4]))
				})
			}
			if !bytes.Equal(raw, ch.raw) {
				ch.raw = raw
				s.Dirty = true
			}
		}
	}
}
