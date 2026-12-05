package officeapi

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/pptx"
)

// TestPptxAPIWave3MediaAndMasters drives the media and master features through the JSON the frontend
// sends, so that the wire names are the documented ones.
func TestPptxAPIWave3MediaAndMasters(t *testing.T) {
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
	if len(res.Deck.Masters) != 1 || res.Deck.Masters[0].TextStyles == nil || len(res.Deck.Masters[0].Tree) == 0 || len(res.Deck.Masters[0].Layouts[0].Tree) == 0 {
		t.Fatalf("master model: %+v", res.Deck.Masters)
	}
	wav := append([]byte("RIFF\x24\x00\x00\x00WAVEfmt "), make([]byte, 20)...)
	slide := res.Deck.Slides[0]
	layout := res.Deck.Masters[0].Layouts[0]
	raw, _ := json.Marshal(res.Deck)
	var generic map[string]any
	_ = json.Unmarshal(raw, &generic)
	sl := generic["slides"].([]any)[0].(map[string]any)
	sl["shapes"] = append(sl["shapes"].([]any), map[string]any{
		"id": 9, "kind": "media", "xfrm": map[string]any{"x": 10, "y": 10, "cx": 500, "cy": 500},
		"media": map[string]any{"kind": "audio", "alt": "voice",
			"playback": map[string]any{"start": "auto", "loop": true, "volume": 40000},
			"new":      map[string]any{"name": "voice.wav", "data": base64.StdEncoding.EncodeToString(wav)}},
	})
	ms := generic["masters"].([]any)[0].(map[string]any)
	ms["layouts"] = append(ms["layouts"].([]any), map[string]any{"id": "copy", "name": "Copy", "duplicateOf": layout.ID, "showMasterShapes": true, "placeholders": []any{}})
	raw, _ = json.Marshal(generic)
	saved, err := api.SavePptx(res.Token, string(raw))
	if err != nil {
		t.Fatal(err)
	}
	var media *pptx.Media
	for _, sh := range saved.Deck.Slides[0].Shapes {
		if sh.Media != nil {
			media = sh.Media
		}
	}
	if media == nil || media.Kind != "audio" || media.Playback.Start != "auto" || !media.Playback.Loop || *media.Playback.Volume != 40000 || media.Alt != "voice" {
		t.Fatalf("saved media: %+v", media)
	}
	got, err := api.ReadMedia(res.Token, slide.ID, media.RID)
	if err != nil || got.ContentType != "audio/wav" {
		t.Fatalf("ReadMedia: %v %+v", err, got.ContentType)
	}
	if b, _ := base64.StdEncoding.DecodeString(got.Data); string(b) != string(wav) {
		t.Fatal("the media bytes changed")
	}
	if poster, err := api.ReadMedia(res.Token, slide.ID, media.PosterRID); err != nil || !strings.HasPrefix(poster.ContentType, "image/") {
		t.Fatalf("poster: %v", err)
	}
	if n := len(saved.Deck.Masters[0].Layouts); n != 2 || saved.Deck.Masters[0].Layouts[1].Name != "Copy" {
		t.Fatalf("layouts: %+v", saved.Deck.Masters[0].Layouts)
	}
	// the saved file opens as a new session
	if _, err := api.OpenPptx(saved.Data); err != nil {
		t.Fatal(err)
	}
}

// TestPptxAPIChartThroughJSON adds a chart and edits its table with the documented wire names.
func TestPptxAPIChartThroughJSON(t *testing.T) {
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
	save := func(tok string, mut func(sl map[string]any)) pptx.Deck {
		var g map[string]any
		raw, _ := json.Marshal(res.Deck)
		_ = json.Unmarshal(raw, &g)
		mut(g["slides"].([]any)[0].(map[string]any))
		raw, _ = json.Marshal(g)
		out, err := api.SavePptx(tok, string(raw))
		if err != nil {
			t.Fatal(err)
		}
		res.Deck = out.Deck
		return out.Deck
	}
	dk := save(res.Token, func(sl map[string]any) {
		sl["shapes"] = append(sl["shapes"].([]any), map[string]any{"id": 9, "kind": "chart", "xfrm": map[string]any{"x": 1, "y": 1, "cx": 900, "cy": 600},
			"chart": map[string]any{"kind": "line", "title": "T", "legend": "r",
				"table": map[string]any{"categories": []string{"a", "b"}, "series": []any{map[string]any{"name": "s", "values": []any{1, nil}}}}}})
	})
	var ch *pptx.Chart
	for _, sh := range dk.Slides[0].Shapes {
		if sh.Chart != nil {
			ch = sh.Chart
		}
	}
	if ch == nil || ch.Kind != "line" || ch.Table == nil || len(ch.Table.Series) != 1 || ch.Table.Series[0].Values[1] != nil {
		t.Fatalf("chart: %+v", ch)
	}
	dk = save(res.Token, func(sl map[string]any) {
		for _, s := range sl["shapes"].([]any) {
			m := s.(map[string]any)
			if m["kind"] == "chart" {
				c := m["chart"].(map[string]any)
				c["title"] = "T2"
				c["table"].(map[string]any)["categories"] = []string{"a", "b", "c"}
				c["table"].(map[string]any)["series"].([]any)[0].(map[string]any)["values"] = []any{1, 2, 3}
			}
		}
	})
	for _, sh := range dk.Slides[0].Shapes {
		if sh.Chart != nil && (sh.Chart.Title != "T2" || len(sh.Chart.Table.Categories) != 3) {
			t.Fatalf("edited chart: %+v", sh.Chart.Table)
		}
	}
}
