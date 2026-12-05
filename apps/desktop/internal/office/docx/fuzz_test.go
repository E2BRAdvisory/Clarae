package docx

import (
	"bytes"
	"encoding/json"
	"runtime"
	"strings"
	"testing"
	"time"

	"clarae/apps/desktop/internal/office/opc"
)

// FuzzParseXML: the DOM parser never panics, and what it accepts it writes back as XML it accepts again.
func FuzzParseXML(f *testing.F) {
	f.Add(td(f, "word_basic.document.xml"))
	f.Add(td(f, "libre_prefix.document.xml"))
	f.Add([]byte(`<a xmlns:p="urn:p" p:x="1"><p:b>t &amp; u</p:b><c/></a>`))
	f.Add([]byte(`<!DOCTYPE a [<!ENTITY e "x">]><a>&e;</a>`))
	f.Add([]byte(`<a><b></a>`))
	f.Add([]byte(strings.Repeat("<a>", 300)))
	f.Fuzz(func(t *testing.T, data []byte) {
		n, err := parseXML(data, 20000)
		if err != nil {
			return
		}
		var b bytes.Buffer
		n.writeTo(&b)
		if _, err := parseXML(b.Bytes(), 20000); err != nil {
			t.Fatalf("written XML is not parsable: %v\n%s", err, b.String())
		}
	})
}

// FuzzOpen: Open never panics on any bytes; a document it opens as editable can be written again
// (through the writer, not the shortcut) and the result opens.
func FuzzOpen(f *testing.F) {
	f.Add(basicDocx(f))
	f.Add(simpleDocx(f, `<w:p><w:r><w:t>x</w:t></w:r></w:p>`))
	f.Add(simpleDocx(f, `<w:p><w:ins w:id="1" w:author="a"><w:r><w:t>x</w:t></w:r></w:ins></w:p>`))
	f.Add([]byte("PK\x03\x04"))
	f.Add(readOnlyDoc(f))
	f.Add(fieldDoc(f))
	f.Add(simpleDocx(f, propsBody))
	f.Add(tableDoc(f))
	f.Add(hfDoc(f, `<w:p><w:r><w:t>h</w:t></w:r></w:p>`, pageFooter, hfSect))
	f.Add(commentedDocx(f))
	f.Add(footnoteDocx(f))
	f.Add(richDocx(f, revBody))
	f.Fuzz(func(t *testing.T, data []byte) {
		watchdog(t, func() { fuzzOpenOne(t, data) })
	})
}

// watchdog runs f and fails the test, with the stacks of all goroutines, if it does not return in time.
func watchdog(t *testing.T, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		buf := make([]byte, 1<<18)
		n := runtime.Stack(buf, true)
		t.Fatalf("no return after 20s:\n%s", buf[:n])
	}
}

func fuzzOpenOne(t *testing.T, data []byte) {
	{
		s, res, err := Open(data, DefaultLimits())
		if err != nil {
			if !strings.Contains(err.Error(), ":") {
				t.Fatalf("error without a code: %v", err)
			}
			return
		}
		if res.ReadOnly {
			// An editable copy either fails with a code or opens for editing.
			cp, lost, err := s.EditableCopy()
			if err != nil {
				if !strings.Contains(err.Error(), ":") {
					t.Fatalf("error without a code: %v", err)
				}
				return
			}
			if len(lost) == 0 {
				t.Fatalf("a read-only document gave a copy that loses nothing (%v)", res.Reasons)
			}
			if _, r2, err := Open(cp, DefaultLimits()); err != nil || r2.ReadOnly {
				t.Fatalf("the editable copy does not open for editing: %v", err)
			}
			return
		}
		// Headers and footers go through the writer as they were read.
		in := &HFInput{TitlePg: res.HeaderFooter.TitlePg, EvenAndOdd: res.HeaderFooter.EvenAndOdd}
		for _, kind := range []struct {
			from *HFSlots
			to   *HFDocs
		}{{&res.HeaderFooter.Header, &in.Header}, {&res.HeaderFooter.Footer, &in.Footer}} {
			for _, typ := range hfTypes {
				if p := *kind.from.slot(typ); p != nil && p.Doc != nil {
					b, _ := json.Marshal(p.Doc)
					switch typ {
					case "first":
						kind.to.First = b
					case "even":
						kind.to.Even = b
					default:
						kind.to.Default = b
					}
				}
			}
		}
		// Comments and notes go through the writer as they were read.
		nin := &NotesInput{}
		for _, kind := range noteKinds {
			for _, n := range *res.Notes.of(kind) {
				if n.Doc == nil {
					continue
				}
				ni := NoteInput{ID: n.ID, Doc: mustJSONF(n.Doc)}
				if kind == "endnote" {
					nin.Endnotes = append(nin.Endnotes, ni)
				} else {
					nin.Footnotes = append(nin.Footnotes, ni)
				}
			}
		}
		track := res.TrackChanges
		if _, err := s.SaveWith(mustJSONF(res.Doc), SaveOptions{Styles: res.Styles, HeaderFooter: in, Comments: res.Comments, Notes: nin, TrackChanges: &track}); err != nil {
			if strings.Contains(err.Error(), "zip:") {
				return // a damaged entry of the archive: opc cannot copy it raw (the same for a plain Save)
			}
			t.Fatalf("an opened document cannot be saved with its own styles and headers: %v", err)
		}
		forceRewrite(s)
		j, err := json.Marshal(res.Doc)
		if err != nil {
			t.Fatal(err)
		}
		out, err := s.Save(j)
		if err != nil {
			if strings.Contains(err.Error(), "zip:") {
				return
			}
			t.Fatalf("an opened document cannot be saved: %v", err)
		}
		if _, _, err := Open(out, DefaultLimits()); err != nil {
			t.Fatalf("the saved document does not open: %v", err)
		}
	}
}

func mustJSONF(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// FuzzSaveWith: arbitrary styles and header JSON never panic SaveWith, and what it accepts opens.
func FuzzSaveWith(f *testing.F) {
	base := hfDoc(f, `<w:p><w:r><w:t>h</w:t></w:r></w:p>`, pageFooter, hfSect)
	f.Add([]byte(emptyDocJSON), []byte(`[{"id":"A","name":"A","kind":"paragraph","pPr":{"tabs":[{"pos":1,"align":"left"}],"spacing":{"line":-1}},"rPr":{"fontSize":1e99}}]`))
	f.Add([]byte(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"field","attrs":{"instr":"PAGE"}}]}]}`), []byte(`[{"id":"Normal","name":"N","kind":"paragraph","basedOn":"Normal"}]`))
	f.Add([]byte(`{"type":"doc","content":[{"type":"table","content":[{"type":"table_row","attrs":{"header":true},"content":[{"type":"table_cell","attrs":{"colspan":3,"colwidth":[1,-2,1e12,null]}}]}]}]}`), []byte(`[]`))
	f.Fuzz(func(t *testing.T, hdr, styles []byte) {
		s, res := mustOpen(t, base)
		var st []StyleInfo
		if json.Unmarshal(styles, &st) != nil {
			st = nil
		}
		in := &HFInput{TitlePg: len(hdr)%2 == 0, EvenAndOdd: len(styles)%2 == 0, Header: HFDocs{Default: hdr, Even: hdr}, Footer: HFDocs{First: hdr}}
		out, err := s.SaveWith(mustJSONF(res.Doc), SaveOptions{Styles: st, HeaderFooter: in})
		if err != nil {
			if !hasCode(err) {
				t.Fatalf("error without a code: %v", err)
			}
			// A refused save leaves the session as it was.
			if out2, err2 := s.SaveWith(mustJSONF(res.Doc), SaveOptions{}); err2 != nil || !bytes.Equal(out2, base) {
				t.Fatalf("a refused save left a trace: %v", err2)
			}
			return
		}
		if _, _, err := Open(out, DefaultLimits()); err != nil {
			t.Fatalf("SaveWith produced a document that does not open: %v", err)
		}
	})
}

// FuzzSave: arbitrary JSON as the document never panics Save; what Save accepts is a package that opens.
func FuzzSave(f *testing.F) {
	base := basicDocx(f)
	_, res := mustOpen(f, base)
	j, _ := json.Marshal(res.Doc)
	f.Add(j)
	f.Add([]byte(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"x","marks":[{"type":"link","attrs":{"href":"https://a"}},{"type":"color","attrs":{"value":"zz"}}]}]}]}`))
	f.Add([]byte(`{"type":"doc","content":[{"type":"bullet_list","content":[{"type":"list_item","content":[{"type":"paragraph"},{"type":"ordered_list","attrs":{"level":99}}]}]}]}`))
	f.Add([]byte(`{"type":"doc","content":[{"type":"table","content":[{"type":"table_row","content":[{"type":"table_cell","attrs":{"colspan":1e9,"rowspan":-5}}]}]}]}`))
	f.Fuzz(func(t *testing.T, doc []byte) {
		s, _ := mustOpen(t, base)
		type result struct {
			out []byte
			err error
		}
		done := make(chan result, 1)
		go func() {
			out, err := s.Save(doc)
			done <- result{out, err}
		}()
		var r result
		select {
		case r = <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("Save does not return for %s", doc)
		}
		out, err := r.out, r.err
		if err != nil {
			return
		}
		if _, _, err := Open(out, DefaultLimits()); err != nil {
			t.Fatalf("Save produced a document that does not open: %v\n%s", err, doc)
		}
	})
}

// FuzzSaveRich: arbitrary document, comments and notes JSON never panic SaveWith for a document that has
// comments, notes and tracked changes; what it accepts opens, and a refused save leaves the session as it was.
func FuzzSaveRich(f *testing.F) {
	base := richDocx(f, commentedBody+footnoteBody+revBody,
		tpart{name: "word/comments.xml", data: []byte(commentsXML), ct: ctComments},
		tpart{name: "word/commentsExtended.xml", data: []byte(commentsExtXML), ct: ctCommentsExtPart},
		tpart{name: "word/footnotes.xml", data: []byte(footnotesXML), ct: ctFootn})
	_, res := mustOpen(f, base)
	doc := mustJSONF(res.Doc)
	cm := mustJSONF(res.Comments)
	nt := mustJSONF(map[string]any{"footnotes": []map[string]any{{"id": "1", "doc": res.Notes.Footnotes[0].Doc}}})
	f.Add(doc, cm, nt)
	f.Add(doc, []byte(`[{"id":"x","author":"a","text":"t","parentId":"0"}]`), []byte(`{"endnotes":[{"id":"e","doc":{"type":"doc","content":[{"type":"paragraph"}]}}]}`))
	f.Add([]byte(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"a","marks":[{"type":"comment","attrs":{"id":"n"}},{"type":"insertion","attrs":{"id":"-1","date":"x"}},{"type":"formatChange","attrs":{"before":[{"type":"bold"},5,{"type":"link"}]}}]},{"type":"footnote_ref","attrs":{"id":"n"}},{"type":"comment_anchor","attrs":{"id":"n"}}]}]}`),
		[]byte(`[{"id":"n","text":"a\nb"},{"id":"0","text":"","done":true}]`), []byte(`{"footnotes":[{"id":"n","doc":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"x"}]}]}}]}`))
	f.Fuzz(func(t *testing.T, docJSON, comments, notes []byte) {
		s, _ := mustOpen(t, base)
		var cl []Comment
		opt := SaveOptions{}
		if json.Unmarshal(comments, &cl) == nil && cl != nil {
			opt.Comments = cl
		}
		var raw struct {
			Footnotes []struct {
				ID  string          `json:"id"`
				Doc json.RawMessage `json:"doc"`
			} `json:"footnotes"`
			Endnotes []struct {
				ID  string          `json:"id"`
				Doc json.RawMessage `json:"doc"`
			} `json:"endnotes"`
		}
		if json.Unmarshal(notes, &raw) == nil {
			opt.Notes = &NotesInput{}
			for _, n := range raw.Footnotes {
				opt.Notes.Footnotes = append(opt.Notes.Footnotes, NoteInput{ID: n.ID, Doc: n.Doc})
			}
			for _, n := range raw.Endnotes {
				opt.Notes.Endnotes = append(opt.Notes.Endnotes, NoteInput{ID: n.ID, Doc: n.Doc})
			}
		}
		out, err := s.SaveWith(docJSON, opt)
		if err != nil {
			if !hasCode(err) {
				t.Fatalf("error without a code: %v", err)
			}
			if out2, err2 := s.SaveWith(mustJSONF(res.Doc), SaveOptions{}); err2 != nil || !bytes.Equal(out2, base) {
				t.Fatalf("a refused save left a trace: %v", err2)
			}
			return
		}
		s2, r2, err := Open(out, DefaultLimits())
		if err != nil {
			t.Fatalf("SaveWith produced a document that does not open: %v", err)
		}
		_ = s2
		checkPackageQuiet(t, out)
		_ = r2
	})
}

// checkPackageQuiet is checkPackage without the relationship references of parts the engine copies.
func checkPackageQuiet(t *testing.T, data []byte) {
	t.Helper()
	p, err := opc.Open(data, DefaultLimits())
	if err != nil {
		t.Fatalf("the output is not a package: %v", err)
	}
	if err := p.Check(); err != nil {
		t.Fatalf("the output package is inconsistent: %v", err)
	}
}
