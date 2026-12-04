package docx

import (
	"strings"

	"clarae/apps/desktop/internal/office/opc"
)

// The codes of Result.Reasons: why a document opens read-only (ADR-0076 §4).
const (
	ReasonRevisions  = "revisions"  // tracked changes in the text or in the settings
	ReasonComments   = "comments"   // comments in the margin
	ReasonProtected  = "protected"  // documentProtection with enforcement
	ReasonSigned     = "signed"     // a digital signature
	ReasonTextBox    = "textbox"    // a text box or shape with text
	ReasonEquation   = "equation"   // Office Math
	ReasonColumns    = "columns"    // a section with several columns
	ReasonUnreadable = "unreadable" // settings.xml cannot be read, so protection is unknown
)

var revisionElements = map[string]bool{
	"ins": true, "del": true, "moveFrom": true, "moveTo": true, "rPrChange": true, "pPrChange": true,
	"sectPrChange": true, "tblPrChange": true, "tcPrChange": true, "trPrChange": true, "tblGridChange": true,
	"numberingChange": true, "cellIns": true, "cellDel": true, "cellMerge": true,
}

// scanReadOnly lists the reasons the document must not be rewritten, in a fixed order.
func (s *Session) scanReadOnly() []string {
	found := map[string]bool{}
	s.root.walk(func(e *xnode) {
		switch e.NS {
		case nsW:
			switch {
			case revisionElements[e.Local]:
				found[ReasonRevisions] = true
			case e.Local == "commentReference" || e.Local == "commentRangeStart":
				found[ReasonComments] = true
			case e.Local == "txbxContent":
				found[ReasonTextBox] = true
			case e.Local == "cols":
				if v, ok := e.wattr("num"); ok {
					if n, ok := atoiStrict(v); ok && n > 1 {
						found[ReasonColumns] = true
					}
				}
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
	// Comments part with at least one comment.
	if r, ok := findRel(s.pkg, s.docPt, "/comments"); ok {
		if t, ok := opc.ResolveTarget(s.docPt, r); ok {
			if b, err := s.pkg.ReadPart(t); err == nil {
				if cr, err := parseXML(b, maxDocXMLNode); err != nil || cr.child(nsW, "comment") != nil {
					found[ReasonComments] = true
				}
			}
		}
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
				if tr := st.child(nsW, "trackRevisions"); tr != nil {
					if v, ok := tr.wattr("val"); !ok || isTrue(v) {
						found[ReasonRevisions] = true
					}
				}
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
