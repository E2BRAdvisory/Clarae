package pptx

import "strings"

// Animations of deleted shapes (ADR-0080, M45). A shape that a save deletes takes its animations
// with it: the effects that target it leave p:timing and its entries leave p:bldLst, and the timing
// that stays is kept consistent: no empty click step, no step that waits a time that is no longer
// there, and a click group whose first effect went starts with its next effect. A slide whose
// shapes are all kept never has its p:timing touched.

// cNvPrIDs collects the ids of the shapes under tree (every p:cNvPr, at any depth).
func cNvPrIDs(tree *node) map[int]bool {
	out := map[int]bool{}
	var walk func(n *node)
	walk = func(n *node) {
		for _, k := range n.kids {
			if k.kind != kElem {
				continue
			}
			if k.is(nsP, "cNvPr") {
				if id, ok := attrInt(k, "id"); ok {
					out[id] = true
				}
				continue
			}
			walk(k)
		}
	}
	walk(tree)
	return out
}

// timingTargets lists the shape ids the subtree animates (p:spTgt and p:inkTgt).
func timingTargets(n *node, out *[]int) {
	for _, k := range n.kids {
		if k.kind != kElem {
			continue
		}
		if k.is(nsP, "spTgt") || k.is(nsP, "inkTgt") {
			if id, ok := attrInt(k, "spid"); ok {
				*out = append(*out, id)
			}
		}
		timingTargets(k, out)
	}
}

// isEffectPar is a p:par that holds one animation effect (its cTn has a preset class or an effect node type).
func isEffectPar(n *node) bool {
	if !n.is(nsP, "par") {
		return false
	}
	ct := n.child(nsP, "cTn")
	if ct == nil {
		return false
	}
	if _, ok := ct.attr("presetClass"); ok {
		return true
	}
	return strings.HasSuffix(ct.attrOr("nodeType", ""), "Effect")
}

// onlyGone tells whether the subtree has targets and all of them are deleted shapes.
func onlyGone(n *node, gone map[int]bool) bool {
	if n == nil {
		return false
	}
	var ids []int
	timingTargets(n, &ids)
	if len(ids) == 0 {
		return false
	}
	for _, id := range ids {
		if !gone[id] {
			return false
		}
	}
	return true
}

// goneIDs are the ids in before that are not in after.
func goneIDs(before, after map[int]bool) map[int]bool {
	out := map[int]bool{}
	for id := range before {
		if !after[id] {
			out[id] = true
		}
	}
	return out
}

func childList(par *node) *node { return par.child(nsP, "cTn").child(nsP, "childTnLst") }

// pruneTiming removes from the time node list the effects that animate only deleted shapes (and the
// wrappers they leave empty); it reports whether it removed anything.
func pruneTiming(list *node, gone map[int]bool) bool {
	changed := false
	kids := list.kids[:0:0]
	for _, k := range list.kids {
		if k.kind != kElem {
			kids = append(kids, k)
			continue
		}
		switch {
		case goneMediaNode(k, gone):
			changed = true
			continue
		case isEffectPar(k):
			if onlyGone(k, gone) {
				changed = true
				continue
			}
		case k.is(nsP, "par"):
			if cl := childList(k); cl != nil {
				had := len(cl.elems()) > 0
				if pruneTiming(cl, gone) {
					changed = true
					if had && len(cl.elems()) == 0 {
						continue
					}
				}
			}
		case k.is(nsP, "seq"):
			ct := k.child(nsP, "cTn")
			if ct.attrOr("nodeType", "") == "interactiveSeq" {
				// its trigger is a shape: with the shape gone the sequence has no meaning
				if onlyGone(ct.child(nsP, "stCondLst"), gone) {
					changed = true
					continue
				}
			}
			if cl := ct.child(nsP, "childTnLst"); cl != nil {
				had := len(cl.elems()) > 0
				if pruneTiming(cl, gone) {
					changed = true
					if had && len(cl.elems()) == 0 {
						switch ct.attrOr("nodeType", "") {
						case "interactiveSeq":
							continue
						case "mainSeq":
							// an emptied main sequence next to an interactive one is dropped, not left as an empty list
							if len(list.childrenNamed(nsP, "seq")) > 1 {
								continue
							}
						}
					}
				}
			}
		}
		kids = append(kids, k)
	}
	list.kids = kids
	return changed
}

// condDelay returns the numeric delay of the first condition of a start list that has one.
func condDelay(cTn *node) (*node, int, bool) {
	for _, c := range cTn.child(nsP, "stCondLst").childrenNamed(nsP, "cond") {
		if v, ok := attrInt(c, "delay"); ok {
			return c, v, true
		}
	}
	return nil, 0, false
}

// mainSeqList finds the child list of the main sequence.
func mainSeqList(tm *node) *node {
	var found *node
	var walk func(n *node)
	walk = func(n *node) {
		if found != nil || n.kind != kElem {
			return
		}
		if n.is(nsP, "cTn") && n.attrOr("nodeType", "") == "mainSeq" {
			found = n.child(nsP, "childTnLst")
			return
		}
		for _, k := range n.kids {
			walk(k)
		}
	}
	walk(tm.child(nsP, "tnLst"))
	return found
}

// firstEffect returns the first effect par of a subtree, in document order.
func firstEffect(n *node) *node {
	for _, k := range n.kids {
		if k.kind != kElem {
			continue
		}
		if isEffectPar(k) {
			return k
		}
		if e := firstEffect(k); e != nil {
			return e
		}
	}
	return nil
}

type clickGroup struct {
	par    *node
	first  *node   // the first effect before the removal
	inners []*node // the steps (inner pars) before the removal
	delays []int
}

// dropTimingFor removes the animations of the shapes in gone from the p:timing of a slide root and
// reports whether it changed anything.
func dropTimingFor(root *node, gone map[int]bool) bool {
	tm := root.child(nsP, "timing")
	if tm == nil || len(gone) == 0 {
		return false
	}
	changed := false
	if bl := tm.child(nsP, "bldLst"); bl != nil {
		kids := bl.kids[:0:0]
		for _, k := range bl.kids {
			if k.kind == kElem {
				if id, ok := attrInt(k, "spid"); ok && gone[id] {
					changed = true
					continue
				}
			}
			kids = append(kids, k)
		}
		bl.kids = kids
		if len(bl.elems()) == 0 && changed {
			tm.removeKid(bl)
		}
	}
	// the click steps of the main sequence, as they were
	var groups []*clickGroup
	ml := mainSeqList(tm)
	if ml != nil {
		for _, p := range ml.childrenNamed(nsP, "par") {
			g := &clickGroup{par: p, first: firstEffect(p)}
			if cl := childList(p); cl != nil {
				for _, in := range cl.childrenNamed(nsP, "par") {
					d := -1
					if ct := in.child(nsP, "cTn"); ct != nil {
						if _, v, ok := condDelay(ct); ok {
							d = v
						}
					}
					g.inners = append(g.inners, in)
					g.delays = append(g.delays, d)
				}
			}
			groups = append(groups, g)
		}
	}
	if tl := tm.child(nsP, "tnLst"); tl != nil && pruneTiming(tl, gone) {
		changed = true
	}
	if !changed {
		return false
	}
	for _, g := range groups {
		cl := childList(g.par)
		if cl == nil || !containsNode(ml, g.par) {
			continue
		}
		// a step that went takes its time with it: the later steps start that much earlier
		shift := 0
		for i, in := range g.inners {
			if !containsNode(cl, in) {
				if i+1 < len(g.inners) && g.delays[i] >= 0 && g.delays[i+1] > g.delays[i] {
					shift += g.delays[i+1] - g.delays[i]
				}
				continue
			}
			if shift > 0 && g.delays[i] >= 0 {
				if c, _, ok := condDelay(in.child(nsP, "cTn")); ok {
					nd := g.delays[i] - shift
					if nd < 0 {
						nd = 0
					}
					c.setAttr("delay", itoa(int64(nd)))
				}
			}
		}
		// the click that started the group is gone: its first effect now starts it
		if g.first != nil && !containsNode(g.par, g.first) {
			if e := firstEffect(g.par); e != nil {
				ct := e.child(nsP, "cTn")
				wct := g.par.child(nsP, "cTn")
				if ct.attrOr("nodeType", "") != "clickEffect" && waitsForClick(wct) {
					ct.setAttr("nodeType", "clickEffect")
				}
			}
		}
	}
	// nothing is animated any more: no timing at all, as a slide that never had one
	var left []int
	timingTargets(tm, &left)
	if len(left) == 0 && ml != nil && len(ml.elems()) == 0 && tm.child(nsP, "bldLst") == nil {
		onlyTn := true
		for _, k := range tm.elems() {
			if !k.is(nsP, "tnLst") {
				onlyTn = false
			}
		}
		if onlyTn {
			root.removeKid(tm)
		}
	}
	return true
}

// waitsForClick tells whether a group starts on a click: an indefinite start and no automatic start.
func waitsForClick(cTn *node) bool {
	indefinite := false
	for _, c := range cTn.child(nsP, "stCondLst").childrenNamed(nsP, "cond") {
		if c.attrOr("evt", "") == "onBegin" {
			return false
		}
		if c.attrOr("delay", "") == "indefinite" {
			indefinite = true
		}
	}
	return indefinite
}

// containsNode tells whether target is in the subtree of n (n itself included).
func containsNode(n, target *node) bool {
	if n == nil {
		return false
	}
	if n == target {
		return true
	}
	for _, k := range n.kids {
		if k.kind == kElem && containsNode(k, target) {
			return true
		}
	}
	return false
}
