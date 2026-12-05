package pptx

import (
	"encoding/base64"
	"strings"
	"testing"
)

// mp4Bytes and wavBytes are the first bytes of the formats (the engine never decodes them).
var (
	mp4Bytes = append([]byte{0, 0, 0, 0x18}, []byte("ftypmp42\x00\x00\x00\x00mp42isom")...)
	wavBytes = append([]byte("RIFF\x24\x00\x00\x00WAVEfmt "), make([]byte, 20)...)
)

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

// mediaPic is a p:pic as PowerPoint writes a video (link, embed, trim) with a preview image.
func mediaPic(id int, kind, link, embed, poster, extra string) string {
	elem := "videoFile"
	if kind == "audio" {
		elem = "audioFile"
	}
	return `<p:pic><p:nvPicPr><p:cNvPr id="` + itoa(int64(id)) + `" name="Clip" descr="A clip"><a:hlinkClick r:id="" action="ppaction://media"/></p:cNvPr><p:cNvPicPr><a:picLocks noChangeAspect="1"/></p:cNvPicPr><p:nvPr><a:` + elem + ` r:link="` + link + `"/><p:extLst><p:ext uri="{DAA4B4D4-6D71-4841-9C94-3DE7FCFB9230}"><p14:media xmlns:p14="http://schemas.microsoft.com/office/powerpoint/2010/main" r:embed="` + embed + `">` + extra + `</p14:media></p:ext></p:extLst></p:nvPr></p:nvPicPr><p:blipFill><a:blip r:embed="` + poster + `"/><a:stretch><a:fillRect/></a:stretch></p:blipFill><p:spPr><a:xfrm><a:off x="1000" y="2000"/><a:ext cx="3000" cy="2000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic>`
}

// callGroup is the click step of a media call as PowerPoint writes it.
func callGroup(base int, spid int, nodeType string, auto bool) string {
	cond := ""
	if auto {
		cond = `<p:cond evt="onBegin" delay="0"><p:tn val="2"/></p:cond>`
	}
	i := func(k int) string { return itoa(int64(base + k)) }
	return `<p:par><p:cTn id="` + i(0) + `" fill="hold"><p:stCondLst><p:cond delay="indefinite"/>` + cond + `</p:stCondLst><p:childTnLst><p:par><p:cTn id="` + i(1) + `" fill="hold"><p:stCondLst><p:cond delay="0"/></p:stCondLst><p:childTnLst><p:par><p:cTn id="` + i(2) + `" presetID="1" presetClass="mediacall" presetSubtype="0" fill="hold" nodeType="` + nodeType + `"><p:stCondLst><p:cond delay="0"/></p:stCondLst><p:childTnLst><p:cmd type="call" cmd="playFrom(0.0)"><p:cBhvr><p:cTn id="` + i(3) + `" dur="1" fill="hold"/><p:tgtEl><p:spTgt spid="` + itoa(int64(spid)) + `"/></p:tgtEl></p:cBhvr></p:cmd></p:childTnLst></p:cTn></p:par></p:childTnLst></p:cTn></p:par></p:childTnLst></p:cTn></p:par>`
}

func mediaNodeXML(id int, kind string, spid int, attrs string, repeat bool) string {
	rep := ""
	if repeat {
		rep = ` repeatCount="indefinite"`
	}
	return `<p:` + kind + `><p:cMediaNode` + attrs + `><p:cTn id="` + itoa(int64(id)) + `" fill="hold" display="0"` + rep + `><p:stCondLst><p:cond delay="indefinite"/></p:stCondLst></p:cTn><p:tgtEl><p:spTgt spid="` + itoa(int64(spid)) + `"/></p:tgtEl></p:cMediaNode></p:` + kind + `>`
}

func timingWith(groups, nodes string) string {
	return `<p:timing><p:tnLst><p:par><p:cTn id="1" dur="indefinite" restart="never" nodeType="tmRoot"><p:childTnLst><p:seq concurrent="1" nextAc="seek"><p:cTn id="2" dur="indefinite" nodeType="mainSeq"><p:childTnLst>` + groups + `</p:childTnLst></p:cTn><p:prevCondLst><p:cond evt="onPrev" delay="0"><p:tgtEl><p:sldTgt/></p:tgtEl></p:cond></p:prevCondLst><p:nextCondLst><p:cond evt="onNext" delay="0"><p:tgtEl><p:sldTgt/></p:tgtEl></p:cond></p:nextCondLst></p:seq>` + nodes + `</p:childTnLst></p:cTn></p:par></p:tnLst></p:timing>`
}

// mediaFiles is blankFiles with, on slide 1, a video (id 4, trim, click start, loop, volume 80%) and a
// sound (id 5, automatic start, muted).
func mediaFiles(t testing.TB) *pkgFiles {
	p := blankFiles(t)
	p.replace(t, "[Content_Types].xml", "<Default Extension=\"xml\"", `<Default Extension="png" ContentType="image/png"/><Default Extension="mp4" ContentType="video/mp4"/><Default Extension="wav" ContentType="audio/wav"/><Default Extension="xml"`)
	p.parts["ppt/media/media1.mp4"], p.parts["ppt/media/media2.wav"], p.parts["ppt/media/image1.png"] = mp4Bytes, wavBytes, tinyPNG()
	p.names = append(p.names, "ppt/media/media1.mp4", "ppt/media/media2.wav", "ppt/media/image1.png")
	p.set("ppt/slides/_rels/slide1.xml.rels", relsXML(
		[3]string{"rId1", relBase + "slideLayout", "../slideLayouts/slideLayout1.xml"},
		[3]string{"rId2", relBase + "video", "../media/media1.mp4"},
		[3]string{"rId3", "http://schemas.microsoft.com/office/2007/relationships/media", "../media/media1.mp4"},
		[3]string{"rId4", relBase + "image", "../media/image1.png"},
		[3]string{"rId5", relBase + "audio", "../media/media2.wav"},
		[3]string{"rId6", "http://schemas.microsoft.com/office/2007/relationships/media", "../media/media2.wav"},
	))
	pics := mediaPic(4, "video", "rId2", "rId3", "rId4", `<p14:trim st="500" end="9000"/>`) + mediaPic(5, "audio", "rId5", "rId6", "rId4", "")
	p.replace(t, "ppt/slides/slide1.xml", "</p:spTree>", pics+"</p:spTree>")
	tm := timingWith(callGroup(3, 5, "afterEffect", true)+callGroup(7, 4, "clickEffect", false),
		mediaNodeXML(20, "video", 4, ` vol="80000"`, true)+mediaNodeXML(21, "audio", 5, ` vol="30000" mute="1"`, false))
	p.replace(t, "ppt/slides/slide1.xml", "</p:sld>", tm+"</p:sld>")
	return p
}

func TestReadMediaShapes(t *testing.T) {
	doc := mustOpen(t, mediaFiles(t).zip(t))
	s := doc.Deck().Slides[0]
	v := findShape(t, s, 4)
	if v.Kind != KindMedia || v.Media == nil {
		t.Fatalf("video read as %q", v.Kind)
	}
	m := v.Media
	if m.Kind != MediaVideo || m.RID != "rId2" || m.EmbedRID != "rId3" || m.PosterRID != "rId4" || m.ContentType != "video/mp4" || m.Name != "media1.mp4" || m.Size != int64(len(mp4Bytes)) {
		t.Fatalf("video: %+v", m)
	}
	if m.Trim == nil || m.Trim.StartMs != 500 || m.Trim.EndMs != 9000 || m.Alt != "A clip" {
		t.Fatalf("trim/alt: %+v", m)
	}
	if pb := m.Playback; pb.Start != StartClick || !pb.Loop || pb.Muted || pb.Volume == nil || *pb.Volume != 80000 {
		t.Fatalf("video playback: %+v", pb)
	}
	a := findShape(t, s, 5).Media
	if a == nil || a.Kind != MediaAudio || a.Playback.Start != StartAuto || !a.Playback.Muted || a.Playback.Loop || *a.Playback.Volume != 30000 {
		t.Fatalf("audio: %+v", a)
	}
	// the bytes of the media file, its embed relationship and the poster
	for rid, want := range map[string]string{"rId2": "video/mp4", "rId3": "video/mp4", "rId4": "image/png"} {
		b, ct, err := doc.ReadMedia(s.ID, rid)
		if err != nil || ct != want || len(b) == 0 {
			t.Fatalf("ReadMedia %s: %v %q %d", rid, err, ct, len(b))
		}
	}
	if b, ct, err := doc.ReadMedia(s.ID, "rId5"); err != nil || ct != "audio/wav" || string(b[:4]) != "RIFF" {
		t.Fatalf("ReadMedia audio: %v %q", err, ct)
	}
	if _, _, err := doc.ReadMedia(s.ID, "rId1"); err == nil {
		t.Fatal("a layout relationship is not media")
	}
}

func TestMediaStaysOpaqueWhenNotReadable(t *testing.T) {
	cases := map[string]func(p *pkgFiles, t testing.TB){
		"external link": func(p *pkgFiles, t testing.TB) {
			p.replace(t, "ppt/slides/_rels/slide1.xml.rels", `Target="../media/media1.mp4"/>`, `Target="https://example.com/v.mp4" TargetMode="External"/>`)
		},
		"missing relationship": func(p *pkgFiles, t testing.TB) {
			p.replace(t, "ppt/slides/slide1.xml", `r:link="rId2"`, `r:link="rId99"`)
		},
		"embed of another file": func(p *pkgFiles, t testing.TB) {
			p.replace(t, "ppt/slides/slide1.xml", `r:embed="rId3"`, `r:embed="rId6"`)
		},
		"no poster": func(p *pkgFiles, t testing.TB) {
			p.replace(t, "ppt/slides/slide1.xml", `<a:blip r:embed="rId4"/><a:stretch>`, `<a:blip/><a:stretch>`)
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			p := mediaFiles(t)
			mutate(p, t)
			doc := mustOpen(t, p.zip(t))
			sh := findShape(t, doc.Deck().Slides[0], 4)
			if sh.Kind != KindOpaque || sh.Opaque == nil || sh.Opaque.Label != "media" {
				t.Fatalf("%s: kind %q", name, sh.Kind)
			}
			out, _, err := doc.Save(doc.Deck())
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(unzip(t, out).str("ppt/slides/slide1.xml"), "videoFile") {
				t.Fatal("the opaque media was lost")
			}
		})
	}
}

func TestMediaRoundTripUntouched(t *testing.T) {
	src := mediaFiles(t).zip(t)
	doc := mustOpen(t, src)
	out, _, err := doc.Save(doc.Deck())
	if err != nil {
		t.Fatal(err)
	}
	a, b := unzip(t, src), unzip(t, out)
	for _, n := range []string{"ppt/slides/slide1.xml", "ppt/media/media1.mp4", "ppt/media/media2.wav"} {
		if a.str(n) != b.str(n) {
			t.Fatalf("%s changed by a save without edits", n)
		}
	}
}

func saveEdited(t *testing.T, doc *Doc, edit func(d *Deck)) (*pkgFiles, Deck) {
	t.Helper()
	dk := cloneDeck(t, doc.Deck())
	edit(&dk)
	out, saved, err := doc.SaveDeck(dk)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	return unzip(t, out), saved
}

func TestSetMediaPlaybackKeepsEverythingElse(t *testing.T) {
	doc := mustOpen(t, mediaFiles(t).zip(t))
	files, saved := saveEdited(t, doc, func(d *Deck) {
		m := findShape(t, d.Slides[0], 4).Media
		m.Playback = MediaPlayback{Start: StartAuto, Loop: false, Volume: intPtr(10000), Muted: true}
		m.Alt = "New alt"
		// the read-only parts are ignored
		m.Trim = &MediaTrim{StartMs: 1, EndMs: 2}
		m.Name = "other.mp4"
	})
	m := findShape(t, saved.Slides[0], 4).Media
	if m.Playback.Start != StartAuto || m.Playback.Loop || !m.Playback.Muted || *m.Playback.Volume != 10000 || m.Alt != "New alt" {
		t.Fatalf("playback: %+v", m)
	}
	if m.Trim == nil || m.Trim.StartMs != 500 || m.Trim.EndMs != 9000 {
		t.Fatalf("the trim must stay as the file has it: %+v", m.Trim)
	}
	au := findShape(t, saved.Slides[0], 5).Media
	if au.Playback.Start != StartAuto || !au.Playback.Muted || *au.Playback.Volume != 30000 {
		t.Fatalf("audio changed: %+v", au.Playback)
	}
	x := files.str("ppt/slides/slide1.xml")
	if strings.Count(x, "mediacall") != 2 || strings.Count(x, "<p:cMediaNode") != 2 {
		t.Fatalf("expected two calls and two media nodes:\n%s", x)
	}
	if err := checkCTnIDs(x); err != nil {
		t.Fatal(err)
	}
	_, saved = saveEdited(t, doc, func(d *Deck) { findShape(t, d.Slides[0], 5).Media.Playback.Start = StartClick })
	if got := findShape(t, saved.Slides[0], 5).Media.Playback.Start; got != StartClick {
		t.Fatalf("start %q", got)
	}
}

func checkCTnIDs(x string) error {
	root, err := parseXML([]byte(x))
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	var walk func(n *node) error
	walk = func(n *node) error {
		if n.is(nsP, "cTn") {
			id := n.attrOr("id", "")
			if id == "" || seen[id] {
				return invalidf("cTn id %q is empty or repeated", id)
			}
			seen[id] = true
		}
		for _, k := range n.kids {
			if k.kind == kElem {
				if err := walk(k); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(root)
}

func TestAddMediaWritesPartsAndReopens(t *testing.T) {
	doc := mustOpen(t, blankFiles(t).zip(t))
	files, saved := saveEdited(t, doc, func(d *Deck) {
		d.Slides[0].Shapes = append(d.Slides[0].Shapes,
			Shape{ID: 10, Kind: KindMedia, Xfrm: &Transform{X: 100, Y: 200, Cx: 3000, Cy: 1500}, Media: &Media{
				Kind: MediaVideo, Alt: "Intro", Playback: MediaPlayback{Start: StartAuto, Loop: true, Volume: intPtr(60000)},
				New: &NewMediaFile{Name: "intro.mp4", Data: b64(mp4Bytes), Poster: &NewMedia{ContentType: "image/png", Data: b64(tinyPNG())}}}},
			Shape{ID: 11, Kind: KindMedia, Media: &Media{Kind: MediaAudio, New: &NewMediaFile{Name: "voice.wav", Data: b64(wavBytes)}}})
	})
	if files.parts["ppt/media/media1.mp4"] == nil || files.parts["ppt/media/media1.wav"] == nil {
		t.Fatalf("media parts: %v", files.names)
	}
	ct := files.str("[Content_Types].xml")
	for _, want := range []string{"video/mp4", "audio/wav", "image/png"} {
		if !strings.Contains(ct, want) {
			t.Fatalf("content type %s missing:\n%s", want, ct)
		}
	}
	rels := files.str("ppt/slides/_rels/slide1.xml.rels")
	for _, want := range []string{"/relationships/video", "/relationships/audio", "2007/relationships/media", "/relationships/image"} {
		if !strings.Contains(rels, want) {
			t.Fatalf("relationship %s missing:\n%s", want, rels)
		}
	}
	x := files.str("ppt/slides/slide1.xml")
	for _, want := range []string{"a:videoFile", "a:audioFile", "p14:media", "ppaction://media", "<p:video>", "<p:audio>", `nodeType="afterEffect"`, `nodeType="clickEffect"`, `repeatCount="indefinite"`, `vol="60000"`} {
		if !strings.Contains(x, want) {
			t.Fatalf("%s missing:\n%s", want, x)
		}
	}
	if err := checkCTnIDs(x); err != nil {
		t.Fatal(err)
	}
	v := findShape(t, saved.Slides[0], 10).Media
	if v == nil || v.Kind != MediaVideo || v.Playback.Start != StartAuto || !v.Playback.Loop || *v.Playback.Volume != 60000 || v.Alt != "Intro" || v.Name != "media1.mp4" {
		t.Fatalf("reopened video: %+v", v)
	}
	a := findShape(t, saved.Slides[0], 11).Media
	if a == nil || a.Kind != MediaAudio || a.Playback.Start != StartClick || *a.Playback.Volume != DefaultVolume {
		t.Fatalf("reopened audio: %+v", a)
	}
	if b, c, err := doc.ReadMedia(saved.Slides[0].ID, v.RID); err != nil || c != "video/mp4" || string(b) != string(mp4Bytes) {
		t.Fatalf("ReadMedia of the new video: %v %q", err, c)
	}
	if _, err := Open(files.zip(t)); err != nil {
		t.Fatal(err)
	}
}

func TestAddMediaIsRefusedWhenNotSafe(t *testing.T) {
	cases := map[string]Shape{
		"webm":          {ID: 10, Kind: KindMedia, Media: &Media{Kind: MediaVideo, New: &NewMediaFile{Name: "a.webm", Data: b64(mp4Bytes)}}},
		"ogg":           {ID: 10, Kind: KindMedia, Media: &Media{Kind: MediaAudio, New: &NewMediaFile{Name: "a.ogg", Data: b64(wavBytes)}}},
		"wrong bytes":   {ID: 10, Kind: KindMedia, Media: &Media{Kind: MediaVideo, New: &NewMediaFile{Name: "a.mp4", Data: b64([]byte("not a movie at all"))}}},
		"kind mismatch": {ID: 10, Kind: KindMedia, Media: &Media{Kind: MediaVideo, New: &NewMediaFile{Name: "a.wav", Data: b64(wavBytes)}}},
		"empty":         {ID: 10, Kind: KindMedia, Media: &Media{Kind: MediaAudio, New: &NewMediaFile{Name: "a.wav", Data: ""}}},
		"bad base64":    {ID: 10, Kind: KindMedia, Media: &Media{Kind: MediaAudio, New: &NewMediaFile{Name: "a.wav", Data: "!!!"}}},
		"bad kind":      {ID: 10, Kind: KindMedia, Media: &Media{Kind: "film", New: &NewMediaFile{Name: "a.mp4", Data: b64(mp4Bytes)}}},
		"bad start":     {ID: 10, Kind: KindMedia, Media: &Media{Kind: MediaAudio, Playback: MediaPlayback{Start: "soon"}, New: &NewMediaFile{Name: "a.wav", Data: b64(wavBytes)}}},
		"bad volume":    {ID: 10, Kind: KindMedia, Media: &Media{Kind: MediaAudio, Playback: MediaPlayback{Volume: intPtr(100001)}, New: &NewMediaFile{Name: "a.wav", Data: b64(wavBytes)}}},
		"bad poster":    {ID: 10, Kind: KindMedia, Media: &Media{Kind: MediaAudio, New: &NewMediaFile{Name: "a.wav", Data: b64(wavBytes), Poster: &NewMedia{ContentType: "image/png", Data: b64([]byte("x"))}}}},
		"no data":       {ID: 10, Kind: KindMedia},
		"foreign rels":  {ID: 10, Kind: KindMedia, Media: &Media{Kind: MediaVideo, RID: "rId9", PosterRID: "rId8"}},
	}
	for name, sh := range cases {
		t.Run(name, func(t *testing.T) {
			doc := mustOpen(t, blankFiles(t).zip(t))
			dk := cloneDeck(t, doc.Deck())
			dk.Slides[0].Shapes = append(dk.Slides[0].Shapes, sh)
			if _, _, err := doc.SaveDeck(dk); err == nil {
				t.Fatal("expected an error")
			}
			if _, _, err := doc.SaveDeck(doc.Deck()); err != nil {
				t.Fatal(err)
			}
		})
	}
	t.Run("size", func(t *testing.T) {
		doc := mustOpen(t, blankFiles(t).zip(t))
		dk := cloneDeck(t, doc.Deck())
		huge := base64.StdEncoding.EncodeToString(append(append([]byte{}, mp4Bytes...), make([]byte, maxDeckBytes)...))
		dk.Slides[0].Shapes = append(dk.Slides[0].Shapes, Shape{ID: 10, Kind: KindMedia, Media: &Media{Kind: MediaVideo, New: &NewMediaFile{Name: "a.mp4", Data: huge}}})
		if _, _, err := doc.SaveDeck(dk); err == nil || !strings.Contains(err.Error(), "too-large") {
			t.Fatalf("a presentation beyond the limit: %v", err)
		}
	})
	t.Run("per slide", func(t *testing.T) {
		doc := mustOpen(t, blankFiles(t).zip(t))
		dk := cloneDeck(t, doc.Deck())
		for i := 0; i < maxMediaPerSlide+1; i++ {
			dk.Slides[0].Shapes = append(dk.Slides[0].Shapes, Shape{ID: 10 + i, Kind: KindMedia, Media: &Media{Kind: MediaAudio, New: &NewMediaFile{Name: "a.wav", Data: b64(wavBytes)}}})
		}
		if _, _, err := doc.SaveDeck(dk); err == nil || !strings.Contains(err.Error(), "too-large") {
			t.Fatalf("too many media in a slide: %v", err)
		}
	})
}

func cloneShapes(t testing.TB, in []Shape) []Shape {
	var out []Shape
	if err := jsonRoundTrip(in, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestDeleteMediaDropsItsTimingAndUndoRestoresIt(t *testing.T) {
	doc := mustOpen(t, mediaFiles(t).zip(t))
	orig := cloneDeck(t, doc.Deck())
	files, saved := saveEdited(t, doc, func(d *Deck) {
		sh := d.Slides[0].Shapes
		d.Slides[0].Shapes = dropAt(sh, 2) // the video (id 4) goes
	})
	x := files.str("ppt/slides/slide1.xml")
	if strings.Contains(x, "spid=\"4\"") || strings.Contains(x, "<p:video>") {
		t.Fatalf("the timing of the deleted video stays:\n%s", x)
	}
	if !strings.Contains(x, "<p:audio>") || strings.Count(x, "mediacall") != 1 {
		t.Fatalf("the audio's timing must stay:\n%s", x)
	}
	if err := checkCTnIDs(x); err != nil {
		t.Fatal(err)
	}
	// undo: the frontend sends the shape it had (no New): the relationships are taken over again
	back := cloneDeck(t, saved)
	back.Slides[0].Shapes = append(back.Slides[0].Shapes, cloneShapes(t, []Shape{*findShape(t, orig.Slides[0], 4)})[0])
	files, saved = saveEdited(t, doc, func(d *Deck) { *d = back })
	m := findShape(t, saved.Slides[0], 4).Media
	if m == nil || m.Kind != MediaVideo || !m.Playback.Loop || *m.Playback.Volume != 80000 || m.Trim == nil || m.Trim.EndMs != 9000 {
		t.Fatalf("the video after undo: %+v", m)
	}
	if err := checkCTnIDs(files.str("ppt/slides/slide1.xml")); err != nil {
		t.Fatal(err)
	}
}

func TestMediaTimingCreatedOnASlideWithoutOne(t *testing.T) {
	p := mediaFiles(t)
	s := p.str("ppt/slides/slide1.xml")
	i := strings.Index(s, "<p:timing>")
	p.parts["ppt/slides/slide1.xml"] = []byte(s[:i] + "</p:sld>")
	doc := mustOpen(t, p.zip(t))
	sh := findShape(t, doc.Deck().Slides[0], 4).Media.Playback
	if sh.Start != StartClick || *sh.Volume != DefaultVolume {
		t.Fatalf("defaults: %+v", sh)
	}
	files, saved := saveEdited(t, doc, func(d *Deck) {
		findShape(t, d.Slides[0], 4).Media.Playback = MediaPlayback{Start: StartAuto, Loop: true, Volume: intPtr(70000)}
	})
	pb := findShape(t, saved.Slides[0], 4).Media.Playback
	if pb.Start != StartAuto || !pb.Loop || *pb.Volume != 70000 {
		t.Fatalf("playback: %+v", pb)
	}
	x := files.str("ppt/slides/slide1.xml")
	if strings.Index(x, "<p:timing>") < strings.Index(x, "</p:clrMapOvr>") {
		t.Fatalf("p:timing must follow clrMapOvr:\n%s", x)
	}
}

func TestMediaStartKeepsOtherAnimations(t *testing.T) {
	p := mediaFiles(t)
	fade := `<p:par><p:cTn id="30" fill="hold"><p:stCondLst><p:cond delay="indefinite"/></p:stCondLst><p:childTnLst><p:par><p:cTn id="31" fill="hold"><p:stCondLst><p:cond delay="0"/></p:stCondLst><p:childTnLst><p:par><p:cTn id="32" presetID="10" presetClass="entr" presetSubtype="0" fill="hold" nodeType="clickEffect"><p:stCondLst><p:cond delay="0"/></p:stCondLst><p:childTnLst><p:animEffect transition="in" filter="fade"><p:cBhvr><p:cTn id="33" dur="500"/><p:tgtEl><p:spTgt spid="2"/></p:tgtEl></p:cBhvr></p:animEffect></p:childTnLst></p:cTn></p:par></p:childTnLst></p:cTn></p:par></p:childTnLst></p:cTn></p:par>`
	p.replace(t, "ppt/slides/slide1.xml", `<p:childTnLst><p:par><p:cTn id="3"`, `<p:childTnLst>`+fade+`<p:par><p:cTn id="3"`)
	doc := mustOpen(t, p.zip(t))
	if n := len(doc.Deck().Slides[0].Info.Builds); n != 1 {
		t.Fatalf("builds: %d", n)
	}
	files, saved := saveEdited(t, doc, func(d *Deck) { findShape(t, d.Slides[0], 4).Media.Playback.Start = StartAuto })
	if b := saved.Slides[0].Info.Builds; len(b) != 1 || b[0].ShapeID != 2 {
		t.Fatalf("the fade of the title must stay: %+v", b)
	}
	if err := checkCTnIDs(files.str("ppt/slides/slide1.xml")); err != nil {
		t.Fatal(err)
	}
	_, saved = saveEdited(t, doc, func(d *Deck) { d.Slides[0].Shapes = d.Slides[0].Shapes[1:] })
	if findShape(t, saved.Slides[0], 4).Media.Playback.Start != StartAuto {
		t.Fatal("media timing damaged by deleting another shape")
	}
}

func TestInteractiveMediaStartIsNotEditable(t *testing.T) {
	p := mediaFiles(t)
	s := p.str("ppt/slides/slide1.xml")
	grp := callGroup(7, 4, "clickEffect", false)
	s = strings.Replace(s, grp, "", 1)
	inter := `<p:seq concurrent="1" nextAc="seek"><p:cTn id="40" restart="whenNotActive" fill="hold" evtFilter="cancelBubble" nodeType="interactiveSeq"><p:stCondLst><p:cond evt="onClick" delay="0"><p:tgtEl><p:spTgt spid="4"/></p:tgtEl></p:cond></p:stCondLst><p:endSync evt="end" delay="0"><p:rtn val="all"/></p:endSync><p:childTnLst>` + grp + `</p:childTnLst></p:cTn><p:nextCondLst><p:cond evt="onClick" delay="0"><p:tgtEl><p:spTgt spid="4"/></p:tgtEl></p:cond></p:nextCondLst></p:seq>`
	s = strings.Replace(s, "</p:childTnLst></p:cTn></p:par></p:tnLst>", inter+"</p:childTnLst></p:cTn></p:par></p:tnLst>", 1)
	p.parts["ppt/slides/slide1.xml"] = []byte(s)
	doc := mustOpen(t, p.zip(t))
	if got := findShape(t, doc.Deck().Slides[0], 4).Media.Playback.Start; got != StartClick {
		t.Fatalf("start %q", got)
	}
	dk := cloneDeck(t, doc.Deck())
	findShape(t, dk.Slides[0], 4).Media.Playback.Start = StartAuto
	if _, _, err := doc.SaveDeck(dk); err == nil {
		t.Fatal("changing the start of an interactive media must be refused")
	}
	files, _ := saveEdited(t, doc, func(d *Deck) { findShape(t, d.Slides[0], 4).Media.Playback.Volume = intPtr(1000) })
	if !strings.Contains(files.str("ppt/slides/slide1.xml"), `vol="1000"`) {
		t.Fatal("volume not written")
	}
}

func TestDuplicateSlideKeepsMedia(t *testing.T) {
	doc := mustOpen(t, mediaFiles(t).zip(t))
	files, saved := saveEdited(t, doc, func(d *Deck) {
		d.Slides = append(d.Slides, Slide{DuplicateOf: d.Slides[0].ID, LayoutID: d.Slides[0].LayoutID, Shapes: cloneShapes(t, d.Slides[0].Shapes)})
	})
	if len(saved.Slides) != 2 {
		t.Fatal("no copy")
	}
	if findShape(t, saved.Slides[1], 4).Media == nil {
		t.Fatal("the copy lost the media")
	}
	n := 0
	for _, name := range files.names {
		if strings.HasPrefix(name, "ppt/media/media") {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("media parts must be shared by the copy, got %d: %v", n, files.names)
	}
}

func TestMediaPosterTooLargeAndMissingNodeAdded(t *testing.T) {
	doc := mustOpen(t, blankFiles(t).zip(t))
	dk := cloneDeck(t, doc.Deck())
	big := base64.StdEncoding.EncodeToString(append([]byte{0x89, 'P', 'N', 'G'}, make([]byte, maxPosterBytes+10)...))
	dk.Slides[0].Shapes = append(dk.Slides[0].Shapes, Shape{ID: 10, Kind: KindMedia, Media: &Media{Kind: MediaAudio, New: &NewMediaFile{Name: "a.wav", Data: b64(wavBytes), Poster: &NewMedia{ContentType: "image/png", Data: big}}}})
	if _, _, err := doc.SaveDeck(dk); err == nil || !strings.Contains(err.Error(), "too-large") {
		t.Fatalf("a huge poster: %v", err)
	}
	// a call without its p:video node: a change of the volume adds the node and leaves the call
	p := mediaFiles(t)
	s := p.str("ppt/slides/slide1.xml")
	node := mediaNodeXML(20, "video", 4, ` vol="80000"`, true)
	if !strings.Contains(s, node) {
		t.Fatal("fixture")
	}
	p.parts["ppt/slides/slide1.xml"] = []byte(strings.Replace(s, node, "", 1))
	doc = mustOpen(t, p.zip(t))
	files, saved := saveEdited(t, doc, func(d *Deck) { findShape(t, d.Slides[0], 4).Media.Playback.Volume = intPtr(25000) })
	if got := findShape(t, saved.Slides[0], 4).Media.Playback; *got.Volume != 25000 || got.Start != StartClick {
		t.Fatalf("playback: %+v", got)
	}
	if strings.Count(files.str("ppt/slides/slide1.xml"), "mediacall") != 2 {
		t.Fatal("the calls must stay")
	}
	if err := checkCTnIDs(files.str("ppt/slides/slide1.xml")); err != nil {
		t.Fatal(err)
	}
}
