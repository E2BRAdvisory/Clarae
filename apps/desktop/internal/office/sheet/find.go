package sheet

import (
	"fmt"
	"regexp"
	"sort"
	"unicode/utf8"

	"clarae/apps/desktop/internal/office/sheet/calc"
	"clarae/apps/desktop/internal/office/sheet/formula"
	"clarae/apps/desktop/internal/office/sheet/numfmt"
	"clarae/apps/desktop/internal/office/sheet/xlsx"
)

// FindQuery says what Find and the replace command look for.
//
// A plain search finds the text anywhere in the displayed text of the cells, ignoring case unless
// MatchCase is set; Regex reads Text as a regular expression (RE2 syntax, so it never takes more than
// linear time). WholeWord makes the whole cell content (not a word of it) match, as "match entire cell
// contents" does in a spreadsheet application. Find looks in what a cell displays, and in what editing a
// constant would show (the stored number); replace changes constants only in the latter (so a number
// format never takes part) and counts in Skipped the cells that match only as displayed. The results
// of formulas are searched by what they display; with InFormulas the formula cells are searched by the text of the formula
// (without the leading "=") instead. Sheet names the sheet to search ("" is the first visible one) and
// All every visible sheet; Range limits a search of one sheet to a block of cells. In a replacement
// with Regex, $1 or ${name} stand for a group (write ${1}x, not $1x: Go reads the longest name).
type FindQuery struct {
	Text       string `json:"text"`
	MatchCase  bool   `json:"matchCase,omitempty"`
	WholeWord  bool   `json:"wholeWord,omitempty"`
	Regex      bool   `json:"regex,omitempty"`
	InFormulas bool   `json:"inFormulas,omitempty"`
	Sheet      string `json:"sheet,omitempty"`
	All        bool   `json:"all,omitempty"`
	Range      *Range `json:"range,omitempty"`
	// Limit caps the answer of Find (default and maximum MaxFindResults).
	Limit int `json:"limit,omitempty"`
}

// MaxFindResults caps the cells Find lists.
const MaxFindResults = 100_000

// CellRef is a cell that matched.
type CellRef struct {
	Sheet string `json:"sheet"`
	Row   int    `json:"row"`
	Col   int    `json:"col"`
	Text  string `json:"text"` // what the cell displays
	// Formula is set for a cell whose content is a formula or the part of an array or spill range:
	// replace changes it only with InFormulas, and never inside an array.
	Formula bool `json:"formula,omitempty"`
}

const maxFindPattern = 1000

func compileFind(q FindQuery) (*regexp.Regexp, error) {
	if q.Text == "" {
		return nil, fmt.Errorf("invalid-document: nothing to look for")
	}
	if len(q.Text) > maxFindPattern {
		return nil, fmt.Errorf("too-large: the text to look for is longer than %d bytes", maxFindPattern)
	}
	pat := q.Text
	if !q.Regex {
		pat = regexp.QuoteMeta(pat)
	}
	if q.WholeWord {
		pat = "^(?:" + pat + ")$"
	}
	flags := "(?s)"
	if !q.MatchCase {
		flags = "(?is)"
	}
	re, err := regexp.Compile(flags + pat)
	if err != nil {
		return nil, fmt.Errorf("invalid-document: the regular expression is not valid: %w", err)
	}
	return re, nil
}

// findSheets are the sheets a query covers.
func (s *Session) findSheets(q FindQuery) ([]*xlsx.Sheet, error) {
	if q.All {
		var out []*xlsx.Sheet
		for _, sh := range s.wb.Sheets {
			if sh.State == "" {
				out = append(out, sh)
			}
		}
		return out, nil
	}
	sh, err := s.sheetNamed(q.Sheet)
	if err != nil {
		return nil, err
	}
	return []*xlsx.Sheet{sh}, nil
}

// rawText is what editing the cell would show for a constant: the text of a text cell, the number in
// General format (a date as displayed), the logical or error as typed. It is what replace changes, so
// that the number format never takes part: 3.14159 shown as 3.14 is replaced in "3.14159".
func (s *Session) rawText(c xlsx.Cell, row, col int) string {
	switch c.V.K {
	case calc.Empty:
		return ""
	case calc.Str:
		return c.V.S
	case calc.Num:
		if s.wb.Styles.Format(c.S, s.loc).IsDate() {
			return s.render(row, col, c).Text
		}
		return numfmt.General(c.V.N, s.loc)
	}
	return c.V.Display(s.loc)
}

// searchText is the text a query compares for a cell: "" when there is nothing to search.
func (s *Session) searchText(c xlsx.Cell, row, col int, inFormulas bool) string {
	if c.F != nil && inFormulas {
		if c.F.Node != nil {
			return formula.Print(c.F.Node, formula.PrintOptions{})
		}
		return c.F.Text
	}
	if c.V.K == calc.Empty {
		return ""
	}
	return s.render(row, col, c).Text
}

// sortedKeys lists the keys of the cells of a sheet in reading order (rows, then columns), limited to
// a block if one is given.
func sortedKeys(sh *xlsx.Sheet, in *Range) []uint64 {
	keys := make([]uint64, 0, len(sh.Cells))
	for k := range sh.Cells {
		if in != nil {
			r, c := xlsx.Unkey(k)
			if r < in.R1 || r > in.R2 || c < in.C1 || c > in.C2 {
				continue
			}
		}
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	return keys
}

// Find lists the cells that match, in reading order: the sheets in workbook order, the rows, then the
// columns.
func (s *Session) Find(q FindQuery) ([]CellRef, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return nil, err
	}
	re, err := compileFind(q)
	if err != nil {
		return nil, err
	}
	sheets, err := s.findSheets(q)
	if err != nil {
		return nil, err
	}
	limit := q.Limit
	if limit <= 0 || limit > MaxFindResults {
		limit = MaxFindResults
	}
	out := []CellRef{}
	for _, sh := range sheets {
		for _, k := range sortedKeys(sh, q.Range) {
			c := sh.Cells[k]
			row, col := xlsx.Unkey(k)
			txt := s.searchText(c, row, col, q.InFormulas)
			hit := txt != "" && re.MatchString(txt)
			if !hit && c.F == nil && c.V.K != calc.Str && c.V.K != calc.Empty {
				// a constant is also found by what replace would change (the stored number)
				hit = re.MatchString(s.rawText(c, row, col))
			}
			if !hit {
				continue
			}
			out = append(out, CellRef{Sheet: sh.Name, Row: row, Col: col, Text: s.render(row, col, c).Text, Formula: c.F != nil || c.Flags&xlsx.FlagSpilled != 0})
			if len(out) >= limit {
				return out, nil
			}
		}
	}
	return out, nil
}

// maxCellRunes is the longest text a cell holds.
const maxCellRunes = 32767

// opReplace replaces the text found by op.Find with op.With in the constant cells and, with InFormulas,
// in the formulas too (by their text). A constant keeps its kind: a text stays text, a number
// is read again from the new text (the way typing it would). The parts of an array formula or of a
// spill range, results that do not parse as a formula and texts that are too long are left alone and
// counted in Skipped. The whole command is one undo step, like every command.
func (s *Session) opReplace(op Op, rep *report, pend *pending) error {
	if op.Find == nil {
		return fmt.Errorf("invalid-document: replace needs a query")
	}
	q := *op.Find
	if q.Sheet == "" {
		q.Sheet = op.Sheet
	}
	if op.Range != nil {
		q.Range = op.Range
	}
	re, err := compileFind(q)
	if err != nil {
		return err
	}
	sheets, err := s.findSheets(q)
	if err != nil {
		return err
	}
	apply := func(src string) string {
		if q.Regex {
			return re.ReplaceAllString(src, op.With)
		}
		return re.ReplaceAllLiteralString(src, op.With)
	}
	for _, sh := range sheets {
		for _, k := range sortedKeys(sh, q.Range) {
			c := sh.Cells[k]
			row, col := xlsx.Unkey(k)
			isFormula := c.F != nil
			if isFormula && !q.InFormulas {
				continue // the formulas are changed only when asked
			}
			txt := s.searchText(c, row, col, q.InFormulas)
			if !isFormula {
				// Constants are replaced in what editing them shows, not in the formatted text. A cell
				// that only matches as displayed (a unit in the number format, rounding) is left alone
				// and counted.
				raw := s.rawText(c, row, col)
				if raw == "" || !re.MatchString(raw) {
					if txt != "" && re.MatchString(txt) {
						rep.skipped++
					}
					continue
				}
				txt = raw
			} else if txt == "" || !re.MatchString(txt) {
				continue
			}
			if c.Flags&xlsx.FlagSpilled != 0 || (c.F != nil && c.F.Array != nil) || s.inMergeTail(sh, row, col) {
				rep.skipped++
				continue
			}
			next := apply(txt)
			if next == txt {
				continue
			}
			if utf8.RuneCountInString(next) > maxCellRunes {
				rep.skipped++
				continue
			}
			var nc xlsx.Cell
			if isFormula {
				node, err := formula.Parse(next)
				if err != nil || next == "" {
					rep.skipped++
					continue
				}
				nc = xlsx.Cell{S: c.S, F: &xlsx.Formula{Node: node, Text: formula.Print(node, formula.PrintOptions{File: true})}, Flags: xlsx.FlagNeedCalc}
			} else {
				nc = s.typedCell(c, next, c.V.K == calc.Str)
				if c.V.K != calc.Str && nc.V.K != c.V.K {
					// A number that is not a number any more (or a logical, an error) keeps its value:
					// turning it into text would be a change of kind nobody typed.
					rep.skipped++
					continue
				}
			}
			id := s.cellID(sh, k)
			s.touchCell(sh, k)
			if nc.IsEmpty() {
				delete(sh.Cells, k)
			} else {
				sh.Cells[k] = nc
			}
			s.register(sh, row, col, nc)
			sh.Dirty = true
			rep.mark(sh, row, col)
			if nc.F != nil {
				pend.roots = append(pend.roots, id)
			}
			pend.changed = append(pend.changed, id)
			rep.count++
		}
	}
	return nil
}
