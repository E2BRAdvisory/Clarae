package pptx

import (
	"crypto/rand"
	"fmt"
	"strconv"
	"strings"
)

func newTxBody(prefix string) *node {
	tx := newElem(prefix, "txBody")
	tx.add(newElem("a", "bodyPr"), newElem("a", "lstStyle"), newElem("a", "p"))
	return tx
}

func newGUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("{%X-%X-%X-%X-%X}", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// expandRuns turns newlines inside run text into break runs, so the model can carry "a\nb".
func expandRuns(in []Run) []Run {
	need := false
	for _, r := range in {
		if !r.Break && strings.ContainsAny(r.Text, "\n\r\v") {
			need = true
			break
		}
	}
	if !need {
		return in
	}
	var out []Run
	for _, r := range in {
		if r.Break || r.Field != "" || !strings.ContainsAny(r.Text, "\n\r\v") {
			out = append(out, r)
			continue
		}
		text := strings.NewReplacer("\r\n", "\n", "\r", "\n", "\v", "\n").Replace(r.Text)
		for i, part := range strings.Split(text, "\n") {
			if i > 0 {
				br := r
				br.Text, br.Break = "", true
				out = append(out, br)
			}
			if part != "" {
				seg := r
				seg.Text = part
				out = append(out, seg)
			}
		}
	}
	return out
}

// patchBody brings a txBody (p: or a:) in line with nw; orig is what it was read as. Paragraphs and
// runs that did not change keep their elements, so their unknown attributes and children survive.
func (pc *patchCtx) patchBody(tx *node, orig, nw TextBody) error {
	bp := tx.child(nsA, "bodyPr")
	if bp == nil {
		bp = newElem("a", "bodyPr")
		tx.kids = append([]*node{bp}, tx.kids...)
	}
	setOpt := func(name, v, ov string) {
		if v == ov {
			return
		}
		if v == "" {
			bp.delAttr(name)
		} else {
			bp.setAttr(name, v)
		}
	}
	setOpt("anchor", nw.Anchor, orig.Anchor)
	setOpt("wrap", nw.Wrap, orig.Wrap)
	if nw.Autofit != orig.Autofit {
		var e *node
		switch nw.Autofit {
		case "shrink":
			e = newElem("a", "normAutofit")
		case "resize":
			e = newElem("a", "spAutoFit")
		case "none":
			e = newElem("a", "noAutofit")
		case "":
		default:
			return invalidf("unknown autofit %q", nw.Autofit)
		}
		bp.setChild(e, autofitSet, orderBody)
	}
	ps := tx.childrenNamed(nsA, "p")
	var others []*node
	for _, k := range tx.kids {
		if k.kind == kElem && !k.is(nsA, "p") && k != bp {
			others = append(others, k)
		}
	}
	var paras []*node
	for i, np := range nw.Paragraphs {
		switch {
		case i < len(ps) && i < len(orig.Paragraphs):
			if !same(orig.Paragraphs[i], np) {
				if err := pc.patchParagraph(ps[i], orig.Paragraphs[i], np); err != nil {
					return err
				}
			}
			paras = append(paras, ps[i])
		default:
			p := newElem("a", "p")
			if len(ps) > 0 { // a new paragraph continues the formatting of the last one
				base := ps[len(ps)-1]
				if pPr := base.child(nsA, "pPr"); pPr != nil {
					p.add(pPr.clone())
				}
				if e := base.child(nsA, "endParaRPr"); e != nil {
					p.add(e.clone())
				}
			}
			if err := pc.patchParagraph(p, pc.th.readParagraph(p), np); err != nil {
				return err
			}
			paras = append(paras, p)
		}
	}
	if len(paras) == 0 { // a txBody needs a paragraph
		paras = append(paras, newElem("a", "p"))
	}
	tx.kids = append(append([]*node{bp}, others...), paras...)
	return nil
}

// spacingNode builds a:lnSpc, a:spcBef or a:spcAft from a spacing with exactly one form set.
func spacingNode(name string, s *Spacing) (*node, error) {
	switch {
	case s.Pct != nil && s.Pts == nil:
		if *s.Pct < 0 || *s.Pct > 13200000 {
			return nil, invalidf("%s: %d%% out of range", name, *s.Pct)
		}
		return newElem("a", name).add(newElem("a", "spcPct", "val", strconv.Itoa(*s.Pct))), nil
	case s.Pts != nil && s.Pct == nil:
		if *s.Pts < 0 || *s.Pts > 158400 {
			return nil, invalidf("%s: %d points out of range", name, *s.Pts)
		}
		return newElem("a", name).add(newElem("a", "spcPts", "val", strconv.Itoa(*s.Pts))), nil
	}
	return nil, invalidf("%s needs exactly one of pct and pts", name)
}

func isRunLike(k *node) bool {
	return k.is(nsA, "r") || k.is(nsA, "br") || k.is(nsA, "fld")
}

func (pc *patchCtx) patchParagraph(p *node, orig, nw Paragraph) error {
	if nw.Level < 0 || nw.Level > 8 {
		return invalidf("paragraph level %d out of range", nw.Level)
	}
	pPr := p.child(nsA, "pPr")
	getPPr := func() *node {
		if pPr == nil {
			pPr = newElem("a", "pPr")
			p.kids = append([]*node{pPr}, p.kids...)
		}
		return pPr
	}
	if nw.Align != orig.Align {
		if nw.Align == "" {
			if pPr != nil {
				pPr.delAttr("algn")
			}
		} else {
			getPPr().setAttr("algn", nw.Align)
		}
	}
	if nw.Level != orig.Level {
		if nw.Level == 0 {
			if pPr != nil {
				pPr.delAttr("lvl")
			}
		} else {
			getPPr().setAttr("lvl", strconv.Itoa(nw.Level))
		}
	}
	for _, f := range []struct {
		name string
		n, o *int64
	}{{"marL", nw.MarL, orig.MarL}, {"indent", nw.Indent, orig.Indent}} {
		if (f.n == nil) != (f.o == nil) || (f.n != nil && *f.n != *f.o) {
			if f.n == nil {
				if pPr != nil {
					pPr.delAttr(f.name)
				}
			} else {
				getPPr().setAttr(f.name, strconv.FormatInt(*f.n, 10))
			}
		}
	}
	if !same(nw.Bullet, orig.Bullet) {
		var b *node
		if nw.Bullet != nil {
			switch nw.Bullet.Type {
			case "none":
				b = newElem("a", "buNone")
			case "char":
				b = newElem("a", "buChar", "char", cleanText(nw.Bullet.Char))
			case "auto":
				b = newElem("a", "buAutoNum", "type", cleanText(nw.Bullet.Auto))
			default:
				return invalidf("unknown bullet type %q", nw.Bullet.Type)
			}
		}
		getPPr().setChild(b, bulletKids, orderPPr)
	}
	for _, sp := range []struct {
		name string
		n, o *Spacing
	}{{"lnSpc", nw.LineSpacing, orig.LineSpacing}, {"spcBef", nw.SpaceBefore, orig.SpaceBefore}, {"spcAft", nw.SpaceAfter, orig.SpaceAfter}} {
		if same(sp.n, sp.o) {
			continue
		}
		var e *node
		if sp.n != nil {
			var err error
			if e, err = spacingNode(sp.name, sp.n); err != nil {
				return err
			}
		}
		if e == nil && pPr == nil {
			continue
		}
		getPPr().setChild(e, []string{sp.name}, orderPPr)
	}
	// runs
	var runNodes []*node
	for _, k := range p.kids {
		if isRunLike(k) {
			runNodes = append(runNodes, k)
		}
	}
	oldRuns := expandRuns(orig.Runs)
	newRuns := expandRuns(nw.Runs)
	var built []*node
	for j, nr := range newRuns {
		if j < len(runNodes) && j < len(oldRuns) {
			or := oldRuns[j]
			if same(or, nr) {
				built = append(built, runNodes[j])
				continue
			}
			if or.Break == nr.Break && (or.Field != "") == (nr.Field != "") {
				if err := pc.patchRun(runNodes[j], or, nr); err != nil {
					return err
				}
				built = append(built, runNodes[j])
				continue
			}
		}
		// a new run continues the formatting of the one before it (or of the first one)
		var base *node
		switch {
		case len(built) > 0:
			base = built[len(built)-1]
		case len(runNodes) > 0:
			base = runNodes[0]
		}
		el, baseRun := pc.makeRun(nr, base)
		if err := pc.patchRun(el, baseRun, nr); err != nil {
			return err
		}
		built = append(built, el)
	}
	// reassemble: the new runs where the first old run was, the other children where they were
	var kids []*node
	placed := false
	for _, k := range p.kids {
		if isRunLike(k) {
			if !placed {
				kids = append(kids, built...)
				placed = true
			}
			continue
		}
		if k.is(nsA, "endParaRPr") && !placed {
			kids = append(kids, built...)
			placed = true
		}
		kids = append(kids, k)
	}
	if !placed {
		kids = append(kids, built...)
	}
	p.kids = kids
	return nil
}

// makeRun builds the element of a run that has no counterpart, with the character properties of
// base, and returns what base read as (so the patch only applies the differences).
func (pc *patchCtx) makeRun(r Run, base *node) (*node, Run) {
	var el *node
	switch {
	case r.Break:
		el = newElem("a", "br")
	case r.Field != "":
		el = newElem("a", "fld", "id", newGUID(), "type", cleanText(r.Field))
		el.add(newElem("a", "t"))
	default:
		el = newElem("a", "r")
		el.add(newElem("a", "t"))
	}
	var baseRun Run
	if base != nil {
		if rp := base.child(nsA, "rPr"); rp != nil {
			el.kids = append([]*node{rp.clone()}, el.kids...)
		}
		baseRun, _ = pc.th.readRun(base)
		baseRun.Text, baseRun.Break, baseRun.Field = "", false, ""
	}
	return el, baseRun
}

func (pc *patchCtx) patchRun(el *node, o, n Run) error {
	if !n.Break {
		t := el.child(nsA, "t")
		if t == nil {
			t = newElem("a", "t")
			el.add(t)
		}
		t.kids = []*node{newText(n.Text)}
		if n.Text == "" {
			t.kids = nil
		}
	}
	rPr := el.child(nsA, "rPr")
	get := func() *node {
		if rPr == nil {
			rPr = newElem("a", "rPr")
			el.kids = append([]*node{rPr}, el.kids...)
		}
		return rPr
	}
	setFlag := func(name string, n, o *bool, on, off string) {
		if ptrEq(n, o) {
			return
		}
		switch {
		case n == nil:
			if rPr != nil {
				rPr.delAttr(name)
			}
		case name == "b" || name == "i":
			get().setAttr(name, onOff(*n))
		case *n:
			get().setAttr(name, on)
		default:
			get().setAttr(name, off)
		}
	}
	setFlag("b", n.Bold, o.Bold, "1", "0")
	setFlag("i", n.Italic, o.Italic, "1", "0")
	setFlag("u", n.Underline, o.Underline, "sng", "none")
	setFlag("strike", n.Strike, o.Strike, "sngStrike", "noStrike")
	if n.Size != o.Size {
		if n.Size <= 0 {
			if rPr != nil {
				rPr.delAttr("sz")
			}
		} else {
			if n.Size > 400000 {
				return invalidf("font size %d out of range", n.Size)
			}
			get().setAttr("sz", strconv.Itoa(n.Size))
		}
	}
	if !same(n.Color, o.Color) {
		if n.Color == nil {
			if rPr != nil {
				rPr.setChild(nil, fillNames, orderRPr)
			}
		} else {
			c, err := pc.colorNode(n.Color)
			if err != nil {
				return err
			}
			get().setChild(newElem("a", "solidFill").add(c), fillNames, orderRPr)
		}
	}
	if n.Font != o.Font {
		if n.Font == "" {
			if rPr != nil {
				rPr.setChild(nil, []string{"latin"}, orderRPr)
			}
		} else {
			get().setChild(newElem("a", "latin", "typeface", cleanText(n.Font)), []string{"latin"}, orderRPr)
		}
	}
	return nil
}
