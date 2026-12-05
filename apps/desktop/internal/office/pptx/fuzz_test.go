package pptx

import (
	"encoding/json"
	"testing"
)

func FuzzOpen(f *testing.F) {
	f.Add(richFiles(f).zip(f))
	f.Add(blankFiles(f).zip(f))
	f.Add([]byte("PK\x03\x04"))
	f.Fuzz(func(t *testing.T, data []byte) {
		doc, err := Open(data)
		if err != nil {
			return
		}
		_ = doc.Deck()
		for _, s := range doc.Deck().Slides {
			for _, sh := range s.Shapes {
				if sh.Picture != nil {
					_, _, _ = doc.ReadMedia(s.ID, sh.Picture.RID)
				}
				if sh.Media != nil {
					_, _, _ = doc.ReadMedia(s.ID, sh.Media.RID)
					_, _, _ = doc.ReadMedia(s.ID, sh.Media.EmbedRID)
					_, _, _ = doc.ReadMedia(s.ID, sh.Media.PosterRID)
				}
			}
		}
	})
}

func FuzzParseXML(f *testing.F) {
	f.Add([]byte(testdata(f, "slide_rich.xml")))
	f.Add([]byte(testdata(f, "layout_title_content.xml")))
	f.Add([]byte("<a:x xmlns:a='u'><!-- c --><?pi x?>t&amp;<b/></a:x>"))
	f.Fuzz(func(t *testing.T, data []byte) {
		n, err := parseXML(data)
		if err != nil {
			return
		}
		// what the parser accepts must serialise to something it accepts again
		if _, err := parseXML(n.bytes()); err != nil {
			t.Fatalf("reparse: %v", err)
		}
	})
}

// FuzzSlideInfo reads the transition, the builds, the fills and the lines of arbitrary XML: no panic,
// and what comes out is bounded.
func FuzzSlideInfo(f *testing.F) {
	f.Add([]byte(testdata(f, "slide_rich.xml")))
	f.Add([]byte(timingXMLSlide))
	f.Add([]byte(`<p:sld xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main">` + timingWith(callGroup(3, 1, "afterEffect", true), mediaNodeXML(9, "audio", 1, ` vol="x" mute="1"`, true)) + "</p:sld>"))
	f.Add([]byte(`<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:transition spd="med" advTm="-1"><p:push dir="x"/></p:transition><a:ln cap="x"><a:gradFill><a:gsLst><a:gs pos="x"/></a:gsLst></a:gradFill></a:ln></p:sld>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		root, err := parseXML(data)
		if err != nil {
			return
		}
		th := parseTheme(nil)
		_ = readTransition(root)
		for id := 0; id < 4; id++ {
			if pb := readPlayback(root, id); pb.Volume == nil || *pb.Volume < 0 || *pb.Volume > MaxVolume {
				t.Fatalf("playback volume out of range: %+v", pb)
			}
			_ = findCallEffect(root, id)
			_ = mediaCallInteractive(root, id)
		}
		if b := readBuilds(root); len(b) > maxBuilds {
			t.Fatalf("%d builds", len(b))
		}
		var walk func(n *node)
		walk = func(n *node) {
			if n.kind != kElem {
				return
			}
			_ = th.readFill(n)
			_ = th.readLine(n)
			_ = readAdj(n)
			_ = th.readCell(n)
			for _, k := range n.kids {
				walk(k)
			}
		}
		walk(root)
	})
}

const timingXMLSlide = `<p:sld xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main">` + timingXML + `</p:sld>`

// FuzzSaveModel feeds arbitrary decks (as JSON) to Save on a real file: no panic, and a successful
// save must reopen.
func FuzzSaveModel(f *testing.F) {
	src := richFiles(f).zip(f)
	base := mustOpen(f, src).Deck()
	seed, _ := json.Marshal(base)
	f.Add(seed)
	f.Add([]byte(`{"slides":[{"layoutId":"ppt/slideLayouts/slideLayout2.xml"}]}`))
	f.Add([]byte(`{"slides":[{"id":"ppt/slides/slide2.xml#257","layoutId":"ppt/slideLayouts/slideLayout1.xml","shapes":[{"id":40,"kind":"chart","chart":{"kind":"scatter","title":"t","legend":"b","table":{"series":[{"name":"a","x":[1,2],"values":[3,null]}]}}},{"id":41,"kind":"chart","chart":{"kind":"column","table":{"categories":["a"],"series":[{"name":"s","values":[1]}]}}}]}]}`))
	f.Add([]byte(`{"masters":[{"id":"ppt/slideMasters/slideMaster1.xml","layouts":[{"id":"ppt/slideLayouts/slideLayout1.xml","showMasterShapes":true},{"id":"n","duplicateOf":"ppt/slideLayouts/slideLayout1.xml","name":"x","showMasterShapes":true,"tree":[{"id":2,"kind":"placeholder","ph":{"type":"pic"}}]}],"textStyles":{"body":[{"size":1000,"align":"ctr"}]}}],"slides":[]}`))
	f.Add([]byte(`{"slides":[{"id":"ppt/slides/slide2.xml#257","layoutId":"ppt/slideLayouts/slideLayout1.xml","shapes":[{"id":40,"kind":"media","media":{"kind":"audio","playback":{"start":"auto","volume":5},"new":{"name":"a.wav","data":"UklGRiQAAABXQVZFZm10IAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}}}]}]}`))
	f.Add([]byte(`{"slides":[{"id":"ppt/slides/slide2.xml#257","layoutId":"ppt/slideLayouts/slideLayout1.xml","reset":true,"background":{"type":"gradient","gradient":{"kind":"radial","stops":[{"pos":0,"color":{"hex":"#000000"}},{"pos":100000,"color":{"hex":"#FFFFFF","alpha":5}}]}},"shapes":[{"id":5,"kind":"shape","geom":"star6","adj":[{"name":"adj","val":1}],"line":{"cap":"rnd","head":"oval","headW":"lg"}}]}]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		var dk Deck
		if json.Unmarshal(data, &dk) != nil {
			return
		}
		doc := mustOpen(t, src)
		out, _, err := doc.Save(dk)
		if err != nil {
			return
		}
		if _, err := Open(out); err != nil {
			t.Fatalf("the saved file does not reopen: %v", err)
		}
	})
}
