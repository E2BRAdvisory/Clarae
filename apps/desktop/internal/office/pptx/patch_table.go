package pptx

import "strconv"

const maxTableCells = 100_000

func tblOf(el *node) *node {
	return el.child(nsA, "graphic").child(nsA, "graphicData").child(nsA, "tbl")
}

// dropIDs removes the extLst of a cloned row or column: its ids (a16:rowId, a16:colId) must stay unique.
func dropExt(n *node) *node {
	c := n.clone()
	kept := c.kids[:0:0]
	for _, k := range c.kids {
		if !k.is(nsA, "extLst") {
			kept = append(kept, k)
		}
	}
	c.kids = kept
	return c
}

func setSpan(tc *node, name string, v int) {
	if v > 1 {
		tc.setAttr(name, strconv.Itoa(v))
	} else {
		tc.delAttr(name)
	}
}

func setFlagAttr(tc *node, name string, v bool) {
	if v {
		tc.setAttr(name, "1")
	} else {
		tc.delAttr(name)
	}
}

func (pc *patchCtx) patchCell(tc *node, o, n TableCell) error {
	if same(o, n) {
		return nil
	}
	setSpan(tc, "gridSpan", n.GridSpan)
	setSpan(tc, "rowSpan", n.RowSpan)
	setFlagAttr(tc, "hMerge", n.HMerge)
	setFlagAttr(tc, "vMerge", n.VMerge)
	if err := pc.setCellPr(tc, o, n); err != nil {
		return err
	}
	tx := tc.child(nsA, "txBody")
	if tx == nil {
		tx = newTxBody("a")
		tc.kids = append([]*node{tx}, tc.kids...)
	}
	var ot TextBody
	if tb := pc.th.readTextBody(tx); tb != nil {
		ot = *tb
	}
	return pc.patchBody(tx, ot, n.Text)
}

func border(b *CellBorders, name string) *Line {
	if b == nil {
		return nil
	}
	return *b.slot(name)
}

var orderTc = []string{"txBody", "tcPr", "extLst"}

// setCellPr writes the fill and the borders of a cell (a:tcPr), what differs from o.
func (pc *patchCtx) setCellPr(tc *node, o, n TableCell) error {
	pr := tc.child(nsA, "tcPr")
	get := func() *node {
		if pr == nil {
			pr = newElem("a", "tcPr")
			tc.insertOrdered(pr, orderTc)
		}
		return pr
	}
	if !same(o.Fill, n.Fill) && (pr != nil || n.Fill != nil) {
		if err := pc.setFillIn(get(), orderTcPr, o.Fill, n.Fill); err != nil {
			return err
		}
	}
	for _, name := range cellBorderNames {
		ol, nl := border(o.Borders, name), border(n.Borders, name)
		if same(ol, nl) || (pr == nil && nl == nil) {
			continue
		}
		if err := pc.setLineIn(get(), name, orderTcPr, ol, nl); err != nil {
			return err
		}
	}
	return nil
}

func (pc *patchCtx) patchTable(el *node, o, n Table) error {
	tbl := tblOf(el)
	if tbl == nil {
		return invalidf("table without a:tbl")
	}
	if len(n.Cols) == 0 || len(n.Rows) == 0 || len(n.Cols)*len(n.Rows) > maxTableCells {
		return invalidf("a table needs between 1 and %d cells", maxTableCells)
	}
	grid := tbl.child(nsA, "tblGrid")
	if grid == nil {
		return invalidf("table without a grid")
	}
	cols := grid.childrenNamed(nsA, "gridCol")
	if len(cols) == 0 {
		return invalidf("table with no columns")
	}
	var gk []*node
	for i, w := range n.Cols {
		var c *node
		if i < len(cols) {
			c = cols[i]
		} else {
			c = dropExt(cols[len(cols)-1])
		}
		if w < 0 {
			return invalidf("negative column width")
		}
		c.setAttr("w", strconv.FormatInt(w, 10))
		gk = append(gk, c)
	}
	grid.kids = gk
	rows := tbl.childrenNamed(nsA, "tr")
	if len(rows) == 0 {
		return invalidf("table with no rows")
	}
	var rk []*node
	for i, nr := range n.Rows {
		var tr *node
		var or TableRow
		if i < len(rows) {
			tr = rows[i]
			if i < len(o.Rows) {
				or = o.Rows[i]
			}
		} else {
			tr = dropExt(rows[len(rows)-1])
			// a new row starts empty: read what the clone holds as its original
			or = TableRow{H: 0}
			for _, tc := range tr.childrenNamed(nsA, "tc") {
				or.Cells = append(or.Cells, pc.th.readCell(tc))
			}
		}
		if nr.H != or.H || i >= len(rows) {
			tr.setAttr("h", strconv.FormatInt(nr.H, 10))
		}
		tcs := tr.childrenNamed(nsA, "tc")
		if len(tcs) == 0 {
			return invalidf("table row with no cells")
		}
		var ck []*node
		for j, nc := range nr.Cells {
			var tc *node
			var oc TableCell
			if j < len(tcs) {
				tc = tcs[j]
				if j < len(or.Cells) {
					oc = or.Cells[j]
				}
			} else {
				tc = tcs[len(tcs)-1].clone()
				oc = pc.th.readCell(tc)
			}
			if err := pc.patchCell(tc, oc, nc); err != nil {
				return err
			}
			ck = append(ck, tc)
		}
		// cells first, then whatever else the row holds, the extension list last
		var other, ext []*node
		for _, k := range tr.kids {
			switch {
			case k.is(nsA, "tc"), k.kind != kElem:
			case k.is(nsA, "extLst"):
				ext = append(ext, k)
			default:
				other = append(other, k)
			}
		}
		kids := append(append(append([]*node{}, ck...), other...), ext...)
		tr.kids = kids
		rk = append(rk, tr)
	}
	var kids []*node
	for _, k := range tbl.kids {
		if k.kind == kElem && !k.is(nsA, "tr") {
			kids = append(kids, k)
		}
	}
	tbl.kids = append(append([]*node{}, kids...), rk...)
	return nil
}
