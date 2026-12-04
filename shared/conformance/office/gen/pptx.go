//go:build ignore

package main

import "strings"

const pns = "xmlns:a=\"" + nsA + "\" xmlns:r=\"" + nsR + "\" xmlns:p=\"" + nsP + "\""

const grpHead = "<p:nvGrpSpPr><p:cNvPr id=\"1\" name=\"\"/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr><a:xfrm><a:off x=\"0\" y=\"0\"/><a:ext cx=\"0\" cy=\"0\"/><a:chOff x=\"0\" y=\"0\"/><a:chExt cx=\"0\" cy=\"0\"/></a:xfrm></p:grpSpPr>"

func xfrm(x, y, cx, cy int) string {
	return "<a:xfrm><a:off x=\"" + itoa(x) + "\" y=\"" + itoa(y) + "\"/><a:ext cx=\"" + itoa(cx) + "\" cy=\"" + itoa(cy) + "\"/></a:xfrm>"
}

func ph(id int, name, phAttrs string, spPr string, paras string) string {
	return "<p:sp><p:nvSpPr><p:cNvPr id=\"" + itoa(id) + "\" name=\"" + name + "\"/><p:cNvSpPr><a:spLocks noGrp=\"1\"/></p:cNvSpPr><p:nvPr><p:ph " + phAttrs + "/></p:nvPr></p:nvSpPr><p:spPr>" + spPr + "</p:spPr><p:txBody><a:bodyPr/><a:lstStyle/>" + paras + "</p:txBody></p:sp>"
}

func ap(text string) string {
	return "<a:p><a:r><a:rPr lang=\"it-IT\" dirty=\"0\"/><a:t>" + text + "</a:t></a:r></a:p>"
}

func lvlStyle(n int, sz int, bullet bool) string {
	bu := "<a:buNone/>"
	marL := "0"
	if bullet {
		bu = "<a:buFont typeface=\"Arial\"/><a:buChar char=\"&#8226;\"/>"
		marL = itoa(228600 * n)
	}
	return "<a:lvl" + itoa(n) + "pPr marL=\"" + marL + "\" indent=\"-228600\" algn=\"l\" defTabSz=\"914400\" rtl=\"0\" eaLnBrk=\"1\" latinLnBrk=\"0\" hangingPunct=\"1\"><a:spcBef><a:spcPct val=\"20000\"/></a:spcBef>" + bu + "<a:defRPr sz=\"" + itoa(sz) + "\" kern=\"1200\"><a:solidFill><a:schemeClr val=\"tx1\"/></a:solidFill><a:latin typeface=\"+mn-lt\"/><a:ea typeface=\"+mn-ea\"/><a:cs typeface=\"+mn-cs\"/></a:defRPr></a:lvl" + itoa(n) + "pPr>"
}

func genPPTX(out string) {
	p := &pkg{}
	const pml = ctPrefix + "presentationml."
	ov := [][2]string{
		{"/ppt/presentation.xml", pml + "presentation.main+xml"},
		{"/ppt/slideMasters/slideMaster1.xml", pml + "slideMaster+xml"},
		{"/ppt/slideLayouts/slideLayout1.xml", pml + "slideLayout+xml"},
		{"/ppt/slideLayouts/slideLayout2.xml", pml + "slideLayout+xml"},
		{"/ppt/slides/slide1.xml", pml + "slide+xml"},
		{"/ppt/slides/slide2.xml", pml + "slide+xml"},
		{"/ppt/slides/slide3.xml", pml + "slide+xml"},
		{"/ppt/notesMasters/notesMaster1.xml", pml + "notesMaster+xml"},
		{"/ppt/notesSlides/notesSlide1.xml", pml + "notesSlide+xml"},
		{"/ppt/notesSlides/notesSlide2.xml", pml + "notesSlide+xml"},
		{"/ppt/presProps.xml", pml + "presProps+xml"},
		{"/ppt/viewProps.xml", pml + "viewProps+xml"},
		{"/ppt/theme/theme1.xml", ctPrefix + "theme+xml"},
		{"/ppt/theme/theme2.xml", ctPrefix + "theme+xml"},
		{"/ppt/tableStyles.xml", pml + "tableStyles+xml"},
		{"/docProps/core.xml", "application/vnd.openxmlformats-package.core-properties+xml"},
		{"/docProps/app.xml", ctPrefix + "extended-properties+xml"},
	}
	p.add("[Content_Types].xml", contentTypes([][2]string{{"rels", "application/vnd.openxmlformats-package.relationships+xml"}, {"xml", "application/xml"}, {"png", "image/png"}}, ov))
	p.add("_rels/.rels", rels(
		[3]string{"rId3", rel + "extended-properties", "docProps/app.xml"},
		[3]string{"rId2", "http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties", "docProps/core.xml"},
		[3]string{"rId1", rel + "officeDocument", "ppt/presentation.xml"}))
	core, app := docProps("pptx", "Microsoft Office PowerPoint", "<Slides>3</Slides><Notes>2</Notes>")
	p.add("docProps/app.xml", app)
	p.add("docProps/core.xml", core)
	p.add("ppt/presentation.xml", xmlDecl+"<p:presentation "+pns+" saveSubsetFonts=\"1\"><p:sldMasterIdLst><p:sldMasterId id=\"2147483648\" r:id=\"rId1\"/></p:sldMasterIdLst><p:notesMasterIdLst><p:notesMasterId r:id=\"rId2\"/></p:notesMasterIdLst>"+
		"<p:sldIdLst><p:sldId id=\"256\" r:id=\"rId3\"/><p:sldId id=\"257\" r:id=\"rId4\"/><p:sldId id=\"258\" r:id=\"rId5\"/></p:sldIdLst><p:sldSz cx=\"12192000\" cy=\"6858000\"/><p:notesSz cx=\"6858000\" cy=\"9144000\"/>"+
		"<p:defaultTextStyle><a:defPPr><a:defRPr lang=\"en-US\"/></a:defPPr>"+lvlStyle(1, 1800, false)+"</p:defaultTextStyle></p:presentation>")
	p.add("ppt/_rels/presentation.xml.rels", rels(
		[3]string{"rId1", rel + "slideMaster", "slideMasters/slideMaster1.xml"},
		[3]string{"rId2", rel + "notesMaster", "notesMasters/notesMaster1.xml"},
		[3]string{"rId3", rel + "slide", "slides/slide1.xml"},
		[3]string{"rId4", rel + "slide", "slides/slide2.xml"},
		[3]string{"rId5", rel + "slide", "slides/slide3.xml"},
		[3]string{"rId6", rel + "presProps", "presProps.xml"},
		[3]string{"rId7", rel + "viewProps", "viewProps.xml"},
		[3]string{"rId8", rel + "theme", "theme/theme1.xml"},
		[3]string{"rId9", rel + "tableStyles", "tableStyles.xml"}))
	p.add("ppt/presProps.xml", xmlDecl+"<p:presentationPr "+pns+"/>")
	p.add("ppt/viewProps.xml", xmlDecl+"<p:viewPr "+pns+"><p:normalViewPr><p:restoredLeft sz=\"15620\"/><p:restoredTop sz=\"94660\"/></p:normalViewPr><p:slideViewPr><p:cSldViewPr><p:cViewPr varScale=\"1\"><p:scale><a:sx n=\"100\" d=\"100\"/><a:sy n=\"100\" d=\"100\"/></p:scale><p:origin x=\"0\" y=\"0\"/></p:cViewPr><p:guideLst/></p:cSldViewPr></p:slideViewPr><p:gridSpacing cx=\"76200\" cy=\"76200\"/></p:viewPr>")
	p.add("ppt/tableStyles.xml", xmlDecl+"<a:tblStyleLst xmlns:a=\""+nsA+"\" def=\"{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}\"/>")
	p.add("ppt/theme/theme1.xml", theme)
	p.add("ppt/theme/theme2.xml", strings.Replace(theme, "name=\"Office Theme\"", "name=\"Office Theme Notes\"", 1))

	// master
	p.add("ppt/slideMasters/slideMaster1.xml", xmlDecl+"<p:sldMaster "+pns+"><p:cSld><p:bg><p:bgRef idx=\"1001\"><a:schemeClr val=\"bg1\"/></p:bgRef></p:bg><p:spTree>"+grpHead+
		ph(2, "Segnaposto titolo 1", "type=\"title\"", xfrm(838200, 365125, 10515600, 1325563)+"<a:prstGeom prst=\"rect\"><a:avLst/></a:prstGeom>", "<a:p><a:r><a:rPr lang=\"it-IT\"/><a:t>Fare clic per modificare il titolo</a:t></a:r></a:p>")+
		ph(3, "Segnaposto testo 2", "type=\"body\" idx=\"1\"", xfrm(838200, 1825625, 10515600, 4351338)+"<a:prstGeom prst=\"rect\"><a:avLst/></a:prstGeom>", "<a:p><a:pPr lvl=\"0\"/><a:r><a:rPr lang=\"it-IT\"/><a:t>Fare clic per modificare gli stili del testo</a:t></a:r></a:p>")+
		"</p:spTree></p:cSld><p:clrMap bg1=\"lt1\" tx1=\"dk1\" bg2=\"lt2\" tx2=\"dk2\" accent1=\"accent1\" accent2=\"accent2\" accent3=\"accent3\" accent4=\"accent4\" accent5=\"accent5\" accent6=\"accent6\" hlink=\"hlink\" folHlink=\"folHlink\"/>"+
		"<p:sldLayoutIdLst><p:sldLayoutId id=\"2147483649\" r:id=\"rId1\"/><p:sldLayoutId id=\"2147483650\" r:id=\"rId2\"/></p:sldLayoutIdLst>"+
		"<p:txStyles><p:titleStyle><a:lvl1pPr algn=\"l\" defTabSz=\"914400\" rtl=\"0\" eaLnBrk=\"1\" latinLnBrk=\"0\" hangingPunct=\"1\"><a:lnSpc><a:spcPct val=\"90000\"/></a:lnSpc><a:spcBef><a:spcPct val=\"0\"/></a:spcBef><a:buNone/><a:defRPr sz=\"4400\" kern=\"1200\"><a:solidFill><a:schemeClr val=\"tx1\"/></a:solidFill><a:latin typeface=\"+mj-lt\"/><a:ea typeface=\"+mj-ea\"/><a:cs typeface=\"+mj-cs\"/></a:defRPr></a:lvl1pPr></p:titleStyle>"+
		"<p:bodyStyle>"+lvlStyle(1, 2800, true)+lvlStyle(2, 2400, true)+lvlStyle(3, 2000, true)+"</p:bodyStyle><p:otherStyle>"+lvlStyle(1, 1800, false)+"</p:otherStyle></p:txStyles></p:sldMaster>")
	p.add("ppt/slideMasters/_rels/slideMaster1.xml.rels", rels(
		[3]string{"rId1", rel + "slideLayout", "../slideLayouts/slideLayout1.xml"},
		[3]string{"rId2", rel + "slideLayout", "../slideLayouts/slideLayout2.xml"},
		[3]string{"rId3", rel + "theme", "../theme/theme1.xml"}))
	layoutRels := rels([3]string{"rId1", rel + "slideMaster", "../slideMasters/slideMaster1.xml"})
	p.add("ppt/slideLayouts/slideLayout1.xml", xmlDecl+"<p:sldLayout "+pns+" type=\"title\" preserve=\"1\"><p:cSld name=\"Diapositiva titolo\"><p:spTree>"+grpHead+
		ph(2, "Titolo 1", "type=\"ctrTitle\"", xfrm(1524000, 1122363, 9144000, 2387600), "<a:bodyPr anchor=\"b\"/><a:lstStyle><a:lvl1pPr algn=\"ctr\"><a:defRPr sz=\"6000\"/></a:lvl1pPr></a:lstStyle><a:p><a:r><a:rPr lang=\"it-IT\"/><a:t>Titolo</a:t></a:r></a:p>")+
		ph(3, "Sottotitolo 2", "type=\"subTitle\" idx=\"1\"", xfrm(1524000, 3602038, 9144000, 1655762), "<a:lstStyle><a:lvl1pPr marL=\"0\" indent=\"0\" algn=\"ctr\"><a:buNone/><a:defRPr sz=\"2400\"/></a:lvl1pPr></a:lstStyle><a:p><a:r><a:rPr lang=\"it-IT\"/><a:t>Sottotitolo</a:t></a:r></a:p>")+
		"</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>")
	p.add("ppt/slideLayouts/_rels/slideLayout1.xml.rels", layoutRels)
	p.add("ppt/slideLayouts/slideLayout2.xml", xmlDecl+"<p:sldLayout "+pns+" type=\"obj\" preserve=\"1\"><p:cSld name=\"Titolo e contenuto\"><p:spTree>"+grpHead+
		ph(2, "Titolo 1", "type=\"title\"", "", "<a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr lang=\"it-IT\"/><a:t>Titolo</a:t></a:r></a:p>")+
		ph(3, "Segnaposto contenuto 2", "idx=\"1\"", "", "<a:bodyPr/><a:lstStyle/><a:p><a:pPr lvl=\"0\"/><a:r><a:rPr lang=\"it-IT\"/><a:t>Testo</a:t></a:r></a:p>")+
		"</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>")
	p.add("ppt/slideLayouts/_rels/slideLayout2.xml.rels", layoutRels)

	sld := func(shapes string, extra string) string {
		return xmlDecl + "<p:sld " + pns + "><p:cSld><p:spTree>" + grpHead + shapes + "</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr>" + extra + "</p:sld>"
	}
	// slide 1
	p.add("ppt/slides/slide1.xml", sld(
		ph(2, "Titolo 1", "type=\"ctrTitle\"", "", "<a:bodyPr/><a:lstStyle/>"+ap("Clarae notanda"))+
			ph(3, "Sottotitolo 2", "type=\"subTitle\" idx=\"1\"", "", "<a:bodyPr/><a:lstStyle/>"+ap("Panoramica del prodotto: è tutto locale, anche l’IA"))+
			"", ""))
	p.add("ppt/slides/_rels/slide1.xml.rels", rels([3]string{"rId1", rel + "slideLayout", "../slideLayouts/slideLayout1.xml"}, [3]string{"rId2", rel + "notesSlide", "../notesSlides/notesSlide1.xml"}))
	// slide 2: bullets, rect, ellipse, connector, group, rotated text box
	bullets := "<a:p><a:pPr lvl=\"0\"/><a:r><a:rPr lang=\"it-IT\" b=\"1\" dirty=\"0\"/><a:t>Local-first</a:t></a:r><a:r><a:rPr lang=\"it-IT\" dirty=\"0\"/><a:t> con file ordinari</a:t></a:r></a:p>" +
		"<a:p><a:pPr lvl=\"0\"/><a:r><a:rPr lang=\"it-IT\" i=\"1\" dirty=\"0\"/><a:t>Sincronizzazione con merge sul client</a:t></a:r></a:p>" +
		"<a:p><a:pPr lvl=\"1\"/><a:r><a:rPr lang=\"it-IT\" dirty=\"0\"/><a:t>Vault privati cifrati end-to-end</a:t></a:r></a:p>"
	shapes2 := ph(2, "Titolo 1", "type=\"title\"", "", "<a:bodyPr/><a:lstStyle/>"+ap("Funzioni")) +
		ph(3, "Segnaposto contenuto 2", "idx=\"1\"", xfrm(838200, 1825625, 6000000, 3200000), "<a:bodyPr><a:normAutofit/></a:bodyPr><a:lstStyle/>"+bullets) +
		"<p:sp><p:nvSpPr><p:cNvPr id=\"4\" name=\"Rettangolo 3\"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr>" + xfrm(7300000, 1900000, 3600000, 1100000) + "<a:prstGeom prst=\"roundRect\"><a:avLst/></a:prstGeom><a:solidFill><a:srgbClr val=\"1F4E79\"/></a:solidFill><a:ln w=\"19050\"><a:solidFill><a:srgbClr val=\"FFC000\"/></a:solidFill></a:ln></p:spPr><p:txBody><a:bodyPr rtlCol=\"0\" anchor=\"ctr\"/><a:lstStyle/><a:p><a:pPr algn=\"ctr\"/><a:r><a:rPr lang=\"it-IT\" sz=\"2400\" b=\"1\" dirty=\"0\"><a:solidFill><a:srgbClr val=\"FFFFFF\"/></a:solidFill></a:rPr><a:t>Offline</a:t></a:r></a:p></p:txBody></p:sp>" +
		"<p:sp><p:nvSpPr><p:cNvPr id=\"5\" name=\"Ovale 4\"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr>" + xfrm(7600000, 3400000, 1400000, 1400000) + "<a:prstGeom prst=\"ellipse\"><a:avLst/></a:prstGeom><a:solidFill><a:schemeClr val=\"accent6\"/></a:solidFill></p:spPr><p:txBody><a:bodyPr rtlCol=\"0\" anchor=\"ctr\"/><a:lstStyle/><a:p><a:pPr algn=\"ctr\"/><a:r><a:rPr lang=\"it-IT\" dirty=\"0\"/><a:t>E2EE</a:t></a:r></a:p></p:txBody></p:sp>" +
		"<p:cxnSp><p:nvCxnSpPr><p:cNvPr id=\"6\" name=\"Connettore 5\"/><p:cNvCxnSpPr/><p:nvPr/></p:nvCxnSpPr><p:spPr>" + xfrm(9000000, 4100000, 1500000, 0) + "<a:prstGeom prst=\"line\"><a:avLst/></a:prstGeom><a:ln w=\"28575\"><a:solidFill><a:srgbClr val=\"C00000\"/></a:solidFill><a:tailEnd type=\"triangle\"/></a:ln></p:spPr></p:cxnSp>" +
		"<p:grpSp><p:nvGrpSpPr><p:cNvPr id=\"7\" name=\"Gruppo 6\"/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr><a:xfrm><a:off x=\"838200\" y=\"5200000\"/><a:ext cx=\"3000000\" cy=\"800000\"/><a:chOff x=\"838200\" y=\"5200000\"/><a:chExt cx=\"3000000\" cy=\"800000\"/></a:xfrm></p:grpSpPr>" +
		"<p:sp><p:nvSpPr><p:cNvPr id=\"8\" name=\"Casella 7\"/><p:cNvSpPr txBox=\"1\"/><p:nvPr/></p:nvSpPr><p:spPr>" + xfrm(838200, 5200000, 1400000, 800000) + "<a:prstGeom prst=\"rect\"><a:avLst/></a:prstGeom><a:noFill/></p:spPr><p:txBody><a:bodyPr wrap=\"square\" rtlCol=\"0\"><a:spAutoFit/></a:bodyPr><a:lstStyle/><a:p><a:r><a:rPr lang=\"it-IT\" sz=\"1400\" dirty=\"0\"/><a:t>Gruppo: a</a:t></a:r></a:p></p:txBody></p:sp>" +
		"<p:sp><p:nvSpPr><p:cNvPr id=\"9\" name=\"Casella 8\"/><p:cNvSpPr txBox=\"1\"/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm rot=\"1200000\"><a:off x=\"2438200\" y=\"5200000\"/><a:ext cx=\"1400000\" cy=\"800000\"/></a:xfrm><a:prstGeom prst=\"rect\"><a:avLst/></a:prstGeom><a:noFill/></p:spPr><p:txBody><a:bodyPr wrap=\"square\" rtlCol=\"0\"/><a:lstStyle/><a:p><a:r><a:rPr lang=\"it-IT\" sz=\"1400\" dirty=\"0\"/><a:t>Gruppo: b ruotato</a:t></a:r></a:p></p:txBody></p:sp></p:grpSp>"
	p.add("ppt/slides/slide2.xml", sld(shapes2, "<p:transition spd=\"med\"><p:fade/></p:transition>"))
	p.add("ppt/slides/_rels/slide2.xml.rels", rels([3]string{"rId1", rel + "slideLayout", "../slideLayouts/slideLayout2.xml"}, [3]string{"rId2", rel + "notesSlide", "../notesSlides/notesSlide2.xml"}))
	// slide 3: picture + table + hyperlink text box
	cellX := func(t string, fill string) string {
		f := ""
		if fill != "" {
			f = "<a:solidFill><a:srgbClr val=\"" + fill + "\"/></a:solidFill>"
		}
		return "<a:tc><a:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr lang=\"it-IT\" sz=\"1800\" dirty=\"0\"/><a:t>" + t + "</a:t></a:r></a:p></a:txBody><a:tcPr>" + f + "</a:tcPr></a:tc>"
	}
	shapes3 := ph(2, "Titolo 1", "type=\"title\"", "", "<a:bodyPr/><a:lstStyle/>"+ap("Immagine e tabella")) +
		"<p:pic><p:nvPicPr><p:cNvPr id=\"3\" name=\"Immagine 2\" descr=\"Gradiente di prova\"/><p:cNvPicPr><a:picLocks noChangeAspect=\"1\"/></p:cNvPicPr><p:nvPr/></p:nvPicPr><p:blipFill><a:blip r:embed=\"rId2\"/><a:stretch><a:fillRect/></a:stretch></p:blipFill><p:spPr>" + xfrm(838200, 1825625, 3600000, 2400000) + "<a:prstGeom prst=\"rect\"><a:avLst/></a:prstGeom></p:spPr></p:pic>" +
		"<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id=\"4\" name=\"Tabella 3\"/><p:cNvGraphicFramePr><a:graphicFrameLocks noGrp=\"1\"/></p:cNvGraphicFramePr><p:nvPr/></p:nvGraphicFramePr><p:xfrm><a:off x=\"5000000\" y=\"1825625\"/><a:ext cx=\"6000000\" cy=\"1200000\"/></p:xfrm><a:graphic><a:graphicData uri=\"http://schemas.openxmlformats.org/drawingml/2006/table\"><a:tbl><a:tblPr firstRow=\"1\" bandRow=\"1\"/><a:tblGrid><a:gridCol w=\"2000000\"/><a:gridCol w=\"2000000\"/><a:gridCol w=\"2000000\"/></a:tblGrid>" +
		"<a:tr h=\"400000\">" + cellX("Piano", "C8DCFF") + cellX("Utenti", "C8DCFF") + cellX("Prezzo", "C8DCFF") + "</a:tr><a:tr h=\"400000\">" + cellX("Free", "") + cellX("1", "") + cellX("0 €", "") + "</a:tr><a:tr h=\"400000\">" + cellX("Team", "") + cellX("25", "") + cellX("9 €", "") + "</a:tr></a:tbl></a:graphicData></a:graphic></p:graphicFrame>" +
		"<p:sp><p:nvSpPr><p:cNvPr id=\"5\" name=\"Casella 4\"/><p:cNvSpPr txBox=\"1\"/><p:nvPr/></p:nvSpPr><p:spPr>" + xfrm(838200, 4600000, 6000000, 600000) + "<a:prstGeom prst=\"rect\"><a:avLst/></a:prstGeom><a:noFill/></p:spPr><p:txBody><a:bodyPr wrap=\"square\" rtlCol=\"0\"/><a:lstStyle/><a:p><a:r><a:rPr lang=\"it-IT\" dirty=\"0\"/><a:t>Vedi </a:t></a:r><a:r><a:rPr lang=\"it-IT\" dirty=\"0\"><a:hlinkClick r:id=\"rId3\"/></a:rPr><a:t>il sito</a:t></a:r></a:p></p:txBody></p:sp>"
	p.add("ppt/slides/slide3.xml", sld(shapes3, ""))
	p.add("ppt/slides/_rels/slide3.xml.rels", rels([3]string{"rId1", rel + "slideLayout", "../slideLayouts/slideLayout2.xml"}, [3]string{"rId2", rel + "image", "../media/image1.png"}, [3]string{"rId3", rel + "hyperlink", "https://example.com/clarae"}))
	p.addB("ppt/media/image1.png", gradientPNG(120, 80))

	// notes
	p.add("ppt/notesMasters/notesMaster1.xml", xmlDecl+"<p:notesMaster "+pns+"><p:cSld><p:bg><p:bgRef idx=\"1001\"><a:schemeClr val=\"bg1\"/></p:bgRef></p:bg><p:spTree>"+grpHead+
		"<p:sp><p:nvSpPr><p:cNvPr id=\"2\" name=\"Segnaposto immagine diapositiva 1\"/><p:cNvSpPr><a:spLocks noGrp=\"1\" noRot=\"1\" noChangeAspect=\"1\"/></p:cNvSpPr><p:nvPr><p:ph type=\"sldImg\" idx=\"2\"/></p:nvPr></p:nvSpPr><p:spPr>"+xfrm(685800, 1143000, 5486400, 3086100)+"<a:prstGeom prst=\"rect\"><a:avLst/></a:prstGeom></p:spPr></p:sp>"+
		ph(3, "Segnaposto note 2", "type=\"body\" sz=\"quarter\" idx=\"3\"", xfrm(685800, 4400550, 5486400, 3600450)+"<a:prstGeom prst=\"rect\"><a:avLst/></a:prstGeom>", "<a:p><a:pPr lvl=\"0\"/><a:r><a:rPr lang=\"it-IT\"/><a:t>Fare clic per modificare gli stili del testo</a:t></a:r></a:p>")+
		"</p:spTree></p:cSld><p:clrMap bg1=\"lt1\" tx1=\"dk1\" bg2=\"lt2\" tx2=\"dk2\" accent1=\"accent1\" accent2=\"accent2\" accent3=\"accent3\" accent4=\"accent4\" accent5=\"accent5\" accent6=\"accent6\" hlink=\"hlink\" folHlink=\"folHlink\"/><p:notesStyle>"+lvlStyle(1, 1200, false)+"</p:notesStyle></p:notesMaster>")
	p.add("ppt/notesMasters/_rels/notesMaster1.xml.rels", rels([3]string{"rId1", rel + "theme", "../theme/theme2.xml"}))
	notes := func(text string) string {
		return xmlDecl + "<p:notes " + pns + "><p:cSld><p:spTree>" + grpHead +
			"<p:sp><p:nvSpPr><p:cNvPr id=\"2\" name=\"Segnaposto immagine diapositiva 1\"/><p:cNvSpPr><a:spLocks noGrp=\"1\" noRot=\"1\" noChangeAspect=\"1\"/></p:cNvSpPr><p:nvPr><p:ph type=\"sldImg\"/></p:nvPr></p:nvSpPr><p:spPr/></p:sp>" +
			ph(3, "Segnaposto note 2", "type=\"body\" idx=\"1\"", "", "<a:bodyPr/><a:lstStyle/>"+ap(text)) +
			"</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:notes>"
	}
	p.add("ppt/notesSlides/notesSlide1.xml", notes("Benvenuti: presentare il prodotto in due minuti."))
	p.add("ppt/notesSlides/_rels/notesSlide1.xml.rels", rels([3]string{"rId1", rel + "notesMaster", "../notesMasters/notesMaster1.xml"}, [3]string{"rId2", rel + "slide", "../slides/slide1.xml"}))
	p.add("ppt/notesSlides/notesSlide2.xml", notes("Ricordare la sincronizzazione e la cifratura."))
	p.add("ppt/notesSlides/_rels/notesSlide2.xml.rels", rels([3]string{"rId1", rel + "notesMaster", "../notesMasters/notesMaster1.xml"}, [3]string{"rId2", rel + "slide", "../slides/slide2.xml"}))
	p.write(out + "/sample.pptx")
}
