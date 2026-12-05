package officeapi

import (
	"encoding/json"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/cad"
)

func TestCadAPIConstraints(t *testing.T) {
	o := NewOffice()
	defer func() { _ = o.Close() }()
	a := NewCadAPI(o)
	res, err := a.New()
	if err != nil {
		t.Fatal(err)
	}
	id := res.SessionID
	p, err := a.Apply(id, []cad.Op{{Op: "add", Type: "line", Pts: []float64{0, 0, 10, 3}}})
	if err != nil {
		t.Fatal(err)
	}
	line := p.Added[0]
	p, err = a.Apply(id, []cad.Op{{Op: "addConstraint", Type: "horizontal", Refs: []cad.ConstraintRef{{ID: line}}}})
	if err != nil || !p.Constraints || len(p.Added) != 1 {
		t.Fatalf("%+v %v", p, err)
	}
	r, err := a.Constraints(id)
	if err != nil || len(r.Constraints) != 1 || r.Constraints[0].State != "ok" || len(r.Components) != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	raw, _ := json.Marshal(r)
	if strings.Contains(string(raw), "null") {
		t.Fatalf("a null in the answer: %s", raw)
	}
	empty, _ := a.New()
	if e, err := a.Constraints(empty.SessionID); err != nil || len(e.Constraints) != 0 || len(e.Components) != 0 {
		t.Fatalf("%+v %v", e, err)
	} else if raw, _ := json.Marshal(e); strings.Contains(string(raw), "null") {
		t.Fatalf("null in %s", raw)
	}
	_, err = a.Apply(id, []cad.Op{{Op: "addConstraint", Type: "vertical", Refs: []cad.ConstraintRef{{ID: line}}},
		{Op: "addConstraint", Type: "distance", Refs: []cad.ConstraintRef{{ID: line}}, Value: floatp(10)}})
	if err == nil || !strings.HasPrefix(err.Error(), "constraint-conflict") {
		t.Fatalf("a line horizontal and vertical is a point, it cannot be 10 long: %v", err)
	}
	if _, err := a.Apply(id, []cad.Op{{Op: "addConstraint", Type: "radius", Refs: []cad.ConstraintRef{{ID: line}}}}); err == nil {
		t.Fatal("a radius of a line")
	}
}

func floatp(v float64) *float64 { return &v }

func TestCadAPILayoutAndPlot(t *testing.T) {
	o := NewOffice()
	defer func() { _ = o.Close() }()
	a := NewCadAPI(o)
	res, err := a.New()
	if err != nil {
		t.Fatal(err)
	}
	id := res.SessionID
	if len(res.Layouts) != 2 || !res.Layouts[0].Model {
		t.Fatalf("layouts %+v", res.Layouts)
	}
	p, err := a.Apply(id, []cad.Op{{Op: "add", Type: "rect", Pts: []float64{0, 0, 100, 100}},
		{Op: "addLayout", Name: "Sheet", Paper: &cad.PaperSpec{Name: "A3"}},
		{Op: "addViewport", Layout: "Sheet", Rect: []float64{10, 10, 110, 110}, Scale: &cad.Scale{Num: 1, Den: 2}}})
	if err != nil || !p.Layouts {
		t.Fatalf("%+v %v", p, err)
	}
	lr, err := a.QueryLayout(id, cad.LayoutQuery{Layout: "Sheet", PixelsPerUnit: 3})
	if err != nil || len(lr.Viewports) != 1 || len(lr.Viewports[0].Primitives) == 0 {
		t.Fatalf("%+v %v", lr, err)
	}
	raw, _ := json.Marshal(lr)
	if strings.Contains(string(raw), "null") {
		t.Fatalf("a null in the layout answer: %s", raw)
	}
	empty, err := a.QueryLayout(id, cad.LayoutQuery{Layout: "Layout1"})
	if raw, _ := json.Marshal(empty); err != nil || strings.Contains(string(raw), "null") {
		t.Fatalf("an empty layout: %s %v", raw, err)
	}
	svg, err := a.Plot(id, cad.PlotRequest{Source: "layout", Layout: "Sheet"})
	if err != nil || !strings.Contains(svg, `width="420mm" height="297mm"`) {
		t.Fatalf("%v %.200s", err, svg)
	}
	if _, err := a.Plot(id, cad.PlotRequest{Source: "model", Scale: &cad.Scale{Num: 1, Den: -2}}); err == nil {
		t.Fatal("a negative scale")
	}
	if _, err := a.QueryLayout(id, cad.LayoutQuery{Layout: "nope"}); err == nil || !strings.HasPrefix(err.Error(), "layout-not-found") {
		t.Fatalf("%v", err)
	}
	if _, err := a.Plot("cad-none", cad.PlotRequest{}); err == nil {
		t.Fatal("no session")
	}
}
