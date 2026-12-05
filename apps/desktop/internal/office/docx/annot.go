package docx

import "encoding/json"

func jsonText(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

// maxAnnotation is the largest w:id the document, its comments and its notes have on any element: the
// revisions the editor adds get ids above it.
func (s *Session) maxAnnotation() int {
	m := 0
	scan := func(root *xnode) {
		root.walk(func(e *xnode) {
			if v, ok := e.wattr("id"); ok {
				if n, ok := atoiStrict(v); ok && n > m && n < maxAnnoID {
					m = n
				}
			}
		})
	}
	scan(s.root)
	if s.cmt != nil {
		scan(s.cmt.root)
	}
	for _, np := range s.notes {
		scan(np.root)
	}
	if s.hf != nil {
		for _, sl := range s.hf.slots {
			if sl.root != nil {
				scan(sl.root)
			}
		}
	}
	return m
}

// notesDiffer tells whether the notes SaveWith is given change anything: a new note, or a note whose
// document differs from what was read.
func (s *Session) notesDiffer(chk *notesCheck) bool {
	for _, kind := range noteKinds {
		np := s.notes[kind]
		for _, pn := range chk.notes[kind] {
			if pn.isNew || np == nil || np.slots[pn.wid] == nil || np.slots[pn.wid].baseline != pn.canon {
				return true
			}
		}
	}
	return false
}
