package cad

import (
	"math"
	"strings"
	"testing"
	"unicode/utf8"
)

func mathFloat64bits(f float64) uint64 { return math.Float64bits(f) }

func FuzzOpen(f *testing.F) {
	f.Add(sampleFor("ac1015.dxf"))
	f.Add(sampleFor("r12.dxf"))
	f.Add(sampleFor("r12_shape.dxf"))
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 1<<18 {
			return
		}
		d, err := OpenText(s)
		if err != nil {
			return
		}
		res, err := d.QueryViewport(ViewportQuery{MinX: -1e4, MinY: -1e4, MaxX: 1e4, MaxY: 1e4, PixelsPerUnit: 0.5})
		if err != nil {
			t.Fatal(err)
		}
		_ = res
		_, _ = d.QueryViewport(ViewportQuery{MinX: -10, MinY: -10, MaxX: 10, MaxY: 10, PixelsPerUnit: 500})
		_, _ = d.Snap(0, 0, []string{SnapEndpoint, SnapMidpoint, SnapCenter, SnapIntersection, SnapNearest}, 5)
		_, _ = d.Pick(0, 0, 5)
		_, _ = d.ExportSVG()
		if len(d.byRid) > 0 {
			ids := []string{}
			for h := range d.ents {
				ids = append(ids, h)
				if len(ids) > 20 {
					break
				}
			}
			_, _ = d.Describe(ids)
			_, _ = d.Apply([]Op{{Op: "move", IDs: ids, Dx: 1, Dy: 1}, {Op: "rotate", IDs: ids, Angle: 30}, {Op: "scale", IDs: ids, Factor: 2},
				{Op: "offset", IDs: ids, Distance: 1}, {Op: "setText", IDs: ids, Text: "x"}, {Op: "copy", IDs: ids, Dx: 5}})
			_, _ = d.Undo()
			_, _ = d.Redo()
		}
		_, _ = d.Serialize()
	})
}

func sampleFor(name string) string {
	b, _ := testdata.ReadFile("testdata/" + name)
	return string(b)
}

func FuzzMTextReplace(f *testing.F) {
	f.Add("{\\fArial;Hello} world", "Hello there")
	f.Add("a\\Pb\\U+00E8%%d", "ab")
	f.Fuzz(func(t *testing.T, old, plain string) {
		if len(old) > 2000 || len(plain) > 2000 || strings.ContainsAny(plain, "%\r") || !utf8.ValidString(plain) || !utf8.ValidString(old) {
			return
		}
		got := mtextReplace(old, plain)
		if p := mtextPlainText(got); p != plain {
			// a plain text with characters that have an escape form must still come back
			if mtextPlainText(old) == plain && got == old {
				return
			}
			t.Fatalf("mtextReplace(%q, %q) = %q displays %q", old, plain, got, p)
		}
	})
}
