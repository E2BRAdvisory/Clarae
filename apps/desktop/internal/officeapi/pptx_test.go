package officeapi

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/pptx"
	"clarae/apps/desktop/internal/office/session"
)

func TestPptxAPI(t *testing.T) {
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
	if res.ReadOnly || len(res.Deck.Slides) != 1 || res.Token == "" {
		t.Fatalf("open: %+v", res)
	}
	deck := res.Deck
	p := &deck.Slides[0].Shapes[0].Text.Paragraphs[0]
	p.Runs = append(p.Runs, pptx.Run{Text: "x"})
	raw, _ := json.Marshal(deck)
	saved, err := api.SavePptx(res.Token, string(raw))
	if err != nil {
		t.Fatal(err)
	}
	res2, err := api.OpenPptx(saved.Data)
	if err != nil {
		t.Fatal(err)
	}
	if got := res2.Deck.Slides[0].Shapes[0].Text.Paragraphs[0].Runs[0].Text; got != "x" {
		t.Fatalf("saved text %q", got)
	}
	if len(saved.SlideIDs) != 1 || saved.SlideIDs[0] != res.Deck.Slides[0].ID {
		t.Fatalf("ids %v", saved.SlideIDs)
	}
	if len(saved.Deck.Slides) != 1 || saved.Deck.Slides[0].ID != saved.SlideIDs[0] || saved.Deck.Slides[0].Shapes[0].Text.Paragraphs[0].Runs[0].Text != "x" {
		t.Fatalf("saved deck %+v", saved.Deck.Slides)
	}
	if _, err := api.ReadMedia(res.Token, res.Deck.Slides[0].ID, "rId1"); err == nil || !strings.HasPrefix(err.Error(), "unsupported:") && !strings.HasPrefix(err.Error(), "invalid-document:") {
		t.Fatalf("media of a layout rel: %v", err)
	}
	if err := api.ClosePptx(res.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := api.SavePptx(res.Token, string(raw)); !errors.Is(err, session.ErrNoSession) {
		t.Fatalf("save after close: %v", err)
	}
	if _, err := api.OpenPptx("###"); err == nil || !strings.HasPrefix(err.Error(), "invalid-document:") {
		t.Fatalf("bad base64: %v", err)
	}
	if _, err := api.OpenPptx(base64.StdEncoding.EncodeToString([]byte("nope"))); err == nil {
		t.Fatal("garbage opened")
	}
	if _, err := api.SavePptx(res2.Token, "{not json"); err == nil || !strings.HasPrefix(err.Error(), "invalid-document:") {
		t.Fatalf("bad json: %v", err)
	}
}
