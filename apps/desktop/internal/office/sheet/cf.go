package sheet

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"clarae/apps/desktop/internal/office/sheet/calc"
	"clarae/apps/desktop/internal/office/sheet/formula"
	"clarae/apps/desktop/internal/office/sheet/numfmt"
	"clarae/apps/desktop/internal/office/sheet/xlsx"
)

// CfStyleDTO is the format of a rule: the properties it changes ("" and false change nothing).
type CfStyleDTO struct {
	Fill      string `json:"fill,omitempty"`      // "#rrggbb"
	FontColor string `json:"fontColor,omitempty"` // "#rrggbb"
	Bold      bool   `json:"bold,omitempty"`
	Italic    bool   `json:"italic,omitempty"`
	Underline bool   `json:"underline,omitempty"`
	Strike    bool   `json:"strike,omitempty"`
	NumFmt    string `json:"numFmt,omitempty"`
}

// CfValueDTO is a threshold of a color scale, a data bar or an icon set: Type is min, max, num, percent,
// percentile or formula; Value the number or the formula (no "=") for the last three.
type CfValueDTO struct {
	Type  string `json:"type"`
	Value string `json:"value,omitempty"`
	// NotGTE (icon sets) makes the icon start above the threshold instead of at it.
	NotGTE bool `json:"notGte,omitempty"`
}

// CfRuleDTO is a conditional formatting rule. Type is one of cellIs (Operator, Formulas), expression
// (Formulas[0]), top10 (Rank, Percent, Bottom), aboveAverage (Below, EqualAverage, StdDev),
// duplicateValues, uniqueValues, containsText, notContainsText, beginsWith, endsWith (Text),
// containsBlanks, notContainsBlanks, containsErrors, notContainsErrors, timePeriod (TimePeriod: today,
// yesterday, tomorrow, last7Days, thisWeek, lastWeek, nextWeek, thisMonth, lastMonth, nextMonth),
// colorScale (Values 2 or 3, Colors), dataBar (Values 2, Colors 1, MinLength, MaxLength, HideValue) and
// iconSet (IconSet, Values: one threshold per icon, Reverse, HideValue). Formulas have no "=" and
// relative references are relative to the first cell of the range.
type CfRuleDTO struct {
	ID       int     `json:"id"`       // the position in the list of the sheet, set when read
	Priority int     `json:"priority"` // 1 is the strongest, set when read
	Ranges   []Range `json:"ranges,omitempty"`
	Type     string  `json:"type"`

	Operator   string   `json:"operator,omitempty"`
	Formulas   []string `json:"formulas,omitempty"`
	Text       string   `json:"text,omitempty"`
	TimePeriod string   `json:"timePeriod,omitempty"`

	Rank         int  `json:"rank,omitempty"`
	Percent      bool `json:"percent,omitempty"`
	Bottom       bool `json:"bottom,omitempty"`
	Below        bool `json:"below,omitempty"`
	EqualAverage bool `json:"equalAverage,omitempty"`
	StdDev       int  `json:"stdDev,omitempty"`

	StopIfTrue bool        `json:"stopIfTrue,omitempty"`
	Style      *CfStyleDTO `json:"style,omitempty"`

	Values    []CfValueDTO `json:"values,omitempty"`
	Colors    []string     `json:"colors,omitempty"`
	IconSet   string       `json:"iconSet,omitempty"`
	Reverse   bool         `json:"reverse,omitempty"`
	HideValue bool         `json:"hideValue,omitempty"`
	MinLength int          `json:"minLength,omitempty"`
	MaxLength int          `json:"maxLength,omitempty"`

	// Unsupported says why the engine does not evaluate the rule ("" when it does); the rule is kept in the
	// file as it is.
	Unsupported string `json:"unsupported,omitempty"`
	// Extension is set when the rule has Excel 2010 extension data (a data bar's negative colors, custom
	// icons) that the editor keeps but does not show or change.
	Extension bool `json:"extension,omitempty"`
}

// CfRuleSet is the conditional formatting of a sheet.
type CfRuleSet struct {
	Rules []CfRuleDTO `json:"rules"`
	// Unsupported counts the rules of the extension list (x14) that are kept in the file and never
	// evaluated.
	Unsupported int `json:"unsupported,omitempty"`
}

// CellCF is what conditional formatting adds to a cell.
type CellCF struct {
	Fill      string     `json:"fill,omitempty"`
	FontColor string     `json:"fontColor,omitempty"`
	Bold      bool       `json:"bold,omitempty"`
	Italic    bool       `json:"italic,omitempty"`
	Underline bool       `json:"underline,omitempty"`
	Strike    bool       `json:"strike,omitempty"`
	DataBar   *DataBarCF `json:"dataBar,omitempty"`
	Icon      *IconCF    `json:"icon,omitempty"`
}

// DataBarCF is the bar of a cell: Pct (0 to 100) is its length as a share of the cell width; Negative
// bars grow to the left of the axis (which is at the middle when a column has negative values).
type DataBarCF struct {
	Pct      float64 `json:"pct"`
	Color    string  `json:"color"`
	Negative bool    `json:"negative,omitempty"`
}

// IconCF is the icon of a cell: Index counts from 0 (the lowest) inside the Set ("3Arrows", "5Rating"...);
// Only hides the value.
type IconCF struct {
	Set   string `json:"set"`
	Index int    `json:"index"`
	Only  bool   `json:"only,omitempty"`
}

// IconSets are the icon sets of the file format with their number of icons.
var IconSets = map[string]int{"3Arrows": 3, "3ArrowsGray": 3, "3Flags": 3, "3TrafficLights1": 3, "3TrafficLights2": 3, "3Signs": 3, "3Symbols": 3,
	"3Symbols2": 3, "3Stars": 3, "3Triangles": 3, "4Arrows": 4, "4ArrowsGray": 4, "4RedToBlack": 4, "4Rating": 4, "4TrafficLights": 4,
	"5Arrows": 5, "5ArrowsGray": 5, "5Rating": 5, "5Quarters": 5, "5Boxes": 5}

const (
	maxCfRules        = 5_000
	maxCfSynthetic    = 20_000
	maxCfFormulaCells = 4 << 20
	maxCfEvaluated    = 1000
)

// ---- model <-> DTO ----

func cfValueDTOs(vs []xlsx.CFVO) []CfValueDTO {
	var out []CfValueDTO
	for _, v := range vs {
		out = append(out, CfValueDTO{Type: v.Type, Value: v.Val, NotGTE: v.NotGTE})
	}
	return out
}

func (s *Session) cfRuleDTO(id int, b xlsx.CFBlock, r xlsx.CFRule) CfRuleDTO {
	d := CfRuleDTO{ID: id, Priority: r.Priority, Type: r.Type, Operator: r.Operator, Formulas: r.Formulas, Text: r.Text, TimePeriod: r.TimePeriod,
		Rank: r.Rank, Percent: r.Percent, Bottom: r.Bottom, Below: r.Below, EqualAverage: r.EqualAverage, StdDev: r.StdDev, StopIfTrue: r.StopIfTrue,
		Values: cfValueDTOs(r.Cfvo), IconSet: r.IconSet, Reverse: r.Reverse, HideValue: r.HideValue, Extension: len(r.Ext) > 0}
	for _, rg := range b.Ranges {
		d.Ranges = append(d.Ranges, fromRect(rg))
	}
	for _, c := range r.Colors {
		d.Colors = append(d.Colors, c.Hex())
	}
	if r.Type == "dataBar" {
		d.MinLength, d.MaxLength = r.MinLength, r.MaxLength
	}
	if r.DxfID >= 0 {
		x := s.wb.Styles.Dxf(r.DxfID)
		if x != (xlsx.Dxf{}) {
			d.Style = &CfStyleDTO{Fill: x.Fill, FontColor: x.FontColor, Bold: x.Bold, Italic: x.Italic, Underline: x.Underline, Strike: x.Strike, NumFmt: x.NumFmt}
		}
	}
	if !containsString(xlsx.CFTypes, r.Type) {
		d.Unsupported = "unknown rule type " + r.Type
	} else if r.Type == "iconSet" && IconSets[r.IconSet] == 0 {
		d.Unsupported = "unknown icon set " + r.IconSet
	}
	return d
}

// CfRules lists the conditional formatting rules of a sheet that apply to a range (all of them when the
// range is nil), strongest first.
func (s *Session) CfRules(sheetName string, r *Range) (CfRuleSet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return CfRuleSet{}, err
	}
	sh, err := s.sheetNamed(sheetName)
	if err != nil {
		return CfRuleSet{}, err
	}
	set := CfRuleSet{Rules: []CfRuleDTO{}, Unsupported: sh.UnsupportedCF()}
	id := 0
	for _, b := range sh.CFBlocks() {
		for _, rule := range b.Rules {
			keep := r == nil
			if r != nil {
				q := r.rect()
				for _, rg := range b.Ranges {
					keep = keep || rg.Intersects(q)
				}
			}
			if keep {
				set.Rules = append(set.Rules, s.cfRuleDTO(id, b, rule))
			}
			id++
		}
	}
	sort.SliceStable(set.Rules, func(i, j int) bool { return set.Rules[i].Priority < set.Rules[j].Priority })
	return set, nil
}

var cfFormulaTemplates = map[string]string{
	"containsText":      `NOT(ISERROR(SEARCH(%s,%s)))`,
	"notContainsText":   `ISERROR(SEARCH(%s,%s))`,
	"beginsWith":        `LEFT(%[2]s,LEN(%[1]s))=%[1]s`,
	"endsWith":          `RIGHT(%[2]s,LEN(%[1]s))=%[1]s`,
	"containsBlanks":    `LEN(TRIM(%[2]s))=0`,
	"notContainsBlanks": `LEN(TRIM(%[2]s))>0`,
	"containsErrors":    `ISERROR(%[2]s)`,
	"notContainsErrors": `NOT(ISERROR(%[2]s))`,
}

var cfTimeFormulas = map[string]string{
	"today":     `FLOOR(%[1]s,1)=TODAY()`,
	"yesterday": `FLOOR(%[1]s,1)=TODAY()-1`,
	"tomorrow":  `FLOOR(%[1]s,1)=TODAY()+1`,
	"last7Days": `AND(TODAY()-FLOOR(%[1]s,1)<=6,FLOOR(%[1]s,1)<=TODAY())`,
	"thisMonth": `AND(MONTH(%[1]s)=MONTH(TODAY()),YEAR(%[1]s)=YEAR(TODAY()))`,
	"lastMonth": `AND(MONTH(%[1]s)=MONTH(EDATE(TODAY(),-1)),YEAR(%[1]s)=YEAR(EDATE(TODAY(),-1)))`,
	"nextMonth": `AND(MONTH(%[1]s)=MONTH(EDATE(TODAY(),1)),YEAR(%[1]s)=YEAR(EDATE(TODAY(),1)))`,
	"thisWeek":  `AND(TODAY()-ROUNDDOWN(%[1]s,0)<=WEEKDAY(TODAY())-1,ROUNDDOWN(%[1]s,0)-TODAY()<=7-WEEKDAY(TODAY()))`,
	"lastWeek":  `AND(TODAY()-ROUNDDOWN(%[1]s,0)>=(WEEKDAY(TODAY())),TODAY()-ROUNDDOWN(%[1]s,0)<(WEEKDAY(TODAY())+7))`,
	"nextWeek":  `AND(ROUNDDOWN(%[1]s,0)-TODAY()>(7-WEEKDAY(TODAY())),ROUNDDOWN(%[1]s,0)-TODAY()<(15-WEEKDAY(TODAY())))`,
}

func cfvoModels(vs []CfValueDTO) ([]xlsx.CFVO, error) {
	var out []xlsx.CFVO
	for _, v := range vs {
		switch v.Type {
		case "min", "max":
			out = append(out, xlsx.CFVO{Type: v.Type, NotGTE: v.NotGTE})
		case "num", "percent", "percentile":
			if _, ok := calc.ParseNumber(v.Value); !ok {
				return nil, fmt.Errorf("invalid-document: the threshold %q is not a number", v.Value)
			}
			out = append(out, xlsx.CFVO{Type: v.Type, Val: strings.TrimSpace(v.Value), NotGTE: v.NotGTE})
		case "formula":
			f, err := canonicalFormula(v.Value)
			if err != nil {
				return nil, err
			}
			out = append(out, xlsx.CFVO{Type: "formula", Val: f, NotGTE: v.NotGTE})
		default:
			return nil, fmt.Errorf("invalid-document: unknown threshold type %q", v.Type)
		}
	}
	return out, nil
}

// model builds the rule for a range; the dxf is added to the styles by the caller.
func (d *CfRuleDTO) model(r xlsx.Rect) (xlsx.CFRule, error) {
	rule := xlsx.CFRule{Type: d.Type, DxfID: -1, StopIfTrue: d.StopIfTrue, MinLength: 10, MaxLength: 90}
	anchor := formula.CellName(r.R1, r.C1)
	one := func() error {
		if len(d.Formulas) < 1 || strings.TrimSpace(d.Formulas[0]) == "" {
			return fmt.Errorf("invalid-document: the rule needs a formula")
		}
		f, err := canonicalFormula(d.Formulas[0])
		rule.Formulas = []string{f}
		return err
	}
	switch d.Type {
	case "cellIs":
		if !containsString(xlsx.ValidationOperators, d.Operator) {
			return rule, fmt.Errorf("invalid-document: unknown operator %q", d.Operator)
		}
		rule.Operator = d.Operator
		need := 1
		if d.Operator == "between" || d.Operator == "notBetween" {
			need = 2
		}
		if len(d.Formulas) < need {
			return rule, fmt.Errorf("invalid-document: %s needs %d values", d.Operator, need)
		}
		for _, f := range d.Formulas[:need] {
			cf, err := canonicalFormula(f)
			if err != nil {
				return rule, err
			}
			rule.Formulas = append(rule.Formulas, cf)
		}
	case "expression":
		if err := one(); err != nil {
			return rule, err
		}
	case "top10":
		if d.Rank < 1 || d.Rank > 1000 || (d.Percent && d.Rank > 100) {
			return rule, fmt.Errorf("invalid-document: the rank of a top or bottom rule is 1 to 1000 (100 for a percentage)")
		}
		rule.Rank, rule.Percent, rule.Bottom = d.Rank, d.Percent, d.Bottom
	case "aboveAverage":
		if d.StdDev < 0 || d.StdDev > 3 {
			return rule, fmt.Errorf("invalid-document: the standard deviations of an average rule are 0 to 3")
		}
		rule.Below, rule.EqualAverage, rule.StdDev = d.Below, d.EqualAverage, d.StdDev
	case "duplicateValues", "uniqueValues":
	case "containsText", "notContainsText", "beginsWith", "endsWith":
		if d.Text == "" || len(d.Text) > 255 {
			return rule, fmt.Errorf("invalid-document: the rule needs a text of 1 to 255 characters")
		}
		rule.Operator, rule.Text = d.Type, d.Text
		if d.Type == "notContainsText" {
			rule.Operator = "notContains"
		}
		lit := "\"" + strings.ReplaceAll(d.Text, "\"", "\"\"") + "\""
		rule.Formulas = []string{fmt.Sprintf(cfFormulaTemplates[d.Type], lit, anchor)}
	case "containsBlanks", "notContainsBlanks", "containsErrors", "notContainsErrors":
		rule.Formulas = []string{fmt.Sprintf(cfFormulaTemplates[d.Type], "", anchor)}
	case "timePeriod":
		tpl, ok := cfTimeFormulas[d.TimePeriod]
		if !ok {
			return rule, fmt.Errorf("invalid-document: unknown time period %q", d.TimePeriod)
		}
		rule.TimePeriod = d.TimePeriod
		rule.Formulas = []string{fmt.Sprintf(tpl, anchor)}
	case "colorScale":
		if len(d.Values) != 2 && len(d.Values) != 3 || len(d.Colors) != len(d.Values) {
			return rule, fmt.Errorf("invalid-document: a color scale has 2 or 3 thresholds and as many colors")
		}
		var err error
		if rule.Cfvo, err = cfvoModels(d.Values); err != nil {
			return rule, err
		}
		for _, c := range d.Colors {
			col := xlsx.RGBColor(c)
			if col == nil {
				return rule, fmt.Errorf("invalid-document: the color %q is not #rrggbb", c)
			}
			rule.Colors = append(rule.Colors, col)
		}
	case "dataBar":
		if len(d.Values) != 2 || len(d.Colors) != 1 {
			return rule, fmt.Errorf("invalid-document: a data bar has 2 thresholds and a color")
		}
		var err error
		if rule.Cfvo, err = cfvoModels(d.Values); err != nil {
			return rule, err
		}
		col := xlsx.RGBColor(d.Colors[0])
		if col == nil {
			return rule, fmt.Errorf("invalid-document: the color %q is not #rrggbb", d.Colors[0])
		}
		rule.Colors = []*xlsx.Color{col}
		rule.HideValue = d.HideValue
		if d.MinLength != 0 || d.MaxLength != 0 {
			if d.MinLength < 0 || d.MaxLength > 100 || d.MinLength >= d.MaxLength {
				return rule, fmt.Errorf("invalid-document: the lengths of a data bar are 0 to 100 percent")
			}
			rule.MinLength, rule.MaxLength = d.MinLength, d.MaxLength
		}
	case "iconSet":
		n := IconSets[d.IconSet]
		if n == 0 {
			return rule, fmt.Errorf("invalid-document: unknown icon set %q", d.IconSet)
		}
		rule.IconSet, rule.Reverse, rule.HideValue = d.IconSet, d.Reverse, d.HideValue
		vals := d.Values
		if len(vals) == 0 {
			for i := 0; i < n; i++ {
				vals = append(vals, CfValueDTO{Type: "percent", Value: strconv.Itoa(i * 100 / n)})
			}
		}
		if len(vals) != n {
			return rule, fmt.Errorf("invalid-document: the icon set %s has %d thresholds", d.IconSet, n)
		}
		var err error
		if rule.Cfvo, err = cfvoModels(vals); err != nil {
			return rule, err
		}
	default:
		return rule, fmt.Errorf("invalid-document: unknown rule type %q", d.Type)
	}
	return rule, nil
}

func (s *Session) dxfFor(st *CfStyleDTO) (int, error) {
	if st == nil || *st == (CfStyleDTO{}) {
		return -1, nil
	}
	for _, c := range []string{st.Fill, st.FontColor} {
		if c != "" && xlsx.RGBColor(c) == nil {
			return -1, fmt.Errorf("invalid-document: the color %q is not #rrggbb", c)
		}
	}
	if st.NumFmt != "" {
		if len(st.NumFmt) > 255 {
			return -1, fmt.Errorf("too-large: a number format has at most 255 characters")
		}
	}
	return s.wb.Styles.AddDxf(xlsx.Dxf{FontColor: st.FontColor, Fill: st.Fill, Bold: st.Bold, Italic: st.Italic, Underline: st.Underline, Strike: st.Strike, NumFmt: st.NumFmt}), nil
}

func countCfRules(blocks []xlsx.CFBlock) int {
	n := 0
	for _, b := range blocks {
		n += len(b.Rules)
	}
	return n
}

// opCfRule runs addCfRule, updateCfRule, deleteCfRule and moveCfRule.
func (s *Session) opCfRule(op Op, rep *report) error {
	sh, err := s.sheetNamed(op.Sheet)
	if err != nil {
		return err
	}
	blocks := sh.CopyCFBlocks()
	// locate returns the block and the rule of an id.
	locate := func() (int, int, error) {
		id := op.RuleID
		if id < 0 {
			return 0, 0, fmt.Errorf("invalid-document: there is no conditional formatting rule %d", op.RuleID)
		}
		for bi, b := range blocks {
			if id < len(b.Rules) {
				return bi, id, nil
			}
			id -= len(b.Rules)
		}
		return 0, 0, fmt.Errorf("invalid-document: there is no conditional formatting rule %d", op.RuleID)
	}
	s.touchMeta(sh)
	switch op.Op {
	case "addCfRule":
		if op.CfRule == nil {
			return fmt.Errorf("invalid-document: the command needs a rule")
		}
		_, r, err := s.rangeOf(op)
		if err != nil {
			return err
		}
		if countCfRules(blocks) >= maxCfRules {
			return fmt.Errorf("too-large: a sheet has at most %d conditional formatting rules here", maxCfRules)
		}
		rule, err := op.CfRule.model(r)
		if err != nil {
			return err
		}
		if rule.DxfID, err = s.dxfFor(op.CfRule.Style); err != nil {
			return err
		}
		// A new rule is the strongest: the others move down.
		for bi := range blocks {
			for ri := range blocks[bi].Rules {
				blocks[bi].Rules[ri].Priority++
			}
			blocks[bi].Dirty = true
		}
		rule.Priority = 1
		blocks = append(blocks, xlsx.CFBlock{Ranges: []xlsx.Rect{r}, Rules: []xlsx.CFRule{rule}, Dirty: true})
	case "updateCfRule":
		if op.CfRule == nil {
			return fmt.Errorf("invalid-document: the command needs a rule")
		}
		bi, ri, err := locate()
		if err != nil {
			return err
		}
		old := blocks[bi].Rules[ri]
		target := blocks[bi].Ranges[0]
		if op.Range != nil {
			_, target, err = s.rangeOf(op)
			if err != nil {
				return err
			}
		}
		rule, err := op.CfRule.model(target)
		if err != nil {
			return err
		}
		rule.Priority, rule.Ext, rule.Extra = old.Priority, old.Ext, old.Extra
		if op.CfRule.Type != old.Type {
			rule.Ext = nil
		}
		if op.CfRule.Style == nil {
			rule.DxfID = old.DxfID
		} else if rule.DxfID, err = s.dxfFor(op.CfRule.Style); err != nil {
			return err
		}
		if op.Range != nil {
			blocks[bi].Rules = append(blocks[bi].Rules[:ri:ri], blocks[bi].Rules[ri+1:]...)
			blocks[bi].Dirty = true
			blocks = append(blocks, xlsx.CFBlock{Ranges: []xlsx.Rect{target}, Rules: []xlsx.CFRule{rule}, Dirty: true})
		} else {
			blocks[bi].Rules[ri] = rule
			blocks[bi].Dirty = true
		}
	case "deleteCfRule":
		bi, ri, err := locate()
		if err != nil {
			return err
		}
		blocks[bi].Rules = append(blocks[bi].Rules[:ri:ri], blocks[bi].Rules[ri+1:]...)
		blocks[bi].Dirty = true
	case "moveCfRule":
		bi, ri, err := locate()
		if err != nil {
			return err
		}
		type ref struct{ bi, ri int }
		var order []ref
		for b := range blocks {
			for r := range blocks[b].Rules {
				order = append(order, ref{b, r})
			}
		}
		sort.SliceStable(order, func(i, j int) bool {
			return blocks[order[i].bi].Rules[order[i].ri].Priority < blocks[order[j].bi].Rules[order[j].ri].Priority
		})
		from := -1
		for i, o := range order {
			if o.bi == bi && o.ri == ri {
				from = i
			}
		}
		if op.Index < 0 || op.Index >= len(order) {
			return fmt.Errorf("invalid-document: bad rule position")
		}
		moved := order[from]
		order = append(order[:from:from], order[from+1:]...)
		order = append(order[:op.Index:op.Index], append([]ref{moved}, order[op.Index:]...)...)
		for i, o := range order {
			if blocks[o.bi].Rules[o.ri].Priority != i+1 {
				blocks[o.bi].Rules[o.ri].Priority = i + 1
				blocks[o.bi].Dirty = true
			}
		}
	}
	sh.SetCFBlocks(blocks)
	rep.reload = true
	return nil
}

// ---- evaluation ----

type cfRT struct {
	rule     xlsx.CFRule
	ranges   []xlsx.Rect
	ar, ac   int // the cell the formulas are relative to
	nodes    []formula.Node
	dxf      xlsx.Dxf
	hasStyle bool
	ok       bool

	prepared bool
	vals     []float64 // the numbers of the ranges, sorted
	stats    struct{ mean, sd float64 }
	counts   map[string]int
	thresh   float64
	lo, hi   float64   // color scale and data bar bounds
	steps    []float64 // icon set thresholds
	mids     []float64
}

type cfEngine struct {
	s      *Session
	sh     *xlsx.Sheet
	rules  []*cfRT // strongest first
	budget int     // cells the rules may still read to compare a cell with the others
}

// newCF prepares the conditional formatting of a sheet for a batch of cells (nil if there is none).
func (s *Session) newCF(sh *xlsx.Sheet) *cfEngine {
	blocks := sh.CFBlocks()
	if len(blocks) == 0 {
		return nil
	}
	e := &cfEngine{s: s, sh: sh}
	for _, b := range blocks {
		if len(b.Ranges) == 0 {
			continue
		}
		for _, r := range b.Rules {
			if !containsString(xlsx.CFTypes, r.Type) {
				continue
			}
			rt := &cfRT{rule: r, ranges: b.Ranges, ar: b.Ranges[0].R1, ac: b.Ranges[0].C1, ok: true}
			for _, f := range r.Formulas {
				n, err := formula.Parse(f)
				if err != nil {
					rt.ok = false
					break
				}
				rt.nodes = append(rt.nodes, n)
			}
			switch r.Type {
			case "iconSet":
				if IconSets[r.IconSet] == 0 || len(r.Cfvo) != IconSets[r.IconSet] {
					rt.ok = false
				}
			case "colorScale":
				if (len(r.Cfvo) != 2 && len(r.Cfvo) != 3) || len(r.Colors) != len(r.Cfvo) {
					rt.ok = false
				}
			case "dataBar":
				if len(r.Cfvo) < 2 || len(r.Colors) < 1 {
					rt.ok = false
				}
			case "cellIs":
				if len(rt.nodes) == 0 {
					rt.ok = false
				}
			}
			if r.DxfID >= 0 {
				rt.dxf = s.wb.Styles.Dxf(r.DxfID)
				rt.hasStyle = rt.dxf != (xlsx.Dxf{})
			}
			if rt.ok {
				e.rules = append(e.rules, rt)
			}
		}
	}
	if len(e.rules) == 0 {
		return nil
	}
	sort.SliceStable(e.rules, func(i, j int) bool { return e.rules[i].rule.Priority < e.rules[j].rule.Priority })
	if len(e.rules) > maxCfEvaluated {
		e.rules = e.rules[:maxCfEvaluated] // a hostile file cannot make every cell cost thousands of rules
	}
	e.budget = maxCfFormulaCells
	return e
}

func (rt *cfRT) covers(row, col int) bool {
	for _, r := range rt.ranges {
		if r.Contains(row, col) {
			return true
		}
	}
	return false
}

// canBeBlank tells whether a rule can fire on a cell that holds nothing.
func (rt *cfRT) canBeBlank() bool {
	switch rt.rule.Type {
	case "expression", "cellIs", "containsBlanks", "notContainsBlanks", "notContainsText", "notContainsErrors":
		return true
	}
	return false
}

// eval evaluates a node of the rule for a cell.
func (e *cfEngine) evalNode(rt *cfRT, n formula.Node, row, col int) calc.Value {
	n = formula.Translate(n, row-rt.ar, col-rt.ac)
	ctx := &calc.Ctx{Src: source{e.s}, Sheet: e.sh.ID, Row: row, Col: col, Rand: e.s.rng.Float64}
	return calc.EvalFormula(ctx, n)
}

func truthy(v calc.Value) bool {
	switch v.K {
	case calc.Bool, calc.Num:
		return v.N != 0
	}
	return false
}

func (e *cfEngine) numberOf(rt *cfRT, text string, row, col int) (float64, bool) {
	if f, ok := calc.ParseNumber(text); ok {
		return f, true
	}
	n, err := formula.Parse(text)
	if err != nil {
		return 0, false
	}
	v := e.evalNode(rt, n, row, col)
	if v.K != calc.Num {
		return 0, false
	}
	return v.N, true
}

func (rt *cfRT) dataKey(v calc.Value) (string, bool) {
	switch v.K {
	case calc.Num:
		return "n:" + strconv.FormatFloat(v.N, 'g', -1, 64), true
	case calc.Str:
		if v.S == "" {
			return "", false
		}
		return "s:" + strings.ToLower(v.S), true
	case calc.Bool:
		return "b:" + strconv.FormatFloat(v.N, 'g', -1, 64), true
	}
	return "", false
}

// prepare reads the data of the ranges once, for the rules that compare a cell with the others.
func (e *cfEngine) prepare(rt *cfRT) {
	if rt.prepared {
		return
	}
	rt.prepared = true
	t := rt.rule.Type
	needNums := t == "top10" || t == "aboveAverage" || t == "colorScale" || t == "dataBar" || t == "iconSet"
	needCounts := t == "duplicateValues" || t == "uniqueValues"
	if !needNums && !needCounts {
		return
	}
	if needCounts {
		rt.counts = map[string]int{}
	}
	for _, r := range rt.ranges {
		if e.budget <= 0 {
			break
		}
		keys := cellsIn(e.sh, r)
		e.budget -= min(len(e.sh.Cells), r.Area())
		for _, k := range keys {
			c := e.sh.Cells[k]
			if needNums && c.V.K == calc.Num {
				rt.vals = append(rt.vals, c.V.N)
			}
			if needCounts {
				if key, ok := rt.dataKey(c.V); ok {
					rt.counts[key]++
				}
			}
		}
	}
	sort.Float64s(rt.vals)
	n := len(rt.vals)
	if n == 0 {
		return
	}
	switch t {
	case "top10":
		k := rt.rule.Rank
		if rt.rule.Percent {
			k = int(math.Floor(float64(n) * float64(rt.rule.Rank) / 100))
		}
		k = max(1, min(k, n))
		if rt.rule.Bottom {
			rt.thresh = rt.vals[k-1]
		} else {
			rt.thresh = rt.vals[n-k]
		}
	case "aboveAverage":
		sum := 0.0
		for _, v := range rt.vals {
			sum += v
		}
		rt.stats.mean = sum / float64(n)
		if n > 1 {
			ss := 0.0
			for _, v := range rt.vals {
				ss += (v - rt.stats.mean) * (v - rt.stats.mean)
			}
			rt.stats.sd = math.Sqrt(ss / float64(n-1))
		}
	case "colorScale", "dataBar":
		bound := func(v xlsx.CFVO, def float64) float64 { return e.resolve(rt, v, def) }
		rt.lo = bound(rt.rule.Cfvo[0], rt.vals[0])
		rt.hi = bound(rt.rule.Cfvo[len(rt.rule.Cfvo)-1], rt.vals[n-1])
		if t == "colorScale" && len(rt.rule.Cfvo) == 3 {
			rt.mids = []float64{bound(rt.rule.Cfvo[1], (rt.lo+rt.hi)/2)}
		}
	case "iconSet":
		for i, v := range rt.rule.Cfvo {
			rt.steps = append(rt.steps, e.resolve(rt, v, rt.vals[0]+(rt.vals[n-1]-rt.vals[0])*float64(i)/float64(len(rt.rule.Cfvo))))
		}
	}
}

// resolve gives the number a threshold stands for over the data of the rule.
func (e *cfEngine) resolve(rt *cfRT, v xlsx.CFVO, def float64) float64 {
	n := len(rt.vals)
	if n == 0 {
		return def
	}
	switch v.Type {
	case "min", "autoMin":
		return rt.vals[0]
	case "max", "autoMax":
		return rt.vals[n-1]
	case "percent":
		p, _ := calc.ParseNumber(v.Val)
		return rt.vals[0] + (rt.vals[n-1]-rt.vals[0])*p/100
	case "percentile":
		p, _ := calc.ParseNumber(v.Val)
		p = math.Max(0, math.Min(p, 100)) / 100
		pos := p * float64(n-1)
		lo, hi := int(math.Floor(pos)), int(math.Ceil(pos))
		return rt.vals[lo] + (rt.vals[hi]-rt.vals[lo])*(pos-float64(lo))
	case "num", "formula":
		if f, ok := e.numberOf(rt, v.Val, rt.ar, rt.ac); ok {
			return f
		}
	}
	return def
}

func hexRGB(h string) (r, g, b float64, ok bool) {
	h = strings.TrimPrefix(h, "#")
	if len(h) != 6 {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return float64(v >> 16 & 255), float64(v >> 8 & 255), float64(v & 255), true
}

func mix(a, b string, t float64) string {
	ar, ag, ab, ok1 := hexRGB(a)
	br, bg, bb, ok2 := hexRGB(b)
	if !ok1 || !ok2 {
		return a
	}
	f := func(x, y float64) int { return int(math.Round(x + (y-x)*t)) }
	return fmt.Sprintf("#%02x%02x%02x", f(ar, br), f(ag, bg), f(ab, bb))
}

// dateParts gives the date of a serial number of this workbook.
func (e *cfEngine) dateOf(serial float64) time.Time {
	base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	if e.s.wb.Date1904 {
		base = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	return base.AddDate(0, 0, int(math.Floor(serial)))
}

func (e *cfEngine) matchTime(rt *cfRT, v calc.Value) bool {
	if v.K != calc.Num {
		return false
	}
	t := e.dateOf(v.N)
	n := e.s.now()
	today := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
	days := int(math.Round(t.Sub(today).Hours() / 24))
	weekStart := -int(today.Weekday())
	switch rt.rule.TimePeriod {
	case "today":
		return days == 0
	case "yesterday":
		return days == -1
	case "tomorrow":
		return days == 1
	case "last7Days":
		return days >= -6 && days <= 0
	case "thisWeek":
		return days >= weekStart && days < weekStart+7
	case "lastWeek":
		return days >= weekStart-7 && days < weekStart
	case "nextWeek":
		return days >= weekStart+7 && days < weekStart+14
	}
	m := t.Year()*12 + int(t.Month()) - (today.Year()*12 + int(today.Month()))
	switch rt.rule.TimePeriod {
	case "thisMonth":
		return m == 0
	case "lastMonth":
		return m == -1
	case "nextMonth":
		return m == 1
	}
	return false
}

func (e *cfEngine) display(c xlsx.Cell, row, col int) string { return e.s.render(row, col, c).Text }

// match tells whether a rule that formats by condition holds for the cell.
func (e *cfEngine) match(rt *cfRT, row, col int, c xlsx.Cell) bool {
	v := c.V
	switch rt.rule.Type {
	case "cellIs":
		if len(rt.nodes) == 0 || v.K == calc.Err {
			return false
		}
		lo := e.evalNode(rt, rt.nodes[0], row, col)
		if lo.K == calc.Err {
			return false
		}
		if v.K == calc.Empty && lo.K == calc.Str {
			v = calc.Text("")
		}
		cmp := calc.Compare(v, lo)
		switch rt.rule.Operator {
		case "between", "notBetween":
			if len(rt.nodes) < 2 {
				return false
			}
			hi := e.evalNode(rt, rt.nodes[1], row, col)
			if hi.K == calc.Err {
				return false
			}
			in := cmp >= 0 && calc.Compare(v, hi) <= 0
			return in == (rt.rule.Operator == "between")
		case "equal":
			return cmp == 0
		case "notEqual":
			return cmp != 0
		case "greaterThan":
			return cmp > 0
		case "lessThan":
			return cmp < 0
		case "greaterThanOrEqual":
			return cmp >= 0
		case "lessThanOrEqual":
			return cmp <= 0
		}
		return false
	case "expression":
		return len(rt.nodes) > 0 && truthy(e.evalNode(rt, rt.nodes[0], row, col))
	case "top10":
		e.prepare(rt)
		if v.K != calc.Num || len(rt.vals) == 0 {
			return false
		}
		if rt.rule.Bottom {
			return v.N <= rt.thresh
		}
		return v.N >= rt.thresh
	case "aboveAverage":
		e.prepare(rt)
		if v.K != calc.Num || len(rt.vals) == 0 {
			return false
		}
		m, sd := rt.stats.mean, rt.stats.sd
		if rt.rule.StdDev > 0 {
			k := float64(rt.rule.StdDev) * sd
			if rt.rule.Below {
				return v.N < m-k
			}
			return v.N > m+k
		}
		switch {
		case rt.rule.Below && rt.rule.EqualAverage:
			return v.N <= m
		case rt.rule.Below:
			return v.N < m
		case rt.rule.EqualAverage:
			return v.N >= m
		}
		return v.N > m
	case "duplicateValues", "uniqueValues":
		e.prepare(rt)
		key, ok := rt.dataKey(v)
		if !ok {
			return false
		}
		if rt.rule.Type == "duplicateValues" {
			return rt.counts[key] > 1
		}
		return rt.counts[key] == 1
	case "containsText", "notContainsText", "beginsWith", "endsWith":
		text := strings.ToLower(e.display(c, row, col))
		if v.K == calc.Err {
			text = strings.ToLower(v.ErrCode().String())
		}
		want := strings.ToLower(rt.rule.Text)
		switch rt.rule.Type {
		case "containsText":
			return strings.Contains(text, want)
		case "notContainsText":
			return !strings.Contains(text, want)
		case "beginsWith":
			return strings.HasPrefix(text, want)
		}
		return strings.HasSuffix(text, want)
	case "containsBlanks":
		return v.K == calc.Empty || (v.K == calc.Str && strings.TrimSpace(v.S) == "")
	case "notContainsBlanks":
		return v.K != calc.Empty && (v.K != calc.Str || strings.TrimSpace(v.S) != "")
	case "containsErrors":
		return v.K == calc.Err
	case "notContainsErrors":
		return v.K != calc.Err
	case "timePeriod":
		return e.matchTime(rt, v)
	}
	return false
}

// eval gives the conditional formatting of a cell (nil if none applies).
func (e *cfEngine) eval(row, col int, c xlsx.Cell) (*CellCF, string) {
	var out *CellCF
	numFmt := ""
	get := func() *CellCF {
		if out == nil {
			out = &CellCF{}
		}
		return out
	}
	for _, rt := range e.rules {
		if !rt.covers(row, col) {
			continue
		}
		switch rt.rule.Type {
		case "colorScale":
			if c.V.K != calc.Num {
				continue
			}
			e.prepare(rt)
			if len(rt.vals) == 0 || (out != nil && out.Fill != "") {
				continue
			}
			x := c.V.N
			cols := rt.rule.Colors
			hexes := make([]string, len(cols))
			for i, col := range cols {
				hexes[i] = col.Hex()
			}
			var fill string
			switch {
			case len(hexes) == 2:
				fill = mix(hexes[0], hexes[1], frac(x, rt.lo, rt.hi))
			case len(hexes) == 3:
				mid := rt.mids[0]
				if x <= mid {
					fill = mix(hexes[0], hexes[1], frac(x, rt.lo, mid))
				} else {
					fill = mix(hexes[1], hexes[2], frac(x, mid, rt.hi))
				}
			}
			if fill != "" {
				get().Fill = fill
			}
		case "dataBar":
			if c.V.K != calc.Num || (out != nil && out.DataBar != nil) {
				continue
			}
			e.prepare(rt)
			if len(rt.vals) == 0 || len(rt.rule.Colors) == 0 {
				continue
			}
			col := rt.rule.Colors[0].Hex()
			lo, hi := float64(rt.rule.MinLength), float64(rt.rule.MaxLength)
			var pct float64
			neg := false
			if len(rt.rule.Ext) > 0 {
				// Excel 2010 bars start at zero and the negative ones grow to the other side.
				scale := math.Max(math.Abs(rt.lo), math.Abs(rt.hi))
				if scale > 0 {
					pct = math.Min(math.Abs(c.V.N)/scale, 1) * 100
				}
				neg = c.V.N < 0
			} else {
				pct = lo + (hi-lo)*frac(c.V.N, rt.lo, rt.hi)
			}
			get().DataBar = &DataBarCF{Pct: math.Round(pct*100) / 100, Color: col, Negative: neg}
			if rt.rule.HideValue {
				numFmt = ";;;"
			}
		case "iconSet":
			if c.V.K != calc.Num || (out != nil && out.Icon != nil) {
				continue
			}
			e.prepare(rt)
			if len(rt.steps) == 0 {
				continue
			}
			idx := 0
			for i, st := range rt.steps {
				cv := rt.rule.Cfvo[i]
				if i == 0 || c.V.N > st || (!cv.NotGTE && c.V.N == st) {
					idx = i
				}
			}
			if rt.rule.Reverse {
				idx = len(rt.steps) - 1 - idx
			}
			get().Icon = &IconCF{Set: rt.rule.IconSet, Index: idx, Only: rt.rule.HideValue}
			if rt.rule.HideValue {
				numFmt = ";;;"
			}
		default:
			if !rt.hasStyle || !e.match(rt, row, col, c) {
				continue
			}
			cf := get()
			if cf.Fill == "" {
				cf.Fill = rt.dxf.Fill
			}
			if cf.FontColor == "" {
				cf.FontColor = rt.dxf.FontColor
			}
			cf.Bold = cf.Bold || rt.dxf.Bold
			cf.Italic = cf.Italic || rt.dxf.Italic
			cf.Underline = cf.Underline || rt.dxf.Underline
			cf.Strike = cf.Strike || rt.dxf.Strike
			if numFmt == "" {
				numFmt = rt.dxf.NumFmt
			}
			if rt.rule.StopIfTrue {
				return out, numFmt
			}
		}
	}
	return out, numFmt
}

func frac(x, lo, hi float64) float64 {
	if hi <= lo {
		return 0
	}
	return math.Max(0, math.Min((x-lo)/(hi-lo), 1))
}

// renderCtx is what rendering the cells of a sheet needs besides the cells: its conditional formatting and
// the positions of its notes.
type renderCtx struct {
	sh    *xlsx.Sheet
	cf    *cfEngine
	notes map[uint64]bool
	// formulas shows the text of the formulas instead of their values.
	formulas bool
	// lists are the ranges whose cells have a drop-down arrow (a list validation that shows it).
	lists []xlsx.Rect
}

func (s *Session) newRenderCtx(sh *xlsx.Sheet, formulas bool) *renderCtx {
	rc := &renderCtx{sh: sh, cf: s.newCF(sh), formulas: formulas}
	for _, v := range sh.Validations() {
		if v.Type == "list" && !v.HideDropDown {
			rc.lists = append(rc.lists, v.Ranges...)
		}
	}
	if sh.HasNotes() {
		rc.notes = map[uint64]bool{}
		for _, n := range sh.Notes() {
			rc.notes[xlsx.Key(n.Row, n.Col)] = true
		}
		for _, t := range sh.Threads() {
			rc.notes[xlsx.Key(t.Row, t.Col)] = true
		}
	}
	return rc
}

// renderIn renders a cell with the conditional formatting and the note mark of its sheet.
func (s *Session) renderIn(x *renderCtx, row, col int, c xlsx.Cell) RenderCell {
	rc := s.render(row, col, c)
	if x == nil {
		return rc
	}
	rc.Note = x.notes[xlsx.Key(row, col)]
	for _, r := range x.lists {
		if r.Contains(row, col) {
			rc.DropDown = true
			break
		}
	}
	if x.formulas && c.F != nil {
		txt := c.F.Text
		if c.F.Node != nil {
			txt = formula.Print(c.F.Node, formula.PrintOptions{})
		}
		rc.Text, rc.Kind, rc.Color, rc.Error = "="+txt, "s", "", ""
	}
	if x.cf == nil {
		return rc
	}
	cf, nf := x.cf.eval(row, col, c)
	if cf != nil {
		rc.CF = cf
	}
	if nf != "" && (!x.formulas || c.F == nil) && (c.V.K == calc.Num || c.V.K == calc.Str) {
		f := numfmt.Compile(nf)
		switch c.V.K {
		case calc.Num:
			rc.Text, rc.Color = f.Number(c.V.N, s.wb.Date1904, s.loc)
		case calc.Str:
			rc.Text, rc.Color = f.Text(c.V.S, s.loc)
		}
	}
	return rc
}

// renderEmpty is renderIn for a cell that holds nothing.
func (s *Session) renderEmpty(x *renderCtx, row, col int) RenderCell {
	return s.renderIn(x, row, col, xlsx.Cell{})
}

// blankCF adds the cells that hold nothing but are coloured by a rule (highlight the blanks, a
// formula that is true for an empty cell) to the cells of a window.
func (s *Session) blankCF(x *renderCtx, sh *xlsx.Sheet, w Range, out []RenderCell) []RenderCell {
	if x == nil || x.cf == nil {
		return out
	}
	e := x.cf
	has := map[uint64]bool{}
	for _, c := range out {
		has[xlsx.Key(c.R, c.C)] = true
	}
	budget := maxCfSynthetic
	win := w.rect()
	for _, rt := range e.rules {
		if !rt.canBeBlank() || !rt.hasStyle {
			continue
		}
		for _, r := range rt.ranges {
			if !r.Intersects(win) {
				continue
			}
			for row := max(r.R1, win.R1); row <= min(r.R2, win.R2); row++ {
				for col := max(r.C1, win.C1); col <= min(r.C2, win.C2); col++ {
					if budget--; budget < 0 {
						return out
					}
					k := xlsx.Key(row, col)
					if _, ok := sh.Cells[k]; ok || has[k] {
						continue
					}
					if cf, _ := e.eval(row, col, xlsx.Cell{}); cf != nil && (cf.Fill != "" || cf.FontColor != "") {
						out = append(out, RenderCell{R: row, C: col, CF: cf, Note: x.notes[k]})
						has[k] = true
					}
				}
			}
		}
	}
	return out
}

// blankMarks adds the cells of a window that hold nothing but carry a note, a threaded comment or a
// drop-down arrow: the grid draws the red corner and the arrow for them.
func (s *Session) blankMarks(x *renderCtx, sh *xlsx.Sheet, w Range, out []RenderCell) []RenderCell {
	if x == nil || (len(x.notes) == 0 && len(x.lists) == 0) {
		return out
	}
	has := make(map[uint64]bool, len(out))
	for _, c := range out {
		has[xlsx.Key(c.R, c.C)] = true
	}
	add := func(row, col int) {
		k := xlsx.Key(row, col)
		if has[k] {
			return
		}
		if _, ok := sh.Cells[k]; ok {
			return
		}
		has[k] = true
		out = append(out, s.renderEmpty(x, row, col))
	}
	for k := range x.notes {
		if row, col := xlsx.Unkey(k); row >= w.R1 && row <= w.R2 && col >= w.C1 && col <= w.C2 {
			add(row, col)
		}
	}
	budget := maxCfSynthetic
	win := w.rect()
	for _, r := range x.lists {
		if !r.Intersects(win) {
			continue
		}
		for row := max(r.R1, win.R1); row <= min(r.R2, win.R2); row++ {
			for col := max(r.C1, win.C1); col <= min(r.C2, win.C2); col++ {
				if budget--; budget < 0 {
					return out
				}
				add(row, col)
			}
		}
	}
	return out
}
