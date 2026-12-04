package cad

import (
	"encoding/binary"
	"strings"
	"testing"

	"clarae/apps/desktop/internal/office/cad/dxf"
)

// checkAC1032 verifies the structure AutoCAD needs of an AC1032 file (see upgrade.go): unique
// handles, owners that resolve, tables with their counts, the mandatory records and objects.
func checkAC1032(t *testing.T, text string) *dxf.File {
	t.Helper()
	f, err := dxf.Parse(text, dxf.Limits{})
	if err != nil {
		t.Fatalf("the output does not parse: %v", err)
	}
	if f.Version() != "AC1032" {
		t.Fatalf("version %s", f.Version())
	}
	var names []string
	for _, s := range f.Sections {
		names = append(names, s.Name)
	}
	if got := strings.Join(names, ","); !strings.HasPrefix(got, "HEADER,CLASSES,TABLES,BLOCKS,ENTITIES,OBJECTS") {
		t.Fatalf("sections %s", got)
	}
	handles := map[string]string{} // handle -> type
	var refs []string
	var visit func(o *dxf.Object, section string)
	visit = func(o *dxf.Object, section string) {
		if h := o.Handle(); h != "" {
			if _, dup := handles[h]; dup {
				t.Errorf("duplicate handle %s", h)
			}
			handles[h] = o.Type()
		} else if section != "HEADER" && section != "CLASSES" && o.Type() != "ENDTAB" && o.Type() != "" {
			t.Errorf("%s in %s has no handle", o.Type(), section)
		}
		for _, p := range o.Pairs {
			switch p.Code {
			case 330, 340, 350:
				if p.Value != "0" {
					refs = append(refs, p.Value)
				}
			}
		}
		for i := range o.Sub {
			visit(&o.Sub[i], section)
		}
	}
	for _, s := range f.Sections {
		if s.Name == "HEADER" {
			continue
		}
		for i := range s.Objects {
			visit(&s.Objects[i], s.Name)
		}
	}
	for _, r := range refs {
		if _, ok := handles[r]; !ok {
			t.Errorf("reference to the unknown handle %s", r)
		}
	}
	seed, _ := f.HeaderString("$HANDSEED")
	if seed == "" {
		t.Error("no $HANDSEED")
	}
	// tables
	tables := map[string]int{}
	entries := map[string][]string{}
	cur, curH, count := "", "", 0
	for _, o := range f.Section("TABLES").Objects {
		switch o.Type() {
		case "TABLE":
			cur, curH, count = o.Str(2, ""), o.Handle(), 0
			tables[cur] = o.Int(70, -1)
		case "ENDTAB":
			if tables[cur] != count {
				t.Errorf("table %s counts %d, has %d", cur, tables[cur], count)
			}
		default:
			count++
			entries[cur] = append(entries[cur], strings.ToUpper(o.Str(2, "")))
			if o.Str(330, "") != curH {
				t.Errorf("%s record %s is owned by %s, not by its table %s", cur, o.Str(2, ""), o.Str(330, ""), curH)
			}
			var marks []string
			for _, p := range o.Pairs {
				if p.Code == 100 {
					marks = append(marks, p.Value)
				}
			}
			if len(marks) < 2 || marks[0] != "AcDbSymbolTableRecord" {
				t.Errorf("%s record %s markers %v", cur, o.Str(2, ""), marks)
			}
		}
	}
	for table, want := range map[string][]string{"LTYPE": {"BYBLOCK", "BYLAYER", "CONTINUOUS"}, "LAYER": {"0"}, "STYLE": {"STANDARD"}, "APPID": {"ACAD"},
		"DIMSTYLE": {"STANDARD"}, "BLOCK_RECORD": {"*MODEL_SPACE", "*PAPER_SPACE"}} {
		for _, w := range want {
			found := false
			for _, e := range entries[table] {
				if e == w {
					found = true
				}
			}
			if !found {
				t.Errorf("table %s lacks %s", table, w)
			}
		}
	}
	records := map[string]bool{}
	for h, typ := range handles {
		if typ == "BLOCK_RECORD" {
			records[h] = true
		}
	}
	for _, o := range f.Section("ENTITIES").Objects {
		if !records[o.Str(330, "")] {
			t.Errorf("entity %s %s has the owner %q", o.Type(), o.Handle(), o.Str(330, ""))
		}
		if _, ok := o.Get(100); !ok || o.Pairs[3].Value != "AcDbEntity" {
			t.Errorf("entity %s lacks AcDbEntity: %v", o.Type(), o.Pairs[:min(5, len(o.Pairs))])
		}
	}
	// blocks come in BLOCK / ENDBLK pairs of the same record
	open := ""
	for _, o := range f.Section("BLOCKS").Objects {
		switch o.Type() {
		case "BLOCK":
			if open != "" {
				t.Error("nested BLOCK")
			}
			open = o.Str(330, "")
			if !records[open] {
				t.Errorf("BLOCK %s has no record", o.Str(2, ""))
			}
		case "ENDBLK":
			if open == "" || o.Str(330, "") != open {
				t.Error("ENDBLK does not close its BLOCK")
			}
			open = ""
		default:
			if open == "" || o.Str(330, "") != open {
				t.Errorf("block entity %s owned by %s, inside %s", o.Type(), o.Str(330, ""), open)
			}
		}
	}
	// OBJECTS: the root dictionary first, naming the dictionaries
	obj := f.Section("OBJECTS").Objects
	if len(obj) == 0 || obj[0].Type() != "DICTIONARY" || obj[0].Str(330, "") != "0" {
		t.Fatal("the root dictionary must come first")
	}
	var keys []string
	for i, p := range obj[0].Pairs {
		if p.Code == 3 {
			keys = append(keys, p.Value)
			if obj[0].Pairs[i+1].Code != 350 {
				t.Error("dictionary entry without a handle")
			}
		}
	}
	for _, k := range []string{"ACAD_GROUP", "ACAD_LAYOUT", "ACAD_MLINESTYLE", "ACAD_PLOTSTYLENAME"} {
		found := false
		for _, kk := range keys {
			found = found || kk == k
		}
		if !found {
			t.Errorf("root dictionary lacks %s", k)
		}
	}
	layouts := 0
	for _, o := range obj {
		if o.Type() == "LAYOUT" {
			layouts++
			if !records[o.Pairs[len(o.Pairs)-1].Value] {
				t.Error("layout without its block record")
			}
		}
	}
	if layouts != 2 {
		t.Errorf("%d layouts", layouts)
	}
	return f
}

func countTypes(f *dxf.File, section string) map[string]int {
	m := map[string]int{}
	for _, o := range f.Section(section).Objects {
		m[o.Type()]++
	}
	return m
}

func TestNewDrawing(t *testing.T) {
	d := New()
	in, _ := d.Info()
	if in.ReadOnly || in.Version != "AC1032" || in.WriteVersion != "AC1032" || in.Units != 4 || len(in.Layers) != 1 || in.Entities != 0 {
		t.Fatalf("%+v", in)
	}
	if len(in.Linetypes) < 9 {
		t.Fatalf("linetypes %v", in.Linetypes)
	}
	if !in.Dirty {
		t.Fatal("a new drawing has no source file: it is always written")
	}
	text, err := d.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	f := checkAC1032(t, text)
	if len(f.Section("ENTITIES").Objects) != 0 {
		t.Fatal("empty")
	}
	apply(t, d,
		Op{Op: "add", Type: "line", Pts: []float64{0, 0, 100, 50}},
		Op{Op: "add", Type: "circle", Pts: []float64{50, 25, 10}},
		Op{Op: "add", Type: "arc", Pts: []float64{0, 0, 20, 10, 80}},
		Op{Op: "add", Type: "polyline", Pts: []float64{0, 0, 10, 0, 10, 10}, Bulges: []float64{0.5}, Closed: true},
		Op{Op: "add", Type: "rect", Pts: []float64{0, 0, 5, 5}},
		Op{Op: "add", Type: "text", Pts: []float64{1, 1}, Text: "caff\xc3\xa8", Height: 2},
		Op{Op: "layer", Layer: &LayerOp{Action: "new", Name: "ASSI", Color: 1}},
		Op{Op: "setProps", IDs: []string{"1"}, Props: &Props{Layer: ptr("ASSI")}},
	)
	if _, err := d.Apply([]Op{{Op: "layer", Layer: &LayerOp{Action: "new", Name: "ASSI"}}}); err == nil {
		t.Fatal("duplicate layer")
	}
	text, err = d.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	f = checkAC1032(t, text)
	got := countTypes(f, "ENTITIES")
	if got["LINE"] != 1 || got["CIRCLE"] != 1 || got["ARC"] != 1 || got["LWPOLYLINE"] != 2 || got["TEXT"] != 1 {
		t.Fatalf("%v", got)
	}
	if !strings.Contains(text, "caff\xc3\xa8") || !strings.Contains(text, "ASSI") {
		t.Fatal("text or layer lost")
	}
	d2, err := OpenText(text)
	if err != nil {
		t.Fatal(err)
	}
	in2, _ := d2.Info()
	if in2.Entities != 6 || len(in2.Layers) != 2 || in2.Dirty {
		t.Fatalf("%+v", in2)
	}
	// no handle is reused after a reopen
	p := apply(t, d2, Op{Op: "add", Type: "line", Pts: []float64{0, 0, 1, 1}})
	for h := range d.ents {
		if h == p.Added[0] {
			t.Fatalf("handle %s reused", h)
		}
	}
	text2, _ := d2.Serialize()
	checkAC1032(t, text2)
}

func TestUpgradeR12(t *testing.T) {
	d := open(t, "r12.dxf")
	in, _ := d.Info()
	if in.ReadOnly || in.Version != "AC1009" || in.WriteVersion != "AC1032" || in.Entities != 5 || len(in.Layers) != 2 {
		t.Fatalf("%+v", in)
	}
	res, _ := d.QueryViewport(bigView())
	m := byID(res.Primitives)
	kinds := map[string]bool{}
	for _, ps := range m {
		for _, p := range ps {
			kinds[p.Kind] = true
		}
	}
	for _, k := range []string{KindLine, KindArc, KindText, KindPolyline} {
		if !kinds[k] {
			t.Errorf("no %s primitive: %v", k, kinds)
		}
	}
	apply(t, d, Op{Op: "add", Type: "line", Pts: []float64{0, 0, 3, 3}})
	text, err := d.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	f := checkAC1032(t, text)
	got := countTypes(f, "ENTITIES")
	if got["LINE"] != 2 || got["ARC"] != 1 || got["TEXT"] != 1 || got["INSERT"] != 1 || got["POLYLINE"] != 1 {
		t.Fatalf("%v", got)
	}
	poly := f.Section("ENTITIES").Objects[4]
	if poly.Type() != "POLYLINE" || len(poly.Sub) != 4 || poly.Sub[3].Type() != "SEQEND" || poly.Sub[0].Type() != "VERTEX" {
		t.Fatalf("%+v", poly)
	}
	if !strings.Contains(text, "AcDb2dPolyline") || !strings.Contains(text, "AcDb2dVertex") || !strings.Contains(text, "AcDbBlockReference") {
		t.Fatal("subclass markers")
	}
	// the block, the layer and the style came across
	if countTypes(f, "BLOCKS")["BLOCK"] != 3 { // *Model_Space, *Paper_Space, SQ
		t.Fatalf("blocks %v", countTypes(f, "BLOCKS"))
	}
	d2, err := OpenText(text)
	if err != nil {
		t.Fatal(err)
	}
	if in2, _ := d2.Info(); in2.Entities != 6 || in2.ReadOnly || in2.Version != "AC1032" || d2.layerFor("PLAN") == nil {
		t.Fatalf("%+v", in2)
	}
	r2, _ := d2.QueryViewport(bigView())
	if len(r2.Primitives) != len(res.Primitives)+1 {
		t.Fatalf("the upgraded drawing draws %d primitives, the original %d", len(r2.Primitives), len(res.Primitives))
	}
}

func TestUpgradeRefusesWhatItCannotConvert(t *testing.T) {
	d := open(t, "r12_shape.dxf")
	in, _ := d.Info()
	if !in.ReadOnly || in.ReasonCode != ReasonLegacy || !strings.Contains(in.Reason, "SHAPE") {
		t.Fatalf("%+v", in)
	}
	if _, err := d.Apply([]Op{{Op: "erase", IDs: []string{"1"}}}); err == nil {
		t.Fatal("read-only")
	}
	res, err := d.QueryViewport(bigView())
	if err != nil || len(res.Primitives) == 0 {
		t.Fatal("a read-only drawing is still drawn")
	}
	got, err := d.Serialize()
	if err != nil || got != sample(t, "r12_shape.dxf") {
		t.Fatal("a pristine read-only drawing serializes to its source")
	}
}

func TestOpenBytesCodePageAndBinary(t *testing.T) {
	src := strings.Replace(sample(t, "r12.dxf"), "R12 text", "caff\xe8", 1)
	src = strings.Replace(src, "$ACADVER\n  1\nAC1009", "$ACADVER\n  1\nAC1009\n  9\n$DWGCODEPAGE\n  3\nANSI_1252", 1)
	d, err := OpenBytes([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if in, _ := d.Info(); in.ReadOnly {
		t.Fatalf("%+v", in)
	}
	res, _ := d.QueryViewport(bigView())
	found := false
	for _, p := range res.Primitives {
		if p.Kind == KindText && p.Text == "caff\xc3\xa8" {
			found = true
		}
	}
	if !found {
		t.Fatal("the code page was not applied")
	}
	// the engine takes the same bytes as text: the high byte is no valid UTF-8, nothing to claim
	apply(t, d, Op{Op: "add", Type: "line", Pts: []float64{0, 0, 1, 1}})
	out, err := d.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	checkAC1032(t, out)
	if !strings.Contains(out, "caff\xc3\xa8") {
		t.Fatal("the upgraded file is UTF-8")
	}
	// binary
	bin := dxfBinary()
	bd, err := OpenBytes(bin)
	if err != nil {
		t.Fatal(err)
	}
	in, _ := bd.Info()
	if !in.ReadOnly || in.ReasonCode != ReasonBinary {
		t.Fatalf("%+v", in)
	}
	r, _ := bd.QueryViewport(bigView())
	if len(r.Primitives) != 1 || r.Primitives[0].Kind != KindLine {
		t.Fatalf("%+v", r.Primitives)
	}
	if _, err := bd.Serialize(); err == nil {
		t.Fatal("a binary DXF is never written")
	}
}

func dxfBinary() []byte {
	b := []byte("AutoCAD Binary DXF\r\n\x1a\x00")
	s := func(code uint16, v string) {
		b = binary.LittleEndian.AppendUint16(b, code)
		b = append(b, v...)
		b = append(b, 0)
	}
	f := func(code uint16, v float64) {
		b = binary.LittleEndian.AppendUint16(b, code)
		b = binary.LittleEndian.AppendUint64(b, mathFloat64bits(v))
	}
	s(0, "SECTION")
	s(2, "HEADER")
	s(9, "$ACADVER")
	s(1, "AC1009")
	s(0, "ENDSEC")
	s(0, "SECTION")
	s(2, "ENTITIES")
	s(0, "LINE")
	s(8, "0")
	f(10, 0)
	f(20, 0)
	f(11, 5)
	f(21, 5)
	s(0, "ENDSEC")
	s(0, "EOF")
	return b
}
