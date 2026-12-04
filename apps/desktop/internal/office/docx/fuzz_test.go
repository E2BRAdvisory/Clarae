package docx

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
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
	f.Fuzz(func(t *testing.T, data []byte) {
		s, res, err := Open(data, DefaultLimits())
		if err != nil {
			if !strings.Contains(err.Error(), ":") {
				t.Fatalf("error without a code: %v", err)
			}
			return
		}
		if res.ReadOnly {
			return
		}
		forceRewrite(s)
		j, err := json.Marshal(res.Doc)
		if err != nil {
			t.Fatal(err)
		}
		out, err := s.Save(j)
		if err != nil {
			t.Fatalf("an opened document cannot be saved: %v", err)
		}
		if _, _, err := Open(out, DefaultLimits()); err != nil {
			t.Fatalf("the saved document does not open: %v", err)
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
