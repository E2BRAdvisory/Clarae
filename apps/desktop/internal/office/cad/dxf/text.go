package dxf

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// decodeCP returns a decoder for the DXF code page name, or nil if it is not one of the single-byte
// pages this package knows (the Windows 125x family, ISO 8859 and the DOS pages).
func decodeCP(name string) func(string) string {
	var cm *charmap.Charmap
	switch strings.ToUpper(name) {
	case "ANSI_1250":
		cm = charmap.Windows1250
	case "ANSI_1251":
		cm = charmap.Windows1251
	case "ANSI_1252", "":
		cm = charmap.Windows1252
	case "ANSI_1253":
		cm = charmap.Windows1253
	case "ANSI_1254":
		cm = charmap.Windows1254
	case "ANSI_1255":
		cm = charmap.Windows1255
	case "ANSI_1256":
		cm = charmap.Windows1256
	case "ANSI_1257":
		cm = charmap.Windows1257
	case "ANSI_1258":
		cm = charmap.Windows1258
	case "ISO8859-1", "ISO-8859-1":
		cm = charmap.ISO8859_1
	case "ISO8859-2":
		cm = charmap.ISO8859_2
	case "ISO8859-5":
		cm = charmap.ISO8859_5
	case "ISO8859-7":
		cm = charmap.ISO8859_7
	case "ISO8859-9":
		cm = charmap.ISO8859_9
	case "ISO8859-15":
		cm = charmap.ISO8859_15
	case "DOS437":
		cm = charmap.CodePage437
	case "DOS850":
		cm = charmap.CodePage850
	case "DOS852":
		cm = charmap.CodePage852
	case "DOS866":
		cm = charmap.CodePage866
	default:
		return nil
	}
	dec := cm.NewDecoder()
	return func(s string) string {
		ascii := true
		for i := 0; i < len(s); i++ {
			if s[i] >= 0x80 {
				ascii = false
				break
			}
		}
		if ascii {
			return s
		}
		out, err := dec.String(s)
		if err != nil {
			return s
		}
		return out
	}
}

// DecodeText turns the escapes of a TEXT string into what is displayed: the U+XXXX escape into the
// character, "%%d" into the degree sign, "%%p" into plus-minus, "%%c" into the diameter sign,
// "%%%" into a percent sign and "%%nnn" into the character with that code. Underline and overline
// toggles ("%%u", "%%o") are dropped. The stored text is never changed: this is for display.
func DecodeText(s string) string {
	if !strings.ContainsAny(s, "\\%") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\\' && i+7 <= len(s) && s[i+1] == 'U' && s[i+2] == '+':
			if n, err := strconv.ParseInt(s[i+3:i+7], 16, 32); err == nil && n >= 0 && utf8.ValidRune(rune(n)) {
				b.WriteRune(rune(n))
				i += 7
				continue
			}
			b.WriteByte(c)
			i++
		case c == '%' && i+2 < len(s) && s[i+1] == '%':
			switch s[i+2] {
			case 'd', 'D':
				b.WriteRune(0xB0)
			case 'p', 'P':
				b.WriteRune(0xB1)
			case 'c', 'C':
				b.WriteRune(0x2300)
			case '%':
				b.WriteByte('%')
			case 'u', 'U', 'o', 'O', 'k', 'K':
			default:
				if i+5 <= len(s) {
					if n, err := strconv.Atoi(s[i+2 : i+5]); err == nil && n > 0 && n < 256 {
						b.WriteRune(rune(n))
						i += 5
						continue
					}
				}
				b.WriteString("%%")
				i += 2
				continue
			}
			i += 3
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String()
}

// escapeASCII writes the non-ASCII characters of s as the U+XXXX escape, which is how a file
// before AutoCAD 2007 carries them (the bytes of a code page would depend on a header the reader
// consults). A character outside the Basic Multilingual Plane becomes its two surrogates.
func escapeASCII(s string) string {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r < 0x80:
			b.WriteRune(r)
		case r < 0x10000:
			writeU(&b, uint32(r))
		default:
			r -= 0x10000
			writeU(&b, 0xD800+uint32(r>>10))
			writeU(&b, 0xDC00+uint32(r&0x3ff))
		}
	}
	return b.String()
}

func writeU(b *strings.Builder, n uint32) {
	const hex = "0123456789ABCDEF"
	b.WriteString("\\U+")
	b.WriteByte(hex[n>>12&15])
	b.WriteByte(hex[n>>8&15])
	b.WriteByte(hex[n>>4&15])
	b.WriteByte(hex[n&15])
}
