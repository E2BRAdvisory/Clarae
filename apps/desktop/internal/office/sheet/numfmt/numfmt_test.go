package numfmt

import "testing"

func TestFormats(t *testing.T) {
	cases := []struct {
		code string
		v    float64
		want string
		loc  *Locale
	}{
		{"General", 1234.5, "1234.5", EN},
		{"General", 0.1 + 0.2, "0.3", EN},
		{"General", 1234.5, "1234,5", IT},
		{"General", 123456789012, "1.23457E+11", EN},
		{"General", 0.00000000012, "1.2E-10", EN},
		{"General", -3, "-3", EN},
		{"0", 2.5, "3", EN},
		{"0.00", 2.675, "2.68", EN},
		{"0.00", -1.005, "-1.01", EN},
		{"#,##0", 1234567.891, "1,234,568", EN},
		{"#,##0.00", 1234567.891, "1.234.567,89", IT},
		{"#,##0.00", 0, "0.00", EN},
		{"#.##", 0.5, ".5", EN},
		{"0.0#", 0.5, "0.5", EN},
		{"#", 0, "", EN},
		{"0%", 0.256, "26%", EN},
		{"0.00%", 0.0256, "2.56%", EN},
		{"0.00E+00", 12345.678, "1.23E+04", EN},
		{"0.0E+0", 0.000123, "1.2E-4", EN},
		{"##0.0E+0", 12345, "12.3E+3", EN},
		{"0,", 1234567, "1235", EN},
		{"0.0,,\"M\"", 1234567, "1.2M", EN},
		{"000-0000", 5551234, "555-1234", EN},
		{"00000", 42, "00042", EN},
		{"\"$\"#,##0.00", 1234.5, "$1,234.50", EN},
		{"[$€-407] #,##0.00", 1234.5, "€ 1,234.50", EN},
		{"#,##0;(#,##0)", -1234, "(1,234)", EN},
		{"#,##0;[Red]-#,##0", -1234, "-1,234", EN},
		{"0;-0;\"zero\"", 0, "zero", EN},
		{"[>100]\"big\";\"small\"", 500, "big", EN},
		{"[>100]\"big\";\"small\"", 5, "small", EN},
		{"# ?/?", 3.5, "3 1/2", EN},
		{"# ??/??", 0.3333, " 1/3 ", EN},
		{"?/8", 0.5, "4/8", EN},
		{"yyyy-mm-dd", 45000, "2023-03-15", EN},
		{"d/m/yy", 45000, "15/3/23", EN},
		{"dddd d mmmm yyyy", 45000, "Wednesday 15 March 2023", EN},
		{"dddd d mmmm yyyy", 45000, "mercoledì 15 marzo 2023", IT},
		{"mmm-yy", 45000, "Mar-23", EN},
		{"h:mm AM/PM", 0.75, "6:00 PM", EN},
		{"h:mm:ss", 0.5 + 1.0/86400, "12:00:01", EN},
		{"hh:mm:ss.00", 0.5, "12:00:00.00", EN},
		{"[h]:mm:ss", 1.5, "36:00:00", EN},
		{"m/d/yyyy h:mm", 45000.25, "3/15/2023 6:00", EN},
		{"mm:ss", 0.00694444, "10:00", EN},
		{"yyyy-mm-dd", 60, "1900-02-29", EN},
		{"yyyy-mm-dd", 1, "1900-01-01", EN},
		{"dddd", 1, "Sunday", EN},
		{"yyyy-mm-dd", 0, "1900-01-00", EN},
		{"yyyy-mm-dd", 61, "1900-03-01", EN},
		{"@", 5, "5", EN},
	}
	for _, c := range cases {
		got, _ := Compile(c.code).Number(c.v, false, c.loc)
		if got != c.want {
			t.Errorf("%q of %v (%s): got %q, want %q", c.code, c.v, c.loc.Tag, got, c.want)
		}
	}
}

func TestColorsAndText(t *testing.T) {
	f := Compile("0.00;[Red]-0.00")
	if s, c := f.Number(-1, false, EN); s != "-1.00" || c != "red" {
		t.Fatal(s, c)
	}
	f = Compile("0;0;0;\"text: \"@")
	if s, _ := f.Text("hi", EN); s != "text: hi" {
		t.Fatal(s)
	}
	if s, _ := Compile("General").Text("hi", EN); s != "hi" {
		t.Fatal(s)
	}
}

func TestDates1904(t *testing.T) {
	got, _ := Compile("yyyy-mm-dd").Number(0, true, EN)
	if got != "1904-01-01" {
		t.Fatal(got)
	}
	for _, y := range []int{1904, 1999, 2000, 2024} {
		s := ToSerial(y, 2, 1, true)
		yy, m, d, _, _ := FromSerial(s, true)
		if yy != y || m != 2 || d != 1 {
			t.Fatal(y, yy, m, d)
		}
	}
	if ToSerial(2023, 3, 15, false) != 45000 || ToSerial(1900, 1, 1, false) != 1 || ToSerial(1900, 3, 1, false) != 61 {
		t.Fatal("1900 system")
	}
}

func TestParseInput(t *testing.T) {
	cases := []struct {
		in   string
		loc  *Locale
		v    float64
		code string
		ok   bool
	}{
		{"12.5", EN, 12.5, "", true},
		{"12,5", IT, 12.5, "", true},
		{"1.234,5", IT, 1234.5, "", true},
		{"50%", EN, 0.5, "0%", true},
		{"2023-03-15", EN, 45000, "yyyy-mm-dd", true},
		{"15/03/2023", IT, 45000, "dd/mm/yyyy", true},
		{"3/15/2023", EN, 45000, "m/d/yyyy", true},
		{"12:00", EN, 0.5, "h:mm", true},
		{"hello", EN, 0, "", false},
		{"2023-02-30", EN, 0, "", false},
		{"", EN, 0, "", false},
		{"1e3", EN, 1000, "", true},
	}
	for _, c := range cases {
		v, code, ok := ParseInput(c.in, c.loc, false)
		if ok != c.ok || (ok && (v != c.v || code != c.code)) {
			t.Errorf("%q: got %v %q %v", c.in, v, code, ok)
		}
	}
}

func FuzzCompile(f *testing.F) {
	for _, s := range []string{"General", "0.00", "#,##0;[Red](#,##0)", "yyyy-mm-dd hh:mm:ss", "[h]:mm", "# ?/?", "0.0E+00", "\"x\"@", "[>1]0;0"} {
		f.Add(s, 12345.678)
	}
	f.Fuzz(func(t *testing.T, code string, v float64) {
		fm := Compile(code)
		fm.Number(v, false, EN)
		fm.Number(-v, true, IT)
		fm.Text("x", EN)
	})
}
