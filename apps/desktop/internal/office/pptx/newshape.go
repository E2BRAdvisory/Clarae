package pptx

import "strconv"

const maxRawShape = 8 << 20

func cNvPr(id int, name string, hidden bool) *node {
	c := newElem("p", "cNvPr", "id", strconv.Itoa(id), "name", cleanText(name))
	if hidden {
		c.setAttr("hidden", "1")
	}
	return c
}

func defaultName(n Shape) string {
	if n.Name != "" {
		return n.Name
	}
	switch n.Kind {
	case KindTextbox:
		return "TextBox " + strconv.Itoa(n.ID)
	case KindPicture:
		return "Picture " + strconv.Itoa(n.ID)
	case KindTable:
		return "Table " + strconv.Itoa(n.ID)
	case KindGroup:
		return "Group " + strconv.Itoa(n.ID)
	case KindPlaceholder:
		return "Placeholder " + strconv.Itoa(n.ID)
	case KindChart:
		return "Chart " + strconv.Itoa(n.ID)
	case KindMedia:
		if n.Media != nil && n.Media.Kind == MediaAudio {
			return "Audio " + strconv.Itoa(n.ID)
		}
		return "Video " + strconv.Itoa(n.ID)
	}
	return "Shape " + strconv.Itoa(n.ID)
}

// createShape builds the element of a shape the slide does not have.
func (pc *patchCtx) createShape(n Shape) (*node, error) {
	if n.ID <= 0 || n.ID > 1<<30 {
		return nil, invalidf("shape id %d out of range", n.ID)
	}
	n.Name = defaultName(n)
	switch n.Kind {
	case KindTextbox, KindShape, KindPlaceholder:
		return pc.createSp(n)
	case KindPicture:
		return pc.createPic(n)
	case KindTable:
		return pc.createTable(n)
	case KindGroup:
		return pc.createGroup(n)
	case KindOpaque:
		return pc.createOpaque(n)
	case KindMedia:
		return pc.createMedia(n)
	case KindChart:
		return pc.createChart(n)
	}
	return nil, invalidf("shape %d: unknown kind %q", n.ID, n.Kind)
}

func (pc *patchCtx) createSp(n Shape) (*node, error) {
	sp := newElem("p", "sp")
	cNvSp := newElem("p", "cNvSpPr")
	if n.Kind == KindTextbox {
		cNvSp.setAttr("txBox", "1")
	}
	nvPr := newElem("p", "nvPr")
	if n.Kind == KindPlaceholder {
		cNvSp.add(newElem("a", "spLocks", "noGrp", "1"))
		ph := newElem("p", "ph")
		if n.Ph != nil {
			if n.Ph.Type != "" {
				ph.setAttr("type", cleanText(n.Ph.Type))
			}
			if n.Ph.Idx != nil {
				ph.setAttr("idx", strconv.Itoa(*n.Ph.Idx))
			}
		}
		nvPr.add(ph)
	}
	sp.add(newElem("p", "nvSpPr").add(cNvPr(n.ID, n.Name, n.Hidden), cNvSp, nvPr))
	spPr := newElem("p", "spPr")
	sp.add(spPr)
	if n.Xfrm != nil {
		setXfrmOne(sp, n.Xfrm)
	}
	geom := n.Geom
	if geom == "" && n.Kind != KindPlaceholder {
		geom = "rect"
	}
	if geom != "" {
		if !supportedPresets[geom] {
			return nil, invalidf("shape %d: unsupported preset geometry %q", n.ID, geom)
		}
		g := newElem("a", "prstGeom", "prst", geom)
		av, err := avListNode(n.ID, n.Adj)
		if err != nil {
			return nil, err
		}
		g.add(av)
		spPr.insertOrdered(g, orderSpPr)
	} else if len(n.Adj) > 0 {
		return nil, invalidf("shape %d: adjust values need a preset geometry", n.ID)
	}
	fill := n.Fill
	if fill == nil && n.Kind == KindTextbox {
		fill = &Fill{Type: "none"}
	}
	if fill != nil {
		if err := pc.setFill(spPr, fill); err != nil {
			return nil, err
		}
	}
	if n.Line != nil {
		if err := pc.setLine(spPr, nil, n.Line); err != nil {
			return nil, err
		}
	}
	if n.Text != nil || n.Kind != KindShape {
		tx := newTxBody("p")
		tb := n.Text
		if tb == nil {
			tb = &TextBody{Paragraphs: []Paragraph{{}}}
		}
		body := *tb
		if n.Kind == KindTextbox && body.Wrap == "" {
			body.Wrap = "square"
		}
		var zero TextBody
		zero.Paragraphs = []Paragraph{{}}
		if err := pc.patchBody(tx, zero, body); err != nil {
			return nil, err
		}
		sp.add(tx)
	}
	return sp, nil
}

func (pc *patchCtx) createPic(n Shape) (*node, error) {
	if n.Picture == nil {
		return nil, invalidf("picture %d has no picture data", n.ID)
	}
	rid := n.Picture.RID
	switch {
	case n.Picture.Media != nil:
		var err error
		if rid, err = pc.addMedia(n.Picture.Media); err != nil {
			return nil, err
		}
	case rid != "":
		found := false
		for _, r := range pc.rels {
			if r.ID == rid && relKind(r.Type) == "image" {
				found = true
			}
		}
		if !found {
			return nil, invalidf("picture %d: the slide has no image relationship %q", n.ID, rid)
		}
	default:
		return nil, invalidf("picture %d has neither a relationship nor media", n.ID)
	}
	pic := newElem("p", "pic")
	cnv := cNvPr(n.ID, n.Name, n.Hidden)
	if n.Picture.Alt != "" {
		cnv.setAttr("descr", cleanText(n.Picture.Alt))
	}
	pic.add(newElem("p", "nvPicPr").add(cnv,
		newElem("p", "cNvPicPr").add(newElem("a", "picLocks", "noChangeAspect", "1")),
		newElem("p", "nvPr")))
	blip := newElem("a", "blip")
	blip.attrs = append(blip.attrs, attr{prefix: "r", local: "embed", value: rid})
	bf := newElem("p", "blipFill").add(blip)
	if c := n.Picture.Crop; c != nil {
		bf.add(newElem("a", "srcRect", "l", strconv.Itoa(c.L), "t", strconv.Itoa(c.T), "r", strconv.Itoa(c.R), "b", strconv.Itoa(c.B)))
	}
	bf.add(newElem("a", "stretch").add(newElem("a", "fillRect")))
	pic.add(bf)
	spPr := newElem("p", "spPr")
	pic.add(spPr)
	if n.Xfrm != nil {
		setXfrmOne(pic, n.Xfrm)
	}
	spPr.add(newElem("a", "prstGeom", "prst", "rect").add(newElem("a", "avLst")))
	if n.Line != nil {
		if err := pc.setLine(spPr, nil, n.Line); err != nil {
			return nil, err
		}
	}
	return pic, nil
}

func (pc *patchCtx) createTable(n Shape) (*node, error) {
	t := n.Table
	if t == nil || len(t.Cols) == 0 || len(t.Rows) == 0 || len(t.Cols)*len(t.Rows) > maxTableCells {
		return nil, invalidf("table %d needs between 1 and %d cells", n.ID, maxTableCells)
	}
	gf := newElem("p", "graphicFrame")
	gf.add(newElem("p", "nvGraphicFramePr").add(cNvPr(n.ID, n.Name, n.Hidden),
		newElem("p", "cNvGraphicFramePr").add(newElem("a", "graphicFrameLocks", "noGrp", "1")),
		newElem("p", "nvPr")))
	if n.Xfrm != nil {
		setXfrmOne(gf, n.Xfrm)
	} else {
		gf.add(newElem("p", "xfrm").add(newElem("a", "off", "x", "0", "y", "0"), newElem("a", "ext", "cx", "0", "cy", "0")))
	}
	tbl := newElem("a", "tbl")
	tbl.add(newElem("a", "tblPr", "firstRow", "1", "bandRow", "1"))
	grid := newElem("a", "tblGrid")
	for _, w := range t.Cols {
		if w < 0 {
			return nil, invalidf("negative column width")
		}
		grid.add(newElem("a", "gridCol", "w", strconv.FormatInt(w, 10)))
	}
	tbl.add(grid)
	for _, r := range t.Rows {
		tr := newElem("a", "tr", "h", strconv.FormatInt(r.H, 10))
		for _, c := range r.Cells {
			tc := newElem("a", "tc")
			setSpan(tc, "gridSpan", c.GridSpan)
			setSpan(tc, "rowSpan", c.RowSpan)
			setFlagAttr(tc, "hMerge", c.HMerge)
			setFlagAttr(tc, "vMerge", c.VMerge)
			tx := newTxBody("a")
			zero := TextBody{Paragraphs: []Paragraph{{}}}
			if len(c.Text.Paragraphs) == 0 {
				c.Text.Paragraphs = []Paragraph{{}}
			}
			if err := pc.patchBody(tx, zero, c.Text); err != nil {
				return nil, err
			}
			pr := newElem("a", "tcPr")
			tc.add(tx, pr)
			if err := pc.setCellPr(tc, TableCell{}, c); err != nil {
				return nil, err
			}
			tr.add(tc)
		}
		tbl.add(tr)
	}
	gd := newElem("a", "graphicData", "uri", "http://schemas.openxmlformats.org/drawingml/2006/table").add(tbl)
	gf.add(newElem("a", "graphic").add(gd))
	return gf, nil
}

func (pc *patchCtx) createGroup(n Shape) (*node, error) {
	g := newElem("p", "grpSp")
	g.add(newElem("p", "nvGrpSpPr").add(cNvPr(n.ID, n.Name, n.Hidden), newElem("p", "cNvGrpSpPr"), newElem("p", "nvPr")))
	g.add(newElem("p", "grpSpPr"))
	x := n.Xfrm
	if x == nil {
		x = &Transform{}
	}
	if x.ChX == nil || x.ChY == nil || x.ChCx == nil || x.ChCy == nil {
		c := *x
		c.ChX, c.ChY, c.ChCx, c.ChCy = &x.X, &x.Y, &x.Cx, &x.Cy
		x = &c
	}
	setXfrmOne(g, x)
	for _, ch := range n.Children {
		el, err := pc.placeShape(ch, n.ID)
		if err != nil {
			return nil, err
		}
		g.add(el)
	}
	return g, nil
}

// relIDs lists the relationship ids (r:id, r:embed...) used in the subtree, appending to out.
func relIDs(n *node, rootNS map[string]string, out []string) []string {
	for _, a := range n.attrs {
		if a.prefix != "" && a.prefix != "xmlns" && a.prefix != "xml" && rootNS[a.prefix] == nsR && a.value != "" {
			out = append(out, a.value)
		}
	}
	for _, k := range n.kids {
		if k.kind == kElem {
			out = relIDs(k, rootNS, out)
		}
	}
	return out
}

func (pc *patchCtx) createOpaque(n Shape) (*node, error) {
	if n.Opaque == nil || n.Opaque.Raw == "" {
		return nil, invalidf("opaque shape %d has no raw XML", n.ID)
	}
	if len(n.Opaque.Raw) > maxRawShape {
		return nil, tooLargef("opaque shape %d is larger than %d bytes", n.ID, maxRawShape)
	}
	el, err := parseXML([]byte(n.Opaque.Raw))
	if err != nil {
		return nil, err
	}
	if !isShapeElem(el) {
		return nil, invalidf("opaque shape %d is a <%s>, not a shape", n.ID, el.local)
	}
	ns := map[string]string{}
	for _, a := range el.attrs {
		if a.prefix == "xmlns" {
			ns[a.local] = a.value
		}
	}
	if _, ok := ns["r"]; !ok {
		ns["r"] = nsR
	}
	if rids := relIDs(el, ns, nil); len(rids) > 0 {
		// A shape that returns after its deletion was saved (an undo) refers to relationships the slide
		// still has, no longer used by any shape: it takes them over again.
		own := true
		for _, id := range rids {
			if pc.orphans[id] {
				continue
			}
			// one a save removed with its shape (media, picture, chart): back from the grave under its id
			if _, ok, err := pc.restoreRel(id, true, "image", "video", "audio", "media", "chart", "package"); err != nil {
				return nil, err
			} else if !ok {
				own = false
			}
		}
		if own {
			for _, id := range rids {
				delete(pc.orphans, id)
			}
		}
		if !own {
			return nil, unsupportedf("opaque shape %d refers to parts of its slide (chart, media, picture): it cannot be copied to another slide", n.ID)
		}
	}
	// the prefixes the element declares must be declared on the slide root with the same URI
	for _, a := range el.attrs {
		if a.prefix != "xmlns" {
			continue
		}
		have := ""
		for _, ra := range pc.root.attrs {
			if ra.prefix == "xmlns" && ra.local == a.local {
				have = ra.value
			}
		}
		if have != "" && have != a.value {
			return nil, unsupportedf("opaque shape %d uses the prefix %q for another namespace than the slide", n.ID, a.local)
		}
		if have == "" {
			pc.root.ensureNS(a.local, a.value)
		}
	}
	if c := cNvPrOf(el); c != nil && !el.is(nsMC, "AlternateContent") {
		c.setAttr("id", strconv.Itoa(n.ID))
		if n.Name != "" {
			c.setAttr("name", cleanText(n.Name))
		}
	}
	if n.Xfrm != nil {
		setXfrm(el, n.Xfrm)
	}
	return el, nil
}
