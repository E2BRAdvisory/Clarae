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
	f.Add(seedWave3())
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
		_, _ = d.Snap(0, 0, []string{SnapEndpoint, SnapMidpoint, SnapCenter, SnapIntersection, SnapNearest, SnapQuadrant, SnapNode, SnapInsertion, SnapExtension}, 5)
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
				{Op: "offset", IDs: ids, Distance: 1}, {Op: "setText", IDs: ids, Text: "x"}, {Op: "copy", IDs: ids, Dx: 5},
				{Op: "mirror", IDs: ids, Pts: []float64{0, 0, 1, 1}}, {Op: "explode", IDs: ids}, {Op: "join", IDs: ids}, {Op: "stretch", IDs: ids, Pts: []float64{-5, -5, 5, 5}, Dx: 1},
				{Op: "trim", IDs: ids, Picks: []float64{0, 0, 1, 1, 2, 2}}, {Op: "extend", IDs: ids, Picks: []float64{0, 0, 1, 1, 2, 2}}})
			_, _ = d.Apply([]Op{{Op: "setHatch", IDs: ids, Pattern: "CROSS", PatternScale: ptr(2.0)}, {Op: "setDimText", IDs: ids, Text: "x<>"},
				{Op: "array", Kind: "rect", IDs: ids, Rows: 2, Cols: 2, Dx: 3, Dy: 3}, {Op: "array", Kind: "polar", IDs: ids, Count: 3, RotateItems: true},
				{Op: "drawOrder", IDs: ids, Mode: "back"}, {Op: "block", Name: "FZ", IDs: ids, Mode: "convert"}, {Op: "add", Type: "hatch", Pts: []float64{0.5, 0.5}},
				{Op: "setGeometry", IDs: ids[:1], Index: 1, Pts: []float64{3, 4}}})
			_, _ = d.Undo()
			_, _ = d.Grips(ids)
			_, _ = d.Measure(MeasureRequest{Kind: MeasureList, IDs: ids})
			_, _ = d.Measure(MeasureRequest{Kind: MeasureArea, IDs: ids})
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

// seedWave3 is a drawing with a dimension, a hatch with a gradient, a block with attributes and a
// SORTENTSTABLE, for the fuzzers to start from.
func seedWave3() string {
	d := New()
	_, _ = d.Apply([]Op{{Op: "add", Type: "rect", Pts: []float64{0, 0, 10, 10}}, {Op: "add", Type: "circle", Pts: []float64{5, 5, 2}},
		{Op: "add", Type: "hatch", Pts: []float64{1, 1}, Pattern: "BRICKS"}, {Op: "add", Type: "dimension", Kind: "aligned", Pts: []float64{0, 0, 10, 0, 5, -3}},
		{Op: "add", Type: "dimension", Kind: "angular3p", Pts: []float64{0, 0, 10, 0, 0, 10, 5, 5}}})
	_, _ = d.Apply([]Op{{Op: "drawOrder", IDs: []string{"27"}, Mode: "front"}})
	s, _ := d.Serialize()
	return s
}
