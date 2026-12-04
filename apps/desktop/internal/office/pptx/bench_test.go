package pptx

import (
	"encoding/json"
	"strconv"
	"testing"
)

// bigFiles is the rich deck with n-3 more copies of its third slide.
func bigFiles(t testing.TB, n int) *pkgFiles {
	p := richFiles(t)
	s3, r3 := p.str("ppt/slides/slide3.xml"), p.str("ppt/slides/_rels/slide3.xml.rels")
	var ids, rels, cts string
	for i := 4; i <= n; i++ {
		name := "ppt/slides/slide" + strconv.Itoa(i) + ".xml"
		p.set(name, s3)
		p.set("ppt/slides/_rels/slide"+strconv.Itoa(i)+".xml.rels", r3)
		rid := "rId" + strconv.Itoa(100+i)
		ids += `<p:sldId id="` + strconv.Itoa(255+i) + `" r:id="` + rid + `"/>`
		rels += `<Relationship Id="` + rid + `" Type="` + relBase + `slide" Target="slides/slide` + strconv.Itoa(i) + `.xml"/>`
		cts += `<Override PartName="/` + name + `" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slide+xml"/>`
	}
	p.replace(t, "ppt/presentation.xml", `<p:sldId id="258" r:id="rId8"/>`, `<p:sldId id="258" r:id="rId8"/>`+ids)
	p.replace(t, "ppt/_rels/presentation.xml.rels", "</Relationships>", rels+"</Relationships>")
	p.replace(t, "[Content_Types].xml", "</Types>", cts+"</Types>")
	return p
}

func TestBigDeck(t *testing.T) {
	doc := mustOpen(t, bigFiles(t, 120).zip(t))
	if len(doc.Deck().Slides) != 120 {
		t.Fatalf("slides %d", len(doc.Deck().Slides))
	}
	dk := cloneDeck(t, doc.Deck())
	dk.Slides[100].Shapes[0].Text.Paragraphs[0].Runs[0].Text = "changed"
	dk.Slides = append(dk.Slides[:50], dk.Slides[51:]...)
	if _, _, err := doc.Save(dk); err != nil {
		t.Fatal(err)
	}
}

func BenchmarkOpen100Slides(b *testing.B) {
	data := bigFiles(b, 100).zip(b)
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Open(data); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOpenRichSlide(b *testing.B) {
	data := richFiles(b).zip(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Open(data); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSaveNoEdit100Slides(b *testing.B) {
	data := bigFiles(b, 100).zip(b)
	doc := mustOpen(b, data)
	dk := cloneDeck(b, doc.Deck())
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := doc.Save(dk); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSaveOneEdit100Slides(b *testing.B) {
	data := bigFiles(b, 100).zip(b)
	doc := mustOpen(b, data)
	dk := cloneDeck(b, doc.Deck())
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dk.Slides[60].Shapes[0].Text.Paragraphs[0].Runs[0].Text = "x" + strconv.Itoa(i)
		if _, _, err := doc.Save(dk); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkModelJSON100Slides(b *testing.B) {
	doc := mustOpen(b, bigFiles(b, 100).zip(b))
	dk := doc.Deck()
	raw, _ := json.Marshal(dk)
	b.SetBytes(int64(len(raw)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = json.Marshal(dk)
	}
}
