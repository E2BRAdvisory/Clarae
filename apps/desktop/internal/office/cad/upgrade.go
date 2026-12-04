package cad

import (
	"fmt"
	"strings"

	"clarae/apps/desktop/internal/office/cad/dxf"
)

// This file builds AC1032 documents: the skeleton of a new drawing, and the upgrade of the
// pre-R13 files (AC1009 and older), which have no handles, no subclass markers, no BLOCK_RECORD
// table and no OBJECTS section. ADR-0078 §1 writes both as AC1032.
//
// What AutoCAD needs of an AC1032 file, as far as this engine knows (it is the structure ezdxf
// writes for a minimal R2018 document; no AutoCAD is available to this project's tests, so the
// check is structural, see upgrade_test.go):
//   - HEADER with $ACADVER, $HANDSEED, and the usual variables;
//   - TABLES VPORT (*Active), LTYPE (ByBlock, ByLayer, Continuous), LAYER (0), STYLE (Standard),
//     VIEW, UCS, APPID (ACAD), DIMSTYLE (Standard), BLOCK_RECORD (*Model_Space, *Paper_Space), each
//     table with a handle and 330 = 0, each record with a handle, 330 = its table and its two
//     subclass markers;
//   - BLOCKS with *Model_Space and *Paper_Space (BLOCK/ENDBLK carrying the handle of their record);
//   - every entity with a handle, 330 = the block record that owns it and the AcDbEntity marker;
//   - OBJECTS: the root dictionary with ACAD_GROUP, ACAD_LAYOUT, ACAD_MLINESTYLE and
//     ACAD_PLOTSTYLENAME, the Model and Layout1 LAYOUT objects tied to the block records.

type skeletonOptions struct {
	Units int
}

// asm assembles the file.
type asm struct {
	next uint64
}

func (a *asm) h() string {
	if a.next == 0 {
		a.next = 1
	}
	s := strings.ToUpper(fmt.Sprintf("%X", a.next))
	a.next++
	return s
}

type inBlock struct {
	begin, end dxf.Object
	ents       []dxf.Object
}

type assembleIn struct {
	header                                  []dxf.Object
	units                                   int
	layers, ltypes, styles, appids, dimstyl []dxf.Object
	blocks                                  []inBlock
	ents                                    []dxf.Object
}

func pr(code int, v string) dxf.Pair { return dxf.Pair{Code: code, Value: v} }

func obj(ps ...dxf.Pair) dxf.Object { return dxf.Object{Pairs: ps} }

func newSkeleton(o skeletonOptions) *dxf.File {
	return assemble(assembleIn{units: o.Units})
}

// stdLinetypes are the ISO/acadiso patterns offered in a new drawing (millimetres).
var stdLinetypes = []struct {
	name, desc string
	els        []float64
}{
	{"DASHED", "Dashed __ __ __ __ __ __ __ __ __ __ __ __ __ _", []float64{12.7, -6.35}},
	{"HIDDEN", "Hidden __ __ __ __ __ __ __ __ __ __ __ __ __ __", []float64{6.35, -3.175}},
	{"CENTER", "Center ____ _ ____ _ ____ _ ____ _ ____ _ ____", []float64{31.75, -6.35, 6.35, -6.35}},
	{"DASHDOT", "Dash dot __ . __ . __ . __ . __ . __ . __ . __", []float64{12.7, -6.35, 0, -6.35}},
	{"DOT", "Dot . . . . . . . . . . . . . . . . . . . . . . . .", []float64{0, -6.35}},
	{"PHANTOM", "Phantom ______  __  __  ______  __  __  ______", []float64{31.75, -6.35, 6.35, -6.35, 6.35, -6.35}},
}

func assemble(in assembleIn) *dxf.File {
	a := &asm{}
	zero := "0"
	tblH := map[string]string{}
	for _, t := range []string{"VPORT", "LTYPE", "LAYER", "STYLE", "VIEW", "UCS", "APPID", "DIMSTYLE", "BLOCK_RECORD"} {
		tblH[t] = a.h()
	}

	var tables []dxf.Object
	tableObj := func(name string, entries []dxf.Object, extra ...dxf.Pair) {
		hd := []dxf.Pair{pr(0, "TABLE"), pr(2, name), pr(5, tblH[name]), pr(330, zero), pr(100, "AcDbSymbolTable"), pr(70, fmt.Sprint(len(entries)))}
		hd = append(hd, extra...)
		tables = append(tables, obj(hd...))
		tables = append(tables, entries...)
		tables = append(tables, obj(pr(0, "ENDTAB")))
	}

	// VPORT
	vp := retag(obj(pr(0, "VPORT"), pr(2, "*Active"), pr(70, "0"), pr(10, "0"), pr(20, "0"), pr(11, "1"), pr(21, "1"),
		pr(12, "0"), pr(22, "0"), pr(13, "0"), pr(23, "0"), pr(14, "10"), pr(24, "10"), pr(15, "0"), pr(25, "0"),
		pr(16, "0"), pr(26, "0"), pr(36, "1"), pr(17, "0"), pr(27, "0"), pr(37, "0"), pr(40, "100"), pr(41, "1.5"),
		pr(42, "50"), pr(43, "0"), pr(44, "0"), pr(50, "0"), pr(51, "0"), pr(71, "0"), pr(72, "100"), pr(73, "1"),
		pr(74, "3"), pr(75, "0"), pr(76, "0"), pr(77, "0"), pr(78, "0")), a.h(), tblH["VPORT"], false, "AcDbViewportTableRecord")
	tableObj("VPORT", []dxf.Object{vp})

	// LTYPE
	lts := []dxf.Object{
		retag(obj(pr(0, "LTYPE"), pr(2, "ByBlock"), pr(70, "0"), pr(3, ""), pr(72, "65"), pr(73, "0"), pr(40, "0")), a.h(), tblH["LTYPE"], false, "AcDbLinetypeTableRecord"),
		retag(obj(pr(0, "LTYPE"), pr(2, "ByLayer"), pr(70, "0"), pr(3, ""), pr(72, "65"), pr(73, "0"), pr(40, "0")), a.h(), tblH["LTYPE"], false, "AcDbLinetypeTableRecord"),
		retag(obj(pr(0, "LTYPE"), pr(2, "Continuous"), pr(70, "0"), pr(3, "Solid line"), pr(72, "65"), pr(73, "0"), pr(40, "0")), a.h(), tblH["LTYPE"], false, "AcDbLinetypeTableRecord"),
	}
	have := map[string]bool{"BYBLOCK": true, "BYLAYER": true, "CONTINUOUS": true}
	for _, o := range in.ltypes {
		n := strings.ToUpper(o.Str(2, ""))
		if have[n] || n == "" {
			continue
		}
		have[n] = true
		lts = append(lts, ltypeRecord(o, a.h(), tblH["LTYPE"]))
	}
	if len(in.ltypes) == 0 {
		for _, s := range stdLinetypes {
			total := 0.0
			ps := []dxf.Pair{pr(0, "LTYPE"), pr(2, s.name), pr(70, "0"), pr(3, s.desc), pr(72, "65"), pr(73, fmt.Sprint(len(s.els)))}
			for _, e := range s.els {
				if e < 0 {
					total -= e
				} else {
					total += e
				}
			}
			ps = append(ps, pr(40, dxf.FormatFloat(total)))
			for _, e := range s.els {
				ps = append(ps, pr(49, dxf.FormatFloat(e)), pr(74, "0"))
			}
			lts = append(lts, retag(obj(ps...), a.h(), tblH["LTYPE"], false, "AcDbLinetypeTableRecord"))
		}
	}
	tableObj("LTYPE", lts)

	// LAYER
	lay := []dxf.Object{}
	haveLayer0 := false
	for _, o := range in.layers {
		if o.Str(2, "") == "0" {
			haveLayer0 = true
		}
		lay = append(lay, retag(o, a.h(), tblH["LAYER"], false, "AcDbLayerTableRecord"))
	}
	if !haveLayer0 {
		lay = append([]dxf.Object{retag(obj(pr(0, "LAYER"), pr(2, "0"), pr(70, "0"), pr(62, "7"), pr(6, "Continuous")), a.h(), tblH["LAYER"], false, "AcDbLayerTableRecord")}, lay...)
	}
	tableObj("LAYER", lay)

	// STYLE
	var sty []dxf.Object
	haveStd := false
	for _, o := range in.styles {
		if strings.EqualFold(o.Str(2, ""), "Standard") {
			haveStd = true
		}
		sty = append(sty, retag(o, a.h(), tblH["STYLE"], false, "AcDbTextStyleTableRecord"))
	}
	if !haveStd {
		sty = append([]dxf.Object{retag(obj(pr(0, "STYLE"), pr(2, "Standard"), pr(70, "0"), pr(40, "0"), pr(41, "1"), pr(50, "0"),
			pr(71, "0"), pr(42, "2.5"), pr(3, "txt"), pr(4, "")), a.h(), tblH["STYLE"], false, "AcDbTextStyleTableRecord")}, sty...)
	}
	tableObj("STYLE", sty)
	tableObj("VIEW", nil)
	tableObj("UCS", nil)

	// APPID
	var apps []dxf.Object
	haveACAD := false
	for _, o := range in.appids {
		if strings.EqualFold(o.Str(2, ""), "ACAD") {
			haveACAD = true
		}
		apps = append(apps, retag(o, a.h(), tblH["APPID"], false, "AcDbRegAppTableRecord"))
	}
	if !haveACAD {
		apps = append([]dxf.Object{retag(obj(pr(0, "APPID"), pr(2, "ACAD"), pr(70, "0")), a.h(), tblH["APPID"], false, "AcDbRegAppTableRecord")}, apps...)
	}
	tableObj("APPID", apps)

	// DIMSTYLE
	var dims []dxf.Object
	haveDim := false
	for _, o := range in.dimstyl {
		if strings.EqualFold(o.Str(2, ""), "Standard") {
			haveDim = true
		}
		dims = append(dims, retag(o, a.h(), tblH["DIMSTYLE"], true, "AcDbDimStyleTableRecord"))
	}
	if !haveDim {
		dims = append([]dxf.Object{retag(obj(pr(0, "DIMSTYLE"), pr(2, "Standard"), pr(70, "0")), a.h(), tblH["DIMSTYLE"], true, "AcDbDimStyleTableRecord")}, dims...)
	}
	tableObj("DIMSTYLE", dims, pr(100, "AcDbDimStyleTable"), pr(71, "1"))

	// BLOCK_RECORD and BLOCKS
	modelBR, paperBR := a.h(), a.h()
	layoutDict := a.h()
	layoutModel, layoutPaper := a.h(), a.h()
	brRec := func(h, name, layout string) dxf.Object {
		return obj(pr(0, "BLOCK_RECORD"), pr(5, h), pr(330, tblH["BLOCK_RECORD"]), pr(100, "AcDbSymbolTableRecord"), pr(100, "AcDbBlockTableRecord"),
			pr(2, name), pr(340, layout), pr(70, "0"), pr(280, "1"), pr(281, "0"))
	}
	brs := []dxf.Object{brRec(modelBR, "*Model_Space", layoutModel), brRec(paperBR, "*Paper_Space", layoutPaper)}
	var blocks []dxf.Object
	blockPair := func(br, name string, paper bool) {
		b := []dxf.Pair{pr(0, "BLOCK"), pr(5, a.h()), pr(330, br), pr(100, "AcDbEntity")}
		e := []dxf.Pair{pr(0, "ENDBLK"), pr(5, a.h()), pr(330, br), pr(100, "AcDbEntity")}
		if paper {
			b = append(b, pr(67, "1"))
			e = append(e, pr(67, "1"))
		}
		b = append(b, pr(8, "0"), pr(100, "AcDbBlockBegin"), pr(2, name), pr(70, "0"), pr(10, "0"), pr(20, "0"), pr(30, "0"), pr(3, name), pr(1, ""))
		e = append(e, pr(8, "0"), pr(100, "AcDbBlockEnd"))
		blocks = append(blocks, obj(b...), obj(e...))
	}
	blockPair(modelBR, "*Model_Space", false)
	blockPair(paperBR, "*Paper_Space", true)
	for _, ib := range in.blocks {
		name := ib.begin.Str(2, "")
		br := a.h()
		brs = append(brs, brRec(br, name, "0"))
		bb := modernBlockBegin(ib.begin, a.h(), br)
		blocks = append(blocks, bb)
		for _, e := range ib.ents {
			blocks = append(blocks, modernEntityObjs(e, br, a)...)
		}
		blocks = append(blocks, obj(pr(0, "ENDBLK"), pr(5, a.h()), pr(330, br), pr(100, "AcDbEntity"), pr(8, ib.end.Str(8, "0")), pr(100, "AcDbBlockEnd")))
	}
	tableObj("BLOCK_RECORD", brs)

	var ents []dxf.Object
	for _, e := range in.ents {
		ents = append(ents, modernEntityObjs(e, modelBR, a)...)
	}

	// OBJECTS
	root, groupD, mlD, psD, mlS, ph := a.h(), a.h(), a.h(), a.h(), a.h(), a.h()
	dict := func(h, owner string, extra ...dxf.Pair) dxf.Object {
		ps := []dxf.Pair{pr(0, "DICTIONARY"), pr(5, h), pr(330, owner), pr(100, "AcDbDictionary"), pr(281, "1")}
		return obj(append(ps, extra...)...)
	}
	layoutObj := func(h, name string, tab string, br string, paper bool) dxf.Object {
		flags := "688"
		if paper {
			flags = "1712"
		}
		return obj(pr(0, "LAYOUT"), pr(5, h), pr(330, layoutDict), pr(100, "AcDbPlotSettings"), pr(1, ""), pr(2, "none_device"), pr(4, ""), pr(6, ""),
			pr(40, "0"), pr(41, "0"), pr(42, "0"), pr(43, "0"), pr(44, "0"), pr(45, "0"), pr(46, "0"), pr(47, "0"), pr(48, "0"), pr(49, "0"),
			pr(140, "0"), pr(141, "0"), pr(142, "1"), pr(143, "1"), pr(70, flags), pr(72, "0"), pr(73, "0"), pr(74, "5"), pr(7, ""), pr(75, "16"),
			pr(147, "1"), pr(148, "0"), pr(149, "0"),
			pr(100, "AcDbLayout"), pr(1, name), pr(70, "1"), pr(71, tab), pr(10, "0"), pr(20, "0"), pr(11, "420"), pr(21, "297"),
			pr(12, "0"), pr(22, "0"), pr(32, "0"), pr(14, "0"), pr(24, "0"), pr(34, "0"), pr(15, "0"), pr(25, "0"), pr(35, "0"),
			pr(146, "0"), pr(13, "0"), pr(23, "0"), pr(33, "0"), pr(16, "1"), pr(26, "0"), pr(36, "0"), pr(17, "0"), pr(27, "1"), pr(37, "0"),
			pr(76, "0"), pr(330, br))
	}
	objs := []dxf.Object{
		dict(root, "0", pr(3, "ACAD_GROUP"), pr(350, groupD), pr(3, "ACAD_LAYOUT"), pr(350, layoutDict), pr(3, "ACAD_MLINESTYLE"), pr(350, mlD), pr(3, "ACAD_PLOTSTYLENAME"), pr(350, psD)),
		dict(groupD, root),
		dict(layoutDict, root, pr(3, "Layout1"), pr(350, layoutPaper), pr(3, "Model"), pr(350, layoutModel)),
		layoutObj(layoutModel, "Model", "0", modelBR, false),
		layoutObj(layoutPaper, "Layout1", "1", paperBR, true),
		dict(mlD, root, pr(3, "Standard"), pr(350, mlS)),
		obj(pr(0, "MLINESTYLE"), pr(5, mlS), pr(330, mlD), pr(100, "AcDbMlineStyle"), pr(2, "Standard"), pr(70, "0"), pr(3, ""), pr(62, "256"),
			pr(51, "90"), pr(52, "90"), pr(71, "2"), pr(49, "0.5"), pr(62, "256"), pr(6, "BYLAYER"), pr(49, "-0.5"), pr(62, "256"), pr(6, "BYLAYER")),
		obj(pr(0, "ACDBDICTIONARYWDFLT"), pr(5, psD), pr(330, root), pr(100, "AcDbDictionary"), pr(281, "1"), pr(3, "Normal"), pr(350, ph), pr(100, "AcDbDictionaryWithDefault"), pr(340, ph)),
		obj(pr(0, "ACDBPLACEHOLDER"), pr(5, ph), pr(330, psD)),
	}

	// HEADER
	units := in.units
	hv := func(name string, ps ...dxf.Pair) dxf.Object { return obj(append([]dxf.Pair{pr(9, name)}, ps...)...) }
	hdr := []dxf.Object{hv("$ACADVER", pr(1, "AC1032"))}
	skip := map[string]bool{"$ACADVER": true, "$HANDSEED": true}
	seen := map[string]bool{}
	for _, o := range in.header {
		if skip[o.Type()] {
			continue
		}
		seen[o.Type()] = true
		hdr = append(hdr, o)
	}
	def := func(name string, ps ...dxf.Pair) {
		if !seen[name] {
			hdr = append(hdr, hv(name, ps...))
		}
	}
	def("$DWGCODEPAGE", pr(3, "ANSI_1252"))
	def("$INSBASE", pr(10, "0"), pr(20, "0"), pr(30, "0"))
	def("$EXTMIN", pr(10, "1E+20"), pr(20, "1E+20"), pr(30, "1E+20"))
	def("$EXTMAX", pr(10, "-1E+20"), pr(20, "-1E+20"), pr(30, "-1E+20"))
	def("$LIMMIN", pr(10, "0"), pr(20, "0"))
	def("$LIMMAX", pr(10, "420"), pr(20, "297"))
	def("$LTSCALE", pr(40, "1"))
	def("$TEXTSTYLE", pr(7, "Standard"))
	def("$CLAYER", pr(8, "0"))
	def("$CELTYPE", pr(6, "ByLayer"))
	def("$CECOLOR", pr(62, "256"))
	def("$INSUNITS", pr(70, fmt.Sprint(units)))
	def("$MEASUREMENT", pr(70, "1"))
	hdr = append(hdr, hv("$HANDSEED", pr(5, a.h())))

	f := &dxf.File{EOL: "\n"}
	f.Sections = []*dxf.Section{
		{Name: "HEADER", Objects: hdr},
		{Name: "CLASSES"},
		{Name: "TABLES", Objects: tables},
		{Name: "BLOCKS", Objects: blocks},
		{Name: "ENTITIES", Objects: ents},
		{Name: "OBJECTS", Objects: objs},
	}
	return f
}

// retag makes a table record of an old file into an AC1015+ one: handle (105 for a DIMSTYLE),
// owner, the two subclass markers, then its own pairs.
func retag(o dxf.Object, h, owner string, dim bool, marker string) dxf.Object {
	typ := o.Type()
	ps := []dxf.Pair{pr(0, typ)}
	if dim {
		ps = append(ps, pr(105, h))
	} else {
		ps = append(ps, pr(5, h))
	}
	ps = append(ps, pr(330, owner), pr(100, "AcDbSymbolTableRecord"), pr(100, marker))
	for _, p := range o.Pairs[1:] {
		if p.Code == 5 || p.Code == 105 || p.Code == 330 || p.Code == 100 {
			continue
		}
		ps = append(ps, p)
	}
	return dxf.Object{Pairs: ps}
}

// ltypeRecord converts a LTYPE of an old file: the elements gain the 74 group that says "no
// complex element".
func ltypeRecord(o dxf.Object, h, owner string) dxf.Object {
	n := retag(o, h, owner, false, "AcDbLinetypeTableRecord")
	var out []dxf.Pair
	for _, p := range n.Pairs {
		out = append(out, p)
		if p.Code == 49 {
			out = append(out, pr(74, "0"))
		}
	}
	n.Pairs = out
	return n
}

func modernBlockBegin(o dxf.Object, h, br string) dxf.Object {
	ps := []dxf.Pair{pr(0, "BLOCK"), pr(5, h), pr(330, br), pr(100, "AcDbEntity"), pr(8, o.Str(8, "0")), pr(100, "AcDbBlockBegin")}
	for _, p := range o.Pairs[1:] {
		switch p.Code {
		case 5, 330, 100, 8:
			continue
		}
		ps = append(ps, p)
	}
	if o.Index(1, 0) < 0 {
		ps = append(ps, pr(1, ""))
	}
	return dxf.Object{Pairs: ps}
}

// modernize converts a pre-R13 file into an AC1032 one. It fails when an entity has no AC1032 form
// the engine knows (the drawing then opens read-only).
func modernize(f *dxf.File) (*dxf.File, error) {
	in := assembleIn{}
	if h := f.Section("HEADER"); h != nil {
		in.header = h.Objects
	}
	if v, ok := f.HeaderString("$INSUNITS"); ok {
		in.units = dxf.ParseInt(v, 0)
	}
	if t := f.Section("TABLES"); t != nil {
		table := ""
		for _, o := range t.Objects {
			switch o.Type() {
			case "TABLE":
				table = strings.ToUpper(o.Str(2, ""))
			case "ENDTAB":
				table = ""
			case "LAYER":
				if table == "LAYER" {
					in.layers = append(in.layers, o)
				}
			case "LTYPE":
				in.ltypes = append(in.ltypes, o)
			case "STYLE":
				in.styles = append(in.styles, o)
			case "APPID":
				in.appids = append(in.appids, o)
			case "DIMSTYLE":
				in.dimstyl = append(in.dimstyl, o)
			}
		}
	}
	if b := f.Section("BLOCKS"); b != nil {
		var cur *inBlock
		for _, o := range b.Objects {
			switch o.Type() {
			case "BLOCK":
				cur = &inBlock{begin: o}
			case "ENDBLK":
				if cur != nil {
					cur.end = o
					name := strings.ToUpper(cur.begin.Str(2, ""))
					if name == "*MODEL_SPACE" || name == "*PAPER_SPACE" || strings.HasPrefix(name, "*PAPER_SPACE") {
						if len(cur.ents) > 0 {
							return nil, fmt.Errorf("the block %s holds entities", cur.begin.Str(2, ""))
						}
					} else {
						in.blocks = append(in.blocks, *cur)
					}
				}
				cur = nil
			default:
				if cur != nil {
					cur.ents = append(cur.ents, o)
				}
			}
		}
	}
	if e := f.Section("ENTITIES"); e != nil {
		in.ents = e.Objects
	}
	// Validate every entity first: a failure must not leave a half-built file.
	for _, o := range in.ents {
		if err := checkModern(&o); err != nil {
			return nil, err
		}
	}
	for _, b := range in.blocks {
		for _, o := range b.ents {
			if err := checkModern(&o); err != nil {
				return nil, err
			}
		}
	}
	nf := assemble(in)
	nf.EOL = f.EOL
	return nf, nil
}

var modernMarkers = map[string][]string{
	"LINE": {"AcDbLine"}, "POINT": {"AcDbPoint"}, "CIRCLE": {"AcDbCircle"}, "ARC": {"AcDbCircle"},
	"TEXT": {"AcDbText"}, "INSERT": {"AcDbBlockReference"}, "SOLID": {"AcDbTrace"}, "TRACE": {"AcDbTrace"}, "3DFACE": {"AcDbFace"},
}

func checkModern(o *dxf.Object) error {
	t := o.Type()
	switch t {
	case "POLYLINE":
		if o.Int(70, 0)&(16|64) != 0 {
			return fmt.Errorf("a polygon mesh or polyface mesh")
		}
		return nil
	case "DIMENSION":
		return nil
	case "INSERT":
		for i := range o.Sub {
			if o.Sub[i].Type() == "ATTRIB" {
				return fmt.Errorf("an INSERT with attributes")
			}
		}
		return nil
	}
	if _, ok := modernMarkers[t]; ok {
		return nil
	}
	return fmt.Errorf("the entity %s", t)
}

var commonEntityCodes = map[int]bool{67: true, 8: true, 6: true, 62: true, 48: true, 60: true, 370: true, 420: true, 430: true}

var dimCommonCodes = map[int]bool{2: true, 10: true, 11: true, 12: true, 70: true, 71: true, 72: true, 41: true, 42: true, 51: true, 53: true, 210: true, 1: true, 3: true}

// modernEntityObjs converts one entity (with its VERTEX/SEQEND) into the objects to write.
func modernEntityObjs(o dxf.Object, owner string, a *asm) []dxf.Object {
	t := o.Type()
	var common, rest []dxf.Pair
	for _, p := range o.Pairs[1:] {
		switch {
		case p.Code == 5 || p.Code == 330 || p.Code == 100:
		case commonEntityCodes[p.Code]:
			common = append(common, p)
		default:
			rest = append(rest, p)
		}
	}
	head := func(typ string) []dxf.Pair {
		return append([]dxf.Pair{pr(0, typ), pr(5, a.h()), pr(330, owner), pr(100, "AcDbEntity")}, common...)
	}
	switch t {
	case "ARC":
		ps := head(t)
		ps = append(ps, pr(100, "AcDbCircle"))
		var ang []dxf.Pair
		for _, p := range rest {
			if p.Code == 50 || p.Code == 51 {
				ang = append(ang, p)
			} else {
				ps = append(ps, p)
			}
		}
		ps = append(ps, pr(100, "AcDbArc"))
		return []dxf.Object{{Pairs: append(ps, ang...)}}
	case "TEXT":
		ps := head(t)
		ps = append(ps, pr(100, "AcDbText"))
		var v []dxf.Pair
		for _, p := range rest {
			if p.Code == 73 {
				v = append(v, p)
			} else {
				ps = append(ps, p)
			}
		}
		ps = append(ps, pr(100, "AcDbText"))
		return []dxf.Object{{Pairs: append(ps, v...)}}
	case "DIMENSION":
		ps := head(t)
		ps = append(ps, pr(100, "AcDbDimension"))
		var spec []dxf.Pair
		for _, p := range rest {
			if dimCommonCodes[p.Code] {
				ps = append(ps, p)
			} else {
				spec = append(spec, p)
			}
		}
		kinds := map[int]string{0: "AcDbAlignedDimension", 1: "AcDbAlignedDimension", 2: "AcDb2LineAngularDimension", 3: "AcDbDiametricDimension",
			4: "AcDbRadialDimension", 5: "AcDb3PointAngularDimension", 6: "AcDbOrdinateDimension"}
		ps = append(ps, pr(100, kinds[o.Int(70, 0)&7]))
		ps = append(ps, spec...)
		if o.Int(70, 0)&7 == 0 {
			ps = append(ps, pr(100, "AcDbRotatedDimension"))
		}
		return []dxf.Object{{Pairs: ps}}
	case "POLYLINE":
		sub := "AcDb2dPolyline"
		vsub := "AcDb2dVertex"
		if o.Int(70, 0)&8 != 0 {
			sub, vsub = "AcDb3dPolyline", "AcDb3dPolylineVertex"
		}
		ps := append(head(t), pr(100, sub))
		ps = append(ps, rest...)
		out := dxf.Object{Pairs: ps}
		for i := range o.Sub {
			s := &o.Sub[i]
			switch s.Type() {
			case "VERTEX":
				var vc, vr []dxf.Pair
				for _, p := range s.Pairs[1:] {
					switch {
					case p.Code == 5 || p.Code == 330 || p.Code == 100:
					case commonEntityCodes[p.Code]:
						vc = append(vc, p)
					default:
						vr = append(vr, p)
					}
				}
				vp := append([]dxf.Pair{pr(0, "VERTEX"), pr(5, a.h()), pr(330, owner), pr(100, "AcDbEntity")}, vc...)
				vp = append(vp, pr(100, "AcDbVertex"), pr(100, vsub))
				out.Sub = append(out.Sub, dxf.Object{Pairs: append(vp, vr...)})
			case "SEQEND":
				out.Sub = append(out.Sub, obj(pr(0, "SEQEND"), pr(5, a.h()), pr(330, owner), pr(100, "AcDbEntity"), pr(8, o.Str(8, "0"))))
			}
		}
		if len(out.Sub) == 0 || out.Sub[len(out.Sub)-1].Type() != "SEQEND" {
			out.Sub = append(out.Sub, obj(pr(0, "SEQEND"), pr(5, a.h()), pr(330, owner), pr(100, "AcDbEntity"), pr(8, o.Str(8, "0"))))
		}
		return []dxf.Object{out}
	}
	ps := head(t)
	for _, m := range modernMarkers[t] {
		ps = append(ps, pr(100, m))
	}
	return []dxf.Object{{Pairs: append(ps, rest...)}}
}
