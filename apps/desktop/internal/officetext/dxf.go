package officetext

import (
	"bytes"
	"strconv"
	"strings"
)

// extractDXF reads the text of an ASCII DXF: group code 1 of TEXT, MTEXT, ATTRIB and ATTDEF, plus
// the group code 3 chunks that precede the last chunk of a long MTEXT. A binary DXF is skipped.
func extractDXF(data []byte, b *builder) {
	if bytes.HasPrefix(data, []byte("AutoCAD Binary DXF")) {
		b.warn("binary DXF: text not indexed")
		return
	}
	var entity string
	var chunks []string
	flush := func() {
		if len(chunks) > 0 {
			b.write(mtextPlain(strings.Join(chunks, "")))
			b.sep("\n")
		}
		chunks = chunks[:0]
	}
	// The file is read as (code, value) line pairs in place: no copy of the whole text, only of the
	// values that are kept.
	pos := 0
	for i := 0; !b.full(); i += 2 {
		nl := bytes.IndexByte(data[pos:], '\n')
		if nl < 0 { // no value line after the code line
			break
		}
		codeLine := data[pos : pos+nl]
		pos += nl + 1
		end := bytes.IndexByte(data[pos:], '\n')
		valLine := data[pos:]
		if end >= 0 {
			valLine = data[pos : pos+end]
			pos += end + 1
		} else {
			pos = len(data)
		}
		code, err := strconv.Atoi(strings.TrimSpace(string(codeLine)))
		if err != nil {
			b.warn("DXF: malformed group code at line %d", i+1)
			break
		}
		val := string(bytes.TrimRight(valLine, "\r"))
		switch {
		case code == 0:
			flush()
			entity = strings.TrimSpace(val)
		case entity == "TEXT" || entity == "ATTRIB" || entity == "ATTDEF":
			if code == 1 {
				chunks = append(chunks, val)
			}
		case entity == "MTEXT":
			if code == 3 || code == 1 {
				chunks = append(chunks, val)
			}
		}
	}
	flush()
}

// mtextPlain strips the inline formatting of an MTEXT (and the %%d style codes of a TEXT): \P is a
// line break, \~ a no-break space, a doubled backslash a backslash, braces group, and a command
// is a backslash, a letter and its arguments up to ';'. \U+XXXX is a code point.
func mtextPlain(s string) string {
	if !strings.ContainsAny(s, "\\{}%") {
		return s
	}
	var sb strings.Builder
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '{' || c == '}':
			i++
		case c == '\\' && i+1 < len(s):
			switch n := s[i+1]; n {
			case 'P', 'p':
				sb.WriteByte('\n')
				i += 2
			case '~':
				sb.WriteByte(' ')
				i += 2
			case '\\', '{', '}':
				sb.WriteByte(n)
				i += 2
			case 'U':
				if i+7 <= len(s) && s[i+2] == '+' {
					if v, err := strconv.ParseUint(s[i+3:i+7], 16, 16); err == nil {
						sb.WriteRune(rune(v))
						i += 7
						continue
					}
				}
				i += 2
			case 'L', 'l', 'O', 'o', 'K', 'k':
				i += 2
			default:
				end := strings.IndexByte(s[i:], ';')
				if end < 0 {
					i = len(s)
				} else {
					i += end + 1
				}
			}
		case c == '%' && i+2 < len(s) && s[i+1] == '%':
			switch s[i+2] {
			case 'd', 'D':
				sb.WriteString("\xc2\xb0")
			case 'p', 'P':
				sb.WriteString("\xc2\xb1")
			case 'c', 'C':
				sb.WriteString("\xc3\x98")
			case '%':
				sb.WriteByte('%')
			default:
				sb.WriteString(s[i : i+3])
			}
			i += 3
		default:
			sb.WriteByte(c)
			i++
		}
	}
	return sb.String()
}
