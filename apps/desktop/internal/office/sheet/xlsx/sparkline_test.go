package xlsx

import "testing"

func FuzzSparklines(f *testing.F) {
	f.Add([]byte(`<extLst><ext><x14:sparklineGroups xmlns:x14="u" xmlns:xm="v"><x14:sparklineGroup type="column" manualMax="3"><x14:colorSeries rgb="FF000000"/><x14:sparklines><x14:sparkline><xm:f>A1:B1</xm:f><xm:sqref>C1</xm:sqref></x14:sparkline></x14:sparklines></x14:sparklineGroup></x14:sparklineGroups></ext></extLst>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		s := &Sheet{doc: &rawDoc{children: []*rawChild{{name: "extLst", raw: data}}}}
		groups, _ := s.SparklineGroups()
		for _, g := range groups {
			if len(g.Sparklines) > MaxSparklines {
				t.Fatal("limit")
			}
		}
	})
}

func TestSparklineLimit(t *testing.T) {
	raw := []byte(`<extLst><ext><x14:sparklineGroups xmlns:x14="u" xmlns:xm="v"><x14:sparklineGroup>`)
	for i := 0; i < MaxSparklines+5; i++ {
		raw = append(raw, `<x14:sparkline><xm:f>A1</xm:f><xm:sqref>B2</xm:sqref></x14:sparkline>`...)
	}
	raw = append(raw, `</x14:sparklineGroup></x14:sparklineGroups></ext></extLst>`...)
	s := &Sheet{doc: &rawDoc{children: []*rawChild{{name: "extLst", raw: raw}}}}
	groups, skipped := s.SparklineGroups()
	if len(groups) != 1 || len(groups[0].Sparklines) != MaxSparklines || skipped != 5 {
		t.Fatalf("%d %d", len(groups[0].Sparklines), skipped)
	}
}
