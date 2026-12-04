package formula

import (
	"strings"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	cases := map[string]string{
		"A1+B2":                       "A1+B2",
		"=SUM(A1:B2,$C$3)":            "SUM(A1:B2,$C$3)",
		"IF(A1>0,\"x\"\"y\",)":        "IF(A1>0,\"x\"\"y\",)",
		"'My Sheet'!A1:B2":            "'My Sheet'!A1:B2",
		"Sheet1!$A:$B":                "Sheet1!$A:$B",
		"1:3":                         "1:3",
		"-A1^2":                       "-A1^2",
		"50%*2":                       "50%*2",
		"SUM((A1:A3,B1:B3))":          "SUM((A1:A3,B1:B3))",
		"A1:A3 B2:B4":                 "A1:A3 B2:B4",
		"{1,2;3,4}":                   "{1,2;3,4}",
		"_xlfn.XLOOKUP(A1,B:B,C:C)":   "XLOOKUP(A1,B:B,C:C)",
		"Table1[[#This Row],[Qty]]*2": "Table1[[#This Row],[Qty]]*2",
		"[1]Sheet1!A1":                "[1]Sheet1!A1",
		"Sheet1:Sheet3!A1":            "Sheet1:Sheet3!A1",
		"#REF!+1":                     "#REF!+1",
		"1E+21":                       "1E+21",
		"LOG10(100)":                  "LOG10(100)",
		"STDEV.S(A1:A5)":              "STDEV.S(A1:A5)",
		"INDEX(A1:C3,2,2):B5":         "INDEX(A1:C3,2,2):B5",
		"MyName+Sheet2!Local":         "MyName+Sheet2!Local",
		"'It''s'!B1":                  "'It''s'!B1",
		"\"a\"&\"b\"":                 "\"a\"&\"b\"",
		"A1<>B1":                      "A1<>B1",
	}
	for in, want := range cases {
		n, err := Parse(in)
		if err != nil {
			t.Errorf("%q: %v", in, err)
			continue
		}
		if got := Print(n, PrintOptions{}); got != want {
			t.Errorf("%q: printed %q, want %q", in, got, want)
		}
	}
}

func TestFilePrefix(t *testing.T) {
	n, _ := Parse("FILTER(A1:A3,B1:B3>1)+IFS(1,2)")
	if got := Print(n, PrintOptions{File: true}); got != "_xlfn._xlws.FILTER(A1:A3,B1:B3>1)+_xlfn.IFS(1,2)" {
		t.Fatal(got)
	}
}

func TestErrors(t *testing.T) {
	for _, in := range []string{"", "1+", "(1", "SUM(1", "\"abc", "A1:", "{1,2;3}", "1 +* 2", "'x", "#BOGUS", "Sheet1!", "A1)"} {
		if _, err := Parse(in); err == nil {
			t.Errorf("%q parsed", in)
		}
	}
	deep := ""
	for i := 0; i < 1000; i++ {
		deep += "("
	}
	if _, err := Parse(deep + "1"); err == nil {
		t.Error("deep nesting parsed")
	}
}

func TestTranslate(t *testing.T) {
	n, _ := Parse("A1+$B2+C$3+SUM(A1:B2)+Sheet2!D4")
	got := Print(Translate(n, 1, 2), PrintOptions{})
	if want := "C2+$B3+E$3+SUM(C2:D3)+Sheet2!F5"; got != want {
		t.Fatalf("got %s want %s", got, want)
	}
	n, _ = Parse("A1")
	if got := Print(Translate(n, -1, 0), PrintOptions{}); got != "#REF!" {
		t.Fatal(got)
	}
}

func TestApplyEdit(t *testing.T) {
	check := func(src, host string, e Edit, want string) {
		t.Helper()
		n, err := Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		if got := Print(ApplyEdit(n, host, e), PrintOptions{}); got != want {
			t.Errorf("%s with %+v: got %s, want %s", src, e, got, want)
		}
	}
	ins := Edit{Sheet: "S", At: 2, Count: 3}
	check("A1+A3+A2:A5", "S", ins, "A1+A6+A2:A8")
	check("A1:A3", "S", ins, "A1:A6")
	check("T!A3", "S", ins, "T!A3")
	check("S!A3", "T", ins, "S!A6")
	check("A:A+2:3", "S", ins, "A:A+2:6")
	del := Edit{Sheet: "S", At: 2, Count: -2}
	check("A3", "S", del, "#REF!")
	check("A5", "S", del, "A3")
	check("A1:A6", "S", del, "A1:A4")
	check("A2:A4", "S", del, "A2:A2")
	check("A3:A4", "S", del, "#REF!")
	check("A4:A6", "S", del, "A3:A4")
	cols := Edit{Sheet: "S", Cols: true, At: 1, Count: 1}
	check("A1+B1+C1:D1+B:C", "S", cols, "A1+C1+D1:E1+C:D")
}

func TestRenameDelete(t *testing.T) {
	n, _ := Parse("Old!A1+'Old'!B1+Other!A1")
	if got := Print(RenameSheet(n, "old", "New sheet"), PrintOptions{}); got != "'New sheet'!A1+'New sheet'!B1+Other!A1" {
		t.Fatal(got)
	}
	n, _ = Parse("Old!A1+A1")
	if got := Print(DeleteSheet(n, "Cur", "old"), PrintOptions{}); got != "#REF!+A1" {
		t.Fatal(got)
	}
}

func TestPrefixedUnknownFunctionKeepsItsSpelling(t *testing.T) {
	for _, src := range []string{"_xlfn.FOO.BAR(1)", "_xlfn._xlws.Zork(A1)", "_xlws.Mixed(1)+_xlfn.IFS(1,2)"} {
		n, err := Parse(src)
		if err != nil {
			t.Fatalf("%q: %v", src, err)
		}
		if got := Print(n, PrintOptions{File: true}); got != src {
			t.Errorf("%q printed as %q", src, got)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{"A1+B2", "SUM(A1:B2)", "'a b'!A1", "{1,2;3,4}", "IF(1,,2)", "A1:A2 B1", "Table1[[#This Row],[x]]", "#N/A", "1:2", "\"q\"\"\"", "-(-(1))"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		n, err := Parse(s)
		if err != nil {
			return
		}
		out := Print(n, PrintOptions{})
		n2, err := Parse(out)
		if err != nil {
			t.Fatalf("printed %q from %q does not parse: %v", out, s, err)
		}
		// A range operator between operands that are not plain references (spaces around a colon,
		// a colon after a number) is not guaranteed to print as the same tree; the property that
		// matters there is that the printed text parses.
		hasRangeOp := false
		Walk(n, func(x Node) {
			if bn, ok := x.(*Binary); ok && bn.Op == ":" {
				hasRangeOp = true
			}
		})
		if hasRangeOp || strings.Contains(s, ": ") || strings.Contains(s, " :") {
			return
		}
		if out2 := Print(n2, PrintOptions{}); out2 != out {
			t.Fatalf("print is not stable: %q then %q", out, out2)
		}
		Translate(n, 3, -2)
		ApplyEdit(n, "S", Edit{Sheet: "S", At: 1, Count: -1})
	})
}
