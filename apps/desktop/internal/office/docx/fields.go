package docx

import (
	"encoding/json"
	"strings"
)

// fieldInfo is what the reader knows of a modelled field (a "field" node): kept in the store so that
// an unchanged field is written back as the original runs.
type fieldInfo struct {
	instr, result string
	marks         string // JSON of the marks of the node when it was read
	simple        bool   // a w:fldSimple (else a complex field)
}

const maxFieldInstr = 1024

// modelledField tells whether an instruction is one the engine models as a "field" node: the page
// number fields. Any other field (and every field that could reach outside the document, like
// INCLUDETEXT or DDE) stays an opaque atom.
func modelledField(instr string) bool {
	f := strings.Fields(instr)
	if len(f) == 0 || len(instr) > maxFieldInstr {
		return false
	}
	switch strings.ToUpper(f[0]) {
	case "PAGE", "NUMPAGES", "SECTIONPAGES":
		return true
	}
	return false
}

func marksJSON(ms []Mark) string {
	if len(ms) == 0 {
		return ""
	}
	b, _ := json.Marshal(ms)
	return string(b)
}

// parseComplexField reads the runs of a complex field that sit in one paragraph: begin, the
// instruction, optionally a separator and the result, end. ok is false for anything else (a nested
// field, a result that is not plain text).
func parseComplexField(nodes []*xnode) (instr, result string, rpr *xnode, ok bool) {
	phase := 0 // 0 before begin, 1 instruction, 2 result, 3 done
	var in, res strings.Builder
	var beginRPr, resultRPr *xnode
	for _, n := range nodes {
		if !n.is(nsW, "r") || phase == 3 {
			return "", "", nil, false
		}
		runRPr := n.child(nsW, "rPr")
		for _, c := range n.Kids {
			if c.isText() || c == runRPr {
				continue
			}
			switch {
			case c.is(nsW, "fldChar"):
				t, _ := c.wattr("fldCharType")
				switch {
				case t == "begin" && phase == 0:
					phase, beginRPr = 1, runRPr
				case t == "separate" && phase == 1:
					phase = 2
				case t == "end" && (phase == 1 || phase == 2):
					phase = 3
				default:
					return "", "", nil, false
				}
			case c.is(nsW, "instrText") && phase == 1:
				in.WriteString(textKids(c))
			case c.is(nsW, "t") && phase == 2:
				res.WriteString(textKids(c))
				if resultRPr == nil {
					resultRPr = runRPr
				}
			default:
				return "", "", nil, false
			}
		}
	}
	if phase != 3 {
		return "", "", nil, false
	}
	rpr = resultRPr
	if rpr == nil {
		rpr = beginRPr
	}
	return strings.TrimSpace(in.String()), res.String(), rpr, true
}

// field makes the node of a field made of runs, or the opaque atom when the engine does not model it.
func (r *reader) field(nodes []*xnode, base []Mark) *Node {
	instr, result, rpr, ok := parseComplexField(nodes)
	if !ok || !modelledField(instr) {
		return r.atom(nodes, "field", base)
	}
	return r.fieldNode(nodes, instr, result, rpr, false, base)
}

func (r *reader) fieldSimple(k *xnode, base []Mark) *Node {
	instr, _ := k.wattr("instr")
	instr = strings.TrimSpace(instr)
	if !modelledField(instr) {
		return r.atom([]*xnode{k}, "field", base)
	}
	var rpr *xnode
	var res strings.Builder
	for _, c := range k.Kids {
		if c.isText() || !c.is(nsW, "r") {
			return r.atom([]*xnode{k}, "field", base)
		}
		for _, x := range c.Kids {
			switch {
			case x.isText() || x.is(nsW, "rPr"):
			case x.is(nsW, "t"):
				res.WriteString(textKids(x))
				if rpr == nil {
					rpr = c.child(nsW, "rPr")
				}
			default:
				return r.atom([]*xnode{k}, "field", base)
			}
		}
	}
	return r.fieldNode([]*xnode{k}, instr, res.String(), rpr, true, base)
}

func (r *reader) fieldNode(nodes []*xnode, instr, result string, rpr *xnode, simple bool, base []Mark) *Node {
	marks := r.runMarks(rpr, base)
	n := &Node{Type: NodeField, Marks: marks}
	n.set("instr", instr)
	n.set("result", result)
	n.set("opaque", r.st.add(&entry{nodes: nodes, fld: &fieldInfo{instr: instr, result: result, marks: marksJSON(marks), simple: simple}}))
	return n
}

// field writes a "field" node: the original XML when nothing changed, else the field rebuilt.
func (w *writer) field(n *Node) ([]*xnode, error) {
	instr := strings.TrimSpace(n.str("instr"))
	if !modelledField(instr) || hasControl(instr) {
		return nil, invalid("the field instruction %q is not one the editor writes (PAGE, NUMPAGES, SECTIONPAGES)", clip(instr, 40))
	}
	result := n.str("result")
	if result == "" {
		result = "1"
	}
	tok := n.str("opaque")
	e := w.s.st.get(tok)
	if e != nil && e.fld != nil && !w.usedOnce[tok] {
		w.usedOnce[tok] = true
		if e.fld.instr == instr && e.fld.result == n.str("result") && e.fld.marks == marksJSON(n.Marks) {
			out := make([]*xnode, len(e.nodes))
			for i, x := range e.nodes {
				out[i] = x.clone()
			}
			return out, nil
		}
		if e.fld.simple && len(e.nodes) == 1 {
			fs := e.nodes[0].clone()
			setAttr(fs, nsW, w.b.apfx, "instr", " "+instr+" ")
			fs.Kids = []*xnode{w.run(n.Marks, w.b.text("t", result))}
			return []*xnode{fs}, nil
		}
	}
	fc := func(typ string) *xnode {
		return w.run(n.Marks, w.b.with(w.b.el("fldChar", "fldCharType", typ)))
	}
	return []*xnode{
		fc("begin"),
		w.run(n.Marks, w.b.text("instrText", " "+instr+" ")),
		fc("separate"),
		w.run(n.Marks, w.b.text("t", result)),
		fc("end"),
	}, nil
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}
