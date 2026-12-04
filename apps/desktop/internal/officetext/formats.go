package officetext

func extractXLSX(p *pkg, b *builder) {
	p.scan("xl/workbook.xml", b, xmlOpts{sheetNames: true})
	p.scan("xl/sharedStrings.xml", b, xmlOpts{})
	for _, n := range p.match("xl/worksheets", "sheet") {
		p.scan(n, b, xmlOpts{cellValues: true, needsText: true})
	}
}

func extractDOCX(p *pkg, b *builder) {
	for _, n := range []string{"word/document.xml", "word/footnotes.xml", "word/endnotes.xml"} {
		p.scan(n, b, xmlOpts{})
	}
	for _, prefix := range []string{"header", "footer"} {
		for _, n := range p.match("word", prefix) {
			p.scan(n, b, xmlOpts{})
		}
	}
}

func extractPPTX(p *pkg, b *builder) {
	for _, n := range p.match("ppt/slides", "slide") {
		p.scan(n, b, xmlOpts{})
	}
	for _, n := range p.match("ppt/notesSlides", "notesSlide") {
		p.scan(n, b, xmlOpts{})
	}
}
