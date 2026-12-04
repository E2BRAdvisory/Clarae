package officetext

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
)

// xmlOpts tunes scanXML for the vocabulary of a part.
type xmlOpts struct {
	// sheetNames reads the name attribute of <sheet> elements (xl/workbook.xml) instead of text.
	sheetNames bool
	// cellValues also takes <v> of a cell typed "str" (a formula that yields text).
	cellValues bool
	// needsText skips the part unless it holds a cell with text (a worksheet of numbers only has
	// none, and decoding it token by token is the costliest thing the package does).
	needsText bool
}

// hasTextCells reports whether a worksheet has a cell typed str or inlineStr, in either quote.
func hasTextCells(data []byte) bool {
	for _, s := range []string{`"str"`, "'str'", `"inlineStr"`, "'inlineStr'"} {
		if bytes.Contains(data, []byte(s)) {
			return true
		}
	}
	return false
}

// scanXML walks the tokens of a part and writes the text held in <t> elements (w:t, a:t, the t of
// spreadsheetML), with a separator where a paragraph, a cell, a row or an item ends and for tabs
// and line breaks. encoding/xml decodes the standard entities and character references, loads no
// DTD and no external entity, and fails the part on a custom entity.
func scanXML(data []byte, b *builder, o xmlOpts) error {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var inT, inV, cellStr bool
	for !b.full() {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t":
				inT = !o.sheetNames
			case "v":
				inV = o.cellValues && cellStr
			case "c":
				cellStr = false
				for _, a := range t.Attr {
					if a.Name.Local == "t" && a.Value == "str" {
						cellStr = true
					}
				}
			case "tab", "br", "cr", "noBreakHyphen":
				b.sep(" ")
			case "sheet":
				if o.sheetNames {
					for _, a := range t.Attr {
						if a.Name.Local == "name" {
							b.write(a.Value)
							b.sep("\n")
						}
					}
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inT = false
			case "v":
				inV = false
			case "p", "tr", "row", "si":
				b.sep("\n")
			case "c", "tc", "is":
				b.sep(" ")
			}
		case xml.CharData:
			if inT || inV {
				b.write(string(t))
			}
		}
	}
	return nil
}
