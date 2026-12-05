package calc

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/sheet/formula"
)

// show renders a result: a scalar as its display text, an array as rows joined by ";" and cells by ",".
func show(v Value) string {
	if v.K != Arr {
		if v.K == Num {
			return fmt.Sprintf("%.6g", v.N)
		}
		return v.Display(nil)
	}
	a := v.Array()
	var rows []string
	for i := 0; i < a.Rows; i++ {
		var cells []string
		for j := 0; j < a.Cols; j++ {
			cells = append(cells, show(a.At(i, j)))
		}
		rows = append(rows, strings.Join(cells, ","))
	}
	return strings.Join(rows, ";")
}

func evalWith(t *testing.T, src string) Value {
	t.Helper()
	n, err := formula.Parse(src)
	if err != nil {
		t.Fatalf("%s: %v", src, err)
	}
	s := newSrc()
	s.names["DBL"] = "LAMBDA(x,x*2)"
	s.names["DIVE"] = "LAMBDA(n,IF(n<=0,0,Dive(n-1)+1))"
	s.names["FACT"] = "LAMBDA(n,IF(n<=1,1,n*Fact(n-1)))"
	c := &Ctx{Src: s, Sheet: 0, Row: 7, Col: 5}
	return EvalArray(c, n)
}

func TestWave2Golden(t *testing.T) {
	// The reference values are the worked examples of the public function documentation.
	cases := []struct{ f, want string }{
		// financial
		{"PMT(0.08/12,10,10000)", "-1037.03"},
		{"FV(0.06/12,10,-200,-500,1)", "2581.4"},
		{"PV(0.08/12,12*20,500,0,0)", "-59777.1"},
		{"NPER(0.12/12,-100,-1000,10000,1)", "59.6739"},
		{"RATE(4*12,-200,8000)", "0.00770147"},
		{"IPMT(0.1/12,1,36,8000)", "-66.6667"},
		{"PPMT(0.1/12,1,24,200000)", "-7562.32"},
		{"NPV(0.1,-10000,3000,4200,6800)", "1188.44"},
		{"IRR({-70000,12000,15000,18000,21000,26000})", "0.0866309"},
		{"XNPV(0.09,{-10000,2750,4250,3250,2750},{39448,39508,39751,39859,39904})", "2086.65"},
		{"XIRR({-10000,2750,4250,3250,2750},{39448,39508,39751,39859,39904})", "0.373363"},
		{"MIRR({-120000,39000,30000,21000,37000,46000},0.1,0.12)", "0.126094"},
		{"SLN(30000,7500,10)", "2250"},
		{"SYD(30000,7500,10,1)", "4090.91"},
		{"DDB(2400,300,10,1,2)", "480"},
		{"DDB(2400,300,10,10)", "22.1225"},
		{"DB(1000000,100000,6,1,7)", "186083"},
		{"DB(1000000,100000,6,2,7)", "259639"},
		{"EFFECT(0.0525,4)", "0.0535427"},
		{"NOMINAL(0.0535427,4)", "0.0525"},
		{"PMT(0,10,1000)", "-100"},
		{"PMT(0.05,0,100)", "#NUM!"},
		{"IRR({1,2,3})", "#NUM!"},
		// lambda
		{"LET(x,2,y,3,x*y)", "6"},
		{"LET(x,2,x,x+1,x*10)", "30"},
		{"LAMBDA(x,x+1)(3)", "4"},
		{"LAMBDA(x,y,x*y)(3,4)", "12"},
		{"MAP({1,2,3},LAMBDA(x,x*2))", "2,4,6"},
		{"MAP({1,2},{10,20},LAMBDA(a,b,a+b))", "11,22"},
		{"REDUCE(0,{1,2,3},LAMBDA(a,v,a+v))", "6"},
		{"SCAN(0,{1,2,3},LAMBDA(a,v,a+v))", "1,3,6"},
		{"BYROW({1,2;3,4},LAMBDA(r,SUM(r)))", "3;7"},
		{"BYCOL({1,2;3,4},LAMBDA(c,SUM(c)))", "4,6"},
		{"MAKEARRAY(2,2,LAMBDA(r,c,r*c))", "1,2;2,4"},
		{"LAMBDA(a,b,IF(ISOMITTED(b),a,a+b))(1)", "1"},
		{"LAMBDA(a,b,IF(ISOMITTED(b),a,a+b))(1,2)", "3"},
		{"LET(f,LAMBDA(x,x+1),f(3))", "4"},
		{"LET(k,10,LAMBDA(x,x+k)(1))", "11"},
		{"Dbl(4)", "8"},
		{"Fact(5)", "120"},
		{"LET(x,5,Dbl(1))", "2"},
		{"LET(n,5,Fact(3))", "6"},
		{"MAKEARRAY(1E300,2,LAMBDA(r,c,r))", "#CALC!"},
		{"MAKEARRAY(1E300,1E300,LAMBDA(r,c,r))", "#CALC!"},
		{"MAKEARRAY(0.5,2,LAMBDA(r,c,r))", "#VALUE!"},
		{"EXPAND({1},1E300,1E300)", "#CALC!"},
		{"WRAPROWS({1,2,3},1E300)", "#CALC!"},
		{"TAKE({1,2},-1E300)", "1,2"},
		{"DDB(100,10,1E300,2000000)", "#NUM!"},
		{"DB(100,10,1E300,2000000)", "#NUM!"},
		{"RATE(12,100,1000)", "#NUM!"},
		{"Fact(150)", "5.71338e+262"},
		{"Dive(300)", "300"},
		{"Dive(900)", "#CALC!"},
		{"LAMBDA(x,x)", "#CALC!"},
		{"LAMBDA(x,x)(1,2)", "#VALUE!"},
		// text and arrays
		{"TEXTSPLIT(\"a,b;c,d\",\",\",\";\")", "a,b;c,d"},
		{"TEXTSPLIT(\"a,,b\",\",\",,TRUE)", "a,b"},
		{"TEXTSPLIT(\"a,b;c\",\",\",\";\",,,\"-\")", "a,b;c,-"},
		{"TEXTBEFORE(\"Red riding hood's red hood\",\"red\")", "Red riding hood's "},
		{"TEXTBEFORE(\"Red riding hood's red hood\",\"red\",,1)", ""},
		{"TEXTAFTER(\"Red riding hood's red hood\",\"red\")", " hood"},
		{"TEXTAFTER(\"a-b-c\",\"-\",-1)", "c"},
		{"TEXTBEFORE(\"a-b-c\",\"-\",2)", "a-b"},
		{"TEXTBEFORE(\"a-b\",\"x\")", "#N/A"},
		{"TEXTBEFORE(\"a-b\",\"x\",,,,\"none\")", "none"},
		{"TEXTAFTER(\"a-b\",\"-\",3)", "#N/A"},
		{"TEXTAFTER(\"a-b\",\"-\",10)", "#VALUE!"},
		{"VSTACK({1,2},{3;4})", "1,2;3,#N/A;4,#N/A"},
		{"HSTACK({1;2},{3,4})", "1,3,4;2,#N/A,#N/A"},
		{"TAKE({1,2,3;4,5,6},1,-2)", "2,3"},
		{"TAKE({1,2,3;4,5,6},-1)", "4,5,6"},
		{"DROP({1,2,3;4,5,6},1)", "4,5,6"},
		{"DROP({1,2,3;4,5,6},,1)", "2,3;5,6"},
		{"DROP({1,2},2)", "#CALC!"},
		{"CHOOSECOLS({1,2,3;4,5,6},3,1)", "3,1;6,4"},
		{"CHOOSEROWS({1,2;3,4;5,6},-1,1)", "5,6;1,2"},
		{"CHOOSEROWS({1,2},3)", "#VALUE!"},
		{"TOCOL({1,2;3,4})", "1;2;3;4"},
		{"TOCOL({1,2;3,4},,TRUE)", "1;3;2;4"},
		{"TOROW({1,2;3,4})", "1,2,3,4"},
		{"TOCOL({1,#N/A,3},2)", "1;3"},
		{"WRAPROWS({1,2,3,4,5},2)", "1,2;3,4;5,#N/A"},
		{"WRAPCOLS({1,2,3,4,5},2,0)", "1,3,5;2,4,0"},
		{"EXPAND({1,2},2,3,0)", "1,2,0;0,0,0"},
		{"SORTBY({\"b\";\"a\";\"c\"},{2;1;3})", "a;b;c"},
		{"SORTBY({\"b\";\"a\";\"c\"},{2;1;3},-1)", "c;b;a"},
		{"SORTBY({1;2;3;4},{1;1;0;0},-1,{4;3;2;1},1)", "2;1;4;3"},
		{"XMATCH(3,{1,2,3})", "3"},
		// statistics
		{"PERCENTILE.EXC({1,2,3,6,6,6,7,8,9},0.25)", "2.5"},
		{"PERCENTILE.EXC({1,2,3},0.9)", "#NUM!"},
		{"QUARTILE.EXC({1,2,3,6,6,6,7,8,9},1)", "2.5"},
		{"QUARTILE.EXC({1,2,3,6,6,6,7,8,9},3)", "7.5"},
		{"RANK.AVG(2,{1,2,2,3})", "2.5"},
		{"RANK.AVG(3,{1,2,2,3},1)", "4"},
		{"CORREL({3,2,4,5,6},{9,7,12,15,17})", "0.997054"},
		{"SLOPE({2,3,9,1,8,7,5},{6,5,11,7,5,4,4})", "0.305556"},
		{"INTERCEPT({2,3,9,1,8},{6,5,11,7,5})", "0.0483871"},
		{"FORECAST.LINEAR(30,{6,7,9,15,21},{20,28,31,38,40})", "10.6073"},
		{"FORECAST(30,{6,7,9,15,21},{20,28,31,38,40})", "10.6073"},
		{"AGGREGATE(9,6,{1,2,#N/A,4})", "7"},
		{"AGGREGATE(9,4,{1,2,#N/A,4})", "#N/A"},
		{"AGGREGATE(14,6,{1,#N/A,3},1)", "3"},
		{"AGGREGATE(12,0,{1,5,3})", "3"},
		{"AGGREGATE(19,0,{1,2,3,6,6,6,7,8,9},3)", "7.5"},
		{"AGGREGATE(99,0,{1})", "#VALUE!"},
	}
	for _, tc := range cases {
		if got := show(evalWith(t, tc.f)); got != tc.want {
			t.Errorf("%s = %s, want %s", tc.f, got, tc.want)
		}
	}
}

func TestInvokePrintsAndParses(t *testing.T) {
	for _, src := range []string{"LAMBDA(x,x+1)(3)", "LET(a,1,a+1)", "LAMBDA(x,y,x*y)(2,3)"} {
		n, err := formula.Parse(src)
		if err != nil {
			t.Fatal(src, err)
		}
		if got := formula.Print(n, formula.PrintOptions{}); got != src {
			t.Errorf("%s printed as %s", src, got)
		}
		file := formula.Print(n, formula.PrintOptions{File: true})
		if !strings.Contains(file, "_xlfn.") || (strings.Contains(src, "x") || strings.Contains(src, "a,")) && !strings.Contains(file, "_xlpm.") {
			t.Errorf("%s written as %s", src, file)
		}
		back, err := formula.Parse(file)
		if err != nil {
			t.Fatal(file, err)
		}
		if got := formula.Print(back, formula.PrintOptions{}); got != src {
			t.Errorf("round trip of %s gives %s (%s)", src, got, file)
		}
	}
	// Excel's own spelling evaluates.
	if got := show(evalWith(t, "_xlfn.LET(_xlpm.x,2,_xlpm.x*3)")); got != "6" {
		t.Errorf("file spelling: %s", got)
	}
}

func TestLambdaLimits(t *testing.T) {
	// A runaway recursion ends in an error, not in a hang or a crash.
	s := newSrc()
	s.names["LOOP"] = "LAMBDA(n,Loop(n+1))"
	n, _ := formula.Parse("Loop(1)")
	v := EvalFormula(&Ctx{Src: s}, n)
	if v.K != Err {
		t.Fatalf("got %+v", v)
	}
	big := evalWith(t, "MAKEARRAY(2000,2000,LAMBDA(r,c,r))")
	if big.K != Err {
		t.Fatalf("a huge MAKEARRAY must be refused: %+v", big)
	}
	if v := show(evalWith(t, "SEQUENCE(3)")); v != "1;2;3" {
		t.Fatal(v)
	}
	_ = math.Pi
}

func TestFinanceSolversAgree(t *testing.T) {
	// RATE and NPER are the inverses of PMT and FV.
	r := evalWith(t, "RATE(NPER(0.01,-100,1000),-100,1000)")
	if r.K != Num || math.Abs(r.N-0.01) > 1e-7 {
		t.Fatalf("%+v", r)
	}
	i := evalWith(t, "IRR({-100,0,0,0,150})")
	if i.K != Num || math.Abs(math.Pow(1+i.N, 4)-1.5) > 1e-9 {
		t.Fatalf("%+v", i)
	}
	// Principal plus interest is the payment, in every period of both timings.
	for _, typ := range []string{"0", "1"} {
		for p := 1; p <= 12; p++ {
			f := fmt.Sprintf("PPMT(0.01,%d,12,5000,0,%s)+IPMT(0.01,%d,12,5000,0,%s)-PMT(0.01,12,5000,0,%s)", p, typ, p, typ, typ)
			if v := evalWith(t, f); v.K != Num || math.Abs(v.N) > 1e-9 {
				t.Errorf("%s = %+v", f, v)
			}
		}
	}
}

func TestExtractFollowsLambdaNames(t *testing.T) {
	s := newSrc()
	s.names["SCALED"] = "LAMBDA(x,x*Sheet1!$A$1)"
	n, _ := formula.Parse("SCALED(B1)")
	d, _ := Extract(s, 0, n)
	found := map[CellID]bool{}
	for _, c := range d.Cells {
		found[c] = true
	}
	if !found[NewCellID(0, 0, 0)] || !found[NewCellID(0, 0, 1)] {
		t.Fatalf("a lambda name's body is a dependency: %+v", d.Cells)
	}
}
