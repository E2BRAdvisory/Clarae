package xlsx

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"clarae/apps/desktop/internal/office/opc"
)

// Note is a legacy comment of a cell (§18.7): an author and a text, with a flag for the shape that
// keeps it on view. The rich text of the file is reduced to its characters; a note nobody edits is
// written back with its original runs.
type Note struct {
	Row, Col int
	Author   string
	Text     string
	Visible  bool // shown all the time (the shape is not hidden)
	// Thread marks the placeholder of a threaded comment: it is read only and the real text is in
	// Sheet.Threads.
	Thread bool

	prefixed bool   // the first run is the bold "Author:" line, which is not part of Text
	raw      []byte // the original <comment> element while the note is unchanged
	shape    int    // index in the original VML shapes, -1 for none
	origRow  int
	origCol  int
	origText string
	origAuth string
	origVis  bool
}

// ThreadComment is one entry of a threaded comment.
type ThreadComment struct {
	Author string
	Text   string
	Time   string
}

// Thread is a threaded comment (the modern comments) with its replies. The editor reads it and keeps
// it as it is.
type Thread struct {
	Row, Col int
	Done     bool
	Comments []ThreadComment
}

const (
	relComments = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/comments"
	relVML      = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/vmlDrawing"
	ctComments  = "application/vnd.openxmlformats-officedocument.spreadsheetml.comments+xml"
	ctVML       = "application/vnd.openxmlformats-officedocument.vmlDrawing"
	// MaxNotes caps the notes read from a sheet.
	MaxNotes = 100_000
)

type vmlShape struct {
	raw      string
	row, col int
	note     bool
}

type vmlDoc struct {
	head, tail string
	shapes     []vmlShape
}

// notesState is what a sheet remembers about its comment parts; it is never changed after the sheet is
// read (the notes themselves are Sheet.notes).
type notesState struct {
	commentsPart string
	vmlPart      string
	vml          *vmlDoc
	threads      []Thread
	// why is not empty when the notes cannot be edited (a shape that is not a note, a part that does not
	// parse): the editor still shows them and the file keeps them.
	why string
}

var shapeRe = regexp.MustCompile(`(?s)<(?:\w+:)?shape\b.*?</(?:\w+:)?shape>`)
var vmlRowRe = regexp.MustCompile(`<(?:\w+:)?Row>\s*(\d+)\s*</(?:\w+:)?Row>`)
var vmlColRe = regexp.MustCompile(`<(?:\w+:)?Column>\s*(\d+)\s*</(?:\w+:)?Column>`)
var vmlAnchorRe = regexp.MustCompile(`(<(?:\w+:)?Anchor>)([^<]*)(</(?:\w+:)?Anchor>)`)
var vmlVisibleRe = regexp.MustCompile(`<(?:\w+:)?Visible\s*/>|<(?:\w+:)?Visible>[^<]*</(?:\w+:)?Visible>`)
var vmlStyleVisRe = regexp.MustCompile(`visibility:\s*(?:hidden|visible)`)
var vmlClientOpen = regexp.MustCompile(`<(?:\w+:)?ClientData[^>]*>`)

func parseVML(data []byte) *vmlDoc {
	s := string(data)
	locs := shapeRe.FindAllStringIndex(s, -1)
	d := &vmlDoc{}
	if len(locs) == 0 {
		d.head = s
		return d
	}
	d.head, d.tail = s[:locs[0][0]], s[locs[len(locs)-1][1]:]
	// What lies between two shapes stays with the shape that precedes it.
	for i, l := range locs {
		end := l[1]
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		raw := s[l[0]:end]
		sh := vmlShape{raw: raw, row: -1, col: -1}
		if m := vmlClientOpen.FindString(raw); m != "" {
			sh.note = strings.Contains(m, "ObjectType=\"Note\"")
		}
		if m := vmlRowRe.FindStringSubmatch(raw); m != nil {
			sh.row, _ = strconv.Atoi(m[1])
		}
		if m := vmlColRe.FindStringSubmatch(raw); m != nil {
			sh.col, _ = strconv.Atoi(m[1])
		}
		d.shapes = append(d.shapes, sh)
	}
	return d
}

// loadNotes reads the comments, the VML shapes and the threaded comments of a sheet.
func (wb *Workbook) loadNotes(s *Sheet, rels []opc.Relationship) {
	st := &notesState{}
	var threadPart string
	for _, r := range rels {
		t, ok := opc.ResolveTarget(s.Part, r)
		if !ok {
			continue
		}
		switch {
		case r.Type == relComments:
			st.commentsPart = t
		case r.Type == relVML:
			if s.legacyRID == "" || s.legacyRID == r.ID {
				st.vmlPart = t
			}
		case strings.HasSuffix(r.Type, "/threadedComment"):
			threadPart = t
		}
	}
	s.nst = st
	if st.commentsPart == "" && st.vmlPart == "" && threadPart == "" {
		return
	}
	if st.commentsPart == "" || st.vmlPart == "" {
		if st.commentsPart != "" || (st.vmlPart != "" && s.legacyRID != "") {
			st.why = "the comments of this sheet are in a structure the editor does not read"
		}
		if st.commentsPart == "" {
			st.vmlPart = ""
		}
	}
	if st.commentsPart != "" {
		data, err := wb.pkg.ReadPart(st.commentsPart)
		if err == nil {
			s.notes, err = parseComments(data)
		}
		if err != nil {
			st.why = "the comments of this sheet cannot be read: " + err.Error()
			s.notes = nil
		}
	}
	if st.vmlPart != "" && wb.pkg.Has(st.vmlPart) {
		data, err := wb.pkg.ReadPart(st.vmlPart)
		if err != nil {
			st.why = "the drawing of the comments cannot be read"
		} else {
			st.vml = parseVML(data)
			for _, sh := range st.vml.shapes {
				if !sh.note {
					st.why = "the sheet has shapes other than notes in its comments drawing"
				}
			}
		}
	} else if st.commentsPart != "" {
		st.why = "the comments of this sheet have no drawing part"
	}
	if st.vml != nil {
		used := map[int]bool{}
		at := map[[2]int][]int{} // shapes by cell, in file order
		for j, sh := range st.vml.shapes {
			if sh.note {
				k := [2]int{sh.row, sh.col}
				at[k] = append(at[k], j)
			}
		}
		for i := range s.notes {
			n := &s.notes[i]
			n.shape = -1
			k := [2]int{n.Row, n.Col}
			for len(at[k]) > 0 {
				j := at[k][0]
				at[k] = at[k][1:]
				sh := st.vml.shapes[j]
				n.shape, used[j] = j, true
				n.Visible = !strings.Contains(sh.raw, "visibility:hidden") && (vmlVisibleRe.MatchString(sh.raw) || strings.Contains(sh.raw, "visibility:visible"))
				break
			}
			n.origVis = n.Visible
		}
		for j, sh := range st.vml.shapes {
			if !used[j] && sh.note {
				st.why = "a note shape of this sheet has no comment"
			}
		}
	}
	if threadPart != "" {
		if data, err := wb.pkg.ReadPart(threadPart); err == nil {
			st.threads = wb.parseThreads(data)
			threaded := make(map[[2]int]bool, len(st.threads))
			for _, th := range st.threads {
				threaded[[2]int{th.Row, th.Col}] = true
			}
			for i := range s.notes {
				if threaded[[2]int{s.notes[i].Row, s.notes[i].Col}] {
					s.notes[i].Thread = true
				}
			}
		}
	}
	if len(st.threads) > 0 {
		s.hasThreads = true
	}
}

func parseComments(data []byte) ([]Note, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var authors []string
	var out []Note
	var cur *Note
	var curAuthor int
	var text strings.Builder
	var inAuthor, inT, inText bool
	var author strings.Builder
	rPh := 0
	start := int64(0)
	var firstRunBold, runBold, sawFirstRun bool
	var firstRunText strings.Builder
	inRun := false
	for {
		before := dec.InputOffset()
		tok, err := dec.RawToken()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "author":
				inAuthor = true
				author.Reset()
			case "comment":
				if len(out) >= MaxNotes {
					return nil, fmt.Errorf("too-large: more than %d comments", MaxNotes)
				}
				n := Note{shape: -1}
				if ref, ok := attr(t.Attr, "ref"); ok {
					r, c, ok := ParseRef(ref)
					if !ok {
						return nil, invalidDoc("bad comment reference %q", ref)
					}
					n.Row, n.Col = r, c
				}
				curAuthor = attrInt(t.Attr, "authorId", 0)
				cur = &n
				text.Reset()
				firstRunText.Reset()
				sawFirstRun, firstRunBold = false, false
				start = before
			case "text":
				inText = cur != nil
			case "r":
				if inText {
					inRun = true
					runBold = false
				}
			case "b":
				if inRun {
					v, ok := attr(t.Attr, "val")
					runBold = !ok || (v != "0" && v != "false")
				}
			case "t":
				inT = inText
			case "rPh":
				rPh++
			}
		case xml.CharData:
			switch {
			case inAuthor:
				author.Write(t)
			case inT && rPh == 0 && cur != nil:
				text.Write(t)
				if inRun && !sawFirstRun {
					firstRunText.Write(t)
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "author":
				authors = append(authors, unescapeX(author.String()))
				inAuthor = false
			case "t":
				inT = false
			case "rPh":
				rPh--
			case "r":
				if inRun && !sawFirstRun {
					sawFirstRun, firstRunBold = true, runBold
				}
				inRun = false
			case "text":
				inText = false
			case "comment":
				if cur != nil {
					if curAuthor >= 0 && curAuthor < len(authors) {
						cur.Author = authors[curAuthor]
					}
					full := unescapeX(text.String())
					cur.Text = full
					if firstRunBold && cur.Author != "" {
						if p := cur.Author + ":"; strings.HasPrefix(full, p) && strings.TrimSpace(firstRunText.String()) == p {
							rest := strings.TrimPrefix(full, p)
							rest = strings.TrimPrefix(strings.TrimPrefix(rest, "\r"), "\n")
							cur.Text, cur.prefixed = rest, true
						}
					}
					cur.raw = append([]byte(nil), data[start:dec.InputOffset()]...)
					cur.origRow, cur.origCol, cur.origText, cur.origAuth = cur.Row, cur.Col, cur.Text, cur.Author
					out = append(out, *cur)
					cur = nil
				}
				inText = false
			}
		}
	}
}

func (wb *Workbook) parseThreads(data []byte) []Thread {
	people := map[string]string{}
	if wb.personsPart != "" {
		if pd, err := wb.pkg.ReadPart(wb.personsPart); err == nil {
			dec := xml.NewDecoder(bytes.NewReader(pd))
			for {
				tok, err := dec.RawToken()
				if err != nil {
					break
				}
				if t, ok := tok.(xml.StartElement); ok && t.Name.Local == "person" {
					id, _ := attr(t.Attr, "id")
					name, _ := attr(t.Attr, "displayName")
					people[id] = name
				}
			}
		}
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	type entry struct {
		ref, id, parent, person, time string
		done                          bool
		text                          string
	}
	var entries []entry
	var cur *entry
	var text strings.Builder
	inText := false
	for len(entries) < MaxNotes {
		tok, err := dec.RawToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "threadedComment":
				e := entry{done: attrBool(t.Attr, "done")}
				e.ref, _ = attr(t.Attr, "ref")
				e.id, _ = attr(t.Attr, "id")
				e.parent, _ = attr(t.Attr, "parentId")
				e.person, _ = attr(t.Attr, "personId")
				e.time, _ = attr(t.Attr, "dT")
				cur = &e
				text.Reset()
			case "text":
				inText = cur != nil
			}
		case xml.CharData:
			if inText {
				text.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "text":
				inText = false
			case "threadedComment":
				if cur != nil {
					cur.text = text.String()
					entries = append(entries, *cur)
					cur = nil
				}
			}
		}
	}
	var out []Thread
	byID := map[string]int{}
	for _, e := range entries {
		r, c, ok := ParseRef(e.ref)
		if !ok {
			continue
		}
		tc := ThreadComment{Author: people[e.person], Text: e.text, Time: e.time}
		if e.parent == "" {
			byID[e.id] = len(out)
			out = append(out, Thread{Row: r, Col: c, Done: e.done, Comments: []ThreadComment{tc}})
			continue
		}
		if i, ok := byID[e.parent]; ok {
			out[i].Comments = append(out[i].Comments, tc)
		}
	}
	return out
}

// Notes returns the notes of the sheet (a copy).
func (s *Sheet) Notes() []Note { return slices.Clone(s.notes) }

// Threads returns the threaded comments of the sheet.
func (s *Sheet) Threads() []Thread {
	if s.nst == nil {
		return nil
	}
	return s.nst.threads
}

// NoteAt returns the note of a cell.
func (s *Sheet) NoteAt(row, col int) (Note, bool) {
	for _, n := range s.notes {
		if n.Row == row && n.Col == col {
			return n, true
		}
	}
	return Note{}, false
}

// ThreadAt returns the threaded comment of a cell.
func (s *Sheet) ThreadAt(row, col int) (Thread, bool) {
	for _, t := range s.Threads() {
		if t.Row == row && t.Col == col {
			return t, true
		}
	}
	return Thread{}, false
}

// HasNotes tells whether the sheet has notes or threaded comments.
func (s *Sheet) HasNotes() bool { return len(s.notes) > 0 || s.hasThreads }

// HasThreads tells whether the sheet has threaded comments (read only).
func (s *Sheet) HasThreads() bool { return s.hasThreads }

// NotesEditable reports whether notes can be added, changed or removed: nil, or an
// *UnsupportedError saying why not.
func (s *Sheet) NotesEditable() error {
	if s.nst != nil && s.nst.why != "" {
		return unsupportedf("%s", s.nst.why)
	}
	return nil
}

// SetNotes replaces the notes of the sheet (the undo snapshot and the operations use it).
func (s *Sheet) SetNotes(ns []Note) {
	s.notes = slices.Clone(ns)
	s.notesDirty = true
	s.Dirty = true
}

// ShiftNotes moves the notes after rows or columns were inserted (count > 0) or deleted (count < 0) at
// at; the notes of deleted cells go.
func (s *Sheet) ShiftNotes(cols bool, at, count int) {
	if len(s.notes) == 0 {
		return
	}
	var out []Note
	end := at - count
	for _, n := range s.notes {
		i := n.Row
		if cols {
			i = n.Col
		}
		switch {
		case count > 0 && i >= at:
			i += count
		case count < 0 && i >= at && i < end:
			continue
		case count < 0 && i >= end:
			i += count
		}
		if cols {
			n.Col = i
		} else {
			n.Row = i
		}
		out = append(out, n)
	}
	s.SetNotes(out)
}

// NewNote makes a note for a cell.
func NewNote(row, col int, author, text string) Note {
	return Note{Row: row, Col: col, Author: author, Text: text, shape: -1, origRow: -1, origCol: -1}
}

// SameAs tells whether two notes are the same (position, author, text, visibility, state).
func (n Note) SameAs(o Note) bool {
	return n.Row == o.Row && n.Col == o.Col && n.Author == o.Author && n.Text == o.Text && n.Visible == o.Visible && n.Thread == o.Thread &&
		bytes.Equal(n.raw, o.raw) && n.shape == o.shape
}

// Edit returns the note with a new text and author, dropping what the file kept of the old one.
func (n Note) Edit(author, text string) Note {
	n.Author, n.Text = author, text
	n.raw = nil
	return n
}

// MoveTo returns the note at another cell.
func (n Note) MoveTo(row, col int) Note { n.Row, n.Col = row, col; return n }

// Show returns the note shown (or hidden) all the time.
func (n Note) Show(on bool) Note { n.Visible = on; return n }

func authorIndex(authors *[]string, name string) int {
	for i, a := range *authors {
		if a == name {
			return i
		}
	}
	*authors = append(*authors, name)
	return len(*authors) - 1
}

var commentAuthorRe = regexp.MustCompile(`(\sauthorId=)(["'])\d+(["'])`)
var commentRefRe = regexp.MustCompile(`(\sref=)(["'])[^"']*(["'])`)

const noteRPr = `<rPr><sz val="9"/><color indexed="81"/><rFont val="Tahoma"/><family val="2"/></rPr>`
const noteRPrBold = `<rPr><b/><sz val="9"/><color indexed="81"/><rFont val="Tahoma"/><family val="2"/></rPr>`

func textElem(s string) string {
	if needsPreserve(s) {
		return "<t xml:space=\"preserve\">" + escapeXText(s) + "</t>"
	}
	return "<t>" + escapeXText(s) + "</t>"
}

func (n Note) commentXML(authorID int) []byte {
	ref := RangeString(Rect{n.Row, n.Col, n.Row, n.Col})
	if len(n.raw) > 0 {
		raw := commentRefRe.ReplaceAll(n.raw, []byte("${1}${2}"+ref+"${3}"))
		raw = commentAuthorRe.ReplaceAll(raw, []byte("${1}${2}"+strconv.Itoa(authorID)+"${3}"))
		return raw
	}
	var b bytes.Buffer
	b.WriteString("<comment ref=\"" + ref + "\" authorId=\"" + strconv.Itoa(authorID) + "\" shapeId=\"0\"><text>")
	body := n.Text
	if n.Author != "" {
		b.WriteString("<r>" + noteRPrBold + textElem(n.Author+":") + "</r>")
		body = "\n" + body
	}
	b.WriteString("<r>" + noteRPr + textElem(body) + "</r></text></comment>")
	return b.Bytes()
}

func (d *vmlDoc) newShape(n Note, id int) string {
	vis := "hidden"
	flag := ""
	if n.Visible {
		vis, flag = "visible", "<x:Visible/>"
	}
	r1 := max(n.Row-1, 0)
	return fmt.Sprintf("<v:shape id=\"_x0000_s%d\" type=\"#_x0000_t202\" style=\"position:absolute;margin-left:80pt;margin-top:5pt;width:108pt;height:59.25pt;z-index:%d;visibility:%s\" fillcolor=\"#ffffe1\" o:insetmode=\"auto\">"+
		"<v:fill color2=\"#ffffe1\"/><v:shadow on=\"t\" color=\"black\" obscured=\"t\"/><v:path o:connecttype=\"none\"/><v:textbox style=\"mso-direction-alt:auto\"><div style=\"text-align:left\"></div></v:textbox>"+
		"<x:ClientData ObjectType=\"Note\"><x:MoveWithCells/><x:SizeWithCells/><x:Anchor>%d, 15, %d, 10, %d, 15, %d, 4</x:Anchor><x:AutoFill>False</x:AutoFill><x:Row>%d</x:Row><x:Column>%d</x:Column>%s</x:ClientData></v:shape>",
		id, id-1024, vis, n.Col+1, r1, n.Col+3, r1+4, n.Row, n.Col, flag)
}

const newVMLHead = `<xml xmlns:v="urn:schemas-microsoft-com:vml" xmlns:o="urn:schemas-microsoft-com:office:office" xmlns:x="urn:schemas-microsoft-com:office:excel"><o:shapelayout v:ext="edit"><o:idmap v:ext="edit" data="1"/></o:shapelayout><v:shapetype id="_x0000_t202" coordsize="21600,21600" o:spt="202" path="m,l,21600r21600,l21600,xe"><v:stroke joinstyle="miter"/><v:path gradientshapeok="t" o:connecttype="rect"/></v:shapetype>`

var shapeIDRe = regexp.MustCompile(`_x0000_s(\d+)`)

// moveShape rewrites the position and the visibility of an existing note shape.
func moveShape(raw string, n Note, oldRow, oldCol int) string {
	dr, dc := n.Row-oldRow, n.Col-oldCol
	if dr != 0 || dc != 0 {
		raw = vmlRowRe.ReplaceAllStringFunc(raw, func(m string) string {
			return strings.Replace(m, strconv.Itoa(oldRow), strconv.Itoa(n.Row), 1)
		})
		raw = vmlColRe.ReplaceAllStringFunc(raw, func(m string) string {
			return strings.Replace(m, strconv.Itoa(oldCol), strconv.Itoa(n.Col), 1)
		})
		raw = vmlAnchorRe.ReplaceAllStringFunc(raw, func(m string) string {
			sm := vmlAnchorRe.FindStringSubmatch(m)
			parts := strings.Split(sm[2], ",")
			if len(parts) == 8 {
				for _, i := range []int{0, 4} {
					v, err := strconv.Atoi(strings.TrimSpace(parts[i]))
					if err == nil {
						parts[i] = " " + strconv.Itoa(max(v+dc, 0))
					}
				}
				for _, i := range []int{2, 6} {
					v, err := strconv.Atoi(strings.TrimSpace(parts[i]))
					if err == nil {
						parts[i] = " " + strconv.Itoa(max(v+dr, 0))
					}
				}
				parts[0] = strings.TrimSpace(parts[0])
			}
			return sm[1] + strings.Join(parts, ",") + sm[3]
		})
	}
	return raw
}

func setShapeVisible(raw string, on bool) string {
	has := vmlVisibleRe.MatchString(raw)
	switch {
	case on && !has:
		if i := strings.LastIndex(raw, "</x:ClientData>"); i >= 0 {
			raw = raw[:i] + "<x:Visible/>" + raw[i:]
		} else if loc := regexp.MustCompile(`</(?:\w+:)?ClientData>`).FindStringIndex(raw); loc != nil {
			raw = raw[:loc[0]] + "<x:Visible/>" + raw[loc[0]:]
		}
	case !on && has:
		raw = vmlVisibleRe.ReplaceAllString(raw, "")
	}
	vis := "hidden"
	if on {
		vis = "visible"
	}
	if vmlStyleVisRe.MatchString(raw) {
		raw = vmlStyleVisRe.ReplaceAllString(raw, "visibility:"+vis)
	}
	return raw
}

// writeNotes regenerates the comments part and the drawing of a sheet whose notes changed. It returns
// the relationship id the sheet's legacyDrawing element must carry ("" when there is none).
func (wb *Workbook) writeNotes(pkg *opc.Package, s *Sheet) (string, error) {
	st := s.nst
	if st == nil {
		st = &notesState{}
	}
	rels, err := pkg.Rels(s.Part)
	if err != nil {
		return "", err
	}
	findRel := func(typ, target string) string {
		for _, r := range rels {
			if r.Type == typ {
				if t, ok := opc.ResolveTarget(s.Part, r); ok && (target == "" || t == target) {
					return r.ID
				}
			}
		}
		return ""
	}
	if len(s.notes) == 0 {
		// no notes left: the parts and relationships go
		var kept []opc.Relationship
		for _, r := range rels {
			t, _ := opc.ResolveTarget(s.Part, r)
			switch {
			case r.Type == relComments && t == st.commentsPart:
				pkg.DeletePart(t)
			case r.Type == relVML && t == st.vmlPart && st.vmlPart != "":
				pkg.DeletePart(t)
			default:
				kept = append(kept, r)
			}
		}
		if len(kept) != len(rels) {
			if err := pkg.SetRels(s.Part, kept); err != nil {
				return "", err
			}
		}
		return "", nil
	}
	// authors and comments
	var authors []string
	var list bytes.Buffer
	notes := slices.Clone(s.notes)
	slices.SortStableFunc(notes, func(a, b Note) int {
		if a.Row != b.Row {
			return a.Row - b.Row
		}
		return a.Col - b.Col
	})
	for _, n := range notes {
		ai := authorIndex(&authors, n.Author)
		list.Write(n.commentXML(ai))
	}
	var ab bytes.Buffer
	for _, a := range authors {
		ab.WriteString("<author>" + escapeXText(a) + "</author>")
	}
	commentsPart := st.commentsPart
	commentsID := ""
	if commentsPart != "" {
		commentsID = findRel(relComments, commentsPart)
	}
	var doc *rawDoc
	if commentsPart != "" && pkg.Has(commentsPart) {
		raw, err := pkg.ReadPart(commentsPart)
		if err != nil {
			return "", err
		}
		if doc, err = splitDoc(raw); err != nil {
			return "", err
		}
	} else {
		doc, _ = splitDoc([]byte("<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>\n<comments xmlns=\"" + nsMain + "\"></comments>"))
	}
	commentRank := map[string]int{"authors": 1, "commentList": 2, "extLst": 3}
	doc.set("authors", []byte("<authors>"+ab.String()+"</authors>"), commentRank)
	doc.set("commentList", []byte("<commentList>"+list.String()+"</commentList>"), commentRank)
	if commentsPart == "" {
		for i := 1; ; i++ {
			commentsPart = "xl/comments" + strconv.Itoa(i) + ".xml"
			if !pkg.Has(commentsPart) {
				break
			}
		}
	}
	if err := pkg.SetPart(commentsPart, ctComments, doc.bytes()); err != nil {
		return "", err
	}
	// the drawing
	vml := st.vml
	vmlPart := st.vmlPart
	vmlID := ""
	if vmlPart != "" {
		vmlID = findRel(relVML, vmlPart)
	}
	maxID := 1024
	if vml != nil {
		for _, sh := range vml.shapes {
			if m := shapeIDRe.FindStringSubmatch(sh.raw); m != nil {
				if v, _ := strconv.Atoi(m[1]); v > maxID {
					maxID = v
				}
			}
		}
	}
	var out strings.Builder
	head, tail := newVMLHead, "</xml>"
	if vml != nil {
		head, tail = vml.head, vml.tail
	}
	out.WriteString(head)
	for _, n := range notes {
		if n.shape >= 0 && vml != nil && n.shape < len(vml.shapes) {
			raw := moveShape(vml.shapes[n.shape].raw, n, n.origRow, n.origCol)
			if n.Visible != n.origVis {
				raw = setShapeVisible(raw, n.Visible)
			}
			out.WriteString(raw)
			continue
		}
		maxID++
		out.WriteString((&vmlDoc{}).newShape(n, maxID))
	}
	out.WriteString(tail)
	if vmlPart == "" {
		pkg.AddDefault("vml", ctVML)
		for i := 1; ; i++ {
			vmlPart = "xl/drawings/vmlDrawing" + strconv.Itoa(i) + ".vml"
			if !pkg.Has(vmlPart) {
				break
			}
		}
	}
	if err := pkg.SetPart(vmlPart, ctVML, []byte(out.String())); err != nil {
		return "", err
	}
	// relationships
	changed := false
	if commentsID == "" {
		commentsID = freeRID(rels)
		rels = append(rels, opc.Relationship{ID: commentsID, Type: relComments, Target: pathRel(path.Dir(s.Part), commentsPart)})
		changed = true
	}
	if vmlID == "" {
		vmlID = freeRID(rels)
		rels = append(rels, opc.Relationship{ID: vmlID, Type: relVML, Target: pathRel(path.Dir(s.Part), vmlPart)})
		changed = true
	}
	if changed {
		if err := pkg.SetRels(s.Part, rels); err != nil {
			return "", err
		}
	}
	return vmlID, nil
}

// withLegacyDrawing returns a copy of the sheet document whose legacyDrawing element carries rid
// (rid "" removes it).
func withLegacyDrawing(doc *rawDoc, rid string) *rawDoc {
	c := *doc
	c.children = make([]*rawChild, len(doc.children))
	for i, ch := range doc.children {
		cc := *ch
		c.children[i] = &cc
	}
	if rid == "" {
		c.set("legacyDrawing", nil, sheetRank)
		return &c
	}
	if !bytes.Contains(c.rootStart, []byte("xmlns:r=")) {
		i := bytes.IndexByte(c.rootStart, '>')
		if i > 0 {
			rs := append([]byte(nil), c.rootStart[:i]...)
			rs = append(rs, []byte(" xmlns:r=\""+nsRel+"\"")...)
			c.rootStart = append(rs, c.rootStart[i:]...)
		}
	}
	c.set("legacyDrawing", []byte("<legacyDrawing r:id=\""+rid+"\"/>"), sheetRank)
	return &c
}
