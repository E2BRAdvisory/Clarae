package sheet

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"clarae/apps/desktop/internal/office/sheet/calc"
	"clarae/apps/desktop/internal/office/sheet/formula"
	"clarae/apps/desktop/internal/office/sheet/xlsx"
)

// ValidationDTO is a data validation rule (ECMA-376 §18.3.1.32). Type is "none" (only the input message),
// "list", "whole", "decimal", "date", "time", "textLength" or "custom"; Operator is one of between (the
// default), notBetween, equal, notEqual, greaterThan, lessThan, greaterThanOrEqual, lessThanOrEqual.
//
// A list takes its items from Values (a literal list: the items cannot contain a comma and the whole
// list has at most 255 characters) or from Formula1 (a range such as Sheet1!$A$1:$A$9, a name, or a
// formula that gives a row or a column). The other formulas are the bounds (Formula1, and Formula2 for
// between and notBetween) or, for custom, the rule itself (true allows the value). Formulas are
// written without "=" and relative references are relative to the first cell of the range.
type ValidationDTO struct {
	Ranges   []Range  `json:"ranges,omitempty"` // set when read; the target of the command is Op.Range
	Type     string   `json:"type"`
	Operator string   `json:"operator,omitempty"`
	Formula1 string   `json:"formula1,omitempty"`
	Formula2 string   `json:"formula2,omitempty"`
	Values   []string `json:"values,omitempty"` // the items of a literal list (also accepted as input)

	IgnoreBlank bool  `json:"ignoreBlank"`
	Dropdown    *bool `json:"dropdown,omitempty"` // list: show the arrow (the default when omitted)

	ShowInput    bool   `json:"showInput"`
	InputTitle   string `json:"inputTitle,omitempty"`
	InputMessage string `json:"inputMessage,omitempty"`

	ShowError    bool   `json:"showError"`
	ErrorStyle   string `json:"errorStyle,omitempty"` // stop (default), warning, information
	ErrorTitle   string `json:"errorTitle,omitempty"`
	ErrorMessage string `json:"errorMessage,omitempty"`
}

// ValidationChoices is the drop-down list of a cell.
type ValidationChoices struct {
	Items []string `json:"items"`
	// Dropdown is false when the rule asks for no arrow; the list is still given (the editor may offer it).
	Dropdown  bool `json:"dropdown"`
	Truncated bool `json:"truncated,omitempty"`
}

// CheckResult is the verdict of CheckValue. When OK is false the interface shows Title and Message with
// the buttons of Style: "stop" refuses the value, "warning" and "information" ask or tell and let it in.
type CheckResult struct {
	OK      bool   `json:"ok"`
	Style   string `json:"style,omitempty"`
	Title   string `json:"title,omitempty"`
	Message string `json:"message,omitempty"`
}

// CellPos is a cell.
type CellPos struct {
	R int `json:"r"`
	C int `json:"c"`
}

const (
	maxListItems   = 10_000
	maxListLiteral = 255
	defaultInvalid = "This value does not match the data validation rules defined for this cell."
)

func boolPtr(b bool) *bool { return &b }

func validationDTO(v xlsx.Validation) *ValidationDTO {
	d := &ValidationDTO{Type: v.Type, Operator: v.Operator, Formula1: v.Formula1, Formula2: v.Formula2, IgnoreBlank: v.AllowBlank,
		ShowInput: v.ShowInputMessage, InputTitle: v.PromptTitle, InputMessage: v.Prompt,
		ShowError: v.ShowErrorMessage, ErrorStyle: v.ErrorStyle, ErrorTitle: v.ErrorTitle, ErrorMessage: v.Error}
	if d.Type == "" {
		d.Type = "none"
	}
	if d.Operator == "" && d.Type != "list" && d.Type != "custom" && d.Type != "none" {
		d.Operator = "between"
	}
	if d.ErrorStyle == "" {
		d.ErrorStyle = "stop"
	}
	if d.Type == "list" {
		d.Dropdown = boolPtr(!v.HideDropDown)
		if items, ok := literalList(v.Formula1); ok {
			d.Values = items
		}
	}
	for _, r := range v.Ranges {
		d.Ranges = append(d.Ranges, fromRect(r))
	}
	return d
}

// literalList reads the items of a list written as a text: "Yes,No".
func literalList(f1 string) ([]string, bool) {
	t := strings.TrimSpace(f1)
	if len(t) < 2 || t[0] != '"' || t[len(t)-1] != '"' {
		return nil, false
	}
	n, err := formula.Parse(t)
	if err != nil {
		return nil, false
	}
	str, ok := n.(*formula.String)
	if !ok {
		return nil, false
	}
	var items []string
	for _, it := range strings.Split(str.V, ",") {
		items = append(items, strings.TrimSpace(it))
	}
	return items, true
}

func canonicalFormula(text string) (string, error) {
	t := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), "="))
	n, err := formula.Parse(t)
	if err != nil {
		return "", fmt.Errorf("invalid-document: validation formula: %w", err)
	}
	return formula.Print(n, formula.PrintOptions{File: true}), nil
}

func (d *ValidationDTO) model(r xlsx.Rect) (xlsx.Validation, error) {
	v := xlsx.Validation{Ranges: []xlsx.Rect{r}, Operator: d.Operator, AllowBlank: d.IgnoreBlank, ShowInputMessage: d.ShowInput, ShowErrorMessage: d.ShowError,
		ErrorStyle: d.ErrorStyle, ErrorTitle: d.ErrorTitle, Error: d.ErrorMessage, PromptTitle: d.InputTitle, Prompt: d.InputMessage}
	if d.Dropdown != nil {
		v.HideDropDown = !*d.Dropdown
	}
	typ := d.Type
	if typ == "none" {
		typ = ""
	}
	if typ != "" && !containsString(xlsx.ValidationTypes, typ) {
		return v, fmt.Errorf("invalid-document: unknown validation type %q", d.Type)
	}
	v.Type = typ
	if v.ErrorStyle != "" && v.ErrorStyle != "stop" && v.ErrorStyle != "warning" && v.ErrorStyle != "information" {
		return v, fmt.Errorf("invalid-document: unknown error style %q", d.ErrorStyle)
	}
	if utf8.RuneCountInString(v.ErrorTitle) > 32 || utf8.RuneCountInString(v.PromptTitle) > 32 {
		return v, fmt.Errorf("too-large: a message title has at most 32 characters")
	}
	if utf8.RuneCountInString(v.Error) > 255 || utf8.RuneCountInString(v.Prompt) > 255 {
		return v, fmt.Errorf("too-large: a message has at most 255 characters")
	}
	switch typ {
	case "":
		return v, nil
	case "list", "custom":
		v.Operator = ""
	default:
		if v.Operator == "" {
			v.Operator = "between"
		}
		if !containsString(xlsx.ValidationOperators, v.Operator) {
			return v, fmt.Errorf("invalid-document: unknown validation operator %q", d.Operator)
		}
	}
	f1, f2 := d.Formula1, d.Formula2
	if typ == "list" && len(d.Values) > 0 {
		total := 0
		for _, it := range d.Values {
			if strings.Contains(it, ",") {
				return v, fmt.Errorf("invalid-document: the items of a list cannot contain a comma")
			}
			total += len(it) + 1
		}
		if total-1 > maxListLiteral {
			return v, fmt.Errorf("too-large: a literal list has at most %d characters", maxListLiteral)
		}
		f1 = "\"" + strings.ReplaceAll(strings.Join(d.Values, ","), "\"", "\"\"") + "\""
	}
	if strings.TrimSpace(f1) == "" {
		return v, fmt.Errorf("invalid-document: the validation needs a list, a bound or a formula")
	}
	var err error
	if v.Formula1, err = canonicalFormula(f1); err != nil {
		return v, err
	}
	if typ == "list" || typ == "custom" || (v.Operator != "between" && v.Operator != "notBetween") {
		v.Formula2 = ""
	} else {
		if strings.TrimSpace(f2) == "" {
			return v, fmt.Errorf("invalid-document: %s needs two bounds", v.Operator)
		}
		if v.Formula2, err = canonicalFormula(f2); err != nil {
			return v, err
		}
	}
	return v, nil
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (s *Session) opSetValidation(op Op, rep *report) error {
	if op.Validation == nil {
		return fmt.Errorf("invalid-document: the command needs a validation")
	}
	sh, r, err := s.rangeOf(op)
	if err != nil {
		return err
	}
	nv, err := op.Validation.model(r)
	if err != nil {
		return err
	}
	s.touchMeta(sh)
	vs := cutValidations(sh.Validations(), r)
	if len(vs) >= xlsx.MaxValidations {
		return fmt.Errorf("too-large: a sheet has at most %d data validations here", xlsx.MaxValidations)
	}
	sh.SetValidations(append(vs, nv))
	rep.reload = true
	return nil
}

func (s *Session) opClearValidation(op Op, rep *report) error {
	sh, r, err := s.rangeOf(op)
	if err != nil {
		return err
	}
	s.touchMeta(sh)
	sh.SetValidations(cutValidations(sh.Validations(), r))
	rep.reload = true
	return nil
}

// cutValidations returns the rules with the area r taken out of their ranges (rules left with no range go).
func cutValidations(vs []xlsx.Validation, r xlsx.Rect) []xlsx.Validation {
	out := make([]xlsx.Validation, 0, len(vs))
	for _, v := range vs {
		nv := v
		nv.Ranges = xlsx.Subtract(v.Ranges, r)
		if len(nv.Ranges) > 0 {
			out = append(out, nv)
		}
	}
	return out
}

// validationAt finds the rule that covers a cell.
func validationAt(sh *xlsx.Sheet, row, col int) (xlsx.Validation, bool) {
	for _, v := range sh.Validations() {
		for _, r := range v.Ranges {
			if r.Contains(row, col) {
				return v, true
			}
		}
	}
	return xlsx.Validation{}, false
}

// overlay is the workbook with one cell holding another value: the custom rule sees the new value.
type overlay struct {
	source
	sheet, row, col int
	v               calc.Value
}

func (o overlay) Cell(sheet, row, col int) calc.Value {
	if sheet == o.sheet && row == o.row && col == o.col {
		return o.v
	}
	return o.source.Cell(sheet, row, col)
}

// evalRule evaluates a rule formula for a cell: relative references are relative to the first cell of the
// range of the rule.
func (s *Session) evalRule(src calc.Source, sh *xlsx.Sheet, v xlsx.Validation, text string, row, col int) calc.Value {
	n, err := formula.Parse(text)
	if err != nil {
		return calc.Error(calc.ErrValue)
	}
	if len(v.Ranges) > 0 {
		n = formula.Translate(n, row-v.Ranges[0].R1, col-v.Ranges[0].C1)
	}
	ctx := &calc.Ctx{Src: src, Sheet: sh.ID, Row: row, Col: col, Rand: s.rng.Float64}
	return calc.EvalArray(ctx, n)
}

func (s *Session) listItems(sh *xlsx.Sheet, v xlsx.Validation, row, col int) ([]string, bool, bool, error) {
	if items, ok := literalList(v.Formula1); ok {
		return items, true, false, nil
	}
	val := s.evalRule(source{s}, sh, v, v.Formula1, row, col)
	var out []string
	truncated := false
	add := func(t string) bool {
		if t == "" {
			return true
		}
		if len(out) >= maxListItems {
			truncated = true
			return false
		}
		out = append(out, t)
		return true
	}
	switch val.K {
	case calc.Err:
		return nil, false, false, fmt.Errorf("invalid-document: the list of the validation gives %s", val.ErrCode())
	case calc.Arr:
		a := val.Array()
		if a.Rows > 1 && a.Cols > 1 {
			return nil, false, false, fmt.Errorf("invalid-document: the list of the validation must be one row or one column")
		}
		for _, e := range a.V {
			if !add(e.Display(s.loc)) {
				break
			}
		}
	case calc.Ref:
		rg, _ := val.Range()
		if rg.Rows() > 1 && rg.Cols() > 1 {
			return nil, false, false, fmt.Errorf("invalid-document: the list of the validation must be one row or one column")
		}
		lsh := s.byID[rg.Sheet]
		if lsh == nil {
			return nil, false, false, fmt.Errorf("invalid-document: the list of the validation points nowhere")
		}
		ur, uc := s.usedRange(lsh)
		r2, c2 := min(rg.R2, ur), min(rg.C2, uc)
		for r := rg.R1; r <= r2 && !truncated; r++ {
			for c := rg.C1; c <= c2; c++ {
				cell, ok := lsh.Cells[xlsx.Key(r, c)]
				if !ok {
					continue
				}
				if !add(s.render(r, c, cell).Text) {
					break
				}
			}
		}
	default:
		add(val.Display(s.loc))
	}
	return out, false, truncated, nil
}

// ValidationList returns the items of the drop-down list of a cell with a list validation.
func (s *Session) ValidationList(sheetName string, row, col int) (ValidationChoices, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return ValidationChoices{}, err
	}
	sh, err := s.sheetNamed(sheetName)
	if err != nil {
		return ValidationChoices{}, err
	}
	if err := checkCell(row, col); err != nil {
		return ValidationChoices{}, err
	}
	v, ok := validationAt(sh, row, col)
	if !ok || v.Type != "list" {
		return ValidationChoices{Items: []string{}}, nil
	}
	items, _, truncated, err := s.listItems(sh, v, row, col)
	if err != nil {
		return ValidationChoices{}, err
	}
	if items == nil {
		items = []string{}
	}
	return ValidationChoices{Items: items, Dropdown: !v.HideDropDown, Truncated: truncated}, nil
}

func lengthOf(v calc.Value, loc func(calc.Value) string) int { return utf8.RuneCountInString(loc(v)) }

func compareOp(op string, x, lo, hi float64) bool {
	switch op {
	case "", "between":
		return x >= lo && x <= hi
	case "notBetween":
		return x < lo || x > hi
	case "equal":
		return x == lo
	case "notEqual":
		return x != lo
	case "greaterThan":
		return x > lo
	case "lessThan":
		return x < lo
	case "greaterThanOrEqual":
		return x >= lo
	case "lessThanOrEqual":
		return x <= lo
	}
	return false
}

// valid tells whether a value satisfies a rule for a cell. A blank value satisfies it only if blanks
// are ignored.
func (s *Session) valid(sh *xlsx.Sheet, v xlsx.Validation, row, col int, val calc.Value, items []string, literal bool) bool {
	if val.K == calc.Empty || (val.K == calc.Str && val.S == "" && v.Type != "textLength") {
		return v.AllowBlank
	}
	display := func(x calc.Value) string { return x.Display(s.loc) }
	switch v.Type {
	case "", "none":
		return true
	case "list":
		text := display(val)
		for _, it := range items {
			if it == text || (!literal && strings.EqualFold(it, text)) {
				return true
			}
			if val.K == calc.Num {
				if n, ok := calc.ParseNumber(it); ok && n == val.N {
					return true
				}
			}
		}
		return false
	case "custom":
		src := overlay{source: source{s}, sheet: sh.ID, row: row, col: col, v: val}
		r := s.evalRule(src, sh, v, v.Formula1, row, col)
		if r.K == calc.Arr {
			if len(r.Array().V) == 0 {
				return false
			}
			r = r.Array().V[0]
		}
		if r.K == calc.Ref {
			return false
		}
		switch r.K {
		case calc.Bool, calc.Num:
			return r.N != 0
		}
		return false
	}
	var x float64
	switch v.Type {
	case "textLength":
		x = float64(lengthOf(val, display))
	default:
		if val.K != calc.Num {
			return false
		}
		x = val.N
		switch v.Type {
		case "whole":
			if x != math.Trunc(x) {
				return false
			}
		case "date":
			if x < 0 {
				return false
			}
		case "time":
			if x < 0 || x >= 1 {
				return false
			}
		}
	}
	bound := func(text string) (float64, bool) {
		if text == "" {
			return 0, true
		}
		r := s.evalRule(source{s}, sh, v, text, row, col)
		if r.K == calc.Arr {
			if len(r.Array().V) == 0 {
				return 0, false
			}
			r = r.Array().V[0]
		}
		if r.K == calc.Ref {
			rg, _ := r.Range()
			r = source{s}.Cell(rg.Sheet, rg.R1, rg.C1)
		}
		n, e := calc.ToNumber(r)
		return n, e.K != calc.Err
	}
	lo, ok1 := bound(v.Formula1)
	hi, ok2 := bound(v.Formula2)
	if !ok1 || !ok2 {
		return false
	}
	return compareOp(v.Operator, x, lo, hi)
}

// CheckValue tells whether text typed in a cell satisfies the validation of the cell. A formula, an empty
// text and a cell with no rule are accepted; a rule that asks for no error alert accepts everything.
func (s *Session) CheckValue(sheetName string, row, col int, input string) (CheckResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return CheckResult{}, err
	}
	sh, err := s.sheetNamed(sheetName)
	if err != nil {
		return CheckResult{}, err
	}
	if err := checkCell(row, col); err != nil {
		return CheckResult{}, err
	}
	v, ok := validationAt(sh, row, col)
	if !ok || v.Type == "" || v.Type == "none" || input == "" || (len(strings.TrimSpace(input)) > 1 && strings.HasPrefix(input, "=")) {
		return CheckResult{OK: true}, nil
	}
	old := sh.Cells[xlsx.Key(row, col)]
	val := s.typedCell(old, input, false).V
	var items []string
	literal := false
	if v.Type == "list" {
		if items, literal, _, err = s.listItems(sh, v, row, col); err != nil {
			return CheckResult{OK: true}, nil // a list that cannot be read must not lock the cell
		}
	}
	if s.valid(sh, v, row, col, val, items, literal) || !v.ShowErrorMessage {
		return CheckResult{OK: true}, nil
	}
	style := v.ErrorStyle
	if style == "" {
		style = "stop"
	}
	msg := v.Error
	if msg == "" {
		msg = defaultInvalid
	}
	return CheckResult{OK: false, Style: style, Title: v.ErrorTitle, Message: msg}, nil
}

// MaxInvalidCells caps what InvalidCells lists.
const MaxInvalidCells = 10_000

// InvalidCells lists the cells of a sheet (or of a range of it) whose content does not satisfy their
// validation, for "circle invalid data". Blank cells are not listed.
func (s *Session) InvalidCells(sheetName string, r *Range) ([]CellPos, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return nil, err
	}
	sh, err := s.sheetNamed(sheetName)
	if err != nil {
		return nil, err
	}
	out := []CellPos{}
	budget := 20_000_000 // cells the rules may make us visit: a hostile file has thousands of rules over whole columns
	for _, v := range sh.Validations() {
		if v.Type == "" || v.Type == "none" {
			continue
		}
		var items []string
		literal, listOK := false, true
		cached := false
		for _, vr := range v.Ranges {
			area := vr
			if r != nil {
				q := r.rect()
				if !vr.Intersects(q) {
					continue
				}
				area = xlsx.Rect{R1: max(vr.R1, q.R1), C1: max(vr.C1, q.C1), R2: min(vr.R2, q.R2), C2: min(vr.C2, q.C2)}
			}
			if budget <= 0 {
				return out, nil
			}
			budget -= min(len(sh.Cells), area.Area())
			for _, k := range cellsIn(sh, area) {
				row, col := xlsx.Unkey(k)
				c := sh.Cells[k]
				if c.V.K == calc.Empty || len(out) >= MaxInvalidCells {
					continue
				}
				if v.Type == "list" && (!cached || relativeList(v.Formula1)) {
					var e error
					items, literal, _, e = s.listItems(sh, v, row, col)
					listOK, cached = e == nil, true
				}
				if v.Type == "list" && !listOK {
					continue
				}
				if !s.valid(sh, v, row, col, c.V, items, literal) {
					out = append(out, CellPos{row, col})
				}
			}
		}
	}
	return out, nil
}

// relativeList tells whether a list formula has a relative reference (its items depend on the cell).
func relativeList(f1 string) bool {
	n, err := formula.Parse(f1)
	if err != nil {
		return false
	}
	rel := false
	formula.Walk(n, func(x formula.Node) {
		if r, ok := x.(*formula.Ref); ok && r.Whole == formula.WholeNone && (!r.R1Abs || !r.C1Abs || !r.R2Abs || !r.C2Abs) {
			rel = true
		}
	})
	return rel
}
