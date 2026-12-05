package xlsx

import (
	"reflect"
	"strings"
	"testing"
)

func TestAutoFilterRoundTrip(t *testing.T) {
	raw := `<autoFilter ref="B2:E20"><filterColumn colId="0"><filters blank="1"><filter val="a &amp; b"/><filter val="c"/></filters></filterColumn>` +
		`<filterColumn colId="1" hiddenButton="1"/>` +
		`<filterColumn colId="2"><customFilters and="1"><customFilter operator="greaterThanOrEqual" val="5"/><customFilter operator="lessThan" val="9"/></customFilters></filterColumn>` +
		`<filterColumn colId="3"><customFilters><customFilter val="*mid~*dle*"/></customFilters></filterColumn><sortState ref="B3:E20"><sortCondition ref="B3:B20"/></sortState></autoFilter>`
	af, err := parseAutoFilter([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if af.Range != (Rect{1, 1, 19, 4}) || len(af.Columns) != 4 {
		t.Fatalf("%+v", af)
	}
	c0, c2, c3 := af.Columns[0], af.Columns[2], af.Columns[3]
	if c0.Col != 1 || !c0.Blank || !reflect.DeepEqual(c0.Values, []string{"a & b", "c"}) {
		t.Fatalf("%+v", c0)
	}
	if !af.Columns[1].HiddenButton || af.Columns[1].Active() {
		t.Fatalf("%+v", af.Columns[1])
	}
	if !c2.And || len(c2.Conds) != 2 || c2.Conds[0] != (FilterCond{CondGreaterOrEqual, "5"}) || c2.Conds[1] != (FilterCond{CondLess, "9"}) {
		t.Fatalf("%+v", c2)
	}
	if len(c3.Conds) != 1 || c3.Conds[0] != (FilterCond{CondContains, "mid*dle"}) {
		t.Fatalf("an escaped star is a plain star: %+v", c3)
	}
	out, err := af.bytes()
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != raw {
		t.Fatalf("\n got %s\nwant %s", out, raw)
	}
}

func TestAutoFilterKeepsWhatItCannotEvaluate(t *testing.T) {
	for name, col := range map[string]string{
		"top10":       `<filterColumn colId="0"><top10 val="3"/></filterColumn>`,
		"color":       `<filterColumn colId="0"><colorFilter dxfId="1"/></filterColumn>`,
		"dates":       `<filterColumn colId="0"><filters><dateGroupItem year="2024" dateTimeGrouping="year"/></filters></filterColumn>`,
		"dynamic":     `<filterColumn colId="0"><dynamicFilter type="today"/></filterColumn>`,
		"middle star": `<filterColumn colId="0"><customFilters><customFilter val="a*b"/></customFilters></filterColumn>`,
		"question":    `<filterColumn colId="0"><customFilters><customFilter val="a?"/></customFilters></filterColumn>`,
		"not begins":  `<filterColumn colId="0"><customFilters><customFilter operator="notEqual" val="a*"/></customFilters></filterColumn>`,
		"extra attr":  `<filterColumn colId="0" extra="1"><filters><filter val="a"/></filters></filterColumn>`,
		"empty list":  `<filterColumn colId="0"><filters/></filterColumn>`,
	} {
		raw := `<autoFilter ref="A1:B5">` + col + `</autoFilter>`
		af, err := parseAutoFilter([]byte(raw))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(af.Columns) != 1 || !af.Columns[0].Unsupported() || !af.Columns[0].Active() {
			t.Errorf("%s: %+v", name, af.Columns)
			continue
		}
		out, _ := af.bytes()
		if string(out) != raw {
			t.Errorf("%s: not kept: %s", name, out)
		}
		// a moved range renumbers the column but keeps the criterion
		af.Retarget(Rect{0, 0, 9, 3})
		out, _ = af.bytes()
		if !strings.Contains(string(out), col) || !strings.Contains(string(out), `ref="A1:D10"`) {
			t.Errorf("%s: %s", name, out)
		}
	}
}

func TestAutoFilterWildcardsRoundTrip(t *testing.T) {
	for _, v := range []string{"plain", "with * star", "q?", "tilde~", "~*", "*", "a*b", ""} {
		for _, op := range []string{CondEqual, CondNotEqual, CondContains, CondNotContains, CondBeginsWith, CondEndsWith} {
			if v == "" {
				continue
			}
			af := &AutoFilter{Range: Rect{0, 0, 5, 1}}
			af.SetColumn(FilterColumn{Col: 1, Conds: []FilterCond{{op, v}}})
			raw, err := af.bytes()
			if err != nil {
				t.Fatal(err)
			}
			back, err := parseAutoFilter(raw)
			if err != nil || len(back.Columns) != 1 || back.Columns[0].Unsupported() || back.Columns[0].Conds[0] != (FilterCond{op, v}) {
				t.Errorf("%s %q: %s -> %+v", op, v, raw, back)
			}
		}
	}
}

func TestAutoFilterBadInput(t *testing.T) {
	for _, raw := range []string{`<autoFilter/>`, `<autoFilter ref="nonsense"/>`, `<autoFilter ref="A1:B2"`, `not xml`} {
		if _, err := parseAutoFilter([]byte(raw)); err == nil {
			t.Errorf("%q accepted", raw)
		}
	}
	// a huge list is bounded: the column is kept as XML instead of growing the model
	var b strings.Builder
	b.WriteString(`<autoFilter ref="A1:A9"><filterColumn colId="0"><filters>`)
	for i := 0; i < MaxFilterValues+5; i++ {
		b.WriteString(`<filter val="x"/>`)
	}
	b.WriteString(`</filters></filterColumn></autoFilter>`)
	af, err := parseAutoFilter([]byte(b.String()))
	if err != nil || !af.Columns[0].Unsupported() {
		t.Fatalf("%v", err)
	}
	if err := ValidateFilterColumn(FilterColumn{Col: 0, Values: make([]string, MaxFilterValues+1)}); err == nil {
		t.Fatal("too many values")
	}
}

func TestTabColorKeepsSheetPr(t *testing.T) {
	s := &Sheet{}
	var err error
	s.doc, err = splitDoc([]byte(`<worksheet><sheetPr><pageSetUpPr fitToPage="1"/></sheetPr><sheetData/></worksheet>`))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetTabColor("#0a1B2c"); err != nil {
		t.Fatal(err)
	}
	if got := s.doc.child("sheetPr").raw; string(got) != `<sheetPr><tabColor rgb="FF0A1B2C"/><pageSetUpPr fitToPage="1"/></sheetPr>` {
		t.Fatalf("%s", got)
	}
	if s.TabColor() != "0A1B2C" {
		t.Fatal(s.TabColor())
	}
	if err := s.SetTabColor(""); err != nil {
		t.Fatal(err)
	}
	if got := s.doc.child("sheetPr").raw; string(got) != `<sheetPr><pageSetUpPr fitToPage="1"/></sheetPr>` {
		t.Fatalf("%s", got)
	}
	// no sheetPr at all
	s.doc, _ = splitDoc([]byte(`<worksheet><dimension ref="A1"/><sheetData/></worksheet>`))
	_ = s.SetTabColor("112233")
	if string(s.doc.bytes()) != `<worksheet><sheetPr><tabColor rgb="FF112233"/></sheetPr><dimension ref="A1"/><sheetData/></worksheet>` {
		t.Fatalf("%s", s.doc.bytes())
	}
	// a theme color is not reported and is replaced when set
	s.doc, _ = splitDoc([]byte(`<worksheet><sheetPr><tabColor theme="4"/></sheetPr><sheetData/></worksheet>`))
	if s.TabColor() != "" {
		t.Fatal("theme")
	}
	if s.SetTabColor("zzz") == nil {
		t.Fatal("bad color")
	}
}

func FuzzAutoFilter(f *testing.F) {
	f.Add([]byte(`<autoFilter ref="A1:C9"><filterColumn colId="1"><filters blank="1"><filter val="x"/></filters></filterColumn></autoFilter>`))
	f.Add([]byte(`<autoFilter ref="B2:B3"><filterColumn colId="0"><customFilters and="1"><customFilter operator="lessThan" val="3"/><customFilter val="*a*"/></customFilters></filterColumn><extLst/></autoFilter>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		af, err := parseAutoFilter(data)
		if err != nil {
			return
		}
		out, err := af.bytes()
		if err != nil {
			return
		}
		back, err := parseAutoFilter(out)
		if err != nil {
			t.Fatalf("what was written cannot be read: %v\n%s", err, out)
		}
		again, _ := back.bytes()
		if string(again) != string(out) {
			t.Fatalf("not stable:\n%s\n%s", out, again)
		}
	})
}
