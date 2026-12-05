package calc

import (
	"testing"
	"time"

	"clarae/apps/desktop/internal/office/sheet/formula"
	"clarae/apps/desktop/internal/office/sheet/numfmt"
)

type fakeSrc struct {
	cells  map[[3]int]Value
	names  map[string]string
	parsed map[string]formula.Node
}

func (f *fakeSrc) Cell(s, r, c int) Value { return f.cells[[3]int{s, r, c}] }
func (f *fakeSrc) SheetID(n string) (int, bool) {
	switch n {
	case "Sheet1":
		return 0, true
	case "Other":
		return 1, true
	}
	return 0, false
}
func (f *fakeSrc) UsedRange(s int) (int, int) {
	mr, mc := -1, -1
	for k := range f.cells {
		if k[0] == s {
			mr, mc = max(mr, k[1]), max(mc, k[2])
		}
	}
	return mr, mc
}
func (f *fakeSrc) DefinedName(n string, s int) (formula.Node, int, bool) {
	if t, ok := f.names[n]; ok {
		if f.parsed == nil {
			f.parsed = map[string]formula.Node{}
		}
		node, done := f.parsed[t]
		if !done {
			node, _ = formula.Parse(t)
			f.parsed[t] = node
		}
		return node, 0, true
	}
	return nil, 0, false
}
func (f *fakeSrc) Date1904() bool         { return false }
func (f *fakeSrc) Now() time.Time         { return time.Date(2024, 3, 5, 12, 0, 0, 0, time.UTC) }
func (f *fakeSrc) Locale() *numfmt.Locale { return numfmt.EN }

func newSrc() *fakeSrc {
	f := &fakeSrc{cells: map[[3]int]Value{}, names: map[string]string{"Total": "Sheet1!$A$1:$A$5"}}
	for i := 0; i < 5; i++ {
		f.cells[[3]int{0, i, 0}] = Number(float64(i + 1))
		f.cells[[3]int{0, i, 1}] = Text([]string{"apple", "banana", "apple", "cherry", "Apple"}[i])
		f.cells[[3]int{0, i, 2}] = Number(float64((i + 1) * 10))
	}
	return f
}

func eval(t *testing.T, src string) Value {
	t.Helper()
	n, err := formula.Parse(src)
	if err != nil {
		t.Fatalf("%s: %v", src, err)
	}
	c := &Ctx{Src: newSrc(), Sheet: 0, Row: 7, Col: 5}
	return EvalFormula(c, n)
}

func TestGolden(t *testing.T) {
	num := Number
	cases := []struct {
		f    string
		want Value
	}{
		{"1+2*3", num(7)}, {"-2^2", num(4)}, {"2^3^2", num(64)}, {"10/4", num(2.5)}, {"1/0", Error(ErrDiv0)},
		{"\"a\"&1&TRUE", Text("a1TRUE")}, {"\"5\"+1", num(6)}, {"\"x\"+1", Error(ErrValue)},
		{"SUM(A1:A5)", num(15)}, {"SUM(Total)", num(15)}, {"SUM(A1:A5,10)", num(25)}, {"SUM(A:A)", num(15)},
		{"AVERAGE(A1:A5)", num(3)}, {"MAX(A1:A5)", num(5)}, {"MIN(C1:C5)", num(10)}, {"COUNT(A1:B5)", num(5)}, {"COUNTA(A1:B5)", num(10)},
		{"COUNTIF(B1:B5,\"apple\")", num(3)}, {"COUNTIF(A1:A5,\">2\")", num(3)}, {"COUNTIF(B1:B5,\"a*\")", num(3)},
		{"COUNTIF(B1:B5,\"<>apple\")", num(2)}, {"SUMIF(B1:B5,\"apple\",C1:C5)", num(90)}, {"SUMIFS(C1:C5,B1:B5,\"apple\",A1:A5,\">1\")", num(80)},
		{"AVERAGEIF(A1:A5,\">=3\")", num(4)}, {"MAXIFS(C1:C5,B1:B5,\"apple\")", num(50)}, {"MINIFS(C1:C5,B1:B5,\"apple\")", num(10)},
		{"SUMPRODUCT(A1:A5,C1:C5)", num(550)}, {"SUMPRODUCT((A1:A5>2)*(C1:C5))", num(120)},
		{"IF(A1>0,\"y\",\"n\")", Text("y")}, {"IFERROR(1/0,\"e\")", Text("e")}, {"IFS(A1>5,1,A1>0,2)", num(2)}, {"SWITCH(2,1,\"a\",2,\"b\",\"z\")", Text("b")},
		{"AND(TRUE,A1=1)", Boolean(true)}, {"OR(FALSE,A1=2)", Boolean(false)}, {"XOR(TRUE,TRUE)", Boolean(false)}, {"NOT(TRUE)", Boolean(false)},
		{"ROUND(2.675,2)", num(2.68)}, {"ROUND(-2.5,0)", num(-3)}, {"ROUNDDOWN(2.99,1)", num(2.9)}, {"ROUNDUP(2.01,1)", num(2.1)}, {"MOD(-3,2)", num(1)},
		{"INT(-1.5)", num(-2)}, {"ABS(-3)", num(3)}, {"POWER(2,10)", num(1024)}, {"SQRT(-1)", Error(ErrNum)}, {"CEILING(2.1,0.5)", num(2.5)},
		{"LEFT(\"hello\",2)", Text("he")}, {"RIGHT(\"hello\",2)", Text("lo")}, {"MID(\"hello\",2,3)", Text("ell")}, {"LEN(\"héllo\")", num(5)},
		{"FIND(\"l\",\"hello\")", num(3)}, {"SEARCH(\"L*O\",\"hello\")", num(3)}, {"SUBSTITUTE(\"a-b-c\",\"-\",\"+\",2)", Text("a-b+c")},
		{"TRIM(\"  a   b \")", Text("a b")}, {"UPPER(\"ab\")", Text("AB")}, {"PROPER(\"hello wORLD\")", Text("Hello World")},
		{"TEXT(1234.5,\"#,##0.00\")", Text("1,234.50")}, {"TEXT(45000,\"yyyy-mm-dd\")", Text("2023-03-15")}, {"VALUE(\"12.5\")", num(12.5)},
		{"CONCAT(A1:A3)", Text("123")}, {"TEXTJOIN(\"-\",TRUE,A1:A3)", Text("1-2-3")}, {"REPT(\"ab\",3)", Text("ababab")},
		{"DATE(2023,3,15)", num(45000)}, {"YEAR(45000)", num(2023)}, {"MONTH(45000)", num(3)}, {"DAY(45000)", num(15)}, {"WEEKDAY(45000)", num(4)},
		{"EDATE(45000,1)", num(45031)}, {"EOMONTH(45000,0)", num(45016)}, {"DATEDIF(44927,45000,\"M\")", num(2)}, {"NETWORKDAYS(45000,45006)", num(5)},
		{"TODAY()", num(45356)}, {"DAYS(45010,45000)", num(10)},
		{"VLOOKUP(3,A1:C5,3,FALSE)", num(30)}, {"VLOOKUP(\"banana\",B1:C5,2,0)", num(20)}, {"VLOOKUP(3.5,A1:C5,3)", num(30)}, {"VLOOKUP(9,A1:C5,3,FALSE)", Error(ErrNA)},
		{"INDEX(C1:C5,3)", num(30)}, {"INDEX(A1:C5,2,3)", num(20)}, {"MATCH(\"cherry\",B1:B5,0)", num(4)}, {"MATCH(3,A1:A5)", num(3)},
		{"XLOOKUP(\"cherry\",B1:B5,C1:C5)", num(40)}, {"XLOOKUP(\"zzz\",B1:B5,C1:C5,\"none\")", Text("none")}, {"XMATCH(4,A1:A5)", num(4)},
		{"CHOOSE(2,\"a\",\"b\")", Text("b")}, {"OFFSET(A1,2,0)", num(3)}, {"INDIRECT(\"A2\")", num(2)}, {"ROW(A3)", num(3)}, {"COLUMNS(A1:C2)", num(3)},
		{"SUM(INDEX(A1:C5,0,3))", num(150)}, {"SUM(A1:INDEX(A1:A5,3))", num(6)},
		{"MEDIAN(A1:A5)", num(3)}, {"STDEV.P(A1:A5)", num(1.4142135623730951)}, {"LARGE(A1:A5,2)", num(4)}, {"SMALL(A1:A5,2)", num(2)},
		{"RANK(5,A1:A5)", num(1)}, {"ISNUMBER(A1)", Boolean(true)}, {"ISBLANK(Z9)", Boolean(true)}, {"ISERROR(1/0)", Boolean(true)}, {"Z9+1", num(1)},
		{"NOSUCH(1)", Error(ErrName)}, {"Missing+1", Error(ErrName)}, {"#N/A", Error(ErrNA)}, {"IFERROR(NA(),0)", num(0)},
		{"1=1", Boolean(true)}, {"\"a\"=\"A\"", Boolean(true)}, {"\"a\"<\"b\"", Boolean(true)}, {"1<\"a\"", Boolean(true)},
		{"ROWS(Sheet1!A1:A10)", num(10)}, {"COUNTBLANK(A1:A10)", num(5)}, {"SUM(Other!A1)", num(0)},
	}
	for _, c := range cases {
		got := eval(t, c.f)
		if !got.Equal(c.want) && !(got.K == Num && c.want.K == Num && abs(got.N-c.want.N) < 1e-9) {
			t.Errorf("%s = %+v (%s), want %+v (%s)", c.f, got, got.Display(nil), c.want, c.want.Display(nil))
		}
	}
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

func TestUnsupportedAndExternal(t *testing.T) {
	c := &Ctx{Src: newSrc()}
	n, _ := formula.Parse("CUBEVALUE(1)")
	EvalFormula(c, n)
	if !c.Unsupported {
		t.Fatal("an unknown function must be flagged unsupported")
	}
	c = &Ctx{Src: newSrc()}
	n, _ = formula.Parse("WEBSERVICE(\"http://x\")")
	EvalFormula(c, n)
	if !c.External {
		t.Fatal("WEBSERVICE must be flagged")
	}
	c = &Ctx{Src: newSrc()}
	n, _ = formula.Parse("[1]Sheet1!A1+1")
	EvalFormula(c, n)
	if !c.External {
		t.Fatal("external ref must be flagged")
	}
}

func TestArrays(t *testing.T) {
	c := &Ctx{Src: newSrc()}
	for f, rows := range map[string]int{"SEQUENCE(4)": 4, "SORT(A1:A5,1,-1)": 5, "UNIQUE(B1:B5)": 3, "FILTER(A1:A5,A1:A5>2)": 3} {
		n, _ := formula.Parse(f)
		v := EvalArray(c, n)
		if v.K != Arr || v.Array().Rows != rows {
			t.Errorf("%s: %+v", f, v)
		}
	}
	n, _ := formula.Parse("SORT(A1:A5,1,-1)")
	if v := EvalArray(c, n); v.Array().At(0, 0).N != 5 {
		t.Fatal("sort order")
	}
}

func id(r, c int) CellID { return NewCellID(0, r, c) } //nolint:unparam // reads better with the row

func TestGraphOrderAndCycles(t *testing.T) {
	g := NewGraph()
	// B1 = A1, C1 = B1 + A1, D1 = SUM(A1:C1), E1 = E1 (cycle), F1 = E1
	g.Set(id(0, 1), Deps{Cells: []CellID{id(0, 0)}}, false)
	g.Set(id(0, 2), Deps{Cells: []CellID{id(0, 1), id(0, 0)}}, false)
	g.Set(id(0, 3), Deps{Ranges: []Rect{{0, 0, 0, 0, 2}}}, false)
	g.Set(id(0, 4), Deps{Cells: []CellID{id(0, 4)}}, false)
	g.Set(id(0, 5), Deps{Cells: []CellID{id(0, 4)}}, false)
	order, cyc := g.Plan(nil, []CellID{id(0, 0)}, false)
	pos := map[CellID]int{}
	for i, o := range order {
		pos[o] = i
	}
	if len(order) != 3 || pos[id(0, 1)] > pos[id(0, 2)] || pos[id(0, 2)] > pos[id(0, 3)] {
		t.Fatalf("order %v", order)
	}
	if len(cyc) != 0 {
		t.Fatal("unexpected cycle", cyc)
	}
	_, cyc = g.Plan([]CellID{id(0, 4)}, nil, false)
	if len(cyc) != 2 {
		t.Fatalf("cycle %v", cyc)
	}
	g.Set(id(0, 1), Deps{}, false) // B1 becomes a constant formula: A1 no longer reaches it
	order, _ = g.Plan(nil, []CellID{id(0, 0)}, false)
	for _, o := range order {
		if o == id(0, 1) {
			t.Fatal("stale edge")
		}
	}
}

func TestExtract(t *testing.T) {
	n, _ := formula.Parse("SUM(A1:B2,Total)+Other!C3+OFFSET(A1,1,1)")
	d, vol := Extract(newSrc(), 0, n)
	if !vol || len(d.Cells) != 2 || len(d.Ranges) != 2 {
		t.Fatalf("%+v %v", d, vol)
	}
}

func FuzzEval(f *testing.F) {
	for _, s := range []string{"SUM(A1:A5)", "VLOOKUP(1,A1:C5,2,0)", "TEXT(1,\"0.0\")", "A1:A5*2", "SORT(A1:A5)", "INDEX(A1:C5,0,0)", "OFFSET(A1,-1,0)"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		n, err := formula.Parse(s)
		if err != nil {
			return
		}
		c := &Ctx{Src: newSrc()}
		EvalArray(c, n)
	})
}
