package pptx

import (
	"strconv"
	"strings"
)

// The transition and the animations of a slide are read for display (SlideInfo) and never written:
// their XML stays as the file has it.

const maxBuilds = 5000

func attrInt(n *node, local string) (int, bool) {
	v, ok := intAttr(n, local)
	if !ok || v < -1<<31 || v > 1<<31-1 {
		return 0, false
	}
	return int(v), true
}

// foreignAttr returns an attribute that has a namespace prefix (p14:dur) by its local name.
func foreignAttr(n *node, local string) (string, bool) {
	for _, a := range n.attrs {
		if a.local == local && a.prefix != "" && a.prefix != "xmlns" {
			return a.value, true
		}
	}
	return "", false
}

// transitionNodes finds the p:transition of a slide: a direct child, or the ones of the branches of an
// mc:AlternateContent. The Fallback branch is the format every reader knows.
func transitionNodes(root *node) (fallback *node, other []*node) {
	if t := root.child(nsP, "transition"); t != nil {
		return t, nil
	}
	for _, ac := range root.childrenNamed(nsMC, "AlternateContent") {
		for _, br := range ac.elems() {
			if br.space != nsMC {
				continue
			}
			for _, t := range br.elems() {
				if !t.is(nsP, "transition") {
					continue
				}
				if br.local == "Fallback" && fallback == nil {
					fallback = t
				} else {
					other = append(other, t)
				}
			}
		}
	}
	return fallback, other
}

// readTransition simplifies the transition of a slide: nil when it has none.
func readTransition(root *node) *Transition {
	fb, other := transitionNodes(root)
	all := append([]*node{}, other...)
	primary := fb
	if primary != nil {
		all = append([]*node{primary}, all...)
	} else if len(other) > 0 {
		primary = other[0]
	}
	if primary == nil {
		return nil
	}
	tr := &Transition{Type: TransCut, AdvanceOnClick: true}
	var eff *node
	for _, k := range primary.elems() {
		if k.local == "sndAc" || k.local == "extLst" {
			continue
		}
		eff = k
		break
	}
	if eff != nil {
		tr.Effect = eff.local
		tr.Type = TransOther
		if eff.space == nsP {
			switch eff.local {
			case "fade", "push", "wipe", "split", "cover", "zoom", "cut":
				tr.Type = eff.local
			case "pull":
				tr.Type = TransUncover
			}
		}
		switch tr.Type {
		case TransPush, TransWipe, TransCover, TransUncover:
			tr.Dir = eff.attrOr("dir", "l")
		case TransSplit:
			tr.Dir = eff.attrOr("dir", "out")
			tr.Orient = eff.attrOr("orient", "horz")
		case TransZoom:
			tr.Dir = eff.attrOr("dir", "in")
		}
	}
	// the real effect of an alternate content is the first branch the reader does not know
	if fb != nil && len(other) > 0 {
		for _, k := range other[0].elems() {
			if k.local != "sndAc" && k.local != "extLst" {
				tr.Effect = k.local
				break
			}
		}
	}
	tr.DurationMs = speedMs(primary.attrOr("spd", "fast"))
	for _, t := range all {
		if v, ok := foreignAttr(t, "dur"); ok {
			if d, err := strconv.Atoi(v); err == nil && d >= 0 && d <= 3_600_000 {
				tr.DurationMs = d
				break
			}
		}
	}
	if b := boolAttr(primary, "advClick"); b != nil {
		tr.AdvanceOnClick = *b
	}
	if v, ok := attrInt(primary, "advTm"); ok && v >= 0 {
		tr.AdvanceAfterMs = &v
	}
	return tr
}

func speedMs(s string) int {
	switch s {
	case "slow":
		return 1000
	case "med":
		return 750
	}
	return 500
}

// readBuilds reads the main animation sequence of a slide as a flat, ordered list of steps.
func readBuilds(root *node) []Build {
	tm := root.child(nsP, "timing")
	if tm == nil {
		return nil
	}
	var main *node
	var find func(n *node)
	find = func(n *node) {
		if main != nil || n.kind != kElem {
			return
		}
		if n.is(nsP, "cTn") && n.attrOr("nodeType", "") == "mainSeq" {
			main = n
			return
		}
		for _, k := range n.kids {
			find(k)
		}
	}
	find(tm.child(nsP, "tnLst"))
	if main == nil {
		return nil
	}
	var out []Build
	var walk func(n *node)
	walk = func(n *node) {
		for _, k := range n.elems() {
			if len(out) >= maxBuilds {
				return
			}
			switch {
			case k.is(nsP, "cTn"):
				if _, isEffect := k.attr("presetClass"); isEffect {
					if b, ok := readBuild(k); ok {
						out = append(out, b)
					}
					continue
				}
				walk(k)
			case k.is(nsP, "par"), k.is(nsP, "seq"), k.is(nsP, "childTnLst"):
				walk(k)
			}
		}
	}
	walk(main.child(nsP, "childTnLst"))
	return out
}

func readBuild(ct *node) (Build, bool) {
	var b Build
	switch ct.attrOr("presetClass", "") {
	case "entr":
		b.Kind = BuildEntrance
	case "exit":
		b.Kind = BuildExit
	case "emph":
		b.Kind = BuildEmphasis
	case "path":
		b.Kind = BuildPath
	default:
		return b, false
	}
	switch ct.attrOr("nodeType", "clickEffect") {
	case "withEffect":
		b.Trigger = TriggerWith
	case "afterEffect":
		b.Trigger = TriggerAfter
	default:
		b.Trigger = TriggerClick
	}
	// target, behaviors and durations: one walk over the subtree
	var tgt *node
	var filters, attrs []string
	maxDur := 0
	var walk func(n *node, top bool)
	walk = func(n *node, top bool) {
		if n.kind != kElem {
			return
		}
		switch {
		case n.is(nsP, "spTgt"):
			if tgt == nil {
				tgt = n
			}
		case n.is(nsP, "animEffect"):
			filters = append(filters, n.attrOr("filter", ""))
		case n.is(nsP, "attrName"):
			attrs = append(attrs, strings.TrimSpace(n.textContent()))
		case n.is(nsP, "cTn") && !top:
			if d, ok := attrInt(n, "dur"); ok && d > maxDur {
				maxDur = d
			}
		}
		for _, k := range n.kids {
			walk(k, false)
		}
	}
	walk(ct, true)
	if tgt == nil {
		return b, false
	}
	id, ok := attrInt(tgt, "spid")
	if !ok || id <= 0 {
		return b, false
	}
	b.ShapeID = id
	if tx := tgt.child(nsP, "txEl"); tx != nil {
		b.Paragraph = true
		if rg := tx.child(nsP, "pRg"); rg != nil {
			if v, ok := attrInt(rg, "st"); ok && v >= 0 {
				b.ParaStart = &v
			}
			if v, ok := attrInt(rg, "end"); ok && v >= 0 {
				b.ParaEnd = &v
			}
		}
	}
	for _, c := range ct.child(nsP, "stCondLst").childrenNamed(nsP, "cond") {
		if d, ok := attrInt(c, "delay"); ok && d > 0 {
			b.DelayMs = d
			break
		}
	}
	b.Effect = EffectOther
	if b.Kind == BuildEntrance || b.Kind == BuildExit {
		b.Effect, b.Dir = buildEffect(ct, filters, attrs)
	}
	if b.Effect != EffectAppear {
		b.DurationMs = maxDur
	}
	return b, true
}

func buildEffect(ct *node, filters, attrs []string) (string, string) {
	has := func(name string) bool {
		for _, a := range attrs {
			if a == name {
				return true
			}
		}
		return false
	}
	filter := ""
	if len(filters) > 0 {
		filter = filters[0]
	}
	switch {
	case has("ppt_w") || has("ppt_h"):
		return EffectZoom, ""
	case strings.HasPrefix(filter, "wipe"):
		dir := ""
		if i := strings.IndexByte(filter, '('); i >= 0 {
			switch strings.TrimSuffix(filter[i+1:], ")") {
			case "left":
				dir = "l"
			case "right":
				dir = "r"
			case "up":
				dir = "u"
			case "down":
				dir = "d"
			}
		}
		return EffectWipe, dir
	case strings.HasPrefix(filter, "fade"):
		return EffectFade, ""
	case has("ppt_x") || has("ppt_y"):
		dir := ""
		if st, ok := attrInt(ct, "presetSubtype"); ok {
			switch st {
			case 1:
				dir = "u"
			case 2:
				dir = "r"
			case 4:
				dir = "d"
			case 8:
				dir = "l"
			}
		}
		return EffectFly, dir
	case has("style.visibility") && len(filters) == 0 && len(attrs) == 1:
		return EffectAppear, ""
	}
	return EffectOther, ""
}
