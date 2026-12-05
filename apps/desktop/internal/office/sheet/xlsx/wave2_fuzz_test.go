package xlsx

import "testing"

func FuzzParseValidations(f *testing.F) {
	f.Add([]byte(`<dataValidations count="1"><dataValidation type="list" allowBlank="1" sqref="A1:A3 C1"><formula1>"a,b"</formula1></dataValidation></dataValidations>`))
	f.Add([]byte(`<dataValidations><dataValidation type="whole" operator="between" sqref="A1"><formula1>1</formula1><formula2>2</formula2></dataValidation>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		vs, _ := parseValidations(data)
		for _, v := range vs {
			_ = v.xml()
		}
	})
}

func FuzzParseCFBlock(f *testing.F) {
	f.Add([]byte(`<conditionalFormatting sqref="A1:A9"><cfRule type="cellIs" dxfId="0" priority="1" operator="greaterThan"><formula>5</formula></cfRule></conditionalFormatting>`))
	f.Add([]byte(`<conditionalFormatting sqref="B1:B9"><cfRule type="dataBar" priority="2"><dataBar><cfvo type="min"/><cfvo type="max"/><color rgb="FF638EC6"/></dataBar><extLst><ext uri="{x}"><x14:id xmlns:x14="u">{1}</x14:id></ext></extLst></cfRule></conditionalFormatting>`))
	f.Add([]byte(`<conditionalFormatting sqref="C1"><cfRule type="iconSet" priority="3"><iconSet iconSet="3Arrows"><cfvo type="percent" val="0"/><cfvo type="percent" val="33"/><cfvo type="percent" val="67"/></iconSet></cfRule></conditionalFormatting>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		if b, err := parseCFBlock(data); err == nil {
			_ = b.xml()
		}
	})
}

func FuzzParseComments(f *testing.F) {
	f.Add([]byte(`<comments><authors><author>A</author></authors><commentList><comment ref="A1" authorId="0"><text><r><rPr><b/></rPr><t>A:</t></r><r><t>x</t></r></text></comment></commentList></comments>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		ns, err := parseComments(data)
		if err != nil {
			return
		}
		for _, n := range ns {
			_ = n.commentXML(0)
		}
	})
}

func FuzzParseVMLAndThreads(f *testing.F) {
	f.Add([]byte(`<xml><v:shape id="_x0000_s1025"><x:ClientData ObjectType="Note"><x:Anchor>1, 15, 0, 2, 3, 15, 3, 16</x:Anchor><x:Row>0</x:Row><x:Column>0</x:Column></x:ClientData></v:shape></xml>`))
	f.Add([]byte(`<ThreadedComments><threadedComment ref="A1" id="{1}" personId="{p}"><text>x</text></threadedComment></ThreadedComments>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		d := parseVML(data)
		for i, sh := range d.shapes {
			_ = moveShape(sh.raw, Note{Row: i + 1, Col: 2}, max(sh.row, 0), max(sh.col, 0))
			_ = setShapeVisible(sh.raw, i%2 == 0)
		}
		_ = (&Workbook{}).parseThreads(data)
	})
}
