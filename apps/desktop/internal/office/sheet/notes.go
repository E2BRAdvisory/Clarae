package sheet

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"clarae/apps/desktop/internal/office/sheet/xlsx"
)

// NoteDTO is a note (a legacy comment) of a cell.
type NoteDTO struct {
	Author  string `json:"author"`
	Text    string `json:"text"`
	Visible bool   `json:"visible,omitempty"` // shown all the time, not only under the pointer
}

// ThreadCommentDTO is one entry of a threaded comment.
type ThreadCommentDTO struct {
	Author string `json:"author,omitempty"`
	Text   string `json:"text"`
	Time   string `json:"time,omitempty"` // as the file writes it (ISO 8601)
}

// ThreadDTO is a threaded comment with its replies. The editor shows it and keeps it; it does not edit it.
type ThreadDTO struct {
	Done     bool               `json:"done,omitempty"`
	Comments []ThreadCommentDTO `json:"comments"`
}

// NoteInfo is a note or a threaded comment of a sheet with its cell.
type NoteInfo struct {
	R      int        `json:"r"`
	C      int        `json:"c"`
	Note   *NoteDTO   `json:"note,omitempty"`
	Thread *ThreadDTO `json:"thread,omitempty"`
}

// DefaultNoteAuthor is the author of a note whose command names none.
const DefaultNoteAuthor = "Clarae"

// MaxNoteText is the longest text of a note, in characters (Excel's 32,767).
const MaxNoteText = 32767

func threadDTO(t xlsx.Thread) *ThreadDTO {
	d := &ThreadDTO{Done: t.Done, Comments: []ThreadCommentDTO{}}
	for _, c := range t.Comments {
		d.Comments = append(d.Comments, ThreadCommentDTO{Author: c.Author, Text: c.Text, Time: c.Time})
	}
	return d
}

func noteDTO(n xlsx.Note) *NoteDTO {
	return &NoteDTO{Author: n.Author, Text: n.Text, Visible: n.Visible}
}

// Notes lists the notes and the threaded comments of a sheet, in reading order.
func (s *Session) Notes(sheetName string) ([]NoteInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return nil, err
	}
	sh, err := s.sheetNamed(sheetName)
	if err != nil {
		return nil, err
	}
	out := []NoteInfo{}
	seen := map[uint64]int{}
	for _, n := range sh.Notes() {
		seen[xlsx.Key(n.Row, n.Col)] = len(out)
		info := NoteInfo{R: n.Row, C: n.Col, Note: noteDTO(n)}
		if n.Thread {
			info.Note = nil
		}
		out = append(out, info)
	}
	for _, t := range sh.Threads() {
		if i, ok := seen[xlsx.Key(t.Row, t.Col)]; ok {
			out[i].Thread = threadDTO(t)
			continue
		}
		out = append(out, NoteInfo{R: t.Row, C: t.Col, Thread: threadDTO(t)})
	}
	sortNoteInfos(out)
	return out, nil
}

func sortNoteInfos(l []NoteInfo) {
	for i := 1; i < len(l); i++ {
		for j := i; j > 0 && (l[j].R < l[j-1].R || (l[j].R == l[j-1].R && l[j].C < l[j-1].C)); j-- {
			l[j], l[j-1] = l[j-1], l[j]
		}
	}
}

// opNote runs addNote, editNote, deleteNote and showNote.
func (s *Session) opNote(op Op, rep *report) error {
	if err := checkCell(op.Row, op.Col); err != nil {
		return err
	}
	sh, err := s.sheetNamed(op.Sheet)
	if err != nil {
		return err
	}
	if err := sh.NotesEditable(); err != nil {
		return err
	}
	if s.wb.Strict {
		return fmt.Errorf("unsupported: notes in a Strict Open XML workbook")
	}
	if _, th := sh.ThreadAt(op.Row, op.Col); th {
		return fmt.Errorf("unsupported: the cell has a threaded comment, which the editor shows but does not change")
	}
	cur, exists := sh.NoteAt(op.Row, op.Col)
	if exists && cur.Thread {
		return fmt.Errorf("unsupported: the cell has a threaded comment, which the editor shows but does not change")
	}
	text := op.Value
	if utf8.RuneCountInString(text) > MaxNoteText {
		return fmt.Errorf("too-large: a note has at most %d characters", MaxNoteText)
	}
	if strings.ContainsRune(op.Author, 0) || utf8.RuneCountInString(op.Author) > 255 {
		return fmt.Errorf("invalid-document: bad note author")
	}
	notes := sh.Notes()
	index := -1
	for i, n := range notes {
		if n.Row == op.Row && n.Col == op.Col {
			index = i
		}
	}
	switch op.Op {
	case "addNote":
		if exists {
			return fmt.Errorf("invalid-document: the cell has a note already (use editNote)")
		}
		if strings.TrimSpace(text) == "" {
			return fmt.Errorf("invalid-document: the note is empty")
		}
		if len(notes) >= xlsx.MaxNotes {
			return fmt.Errorf("too-large: a sheet has at most %d notes", xlsx.MaxNotes)
		}
		author := op.Author
		if author == "" {
			author = DefaultNoteAuthor
		}
		n := xlsx.NewNote(op.Row, op.Col, author, text)
		if op.Visible != nil {
			n = n.Show(*op.Visible)
		}
		notes = append(notes, n)
	case "editNote":
		if !exists {
			return fmt.Errorf("invalid-document: the cell has no note")
		}
		if strings.TrimSpace(text) == "" {
			return fmt.Errorf("invalid-document: the note is empty (use deleteNote)")
		}
		author := op.Author
		if author == "" {
			author = cur.Author
		}
		notes[index] = cur.Edit(author, text)
	case "deleteNote":
		if !exists {
			return fmt.Errorf("invalid-document: the cell has no note")
		}
		notes = append(notes[:index:index], notes[index+1:]...)
	case "showNote":
		if !exists {
			return fmt.Errorf("invalid-document: the cell has no note")
		}
		on := true
		if op.Visible != nil {
			on = *op.Visible
		}
		notes[index] = cur.Show(on)
	}
	s.touchMeta(sh)
	sh.SetNotes(notes)
	rep.mark(sh, op.Row, op.Col)
	rep.notesChanged = true
	return nil
}

// moveNoteLines follows the lines of a sort or of removeDuplicates: the notes of the line src[i] go to
// the line pos[i] (rows, or columns if cols) inside the block r; the notes of the lines that receive
// nothing stay where they are.
func (s *Session) moveNoteLines(sh *xlsx.Sheet, r xlsx.Rect, cols bool, pos, src []int) {
	if !sh.HasNotes() || sh.NotesEditable() != nil {
		return
	}
	lineOf := func(n xlsx.Note) (line, across int) {
		if cols {
			return n.Col, n.Row
		}
		return n.Row, n.Col
	}
	lo, hi := r.C1, r.C2
	if cols {
		lo, hi = r.R1, r.R2
	}
	moving := map[int]int{} // source line -> destination line
	touched := map[int]bool{}
	for i, from := range src {
		if from != pos[i] {
			moving[from] = pos[i]
			touched[from], touched[pos[i]] = true, true
		}
	}
	if len(moving) == 0 {
		return
	}
	var out, carried []xlsx.Note
	for _, n := range sh.Notes() {
		line, across := lineOf(n)
		if !touched[line] || across < lo || across > hi || n.Thread {
			out = append(out, n)
			continue
		}
		if dst, ok := moving[line]; ok {
			if cols {
				carried = append(carried, n.MoveTo(n.Row, dst))
			} else {
				carried = append(carried, n.MoveTo(dst, n.Col))
			}
		}
	}
	s.touchMeta(sh)
	sh.SetNotes(append(out, carried...))
}

// moveNotes moves the notes of the cells of src (on sheet from) to the cells at (dr, dc) away on sheet
// to, taking away the notes that lie in the target; with cut the notes leave the source, otherwise they
// are copied. Threaded comments stay where they are.
func (s *Session) moveNotes(from, to *xlsx.Sheet, src xlsx.Rect, dr, dc int, cut bool) {
	if !from.HasNotes() && !to.HasNotes() {
		return
	}
	dst := xlsx.Rect{R1: src.R1 + dr, C1: src.C1 + dc, R2: src.R2 + dr, C2: src.C2 + dc}
	if from.NotesEditable() != nil || to.NotesEditable() != nil {
		return
	}
	var carried []xlsx.Note
	for _, n := range from.Notes() {
		if src.Contains(n.Row, n.Col) && !n.Thread {
			carried = append(carried, n.MoveTo(n.Row+dr, n.Col+dc))
		}
	}
	if len(carried) == 0 && !to.HasNotes() && (!cut || !from.HasNotes()) {
		return
	}
	s.touchMeta(to)
	if from != to {
		s.touchMeta(from)
	}
	keep := func(sh *xlsx.Sheet, drop func(xlsx.Note) bool) []xlsx.Note {
		var out []xlsx.Note
		for _, n := range sh.Notes() {
			if !drop(n) {
				out = append(out, n)
			}
		}
		return out
	}
	// the notes the destination loses
	toNotes := keep(to, func(n xlsx.Note) bool { return dst.Contains(n.Row, n.Col) && !n.Thread })
	if cut {
		if from == to {
			toNotes = keep(to, func(n xlsx.Note) bool { return (src.Contains(n.Row, n.Col) || dst.Contains(n.Row, n.Col)) && !n.Thread })
		} else {
			from.SetNotes(keep(from, func(n xlsx.Note) bool { return src.Contains(n.Row, n.Col) && !n.Thread }))
		}
	}
	to.SetNotes(append(toNotes, carried...))
}
