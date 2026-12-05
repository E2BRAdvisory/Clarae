package sheet

import "testing"

func FuzzApplyWave2(f *testing.F) {
	f.Add("defineName", "Tax", "=Sheet1!$A$1", "", 0, 0, 3)
	f.Add("renameName", "Tax", "", "Vat", 0, 0, 0)
	f.Add("deleteName", "Tax", "", "", 0, 0, 0)
	f.Add("setValidation", "list", "a,b", "", 0, 0, 2)
	f.Add("setValidation", "whole", "1", "9", 0, 0, 2)
	f.Add("clearValidation", "", "", "", 0, 0, 2)
	f.Add("addCfRule", "cellIs", "5", "", 0, 0, 3)
	f.Add("addCfRule", "colorScale", "", "", 0, 0, 3)
	f.Add("updateCfRule", "top10", "2", "", 0, 0, 3)
	f.Add("moveCfRule", "", "", "", 0, 0, 3)
	f.Add("addNote", "n", "text", "me", 1, 1, 0)
	f.Add("editNote", "n", "text2", "", 0, 0, 0)
	f.Add("showNote", "", "", "", 0, 0, 0)
	f.Fuzz(func(t *testing.T, op, a, b, c string, row, col, size int) {
		s := newBlank(t)
		_, _ = s.Apply([]Op{set(0, 0, "1"), set(1, 0, "2"), set(2, 0, "=A1+A2"), {Op: "defineName", Name: "Tax", Value: "=1"}}, nil)
		o := Op{Op: op, Name: a, NewName: c, Value: b, Row: row, Col: col, Count: size, Index: size, RuleID: size, Author: c,
			Range:      &Range{row, col, row + size, col + size},
			Validation: &ValidationDTO{Type: a, Operator: c, Formula1: b, Formula2: c, ShowError: true},
			CfRule: &CfRuleDTO{Type: a, Operator: c, Formulas: []string{b}, Text: b, Rank: size, TimePeriod: c, IconSet: c,
				Values: []CfValueDTO{{Type: "min"}, {Type: "max"}}, Colors: []string{"#000000", "#ffffff"}, Style: &CfStyleDTO{Fill: "#ff0000"}}}
		_, _ = s.Apply([]Op{o}, &Window{Range: Range{0, 0, 20, 20}})
		_, _ = s.Query("", Range{0, 0, 20, 20})
		_, _ = s.CheckValue("", row, col, b)
		_, _ = s.ValidationList("", row, col)
		_, _ = s.InvalidCells("", nil)
		_, _ = s.CfRules("", nil)
		_, _ = s.Notes("")
		_, _ = s.Names()
		_, _ = s.Cell("", row, col)
		_, _ = s.Undo(nil)
		_, _ = s.Redo(nil)
		if data, err := s.Serialize(); err == nil {
			if r, err := Open(data, "f.xlsx", Options{}); err == nil {
				_, _ = r.Info()
			}
		}
	})
}
