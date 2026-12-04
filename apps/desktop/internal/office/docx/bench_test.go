package docx

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"testing"
)

// bigDocx generates a document of about the given number of pages (45 lines of text per page, with
// headings, formatted runs, a list every ten paragraphs and a table every two pages).
func bigDocx(tb testing.TB, pages int) []byte {
	tb.Helper()
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document xmlns:w="` + nsW + `" xmlns:r="` + nsR + `" xmlns:w14="http://schemas.microsoft.com/office/word/2010/wordml" xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006" mc:Ignorable="w14"><w:body>`)
	for p := 0; p < pages; p++ {
		fmt.Fprintf(&b, `<w:p w14:paraId="%08X"><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:bookmarkStart w:id="%d" w:name="_Toc%d"/><w:r><w:t>Chapter %d</w:t></w:r><w:bookmarkEnd w:id="%d"/></w:p>`, p, p, p, p, p)
		for i := 0; i < 44; i++ {
			switch {
			case i%10 == 3:
				fmt.Fprintf(&b, `<w:p><w:pPr><w:pStyle w:val="ListParagraph"/><w:numPr><w:ilvl w:val="%d"/><w:numId w:val="1"/></w:numPr></w:pPr><w:r><w:t>List item %d.%d</w:t></w:r></w:p>`, i%2, p, i)
			case i == 20 && p%2 == 0:
				b.WriteString(`<w:tbl><w:tblPr><w:tblW w:w="0" w:type="auto"/></w:tblPr><w:tblGrid><w:gridCol w:w="4500"/><w:gridCol w:w="4500"/></w:tblGrid>`)
				for r := 0; r < 4; r++ {
					b.WriteString(`<w:tr><w:tc><w:tcPr><w:tcW w:w="4500" w:type="dxa"/></w:tcPr><w:p><w:r><w:t>cell a</w:t></w:r></w:p></w:tc><w:tc><w:tcPr><w:tcW w:w="4500" w:type="dxa"/></w:tcPr><w:p><w:r><w:t>cell b</w:t></w:r></w:p></w:tc></w:tr>`)
				}
				b.WriteString(`</w:tbl><w:p/>`)
			default:
				fmt.Fprintf(&b, `<w:p w14:paraId="%08X"><w:pPr><w:spacing w:after="120"/></w:pPr><w:r><w:t xml:space="preserve">Paragraph `+strconv.Itoa(p)+`.`+strconv.Itoa(i)+` with some </w:t></w:r><w:r><w:rPr><w:b/></w:rPr><w:t>bold</w:t></w:r><w:r><w:t xml:space="preserve"> and </w:t></w:r><w:r><w:rPr><w:i/><w:color w:val="1F4E79"/></w:rPr><w:t>colored italic</w:t></w:r><w:r><w:t xml:space="preserve"> words that fill a line of the page, repeated to look like prose.</w:t></w:r></w:p>`, p*100+i)
			}
		}
	}
	b.WriteString(`<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="708" w:footer="708" w:gutter="0"/></w:sectPr></w:body></w:document>`)
	return buildDocx(tb, pkgRels,
		tpart{name: "word/document.xml", data: b.Bytes(), ct: ctDoc},
		tpart{name: "word/_rels/document.xml.rels", data: []byte(relsHead + rel("rId1", "styles", "styles.xml", false) + rel("rId2", "numbering", "numbering.xml", false) + "</Relationships>")},
		tpart{name: "word/styles.xml", data: td(tb, "word_basic.styles.xml"), ct: ctStyles},
		tpart{name: "word/numbering.xml", data: td(tb, "word_basic.numbering.xml"), ct: ctNum},
	)
}

func jsonMarshal(v any) ([]byte, error) { return json.Marshal(v) }

func TestBigDocumentRoundTrip(t *testing.T) {
	data := bigDocx(t, 100)
	s, res := mustOpen(t, data)
	if len(res.Doc.Content) < 4000 {
		t.Fatalf("only %d blocks", len(res.Doc.Content))
	}
	forceRewrite(s)
	out := mustSave(t, s, res.Doc)
	_, res2 := mustOpen(t, out)
	if normalized(t, res.Doc) != normalized(t, res2.Doc) {
		t.Error("the model changed through a rewrite of the 100-page document")
	}
}

func BenchmarkOpen100Pages(b *testing.B) {
	data := bigDocx(b, 100)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, _, err := Open(data, DefaultLimits()); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSave100Pages(b *testing.B) {
	data := bigDocx(b, 100)
	s, res := mustOpen(b, data)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res.Doc.Content[1].Content = []*Node{{Type: NodeText, Text: "edit " + strconv.Itoa(i)}} // an edit: the writer runs
		j, _ := jsonMarshal(res.Doc)
		if _, err := s.Save(j); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOpenSave100Pages(b *testing.B) {
	data := bigDocx(b, 100)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s, res, err := Open(data, DefaultLimits())
		if err != nil {
			b.Fatal(err)
		}
		res.Doc.Content[1].Content = []*Node{{Type: NodeText, Text: "edit"}}
		j, _ := jsonMarshal(res.Doc)
		if _, err := s.Save(j); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOpenSave1000Pages(b *testing.B) {
	data := bigDocx(b, 1000)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s, res, err := Open(data, DefaultLimits())
		if err != nil {
			b.Fatal(err)
		}
		res.Doc.Content[1].Content = []*Node{{Type: NodeText, Text: "edit"}}
		j, _ := jsonMarshal(res.Doc)
		if _, err := s.Save(j); err != nil {
			b.Fatal(err)
		}
	}
}
