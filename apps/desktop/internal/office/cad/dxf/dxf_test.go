package dxf

import (
	"encoding/binary"
	"errors"
	"math"
	"strings"
	"testing"
)

const mini = "  0\nSECTION\n  2\nHEADER\n  9\n$ACADVER\n  1\nAC1009\n  0\nENDSEC\n  0\nSECTION\n  2\nENTITIES\n" +
	"  0\nLINE\n  8\n0\n 10\n0.0\n 20\n0.0\n 11\n1.0\n 21\n1.0\n" +
	"  0\nPOLYLINE\n  8\n0\n 66\n1\n 70\n1\n  0\nVERTEX\n  8\n0\n 10\n0\n 20\n0\n  0\nVERTEX\n  8\n0\n 10\n1\n 20\n1\n  0\nSEQEND\n  8\n0\n" +
	"  0\nENDSEC\n  0\nEOF\n"

func TestParseStructure(t *testing.T) {
	f, err := Parse(mini, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if f.Version() != "AC1009" || len(f.Sections) != 2 {
		t.Fatalf("%+v", f)
	}
	es := f.Section("ENTITIES").Objects
	if len(es) != 2 || es[1].Type() != "POLYLINE" || len(es[1].Sub) != 3 || es[1].Sub[2].Type() != "SEQEND" {
		t.Fatalf("entities %+v", es)
	}
	if es[0].Float(11, 0) != 1 || es[0].Int(70, -1) != -1 {
		t.Fatal("getters")
	}
	out, err := Write(f)
	if err != nil || out != mini {
		t.Fatalf("round trip differs:\n%s", out)
	}
}

func TestCRLFAndComments(t *testing.T) {
	src := "999\r\nmade by a tool\r\n" + strings.ReplaceAll(mini, "\n", "\r\n")
	f, err := Parse(src, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if f.EOL != "\r\n" || len(f.Leading) != 1 {
		t.Fatalf("%+v", f)
	}
	out, _ := Write(f)
	if out != src {
		t.Fatal("CRLF file must round trip")
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"not a number": "abc\nSECTION\n",
		"no value":     "  0\n",
		"no section":   "  0\nEOF\n",
		"unclosed":     "  0\nSECTION\n  2\nHEADER\n  9\n$A\n  1\nx\n",
		"loose pair":   "  8\n0\n",
		"no name":      "  0\nSECTION\n  0\nENDSEC\n",
	}
	for name, src := range cases {
		_, err := Parse(src, Limits{})
		var de *Error
		if err == nil || !errors.As(err, &de) || !strings.HasPrefix(err.Error(), "invalid-document:") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestLimits(t *testing.T) {
	_, err := Parse(mini, Limits{MaxBytes: 10})
	if !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
	_, err = Parse(mini, Limits{MaxPairs: 5})
	if !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
}

func TestObjectEditing(t *testing.T) {
	o := Object{Pairs: []Pair{{0, "LINE"}, {5, "A"}, {8, "0"}, {10, "1"}, {1001, "APP"}, {1000, "x"}}}
	o.Set(62, "3")
	if o.Pairs[4].Code != 62 || o.Pairs[5].Code != 1001 {
		t.Fatalf("a new group goes before the extended data: %v", o.Pairs)
	}
	o.Set(10, "2")
	if v, _ := o.Get(10); v != "2" {
		t.Fatal("set")
	}
	c := o.Clone()
	c.Set(10, "9")
	if v, _ := o.Get(10); v != "2" {
		t.Fatal("clone shares pairs")
	}
	if !o.Remove(62) || o.Remove(62) {
		t.Fatal("remove")
	}
	if o.Handle() != "A" {
		t.Fatal("handle")
	}
}

func TestNumbers(t *testing.T) {
	for _, v := range []float64{0, 1, -1.5, 0.1, 1e-7, 1e20, 123456789.123456, math.Pi, -1e-300, 5e-324} {
		s := FormatFloat(v)
		if got := ParseFloat(s, 99); got != v {
			t.Errorf("%v -> %q -> %v", v, s, got)
		}
	}
	if ParseFloat("NaN", 7) != 7 || ParseFloat("inf", 7) != 7 || ParseFloat("", 7) != 7 || ParseFloat(" 2.5 ", 7) != 2.5 {
		t.Fatal("ParseFloat must refuse non-finite numbers")
	}
	if ParseInt("1.0", 0) != 1 || ParseInt("x", 5) != 5 || ParseInt(" 12 ", 0) != 12 {
		t.Fatal("ParseInt")
	}
	if FormatFloat(math.NaN()) != "0" || FormatFloat(math.Inf(1)) != "0" {
		t.Fatal("non-finite values must not be written")
	}
	if VersionNumber("AC1032") != 1032 || VersionNumber("MC0.0") != 0 || VersionNumber("AC10") != 0 {
		t.Fatal("version")
	}
}

func TestDecodeText(t *testing.T) {
	cases := map[string]string{
		"plain":                  "plain",
		"90%%d":                  "90\xc2\xb0",
		"%%p0.1":                 "\xc2\xb10.1",
		"%%c20":                  "\xe2\x8c\x8020",
		"100%%%":                 "100%",
		"%%u under %%o":          " under ",
		"caff\\U+00E8":           "caff\xc3\xa8",
		"bad \\U+ZZZZ":           "bad \\U+ZZZZ",
		"%%065":                  "A",
		"trailing \\":            "trailing \\",
		"%%":                     "%%",
		"\\U+00":                 "\\U+00",
		"emoji \\U+D83D\\U+DE00": "emoji \\U+D83D\\U+DE00",
	}
	for in, want := range cases {
		if got := DecodeText(in); got != want {
			t.Errorf("DecodeText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWriterEscapesBeforeAutoCAD2007(t *testing.T) {
	f, _ := Parse(mini, Limits{})
	f.Section("ENTITIES").Objects[0].Pairs = append(f.Section("ENTITIES").Objects[0].Pairs, Pair{1, "caff\xc3\xa8 \xf0\x9f\x98\x80"})
	out, _ := Write(f)
	if !strings.Contains(out, "caff\\U+00E8 \\U+D83D\\U+DE00") {
		t.Fatalf("%s", out)
	}
	for i := 0; i < len(out); i++ {
		if out[i] >= 0x80 {
			t.Fatal("pre-2007 output must be ASCII")
		}
	}
	f.Section("HEADER").Objects[0].Pairs[1].Value = "AC1032"
	out, _ = Write(f)
	if !strings.Contains(out, "caff\xc3\xa8") {
		t.Fatal("2007+ output is UTF-8")
	}
}

func TestParseBytesCodePages(t *testing.T) {
	mk := func(cp, ver string, text string) []byte {
		return []byte("  0\nSECTION\n  2\nHEADER\n  9\n$ACADVER\n  1\n" + ver + "\n  9\n$DWGCODEPAGE\n  3\n" + cp + "\n  0\nENDSEC\n  0\nSECTION\n  2\nENTITIES\n  0\nTEXT\n  1\n" + text + "\n  0\nENDSEC\n  0\nEOF\n")
	}
	get := func(f *File) string { return f.Section("ENTITIES").Objects[0].Str(1, "") }
	f, lossy, err := ParseBytes(mk("ANSI_1252", "AC1015", "caff\xe8 \x80"), Limits{})
	if err != nil || lossy != "" || get(f) != "caff\xc3\xa8 \xe2\x82\xac" {
		t.Fatalf("1252: %q %q %v", get(f), lossy, err)
	}
	f, lossy, _ = ParseBytes(mk("ANSI_1251", "AC1009", "\xcf\xf0\xe8\xe2"), Limits{})
	if lossy != "" || get(f) != "\xd0\x9f\xd1\x80\xd0\xb8\xd0\xb2" {
		t.Fatalf("1251: %q %q", get(f), lossy)
	}
	_, lossy, _ = ParseBytes(mk("ANSI_932", "AC1015", "\x82\xa0"), Limits{})
	if lossy == "" {
		t.Fatal("an unsupported code page must be reported")
	}
	f, lossy, _ = ParseBytes(mk("ANSI_1252", "AC1021", "caff\xc3\xa8"), Limits{})
	if lossy != "" || get(f) != "caff\xc3\xa8" {
		t.Fatalf("utf-8: %q %q", get(f), lossy)
	}
	_, lossy, _ = ParseBytes(mk("ANSI_1252", "AC1021", "caff\xe8"), Limits{})
	if lossy == "" {
		t.Fatal("invalid UTF-8 in a 2007+ file must be reported")
	}
}

func binPair(b []byte, wide bool, code int, val any) []byte {
	switch {
	case wide:
		b = binary.LittleEndian.AppendUint16(b, uint16(code)) //nolint:gosec // test codes are small
	case code >= 255:
		b = append(b, 255)
		b = binary.LittleEndian.AppendUint16(b, uint16(code)) //nolint:gosec // test codes are small
	default:
		b = append(b, byte(code)) //nolint:gosec // test codes are small
	}
	switch v := val.(type) {
	case string:
		b = append(b, v...)
		b = append(b, 0)
	case float64:
		b = binary.LittleEndian.AppendUint64(b, math.Float64bits(v))
	case int16:
		b = binary.LittleEndian.AppendUint16(b, uint16(v)) //nolint:gosec // two's complement
	case int32:
		b = binary.LittleEndian.AppendUint32(b, uint32(v)) //nolint:gosec // two's complement
	}
	return b
}

func buildBinary(wide bool) []byte {
	b := append([]byte(nil), binarySignature...)
	b = binPair(b, wide, 0, "SECTION")
	b = binPair(b, wide, 2, "HEADER")
	b = binPair(b, wide, 9, "$ACADVER")
	b = binPair(b, wide, 1, "AC1015")
	b = binPair(b, wide, 0, "ENDSEC")
	b = binPair(b, wide, 0, "SECTION")
	b = binPair(b, wide, 2, "ENTITIES")
	b = binPair(b, wide, 0, "LINE")
	b = binPair(b, wide, 8, "0")
	b = binPair(b, wide, 10, 1.5)
	b = binPair(b, wide, 20, -2.0)
	b = binPair(b, wide, 11, 3.0)
	b = binPair(b, wide, 21, 4.0)
	b = binPair(b, wide, 62, int16(5))
	b = binPair(b, wide, 90, int32(70000))
	b = binPair(b, wide, 0, "ENDSEC")
	b = binPair(b, wide, 0, "EOF")
	return b
}

func TestBinaryDXF(t *testing.T) {
	for _, wide := range []bool{true, false} {
		data := buildBinary(wide)
		if !IsBinary(data) {
			t.Fatal("signature")
		}
		f, _, err := ParseBytes(data, Limits{})
		if err != nil {
			t.Fatalf("wide=%v: %v", wide, err)
		}
		l := f.Section("ENTITIES").Objects[0]
		if !f.Binary || l.Float(10, 0) != 1.5 || l.Float(20, 0) != -2 || l.Int(62, 0) != 5 || l.Int(90, 0) != 70000 {
			t.Fatalf("wide=%v: %+v", wide, l.Pairs)
		}
		if _, err := Write(f); err == nil {
			t.Fatal("a binary DXF is never written")
		}
		for n := len(binarySignature); n < len(data); n += 7 {
			if _, _, err := ParseBytes(data[:n], Limits{}); err == nil && n < len(data)-12 {
				// a truncated file must not parse as a whole drawing
				t.Fatalf("truncated at %d parsed", n)
			}
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add(mini)
	f.Add("  0\nSECTION\n  2\nENTITIES\n  0\nPOLYLINE\n  0\nSEQEND\n  0\nENDSEC\n")
	f.Add("999\n\n  0\nSECTION\n  2\nHEADER\n  9\n\n  0\nENDSEC\n")
	f.Fuzz(func(t *testing.T, s string) {
		file, err := Parse(s, Limits{MaxBytes: 1 << 20})
		if err != nil {
			return
		}
		out, err := Write(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Parse(out, Limits{}); err != nil {
			t.Fatalf("what the writer wrote does not parse: %v", err)
		}
		_ = DecodeText(s)
	})
}

func FuzzParseBytes(f *testing.F) {
	f.Add([]byte(mini))
	f.Add(buildBinary(true))
	f.Add(buildBinary(false))
	f.Add([]byte("  0\nSECTION\n  2\nHEADER\n  9\n$DWGCODEPAGE\n  3\nANSI_1252\n  0\nENDSEC\n  0\nSECTION\n  2\nENTITIES\n  1\n\xe8\n  0\nENDSEC\n"))
	f.Fuzz(func(t *testing.T, b []byte) {
		file, _, err := ParseBytes(b, Limits{MaxBytes: 1 << 20})
		if err == nil && !file.Binary {
			_, _ = Write(file)
		}
	})
}
