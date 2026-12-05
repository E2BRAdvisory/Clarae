package docx

import (
	"strings"

	"clarae/apps/desktop/internal/office/opc"
)

// The codes of Result.Reasons: why a document opens read-only (ADR-0076 §4).
const (
	ReasonRevisions = "revisions" // tracked changes the engine does not model (section, table, cell and grid changes)
	ReasonComments  = "comments"  // a comments part the engine cannot read or model
	ReasonProtected = "protected" // documentProtection with enforcement
	ReasonSigned    = "signed"    // a digital signature
	ReasonTextBox   = "textbox"   // a text box or shape with text
	ReasonEquation  = "equation"  // Office Math
	// ReasonColumns is no longer produced (ADR-0083 decision 5): a section with several columns is edited in
	// one column, its w:cols is kept as it is. The code stays for the frontends that know it.
	ReasonColumns    = "columns"
	ReasonUnreadable = "unreadable" // settings.xml cannot be read, so protection is unknown
)

// revisionElements are the tracked changes the engine does not model, which keep a document read-only.
// The modelled ones (w:ins, w:del, w:moveFrom, w:moveTo, w:rPrChange, w:pPrChange, the revisions of a
// table row and w:cellIns, w:cellDel) are not in it; see revisions.go.
var revisionElements = map[string]bool{
	"sectPrChange": true, "tblPrChange": true, "tcPrChange": true, "trPrChange": true, "tblGridChange": true,
	"numberingChange": true, "cellMerge": true,
}

// hasCommentAnchors tells whether a part has comment ranges or references.
func hasCommentAnchors(root *xnode) bool {
	found := false
	root.walk(func(e *xnode) {
		if e.NS == nsW && (e.Local == "commentReference" || e.Local == "commentRangeStart" || e.Local == "commentRangeEnd") {
			found = true
		}
	})
	return found
}

// scanReadOnly lists the reasons the document must not be rewritten, in a fixed order.
func (s *Session) scanReadOnly() []string {
	found := map[string]bool{}
	walkReasons(s.root, found)
	return s.scanParts(found)
}

// walkReasons marks the reasons for read-only the elements of a part give.
func walkReasons(root *xnode, found map[string]bool) {
	root.walk(func(e *xnode) {
		switch e.NS {
		case nsW:
			switch {
			case revisionElements[e.Local]:
				found[ReasonRevisions] = true
			case e.Local == "txbxContent":
				found[ReasonTextBox] = true
			}
		case nsWPS:
			if e.Local == "txbx" {
				found[ReasonTextBox] = true
			}
		case nsV:
			if e.Local == "textbox" {
				found[ReasonTextBox] = true
			}
		case nsM:
			if e.Local == "oMath" || e.Local == "oMathPara" {
				found[ReasonEquation] = true
			}
		}
	})
}

// scanParts adds the reasons the other parts of the package give and returns all of them in order.
func (s *Session) scanParts(found map[string]bool) []string {
	// A comments part the engine cannot read or model (readComments).
	if s.cmtBad {
		found[ReasonComments] = true
	}
	// Settings: track changes on, protection.
	if r, ok := findRel(s.pkg, s.docPt, "/settings"); ok {
		if t, ok := opc.ResolveTarget(s.docPt, r); ok && s.pkg.Has(t) {
			b, err := s.pkg.ReadPart(t)
			var st *xnode
			if err == nil {
				st, err = parseXML(b, maxDocXMLNode)
			}
			if err != nil || st == nil || !st.is(nsW, "settings") {
				found[ReasonUnreadable] = true
			} else {
				s.track = flagOn(st.child(nsW, "trackRevisions"))
				if dp := st.child(nsW, "documentProtection"); dp != nil {
					if v, ok := dp.wattr("enforcement"); ok && isTrue(v) && v != "" {
						found[ReasonProtected] = true
					}
				}
			}
		}
	}
	// Digital signatures.
	for _, n := range s.pkg.Names() {
		if strings.HasPrefix(strings.ToLower(n), "_xmlsignatures/") {
			found[ReasonSigned] = true
		}
	}
	if rels, err := s.pkg.Rels(""); err == nil {
		for _, r := range rels {
			if strings.Contains(r.Type, "/digital-signature/") {
				found[ReasonSigned] = true
			}
		}
	}
	var out []string
	for _, c := range []string{ReasonRevisions, ReasonComments, ReasonProtected, ReasonSigned, ReasonTextBox, ReasonEquation, ReasonColumns, ReasonUnreadable} {
		if found[c] {
			out = append(out, c)
		}
	}
	return out
}
