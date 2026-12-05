package docx

import (
	"math"
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/opc"
)

const (
	nsGraphicPic = "http://schemas.openxmlformats.org/drawingml/2006/picture"
	maxImagePt   = 20000.0
)

func (w *writer) imageRel(rid string) (opc.Relationship, bool) {
	for _, r := range w.rels {
		if r.ID == rid {
			return r, true
		}
	}
	// A picture the session holds back (inserted, saved without, then restored by an undo).
	if st := w.s.stash[rid]; st != nil {
		w.rels = append(w.rels, st.rel)
		w.relsDirty = true
		if w.restored == nil {
			w.restored = map[string]struct{}{}
		}
		w.restored[rid] = struct{}{}
		return st.rel, true
	}
	return opc.Relationship{}, false
}

// image writes an image node: the original drawing with the new relationship, size and description
// when the node came from the file, a new inline picture otherwise.
func (w *writer) image(n *Node) (*xnode, error) {
	if w.noImages {
		return nil, unsupported("a picture in a header or footer")
	}
	rid := n.str("rId")
	rel, ok := w.imageRel(rid)
	if !ok || !strings.HasSuffix(rel.Type, "/image") || strings.EqualFold(rel.TargetMode, "External") {
		return nil, invalid("an image refers to %q, which is not an embedded image of the document", rid)
	}
	w.usedImgs[rid] = true
	cx, cy := int64(0), int64(0)
	if v, ok := n.num("width"); ok && v > 0 {
		cx = int64(math.Round(math.Min(v, maxImagePt) * emuPerPt))
	}
	if v, ok := n.num("height"); ok && v > 0 {
		cy = int64(math.Round(math.Min(v, maxImagePt) * emuPerPt))
	}
	alt := n.str("alt")
	tok := n.str("opaque")
	if e := w.s.st.get(tok); e != nil && len(e.nodes) == 1 {
		again := w.usedRuns["i:"+tok]
		w.usedRuns["i:"+tok] = true
		run := e.nodes[0].clone()
		var drawing *xnode
		for _, k := range run.Kids {
			if k.is(nsW, "drawing") {
				drawing = k
			}
		}
		if drawing != nil {
			w.patchDrawing(drawing, rid, cx, cy, alt, again)
			return run, nil
		}
	}
	if cx == 0 || cy == 0 {
		cx, cy = 100*emuPerPt, 100*emuPerPt
	}
	return w.newPicture(rid, cx, cy, alt, rel.Target), nil
}

func (w *writer) patchDrawing(drawing *xnode, rid string, cx, cy int64, alt string, again bool) {
	drawing.walk(func(e *xnode) {
		switch {
		case e.is(nsA, "blip"):
			setAttr(e, nsR, w.rp(), "embed", rid)
		case e.is(nsWP, "extent") && cx > 0 && cy > 0:
			setAttr(e, "", "", "cx", strconv.FormatInt(cx, 10))
			setAttr(e, "", "", "cy", strconv.FormatInt(cy, 10))
		case e.is(nsWP, "docPr"):
			if alt != "" || attrOf(e, "descr") != "" {
				setAttr(e, "", "", "descr", alt)
			}
			if again {
				setAttr(e, "", "", "id", strconv.Itoa(w.newDocPr()))
			}
		case e.is(nsA, "ext") && cx > 0 && cy > 0:
			// the size inside the picture shape's transform
			if _, ok := e.attr("", "cx"); ok {
				setAttr(e, "", "", "cx", strconv.FormatInt(cx, 10))
				setAttr(e, "", "", "cy", strconv.FormatInt(cy, 10))
			}
		}
	})
}

func (w *writer) newDocPr() int {
	id := w.nextDocPr
	w.nextDocPr++
	return id
}

func xel(ns, prefix, local string, kv ...string) *xnode {
	n := &xnode{Prefix: prefix, Local: local, NS: ns}
	for i := 0; i+1 < len(kv); i += 2 {
		n.Attr = append(n.Attr, xattr{Local: kv[i], Value: kv[i+1]})
	}
	return n
}

func decl(n *xnode, prefix, ns string) *xnode {
	n.Attr = append([]xattr{{Prefix: "xmlns", Local: prefix, Value: ns}}, n.Attr...)
	return n
}

func with(n *xnode, kids ...*xnode) *xnode {
	n.Kids = append(n.Kids, kids...)
	return n
}

// newPicture builds the w:r of a new inline picture, as Word writes it.
func (w *writer) newPicture(rid string, cx, cy int64, alt, target string) *xnode {
	scx, scy := strconv.FormatInt(cx, 10), strconv.FormatInt(cy, 10)
	name := target
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	id := strconv.Itoa(w.newDocPr())
	blip := xel(nsA, "a", "blip")
	blip.Attr = append(blip.Attr, xattr{Prefix: "xmlns", Local: w.rp(), Value: nsR}, xattr{Prefix: w.rp(), Local: "embed", NS: nsR, Value: rid})
	pic := decl(with(xel(nsPic, "pic", "pic"),
		with(xel(nsPic, "pic", "nvPicPr"),
			xel(nsPic, "pic", "cNvPr", "id", "0", "name", name, "descr", alt),
			xel(nsPic, "pic", "cNvPicPr")),
		with(xel(nsPic, "pic", "blipFill"), blip, with(xel(nsA, "a", "stretch"), xel(nsA, "a", "fillRect"))),
		with(xel(nsPic, "pic", "spPr"),
			with(xel(nsA, "a", "xfrm"), xel(nsA, "a", "off", "x", "0", "y", "0"), xel(nsA, "a", "ext", "cx", scx, "cy", scy)),
			with(xel(nsA, "a", "prstGeom", "prst", "rect"), xel(nsA, "a", "avLst")))),
		"pic", nsPic)
	graphic := decl(with(xel(nsA, "a", "graphic"),
		with(xel(nsA, "a", "graphicData", "uri", nsGraphicPic), pic)), "a", nsA)
	inline := decl(with(xel(nsWP, "wp", "inline", "distT", "0", "distB", "0", "distL", "0", "distR", "0"),
		xel(nsWP, "wp", "extent", "cx", scx, "cy", scy),
		xel(nsWP, "wp", "docPr", "id", id, "name", "Picture "+id, "descr", alt),
		with(xel(nsWP, "wp", "cNvGraphicFramePr"), decl(xel(nsA, "a", "graphicFrameLocks", "noChangeAspect", "1"), "a", nsA)),
		graphic), "wp", nsWP)
	return with(w.b.el("r"), with(w.b.el("drawing"), inline))
}
