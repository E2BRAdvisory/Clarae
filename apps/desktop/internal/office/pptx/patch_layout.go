package pptx

// Changing the layout of a slide and resetting it to its layout (ADR-0080).

// remapPlaceholders points the placeholders of a slide at those of its new layout: each takes the type
// and index of the placeholder of the layout it matches (by index within the same class, else by
// type), so that it goes on inheriting position and formatting. A placeholder the layout has no
// counterpart for keeps its content and what it had; none is added or removed.
func remapPlaceholders(tree *node, l *layoutData) {
	used := map[*node]bool{}
	for _, sp := range tree.childrenNamed(nsP, "sp") {
		ph := phOf(sp)
		if ph == nil {
			continue
		}
		var cands []*node
		for _, c := range l.phs {
			if !used[c] {
				cands = append(cands, c)
			}
		}
		tgt := matchPh(cands, ph)
		if tgt == nil {
			continue
		}
		used[tgt] = true
		from := tgt.path("p:nvSpPr", "p:nvPr", "p:ph")
		to := sp.path("p:nvSpPr", "p:nvPr", "p:ph")
		for _, name := range []string{"type", "idx"} {
			if v, ok := from.attr(name); ok {
				to.setAttr(name, v)
			} else {
				to.delAttr(name)
			}
		}
	}
}

// resetPlaceholders gives the placeholders of a slide that its layout (or master) has a counterpart for
// back what they inherit: geometry, fill, outline and effects, the text body settings, the list style
// and the character and paragraph formatting written on them. The text itself stays.
func resetPlaceholders(tree *node, l *layoutData) {
	for _, sp := range tree.childrenNamed(nsP, "sp") {
		ph := phOf(sp)
		if ph == nil || (matchPh(l.phs, ph) == nil && matchPh(l.master.phs, ph) == nil) {
			continue
		}
		resetPlaceholder(sp)
	}
}

var (
	resetPPrKids = []string{"lnSpc", "spcBef", "spcAft", "buClrTx", "buClr", "buSzTx", "buSzPct", "buSzPts", "buFontTx", "buFont", "buNone", "buAutoNum", "buChar", "buBlip", "tabLst", "defRPr"}
	resetRPrKids = []string{"ln", "noFill", "solidFill", "gradFill", "blipFill", "pattFill", "grpFill", "effectLst", "effectDag", "highlight", "uLnTx", "uLn", "uFillTx", "uFill", "latin", "ea", "cs", "sym"}
	resetRPrAttr = []string{"sz", "b", "i", "u", "strike", "cap", "spc", "baseline", "kern", "normalizeH"}
)

func dropKids(n *node, names []string) {
	if n == nil {
		return
	}
	n.setChild(nil, names, nil)
}

func resetPlaceholder(sp *node) {
	if spPr := sp.child(nsP, "spPr"); spPr != nil {
		dropKids(spPr, []string{"xfrm", "ln", "effectLst", "effectDag"})
		dropKids(spPr, fillNames)
	}
	tx := sp.child(nsP, "txBody")
	if tx == nil {
		return
	}
	if bp := tx.child(nsA, "bodyPr"); bp != nil {
		kept := bp.attrs[:0:0]
		for _, a := range bp.attrs {
			if a.prefix != "" { // xmlns declarations and foreign attributes are not settings
				kept = append(kept, a)
			}
		}
		bp.attrs = kept
		dropKids(bp, autofitSet)
	}
	if ls := tx.child(nsA, "lstStyle"); ls != nil {
		ls.kids = nil
	}
	for _, p := range tx.childrenNamed(nsA, "p") {
		if pPr := p.child(nsA, "pPr"); pPr != nil {
			for _, a := range []string{"marL", "marR", "indent", "algn"} {
				pPr.delAttr(a)
			}
			dropKids(pPr, resetPPrKids)
		}
		for _, k := range p.elems() {
			switch {
			case k.is(nsA, "endParaRPr"):
				resetRPr(k)
			case isRunLike(k):
				resetRPr(k.child(nsA, "rPr"))
			}
		}
	}
}

func resetRPr(r *node) {
	if r == nil {
		return
	}
	for _, a := range resetRPrAttr {
		r.delAttr(a)
	}
	dropKids(r, resetRPrKids)
}
