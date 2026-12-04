package cad

import (
	"strings"
	"unicode/utf8"

	"clarae/apps/desktop/internal/office/cad/dxf"
)

// MTEXT carries inline formatting: a backslash and P is a paragraph break, backslash and tilde a
// no-break space, a doubled backslash a backslash, braces group, and a backslash with a letter and
// arguments up to ';' is a command (font, color, height, stacked fractions...). The v1 editor edits
// the plain text and keeps every command (ADR-0078 §2).

// mtItem is a piece of an MTEXT string: a command, or one displayed character with its source.
type mtItem struct {
	raw   string
	plain string
	cmd   bool
}

func mtextItems(s string) []mtItem {
	var out []mtItem
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '{' || c == '}':
			out = append(out, mtItem{raw: s[i : i+1], cmd: true})
			i++
		case c == '\\' && i+1 < len(s):
			n := s[i+1]
			switch n {
			case 'P', 'p':
				out = append(out, mtItem{raw: s[i : i+2], plain: "\n"})
				i += 2
			case '~':
				out = append(out, mtItem{raw: s[i : i+2], plain: " "})
				i += 2
			case '\\', '{', '}':
				out = append(out, mtItem{raw: s[i : i+2], plain: s[i+1 : i+2]})
				i += 2
			case 'U':
				if dec, ok := decodeU(s[i:]); ok {
					out = append(out, mtItem{raw: s[i : i+7], plain: dec})
					i += 7
				} else {
					out = append(out, mtItem{raw: s[i : i+2], cmd: true})
					i += 2
				}
			case 'L', 'l', 'O', 'o', 'K', 'k':
				out = append(out, mtItem{raw: s[i : i+2], cmd: true})
				i += 2
			default:
				end := strings.IndexByte(s[i:], ';')
				if end < 0 {
					end = len(s) - i - 1
				}
				out = append(out, mtItem{raw: s[i : i+end+1], cmd: true})
				i += end + 1
			}
		case c == '%' && i+2 < len(s) && s[i+1] == '%' && strings.IndexByte("dDpPcC%", s[i+2]) >= 0:
			out = append(out, mtItem{raw: s[i : i+3], plain: dxf.DecodeText(s[i : i+3])})
			i += 3
		case c >= 0x80:
			j := i + 1
			for j < len(s) && s[j]&0xC0 == 0x80 {
				j++
			}
			out = append(out, mtItem{raw: s[i:j], plain: s[i:j]})
			i = j
		default:
			out = append(out, mtItem{raw: s[i : i+1], plain: s[i : i+1]})
			i++
		}
	}
	return out
}

// mtextPlainText is the displayed text of an MTEXT string.
func mtextPlainText(s string) string {
	if !strings.ContainsAny(s, "\\{}%") {
		return s
	}
	var b strings.Builder
	for _, it := range mtextItems(s) {
		b.WriteString(it.plain)
	}
	return b.String()
}

// mtextReplace returns the MTEXT string that displays newPlain while keeping the commands of old.
// The two plain texts are aligned (longest common subsequence); the characters they share keep
// their source text, the others are removed, and each run of new characters goes right after the
// text that precedes it, so it takes its formatting.
func mtextReplace(old, newPlain string) string {
	items := mtextItems(old)
	var oldPlain []rune
	var textIdx []int // item index of each plain rune
	for i, it := range items {
		if it.cmd {
			continue
		}
		for _, r := range it.plain {
			oldPlain = append(oldPlain, r)
			textIdx = append(textIdx, i)
		}
	}
	np := []rune(newPlain)
	if string(oldPlain) == newPlain {
		return old
	}
	deleted := make([]bool, len(oldPlain))
	inserts := map[int][]rune{} // before old plain index k
	for _, h := range alignRunes(oldPlain, np) {
		if h.del {
			for k := h.a; k < h.b; k++ {
				deleted[k] = true
			}
		} else {
			inserts[h.a] = append(inserts[h.a], np[h.b:h.c]...)
		}
	}
	insertAt := map[int][]rune{} // before item index
	tail := []rune(nil)
	for k := 0; k <= len(oldPlain); k++ {
		ins, ok := inserts[k]
		if !ok {
			continue
		}
		at := -1
		switch {
		case k < len(oldPlain) && deleted[k]:
			// a replacement: the new text takes the place, and the formatting, of what it replaces
			e := k
			for e+1 < len(oldPlain) && deleted[e+1] {
				e++
			}
			at = textIdx[e] + 1
		case k > 0:
			at = textIdx[k-1] + 1
		case len(textIdx) > 0:
			at = textIdx[0]
		}
		if at < 0 {
			tail = append(tail, ins...)
			continue
		}
		insertAt[at] = append(insertAt[at], ins...)
	}
	var b strings.Builder
	plainPos := 0
	for i, it := range items {
		if ins, ok := insertAt[i]; ok {
			b.WriteString(mtextEscape(string(ins)))
		}
		if !it.cmd {
			dead := plainPos < len(deleted) && deleted[plainPos]
			plainPos += len([]rune(it.plain))
			if dead {
				continue
			}
		}
		b.WriteString(it.raw)
	}
	if ins, ok := insertAt[len(items)]; ok {
		b.WriteString(mtextEscape(string(ins)))
	}
	b.WriteString(mtextEscape(string(tail)))
	// Safety net: a malformed command in the old text (one with no ';') can swallow what follows it.
	// If the result does not display the new text, the formatting is dropped rather than the text.
	if mtextPlainText(b.String()) != newPlain {
		return mtextEscape(newPlain)
	}
	return b.String()
}

// hunk is a deletion of old[a:b] or an insertion of new[b:c] before old[a].
type hunk struct {
	del     bool
	a, b, c int
}

// alignRunes diffs two rune slices. Past a size cap it falls back to one replaced span.
func alignRunes(a, b []rune) []hunk {
	n, m := len(a), len(b)
	p := 0
	for p < n && p < m && a[p] == b[p] {
		p++
	}
	s := 0
	for s < n-p && s < m-p && a[n-1-s] == b[m-1-s] {
		s++
	}
	a2, b2 := a[p:n-s], b[p:m-s]
	n2, m2 := len(a2), len(b2)
	var hs []hunk
	if n2 == 0 && m2 == 0 {
		return nil
	}
	if n2*m2 > 1<<22 || n2 == 0 || m2 == 0 {
		if n2 > 0 {
			hs = append(hs, hunk{del: true, a: p, b: p + n2})
		}
		if m2 > 0 {
			hs = append(hs, hunk{a: p + n2, b: p, c: p + m2})
		}
		return hs
	}
	w := m2 + 1
	dp := make([]uint16, (n2+1)*w)
	for i := n2 - 1; i >= 0; i-- {
		for j := m2 - 1; j >= 0; j-- {
			switch {
			case a2[i] == b2[j]:
				dp[i*w+j] = dp[(i+1)*w+j+1] + 1
			case dp[(i+1)*w+j] >= dp[i*w+j+1]:
				dp[i*w+j] = dp[(i+1)*w+j]
			default:
				dp[i*w+j] = dp[i*w+j+1]
			}
		}
	}
	i, j := 0, 0
	for i < n2 || j < m2 {
		switch {
		case i < n2 && j < m2 && a2[i] == b2[j]:
			i++
			j++
		case j < m2 && (i == n2 || dp[i*w+j+1] >= dp[(i+1)*w+j]):
			j0 := j
			for j < m2 && (i == n2 || (a2[i] != b2[j] && dp[i*w+j+1] >= dp[(i+1)*w+j])) {
				j++
			}
			hs = append(hs, hunk{a: p + i, b: p + j0, c: p + j})
		default:
			i0 := i
			for i < n2 && (j == m2 || (a2[i] != b2[j] && dp[(i+1)*w+j] > dp[i*w+j+1])) {
				i++
			}
			if i == i0 {
				i++
			}
			hs = append(hs, hunk{del: true, a: p + i0, b: p + i})
		}
	}
	return hs
}

// decodeU reads a backslash-U-plus escape with four hex digits at the start of s.
func decodeU(s string) (string, bool) {
	if len(s) < 7 || s[1] != 'U' || s[2] != '+' {
		return "", false
	}
	dec := dxf.DecodeText(s[:7])
	return dec, utf8.RuneCountInString(dec) == 1 && dec != s[:1]
}

func mtextEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\n':
			b.WriteString("\\P")
		case '\r':
		case '\\':
			b.WriteString("\\\\")
		case '{':
			b.WriteString("\\{")
		case '}':
			b.WriteString("\\}")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
