package pptx

import (
	"encoding/base64"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"testing"
)

func ip(v int) *int        { return &v }
func i64p2(v int64) *int64 { return &v }

func slideXML(t *testing.T, out []byte, n int) string {
	t.Helper()
	return unzip(t, out).str("ppt/slides/slide" + strconv.Itoa(n) + ".xml")
}

func mustContain(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in %s", w, got)
		}
	}
}

func TestLineFullRoundTrip(t *testing.T) {
	src := richFiles(t).zip(t)
	want := Line{Width: 38100, Color: &Color{Scheme: "accent2", Hex: "", Alpha: ip(40000)}, Dash: "lgDash", Cap: "rnd", Join: "bevel",
		Head: "oval", HeadW: "lg", HeadLen: "sm", Tail: "stealth", TailW: "med", TailLen: "lg"}
	out, _, _ := saveEdit(t, src, func(d *Deck) {
		s := &d.Slides[1]
		l := want
		findShape(t, *s, 5).Line = &l // existing shape, line replaced field by field
		s.Shapes = append(s.Shapes, Shape{ID: 30, Kind: KindShape, Geom: "line", Xfrm: &Transform{Cx: 100, Cy: 0}, Line: &l})
	})
	re := mustOpen(t, out).Deck().Slides[1]
	for _, id := range []int{5, 30} {
		got := findShape(t, re, id).Line
		if got == nil || got.Width != want.Width || got.Dash != want.Dash || got.Cap != want.Cap || got.Join != want.Join ||
			got.Head != want.Head || got.HeadW != want.HeadW || got.HeadLen != want.HeadLen ||
			got.Tail != want.Tail || got.TailW != want.TailW || got.TailLen != want.TailLen {
			t.Errorf("shape %d line: %+v", id, got)
		}
		if got.Color == nil || got.Color.Scheme != "accent2" || got.Color.Alpha == nil || *got.Color.Alpha != 40000 {
			t.Errorf("shape %d color: %+v", id, got.Color)
		}
	}
	// what the model does not carry stays on the shape that existed
	mustContain(t, slideXML(t, out, 2), "<a:outerShdw", "<p:style>", "a16:creationId")
}

func TestLineValidation(t *testing.T) {
	src := richFiles(t).zip(t)
	for name, l := range map[string]Line{
		"cap":   {Cap: "round"},
		"join":  {Join: "sharp"},
		"head":  {Head: "bolt"},
		"width": {Width: 1 << 40},
		"alpha": {Color: &Color{Hex: "#000000", Alpha: ip(100001)}},
	} {
		doc := mustOpen(t, src)
		dk := cloneDeck(t, doc.Deck())
		ln := l
		findShape(t, dk.Slides[1], 5).Line = &ln
		if _, _, err := doc.Save(dk); err == nil || !strings.HasPrefix(err.Error(), "invalid-document:") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Changing only the opacity of a theme color keeps the element with its modifiers.
func TestAlphaKeepsColorModifiers(t *testing.T) {
	p := richFiles(t)
	p.replace(t, "ppt/slides/slide2.xml", `<a:solidFill><a:schemeClr val="accent1"/></a:solidFill><a:ln w="19050">`, `<a:solidFill><a:schemeClr val="accent1"><a:lumMod val="75000"/></a:schemeClr></a:solidFill><a:ln w="19050">`)
	src := p.zip(t)
	out, _, _ := saveEdit(t, src, func(d *Deck) {
		f := findShape(t, d.Slides[1], 5).Fill
		f.Color.Alpha = ip(25000)
	})
	mustContain(t, slideXML(t, out, 2), `<a:schemeClr val="accent1"><a:lumMod val="75000"/><a:alpha val="25000"/></a:schemeClr>`)
	f := findShape(t, mustOpen(t, out).Deck().Slides[1], 5).Fill
	if f.Type != "solid" || f.Color.Scheme != "accent1" || *f.Color.Alpha != 25000 {
		t.Errorf("fill %+v", f)
	}
	// and removing it again
	out2, _, _ := saveEdit(t, out, func(d *Deck) { findShape(t, d.Slides[1], 5).Fill.Color.Alpha = nil })
	if strings.Contains(slideXML(t, out2, 2), `<a:alpha val="25000"`) {
		t.Error("alpha not removed")
	}
}

func TestGradientFill(t *testing.T) {
	src := richFiles(t).zip(t)
	lin := &Gradient{Kind: GradLinear, Angle: 5400000, Scaled: bptr(true), Stops: []GradientStop{
		{Pos: 0, Color: &Color{Hex: "#FF0000"}},
		{Pos: 50000, Color: &Color{Scheme: "accent1", Alpha: ip(50000)}},
		{Pos: 100000, Color: &Color{Hex: "#0000FF"}},
	}}
	rad := &Gradient{Kind: GradRadial, Focus: &Crop{L: 25000, T: 25000, R: 75000, B: 75000}, Stops: []GradientStop{
		{Pos: 0, Color: &Color{Hex: "#FFFFFF"}}, {Pos: 100000, Color: &Color{Hex: "#000000"}}}}
	out, _, _ := saveEdit(t, src, func(d *Deck) {
		s := &d.Slides[1]
		findShape(t, *s, 5).Fill = &Fill{Type: "gradient", Gradient: lin}
		findShape(t, *s, 4).Fill = &Fill{Type: "gradient", Gradient: rad}
		s.Background = &Fill{Type: "gradient", Gradient: lin}
		d.Slides[2].Background = &Fill{Type: "gradient", Gradient: rad}
	})
	re := mustOpen(t, out).Deck()
	g := findShape(t, re.Slides[1], 5).Fill
	if g.Type != "gradient" || g.Gradient.Kind != GradLinear || g.Gradient.Angle != 5400000 || len(g.Gradient.Stops) != 3 ||
		g.Gradient.Stops[1].Pos != 50000 || g.Gradient.Stops[1].Color.Scheme != "accent1" || *g.Gradient.Stops[1].Color.Alpha != 50000 {
		t.Errorf("linear: %+v", g.Gradient)
	}
	r := findShape(t, re.Slides[1], 4).Fill.Gradient
	if r == nil || r.Kind != GradRadial || r.Focus == nil || r.Focus.L != 25000 || r.Focus.B != 75000 {
		t.Errorf("radial: %+v", r)
	}
	if bg := re.Slides[1].Background; bg == nil || bg.Type != "gradient" || bg.Gradient.Angle != 5400000 {
		t.Errorf("background: %+v", bg)
	}
	if bg := re.Slides[2].Background; bg == nil || bg.Gradient == nil || bg.Gradient.Kind != GradRadial {
		t.Errorf("background 3: %+v", bg)
	}
	// the stops that did not change keep their element, with the modifiers the model does not carry; the
	// attributes of the gradient it does not carry stay too
	p := richFiles(t)
	p.replace(t, "ppt/slides/slide2.xml", `<a:solidFill><a:schemeClr val="accent1"/></a:solidFill><a:ln w="19050">`,
		`<a:gradFill flip="x" rotWithShape="1"><a:gsLst><a:gs pos="0"><a:schemeClr val="accent1"><a:satMod val="103000"/></a:schemeClr></a:gs><a:gs pos="100000"><a:srgbClr val="FFFFFF"/></a:gs></a:gsLst><a:lin ang="0" scaled="0"/><a:tileRect/></a:gradFill><a:ln w="19050">`)
	out2, _, _ := saveEdit(t, p.zip(t), func(d *Deck) {
		gr := findShape(t, d.Slides[1], 5).Fill.Gradient
		if gr == nil || gr.Kind != GradLinear || len(gr.Stops) != 2 || *gr.RotWithShape != true {
			t.Fatalf("read: %+v", gr)
		}
		gr.Angle = 2700000
		gr.Stops[1].Color = &Color{Hex: "#112233"}
	})
	mustContain(t, slideXML(t, out2, 2), `<a:gradFill rotWithShape="1" flip="x">`, `<a:satMod val="103000"/>`, `<a:lin ang="2700000" scaled="0"/>`, `<a:tileRect/>`, `val="112233"`)
	// bad gradients are refused; a gradient the model cannot carry whole stays "other" and is untouched
	for name, gr := range map[string]*Gradient{
		"one stop": {Kind: GradLinear, Stops: []GradientStop{{Pos: 0, Color: &Color{Hex: "#000000"}}}},
		"kind":     {Kind: "conic", Stops: lin.Stops},
		"pos":      {Kind: GradLinear, Stops: []GradientStop{{Pos: -1, Color: &Color{Hex: "#000000"}}, {Pos: 5, Color: &Color{Hex: "#000000"}}}},
	} {
		doc := mustOpen(t, src)
		dk := cloneDeck(t, doc.Deck())
		findShape(t, dk.Slides[1], 5).Fill = &Fill{Type: "gradient", Gradient: gr}
		if _, _, err := doc.Save(dk); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	p3 := richFiles(t)
	p3.replace(t, "ppt/slides/slide2.xml", `<a:solidFill><a:schemeClr val="accent1"/></a:solidFill><a:ln w="19050">`, `<a:gradFill><a:gsLst><a:gs pos="0"><a:hslClr hue="0" sat="0" lum="0"/></a:gs><a:gs pos="100000"><a:srgbClr val="FFFFFF"/></a:gs></a:gsLst></a:gradFill><a:ln w="19050">`)
	if f := findShape(t, mustOpen(t, p3.zip(t)).Deck().Slides[1], 5).Fill; f.Type != "other" {
		t.Errorf("gradient with a color the model does not know: %+v", f)
	}
}

func TestBackgroundInheritNoneSolid(t *testing.T) {
	src := richFiles(t).zip(t)
	out, _, _ := saveEdit(t, src, func(d *Deck) { d.Slides[1].Background = nil })
	if bg := mustOpen(t, out).Deck().Slides[1].Background; bg != nil {
		t.Errorf("inherit: %+v", bg)
	}
	if strings.Contains(slideXML(t, out, 2), "<p:bg>") {
		t.Error("p:bg stays")
	}
	out, _, _ = saveEdit(t, out, func(d *Deck) {
		d.Slides[1].Background = &Fill{Type: "solid", Color: &Color{Hex: "#102030", Alpha: ip(80000)}}
	})
	bg := mustOpen(t, out).Deck().Slides[1].Background
	if bg == nil || bg.Color.Hex != "#102030" || *bg.Color.Alpha != 80000 {
		t.Errorf("solid: %+v", bg)
	}
	out, _, _ = saveEdit(t, out, func(d *Deck) { d.Slides[1].Background = &Fill{Type: "none"} })
	if bg := mustOpen(t, out).Deck().Slides[1].Background; bg == nil || bg.Type != "none" {
		t.Errorf("none: %+v", bg)
	}
	out, _, _ = saveEdit(t, out, func(d *Deck) { d.Slides[1].Hidden = true })
	if !mustOpen(t, out).Deck().Slides[1].Hidden {
		t.Error("hidden")
	}
	out, _, _ = saveEdit(t, out, func(d *Deck) { d.Slides[1].Hidden = false })
	if mustOpen(t, out).Deck().Slides[1].Hidden || strings.Contains(slideXML(t, out, 2), "show=") {
		t.Error("shown again")
	}
}

func TestChangeLayoutRemapsPlaceholders(t *testing.T) {
	src := richFiles(t).zip(t)
	out, _, _ := saveEdit(t, src, func(d *Deck) { d.Slides[1].LayoutID = "ppt/slideLayouts/slideLayout1.xml" })
	re := mustOpen(t, out).Deck().Slides[1]
	if re.LayoutID != "ppt/slideLayouts/slideLayout1.xml" {
		t.Fatalf("layout %s", re.LayoutID)
	}
	// the content stays, the placeholders now point at the new layout's (title -> ctrTitle, body idx 1 -> subTitle)
	title, body := findShape(t, re, 2), findShape(t, re, 3)
	if title.Ph == nil || title.Ph.Type != "ctrTitle" || body.Ph == nil || body.Ph.Type != "subTitle" || body.Ph.Idx == nil || *body.Ph.Idx != 1 {
		t.Errorf("placeholders: %+v %+v", title.Ph, body.Ph)
	}
	if title.Text.Paragraphs[0].Runs[0].Text != "Quarterly review" || len(findShape(t, re, 3).Text.Paragraphs) != 2 || len(re.Shapes) != 12 {
		t.Errorf("content lost: %d shapes", len(re.Shapes))
	}
	if title.Derived == nil || title.Derived.Xfrm == nil {
		t.Error("geometry is not inherited from the new layout")
	}
	mustContain(t, slideXML(t, out, 2), "<p:timing>", "p14:vortex", "a16:creationId")
	// an unknown layout is refused
	doc := mustOpen(t, src)
	dk := cloneDeck(t, doc.Deck())
	dk.Slides[1].LayoutID = "ppt/slideLayouts/slideLayout99.xml"
	if _, _, err := doc.Save(dk); err == nil {
		t.Error("unknown layout accepted")
	}
	// the model can also say where a placeholder points
	out, _, _ = saveEdit(t, src, func(d *Deck) { findShape(t, d.Slides[1], 3).Ph = &PhRef{Type: "body", Idx: ip(7)} })
	if ph := findShape(t, mustOpen(t, out).Deck().Slides[1], 3).Ph; ph.Type != "body" || *ph.Idx != 7 {
		t.Errorf("ph %+v", ph)
	}
}

func TestResetSlideToLayout(t *testing.T) {
	src := richFiles(t).zip(t)
	// give the title and the body their own position, fill and formatting first
	out, _, _ := saveEdit(t, src, func(d *Deck) {
		s := &d.Slides[1]
		ti := findShape(t, *s, 2)
		ti.Xfrm = &Transform{X: 1, Y: 2, Cx: 3000, Cy: 4000}
		ti.Fill = &Fill{Type: "solid", Color: &Color{Hex: "#FF0000"}}
		ti.Text.Paragraphs[0].Runs[0].Size = 1000
		ti.Text.Paragraphs[0].Runs[0].Color = &Color{Hex: "#00FF00"}
		ti.Text.Paragraphs[0].Align = "r"
		ti.Text.Anchor = "b"
		findShape(t, *s, 4).Xfrm.X = 77 // not a placeholder: must stay
	})
	re := mustOpen(t, out).Deck().Slides[1]
	if findShape(t, re, 2).Xfrm == nil {
		t.Fatal("setup")
	}
	out, _, _ = saveEdit(t, out, func(d *Deck) { d.Slides[1].Reset = true })
	re = mustOpen(t, out).Deck().Slides[1]
	ti := findShape(t, re, 2)
	if ti.Xfrm != nil || ti.Fill != nil || ti.Text.Anchor != "" || ti.Text.Paragraphs[0].Align != "" ||
		ti.Text.Paragraphs[0].Runs[0].Size != 0 || ti.Text.Paragraphs[0].Runs[0].Color != nil {
		t.Errorf("title not reset: %+v %+v", ti, ti.Text.Paragraphs[0])
	}
	if ti.Text.Paragraphs[0].Runs[0].Text != "Quarterly review" {
		t.Error("text lost")
	}
	if ti.Derived == nil || ti.Derived.Xfrm == nil {
		t.Error("no inherited geometry after the reset")
	}
	if findShape(t, re, 4).Xfrm.X != 77 {
		t.Errorf("a shape that is not a placeholder moved: %+v", findShape(t, re, 4).Xfrm)
	}
	if re.Reset {
		t.Error("reset is never read")
	}
	if got := slideXML(t, out, 2); !strings.Contains(got, "a16:creationId") || !strings.Contains(got, "<p:timing>") {
		t.Error("unknown XML lost")
	}
}

func TestReadTransition(t *testing.T) {
	d := mustOpen(t, richFiles(t).zip(t)).Deck()
	tr := d.Slides[1].Info.Transition
	// the alternate content: the standard branch gives the type, the other the real effect and duration
	if tr == nil || tr.Type != TransFade || tr.Effect != "vortex" || tr.DurationMs != 2000 || !tr.AdvanceOnClick || tr.AdvanceAfterMs != nil {
		t.Errorf("slide 2: %+v", tr)
	}
	tr = d.Slides[2].Info.Transition
	if tr == nil || tr.Type != TransWipe || tr.Dir != "l" || tr.DurationMs != 500 {
		t.Errorf("slide 3: %+v", tr)
	}
	if d.Slides[0].Info != nil {
		t.Errorf("slide 1 has no transition: %+v", d.Slides[0].Info)
	}
	cases := []struct {
		xml  string
		want Transition
	}{
		{`<p:transition spd="slow" advClick="0" advTm="3000"><p:push dir="u"/></p:transition>`, Transition{Type: TransPush, Effect: "push", Dir: "u", DurationMs: 1000, AdvanceOnClick: false}},
		{`<p:transition spd="med"><p:pull dir="rd"/></p:transition>`, Transition{Type: TransUncover, Effect: "pull", Dir: "rd", DurationMs: 750, AdvanceOnClick: true}},
		{`<p:transition><p:split orient="vert"/></p:transition>`, Transition{Type: TransSplit, Effect: "split", Dir: "out", Orient: "vert", DurationMs: 500, AdvanceOnClick: true}},
		{`<p:transition><p:zoom/></p:transition>`, Transition{Type: TransZoom, Effect: "zoom", Dir: "in", DurationMs: 500, AdvanceOnClick: true}},
		{`<p:transition><p:cover dir="d"/></p:transition>`, Transition{Type: TransCover, Effect: "cover", Dir: "d", DurationMs: 500, AdvanceOnClick: true}},
		{`<p:transition><p:cut thruBlk="1"/></p:transition>`, Transition{Type: TransCut, Effect: "cut", DurationMs: 500, AdvanceOnClick: true}},
		{`<p:transition><p:randomBar/></p:transition>`, Transition{Type: TransOther, Effect: "randomBar", DurationMs: 500, AdvanceOnClick: true}},
		{`<p:transition spd="fast"/>`, Transition{Type: TransCut, DurationMs: 500, AdvanceOnClick: true}},
	}
	for _, c := range cases {
		p := richFiles(t)
		p.replace(t, "ppt/slides/slide3.xml", `<p:transition spd="fast"><p:wipe/></p:transition>`, c.xml)
		got := mustOpen(t, p.zip(t)).Deck().Slides[2].Info.Transition
		if got == nil {
			t.Errorf("%s: nil", c.xml)
			continue
		}
		if c.want.Type == TransPush {
			if got.AdvanceAfterMs == nil || *got.AdvanceAfterMs != 3000 {
				t.Errorf("advTm: %+v", got)
			}
			got.AdvanceAfterMs = nil
		}
		if *got != c.want {
			t.Errorf("%s:\n got %+v\nwant %+v", c.xml, *got, c.want)
		}
	}
	// the transition is not touched by an edit of the slide
	out, _, _ := saveEdit(t, richFiles(t).zip(t), func(d *Deck) { d.Slides[2].Shapes[0].Xfrm = &Transform{Cx: 5, Cy: 5} })
	mustContain(t, slideXML(t, out, 3), `<p:transition spd="fast"><p:wipe/></p:transition>`)
}

const timingXML = `<p:timing><p:tnLst><p:par><p:cTn id="1" dur="indefinite" restart="never" nodeType="tmRoot"><p:childTnLst><p:seq concurrent="1" nextAc="seek"><p:cTn id="2" dur="indefinite" nodeType="mainSeq"><p:childTnLst>` +
	// click 1: fly in from the left on shape 4, with a fade of shape 5 starting together
	`<p:par><p:cTn id="3" fill="hold"><p:stCondLst><p:cond delay="indefinite"/></p:stCondLst><p:childTnLst><p:par><p:cTn id="4" fill="hold"><p:stCondLst><p:cond delay="0"/></p:stCondLst><p:childTnLst>` +
	`<p:par><p:cTn id="5" presetID="2" presetClass="entr" presetSubtype="8" fill="hold" nodeType="clickEffect"><p:stCondLst><p:cond delay="0"/></p:stCondLst><p:childTnLst><p:set><p:cBhvr><p:cTn id="6" dur="1" fill="hold"><p:stCondLst><p:cond delay="0"/></p:stCondLst></p:cTn><p:tgtEl><p:spTgt spid="4"/></p:tgtEl><p:attrNameLst><p:attrName>style.visibility</p:attrName></p:attrNameLst></p:cBhvr><p:to><p:strVal val="visible"/></p:to></p:set><p:anim calcmode="lin" valueType="num"><p:cBhvr additive="base"><p:cTn id="7" dur="500" fill="hold"/><p:tgtEl><p:spTgt spid="4"/></p:tgtEl><p:attrNameLst><p:attrName>ppt_x</p:attrName></p:attrNameLst></p:cBhvr></p:anim></p:childTnLst></p:cTn></p:par>` +
	`<p:par><p:cTn id="8" presetID="10" presetClass="entr" presetSubtype="0" fill="hold" nodeType="withEffect"><p:stCondLst><p:cond delay="250"/></p:stCondLst><p:childTnLst><p:set><p:cBhvr><p:cTn id="9" dur="1" fill="hold"/><p:tgtEl><p:spTgt spid="5"/></p:tgtEl><p:attrNameLst><p:attrName>style.visibility</p:attrName></p:attrNameLst></p:cBhvr></p:set><p:animEffect transition="in" filter="fade"><p:cBhvr><p:cTn id="10" dur="750"/><p:tgtEl><p:spTgt spid="5"/></p:tgtEl></p:cBhvr></p:animEffect></p:childTnLst></p:cTn></p:par>` +
	`</p:childTnLst></p:cTn></p:par></p:childTnLst></p:cTn></p:par>` +
	// click 2: the second paragraph of the body appears, then the shape wipes out from the right, and an emphasis
	`<p:par><p:cTn id="11" fill="hold"><p:stCondLst><p:cond delay="indefinite"/></p:stCondLst><p:childTnLst><p:par><p:cTn id="12" fill="hold"><p:stCondLst><p:cond delay="0"/></p:stCondLst><p:childTnLst>` +
	`<p:par><p:cTn id="13" presetID="1" presetClass="entr" presetSubtype="0" fill="hold" nodeType="clickEffect"><p:stCondLst><p:cond delay="0"/></p:stCondLst><p:childTnLst><p:set><p:cBhvr><p:cTn id="14" dur="1" fill="hold"/><p:tgtEl><p:spTgt spid="3"><p:txEl><p:pRg st="1" end="1"/></p:txEl></p:spTgt></p:tgtEl><p:attrNameLst><p:attrName>style.visibility</p:attrName></p:attrNameLst></p:cBhvr></p:set></p:childTnLst></p:cTn></p:par>` +
	`</p:childTnLst></p:cTn></p:par><p:par><p:cTn id="15" fill="hold"><p:stCondLst><p:cond delay="500"/></p:stCondLst><p:childTnLst>` +
	`<p:par><p:cTn id="16" presetID="22" presetClass="exit" presetSubtype="2" fill="hold" nodeType="afterEffect"><p:stCondLst><p:cond delay="0"/></p:stCondLst><p:childTnLst><p:animEffect transition="out" filter="wipe(right)"><p:cBhvr><p:cTn id="17" dur="500"/><p:tgtEl><p:spTgt spid="6"/></p:tgtEl></p:cBhvr></p:animEffect></p:childTnLst></p:cTn></p:par>` +
	`<p:par><p:cTn id="18" presetID="6" presetClass="emph" presetSubtype="0" fill="hold" nodeType="withEffect"><p:stCondLst><p:cond delay="0"/></p:stCondLst><p:childTnLst><p:animScale><p:cBhvr><p:cTn id="19" dur="2000" fill="hold"/><p:tgtEl><p:spTgt spid="5"/></p:tgtEl></p:cBhvr></p:animScale></p:childTnLst></p:cTn></p:par>` +
	`<p:par><p:cTn id="20" presetID="23" presetClass="entr" presetSubtype="16" fill="hold" nodeType="afterEffect"><p:stCondLst><p:cond delay="0"/></p:stCondLst><p:childTnLst><p:anim><p:cBhvr><p:cTn id="21" dur="500" fill="hold"/><p:tgtEl><p:spTgt spid="7"/></p:tgtEl><p:attrNameLst><p:attrName>ppt_w</p:attrName></p:attrNameLst></p:cBhvr></p:anim><p:anim><p:cBhvr><p:cTn id="22" dur="500" fill="hold"/><p:tgtEl><p:spTgt spid="7"/></p:tgtEl><p:attrNameLst><p:attrName>ppt_h</p:attrName></p:attrNameLst></p:cBhvr></p:anim></p:childTnLst></p:cTn></p:par>` +
	`</p:childTnLst></p:cTn></p:par></p:childTnLst></p:cTn></p:par>` +
	`</p:childTnLst></p:cTn><p:prevCondLst><p:cond evt="onPrev" delay="0"><p:tgtEl><p:sldTgt/></p:tgtEl></p:cond></p:prevCondLst><p:nextCondLst><p:cond evt="onNext" delay="0"><p:tgtEl><p:sldTgt/></p:tgtEl></p:cond></p:nextCondLst></p:seq></p:childTnLst></p:cTn></p:par></p:tnLst></p:timing>`

func TestReadBuilds(t *testing.T) {
	p := richFiles(t)
	s := p.str("ppt/slides/slide2.xml")
	i, j := strings.Index(s, "<p:timing>"), strings.Index(s, "</p:timing>")+len("</p:timing>")
	p.parts["ppt/slides/slide2.xml"] = []byte(s[:i] + timingXML + s[j:])
	src := p.zip(t)
	d := mustOpen(t, src).Deck()
	b := d.Slides[1].Info.Builds
	one := func(v int) *int { return &v }
	want := []Build{
		{ShapeID: 4, Effect: EffectFly, Kind: BuildEntrance, Trigger: TriggerClick, Dir: "l", DurationMs: 500},
		{ShapeID: 5, Effect: EffectFade, Kind: BuildEntrance, Trigger: TriggerWith, DelayMs: 250, DurationMs: 750},
		{ShapeID: 3, Effect: EffectAppear, Kind: BuildEntrance, Trigger: TriggerClick, Paragraph: true, ParaStart: one(1), ParaEnd: one(1)},
		{ShapeID: 6, Effect: EffectWipe, Kind: BuildExit, Trigger: TriggerAfter, Dir: "r", DurationMs: 500},
		{ShapeID: 5, Effect: EffectOther, Kind: BuildEmphasis, Trigger: TriggerWith, DurationMs: 2000},
		{ShapeID: 7, Effect: EffectZoom, Kind: BuildEntrance, Trigger: TriggerAfter, DurationMs: 500},
	}
	if len(b) != len(want) {
		t.Fatalf("%d builds: %+v", len(b), b)
	}
	for i := range want {
		if string(canonJSON(b[i])) != string(canonJSON(want[i])) {
			t.Errorf("build %d:\n got %s\nwant %s", i, canonJSON(b[i]), canonJSON(want[i]))
		}
	}
	// the timing tree is not touched by an edit of the slide
	out, _, _ := saveEdit(t, src, func(d *Deck) { findShape(t, d.Slides[1], 4).Xfrm.X = 1 })
	if !strings.Contains(slideXML(t, out, 2), timingXML) {
		t.Error("p:timing changed")
	}
	// a slide with an empty sequence has none
	if bs := mustOpen(t, richFiles(t).zip(t)).Deck().Slides[1].Info.Builds; len(bs) != 0 {
		t.Errorf("empty sequence: %+v", bs)
	}
}

func TestGroupAndUngroupKeepShapes(t *testing.T) {
	src := richFiles(t).zip(t)
	// group the textbox and the rounded rectangle (their elements, with the effect list and the style,
	// move into the new group), and take the oval out of group 8
	out, _, _ := saveEdit(t, src, func(d *Deck) {
		s := &d.Slides[1]
		var keep []Shape
		var members []Shape
		for _, sh := range s.Shapes {
			switch sh.ID {
			case 4, 5:
				members = append(members, sh)
			default:
				keep = append(keep, sh)
			}
		}
		g := Shape{ID: 40, Kind: KindGroup, Xfrm: &Transform{X: 914400, Y: 4800000, Cx: 6000000, Cy: 900000}, Children: members}
		keep = append(keep, g)
		s.Shapes = keep
	})
	re := mustOpen(t, out).Deck().Slides[1]
	g := findShape(t, re, 40)
	if g.Kind != KindGroup || len(g.Children) != 2 || g.Xfrm.ChCx == nil || *g.Xfrm.ChCx != 6000000 || *g.Xfrm.ChX != 914400 {
		t.Fatalf("group: %+v", g)
	}
	got := slideXML(t, out, 2)
	mustContain(t, got, "<a:outerShdw", "<p:style>", `<a:buFont typeface="Arial"/>`)
	if strings.Count(got, `name="Rounded Rectangle 4"`) != 1 {
		t.Error("the shape was duplicated instead of moved")
	}
	// and back: the group is deleted, its children are top-level shapes again, identity space
	out2, _, _ := saveEdit(t, out, func(d *Deck) {
		s := &d.Slides[1]
		var keep []Shape
		var kids []Shape
		for _, sh := range s.Shapes {
			if sh.ID == 40 {
				kids = sh.Children
				continue
			}
			keep = append(keep, sh)
		}
		keep = append(keep, kids...)
		s.Shapes = keep
	})
	re2 := mustOpen(t, out2).Deck().Slides[1]
	for _, sh := range re2.Shapes {
		if sh.ID == 40 {
			t.Fatal("group stays")
		}
	}
	if findShape(t, re2, 5).Xfrm.Rot != 900000 || findShape(t, re2, 4).Xfrm.X != 914400 {
		t.Errorf("children moved: %+v %+v", findShape(t, re2, 5).Xfrm, findShape(t, re2, 4).Xfrm)
	}
	mustContain(t, slideXML(t, out2, 2), "<a:outerShdw", "<p:style>")
}

// A shape taken out of a scaled and rotated group, with its transform as read, lands where it was drawn.
func TestUngroupConvertsChildSpace(t *testing.T) {
	p := richFiles(t)
	// group 8: at (6000000,2000000), 2000000x1000000, child space 0,0 1000000x500000 (scale 2), rotated 90 degrees
	p.replace(t, "ppt/slides/slide2.xml", `<a:xfrm><a:off x="6000000" y="2000000"/><a:ext cx="2000000" cy="1000000"/><a:chOff x="0" y="0"/><a:chExt cx="2000000" cy="1000000"/></a:xfrm>`,
		`<a:xfrm rot="5400000"><a:off x="6000000" y="2000000"/><a:ext cx="2000000" cy="1000000"/><a:chOff x="0" y="0"/><a:chExt cx="1000000" cy="500000"/></a:xfrm>`)
	src := p.zip(t)
	out, _, _ := saveEdit(t, src, func(d *Deck) {
		s := &d.Slides[1]
		var keep []Shape
		var kids []Shape
		for _, sh := range s.Shapes {
			if sh.ID == 8 {
				kids = sh.Children
				continue
			}
			keep = append(keep, sh)
		}
		keep = append(keep, kids...)
		s.Shapes = keep
	})
	re := mustOpen(t, out).Deck().Slides[1]
	r := findShape(t, re, 14).Xfrm // the rect: child (0,0) 900000x1000000 -> 1800000x2000000 in the slide
	want := mapOutOfGroup(Transform{X: 6000000, Y: 2000000, Cx: 2000000, Cy: 1000000, Rot: 5400000, ChX: i64p2(0), ChY: i64p2(0), ChCx: i64p2(1000000), ChCy: i64p2(500000)},
		Transform{X: 0, Y: 0, Cx: 900000, Cy: 1000000})
	if r.X != want.X || r.Y != want.Y || r.Cx != 1800000 || r.Cy != 2000000 || r.Rot != 5400000 {
		t.Errorf("got %+v want %+v", r, want)
	}
	// by hand: the scaled child centre (6900000,3000000) turns 90 degrees clockwise about the group centre (7000000,2500000)
	cx, cy := 6000000+900000.0, 2000000+1000000.0 // unrotated centre of the scaled child
	dx, dy := cx-7000000, cy-2500000
	rx, ry := 7000000-dy, 2500000+dx // rotation by +90 degrees clockwise (y down)
	if math.Abs(float64(r.X)+float64(r.Cx)/2-rx) > 1 || math.Abs(float64(r.Y)+float64(r.Cy)/2-ry) > 1 {
		t.Errorf("centre (%v,%v), want (%v,%v)", float64(r.X)+float64(r.Cx)/2, float64(r.Y)+float64(r.Cy)/2, rx, ry)
	}
}

func TestTableCellFillBordersMerge(t *testing.T) {
	src := richFiles(t).zip(t)
	solid := &Fill{Type: "solid", Color: &Color{Hex: "#FFEEDD", Alpha: ip(90000)}}
	bl := &Line{Width: 12700, Color: &Color{Hex: "#112233"}, Dash: "dash"}
	out, _, _ := saveEdit(t, src, func(d *Deck) {
		tb := findShape(t, d.Slides[1], 7).Table
		tb.Rows[0].Cells[0].Fill = solid
		tb.Rows[0].Cells[0].GridSpan = 2 // merge the header cells
		tb.Rows[0].Cells[1].HMerge = true
		tb.Rows[0].Cells[1].Text = TextBody{Paragraphs: []Paragraph{{Runs: []Run{}}}}
		tb.Rows[1].Cells[1].Borders = &CellBorders{L: bl, B: &Line{None: true}, TlToBr: bl}
		tb.Rows[1].Cells[1].Fill = &Fill{Type: "gradient", Gradient: &Gradient{Kind: GradLinear, Stops: []GradientStop{{Pos: 0, Color: &Color{Hex: "#000000"}}, {Pos: 100000, Color: &Color{Hex: "#FFFFFF"}}}}}
	})
	tb := findShape(t, mustOpen(t, out).Deck().Slides[1], 7).Table
	c00, c01, c11 := tb.Rows[0].Cells[0], tb.Rows[0].Cells[1], tb.Rows[1].Cells[1]
	if c00.GridSpan != 2 || !c01.HMerge || c00.Fill == nil || c00.Fill.Color.Hex != "#FFEEDD" || *c00.Fill.Color.Alpha != 90000 {
		t.Errorf("merge or fill: %+v %+v", c00, c01)
	}
	if c11.Borders == nil || c11.Borders.L == nil || c11.Borders.L.Width != 12700 || c11.Borders.L.Dash != "dash" || c11.Borders.B == nil || !c11.Borders.B.None || c11.Borders.TlToBr == nil || c11.Borders.R != nil {
		t.Errorf("borders: %+v", c11.Borders)
	}
	if c11.Fill == nil || c11.Fill.Type != "gradient" {
		t.Errorf("cell gradient: %+v", c11.Fill)
	}
	got := slideXML(t, out, 2)
	mustContain(t, got, `gridSpan="2"`, `hMerge="1"`, "<a:lnL ", "<a:lnTlToBr ", "a16:rowId val=\"10\"")
	// the order of the children of a:tcPr follows the schema (borders, then the fill)
	if i, j := strings.Index(got, "<a:lnL "), strings.Index(got, "<a:gradFill"); i < 0 || j < 0 || i > j {
		t.Error("tcPr order")
	}
	// split again, drop the fill and a border
	out2, _, _ := saveEdit(t, out, func(d *Deck) {
		tb := findShape(t, d.Slides[1], 7).Table
		tb.Rows[0].Cells[0].GridSpan = 0
		tb.Rows[0].Cells[0].Fill = nil
		tb.Rows[0].Cells[1].HMerge = false
		tb.Rows[1].Cells[1].Borders.L = nil
	})
	tb = findShape(t, mustOpen(t, out2).Deck().Slides[1], 7).Table
	if tb.Rows[0].Cells[0].GridSpan != 0 || tb.Rows[0].Cells[1].HMerge || tb.Rows[0].Cells[0].Fill != nil || tb.Rows[1].Cells[1].Borders.L != nil || tb.Rows[1].Cells[1].Borders.B == nil {
		t.Errorf("split: %+v", tb.Rows)
	}
	// a new row does not inherit the fill and the merge of the row it was cloned from
	out3, _, _ := saveEdit(t, out, func(d *Deck) {
		tb := findShape(t, d.Slides[1], 7).Table
		tb.Rows = append(tb.Rows, TableRow{H: 300, Cells: []TableCell{{}, {}}})
	})
	tb = findShape(t, mustOpen(t, out3).Deck().Slides[1], 7).Table
	if len(tb.Rows) != 3 || tb.Rows[2].Cells[1].Fill != nil || tb.Rows[2].Cells[1].Borders != nil || tb.Rows[2].Cells[0].GridSpan != 0 {
		t.Errorf("new row: %+v", tb.Rows[2])
	}
	// a new table with fills and merges
	out4, _, _ := saveEdit(t, src, func(d *Deck) {
		nt := tinyTable()
		nt.Rows[0].Cells[0].Fill = solid
		nt.Rows[0].Cells[0].Borders = &CellBorders{T: bl}
		d.Slides[2].Shapes = append(d.Slides[2].Shapes, Shape{ID: 50, Kind: KindTable, Xfrm: &Transform{Cx: 2000, Cy: 400}, Table: nt})
	})
	nt := findShape(t, mustOpen(t, out4).Deck().Slides[2], 50).Table
	if nt.Rows[0].Cells[0].Fill == nil || nt.Rows[0].Cells[0].Borders == nil || nt.Rows[0].Cells[0].Borders.T == nil {
		t.Errorf("new table: %+v", nt.Rows[0].Cells[0])
	}
}

func TestPictureCropAndChangeImage(t *testing.T) {
	src := richFiles(t).zip(t)
	out, _, _ := saveEdit(t, src, func(d *Deck) {
		pc := findShape(t, d.Slides[1], 6).Picture
		pc.Crop = &Crop{L: 1000, T: 2000, R: 3000, B: 4000}
	})
	pic := findShape(t, mustOpen(t, out).Deck().Slides[1], 6).Picture
	if pic.Crop == nil || pic.Crop.L != 1000 || pic.Crop.B != 4000 {
		t.Errorf("crop %+v", pic.Crop)
	}
	mustContain(t, slideXML(t, out, 2), `<a:srcRect l="1000" t="2000" r="3000" b="4000"/>`)
	out, _, _ = saveEdit(t, out, func(d *Deck) { findShape(t, d.Slides[1], 6).Picture.Crop = &Crop{} })
	if pic := findShape(t, mustOpen(t, out).Deck().Slides[1], 6).Picture; pic.Crop != nil {
		t.Errorf("crop not removed: %+v", pic.Crop)
	}
	// a crop that leaves nothing is refused
	doc := mustOpen(t, src)
	dk := cloneDeck(t, doc.Deck())
	findShape(t, dk.Slides[1], 6).Picture.Crop = &Crop{L: 60000, R: 60000}
	if _, _, err := doc.Save(dk); err == nil {
		t.Error("empty crop accepted")
	}
	// change the picture: new bytes, same place and size, the old image leaves the file when nothing uses it
	png := base64.StdEncoding.EncodeToString(append(tinyPNG(), 0))
	before := mustOpen(t, src).Deck().Slides[2]
	out2, _, _ := saveEdit(t, src, func(d *Deck) {
		findShape(t, d.Slides[2], 3).Picture.Media = &NewMedia{ContentType: "image/png", Data: png}
	})
	after := mustOpen(t, out2).Deck().Slides[2]
	b, a := findShape(t, before, 3), findShape(t, after, 3)
	if a.Picture.RID == b.Picture.RID && unzip(t, out2).parts["ppt/media/image2.png"] == nil {
		t.Error("image not replaced")
	}
	if a.Xfrm.X != b.Xfrm.X || a.Xfrm.Cx != b.Xfrm.Cx || a.Picture.Media != nil {
		t.Errorf("geometry: %+v %+v", a.Xfrm, b.Xfrm)
	}
	data, _, err := mustOpen(t, out2).ReadMedia(after.ID, a.Picture.RID)
	if err != nil || len(data) != len(tinyPNG())+1 {
		t.Errorf("new image: %d %v", len(data), err)
	}
	// slide 2 still has its image (used by two pictures)
	out3, _, _ := saveEdit(t, src, func(d *Deck) {
		findShape(t, d.Slides[1], 6).Picture.Media = &NewMedia{ContentType: "image/png", Data: png}
	})
	if !strings.Contains(unzip(t, out3).str("ppt/slides/_rels/slide2.xml.rels"), "image1.png") {
		t.Error("an image still used by the fallback picture was dropped")
	}
	// hostile: not an image
	doc = mustOpen(t, src)
	dk = cloneDeck(t, doc.Deck())
	findShape(t, dk.Slides[2], 3).Picture.Media = &NewMedia{ContentType: "image/png", Data: base64.StdEncoding.EncodeToString([]byte("not a png"))}
	if _, _, err := doc.Save(dk); err == nil {
		t.Error("not an image accepted")
	}
	// point at another image relationship of the slide
	doc = mustOpen(t, src)
	dk = cloneDeck(t, doc.Deck())
	findShape(t, dk.Slides[2], 3).Picture.RID = "rId99"
	if _, _, err := doc.Save(dk); err == nil {
		t.Error("unknown relationship accepted")
	}
}

func TestPresetsAndAdjust(t *testing.T) {
	p := richFiles(t)
	// a bent connector with a mid adjust, and an unknown preset
	s := p.str("ppt/slides/slide2.xml")
	s = strings.Replace(s, `<a:prstGeom prst="straightConnector1"><a:avLst/></a:prstGeom>`, `<a:prstGeom prst="bentConnector3"><a:avLst><a:gd name="adj1" fmla="val 30000"/></a:avLst></a:prstGeom>`, 1)
	s = strings.Replace(s, `<a:prstGeom prst="ellipse"><a:avLst/></a:prstGeom>`, `<a:prstGeom prst="notAShape"><a:avLst/></a:prstGeom>`, 1)
	p.parts["ppt/slides/slide2.xml"] = []byte(s)
	src := p.zip(t)
	d := mustOpen(t, src).Deck().Slides[1]
	cx := findShape(t, d, 13)
	if cx.Kind != KindShape || cx.Geom != "bentConnector3" || len(cx.Adj) != 1 || cx.Adj[0].Name != "adj1" || *cx.Adj[0].Val != 30000 {
		t.Errorf("connector: %+v", cx)
	}
	var grp *Shape
	for i := range d.Shapes {
		if d.Shapes[i].ID == 8 {
			grp = &d.Shapes[i]
		}
	}
	if grp.Children[1].Kind != KindOpaque || grp.Children[1].Opaque.Label != "preset:notAShape" {
		t.Errorf("unknown preset: %+v", grp.Children[1])
	}
	if rr := findShape(t, d, 5); len(rr.Adj) != 1 || rr.Adj[0].Name != "adj" || *rr.Adj[0].Val != 25000 {
		t.Errorf("roundRect adj: %+v", rr.Adj)
	}
	// edit the adjust of the rounded rectangle and of the connector; move the connector
	out, _, _ := saveEdit(t, src, func(d *Deck) {
		sl := &d.Slides[1]
		findShape(t, *sl, 5).Adj = []Adjust{{Name: "adj", Val: i64p2(50000)}}
		c := findShape(t, *sl, 13)
		c.Adj = []Adjust{{Name: "adj1", Val: i64p2(70000)}, {Name: "adj2", Fmla: "*/ w 1 2"}}
		c.Xfrm.X = 5
	})
	re := mustOpen(t, out).Deck().Slides[1]
	if a := findShape(t, re, 5).Adj; len(a) != 1 || *a[0].Val != 50000 {
		t.Errorf("adj: %+v", a)
	}
	if a := findShape(t, re, 13).Adj; len(a) != 2 || *a[0].Val != 70000 || a[1].Fmla != "*/ w 1 2" || a[1].Val != nil {
		t.Errorf("connector adj: %+v", a)
	}
	if findShape(t, re, 13).Line.Tail != "triangle" {
		t.Error("connector line lost")
	}
	// a new shape with any preset and its adjust values
	out, _, _ = saveEdit(t, src, func(d *Deck) {
		sl := &d.Slides[2]
		sl.Shapes = append(sl.Shapes,
			Shape{ID: 60, Kind: KindShape, Geom: "star6", Xfrm: &Transform{Cx: 10, Cy: 10}, Adj: []Adjust{{Name: "adj", Val: i64p2(30000)}, {Name: "hf", Val: i64p2(115470)}}},
			Shape{ID: 61, Kind: KindShape, Geom: "flowChartDecision", Xfrm: &Transform{Cx: 10, Cy: 10}},
			Shape{ID: 62, Kind: KindTextbox, Geom: "cloud", Xfrm: &Transform{Cx: 10, Cy: 10}},
		)
	})
	re = mustOpen(t, out).Deck().Slides[2]
	if sh := findShape(t, re, 60); sh.Geom != "star6" || len(sh.Adj) != 2 || *sh.Adj[1].Val != 115470 {
		t.Errorf("star6: %+v", sh)
	}
	if findShape(t, re, 61).Geom != "flowChartDecision" || findShape(t, re, 62).Geom != "cloud" {
		t.Error("presets")
	}
	// changing the preset drops the adjust values of the old one, unless the model gives new ones
	out, _, _ = saveEdit(t, src, func(d *Deck) { findShape(t, d.Slides[1], 5).Geom = "snip2SameRect" })
	if sh := findShape(t, mustOpen(t, out).Deck().Slides[1], 5); sh.Geom != "snip2SameRect" || len(sh.Adj) != 0 {
		t.Errorf("changed: %+v", sh)
	}
	out, _, _ = saveEdit(t, src, func(d *Deck) {
		sh := findShape(t, d.Slides[1], 5)
		sh.Geom, sh.Adj = "snip2SameRect", []Adjust{{Name: "adj1", Val: i64p2(1000)}}
	})
	if sh := findShape(t, mustOpen(t, out).Deck().Slides[1], 5); len(sh.Adj) != 1 || sh.Adj[0].Name != "adj1" {
		t.Errorf("changed with adj: %+v", sh)
	}
	// refused: unknown preset, bad names, duplicates, a formula-less adjust
	for name, edit := range map[string]func(*Deck){
		"preset": func(d *Deck) { findShape(t, d.Slides[1], 5).Geom = "notAShape" },
		"name":   func(d *Deck) { findShape(t, d.Slides[1], 5).Adj = []Adjust{{Name: "a b", Val: i64p2(1)}} },
		"dup": func(d *Deck) {
			findShape(t, d.Slides[1], 5).Adj = []Adjust{{Name: "adj", Val: i64p2(1)}, {Name: "adj", Val: i64p2(2)}}
		},
		"empty": func(d *Deck) { findShape(t, d.Slides[1], 5).Adj = []Adjust{{Name: "adj"}} },
		"toolong": func(d *Deck) {
			findShape(t, d.Slides[1], 5).Adj = []Adjust{{Name: "adj", Fmla: strings.Repeat("x", 600)}}
		},
	} {
		doc := mustOpen(t, src)
		dk := cloneDeck(t, doc.Deck())
		edit(&dk)
		if _, _, err := doc.Save(dk); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestPresetListIsComplete(t *testing.T) {
	if len(supportedPresets) != 186 {
		t.Errorf("%d presets", len(supportedPresets))
	}
	for _, p := range []string{"rect", "line", "straightConnector1", "star5", "chartPlus", "wedgeRoundRectCallout", "mathNotEqual", "gear9", "actionButtonMovie"} {
		if !supportedPresets[p] {
			t.Errorf("%s missing", p)
		}
	}
}

func TestNewFieldsSurviveJSON(t *testing.T) {
	d := mustOpen(t, richFiles(t).zip(t)).Deck()
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{`"transition":{`, `"adj":[{"name":"adj","val":25000}]`, `"advanceOnClick":true`} {
		if !strings.Contains(string(raw), f) {
			t.Errorf("JSON lacks %s", f)
		}
	}
	var back Deck
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if !same(d, back) {
		t.Error("the deck changed through JSON")
	}
	// no edit, no change: an unchanged deck is copied byte for byte
	src := richFiles(t).zip(t)
	out, _, _ := saveEdit(t, src, func(*Deck) {})
	partsEqual(t, src, out)
}
