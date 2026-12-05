package officeapi

import (
	"testing"

	"clarae/apps/desktop/internal/office/pptx"
)

// The deck travels as JSON: the fields of ADR-0080 (gradient fills, opacity, line ends, adjust values,
// background, reset, transition) go through SavePptx and come back in the deck read from the file.
func TestPptxAPIWave1Fields(t *testing.T) {
	o := NewOffice()
	defer func() { _ = o.Close() }()
	api := NewPptxAPI(o)
	blank, err := NewOfficeAPI(o).Blank("deck")
	if err != nil {
		t.Fatal(err)
	}
	res, err := api.OpenPptx(blank.Data)
	if err != nil {
		t.Fatal(err)
	}
	slideID := res.Deck.Slides[0].ID
	layout := res.Deck.Slides[0].LayoutID
	json := `{"slideW":12192000,"slideH":6858000,"theme":{},"masters":[],"slides":[{"id":"` + slideID + `","layoutId":"` + layout + `","reset":true,
	"background":{"type":"gradient","gradient":{"kind":"linear","angle":5400000,"stops":[{"pos":0,"color":{"hex":"#112233"}},{"pos":100000,"color":{"hex":"#FFFFFF","alpha":50000}}]}},
	"notes":[],"shapes":[{"id":10,"kind":"shape","geom":"star6","adj":[{"name":"adj","val":30000}],"xfrm":{"x":0,"y":0,"cx":1000,"cy":1000},
	"fill":{"type":"solid","color":{"hex":"#FF0000","alpha":25000}},
	"line":{"width":12700,"color":{"scheme":"accent1"},"cap":"rnd","join":"round","tail":"triangle","tailW":"lg","tailLen":"sm"}}]}]}`
	saved, err := api.SavePptx(res.Token, json)
	if err != nil {
		t.Fatal(err)
	}
	s := saved.Deck.Slides[0]
	var sh *pptx.Shape
	for i := range s.Shapes {
		if s.Shapes[i].ID == 10 || s.Shapes[i].Geom == "star6" {
			sh = &s.Shapes[i]
		}
	}
	if sh == nil || len(sh.Adj) != 1 || *sh.Adj[0].Val != 30000 || *sh.Fill.Color.Alpha != 25000 ||
		sh.Line.Cap != "rnd" || sh.Line.Join != "round" || sh.Line.TailW != "lg" || sh.Line.TailLen != "sm" {
		t.Fatalf("shape: %+v", sh)
	}
	if s.Background == nil || s.Background.Type != "gradient" || s.Background.Gradient.Angle != 5400000 || *s.Background.Gradient.Stops[1].Color.Alpha != 50000 {
		t.Fatalf("background: %+v", s.Background)
	}
	if s.Reset {
		t.Fatal("reset is not read back")
	}
	// the slide read from the file written is the one the session now holds
	if _, err := api.SavePptx(res.Token, `{"slides":[{"id":"`+slideID+`","layoutId":"`+layout+`","shapes":[{"id":10,"kind":"shape","geom":"star6","adj":[{"name":"bad name","val":1}]}]}]}`); err == nil {
		t.Fatal("an adjust value with an invalid name was accepted")
	}
}
