package pptx

import (
	"strconv"
	"strings"
)

func boolAttr(n *node, local string) *bool {
	v, ok := n.attr(local)
	if !ok {
		return nil
	}
	b := v == "1" || v == "true"
	return &b
}

func intAttr(n *node, local string) (int64, bool) {
	v, ok := n.attr(local)
	if !ok {
		return 0, false
	}
	i, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, false
	}
	return i, true
}

func i64p(v int64, ok bool) *int64 {
	if !ok {
		return nil
	}
	return &v
}

// readBullet reads the bullet choice of a paragraph properties element.
func readBullet(pPr *node) *Bullet {
	for _, k := range pPr.elems() {
		if k.space != nsA {
			continue
		}
		switch k.local {
		case "buNone":
			return &Bullet{Type: "none"}
		case "buChar":
			return &Bullet{Type: "char", Char: k.attrOr("char", "")}
		case "buAutoNum":
			return &Bullet{Type: "auto", Auto: k.attrOr("type", "")}
		}
	}
	return nil
}

// readLevel reads a:lvlNpPr (or a:pPr) with its default run properties as a style level.
func (t *theme) readLevel(pPr *node) TextLevel {
	var lv TextLevel
	if pPr == nil {
		return lv
	}
	lv.Align = pPr.attrOr("algn", "")
	lv.MarL = i64p(intAttr(pPr, "marL"))
	lv.Indent = i64p(intAttr(pPr, "indent"))
	lv.Bullet = readBullet(pPr)
	lv.LineSpacing = readSpacing(pPr.child(nsA, "lnSpc"))
	lv.SpaceBefore = readSpacing(pPr.child(nsA, "spcBef"))
	lv.SpaceAfter = readSpacing(pPr.child(nsA, "spcAft"))
	if d := pPr.child(nsA, "defRPr"); d != nil {
		if sz, ok := intAttr(d, "sz"); ok {
			lv.Size = int(sz)
		}
		lv.Bold = boolAttr(d, "b")
		lv.Italic = boolAttr(d, "i")
		if f := d.child(nsA, "solidFill"); f != nil {
			lv.Color = t.readColor(f)
		}
		if l := d.child(nsA, "latin"); l != nil {
			lv.Font = t.font(l.attrOr("typeface", ""))
		}
	}
	return lv
}

// readLstStyle reads a:lstStyle (or a master text style) into nine levels.
func (t *theme) readLstStyle(ls *node) [9]TextLevel {
	var out [9]TextLevel
	if ls == nil {
		return out
	}
	for i := 0; i < 9; i++ {
		if c := ls.child(nsA, "lvl"+strconv.Itoa(i+1)+"pPr"); c != nil {
			out[i] = t.readLevel(c)
		}
	}
	return out
}

// overlay copies what src sets over dst.
func (dst *TextLevel) overlay(src TextLevel) {
	if src.Size != 0 {
		dst.Size = src.Size
	}
	if src.Bold != nil {
		dst.Bold = src.Bold
	}
	if src.Italic != nil {
		dst.Italic = src.Italic
	}
	if src.Color != nil {
		dst.Color = src.Color
	}
	if src.Font != "" {
		dst.Font = src.Font
	}
	if src.Align != "" {
		dst.Align = src.Align
	}
	if src.MarL != nil {
		dst.MarL = src.MarL
	}
	if src.Indent != nil {
		dst.Indent = src.Indent
	}
	if src.Bullet != nil {
		dst.Bullet = src.Bullet
	}
	if src.LineSpacing != nil {
		dst.LineSpacing = src.LineSpacing
	}
	if src.SpaceBefore != nil {
		dst.SpaceBefore = src.SpaceBefore
	}
	if src.SpaceAfter != nil {
		dst.SpaceAfter = src.SpaceAfter
	}
}

// readRun reads a:r, a:br or a:fld; ok is false for anything else.
func (t *theme) readRun(r *node) (Run, bool) {
	var run Run
	switch {
	case r.is(nsA, "r"):
	case r.is(nsA, "br"):
		run.Break = true
	case r.is(nsA, "fld"):
		run.Field = r.attrOr("type", "field")
	default:
		return run, false
	}
	if !run.Break {
		run.Text = r.child(nsA, "t").textContent()
	}
	if rp := r.child(nsA, "rPr"); rp != nil {
		run.Bold = boolAttr(rp, "b")
		run.Italic = boolAttr(rp, "i")
		if u, ok := rp.attr("u"); ok {
			b := u != "none"
			run.Underline = &b
		}
		if s, ok := rp.attr("strike"); ok {
			b := s != "noStrike"
			run.Strike = &b
		}
		if sz, ok := intAttr(rp, "sz"); ok {
			run.Size = int(sz)
		}
		if f := rp.child(nsA, "solidFill"); f != nil {
			run.Color = t.readColor(f)
		}
		if l := rp.child(nsA, "latin"); l != nil {
			run.Font = l.attrOr("typeface", "")
		}
	}
	return run, true
}

// readSpacing reads a:lnSpc, a:spcBef or a:spcAft: nil when it is absent or has neither form.
func readSpacing(n *node) *Spacing {
	if n == nil {
		return nil
	}
	if p := n.child(nsA, "spcPct"); p != nil {
		if v, ok := attrInt(p, "val"); ok {
			return &Spacing{Pct: &v}
		}
	}
	if p := n.child(nsA, "spcPts"); p != nil {
		if v, ok := attrInt(p, "val"); ok {
			return &Spacing{Pts: &v}
		}
	}
	return nil
}

func (t *theme) readParagraph(p *node) Paragraph {
	para := Paragraph{Runs: []Run{}}
	if pPr := p.child(nsA, "pPr"); pPr != nil {
		para.Align = pPr.attrOr("algn", "")
		if l, ok := intAttr(pPr, "lvl"); ok && l >= 0 && l <= 8 {
			para.Level = int(l)
		}
		para.MarL = i64p(intAttr(pPr, "marL"))
		para.Indent = i64p(intAttr(pPr, "indent"))
		para.Bullet = readBullet(pPr)
		para.LineSpacing = readSpacing(pPr.child(nsA, "lnSpc"))
		para.SpaceBefore = readSpacing(pPr.child(nsA, "spcBef"))
		para.SpaceAfter = readSpacing(pPr.child(nsA, "spcAft"))
	}
	for _, k := range p.elems() {
		if run, ok := t.readRun(k); ok {
			para.Runs = append(para.Runs, run)
		}
	}
	return para
}

// readTextBody reads p:txBody or a:txBody.
func (t *theme) readTextBody(tx *node) *TextBody {
	if tx == nil {
		return nil
	}
	tb := &TextBody{Paragraphs: []Paragraph{}}
	if bp := tx.child(nsA, "bodyPr"); bp != nil {
		tb.Anchor = bp.attrOr("anchor", "")
		tb.Wrap = bp.attrOr("wrap", "")
		switch {
		case bp.child(nsA, "normAutofit") != nil:
			tb.Autofit = "shrink"
		case bp.child(nsA, "spAutoFit") != nil:
			tb.Autofit = "resize"
		case bp.child(nsA, "noAutofit") != nil:
			tb.Autofit = "none"
		}
	}
	for _, p := range tx.childrenNamed(nsA, "p") {
		tb.Paragraphs = append(tb.Paragraphs, t.readParagraph(p))
	}
	return tb
}

// plainText is the text of a paragraph element: runs joined, breaks as newlines.
func plainText(p *node) string {
	var sb strings.Builder
	for _, k := range p.elems() {
		switch {
		case k.is(nsA, "r"), k.is(nsA, "fld"):
			sb.WriteString(k.child(nsA, "t").textContent())
		case k.is(nsA, "br"):
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}
