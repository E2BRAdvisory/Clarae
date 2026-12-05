package cad

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/cad/dxf"
)

var svgHead = regexp.MustCompile(`width="([0-9.]+)mm" height="([0-9.]+)mm" viewBox="0 0 ([0-9.]+) ([0-9.]+)"`)

func svgSize(t testing.TB, s string) (w, h float64) {
	t.Helper()
	m := svgHead.FindStringSubmatch(s)
	if m == nil || m[1] != m[3] || m[2] != m[4] {
		t.Fatalf("the SVG must be in millimetres, viewBox equal to the size: %q", s[:min(len(s), 300)])
	}
	w, _ = strconv.ParseFloat(m[1], 64)
	h, _ = strconv.ParseFloat(m[2], 64)
	return
}

var ptsAttr = regexp.MustCompile(`<(?:polygon|polyline) points="([^"]+)" stroke="[^"]*"`)

// bodyBox is the box of the polygons and polylines of the drawn content (not of the clip paths in defs).
func bodyBox(s string) (minX, minY, maxX, maxY float64) {
	minX, minY, maxX, maxY = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	_, body, _ := strings.Cut(s, "</defs>")
	for _, m := range ptsAttr.FindAllStringSubmatch(body, -1) {
		for _, pr := range strings.Fields(m[1]) {
			xy := strings.Split(pr, ",")
			x, _ := strconv.ParseFloat(xy[0], 64)
			y, _ := strconv.ParseFloat(xy[1], 64)
			minX, maxX = math.Min(minX, x), math.Max(maxX, x)
			minY, maxY = math.Min(minY, y), math.Max(maxY, y)
		}
	}
	return
}

func TestPlotModelAtScale(t *testing.T) {
	d := sq100(t) // millimetres
	s, err := d.Plot(PlotRequest{Source: "model", Paper: &PaperSpec{Name: "A4"}, Scale: &Scale{1, 2}})
	if err != nil {
		t.Fatal(err)
	}
	w, h := svgSize(t, s)
	if w != 297 || h != 210 {
		t.Fatalf("A4 landscape: %v x %v", w, h)
	}
	x0, y0, x1, y1 := bodyBox(s)
	if math.Abs(x1-x0-50) > 1e-3 || math.Abs(y1-y0-50) > 1e-3 {
		t.Fatalf("a square of 100 units at 1:2 is 50 mm of stroke: %v %v %v %v", x0, y0, x1, y1)
	}
	if math.Abs((x0+x1)/2-148.5) > 1e-3 || math.Abs((y0+y1)/2+210-105) > 1e-3 {
		t.Fatalf("centred on the sheet: %v %v %v %v", x0, y0, x1, y1)
	}
	s, _ = d.Plot(PlotRequest{Source: "model", Paper: &PaperSpec{Name: "A4"}, Orientation: "portrait", Scale: &Scale{1, 1}, Center: ptr(false), Margins: []float64{10, 10, 10, 10}, Offset: []float64{5, 0}})
	w, h = svgSize(t, s)
	x0, y0, x1, y1 = bodyBox(s)
	if w != 210 || h != 297 || math.Abs(x1-x0-100) > 1e-3 || math.Abs(x0-15) > 1e-3 || math.Abs(h+y1-(297-10)) > 1e-3 {
		t.Fatalf("portrait 1:1 at the printable corner plus the offset: %v %v / %v %v %v %v", w, h, x0, y0, x1, y1)
	}
	s, err = d.Plot(PlotRequest{Source: "model"}) // fit
	if err != nil {
		t.Fatal(err)
	}
	x0, y0, x1, y1 = bodyBox(s)
	if math.Abs(y1-y0-210) > 1e-3 || math.Abs(x1-x0-210) > 1e-3 {
		t.Fatalf("fit: %v %v %v %v", x0, y0, x1, y1)
	}
}

func TestPlotUnitsFromINSUNITS(t *testing.T) {
	d := sq100(t)
	s, _ := d.Serialize()
	f, _ := dxf.Parse(s, dxf.Limits{})
	f.SetHeaderVar("$INSUNITS", dxf.Pair{Code: 70, Value: "6"}) // metres
	out, _ := dxf.Write(f)
	m, err := OpenText(out)
	if err != nil {
		t.Fatal(err)
	}
	p, err := m.Plot(PlotRequest{Source: "model", Paper: &PaperSpec{Name: "A3"}, Scale: &Scale{1, 50}})
	if err != nil {
		t.Fatal(err)
	}
	x0, _, x1, _ := bodyBox(p)
	if math.Abs(x1-x0-2000) > 1e-3 && math.Abs(x1-x0-420) > 1e-3 { // 100 m at 1:50 is 2 m of paper: clipped to the sheet
		t.Fatalf("100 m at 1:50: %v", x1-x0)
	}
	p, _ = m.Plot(PlotRequest{Source: "model", Paper: &PaperSpec{Name: "A0"}, Scale: &Scale{1, 100}})
	x0, _, x1, _ = bodyBox(p)
	if math.Abs(x1-x0-1000) > 1e-3 {
		t.Fatalf("100 m at 1:100 must be 1000 mm: %v", x1-x0)
	}
	u, _ := sq100(t).Plot(PlotRequest{Source: "model", Scale: &Scale{1, 1}})
	if strings.Contains(u, "no units") {
		t.Fatal("millimetres are units")
	}
	n := New() // INSUNITS 4 here; unitless drawings say so
	nf, _ := dxf.Parse(mustSerialize(t, n), dxf.Limits{})
	nf.SetHeaderVar("$INSUNITS", dxf.Pair{Code: 70, Value: "0"})
	o2, _ := dxf.Write(nf)
	nd, _ := OpenText(o2)
	mustApply(t, nd, Op{Op: "add", Type: "line", Pts: []float64{0, 0, 10, 10}})
	us, _ := nd.Plot(PlotRequest{Source: "model", Scale: &Scale{1, 1}})
	if !strings.Contains(us, "no units") {
		t.Fatal("a drawing with no units must say that millimetres were assumed")
	}
}

func mustSerialize(t testing.TB, d *Drawing) string {
	s, err := d.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPlotLayoutUsesViewportScales(t *testing.T) {
	d := sq100(t)
	mustApply(t, d, Op{Op: "addLayout", Name: "S", Paper: &PaperSpec{Name: "A3"}},
		Op{Op: "addViewport", Layout: "S", Rect: []float64{10, 10, 110, 110}, Scale: &Scale{1, 2}},
		Op{Op: "addViewport", Layout: "S", Rect: []float64{200, 10, 400, 210}, Scale: &Scale{1, 1}, Center: []float64{50, 50}},
		Op{Op: "setPageSetup", Layout: "S", Margins: []float64{5, 5, 5, 5}})
	s, err := d.Plot(PlotRequest{Source: "layout", Layout: "S"})
	if err != nil {
		t.Fatal(err)
	}
	if w, h := svgSize(t, s); w != 420 || h != 297 {
		t.Fatalf("the sheet of the layout: %v x %v", w, h)
	}
	if strings.Count(s, "<clipPath") != 3 { // the page and the two viewports
		t.Fatalf("clip paths: %d", strings.Count(s, "<clipPath"))
	}
	x0, _, x1, _ := bodyBox(s)
	if math.Abs(x0-35) > 1e-3 || math.Abs(x1-350) > 1e-3 { // the 1:2 square spans 35..85 in the first frame, the 1:1 square 250..350 in the second
		t.Fatalf("each viewport at its own scale: %v %v", x0, x1)
	}
	// rotated layout: the sheet is turned on the paper
	mustApply(t, d, Op{Op: "setPageSetup", Layout: "S", PageRotate: ptr(90.0)})
	s, _ = d.Plot(PlotRequest{Source: "layout", Layout: "S"})
	if w, h := svgSize(t, s); w != 297 || h != 420 || !strings.Contains(s, "rotate(-90)") {
		t.Fatalf("rotated sheet: %v x %v", w, h)
	}
	if _, err := d.Plot(PlotRequest{Source: "layout", Layout: "none"}); err == nil || !strings.HasPrefix(err.Error(), "layout-not-found") {
		t.Fatalf("unknown layout: %v", err)
	}
}

func TestPlotStrokesAndColour(t *testing.T) {
	d := New()
	mustApply(t, d, Op{Op: "add", Type: "line", Pts: []float64{0, 0, 100, 0}, Props: &Props{Lineweight: ptr(50), Color: ptr(1)}},
		Op{Op: "add", Type: "line", Pts: []float64{0, 10, 100, 10}, Props: &Props{Color: ptr(7)}})
	s, _ := d.Plot(PlotRequest{Source: "model", Scale: &Scale{1, 1}})
	if !strings.Contains(s, `stroke="#ff0000" stroke-width="0.5"`) || !strings.Contains(s, `stroke="#000000" stroke-width="0.25"`) {
		t.Fatalf("the weight of an entity and the default one, ACI 7 black on paper:\n%s", s)
	}
	s, _ = d.Plot(PlotRequest{Source: "model", Scale: &Scale{1, 1}, Lineweights: ptr(false)})
	if strings.Contains(s, `stroke-width="0.5"`) || !strings.Contains(s, `stroke-width="0.05"`) {
		t.Fatal("lineweights off: everything at the minimum")
	}
	s, _ = d.Plot(PlotRequest{Source: "model", Scale: &Scale{1, 1}, Color: "mono", MinLineMM: 0.1, Lineweights: ptr(false)})
	if strings.Contains(s, "#ff0000") || !strings.Contains(s, `stroke-width="0.1"`) {
		t.Fatal("monochrome")
	}
	s, _ = d.Plot(PlotRequest{Source: "model", Scale: &Scale{1, 1}, Color: "gray"})
	if strings.Contains(s, "#ff0000") || !strings.Contains(s, "#4c4c4c") {
		t.Fatalf("gray of red: %s", s)
	}
}

func TestPlotRejectsHostileRequests(t *testing.T) {
	d := sq100(t)
	for _, r := range []PlotRequest{
		{Source: "x"},
		{Source: "model", Scale: &Scale{math.NaN(), 1}},
		{Source: "model", Scale: &Scale{1, -1}},
		{Source: "model", Scale: &Scale{1, 1e-300}},
		{Source: "model", Paper: &PaperSpec{W: 0, H: 10}},
		{Source: "model", Paper: &PaperSpec{W: 1e9, H: 10}},
		{Source: "model", Area: "window", Window: []float64{0, 0, math.Inf(1), 4}},
		{Source: "model", Area: "window", Window: []float64{1}},
		{Source: "model", Area: "nowhere"},
		{Source: "model", Margins: []float64{200, 0, 200, 0}},
		{Source: "model", Margins: []float64{-1, 0, 0, 0}},
		{Source: "model", Orientation: "diagonal"},
		{Source: "model", Color: "pink"},
		{Source: "model", MinLineMM: -1},
		{Source: "model", Offset: []float64{math.NaN(), 0}},
	} {
		if s, err := d.Plot(r); err == nil {
			t.Errorf("%+v: no error (%d bytes)", r, len(s))
		}
	}
	if _, err := d.Plot(PlotRequest{Source: "model", Area: "window", Window: []float64{10, 10, 60, 60}, Scale: &Scale{1, 1}}); err != nil {
		t.Fatal(err)
	}
}

func TestPlotWindowClipsToTheArea(t *testing.T) {
	d := sq100(t)
	s, err := d.Plot(PlotRequest{Source: "model", Area: "window", Window: []float64{50, 50, 150, 150}, Scale: &Scale{1, 1}, Paper: &PaperSpec{Name: "A4"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s, "clip-path") {
		t.Fatal("the area clips the plot")
	}
}
