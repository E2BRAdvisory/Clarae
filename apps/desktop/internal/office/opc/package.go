package opc

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"path"
	"strings"
	"time"
)

// epoch is the modification time of the parts the package writes itself: 1980-01-01 00:00 UTC (the
// start of ZIP time), so that the same edit always produces the same bytes.
var epoch = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)

type part struct {
	name string // as spelled in the file
	// An untouched part keeps its entry and is copied raw; a part set by the caller has data.
	file *zip.File
	data []byte
}

// Package is an OPC package in memory. It is not safe for concurrent use.
type Package struct {
	limits Limits
	parts  []*part          // in the order of the archive
	index  map[string]*part // canonical name -> part
	ct     *ContentTypes
	ctDirt bool // content types changed: [Content_Types].xml is regenerated
	total  int64
}

// Open parses a package. The data is kept (the parts are read from it on demand), so the caller
// must not modify it afterwards.
func Open(data []byte, lim Limits) (*Package, error) {
	lim = lim.withDefaults()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, invalidWrap(err, "not a ZIP archive")
	}
	if len(zr.File) > lim.MaxEntries {
		return nil, limit("%d entries (limit %d)", len(zr.File), lim.MaxEntries)
	}
	p := &Package{limits: lim, index: map[string]*part{}}
	// withDefaults made the limits positive: the conversions cannot wrap.
	maxPart, floor, maxTotal, maxRatio := uint64(lim.MaxPartSize), uint64(lim.RatioFloor), uint64(lim.MaxTotalSize), uint64(lim.MaxRatio) //nolint:gosec // positive, see above
	var total, compressed uint64
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/") {
			// A directory entry names no part. A name with a ".." is still refused.
			if err := checkName(strings.TrimSuffix(f.Name, "/")); err != nil {
				return nil, err
			}
			continue
		}
		if err := checkName(f.Name); err != nil {
			return nil, err
		}
		key := canonical(f.Name)
		if _, dup := p.index[key]; dup {
			return nil, invalid("duplicate part name %q (names are compared ignoring case)", f.Name)
		}
		if f.Flags&0x1 != 0 {
			return nil, invalid("part %q is encrypted", f.Name)
		}
		if f.Method != zip.Store && f.Method != zip.Deflate {
			return nil, invalid("part %q uses the unsupported compression method %d", f.Name, f.Method)
		}
		if f.UncompressedSize64 > maxPart {
			return nil, limit("part %q is %d bytes (limit %d)", f.Name, f.UncompressedSize64, lim.MaxPartSize)
		}
		if f.UncompressedSize64 > floor &&
			(f.CompressedSize64 == 0 || f.UncompressedSize64/f.CompressedSize64 > maxRatio) {
			return nil, limit("part %q compresses more than %d:1 (a zip bomb?)", f.Name, lim.MaxRatio)
		}
		total += f.UncompressedSize64
		compressed += f.CompressedSize64
		if total > maxTotal {
			return nil, limit("the parts add up to more than %d bytes", lim.MaxTotalSize)
		}
		pt := &part{name: f.Name, file: f}
		p.parts = append(p.parts, pt)
		p.index[key] = pt
	}
	if compressed > uint64(len(data)) {
		return nil, invalid("the entries overlap: %d compressed bytes in a %d byte archive", compressed, len(data))
	}
	if total > floor && (compressed == 0 || total/compressed > maxRatio) {
		return nil, limit("the archive compresses more than %d:1 (a zip bomb?)", lim.MaxRatio)
	}
	p.total = int64(total)
	ctPart, ok := p.index[canonical(ContentTypesName)]
	if !ok {
		return nil, invalid("%s is missing: not an OPC package", ContentTypesName)
	}
	raw, err := p.read(ctPart)
	if err != nil {
		return nil, err
	}
	if p.ct, err = parseContentTypes(raw); err != nil {
		return nil, err
	}
	return p, nil
}

// read returns a copy of the bytes of a part: decompressed from the archive, capped at its declared
// size (a header that lies cannot make it allocate more), and checked against its CRC by archive/zip.
func (p *Package) read(pt *part) ([]byte, error) {
	if pt.file == nil {
		return append([]byte(nil), pt.data...), nil
	}
	rc, err := pt.file.Open()
	if err != nil {
		return nil, invalidWrap(err, "part %q", pt.name)
	}
	defer func() { _ = rc.Close() }()
	want := int64(pt.file.UncompressedSize64) //nolint:gosec // Open refused anything above MaxPartSize
	buf := make([]byte, 0, min(want, 1<<20))
	out := bytes.NewBuffer(buf)
	n, err := io.Copy(out, io.LimitReader(rc, want+1))
	if err != nil {
		return nil, invalidWrap(err, "part %q", pt.name)
	}
	if n != want {
		return nil, invalid("part %q is %d bytes, its header says %d", pt.name, n, want)
	}
	return out.Bytes(), nil
}

// Names lists the parts in the order of the archive (a part set for the first time comes last).
func (p *Package) Names() []string {
	out := make([]string, len(p.parts))
	for i, pt := range p.parts {
		out[i] = pt.name
	}
	return out
}

// Has tells whether the package has the part, ignoring case.
func (p *Package) Has(name string) bool {
	_, ok := p.index[canonical(name)]
	return ok
}

// Part returns a copy of the bytes of a part. [Content_Types].xml is the original text until a
// content type changes, then the regenerated one.
func (p *Package) Part(name string) ([]byte, bool) {
	data, err := p.ReadPart(name)
	if err != nil {
		return nil, false
	}
	return data, true
}

// ReadPart is Part with the reason it failed: a part that is not there, or a damaged one.
func (p *Package) ReadPart(name string) ([]byte, error) {
	pt, ok := p.index[canonical(name)]
	if !ok {
		return nil, invalid("no part %q", name)
	}
	return p.read(pt)
}

// PartSize is the size of a part without reading it (the declared one for an untouched part).
func (p *Package) PartSize(name string) (int64, bool) {
	pt, ok := p.index[canonical(name)]
	if !ok {
		return 0, false
	}
	if pt.file != nil {
		return int64(pt.file.UncompressedSize64), true //nolint:gosec // Open refused anything above MaxPartSize
	}
	return int64(len(pt.data)), true
}

// ContentType is the content type of a part: its Override, else the Default of its extension, else "".
func (p *Package) ContentType(name string) string {
	name = strings.TrimPrefix(name, "/")
	for _, o := range p.ct.Overrides {
		if strings.EqualFold(strings.TrimPrefix(o.PartName, "/"), name) {
			return o.ContentType
		}
	}
	ext := strings.TrimPrefix(path.Ext(name), ".")
	for _, d := range p.ct.Defaults {
		if strings.EqualFold(d.Extension, ext) {
			return d.ContentType
		}
	}
	return ""
}

// ContentTypes returns a copy of the parsed content types.
func (p *Package) ContentTypes() ContentTypes {
	return ContentTypes{
		Defaults:  append([]Default(nil), p.ct.Defaults...),
		Overrides: append([]Override(nil), p.ct.Overrides...),
	}
}

// SetPart creates or replaces a part and makes its content type contentType (an empty one keeps
// the current type of an existing part). A Default of the extension that already says it is enough;
// otherwise an Override is written. [Content_Types].xml itself is managed by the package.
func (p *Package) SetPart(name, contentType string, data []byte) error {
	name = strings.TrimPrefix(name, "/")
	if err := checkName(name); err != nil {
		return err
	}
	key := canonical(name)
	if key == canonical(ContentTypesName) {
		return invalid("%s is managed by the package", ContentTypesName)
	}
	if int64(len(data)) > p.limits.MaxPartSize {
		return limit("part %q is %d bytes (limit %d)", name, len(data), p.limits.MaxPartSize)
	}
	if contentType == "" {
		contentType = p.ContentType(name)
		if contentType == "" {
			return invalid("part %q has no content type", name)
		}
	}
	pt, ok := p.index[key]
	if !ok {
		if len(p.parts) >= p.limits.MaxEntries {
			return limit("%d entries (limit %d)", len(p.parts)+1, p.limits.MaxEntries)
		}
		pt = &part{name: name}
		p.parts = append(p.parts, pt)
		p.index[key] = pt
	}
	pt.file = nil
	pt.data = append([]byte(nil), data...)
	p.setContentType(name, contentType)
	return nil
}

// setContentType makes ContentType(name) == ct with the least change.
func (p *Package) setContentType(name, ct string) {
	if p.ContentType(name) == ct {
		// Both an Override of another case of the name and a Default may say it: nothing to do.
		return
	}
	lower := strings.ToLower(name)
	kept := p.ct.Overrides[:0:0]
	for _, o := range p.ct.Overrides {
		if strings.ToLower(strings.TrimPrefix(o.PartName, "/")) != lower {
			kept = append(kept, o)
		}
	}
	p.ct.Overrides = kept
	if p.ContentType(name) != ct { // the Default of the extension does not say it
		p.ct.Overrides = append(p.ct.Overrides, Override{PartName: "/" + name, ContentType: ct})
	}
	p.ctDirt = true
}

// AddDefault declares the content type of an extension, replacing a Default of the same extension.
func (p *Package) AddDefault(ext, contentType string) {
	ext = strings.TrimPrefix(ext, ".")
	for i, d := range p.ct.Defaults {
		if strings.EqualFold(d.Extension, ext) {
			if d.ContentType != contentType {
				p.ct.Defaults[i].ContentType = contentType
				p.ctDirt = true
			}
			return
		}
	}
	p.ct.Defaults = append(p.ct.Defaults, Default{Extension: ext, ContentType: contentType})
	p.ctDirt = true
}

// DeletePart removes a part, its Override and its relationships part. Relationships of other parts
// that point to it are the caller's to remove (Check reports them).
func (p *Package) DeletePart(name string) bool {
	name = strings.TrimPrefix(name, "/")
	key := canonical(name)
	if key == canonical(ContentTypesName) {
		return false
	}
	if _, ok := p.index[key]; !ok {
		return false
	}
	p.remove(key)
	if !strings.HasSuffix(key, ".rels") {
		p.remove(canonical(RelsName(name)))
	}
	lower := strings.ToLower(name)
	kept := p.ct.Overrides[:0:0]
	for _, o := range p.ct.Overrides {
		if strings.ToLower(strings.TrimPrefix(o.PartName, "/")) != lower {
			kept = append(kept, o)
		}
	}
	if len(kept) != len(p.ct.Overrides) {
		p.ct.Overrides = kept
		p.ctDirt = true
	}
	return true
}

func (p *Package) remove(key string) {
	if _, ok := p.index[key]; !ok {
		return
	}
	delete(p.index, key)
	kept := p.parts[:0:0]
	for _, pt := range p.parts {
		if canonical(pt.name) != key {
			kept = append(kept, pt)
		}
	}
	p.parts = kept
}

// Rels returns the relationships of a source part ("" for the package). A source without a
// relationships part has none.
func (p *Package) Rels(source string) ([]Relationship, error) {
	data, err := p.ReadPart(RelsName(source))
	if err != nil {
		if !p.Has(RelsName(source)) {
			return nil, nil
		}
		return nil, err
	}
	return parseRels(data)
}

// SetRels writes the relationships part of source, declaring the "rels" Default if the package
// lacks it. An empty list removes the part.
func (p *Package) SetRels(source string, rels []Relationship) error {
	name := RelsName(source)
	if len(rels) == 0 {
		p.DeletePart(name)
		return nil
	}
	seen := map[string]bool{}
	for _, r := range rels {
		if r.ID == "" || seen[r.ID] {
			return invalid("relationship Id %q is empty or repeated", r.ID)
		}
		seen[r.ID] = true
	}
	p.AddDefault("rels", RelsContentType)
	return p.SetPart(name, RelsContentType, relsBytes(rels))
}

// Check verifies that the package is consistent: every part but [Content_Types].xml has a content
// type, every Override names a part, and every internal relationship has a target that exists. It
// is a check for the engines' tests and for a document before it is saved, not a validator of the
// content of the parts.
func (p *Package) Check() error {
	var problems []string
	for _, pt := range p.parts {
		if canonical(pt.name) == canonical(ContentTypesName) {
			continue
		}
		if p.ContentType(pt.name) == "" {
			problems = append(problems, fmt.Sprintf("part %q has no content type", pt.name))
		}
	}
	for _, o := range p.ct.Overrides {
		if !p.Has(o.PartName) {
			problems = append(problems, fmt.Sprintf("override of %q names no part", o.PartName))
		}
	}
	for _, pt := range p.parts {
		source, ok := SourceOfRels(pt.name)
		if !ok {
			continue
		}
		if source != "" && !p.Has(source) {
			problems = append(problems, fmt.Sprintf("relationships %q belong to no part", pt.name))
			continue
		}
		rels, err := p.Rels(source)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		for _, r := range rels {
			if strings.EqualFold(r.TargetMode, "External") {
				continue
			}
			target, ok := ResolveTarget(source, r)
			if !ok || !p.Has(target) {
				problems = append(problems, fmt.Sprintf("relationship %s of %q targets the missing part %q", r.ID, source, r.Target))
			}
		}
	}
	if len(problems) > 0 {
		return &Error{Kind: ErrInvalid, Reason: strings.Join(problems, "; ")}
	}
	return nil
}

// Bytes writes the package. Untouched parts are copied as raw compressed bytes with their original
// header; set parts are deflated. The output is deterministic.
func (p *Package) Bytes() ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, pt := range p.parts {
		if canonical(pt.name) == canonical(ContentTypesName) && p.ctDirt {
			if err := writeDeflated(zw, pt.name, p.ct.bytes(), pt.file); err != nil {
				return nil, err
			}
			continue
		}
		if pt.file != nil {
			if err := copyRaw(zw, pt.file); err != nil {
				return nil, err
			}
			continue
		}
		if err := writeDeflated(zw, pt.name, pt.data, nil); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeDeflated(zw *zip.Writer, name string, data []byte, like *zip.File) error {
	h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: epoch}
	if like != nil {
		h.Modified = like.Modified
	}
	w, err := zw.CreateHeader(h)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

// copyRaw copies an entry without decompressing it: the same compressed bytes and CRC under the
// same header. The zip64 extra field is dropped (the writer adds its own where needed); the other
// extra fields stay.
func copyRaw(zw *zip.Writer, f *zip.File) error {
	rd, err := f.OpenRaw()
	if err != nil {
		return invalidWrap(err, "part %q", f.Name)
	}
	h := f.FileHeader // a copy
	h.Extra = stripExtra(h.Extra, 0x0001)
	h.Modified = time.Time{} // the DOS date and time fields carry the time the entry had
	w, err := zw.CreateRaw(&h)
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, rd); err != nil {
		return invalidWrap(err, "part %q", f.Name)
	}
	return nil
}

// stripExtra removes the field with the given id from a ZIP extra block.
func stripExtra(extra []byte, id uint16) []byte {
	var out []byte
	for len(extra) >= 4 {
		tag := uint16(extra[0]) | uint16(extra[1])<<8
		size := int(uint16(extra[2]) | uint16(extra[3])<<8)
		if 4+size > len(extra) {
			break // a damaged tail is dropped
		}
		if tag != id {
			out = append(out, extra[:4+size]...)
		}
		extra = extra[4+size:]
	}
	return out
}
