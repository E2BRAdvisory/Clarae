package xlsx

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
)

// MaxCSVBytes caps the text ParseCSV accepts.
const MaxCSVBytes = 64 << 20

// ParseCSV reads RFC 4180 text with the given delimiter. A UTF-8 byte order mark is dropped, quoted
// fields may hold delimiters, quotes ("") and line breaks, and rows may differ in length. The
// result is limited by MaxCSVBytes and MaxCells.
func ParseCSV(data []byte, delim rune) ([][]string, error) {
	if len(data) > MaxCSVBytes {
		return nil, fmt.Errorf("too-large: the text is %d bytes (limit %d)", len(data), MaxCSVBytes)
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if delim == 0 {
		delim = ','
	}
	if delim == '"' || delim == '\r' || delim == '\n' {
		return nil, fmt.Errorf("invalid-document: bad delimiter")
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.Comma = delim
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	var rows [][]string
	cells := 0
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			return rows, nil
		}
		if err != nil {
			return nil, fmt.Errorf("invalid-document: csv: %w", err)
		}
		cells += len(rec)
		if cells > MaxCells || len(rows) > 1048575 || len(rec) > 16384 {
			return nil, fmt.Errorf("too-large: the table is too big")
		}
		rows = append(rows, rec)
	}
}

// WriteCSV writes rows as RFC 4180 text (CRLF line ends, quotes where needed).
func WriteCSV(rows [][]string, delim rune) string {
	if delim == 0 {
		delim = ','
	}
	var b strings.Builder
	d := string(delim)
	for _, row := range rows {
		for i, f := range row {
			if i > 0 {
				b.WriteString(d)
			}
			if strings.ContainsAny(f, d+"\"\r\n") || (f != "" && (f[0] == ' ' || f[len(f)-1] == ' ')) {
				b.WriteString("\"" + strings.ReplaceAll(f, "\"", "\"\"") + "\"")
			} else {
				b.WriteString(f)
			}
		}
		b.WriteString("\r\n")
	}
	return b.String()
}
