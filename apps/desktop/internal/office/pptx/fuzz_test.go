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

// FuzzSaveModel feeds arbitrary decks (as JSON) to Save on a real file: no panic, and a successful
// save must reopen.
func FuzzSaveModel(f *testing.F) {
	src := richFiles(f).zip(f)
	base := mustOpen(f, src).Deck()
	seed, _ := json.Marshal(base)
	f.Add(seed)
	f.Add([]byte(`{"slides":[{"layoutId":"ppt/slideLayouts/slideLayout2.xml"}]}`))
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
