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
