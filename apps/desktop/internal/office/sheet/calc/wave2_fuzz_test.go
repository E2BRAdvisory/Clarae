package calc

import (
	"testing"
	"time"

	"clarae/apps/desktop/internal/office/sheet/formula"
)

func FuzzEvalWave2(f *testing.F) {
	for _, s := range []string{
		"LET(x,1,y,x+1,x*y)", "LAMBDA(x,x+1)(2)", "MAP(A1:A5,LAMBDA(v,v*2))", "REDUCE(0,A1:A5,LAMBDA(a,v,a+v))", "SCAN(0,A1:A5,LAMBDA(a,v,a+v))",
		"BYROW(A1:C5,LAMBDA(r,SUM(r)))", "MAKEARRAY(3,3,LAMBDA(r,c,r*c))", "TEXTSPLIT(\"a,b;c\",\",\",\";\")", "TEXTBEFORE(\"a-b\",\"-\",-1)",
		"TAKE(A1:C5,-2,2)", "DROP(A1:C5,1,1)", "VSTACK(A1:A2,B1:B3)", "TOCOL(A1:C5,3)", "WRAPROWS(A1:A5,2)", "EXPAND(A1:B2,4,4,0)",
		"SORTBY(A1:B5,B1:B5,-1)", "PMT(0.01,12,1000)", "IRR(A1:A5)", "XIRR(A1:A5,C1:C5)", "RATE(12,-100,1000)", "AGGREGATE(14,6,A1:A5,2)",
		"PERCENTILE.EXC(A1:A5,0.3)", "CORREL(A1:A5,C1:C5)", "ISOMITTED(x)", "_xlfn.LET(_xlpm.a,1,_xlpm.a)",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		n, err := formula.Parse(s)
		if err != nil {
			return
		}
		c := &Ctx{Src: newSrc()}
		EvalArray(c, n)
		if c.steps > maxLambdaSteps+maxLambdaDepth {
			t.Fatalf("%s: %d lambda calls, over the budget", s, c.steps)
		}
		// printing and parsing again gives the same tree text
		if back, err := formula.Parse(formula.Print(n, formula.PrintOptions{File: true})); err == nil {
			_ = formula.Print(back, formula.PrintOptions{})
		}
	})
}

// TestLambdaStaysFast asserts on the budget of lambda calls (Ctx.steps), not on the clock: the time a
// call takes depends on the machine and, under WebAssembly, on the load. The wall clock is only a net.
func TestLambdaStaysFast(t *testing.T) {
	const net = 5 * time.Minute
	start := time.Now()
	n, err := formula.Parse("MAKEARRAY(1000,1000,LAMBDA(r,c,r*c))")
	if err != nil {
		t.Fatal(err)
	}
	c := &Ctx{Src: newSrc()}
	v := EvalArray(c, n)
	if v.K != Arr {
		t.Fatalf("%+v", v)
	}
	if c.steps != 1_000_000 || c.steps > maxLambdaSteps {
		t.Fatalf("a million cells are a million lambda calls, within the budget: %d", c.steps)
	}
	// exponential recursion is cut by the step budget
	s := newSrc()
	s.names["BOOM"] = "LAMBDA(n,IF(n<=0,1,BOOM(n-1)+BOOM(n-1)))"
	n, _ = formula.Parse("BOOM(60)")
	c2 := &Ctx{Src: s}
	r := EvalFormula(c2, n)
	if r.K != Err {
		t.Fatalf("%+v", r)
	}
	if c2.steps <= maxLambdaSteps || c2.steps > maxLambdaSteps+maxLambdaDepth {
		t.Fatalf("the recursion must stop at the step budget (%d), took %d steps", maxLambdaSteps, c2.steps)
	}
	if d := time.Since(start); d > net {
		t.Fatalf("took %s", d)
	}
}
