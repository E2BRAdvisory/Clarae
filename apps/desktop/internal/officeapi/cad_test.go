package officeapi

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/cad"
	"clarae/apps/desktop/internal/office/session"
)

const cadSample = "  0\nSECTION\n  2\nHEADER\n  9\n$ACADVER\n  1\nAC1009\n  0\nENDSEC\n" +
	"  0\nSECTION\n  2\nENTITIES\n  0\nLINE\n  8\n0\n 10\n0.0\n 20\n0.0\n 11\n10.0\n 21\n10.0\n  0\nENDSEC\n  0\nEOF\n"

func TestCadAPIFlow(t *testing.T) {
	o := NewOffice()
	defer func() { _ = o.Close() }()
	a := NewCadAPI(o)
	res, err := a.Open(cadSample)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(res.SessionID, "cad-") || res.ReadOnly || res.Version != "AC1009" || res.Entities != 1 || len(res.Layers) != 1 || !res.Extents.Valid {
		t.Fatalf("%+v", res)
	}
	q, err := a.QueryViewport(res.SessionID, cad.ViewportQuery{MinX: -5, MinY: -5, MaxX: 20, MaxY: 20, PixelsPerUnit: 10})
	if err != nil || len(q.Primitives) != 1 || q.Primitives[0].Kind != cad.KindLine {
		t.Fatalf("%+v %v", q, err)
	}
	p, err := a.Apply(res.SessionID, []cad.Op{{Op: "add", Type: "circle", Pts: []float64{5, 5, 2}}})
	if err != nil || len(p.Added) != 1 || len(p.Upserted) != 1 || !p.Dirty {
		t.Fatalf("%+v %v", p, err)
	}
	hits, err := a.Pick(res.SessionID, 7, 5, 0.5)
	if err != nil || len(hits) != 1 || hits[0].ID != p.Added[0] {
		t.Fatalf("%+v %v", hits, err)
	}
	// A miss answers [] (JSON), never null: the UI indexes the hits.
	miss, err := a.Pick(res.SessionID, 500, 500, 0.5)
	if raw, _ := json.Marshal(miss); err != nil || string(raw) != "[]" {
		t.Fatalf("pick on empty space: %s %v", raw, err)
	}
	sn, err := a.Snap(res.SessionID, 5.1, 5.1, []string{"center"}, 1)
	if err != nil || !sn.Found || sn.Kind != "center" {
		t.Fatalf("%+v %v", sn, err)
	}
	ids, err := a.SelectBox(res.SessionID, -1, -1, 11, 11, true)
	if err != nil || len(ids) != 2 {
		t.Fatalf("%v %v", ids, err)
	}
	infos, err := a.Describe(res.SessionID, ids)
	if err != nil || len(infos) != 2 {
		t.Fatalf("%v %v", infos, err)
	}
	if _, err := a.Undo(res.SessionID); err != nil {
		t.Fatal(err)
	}
	if p, err := a.Redo(res.SessionID); err != nil || !p.CanUndo {
		t.Fatal(err)
	}
	text, err := a.Serialize(res.SessionID)
	if err != nil || !strings.Contains(text, "AC1032") || !strings.Contains(text, "CIRCLE") {
		t.Fatalf("%v\n%s", err, text)
	}
	svg, err := a.ExportSVG(res.SessionID)
	if err != nil || !strings.Contains(svg, "<svg") {
		t.Fatal(err)
	}
	// everything the service returns is JSON
	for _, v := range []any{res, q, p, hits, sn, infos} {
		if _, err := json.Marshal(v); err != nil {
			t.Fatal(err)
		}
	}
	var op cad.Op
	if err := json.Unmarshal([]byte(`{"op":"offset","ids":["1"],"distance":2,"thruX":1.5,"thruY":0}`), &op); err != nil || op.ThruX == nil {
		t.Fatalf("%+v %v", op, err)
	}
	if err := a.Close(res.SessionID); err != nil {
		t.Fatal(err)
	}
	if err := a.Close(res.SessionID); err != nil {
		t.Fatal("closing twice is not an error")
	}
	if _, err := a.Info(res.SessionID); err == nil || !strings.HasPrefix(err.Error(), "no-session:") {
		t.Fatalf("%v", err)
	}
	if o.Sessions().Len() != 0 {
		t.Fatal("session leaked")
	}
}

func TestCadAPIErrors(t *testing.T) {
	o := NewOffice()
	defer func() { _ = o.Close() }()
	a := NewCadAPI(o)
	if _, err := a.Open("garbage"); err == nil || !strings.HasPrefix(err.Error(), "invalid-document:") {
		t.Fatalf("%v", err)
	}
	if _, err := a.OpenData("!!!"); err == nil || !strings.HasPrefix(err.Error(), "invalid-document:") {
		t.Fatalf("%v", err)
	}
	if _, err := a.OpenData(strings.Repeat("A", 60<<20)); err == nil || !strings.HasPrefix(err.Error(), "too-large:") {
		t.Fatalf("%v", err)
	}
	if _, err := a.Info("sheet-1234"); err == nil {
		t.Fatal("unknown session")
	}
	if a.Close("not-a-cad-id") != nil {
		t.Fatal("close of a foreign id")
	}
	// another kind of session under the same manager is not a drawing
	id, _ := o.Sessions().Open("sheet", cadFakeSession{})
	if _, err := a.Info(id); err == nil {
		t.Fatal("a sheet is not a drawing")
	}
	// the cap on sessions closes the drawing it could not register
	small := &Office{sessions: session.NewManager(1)}
	b := NewCadAPI(small)
	if _, err := b.New(); err != nil {
		t.Fatal(err)
	}
	if _, err := b.New(); err == nil || !strings.HasPrefix(err.Error(), "too-many-sessions") {
		t.Fatalf("%v", err)
	}
}

func TestCadAPIOpenDataAndNew(t *testing.T) {
	o := NewOffice()
	defer func() { _ = o.Close() }()
	a := NewCadAPI(o)
	res, err := a.OpenData(base64.StdEncoding.EncodeToString([]byte(cadSample)))
	if err != nil || res.Entities != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	n, err := a.New()
	if err != nil || n.Version != "AC1032" || n.Entities != 0 {
		t.Fatalf("%+v %v", n, err)
	}
	if _, err := a.Apply(n.SessionID, nil); err == nil {
		t.Fatal("no ops")
	}
	if _, err := a.Apply(n.SessionID, []cad.Op{{Op: "add", Type: "line", Pts: []float64{0, 0, 1}}}); err == nil {
		t.Fatal("a line needs four numbers")
	}
}

type cadFakeSession struct{}

func (cadFakeSession) Kind() string { return "sheet" }
func (cadFakeSession) Close() error { return nil }

// The ops of the second wave are sent as JSON by the frontend: these are the forms the contract
// documents (internal/office/cad/doc.go).
func TestCadAPIModifyTools(t *testing.T) {
	o := NewOffice()
	defer func() { _ = o.Close() }()
	a := NewCadAPI(o)
	res, err := a.New()
	if err != nil {
		t.Fatal(err)
	}
	sid := res.SessionID
	ops := func(js string) []cad.Op {
		t.Helper()
		var v []cad.Op
		if err := json.Unmarshal([]byte(js), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	p, err := a.Apply(sid, ops(`[{"op":"add","type":"line","pts":[0,0,10,0]},{"op":"add","type":"line","pts":[4,-5,4,5]}]`))
	if err != nil || len(p.Added) != 2 {
		t.Fatalf("%+v %v", p, err)
	}
	l, e := p.Added[0], p.Added[1]
	if _, err := a.Apply(sid, ops(`[{"op":"trim","ids":["`+l+`"],"edges":["`+e+`"],"picks":[8,0]}]`)); err != nil {
		t.Fatal(err)
	}
	gs, err := a.Grips(sid, []string{l})
	if err != nil || len(gs) != 1 || len(gs[0].Grips) != 3 || gs[0].Grips[1].X != 4 || !gs[0].Editable {
		t.Fatalf("%+v %v", gs, err)
	}
	if _, err := a.Apply(sid, ops(`[{"op":"setGeometry","ids":["`+l+`"],"index":1,"pts":[6,2]}]`)); err != nil {
		t.Fatal(err)
	}
	m, err := a.Measure(sid, cad.MeasureRequest{Kind: "list", IDs: []string{l}})
	if err != nil || len(m.Items) != 1 || m.Items[0].Numbers["x2"] != 6 {
		t.Fatalf("%+v %v", m, err)
	}
	c, err := a.Construct(sid, cad.ConstructRequest{Kind: "circle-3p", Pts: []float64{0, 0, 10, 0, 5, 5}})
	if err != nil || len(c.Shapes) != 1 || c.Shapes[0].Pts[2] != 5 {
		t.Fatalf("%+v %v", c, err)
	}
	x, y := 0.0, 5.0
	sn, err := a.SnapWith(sid, cad.SnapRequest{X: 3.1, Y: 0.1, Aperture: 0.5, Modes: []string{"perpendicular"}, FromX: &x, FromY: &y})
	if err != nil || sn.Found {
		t.Fatalf("the foot of (0,5) on the line from (0,0) to (6,2) is outside the aperture: %+v %v", sn, err)
	}
	// the error of a layer op has its code first
	_, err = a.Apply(sid, ops(`[{"op":"layer","layer":{"action":"delete","name":"0"}}]`))
	if err == nil || !strings.HasPrefix(err.Error(), "layer-protected:") {
		t.Fatalf("%v", err)
	}
	_, err = a.Apply(sid, ops(`[{"op":"add","type":"xline","pts":[0,0,1,1]},{"op":"add","type":"ellipse","pts":[0,0,4,0,0.5,0,90]},{"op":"layer","layer":{"action":"purge"}}]`))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []any{gs, m, c, sn} {
		if _, err := json.Marshal(v); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.Grips("cad-nope", nil); err == nil || !strings.HasPrefix(err.Error(), "no-session:") {
		t.Fatalf("%v", err)
	}
}

// TestCadAPIWave3 sends the ops of the hatch, dimension, block, array and draw-order tools the way the
// frontend does (JSON) and reads back what Info and Describe report.
func TestCadAPIWave3(t *testing.T) {
	o := NewOffice()
	defer func() { _ = o.Close() }()
	a := NewCadAPI(o)
	res, err := a.New()
	if err != nil {
		t.Fatal(err)
	}
	if res.Blocks == nil || res.DimStyles == nil || len(res.HatchPatterns) < 5 || res.DimStyle == "" {
		t.Fatalf("info %+v", res)
	}
	sid := res.SessionID
	apply := func(js string) cad.Patch {
		t.Helper()
		var ops []cad.Op
		if err := json.Unmarshal([]byte(js), &ops); err != nil {
			t.Fatal(err)
		}
		p, err := a.Apply(sid, ops)
		if err != nil {
			t.Fatalf("%s: %v", js, err)
		}
		return p
	}
	rect := apply(`[{"op":"add","type":"rect","pts":[0,0,100,60]},{"op":"add","type":"circle","pts":[50,30,10]}]`)
	h := apply(`[{"op":"add","type":"hatch","pts":[5,5],"pattern":"CROSS","patternScale":4,"patternAngle":15}]`)
	if len(h.Added) != 1 {
		t.Fatalf("%+v", h)
	}
	infos, err := a.Describe(sid, h.Added)
	if err != nil || infos[0].Hatch == nil || infos[0].Hatch.Pattern != "CROSS" || infos[0].Hatch.Loops != 2 || infos[0].Hatch.Scale != 4 || infos[0].Hatch.Angle != 15 {
		t.Fatalf("%+v %v", infos, err)
	}
	apply(`[{"op":"setHatch","ids":["` + h.Added[0] + `"],"pattern":"DOTS","patternScale":2}]`)
	d := apply(`[{"op":"add","type":"dimension","kind":"linear","pts":[0,0,100,0,50,-10],"text":"<> mm"}]`)
	di, err := a.Describe(sid, d.Added)
	if err != nil || di[0].Dim == nil || di[0].Dim.Kind != "linear" || di[0].Dim.Measurement != 100 || di[0].Dim.Text != "<> mm" || !di[0].Editable {
		t.Fatalf("%+v %v", di, err)
	}
	// a dimension is drawn from the block the engine generated
	q, err := a.QueryViewport(sid, cad.ViewportQuery{MinX: -50, MinY: -50, MaxX: 200, MaxY: 200, PixelsPerUnit: 4})
	texts := 0
	for _, p := range q.Primitives {
		if p.ID == d.Added[0] && p.Kind == cad.KindText && p.Text == "100.00 mm" {
			texts++
		}
	}
	if err != nil || texts != 1 {
		t.Fatalf("dimension text drawn %d times: %v", texts, err)
	}
	apply(`[{"op":"block","name":"PLATE","ids":["` + strings.Join(rect.Added, `","`) + `"],"baseX":0,"baseY":0,"mode":"convert"}]`)
	info, err := a.Info(sid)
	if err != nil || len(info.Blocks) != 1 || info.Blocks[0].Name != "PLATE" || info.Blocks[0].Entities != 2 || len(info.DimStyles) == 0 {
		t.Fatalf("%+v %v", info, err)
	}
	ins := apply(`[{"op":"insert","name":"PLATE","pts":[200,0],"factor":0.5,"angle":90}]`)
	arr := apply(`[{"op":"array","kind":"rect","ids":["` + ins.Added[0] + `"],"rows":2,"cols":3,"dx":150,"dy":100}]`)
	if len(arr.Added) != 5 {
		t.Fatalf("%+v", arr)
	}
	po := apply(`[{"op":"array","kind":"polar","ids":["` + ins.Added[0] + `"],"count":4,"baseX":0,"baseY":0,"rotateItems":true}]`)
	if len(po.Added) != 3 {
		t.Fatalf("%+v", po)
	}
	ord := apply(`[{"op":"drawOrder","ids":["` + ins.Added[0] + `"],"mode":"back"}]`)
	if !ord.Reordered {
		t.Fatalf("%+v", ord)
	}
	if _, err := a.Apply(sid, []cad.Op{{Op: "insert", Name: "NOPE", Pts: []float64{0, 0}}}); err == nil || !strings.Contains(err.Error(), "unknown block") {
		t.Fatalf("%v", err)
	}
	// the code of a hatch with no boundary is stable
	if _, err := a.Apply(sid, []cad.Op{{Op: "add", Type: "hatch", Pts: []float64{900, 900}}}); err == nil || !strings.HasPrefix(err.Error(), "hatch-no-boundary:") {
		t.Fatalf("%v", err)
	}
	text, err := a.Serialize(sid)
	if err != nil {
		t.Fatal(err)
	}
	back, err := a.Open(text)
	if err != nil {
		t.Fatalf("the serialized drawing does not open: %v", err)
	}
	if len(back.Blocks) != 1 || back.Blocks[0].Name != "PLATE" {
		t.Fatalf("%+v", back.Blocks)
	}
	for _, v := range []any{res, h, infos, di, info, arr, back} {
		if _, err := json.Marshal(v); err != nil {
			t.Fatal(err)
		}
	}
}
