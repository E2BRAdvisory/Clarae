// Package officetext extracts the searchable text of the office documents (.xlsx, .docx, .pptx and
// the text entities of a .dxf) for the full-text index (ADR-0074 §9).
//
// It lives in the core, so it stays small on purpose: it does not import the document engines
// (internal/office/*, which are in clarae-office.wasm, ADR-0074 §6), it reads only the parts that
// hold text, and the packages are read under the same safety limits as the engines.
package officetext

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// MaxText bounds the text produced for one file, so a huge document does not swell the index.
const MaxText = 1 << 20

// Limits on the package, the values of internal/office/opc (ADR-0074 §12).
const (
	maxEntries   = 10_000
	maxTotalSize = 512 << 20
	maxPartSize  = 256 << 20
	maxRatio     = 200
	ratioFloor   = 1 << 20
	// maxTextPart bounds what is read of one text part, whatever the entry declares.
	maxTextPart = 64 << 20
)

// maxXMLBytes bounds the decompressed bytes of all the parts read for one file: past it the
// extraction stops with a warning and keeps what it has. A var so the tests can lower it.
var maxXMLBytes int64 = 64 << 20

// Result is the text of a document and what could not be read of it.
type Result struct {
	Text     string
	Warnings []string
}

// Supported reports whether Extract handles the extension (with its dot, any case).
func Supported(ext string) bool {
	switch strings.ToLower(ext) {
	case ".xlsx", ".docx", ".pptx", ".dxf":
		return true
	}
	return false
}

// Extract returns the text of a document. An error means nothing could be read (not a valid
// package, a limit exceeded); a part that fails to parse is a warning and the rest is kept.
func Extract(ext string, data []byte) (Result, error) {
	ext = strings.ToLower(ext)
	b := &builder{}
	switch ext {
	case ".dxf":
		extractDXF(data, b)
	case ".xlsx", ".docx", ".pptx":
		p, err := openPkg(data)
		if err != nil {
			return Result{}, err
		}
		switch ext {
		case ".xlsx":
			extractXLSX(p, b)
		case ".docx":
			extractDOCX(p, b)
		default:
			extractPPTX(p, b)
		}
	default:
		return Result{}, fmt.Errorf("officetext: unsupported extension %q", ext)
	}
	if b.truncated {
		b.warn("text truncated at %d bytes", MaxText)
	}
	return Result{Text: strings.TrimSpace(b.sb.String()), Warnings: b.warnings}, nil
}

// builder accumulates the text under the MaxText cap.
type builder struct {
	sb         strings.Builder
	warnings   []string
	truncated  bool
	spent      int64 // decompressed bytes of the parts read so far
	overBudget bool
}

// full reports that nothing more is worth reading: the text cap or the byte budget is reached.
func (b *builder) full() bool { return b.truncated || b.overBudget }

// charge accounts n bytes about to be decompressed; false (once, with a warning) past the budget.
func (b *builder) charge(name string, n int64) bool {
	if b.overBudget {
		return false
	}
	if b.spent+n > maxXMLBytes {
		b.overBudget = true
		b.warn("%s: skipped, the document is too large to read in full (limit %d bytes)", name, maxXMLBytes)
		return false
	}
	b.spent += n
	return true
}

func (b *builder) write(s string) {
	if b.truncated || s == "" {
		return
	}
	s = strings.ToValidUTF8(s, "\xef\xbf\xbd")
	if room := MaxText - b.sb.Len(); len(s) > room {
		s = s[:room]
		for len(s) > 0 && !utf8.ValidString(s) { // never cut a rune in half
			s = s[:len(s)-1]
		}
		b.truncated = true
	}
	b.sb.WriteString(s)
}

// sep writes a separator unless the text already ends with whitespace (a newline wins over a space).
func (b *builder) sep(s string) {
	n := b.sb.Len()
	if n == 0 || b.truncated {
		return
	}
	last := b.sb.String()[n-1]
	if last == '\n' || (last == ' ' || last == '\t') && s != "\n" {
		return
	}
	b.write(s)
}

func (b *builder) warn(f string, a ...any) { b.warnings = append(b.warnings, fmt.Sprintf(f, a...)) }

// pkg is an opened OPC package: part names mapped to their zip entries.
type pkg struct {
	parts map[string]*zip.File
	names []string
}

var (
	errUnsafe = errors.New("officetext: unsafe package")
	errNoPart = errors.New("part not found")
)

func openPkg(data []byte) (*pkg, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("officetext: not a zip package: %w", err)
	}
	if len(zr.File) > maxEntries {
		return nil, fmt.Errorf("%w: %d entries", errUnsafe, len(zr.File))
	}
	p := &pkg{parts: make(map[string]*zip.File, len(zr.File))}
	var total, packed uint64
	for _, f := range zr.File {
		if !safeName(f.Name) {
			return nil, fmt.Errorf("%w: part name %q", errUnsafe, f.Name)
		}
		if f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/") {
			continue
		}
		key := strings.ToLower(f.Name)
		if _, dup := p.parts[key]; dup {
			return nil, fmt.Errorf("%w: duplicate part %q", errUnsafe, f.Name)
		}
		if f.UncompressedSize64 > maxPartSize {
			return nil, fmt.Errorf("%w: part %q is %d bytes", errUnsafe, f.Name, f.UncompressedSize64)
		}
		if f.UncompressedSize64 > ratioFloor && f.UncompressedSize64 > uint64(maxRatio)*max(f.CompressedSize64, 1) {
			return nil, fmt.Errorf("%w: part %q compresses too well", errUnsafe, f.Name)
		}
		total += f.UncompressedSize64
		packed += f.CompressedSize64
		if total > maxTotalSize {
			return nil, fmt.Errorf("%w: archive too large", errUnsafe)
		}
		p.parts[key] = f
		p.names = append(p.names, f.Name)
	}
	if total > ratioFloor && total > uint64(maxRatio)*max(packed, 1) {
		return nil, fmt.Errorf("%w: archive compresses too well", errUnsafe)
	}
	sort.Strings(p.names)
	return p, nil
}

// safeName rejects entry names that could escape a directory if ever extracted: absolute paths,
// "." and ".." segments, backslashes, drive letters and NUL.
func safeName(n string) bool {
	if n == "" || strings.ContainsAny(n, "\\\x00:") || strings.HasPrefix(n, "/") {
		return false
	}
	for _, seg := range strings.Split(strings.TrimSuffix(n, "/"), "/") {
		if seg == ".." || seg == "." || seg == "" {
			return false
		}
	}
	return true
}

// read returns the content of a part, bounded whatever the entry declares.
func (p *pkg) read(name string) ([]byte, error) {
	f := p.parts[strings.ToLower(name)]
	if f == nil {
		return nil, errNoPart
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	limit := min(int64(f.UncompressedSize64), maxTextPart) //nolint:gosec // bounded by maxPartSize in openPkg
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("part %q is larger than declared", name)
	}
	return data, nil
}

// match lists the parts directly under dir named prefix*.xml, in numeric order of the number in
// the name (slide2 before slide10).
func (p *pkg) match(dir, prefix string) []string {
	var out []string
	for _, n := range p.names {
		if path.Dir(n) != dir {
			continue
		}
		base := path.Base(n)
		if strings.HasPrefix(base, prefix) && strings.HasSuffix(base, ".xml") {
			out = append(out, n)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := partNumber(out[i]), partNumber(out[j])
		if a != b {
			return a < b
		}
		return out[i] < out[j]
	})
	return out
}

// partNumber is the number in a part name ("slide12.xml" is 12), 0 if there is none.
func partNumber(n string) int {
	base := strings.TrimSuffix(path.Base(n), ".xml")
	i := len(base)
	for i > 0 && base[i-1] >= '0' && base[i-1] <= '9' {
		i--
	}
	v, err := strconv.Atoi(base[i:])
	if err != nil {
		return 0
	}
	return v
}

// scan reads the text of one part into b, warning (not failing) if the part is broken.
func (p *pkg) scan(name string, b *builder, o xmlOpts) {
	if b.full() {
		return
	}
	f := p.parts[strings.ToLower(name)]
	if f == nil {
		return
	}
	if !b.charge(name, int64(min(f.UncompressedSize64, maxPartSize))) {
		return
	}
	data, err := p.read(name)
	if err != nil {
		if !errors.Is(err, errNoPart) {
			b.warn("%s: %v", name, err)
		}
		return
	}
	if o.needsText && !hasTextCells(data) {
		return // a sheet of numbers only: nothing to decode
	}
	if err := scanXML(data, b, o); err != nil {
		b.warn("%s: %v", name, err)
	}
}
