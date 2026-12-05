package cad

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
)

// setLayouts replaces the layouts of the drawing (undoable).
func (d *Drawing) setLayouts(ns *layoutSet) {
	if d.rec != nil {
		if !d.rec.laySet {
			d.rec.lay[0], d.rec.laySet = d.lay, true
		}
		d.rec.lay[1] = ns
	}
	d.lay = ns
}

func (d *Drawing) applyLayoutOp(op *Op, acc *applyAcc) error {
	switch op.Op {
	case "addLayout":
		return d.opAddLayout(op)
	case "renameLayout":
		return d.opRenameLayout(op)
	case "deleteLayout":
		return d.opDeleteLayout(op)
	case "copyLayout":
		return d.opCopyLayout(op)
	case "setPageSetup":
		return d.opSetPageSetup(op)
	case "addViewport":
		return d.opAddViewport(op, acc)
	case "setViewport":
		return d.opSetViewport(op, acc)
	case "deleteViewport":
		return d.opDeleteViewport(op, acc)
	}
	return fmt.Errorf("invalid: unknown op %q", op.Op)
}

var badLayoutChars = "<>/\\\":;?*|,=`"

func validLayoutName(n string) bool {
	return n != "" && len(n) <= 255 && strings.TrimSpace(n) == n && !strings.ContainsAny(n, badLayoutChars) && !strings.ContainsAny(n, "\r\n\x00") &&
		!strings.EqualFold(n, "Model")
}

// layoutArg finds the paper layout an op names. A layout with no LAYOUT object (implicit) has no page
// setup to change, a rename or a copy: needObj says the op needs one.
func (d *Drawing) layoutArg(name string, needObj bool) (*layoutRec, error) {
	if d.lay.byName(name) != nil && d.lay.byName(name).model {
		return nil, codedf("layout-protected", "the Model tab has no page setup, cannot be renamed, copied or deleted")
	}
	r, err := d.layoutNamed(name)
	if err != nil {
		return nil, err
	}
	if needObj && r.implicit {
		return nil, fmt.Errorf("invalid: the layout %q has no LAYOUT object in the file", r.name)
	}
	return r, nil
}

func (d *Drawing) freePaperName() string {
	for n := 0; ; n++ {
		name := "*Paper_Space" + strconv.Itoa(n)
		if d.blocks[strings.ToUpper(name)] == nil {
			return name
		}
	}
}

func (d *Drawing) nextTab() int {
	t := 0
	for _, r := range d.lay.recs {
		if r.tab > t {
			t = r.tab
		}
	}
	return t + 1
}

func uniqueLayoutName(s *layoutSet, base string) string {
	for n := 2; ; n++ {
		name := fmt.Sprintf("%s (%d)", base, n)
		if s.byName(name) == nil {
			return name
		}
	}
}

func pageRotation(op *Op) (int, error) {
	v := op.Rotation
	if op.PageRotate != nil {
		v = *op.PageRotate
	}
	if !finiteAll(v) {
		return 0, fmt.Errorf("invalid: page rotation")
	}
	k := int(math.Round(v/90)) % 4
	if k < 0 {
		k += 4
	}
	return k, nil
}

// newPaperBlock makes the block (and block record) of the paper space of a new layout.
func (d *Drawing) newPaperBlock(layoutHandle string) (*block, error) {
	name := d.freePaperName()
	b, err := d.newBlockDef(name, geom.Pt{}, 0)
	if err != nil {
		return nil, err
	}
	b.rec.Set(340, layoutHandle)
	for _, o := range []*dxf.Object{&b.begin, &b.end} {
		for i := range o.Pairs {
			if o.Pairs[i].Code == 100 && o.Pairs[i].Value == "AcDbEntity" {
				insertPair(o, i+1, dxf.Pair{Code: 67, Value: "1"})
				break
			}
		}
	}
	return b, nil
}

func newLayoutObject(h, dict, name string, tab int, br string, w, hh float64, rot int) dxf.Object {
	pr := func(c int, v string) dxf.Pair { return dxf.Pair{Code: c, Value: v} }
	f := dxf.FormatFloat
	return dxf.Object{Pairs: []dxf.Pair{pr(0, "LAYOUT"), pr(5, h), pr(330, dict), pr(100, markPlot), pr(1, ""), pr(2, "none_device"), pr(4, ""), pr(6, ""),
		pr(40, "0"), pr(41, "0"), pr(42, "0"), pr(43, "0"), pr(44, f(w)), pr(45, f(hh)), pr(46, "0"), pr(47, "0"), pr(48, "0"), pr(49, "0"),
		pr(140, "0"), pr(141, "0"), pr(142, "1"), pr(143, "1"), pr(70, "1712"), pr(72, "1"), pr(73, strconv.Itoa(rot)), pr(74, "5"), pr(7, ""), pr(75, "16"),
		pr(147, "1"), pr(148, "0"), pr(149, "0"),
		pr(100, markLayout), pr(1, name), pr(70, "1"), pr(71, strconv.Itoa(tab)), pr(10, "0"), pr(20, "0"), pr(11, f(w)), pr(21, f(hh)),
		pr(12, "0"), pr(22, "0"), pr(32, "0"), pr(14, "0"), pr(24, "0"), pr(34, "0"), pr(15, "0"), pr(25, "0"), pr(35, "0"),
		pr(146, "0"), pr(13, "0"), pr(23, "0"), pr(33, "0"), pr(16, "1"), pr(26, "0"), pr(36, "0"), pr(17, "0"), pr(27, "1"), pr(37, "0"),
		pr(76, "0"), pr(330, br)}}
}

func (d *Drawing) opAddLayout(op *Op) error {
	s := d.lay
	if s.dictH == "" {
		return fmt.Errorf("invalid: this drawing has no layout dictionary: it cannot hold new layouts")
	}
	if len(s.paperRecs()) >= maxLayouts {
		return codedf("too-large", "at most %d layouts", maxLayouts)
	}
	if !validLayoutName(op.Name) {
		return fmt.Errorf("invalid: layout name")
	}
	if s.byName(op.Name) != nil {
		return codedf("layout-exists", "layout %q already exists", op.Name)
	}
	w, h := defaultPaperW, defaultPaperH
	if op.Paper != nil {
		var ok bool
		if w, h, ok = op.Paper.dims(); !ok {
			return fmt.Errorf("invalid: paper size (a name of the list or sides from %g mm to %g m)", minPaperMM, maxPaperMM/1000)
		}
	}
	rot, err := pageRotation(op)
	if err != nil {
		return err
	}
	lh := d.newHandle()
	blk, err := d.newPaperBlock(lh)
	if err != nil {
		return err
	}
	rec := &layoutRec{obj: newLayoutObject(lh, s.dictH, op.Name, d.nextTab(), blk.br, w, h, rot), handle: lh, name: op.Name, tab: d.nextTab(), br: blk.br, brName: blk.name}
	d.addBlockDef(blk)
	ns := s.clone()
	ns.recs = append(ns.recs, rec)
	d.setLayouts(ns)
	return nil
}

// withRec replaces a record of the set by a changed copy of its object.
func (d *Drawing) withRec(r *layoutRec, edit func(o *dxf.Object)) {
	nr := *r
	nr.obj = r.obj.Clone()
	edit(&nr.obj)
	ns := d.lay.clone()
	for i, x := range ns.recs {
		if x == r {
			ns.recs[i] = &nr
		}
	}
	if edit != nil {
		d.setLayouts(ns)
	}
}

func (d *Drawing) opRenameLayout(op *Op) error {
	r, err := d.layoutArg(op.Layout, true)
	if err != nil {
		return err
	}
	if !validLayoutName(op.NewName) {
		return fmt.Errorf("invalid: layout name")
	}
	if x := d.lay.byName(op.NewName); x != nil && x != r {
		return codedf("layout-exists", "layout %q already exists", op.NewName)
	}
	nr := *r
	nr.name = op.NewName
	nr.obj = r.obj.Clone()
	setSub(&nr.obj, markLayout, 1, op.NewName)
	ns := d.lay.clone()
	for i, x := range ns.recs {
		if x == r {
			ns.recs[i] = &nr
		}
	}
	d.setLayouts(ns)
	return nil
}

func (d *Drawing) opDeleteLayout(op *Op) error {
	r, err := d.layoutArg(op.Layout, true)
	if err != nil {
		return err
	}
	if len(d.lay.paperRecs()) <= 1 {
		return codedf("layout-protected", "the last layout cannot be deleted")
	}
	for _, pe := range d.layoutEnts(r) {
		if pe.blk == nil {
			d.setEnt(pe.e.handle, nil)
		}
	}
	ns := d.lay.clone()
	for i, x := range ns.recs {
		if x == r {
			ns.recs = append(ns.recs[:i], ns.recs[i+1:]...)
			break
		}
	}
	ns.deleted[r.handle] = true
	if strings.EqualFold(r.brName, "*Paper_Space") && r.br != "" {
		d.promoteNext(ns, r)
	} else if r.br != "" {
		ns.delBR[r.br] = true
	}
	d.setLayouts(ns)
	return nil
}

// promoteNext hands the block record *Paper_Space of a deleted layout to the next layout, as AutoCAD does:
// the file always has that record, and the entities of the layout that owns it are in the ENTITIES section.
// The next layout takes the record (and its empty block), its own *Paper_SpaceN record and block go, and its
// entities move to ENTITIES with group 67 = 1 and the owner 330 of the record; 340 of the record and 330 of
// the layout follow. ns is the new set (r already out of it).
func (d *Drawing) promoteNext(ns *layoutSet, r *layoutRec) {
	var p *layoutRec
	for _, x := range ns.paperRecs() {
		if !x.implicit {
			p = x
			break
		}
	}
	if p == nil {
		ns.delBR[r.br] = true
		return
	}
	if b := d.blockOf(p); b != nil && p.br != "" && !strings.EqualFold(b.name, "*Paper_Space") {
		for _, e := range b.ents {
			o := e.obj.Clone()
			if i := o.Index(330, 0); i >= 0 {
				o.Pairs[i].Value = r.br
			} else if i := o.Index(5, 0); i >= 0 {
				insertPair(&o, i+1, dxf.Pair{Code: 330, Value: r.br})
			}
			if o.Index(67, 0) < 0 {
				at := 1
				for i := range o.Pairs {
					if o.Pairs[i].Code == 100 {
						at = i + 1
						break
					}
				}
				insertPair(&o, at, dxf.Pair{Code: 67, Value: "1"})
			}
			ne := d.newEnt(&o)
			ne.rid = -1
			if ne.handle != "" && d.ents[ne.handle] == nil {
				d.setEnt(ne.handle, ne)
			}
		}
		ns.delBR[p.br] = true
	}
	np := *p
	np.obj = p.obj.Clone()
	setSub(&np.obj, markLayout, 330, r.br)
	np.br, np.brName = r.br, r.brName
	for i, x := range ns.recs {
		if x == p {
			ns.recs[i] = &np
		}
	}
	ns.br340[r.br] = p.handle
}

func (d *Drawing) opCopyLayout(op *Op) error {
	r, err := d.layoutArg(op.Layout, true)
	if err != nil {
		return err
	}
	s := d.lay
	if len(s.paperRecs()) >= maxLayouts {
		return codedf("too-large", "at most %d layouts", maxLayouts)
	}
	name := op.NewName
	if name == "" {
		name = op.Name
	}
	if name == "" {
		name = uniqueLayoutName(s, r.name)
	}
	if !validLayoutName(name) {
		return fmt.Errorf("invalid: layout name")
	}
	if s.byName(name) != nil {
		return codedf("layout-exists", "layout %q already exists", name)
	}
	lh := d.newHandle()
	blk, err := d.newPaperBlock(lh)
	if err != nil {
		return err
	}
	o := r.obj.Clone()
	d.rehandle(&o, lh)
	tab := d.nextTab()
	setSub(&o, markLayout, 1, name)
	setSub(&o, markLayout, 71, strconv.Itoa(tab))
	setSub(&o, markLayout, 330, blk.br)
	if ls := sectionOf(&o, markLayout); ls.valid() { // the viewport that was last active belongs to the original
		for i := ls.to - 1; i >= ls.from; i-- {
			if o.Pairs[i].Code == 331 {
				o.Pairs = append(o.Pairs[:i], o.Pairs[i+1:]...)
			}
		}
	}
	src := d.layoutEnts(r)
	ents := make([]*ent, 0, len(src))
	remap := map[string]string{}
	for _, pe := range src {
		o := pe.e.obj.Clone()
		if o.Index(330, 0) < 0 { // an entity of an old file has no owner: it gets the new block's
			if i := o.Index(5, 0); i >= 0 {
				insertPair(&o, i+1, dxf.Pair{Code: 330, Value: blk.br})
			}
		}
		ne := d.blockEntity(o, blk.br)
		remap[pe.e.handle] = ne.handle
		ents = append(ents, ne)
	}
	for _, ne := range ents {
		if ne.obj.Type() != "VIEWPORT" {
			continue
		}
		if i := ne.obj.Index(340, 0); i >= 0 {
			if h, ok := remap[ne.obj.Pairs[i].Value]; ok {
				ne.obj.Pairs[i].Value = h
			} else {
				ne.obj.Remove(340)
			}
		}
	}
	rec := &layoutRec{obj: o, handle: lh, name: name, tab: tab, br: blk.br, brName: blk.name}
	d.addBlockDef(blk)
	d.setBlockEnts(blk, ents)
	ns := s.clone()
	ns.recs = append(ns.recs, rec)
	d.setLayouts(ns)
	return nil
}

func (d *Drawing) opSetPageSetup(op *Op) error {
	r, err := d.layoutArg(op.Layout, true)
	if err != nil {
		return err
	}
	if !sectionOf(&r.obj, markPlot).valid() {
		return fmt.Errorf("invalid: the layout %q has no plot settings in the file", r.name)
	}
	var edits []func(o *dxf.Object)
	set := func(f func(o *dxf.Object)) { edits = append(edits, f) }
	if op.Paper != nil {
		w, h, ok := op.Paper.dims()
		if !ok {
			return fmt.Errorf("invalid: paper size (a name of the list or sides from %g mm to %g m)", minPaperMM, maxPaperMM/1000)
		}
		name := ""
		if op.Paper.Name != "" && op.Paper.W == 0 {
			name = op.Paper.Name
		}
		set(func(o *dxf.Object) {
			setSubFloat(o, markPlot, 44, w)
			setSubFloat(o, markPlot, 45, h)
			setSub(o, markPlot, 4, name)
			setSubFloat(o, markLayout, 11, w)
			setSubFloat(o, markLayout, 21, h)
		})
	}
	if op.Margins != nil {
		if len(op.Margins) != 4 {
			return fmt.Errorf("invalid: margins are left, bottom, right, top")
		}
		for _, m := range op.Margins {
			if !finiteAll(m) || m < 0 || m > maxPaperMM/2 {
				return fmt.Errorf("invalid: margin")
			}
		}
		mg := op.Margins
		set(func(o *dxf.Object) {
			for i, c := range []int{40, 41, 42, 43} {
				setSubFloat(o, markPlot, c, mg[i])
			}
		})
	}
	if op.PaperUnits != nil {
		if *op.PaperUnits < 0 || *op.PaperUnits > 2 {
			return fmt.Errorf("invalid: paper units (0 inches, 1 millimetres, 2 pixels)")
		}
		u := *op.PaperUnits
		set(func(o *dxf.Object) { setSub(o, markPlot, 72, strconv.Itoa(u)) })
	}
	if op.PageRotate != nil {
		k, err := pageRotation(op)
		if err != nil {
			return err
		}
		set(func(o *dxf.Object) { setSub(o, markPlot, 73, strconv.Itoa(k)) })
	}
	if op.PlotArea != "" {
		idx := -1
		for i, a := range plotAreas {
			if a == op.PlotArea {
				idx = i
			}
		}
		if idx < 0 {
			return fmt.Errorf("invalid: plot area %q", op.PlotArea)
		}
		set(func(o *dxf.Object) { setSub(o, markPlot, 74, strconv.Itoa(idx)) })
	}
	if op.Window != nil {
		if len(op.Window) != 4 || !finiteAll(op.Window...) {
			return fmt.Errorf("invalid: window is x1 y1 x2 y2")
		}
		w := geom.BoxOf(geom.Pt{X: op.Window[0], Y: op.Window[1]}, geom.Pt{X: op.Window[2], Y: op.Window[3]})
		set(func(o *dxf.Object) {
			setSubFloat(o, markPlot, 48, w.MinX)
			setSubFloat(o, markPlot, 49, w.MinY)
			setSubFloat(o, markPlot, 140, w.MaxX)
			setSubFloat(o, markPlot, 141, w.MaxY)
		})
	}
	if op.Scale != nil {
		sc := *op.Scale
		fit := sc.Num == 0 && sc.Den == 0
		if !fit && (!finiteAll(sc.Num, sc.Den) || !(sc.Num > 0) || !(sc.Den > 0)) {
			return fmt.Errorf("invalid: scale (num and den above zero; both zero is fit to paper)")
		}
		set(func(o *dxf.Object) {
			fl := sectionOf(o, markPlot).int(70, 0)
			if fit {
				setSub(o, markPlot, 70, strconv.Itoa(fl|16))
				setSub(o, markPlot, 75, "0")
				return
			}
			setSub(o, markPlot, 70, strconv.Itoa(fl&^16))
			if sectionOf(o, markPlot).int(75, 0) == 0 {
				setSub(o, markPlot, 75, "16")
			}
			setSubFloat(o, markPlot, 142, sc.Num)
			setSubFloat(o, markPlot, 143, sc.Den)
			setSubFloat(o, markPlot, 147, sc.Num/sc.Den)
		})
	}
	if op.PlotCenter != nil {
		on := *op.PlotCenter
		set(func(o *dxf.Object) {
			fl := sectionOf(o, markPlot).int(70, 0)
			if on {
				fl |= 4
			} else {
				fl &^= 4
			}
			setSub(o, markPlot, 70, strconv.Itoa(fl))
		})
	}
	if len(edits) == 0 {
		return fmt.Errorf("invalid: nothing to set")
	}
	d.withRec(r, func(o *dxf.Object) {
		for _, f := range edits {
			f(o)
		}
	})
	return nil
}

// ---- viewports ----

// findPaperEnt finds an entity of the paper space by handle, in the ENTITIES section or in the block
// of a layout, and the layout it belongs to.
func (d *Drawing) findPaperEnt(id string) (paperEnt, *layoutRec, bool) {
	if e := d.ents[id]; e != nil && e.paper {
		return paperEnt{e: e}, d.paperOwner(e), true
	}
	for _, r := range d.lay.paperRecs() {
		if b := d.blockOf(r); b != nil && !strings.EqualFold(b.name, "*Paper_Space") {
			for i, e := range b.ents {
				if e.handle == id {
					return paperEnt{e: e, blk: b, idx: i}, r, true
				}
			}
		}
	}
	return paperEnt{}, nil, false
}

// putPaperEnt adds an entity to the paper space of a layout (undoable).
func (d *Drawing) putPaperEnt(r *layoutRec, o dxf.Object) *ent {
	if d.entitiesInSection(r) {
		h := d.newHandle()
		d.rehandle(&o, h)
		e := d.newEnt(&o)
		e.handle, e.rid = h, -1
		d.setEnt(h, e)
		return e
	}
	b := d.blockOf(r)
	e := d.blockEntity(o, b.br)
	d.setBlockEnts(b, append(append([]*ent(nil), b.ents...), e))
	return e
}

func (d *Drawing) replacePaperEnt(pe paperEnt, o dxf.Object) {
	ne := d.modified(pe.e, &o)
	if pe.blk == nil {
		d.setEnt(pe.e.handle, ne)
		return
	}
	d.setBlockEnt(pe.blk, pe.idx, ne)
}

func (d *Drawing) opAddViewport(op *Op, acc *applyAcc) error {
	r, err := d.layoutArg(op.Layout, false)
	if err != nil {
		return err
	}
	if len(op.Rect) != 4 || !finiteAll(op.Rect...) {
		return fmt.Errorf("invalid: rect is x1 y1 x2 y2 on the sheet")
	}
	rb := geom.BoxOf(geom.Pt{X: op.Rect[0], Y: op.Rect[1]}, geom.Pt{X: op.Rect[2], Y: op.Rect[3]})
	if !okDim(rb.Width()) || !okDim(rb.Height()) {
		return fmt.Errorf("invalid: viewport size")
	}
	vps := d.viewportsOf(r)
	if len(vps) >= maxLayoutViewports {
		return codedf("too-large", "at most %d viewports in a layout", maxLayoutViewports)
	}
	if op.Scale != nil && op.Height != 0 {
		return fmt.Errorf("invalid: give a scale or a height, not both")
	}
	ext := d.extents()
	cx, cy := 0.0, 0.0
	if ext.Finite() && !ext.Empty() {
		c := ext.Center()
		cx, cy = c.X, c.Y
	}
	if op.Center != nil {
		if len(op.Center) != 2 || !finiteAll(op.Center...) {
			return fmt.Errorf("invalid: center is x y of the model")
		}
		cx, cy = op.Center[0], op.Center[1]
	}
	vh, err := d.viewHeight(op, rb.Height(), rb.Width(), ext)
	if err != nil {
		return err
	}
	num, st := 2, 1
	for _, v := range vps {
		if v.info.Number >= num {
			num = v.info.Number + 1
		}
		if s := vpSection(v.pe.e.obj).int(68, 0); s >= st {
			st = s + 1
		}
	}
	layer := "0"
	if d.layerFor("Defpoints") != nil {
		layer = "Defpoints"
	}
	c := rb.Center()
	f := dxf.FormatFloat
	pr := func(c int, v string) dxf.Pair { return dxf.Pair{Code: c, Value: v} }
	ps := []dxf.Pair{pr(0, "VIEWPORT"), pr(5, "0")}
	if r.br != "" {
		ps = append(ps, pr(330, r.br))
	}
	ps = append(ps, pr(100, "AcDbEntity"), pr(67, "1"), pr(8, layer), pr(100, "AcDbViewport"),
		pr(10, f(c.X)), pr(20, f(c.Y)), pr(30, "0"), pr(40, f(rb.Width())), pr(41, f(rb.Height())), pr(68, strconv.Itoa(st)), pr(69, strconv.Itoa(num)),
		pr(12, f(cx)), pr(22, f(cy)), pr(13, "0"), pr(23, "0"), pr(14, "10"), pr(24, "10"), pr(15, "10"), pr(25, "10"),
		pr(16, "0"), pr(26, "0"), pr(36, "1"), pr(17, "0"), pr(27, "0"), pr(37, "0"), pr(42, "50"), pr(43, "0"), pr(44, "0"),
		pr(45, f(vh)), pr(50, "0"), pr(51, "0"), pr(72, "1000"), pr(90, "32800"))
	e := d.putPaperEnt(r, dxf.Object{Pairs: ps})
	acc.added = append(acc.added, e.handle)
	return nil
}

// viewHeight is the height of the model view of a new viewport or the new one of a changed one: from a
// scale (frame height over scale), a height, or, for a new viewport, the fit of the model extents.
func (d *Drawing) viewHeight(op *Op, frameH, frameW float64, ext geom.BBox) (float64, error) {
	var vh float64
	switch {
	case op.Scale != nil:
		sc := *op.Scale
		if !finiteAll(sc.Num, sc.Den) || !(sc.Num > 0) || !(sc.Den > 0) {
			return 0, fmt.Errorf("invalid: scale (num and den above zero)")
		}
		vh = frameH * sc.Den / sc.Num
	case op.Height != 0:
		vh = op.Height
	case ext.Finite() && !ext.Empty() && (ext.Height() > 0 || ext.Width() > 0):
		vh = math.Max(ext.Height(), ext.Width()*frameH/frameW) * 1.05
	default:
		vh = frameH
	}
	if !finiteAll(vh) || !okDim(vh) || !okDim(frameH/vh) {
		return 0, fmt.Errorf("invalid: scale or height out of range (%g to %g)", minDim, maxDim)
	}
	return vh, nil
}

func (d *Drawing) opSetViewport(op *Op, acc *applyAcc) error {
	if len(op.IDs) == 0 || len(op.IDs) > maxViewportOpIDs {
		return fmt.Errorf("invalid: between 1 and %d viewports", maxViewportOpIDs)
	}
	if len(op.Freeze) > maxFrozenPerViewport || len(op.Thaw) > maxFrozenPerViewport {
		return codedf("too-large", "at most %d layers to freeze or thaw at once", maxFrozenPerViewport)
	}
	if op.Scale != nil && op.Height != 0 {
		return fmt.Errorf("invalid: give a scale or a height, not both")
	}
	if op.Center != nil && (len(op.Center) != 2 || !finiteAll(op.Center...)) {
		return fmt.Errorf("invalid: center is x y of the model")
	}
	if op.Twist != nil && !finiteAll(*op.Twist) {
		return fmt.Errorf("invalid: twist")
	}
	if op.Height != 0 && (!finiteAll(op.Height) || !okDim(op.Height)) {
		return fmt.Errorf("invalid: height")
	}
	lh := d.layerHandles()
	byName := map[string]string{}
	for h, n := range lh {
		byName[strings.ToUpper(n)] = h
	}
	layerHandle := func(n string) (string, error) {
		h, ok := byName[strings.ToUpper(n)]
		if !ok {
			return "", fmt.Errorf("invalid: unknown layer %q", n)
		}
		return h, nil
	}
	for _, n := range append(append([]string(nil), op.Freeze...), op.Thaw...) {
		if _, err := layerHandle(n); err != nil {
			return err
		}
	}
	viewChange := op.Scale != nil || op.Height != 0 || op.Center != nil || op.Twist != nil
	for _, id := range op.IDs {
		pe, r, ok := d.findPaperEnt(id)
		if !ok || pe.e.obj.Type() != "VIEWPORT" {
			acc.skipped = append(acc.skipped, id)
			continue
		}
		v := d.parseViewport(pe, lh, r)
		if v.info.System {
			acc.skipped = append(acc.skipped, id)
			continue
		}
		unlock := op.Locked != nil && !*op.Locked
		if v.info.Locked && viewChange && !unlock {
			acc.skipped = append(acc.skipped, id)
			continue
		}
		o := pe.e.obj.Clone()
		if !sectionOf(&o, "AcDbViewport").valid() { // not in the layout the engine can write
			acc.skipped = append(acc.skipped, id)
			continue
		}
		s := vpSection(&o)
		fh := s.float(41, 0)
		if viewChange {
			if !okDim(fh) {
				acc.skipped = append(acc.skipped, id)
				continue
			}
			if op.Scale != nil || op.Height != 0 {
				vh, err := d.viewHeight(op, fh, s.float(40, 1), geom.EmptyBox())
				if err != nil {
					return err
				}
				setSubFloat(&o, "AcDbViewport", 45, vh)
			}
			if op.Center != nil {
				setSubFloat(&o, "AcDbViewport", 12, op.Center[0]-v.target.X)
				setSubFloat(&o, "AcDbViewport", 22, op.Center[1]-v.target.Y)
			}
			if op.Twist != nil {
				setSubFloat(&o, "AcDbViewport", 51, *op.Twist)
			}
		}
		for _, n := range op.Thaw {
			h, _ := layerHandle(n)
			for i := len(o.Pairs) - 1; i >= 0; i-- {
				if o.Pairs[i].Code == 331 && o.Pairs[i].Value == h {
					o.Pairs = append(o.Pairs[:i], o.Pairs[i+1:]...)
				}
			}
		}
		for _, n := range op.Freeze {
			h, _ := layerHandle(n)
			have := false
			cnt := 0
			for _, x := range o.All(331) {
				cnt++
				if x == h {
					have = true
				}
			}
			if have {
				continue
			}
			if cnt >= maxFrozenPerViewport {
				return codedf("too-large", "at most %d frozen layers in a viewport", maxFrozenPerViewport)
			}
			setSubAt(&o, "AcDbViewport", 331, h)
		}
		if op.On != nil {
			fl := vpSection(&o).int(90, 0)
			if *op.On {
				st := vpSection(&o).int(68, 0)
				if st == 0 {
					st = 1
					for _, w := range d.viewportsOf(r) {
						if x := vpSection(w.pe.e.obj).int(68, 0); x >= st {
							st = x + 1
						}
					}
					setSub(&o, "AcDbViewport", 68, strconv.Itoa(st))
				}
				fl &^= vpOffFlag
			} else {
				setSub(&o, "AcDbViewport", 68, "0")
			}
			setSub(&o, "AcDbViewport", 90, strconv.Itoa(fl))
		}
		if op.Locked != nil {
			fl := vpSection(&o).int(90, 0)
			if *op.Locked {
				fl |= vpLocked
			} else {
				fl &^= vpLocked
			}
			setSub(&o, "AcDbViewport", 90, strconv.Itoa(fl))
		}
		d.replacePaperEnt(pe, o)
	}
	return nil
}

// setSubAt appends a pair (a repeated group, such as 331) at the end of the subclass.
func setSubAt(o *dxf.Object, marker string, code int, v string) {
	s := vpSection(o)
	if marker != "AcDbViewport" {
		s = sectionOf(o, marker)
	}
	at := s.to
	for i := s.from; i < s.to; i++ {
		if c := o.Pairs[i].Code; c >= 1000 || c == 102 {
			at = i
			break
		}
	}
	insertPair(o, at, dxf.Pair{Code: code, Value: v})
}

const maxViewportOpIDs = 1000

func (d *Drawing) opDeleteViewport(op *Op, acc *applyAcc) error {
	if len(op.IDs) == 0 || len(op.IDs) > maxViewportOpIDs {
		return fmt.Errorf("invalid: between 1 and %d viewports", maxViewportOpIDs)
	}
	byBlock := map[*block]map[string]bool{}
	for _, id := range op.IDs {
		pe, r, ok := d.findPaperEnt(id)
		if !ok || pe.e.obj.Type() != "VIEWPORT" {
			acc.skipped = append(acc.skipped, id)
			continue
		}
		del := []paperEnt{pe}
		if ch := pe.e.obj.Str(340, ""); ch != "" { // the clip boundary goes with its viewport
			for _, x := range d.layoutEnts(r) {
				if x.e.handle == ch {
					del = append(del, x)
				}
			}
		}
		for _, x := range del {
			if x.blk == nil {
				if d.ents[x.e.handle] != nil {
					d.setEnt(x.e.handle, nil)
				}
				continue
			}
			if byBlock[x.blk] == nil {
				byBlock[x.blk] = map[string]bool{}
			}
			byBlock[x.blk][x.e.handle] = true
		}
	}
	for b, hs := range byBlock {
		var keep []*ent
		for _, e := range b.ents {
			if !hs[e.handle] {
				keep = append(keep, e)
			}
		}
		d.setBlockEnts(b, keep)
	}
	return nil
}
