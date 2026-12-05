package pptx

import (
	"strings"
	"testing"
)

// The undo of a deletion after an autosave: the frontend sends the slide (or shape) it had, with the
// ids and relationships it had, and the file must get its images and charts back (D-04).

func graveSave(t *testing.T, d *Doc, dk Deck) ([]byte, Deck) {
	t.Helper()
	out, nd, err := d.SaveDeck(dk)
	if err != nil {
		t.Fatalf("SaveDeck: %v", err)
	}
	return out, nd
}

func TestUndoOfADeletedSlideWithAChart(t *testing.T) {
	d := mustOpen(t, richFiles(t).zip(t))
	orig := cloneDeck(t, d.Deck())
	del := cloneDeck(t, orig)
	del.Slides = append(del.Slides[:1], del.Slides[2:]...)
	out, after := graveSave(t, d, del)
	if _, ok := unzip(t, out).parts["ppt/charts/chart1.xml"]; ok {
		t.Fatal("the chart survived the deletion")
	}
	_ = after
	out, back := graveSave(t, d, orig) // undo
	f := unzip(t, out)
	for _, p := range []string{"ppt/slides/slide2.xml", "ppt/charts/chart1.xml", "ppt/embeddings/Microsoft_Excel_Sheet1.xlsx", "ppt/diagrams/data1.xml", "ppt/notesSlides/notesSlide1.xml"} {
		if _, ok := f.parts[p]; !ok {
			t.Errorf("%s was not restored", p)
		}
	}
	if len(back.Slides) != 3 || back.Slides[1].ID != orig.Slides[1].ID {
		t.Fatalf("slides after the undo: %v", back.Slides)
	}
	if !strings.Contains(f.str("ppt/slides/slide2.xml"), "c:chart") || !strings.Contains(f.str("ppt/slides/_rels/slide2.xml.rels"), "../charts/chart1.xml") {
		t.Error("the chart is not wired to the slide")
	}
	if back.Slides[1].Notes[0] != orig.Slides[1].Notes[0] || findShape(t, back.Slides[1], 9).Chart == nil {
		t.Error("the slide came back different")
	}
	// the restored file opens and saves again unchanged
	again, _ := graveSave(t, d, back)
	partsEqual(t, out, again)
}

func TestUndoOfADeletedSlideWithAnImage(t *testing.T) {
	d := mustOpen(t, richFiles(t).zip(t))
	orig := cloneDeck(t, d.Deck())
	del := cloneDeck(t, orig)
	del.Slides = del.Slides[:1] // both slides that use image1.png go
	out, _ := graveSave(t, d, del)
	if _, ok := unzip(t, out).parts["ppt/media/image1.png"]; ok {
		t.Fatal("the image survived")
	}
	back := cloneDeck(t, orig)
	back.Slides = []Slide{orig.Slides[0], orig.Slides[2]}
	out, nd := graveSave(t, d, back)
	f := unzip(t, out)
	if len(f.parts["ppt/media/image1.png"]) == 0 || !strings.Contains(f.str("ppt/slides/_rels/slide3.xml.rels"), "../media/image1.png") {
		t.Error("the image is not back")
	}
	pic := findShape(t, nd.Slides[1], 3).Picture
	if pic == nil || pic.RID != "rId2" {
		t.Errorf("picture: %+v", pic)
	}
	part, _, _ := strings.Cut(nd.Slides[1].ID, "#")
	data, ct, err := d.ReadMedia(part, "rId2")
	if err != nil || ct != "image/png" || len(data) == 0 {
		t.Errorf("ReadMedia: %v %q", err, ct)
	}
	// the other slide, with the chart, comes back in a later save
	out, _ = graveSave(t, d, orig)
	if _, ok := unzip(t, out).parts["ppt/charts/chart1.xml"]; !ok {
		t.Error("the chart is not back")
	}
}

func TestUndoOfADeletedChartShape(t *testing.T) {
	d := mustOpen(t, richFiles(t).zip(t))
	orig := cloneDeck(t, d.Deck())
	del := cloneDeck(t, orig)
	sl := &del.Slides[1]
	var kept []Shape
	for _, sh := range sl.Shapes {
		if sh.ID != 9 {
			kept = append(kept, sh)
		}
	}
	sl.Shapes = kept
	out, _ := graveSave(t, d, del)
	if strings.Contains(unzip(t, out).str("ppt/slides/slide2.xml"), "c:chart") {
		t.Fatal("the chart shape is still there")
	}
	out, _ = graveSave(t, d, orig)
	f := unzip(t, out)
	if !strings.Contains(f.str("ppt/slides/slide2.xml"), "c:chart") {
		t.Error("the chart shape did not come back")
	}
	if _, ok := f.parts["ppt/charts/chart1.xml"]; !ok {
		t.Error("the chart part is gone")
	}
}

func TestChartCannotBePastedOnAnotherSlide(t *testing.T) {
	d := mustOpen(t, richFiles(t).zip(t))
	dk := cloneDeck(t, d.Deck())
	chart := *findShape(t, dk.Slides[1], 9)
	chart.ID = 40
	chart.Chart.Table = nil // no table to build a new chart from
	dk.Slides[2].Shapes = append(dk.Slides[2].Shapes, chart)
	if _, _, err := d.SaveDeck(dk); err == nil {
		t.Fatal("a chart with relationships was copied to another slide")
	}
}
