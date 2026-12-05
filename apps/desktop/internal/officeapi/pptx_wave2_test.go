package officeapi

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

// The comments and the theme operations (ADR-0080, M45) through the binding: the deck travels as JSON.
func TestPptxAPIWave2CommentsAndThemes(t *testing.T) {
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
	s0 := res.Deck.Slides[0]
	if s0.Comments == nil {
		t.Fatal("a slide is read with an empty comment list, not none")
	}
	raw, _ := json.Marshal(res.Deck)
	if !strings.Contains(string(raw), `"comments":[]`) {
		t.Errorf("the JSON of a slide has no comments field: %.300s", raw)
	}
	deck := `{"slides":[{"id":"` + s0.ID + `","layoutId":"` + s0.LayoutID + `","comments":[
		{"id":"a","author":"Ann","text":"hello","date":"2026-12-05T10:00:00Z","anchor":{"x":10,"y":20}},
		{"id":"b","parentId":"a","author":"Bob","text":"hi Ann"}]}]}`
	saved, err := api.SavePptx(res.Token, deck)
	if err != nil {
		t.Fatal(err)
	}
	cs := saved.Deck.Slides[0].Comments
	if len(cs) != 2 || cs[0].Author != "Ann" || cs[0].Anchor == nil || cs[0].Anchor.Y != 20 || cs[1].ParentID != cs[0].ID || cs[0].ID == "a" {
		t.Fatalf("comments: %+v", cs)
	}
	// a deck without the field leaves them
	again, err := api.SavePptx(res.Token, `{"slides":[{"id":"`+s0.ID+`","layoutId":"`+s0.LayoutID+`","hidden":true}]}`)
	if err != nil || len(again.Deck.Slides[0].Comments) != 2 {
		t.Fatalf("comments after a deck without them: %v %+v", err, again.Deck.Slides[0].Comments)
	}

	if n := len(api.PptxThemes()); n < 3 {
		t.Fatalf("%d themes", n)
	}
	th, err := api.ApplyPptxTheme(res.Token, "aurora")
	if err != nil {
		t.Fatal(err)
	}
	if th.Deck.Theme.Preset != "aurora" || th.Deck.Theme.Colors["accent1"] != "#2A7FBA" {
		t.Errorf("theme: %+v", th.Deck.Theme)
	}
	if b, err := base64.StdEncoding.DecodeString(th.Data); err != nil || len(b) == 0 {
		t.Errorf("data: %v", err)
	}
	if len(th.Deck.Slides[0].Comments) != 2 {
		t.Error("the comments went with the theme change")
	}
	c, err := api.SetPptxThemeColors(res.Token, map[string]string{"accent2": "#010203"})
	if err != nil || c.Deck.Theme.Colors["accent2"] != "#010203" || c.Deck.Theme.Preset != "" {
		t.Errorf("colors: %v %+v", err, c.Deck.Theme)
	}
	f, err := api.SetPptxThemeFonts(res.Token, "Garamond", "Tahoma")
	if err != nil || f.Deck.Theme.MajorFont != "Garamond" || f.Deck.Theme.MinorFont != "Tahoma" {
		t.Errorf("fonts: %v %+v", err, f.Deck.Theme)
	}
	if _, err := api.ApplyPptxTheme(res.Token, "nope"); err == nil || !strings.HasPrefix(err.Error(), "invalid-document:") {
		t.Errorf("unknown theme: %v", err)
	}
	if _, err := api.ApplyPptxTheme("no-such-token", "aurora"); err == nil {
		t.Error("an unknown session was accepted")
	}
	if err := api.ClosePptx(res.Token); err != nil {
		t.Fatal(err)
	}
}
