//go:build ignore

package main

import (
	"fmt"
	"strings"
	"time"
)

func excelSerial(t time.Time) int {
	return int(t.Sub(time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)).Hours() / 24)
}

func genXLSX(out string) {
	p := &pkg{}
	const sml = ctPrefix + "spreadsheetml."
	p.add("[Content_Types].xml", contentTypes(
		[][2]string{{"rels", "application/vnd.openxmlformats-package.relationships+xml"}, {"xml", "application/xml"}},
		[][2]string{
			{"/xl/workbook.xml", sml + "sheet.main+xml"},
			{"/xl/worksheets/sheet1.xml", sml + "worksheet+xml"},
			{"/xl/worksheets/sheet2.xml", sml + "worksheet+xml"},
			{"/xl/worksheets/sheet3.xml", sml + "worksheet+xml"},
			{"/xl/theme/theme1.xml", ctPrefix + "theme+xml"},
			{"/xl/styles.xml", sml + "styles+xml"},
			{"/xl/sharedStrings.xml", sml + "sharedStrings+xml"},
			{"/xl/drawings/drawing1.xml", ctPrefix + "drawing+xml"},
			{"/xl/charts/chart1.xml", ctPrefix + "drawingml.chart+xml"},
			{"/xl/tables/table1.xml", sml + "table+xml"},
			{"/xl/calcChain.xml", sml + "calcChain+xml"},
			{"/docProps/core.xml", "application/vnd.openxmlformats-package.core-properties+xml"},
			{"/docProps/app.xml", ctPrefix + "extended-properties+xml"},
		}))
	p.add("_rels/.rels", rels(
		[3]string{"rId3", rel + "extended-properties", "docProps/app.xml"},
		[3]string{"rId2", "http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties", "docProps/core.xml"},
		[3]string{"rId1", rel + "officeDocument", "xl/workbook.xml"}))
	core, app := docProps("xlsx", "Microsoft Excel", "<TitlesOfParts><vt:vector size=\"3\" baseType=\"lpstr\"><vt:lpstr>Vendite</vt:lpstr><vt:lpstr>Riepilogo</vt:lpstr><vt:lpstr>Dati</vt:lpstr></vt:vector></TitlesOfParts>")
	p.add("docProps/app.xml", app)
	p.add("docProps/core.xml", core)
	p.add("xl/workbook.xml", xmlDecl+"<workbook xmlns=\""+nsS+"\" xmlns:r=\""+nsR+"\"><fileVersion appName=\"xl\" lastEdited=\"7\" lowestEdited=\"7\" rupBuild=\"27328\"/>"+
		"<workbookPr defaultThemeVersion=\"166925\"/><bookViews><workbookView xWindow=\"0\" yWindow=\"0\" windowWidth=\"28800\" windowHeight=\"17500\" activeTab=\"0\"/></bookViews>"+
		"<sheets><sheet name=\"Vendite\" sheetId=\"1\" r:id=\"rId1\"/><sheet name=\"Riepilogo\" sheetId=\"2\" r:id=\"rId2\"/><sheet name=\"Dati\" sheetId=\"3\" r:id=\"rId3\"/></sheets>"+
		"<definedNames><definedName name=\"_xlnm.Print_Area\" localSheetId=\"0\">Vendite!$A$1:$F$10</definedName><definedName name=\"Totale\">Vendite!$D$8</definedName></definedNames>"+
		"<calcPr calcId=\"191029\"/></workbook>")
	p.add("xl/_rels/workbook.xml.rels", rels(
		[3]string{"rId1", rel + "worksheet", "worksheets/sheet1.xml"},
		[3]string{"rId2", rel + "worksheet", "worksheets/sheet2.xml"},
		[3]string{"rId3", rel + "worksheet", "worksheets/sheet3.xml"},
		[3]string{"rId4", rel + "theme", "theme/theme1.xml"},
		[3]string{"rId5", rel + "styles", "styles.xml"},
		[3]string{"rId6", rel + "sharedStrings", "sharedStrings.xml"},
		[3]string{"rId7", rel + "calcChain", "calcChain.xml"}))
	p.add("xl/theme/theme1.xml", theme)
	p.add("xl/styles.xml", xmlDecl+"<styleSheet xmlns=\""+nsS+"\">"+
		"<numFmts count=\"3\"><numFmt numFmtId=\"164\" formatCode=\"#,##0.00\\ [$€-410]\"/><numFmt numFmtId=\"165\" formatCode=\"dd/mm/yyyy\"/><numFmt numFmtId=\"166\" formatCode=\"0.0%\"/></numFmts>"+
		"<fonts count=\"4\"><font><sz val=\"11\"/><color theme=\"1\"/><name val=\"Calibri\"/><family val=\"2\"/><scheme val=\"minor\"/></font>"+
		"<font><b/><sz val=\"11\"/><color theme=\"1\"/><name val=\"Calibri\"/><family val=\"2\"/><scheme val=\"minor\"/></font>"+
		"<font><i/><sz val=\"11\"/><color rgb=\"FFFF0000\"/><name val=\"Calibri\"/><family val=\"2\"/><scheme val=\"minor\"/></font>"+
		"<font><b/><sz val=\"14\"/><color rgb=\"FFFFFFFF\"/><name val=\"Calibri\"/><family val=\"2\"/><scheme val=\"minor\"/></font></fonts>"+
		"<fills count=\"4\"><fill><patternFill patternType=\"none\"/></fill><fill><patternFill patternType=\"gray125\"/></fill>"+
		"<fill><patternFill patternType=\"solid\"><fgColor rgb=\"FFC8DCFF\"/><bgColor indexed=\"64\"/></patternFill></fill>"+
		"<fill><patternFill patternType=\"solid\"><fgColor rgb=\"FF1F4E79\"/><bgColor indexed=\"64\"/></patternFill></fill></fills>"+
		"<borders count=\"2\"><border><left/><right/><top/><bottom/><diagonal/></border><border><left style=\"thin\"><color auto=\"1\"/></left><right style=\"thin\"><color auto=\"1\"/></right><top style=\"thin\"><color auto=\"1\"/></top><bottom style=\"thin\"><color auto=\"1\"/></bottom><diagonal/></border></borders>"+
		"<cellStyleXfs count=\"1\"><xf numFmtId=\"0\" fontId=\"0\" fillId=\"0\" borderId=\"0\"/></cellStyleXfs>"+
		"<cellXfs count=\"8\"><xf numFmtId=\"0\" fontId=\"0\" fillId=\"0\" borderId=\"0\" xfId=\"0\"/>"+
		"<xf numFmtId=\"0\" fontId=\"1\" fillId=\"2\" borderId=\"1\" xfId=\"0\" applyFont=\"1\" applyFill=\"1\" applyBorder=\"1\" applyAlignment=\"1\"><alignment horizontal=\"center\"/></xf>"+
		"<xf numFmtId=\"164\" fontId=\"0\" fillId=\"0\" borderId=\"1\" xfId=\"0\" applyNumberFormat=\"1\" applyBorder=\"1\"/>"+
		"<xf numFmtId=\"165\" fontId=\"0\" fillId=\"0\" borderId=\"0\" xfId=\"0\" applyNumberFormat=\"1\"/>"+
		"<xf numFmtId=\"166\" fontId=\"0\" fillId=\"0\" borderId=\"0\" xfId=\"0\" applyNumberFormat=\"1\"/>"+
		"<xf numFmtId=\"0\" fontId=\"3\" fillId=\"3\" borderId=\"0\" xfId=\"0\" applyFont=\"1\" applyFill=\"1\" applyAlignment=\"1\"><alignment horizontal=\"center\" vertical=\"center\"/></xf>"+
		"<xf numFmtId=\"0\" fontId=\"2\" fillId=\"0\" borderId=\"0\" xfId=\"0\" applyFont=\"1\"/>"+
		"<xf numFmtId=\"0\" fontId=\"0\" fillId=\"0\" borderId=\"0\" xfId=\"0\" applyAlignment=\"1\"><alignment wrapText=\"1\"/></xf></cellXfs>"+
		"<cellStyles count=\"1\"><cellStyle name=\"Normal\" xfId=\"0\" builtinId=\"0\"/></cellStyles>"+
		"<dxfs count=\"1\"><dxf><font><color rgb=\"FF9C0006\"/></font><fill><patternFill><bgColor rgb=\"FFFFC7CE\"/></patternFill></fill></dxf></dxfs>"+
		"<tableStyles count=\"0\" defaultTableStyle=\"TableStyleMedium2\" defaultPivotStyle=\"PivotStyleLight16\"/></styleSheet>")

	// shared strings, in order of first use
	ss := []string{"Prodotto", "Quantità", "Prezzo", "Totale", "Data", "Sconto", "Unito", "alto", "ID", "Valore", "Doppio", "Media", "Max", "Con nome", "TOTALE", "Note, “virgolette” e àèìòù €", "Prezzo €/pz"}
	ssIdx := map[string]int{}
	for i, s := range ss {
		ssIdx[s] = i
	}
	var sst strings.Builder
	sst.WriteString(xmlDecl + fmt.Sprintf("<sst xmlns=\"%s\" count=\"%d\" uniqueCount=\"%d\">", nsS, 40, len(ss)+6))
	for _, s := range ss {
		sp := ""
		if strings.HasPrefix(s, " ") || strings.HasSuffix(s, " ") {
			sp = " xml:space=\"preserve\""
		}
		fmt.Fprintf(&sst, "<si><t%s>%s</t></si>", sp, s)
	}
	for i := 2; i <= 7; i++ {
		fmt.Fprintf(&sst, "<si><t>Articolo %d</t></si>", i)
		ssIdx[fmt.Sprintf("Articolo %d", i)] = len(ss) + i - 2
	}
	sst.WriteString("</sst>")
	p.add("xl/sharedStrings.xml", sst.String())

	str := func(ref string, style int, s string) string {
		return fmt.Sprintf("<c r=%q s=\"%d\" t=\"s\"><v>%d</v></c>", ref, style, ssIdx[s])
	}
	// Vendite
	var s1 strings.Builder
	s1.WriteString(xmlDecl + "<worksheet xmlns=\"" + nsS + "\" xmlns:r=\"" + nsR + "\"><dimension ref=\"A1:I10\"/>")
	s1.WriteString("<sheetViews><sheetView tabSelected=\"1\" workbookViewId=\"0\"><pane xSplit=\"1\" ySplit=\"1\" topLeftCell=\"B2\" activePane=\"bottomRight\" state=\"frozen\"/><selection pane=\"topRight\" activeCell=\"B1\" sqref=\"B1\"/><selection pane=\"bottomLeft\" activeCell=\"A2\" sqref=\"A2\"/><selection pane=\"bottomRight\" activeCell=\"B2\" sqref=\"B2\"/></sheetView></sheetViews>")
	s1.WriteString("<sheetFormatPr baseColWidth=\"10\" defaultRowHeight=\"16\"/><cols><col min=\"1\" max=\"1\" width=\"16.5\" customWidth=\"1\"/><col min=\"2\" max=\"3\" width=\"12\" customWidth=\"1\"/><col min=\"4\" max=\"4\" width=\"15\" customWidth=\"1\"/><col min=\"5\" max=\"5\" width=\"12\" customWidth=\"1\"/></cols><sheetData>")
	s1.WriteString("<row r=\"1\" spans=\"1:9\" ht=\"21\" customHeight=\"1\">")
	for i, h := range []string{"Prodotto", "Quantità", "Prezzo", "Totale", "Data", "Sconto"} {
		s1.WriteString(str(fmt.Sprintf("%c1", 'A'+i), 1, h))
	}
	s1.WriteString(str("G1", 5, "Unito") + "<c r=\"H1\" s=\"5\"/><c r=\"I1\" s=\"5\"/></row>")
	total := 0.0
	date := excelSerial(time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC))
	for i := 2; i <= 7; i++ {
		q, pr := float64(i*3), float64(i)*1.25
		tot := q * pr
		total += tot
		fmt.Fprintf(&s1, "<row r=\"%d\" spans=\"1:9\">", i)
		s1.WriteString(str(fmt.Sprintf("A%d", i), 0, fmt.Sprintf("Articolo %d", i)))
		fmt.Fprintf(&s1, "<c r=\"B%d\"><v>%g</v></c><c r=\"C%d\" s=\"2\"><v>%g</v></c><c r=\"D%d\" s=\"2\"><f>B%d*C%d</f><v>%g</v></c>", i, q, i, pr, i, i, i, tot)
		if i == 2 {
			fmt.Fprintf(&s1, "<c r=\"E2\" s=\"3\"><v>%d</v></c>", date)
		}
		fmt.Fprintf(&s1, "<c r=\"F%d\" s=\"4\"><v>%g</v></c></row>", i, float64(i)/100)
	}
	fmt.Fprintf(&s1, "<row r=\"8\" spans=\"1:9\"><c r=\"C8\" s=\"0\" t=\"inlineStr\"><is><t>Somma</t></is></c><c r=\"D8\" s=\"2\"><f>SUM(D2:D7)</f><v>%g</v></c><c r=\"E8\" t=\"b\"><v>1</v></c><c r=\"F8\" t=\"e\"><f>1/0</f><v>#DIV/0!</v></c></row>", total)
	s1.WriteString("<row r=\"9\" spans=\"1:9\"><c r=\"D9\" t=\"str\"><f>IF(D8&gt;100,\"alto\",\"basso\")</f><v>alto</v></c>" + str("E9", 6, "Note, “virgolette” e àèìòù €") + "</row>")
	s1.WriteString("<row r=\"10\" spans=\"1:9\"><c r=\"D10\" s=\"2\"><f>VLOOKUP(\"Articolo 3\",A2:D7,4,FALSE)</f><v>33.75</v></c><c r=\"E10\"><f>Totale*2</f><v>" + fmt.Sprint(total*2) + "</v></c></row>")
	s1.WriteString("</sheetData><mergeCells count=\"2\"><mergeCell ref=\"G1:I1\"/><mergeCell ref=\"G3:H4\"/></mergeCells>")
	s1.WriteString("<conditionalFormatting sqref=\"D2:D7\"><cfRule type=\"cellIs\" dxfId=\"0\" priority=\"1\" operator=\"greaterThan\"><formula>100</formula></cfRule></conditionalFormatting>")
	s1.WriteString("<dataValidations count=\"1\"><dataValidation type=\"whole\" operator=\"greaterThan\" allowBlank=\"1\" showErrorMessage=\"1\" sqref=\"B2:B7\"><formula1>0</formula1></dataValidation></dataValidations>")
	s1.WriteString("<pageMargins left=\"0.7\" right=\"0.7\" top=\"0.75\" bottom=\"0.75\" header=\"0.3\" footer=\"0.3\"/><pageSetup paperSize=\"9\" orientation=\"landscape\"/></worksheet>")
	p.add("xl/worksheets/sheet1.xml", s1.String())

	// Riepilogo (with a chart)
	var s2 strings.Builder
	s2.WriteString(xmlDecl + "<worksheet xmlns=\"" + nsS + "\" xmlns:r=\"" + nsR + "\"><dimension ref=\"A1:B5\"/><sheetViews><sheetView workbookViewId=\"0\"/></sheetViews><sheetFormatPr baseColWidth=\"10\" defaultRowHeight=\"16\"/><cols><col min=\"1\" max=\"1\" width=\"14\" customWidth=\"1\"/></cols><sheetData>")
	fmt.Fprintf(&s2, "<row r=\"1\">%s<c r=\"B1\" s=\"2\"><f>Vendite!D8</f><v>%g</v></c></row>", str("A1", 0, "Totale"), total)
	fmt.Fprintf(&s2, "<row r=\"2\">%s<c r=\"B2\" s=\"2\"><f>AVERAGE(Vendite!D2:D7)</f><v>%g</v></c></row>", str("A2", 0, "Media"), total/6)
	s2.WriteString(fmt.Sprintf("<row r=\"3\">%s<c r=\"B3\" s=\"2\"><f>MAX(Vendite!D2:D7)</f><v>183.75</v></c></row>", str("A3", 0, "Max")))
	s2.WriteString(fmt.Sprintf("<row r=\"4\">%s<c r=\"B4\" s=\"2\"><f>Totale*2</f><v>%g</v></c></row>", str("A4", 0, "Con nome"), total*2))
	s2.WriteString(fmt.Sprintf("<row r=\"5\"><c r=\"A5\" t=\"str\"><f>UPPER(A1)</f><v>TOTALE</v></c>%s</row>", str("B5", 0, "Note, “virgolette” e àèìòù €")))
	s2.WriteString("</sheetData><pageMargins left=\"0.7\" right=\"0.7\" top=\"0.75\" bottom=\"0.75\" header=\"0.3\" footer=\"0.3\"/><drawing r:id=\"rId1\"/></worksheet>")
	p.add("xl/worksheets/sheet2.xml", s2.String())
	p.add("xl/worksheets/_rels/sheet2.xml.rels", rels([3]string{"rId1", rel + "drawing", "../drawings/drawing1.xml"}))
	p.add("xl/drawings/drawing1.xml", xmlDecl+"<xdr:wsDr xmlns:xdr=\"http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing\" xmlns:a=\""+nsA+"\"><xdr:twoCellAnchor><xdr:from><xdr:col>3</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>0</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:from><xdr:to><xdr:col>10</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>15</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:to>"+
		"<xdr:graphicFrame macro=\"\"><xdr:nvGraphicFramePr><xdr:cNvPr id=\"2\" name=\"Grafico 1\"/><xdr:cNvGraphicFramePr/></xdr:nvGraphicFramePr><xdr:xfrm><a:off x=\"0\" y=\"0\"/><a:ext cx=\"0\" cy=\"0\"/></xdr:xfrm><a:graphic><a:graphicData uri=\"http://schemas.openxmlformats.org/drawingml/2006/chart\"><c:chart xmlns:c=\"http://schemas.openxmlformats.org/drawingml/2006/chart\" xmlns:r=\""+nsR+"\" r:id=\"rId1\"/></a:graphicData></a:graphic></xdr:graphicFrame><xdr:clientData/></xdr:twoCellAnchor></xdr:wsDr>")
	p.add("xl/drawings/_rels/drawing1.xml.rels", rels([3]string{"rId1", rel + "chart", "../charts/chart1.xml"}))
	p.add("xl/charts/chart1.xml", xmlDecl+"<c:chartSpace xmlns:c=\"http://schemas.openxmlformats.org/drawingml/2006/chart\" xmlns:a=\""+nsA+"\" xmlns:r=\""+nsR+"\"><c:roundedCorners val=\"0\"/><c:chart><c:autoTitleDeleted val=\"1\"/><c:plotArea><c:layout/><c:barChart><c:barDir val=\"col\"/><c:grouping val=\"clustered\"/><c:varyColors val=\"0\"/>"+
		"<c:ser><c:idx val=\"0\"/><c:order val=\"0\"/><c:tx><c:strRef><c:f>Vendite!$D$1</c:f><c:strCache><c:ptCount val=\"1\"/><c:pt idx=\"0\"><c:v>Totale</c:v></c:pt></c:strCache></c:strRef></c:tx>"+
		"<c:cat><c:strRef><c:f>Vendite!$A$2:$A$7</c:f><c:strCache><c:ptCount val=\"6\"/><c:pt idx=\"0\"><c:v>Articolo 2</c:v></c:pt><c:pt idx=\"1\"><c:v>Articolo 3</c:v></c:pt><c:pt idx=\"2\"><c:v>Articolo 4</c:v></c:pt><c:pt idx=\"3\"><c:v>Articolo 5</c:v></c:pt><c:pt idx=\"4\"><c:v>Articolo 6</c:v></c:pt><c:pt idx=\"5\"><c:v>Articolo 7</c:v></c:pt></c:strCache></c:strRef></c:cat>"+
		"<c:val><c:numRef><c:f>Vendite!$D$2:$D$7</c:f><c:numCache><c:formatCode>General</c:formatCode><c:ptCount val=\"6\"/><c:pt idx=\"0\"><c:v>15</c:v></c:pt><c:pt idx=\"1\"><c:v>33.75</c:v></c:pt><c:pt idx=\"2\"><c:v>60</c:v></c:pt><c:pt idx=\"3\"><c:v>93.75</c:v></c:pt><c:pt idx=\"4\"><c:v>135</c:v></c:pt><c:pt idx=\"5\"><c:v>183.75</c:v></c:pt></c:numCache></c:numRef></c:val></c:ser>"+
		"<c:gapWidth val=\"150\"/><c:axId val=\"111111111\"/><c:axId val=\"222222222\"/></c:barChart>"+
		"<c:catAx><c:axId val=\"111111111\"/><c:scaling><c:orientation val=\"minMax\"/></c:scaling><c:delete val=\"0\"/><c:axPos val=\"b\"/><c:crossAx val=\"222222222\"/><c:crosses val=\"autoZero\"/></c:catAx>"+
		"<c:valAx><c:axId val=\"222222222\"/><c:scaling><c:orientation val=\"minMax\"/></c:scaling><c:delete val=\"0\"/><c:axPos val=\"l\"/><c:majorGridlines/><c:crossAx val=\"111111111\"/><c:crosses val=\"autoZero\"/></c:valAx></c:plotArea><c:plotVisOnly val=\"1\"/></c:chart></c:chartSpace>")

	// Dati: table, shared formula, array formula
	var s3 strings.Builder
	s3.WriteString(xmlDecl + "<worksheet xmlns=\"" + nsS + "\" xmlns:r=\"" + nsR + "\"><dimension ref=\"A1:E51\"/><sheetViews><sheetView workbookViewId=\"0\"/></sheetViews><sheetFormatPr baseColWidth=\"10\" defaultRowHeight=\"16\"/><sheetData>")
	s3.WriteString("<row r=\"1\">" + str("A1", 0, "ID") + str("B1", 0, "Valore") + str("C1", 0, "Doppio") + "<c r=\"E1\"><f t=\"array\" ref=\"E1\">SUM(B2:B51*2)</f><v>85850</v></c></row>")
	for i := 1; i <= 50; i++ {
		r := i + 1
		f := "<f t=\"shared\" ref=\"C2:C51\" si=\"0\">B2*2</f>"
		if i > 1 {
			f = "<f t=\"shared\" si=\"0\"/>"
		}
		fmt.Fprintf(&s3, "<row r=\"%d\"><c r=\"A%d\"><v>%d</v></c><c r=\"B%d\"><v>%d</v></c><c r=\"C%d\">%s<v>%d</v></c></row>", r, r, i, r, i*i, r, f, 2*i*i)
	}
	s3.WriteString("</sheetData><pageMargins left=\"0.7\" right=\"0.7\" top=\"0.75\" bottom=\"0.75\" header=\"0.3\" footer=\"0.3\"/><tableParts count=\"1\"><tablePart r:id=\"rId1\"/></tableParts></worksheet>")
	p.add("xl/worksheets/sheet3.xml", s3.String())
	p.add("xl/worksheets/_rels/sheet3.xml.rels", rels([3]string{"rId1", rel + "table", "../tables/table1.xml"}))
	p.add("xl/tables/table1.xml", xmlDecl+"<table xmlns=\""+nsS+"\" id=\"1\" name=\"Tabella1\" displayName=\"Tabella1\" ref=\"A1:C51\" totalsRowShown=\"0\"><autoFilter ref=\"A1:C51\"/><tableColumns count=\"3\"><tableColumn id=\"1\" name=\"ID\"/><tableColumn id=\"2\" name=\"Valore\"/><tableColumn id=\"3\" name=\"Doppio\"/></tableColumns><tableStyleInfo name=\"TableStyleMedium2\" showFirstColumn=\"0\" showLastColumn=\"0\" showRowStripes=\"1\" showColumnStripes=\"0\"/></table>")

	var cc strings.Builder
	cc.WriteString(xmlDecl + "<calcChain xmlns=\"" + nsS + "\">")
	for i := 2; i <= 7; i++ {
		fmt.Fprintf(&cc, "<c r=\"D%d\" i=\"1\"/>", i)
	}
	cc.WriteString("<c r=\"D8\"/><c r=\"F8\"/><c r=\"D9\"/><c r=\"D10\"/><c r=\"E10\"/><c r=\"B1\" i=\"2\"/><c r=\"B2\"/><c r=\"B3\"/><c r=\"B4\"/><c r=\"A5\"/><c r=\"E1\" i=\"3\"/>")
	for i := 2; i <= 51; i++ {
		fmt.Fprintf(&cc, "<c r=\"C%d\"/>", i)
	}
	cc.WriteString("</calcChain>")
	p.add("xl/calcChain.xml", cc.String())
	p.write(out + "/sample.xlsx")
}
