//go:build ignore

package main

import "strings"

const wns = "xmlns:w=\"" + nsW + "\" xmlns:r=\"" + nsR + "\" xmlns:wp=\"http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing\" xmlns:a=\"" + nsA + "\" xmlns:pic=\"http://schemas.openxmlformats.org/drawingml/2006/picture\""

func run(text string, props string) string {
	if props != "" {
		props = "<w:rPr>" + props + "</w:rPr>"
	}
	return "<w:r>" + props + "<w:t xml:space=\"preserve\">" + text + "</w:t></w:r>"
}

func para(style string, ppr string, content string) string {
	pp := ""
	if style != "" {
		pp = "<w:pStyle w:val=\"" + style + "\"/>"
	}
	pp += ppr
	if pp != "" {
		pp = "<w:pPr>" + pp + "</w:pPr>"
	}
	return "<w:p>" + pp + content + "</w:p>"
}

func li(numID, lvl, text string) string {
	return para("ListParagraph", "<w:numPr><w:ilvl w:val=\""+lvl+"\"/><w:numId w:val=\""+numID+"\"/></w:numPr>", run(text, ""))
}

func cell(w int, shade string, span int, content string) string {
	pr := "<w:tcW w:w=\"" + itoa(w) + "\" w:type=\"dxa\"/>"
	if span > 1 {
		pr += "<w:gridSpan w:val=\"" + itoa(span) + "\"/>"
	}
	if shade != "" {
		pr += "<w:shd w:val=\"clear\" w:color=\"auto\" w:fill=\"" + shade + "\"/>"
	}
	return "<w:tc><w:tcPr>" + pr + "</w:tcPr>" + content + "</w:tc>"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func genDOCX(out string) {
	p := &pkg{}
	const wml = ctPrefix + "wordprocessingml."
	p.add("[Content_Types].xml", contentTypes(
		[][2]string{{"rels", "application/vnd.openxmlformats-package.relationships+xml"}, {"xml", "application/xml"}, {"png", "image/png"}},
		[][2]string{
			{"/word/document.xml", wml + "document.main+xml"},
			{"/word/styles.xml", wml + "styles+xml"},
			{"/word/numbering.xml", wml + "numbering+xml"},
			{"/word/settings.xml", wml + "settings+xml"},
			{"/word/fontTable.xml", wml + "fontTable+xml"},
			{"/word/footnotes.xml", wml + "footnotes+xml"},
			{"/word/header1.xml", wml + "header+xml"},
			{"/word/footer1.xml", wml + "footer+xml"},
			{"/word/theme/theme1.xml", ctPrefix + "theme+xml"},
			{"/docProps/core.xml", "application/vnd.openxmlformats-package.core-properties+xml"},
			{"/docProps/app.xml", ctPrefix + "extended-properties+xml"},
		}))
	p.add("_rels/.rels", rels(
		[3]string{"rId3", rel + "extended-properties", "docProps/app.xml"},
		[3]string{"rId2", "http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties", "docProps/core.xml"},
		[3]string{"rId1", rel + "officeDocument", "word/document.xml"}))
	core, app := docProps("docx", "Microsoft Office Word", "<Pages>1</Pages><Words>150</Words>")
	p.add("docProps/app.xml", app)
	p.add("docProps/core.xml", core)
	p.add("word/_rels/document.xml.rels", rels(
		[3]string{"rId1", rel + "numbering", "numbering.xml"},
		[3]string{"rId2", rel + "styles", "styles.xml"},
		[3]string{"rId3", rel + "settings", "settings.xml"},
		[3]string{"rId4", rel + "footnotes", "footnotes.xml"},
		[3]string{"rId5", rel + "header", "header1.xml"},
		[3]string{"rId6", rel + "footer", "footer1.xml"},
		[3]string{"rId7", rel + "fontTable", "fontTable.xml"},
		[3]string{"rId8", rel + "theme", "theme/theme1.xml"},
		[3]string{"rId9", rel + "image", "media/image1.png"},
		[3]string{"rId10", rel + "hyperlink", "https://example.com/clarae"}))
	p.addB("word/media/image1.png", gradientPNG(96, 64))

	var d strings.Builder
	d.WriteString(xmlDecl + "<w:document " + wns + "><w:body>")
	d.WriteString(para("Title", "", run("Relazione trimestrale", "")))
	d.WriteString(para("Heading1", "", "<w:bookmarkStart w:id=\"0\" w:name=\"_Intro\"/>"+run("Introduzione", "")+"<w:bookmarkEnd w:id=\"0\"/>"))
	d.WriteString(para("", "<w:jc w:val=\"both\"/>",
		run("Questo documento contiene testo ", "")+run("grassetto", "<w:b/>")+run(", ", "")+run("corsivo", "<w:i/>")+run(", ", "")+run("sottolineato", "<w:u w:val=\"single\"/>")+
			run(", ", "")+run("colorato", "<w:color w:val=\"C00000\"/>")+run(", ", "")+run("barrato", "<w:strike/>")+run(" e x", "")+run("2", "<w:vertAlign w:val=\"superscript\"/>")+
			run(" con caratteri accentati (è, ò, à), simboli (€, ©) e ideogrammi (日本語). Vedi ", "")+
			"<w:hyperlink r:id=\"rId10\" w:history=\"1\"><w:r><w:rPr><w:rStyle w:val=\"Hyperlink\"/></w:rPr><w:t>il sito del progetto</w:t></w:r></w:hyperlink>"+run(".", "")))
	d.WriteString(para("Heading2", "", run("Elenchi", "")))
	d.WriteString(li("1", "0", "Primo punto") + li("1", "1", "Sotto-punto annidato") + li("1", "0", "Secondo punto"))
	d.WriteString(li("2", "0", "Passo uno") + li("2", "0", "Passo due") + li("2", "0", "Passo tre"))
	d.WriteString(para("Heading2", "", run("Tabella", "")))
	d.WriteString("<w:tbl><w:tblPr><w:tblStyle w:val=\"TableGrid\"/><w:tblW w:w=\"0\" w:type=\"auto\"/><w:tblLook w:val=\"04A0\" w:firstRow=\"1\" w:lastRow=\"0\" w:firstColumn=\"1\" w:lastColumn=\"0\" w:noHBand=\"0\" w:noVBand=\"1\"/></w:tblPr>" +
		"<w:tblGrid><w:gridCol w:w=\"3000\"/><w:gridCol w:w=\"3000\"/><w:gridCol w:w=\"3000\"/></w:tblGrid>")
	d.WriteString("<w:tr><w:trPr><w:tblHeader/></w:trPr>" + cell(3000, "C8DCFF", 1, para("", "", run("Voce", "<w:b/>"))) + cell(3000, "C8DCFF", 1, para("", "", run("Quantità", "<w:b/>"))) + cell(3000, "C8DCFF", 1, para("", "", run("Importo", "<w:b/>"))) + "</w:tr>")
	d.WriteString("<w:tr>" + cell(3000, "", 1, para("", "", run("Licenze", ""))) + cell(3000, "", 1, para("", "", run("12", ""))) + cell(3000, "", 1, para("", "<w:jc w:val=\"right\"/>", run("1.200,00 €", ""))) + "</w:tr>")
	d.WriteString("<w:tr>" + cell(3000, "", 1, para("", "", run("Supporto", ""))) + cell(6000, "", 2, para("", "", run("Cella unita su due colonne", "<w:i/>"))) + "</w:tr>")
	d.WriteString("<w:tr>" + cell(3000, "", 1, para("", "", run("Totale", "<w:b/>"))) + cell(3000, "", 1, para("", "", run("12", ""))) + cell(3000, "", 1, para("", "<w:jc w:val=\"right\"/>", run("1.200,00 €", "<w:b/>"))) + "</w:tr></w:tbl>")
	d.WriteString(para("", "", ""))
	d.WriteString(para("Heading2", "", run("Immagine e note", "")))
	d.WriteString(para("", "<w:jc w:val=\"center\"/>", "<w:r><w:drawing><wp:inline distT=\"0\" distB=\"0\" distL=\"0\" distR=\"0\"><wp:extent cx=\"1905000\" cy=\"1270000\"/><wp:effectExtent l=\"0\" t=\"0\" r=\"0\" b=\"0\"/><wp:docPr id=\"1\" name=\"Immagine 1\" descr=\"Gradiente di prova\"/><wp:cNvGraphicFramePr><a:graphicFrameLocks noChangeAspect=\"1\"/></wp:cNvGraphicFramePr>"+
		"<a:graphic><a:graphicData uri=\"http://schemas.openxmlformats.org/drawingml/2006/picture\"><pic:pic><pic:nvPicPr><pic:cNvPr id=\"0\" name=\"image1.png\" descr=\"Gradiente di prova\"/><pic:cNvPicPr/></pic:nvPicPr><pic:blipFill><a:blip r:embed=\"rId9\"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill><pic:spPr><a:xfrm><a:off x=\"0\" y=\"0\"/><a:ext cx=\"1905000\" cy=\"1270000\"/></a:xfrm><a:prstGeom prst=\"rect\"><a:avLst/></a:prstGeom></pic:spPr></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r>"))
	d.WriteString(para("", "", run("Una riga con nota a piè di pagina", "")+"<w:r><w:rPr><w:rStyle w:val=\"FootnoteReference\"/></w:rPr><w:footnoteReference w:id=\"2\"/></w:r>"+run(" e una tabulazione", "")+"<w:r><w:tab/></w:r>"+run("dopo", "")+"<w:r><w:br/></w:r>"+run("a capo forzato.", "")))
	d.WriteString("<w:sectPr><w:headerReference w:type=\"default\" r:id=\"rId5\"/><w:footerReference w:type=\"default\" r:id=\"rId6\"/><w:pgSz w:w=\"11906\" w:h=\"16838\"/><w:pgMar w:top=\"1440\" w:right=\"1440\" w:bottom=\"1440\" w:left=\"1440\" w:header=\"708\" w:footer=\"708\" w:gutter=\"0\"/><w:cols w:space=\"708\"/><w:docGrid w:linePitch=\"360\"/></w:sectPr></w:body></w:document>")
	p.add("word/document.xml", d.String())

	st := func(id, name, typ, based, next, ppr, rpr string, extra string) string {
		s := "<w:style w:type=\"" + typ + "\" w:styleId=\"" + id + "\"><w:name w:val=\"" + name + "\"/>"
		if based != "" {
			s += "<w:basedOn w:val=\"" + based + "\"/>"
		}
		if next != "" {
			s += "<w:next w:val=\"" + next + "\"/>"
		}
		s += extra
		if ppr != "" {
			s += "<w:pPr>" + ppr + "</w:pPr>"
		}
		if rpr != "" {
			s += "<w:rPr>" + rpr + "</w:rPr>"
		}
		return s + "</w:style>"
	}
	p.add("word/styles.xml", xmlDecl+"<w:styles xmlns:w=\""+nsW+"\"><w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:asciiTheme=\"minorHAnsi\" w:eastAsiaTheme=\"minorEastAsia\" w:hAnsiTheme=\"minorHAnsi\" w:cstheme=\"minorBidi\"/><w:sz w:val=\"24\"/><w:szCs w:val=\"24\"/><w:lang w:val=\"it-IT\" w:eastAsia=\"en-US\" w:bidi=\"ar-SA\"/></w:rPr></w:rPrDefault><w:pPrDefault><w:pPr><w:spacing w:after=\"160\" w:line=\"259\" w:lineRule=\"auto\"/></w:pPr></w:pPrDefault></w:docDefaults>"+
		"<w:style w:type=\"paragraph\" w:default=\"1\" w:styleId=\"Normal\"><w:name w:val=\"Normal\"/><w:qFormat/></w:style>"+
		"<w:style w:type=\"character\" w:default=\"1\" w:styleId=\"DefaultParagraphFont\"><w:name w:val=\"Default Paragraph Font\"/><w:uiPriority w:val=\"1\"/><w:semiHidden/><w:unhideWhenUsed/></w:style>"+
		"<w:style w:type=\"table\" w:default=\"1\" w:styleId=\"TableNormal\"><w:name w:val=\"Normal Table\"/><w:uiPriority w:val=\"99\"/><w:semiHidden/><w:unhideWhenUsed/><w:tblPr><w:tblInd w:w=\"0\" w:type=\"dxa\"/><w:tblCellMar><w:top w:w=\"0\" w:type=\"dxa\"/><w:left w:w=\"108\" w:type=\"dxa\"/><w:bottom w:w=\"0\" w:type=\"dxa\"/><w:right w:w=\"108\" w:type=\"dxa\"/></w:tblCellMar></w:tblPr></w:style>"+
		"<w:style w:type=\"numbering\" w:default=\"1\" w:styleId=\"NoList\"><w:name w:val=\"No List\"/><w:uiPriority w:val=\"99\"/><w:semiHidden/><w:unhideWhenUsed/></w:style>"+
		st("Title", "Title", "paragraph", "Normal", "Normal", "<w:spacing w:after=\"80\" w:line=\"240\" w:lineRule=\"auto\"/><w:contextualSpacing/>", "<w:rFonts w:asciiTheme=\"majorHAnsi\" w:hAnsiTheme=\"majorHAnsi\"/><w:spacing w:val=\"-10\"/><w:kern w:val=\"28\"/><w:sz w:val=\"56\"/><w:szCs w:val=\"56\"/>", "<w:uiPriority w:val=\"10\"/><w:qFormat/>")+
		st("Heading1", "heading 1", "paragraph", "Normal", "Normal", "<w:keepNext/><w:keepLines/><w:spacing w:before=\"360\" w:after=\"80\"/><w:outlineLvl w:val=\"0\"/>", "<w:rFonts w:asciiTheme=\"majorHAnsi\" w:hAnsiTheme=\"majorHAnsi\"/><w:color w:val=\"0F4761\" w:themeColor=\"accent1\" w:themeShade=\"BF\"/><w:sz w:val=\"40\"/><w:szCs w:val=\"40\"/>", "<w:uiPriority w:val=\"9\"/><w:qFormat/>")+
		st("Heading2", "heading 2", "paragraph", "Normal", "Normal", "<w:keepNext/><w:keepLines/><w:spacing w:before=\"160\" w:after=\"80\"/><w:outlineLvl w:val=\"1\"/>", "<w:rFonts w:asciiTheme=\"majorHAnsi\" w:hAnsiTheme=\"majorHAnsi\"/><w:color w:val=\"0F4761\" w:themeColor=\"accent1\" w:themeShade=\"BF\"/><w:sz w:val=\"32\"/><w:szCs w:val=\"32\"/>", "<w:uiPriority w:val=\"9\"/><w:unhideWhenUsed/><w:qFormat/>")+
		st("ListParagraph", "List Paragraph", "paragraph", "Normal", "", "<w:ind w:left=\"720\"/><w:contextualSpacing/>", "", "<w:uiPriority w:val=\"34\"/><w:qFormat/>")+
		st("Header", "header", "paragraph", "Normal", "", "<w:tabs><w:tab w:val=\"center\" w:pos=\"4513\"/><w:tab w:val=\"right\" w:pos=\"9026\"/></w:tabs><w:spacing w:after=\"0\" w:line=\"240\" w:lineRule=\"auto\"/>", "", "<w:uiPriority w:val=\"99\"/><w:unhideWhenUsed/>")+
		st("Footer", "footer", "paragraph", "Normal", "", "<w:tabs><w:tab w:val=\"center\" w:pos=\"4513\"/><w:tab w:val=\"right\" w:pos=\"9026\"/></w:tabs><w:spacing w:after=\"0\" w:line=\"240\" w:lineRule=\"auto\"/>", "", "<w:uiPriority w:val=\"99\"/><w:unhideWhenUsed/>")+
		st("FootnoteText", "footnote text", "paragraph", "Normal", "", "<w:spacing w:after=\"0\" w:line=\"240\" w:lineRule=\"auto\"/>", "<w:sz w:val=\"20\"/><w:szCs w:val=\"20\"/>", "<w:uiPriority w:val=\"99\"/><w:unhideWhenUsed/>")+
		st("Hyperlink", "Hyperlink", "character", "DefaultParagraphFont", "", "", "<w:color w:val=\"467886\" w:themeColor=\"hyperlink\"/><w:u w:val=\"single\"/>", "<w:uiPriority w:val=\"99\"/><w:unhideWhenUsed/>")+
		st("FootnoteReference", "footnote reference", "character", "DefaultParagraphFont", "", "", "<w:vertAlign w:val=\"superscript\"/>", "<w:uiPriority w:val=\"99\"/><w:unhideWhenUsed/>")+
		"<w:style w:type=\"table\" w:styleId=\"TableGrid\"><w:name w:val=\"Table Grid\"/><w:basedOn w:val=\"TableNormal\"/><w:uiPriority w:val=\"39\"/><w:pPr><w:spacing w:after=\"0\" w:line=\"240\" w:lineRule=\"auto\"/></w:pPr><w:tblPr><w:tblBorders><w:top w:val=\"single\" w:sz=\"4\" w:space=\"0\" w:color=\"auto\"/><w:left w:val=\"single\" w:sz=\"4\" w:space=\"0\" w:color=\"auto\"/><w:bottom w:val=\"single\" w:sz=\"4\" w:space=\"0\" w:color=\"auto\"/><w:right w:val=\"single\" w:sz=\"4\" w:space=\"0\" w:color=\"auto\"/><w:insideH w:val=\"single\" w:sz=\"4\" w:space=\"0\" w:color=\"auto\"/><w:insideV w:val=\"single\" w:sz=\"4\" w:space=\"0\" w:color=\"auto\"/></w:tblBorders></w:tblPr></w:style></w:styles>")

	lvl := func(i int, fmtv, text, font string, left int) string {
		rpr := ""
		if font != "" {
			rpr = "<w:rPr><w:rFonts w:ascii=\"" + font + "\" w:hAnsi=\"" + font + "\" w:hint=\"default\"/></w:rPr>"
		}
		return "<w:lvl w:ilvl=\"" + itoa(i) + "\"><w:start w:val=\"1\"/><w:numFmt w:val=\"" + fmtv + "\"/><w:lvlText w:val=\"" + text + "\"/><w:lvlJc w:val=\"left\"/><w:pPr><w:ind w:left=\"" + itoa(left) + "\" w:hanging=\"360\"/></w:pPr>" + rpr + "</w:lvl>"
	}
	p.add("word/numbering.xml", xmlDecl+"<w:numbering xmlns:w=\""+nsW+"\">"+
		"<w:abstractNum w:abstractNumId=\"0\"><w:multiLevelType w:val=\"hybridMultilevel\"/>"+lvl(0, "bullet", "•", "Symbol", 720)+lvl(1, "bullet", "o", "Courier New", 1440)+lvl(2, "bullet", "▪", "Wingdings", 2160)+"</w:abstractNum>"+
		"<w:abstractNum w:abstractNumId=\"1\"><w:multiLevelType w:val=\"hybridMultilevel\"/>"+lvl(0, "decimal", "%1.", "", 720)+lvl(1, "lowerLetter", "%2.", "", 1440)+lvl(2, "lowerRoman", "%3.", "", 2160)+"</w:abstractNum>"+
		"<w:num w:numId=\"1\"><w:abstractNumId w:val=\"0\"/></w:num><w:num w:numId=\"2\"><w:abstractNumId w:val=\"1\"/></w:num></w:numbering>")
	p.add("word/settings.xml", xmlDecl+"<w:settings xmlns:w=\""+nsW+"\"><w:zoom w:percent=\"100\"/><w:defaultTabStop w:val=\"720\"/><w:characterSpacingControl w:val=\"doNotCompress\"/><w:footnotePr><w:footnote w:id=\"-1\"/><w:footnote w:id=\"0\"/></w:footnotePr><w:compat><w:compatSetting w:name=\"compatibilityMode\" w:uri=\"http://schemas.microsoft.com/office/word\" w:val=\"15\"/></w:compat><w:themeFontLang w:val=\"it-IT\"/><w:decimalSymbol w:val=\",\"/><w:listSeparator w:val=\";\"/></w:settings>")
	p.add("word/fontTable.xml", xmlDecl+"<w:fonts xmlns:w=\""+nsW+"\"><w:font w:name=\"Calibri\"><w:panose1 w:val=\"020F0502020204030204\"/><w:charset w:val=\"00\"/><w:family w:val=\"swiss\"/><w:pitch w:val=\"variable\"/></w:font><w:font w:name=\"Symbol\"><w:charset w:val=\"02\"/><w:family w:val=\"roman\"/><w:pitch w:val=\"variable\"/></w:font></w:fonts>")
	p.add("word/theme/theme1.xml", theme)
	p.add("word/header1.xml", xmlDecl+"<w:hdr "+wns+">"+para("Header", "", run("Clarae notanda – Relazione trimestrale", ""))+"</w:hdr>")
	p.add("word/footer1.xml", xmlDecl+"<w:ftr "+wns+">"+para("Footer", "<w:jc w:val=\"center\"/>", run("Pagina ", "")+
		"<w:r><w:fldChar w:fldCharType=\"begin\"/></w:r><w:r><w:instrText xml:space=\"preserve\"> PAGE </w:instrText></w:r><w:r><w:fldChar w:fldCharType=\"separate\"/></w:r><w:r><w:t>1</w:t></w:r><w:r><w:fldChar w:fldCharType=\"end\"/></w:r>")+"</w:ftr>")
	p.add("word/footnotes.xml", xmlDecl+"<w:footnotes "+wns+">"+
		"<w:footnote w:type=\"separator\" w:id=\"-1\"><w:p><w:pPr><w:spacing w:after=\"0\" w:line=\"240\" w:lineRule=\"auto\"/></w:pPr><w:r><w:separator/></w:r></w:p></w:footnote>"+
		"<w:footnote w:type=\"continuationSeparator\" w:id=\"0\"><w:p><w:pPr><w:spacing w:after=\"0\" w:line=\"240\" w:lineRule=\"auto\"/></w:pPr><w:r><w:continuationSeparator/></w:r></w:p></w:footnote>"+
		"<w:footnote w:id=\"2\">"+para("FootnoteText", "", "<w:r><w:rPr><w:rStyle w:val=\"FootnoteReference\"/></w:rPr><w:footnoteRef/></w:r>"+run(" Testo della nota a piè di pagina.", ""))+"</w:footnote></w:footnotes>")
	p.write(out + "/sample.docx")
}
