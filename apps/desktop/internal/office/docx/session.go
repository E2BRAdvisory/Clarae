package docx

import (
	"bytes"
	"encoding/json"
	"image"
	_ "image/gif"  // image.DecodeConfig of the pictures the user inserts
	_ "image/jpeg" // idem
	_ "image/png"  // idem
	"math"
	"strconv"
	"strings"
	"sync"

	"clarae/apps/desktop/internal/office/opc"
)

// KindTextDoc is the session kind of an open document (the EmbedKind of the editor).
const KindTextDoc = "textdoc"

const (
	relPrefix     = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
	relHyperlink  = relPrefix + "hyperlink"
	relImage      = relPrefix + "image"
	relNumbering  = relPrefix + "numbering"
	relStyles     = relPrefix + "styles"
	relSettings   = relPrefix + "settings"
	relComments   = relPrefix + "comments"
	relOfficeDoc  = relPrefix + "officeDocument"
	ctNumbering   = "application/vnd.openxmlformats-officedocument.wordprocessingml.numbering+xml"
	ctMainPrefix  = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	ctMainMacro   = "application/vnd.ms-word.document.macroEnabled.12"
	maxDocXMLNode = 2_000_000
	// MaxImageBytes is the largest picture ReadImage returns and AddImage takes (the limit of the
	// binaries of the frontend).
	MaxImageBytes = 32 << 20
	// MaxDocJSON is the largest document JSON Save reads.
	MaxDocJSON = 128 << 20
)

// DefaultLimits are the archive limits of a document: the opc defaults, with a part capped at
// 64 MiB and the DOM of document.xml at 2 million nodes (a larger one would not fit in the memory of
// a WebAssembly module; a 100-page document has about 30 thousand).
func DefaultLimits() opc.Limits {
	l := opc.DefaultLimits()
	l.MaxPartSize = 64 << 20
	l.MaxTotalSize = 256 << 20
	return l
}

// Section is the page setup of the last section of the document, in twips (1/20 pt).
type Section struct {
	PageW        int  `json:"pageW"`
	PageH        int  `json:"pageH"`
	MarginTop    int  `json:"marginTop"`
	MarginRight  int  `json:"marginRight"`
	MarginBottom int  `json:"marginBottom"`
	MarginLeft   int  `json:"marginLeft"`
	Header       int  `json:"header"`
	Footer       int  `json:"footer"`
	Gutter       int  `json:"gutter"`
	Landscape    bool `json:"landscape"`
	Columns      int  `json:"columns"`
}

// Result is what Open returns.
type Result struct {
	Doc      *Node       `json:"doc"`
	Styles   []StyleInfo `json:"styles"`
	Section  Section     `json:"section"`
	ReadOnly bool        `json:"readOnly"`
	Reason   string      `json:"reason,omitempty"`  // the first of Reasons
	Reasons  []string    `json:"reasons,omitempty"` // codes, see schema.md
	Images   []ImageInfo `json:"images"`
}

// Session is an open document: the original package, kept so that what the engine does not model is
// copied back byte for byte, and the opaque fragments the document nodes refer to. It implements
// session.Session. Methods are safe for concurrent use.
type Session struct {
	mu     sync.Mutex
	pkg    *opc.Package
	docPt  string
	root   *xnode
	body   *xnode
	sect   *xnode
	st     *store
	styles *styleSet
	num    *numberingSet

	stylesPart, numPart string
	baseline            []byte
	readOnly            bool
	reasons             []string
	added               map[string]bool // image relationships AddImage created and the document may not use
	// stash keeps, until Close, the pictures AddImage brought that a saved document did not use: their
	// part and relationship are out of the written bytes, but a later undo can bring the image node
	// back and the next Save writes them again.
	stash     map[string]*stashedImage
	nextDocPr int
	closed    bool
}

// Kind implements session.Session.
func (s *Session) Kind() string { return KindTextDoc }

// Close releases the package.
func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.pkg, s.root, s.body, s.sect, s.st, s.styles, s.num, s.baseline = nil, nil, nil, nil, nil, nil, nil, nil
	s.stash = nil
	return nil
}

func findRel(pkg *opc.Package, source, typ string) (opc.Relationship, bool) {
	rels, err := pkg.Rels(source)
	if err != nil {
		return opc.Relationship{}, false
	}
	for _, r := range rels {
		if strings.HasSuffix(r.Type, typ) && !strings.EqualFold(r.TargetMode, "External") {
			return r, true
		}
	}
	return opc.Relationship{}, false
}

// Open parses a .docx. It returns the session (the caller registers it) and the document for the
// editor. A document with content the engine cannot rewrite opens read-only: Result.ReadOnly.
func Open(data []byte, lim opc.Limits) (*Session, *Result, error) {
	pkg, err := opc.Open(data, lim)
	if err != nil {
		return nil, nil, wrapOPC(err)
	}
	pkgRels, err := pkg.Rels("")
	if err != nil {
		return nil, nil, wrapOPC(err)
	}
	var docPt string
	for _, r := range pkgRels {
		if r.Type == relOfficeDoc && !strings.EqualFold(r.TargetMode, "External") {
			if t, ok := opc.ResolveTarget("", r); ok && pkg.Has(t) {
				docPt = t
				break
			}
		}
	}
	if docPt == "" {
		for _, r := range pkgRels {
			if strings.HasSuffix(r.Type, "/officeDocument") {
				return nil, nil, unsupported("this is an Office Open XML Strict or non-Word package")
			}
		}
		return nil, nil, invalid("the package has no main document part")
	}
	if ct := pkg.ContentType(docPt); !strings.HasPrefix(ct, ctMainPrefix) && ct != ctMainMacro {
		return nil, nil, unsupported("the main part is %q, not a Word document", ct)
	}
	raw, err := pkg.ReadPart(docPt)
	if err != nil {
		return nil, nil, wrapOPC(err)
	}
	root, err := parseXML(raw, maxDocXMLNode)
	if err != nil {
		return nil, nil, err
	}
	if root.Local != "document" || root.NS != nsW {
		if root.Local == "document" && strings.Contains(root.NS, "purl.oclc.org") {
			return nil, nil, unsupported("Office Open XML Strict documents")
		}
		return nil, nil, invalid("the root element is %q, want w:document", root.Local)
	}
	body := root.child(nsW, "body")
	if body == nil {
		return nil, nil, invalid("the document has no body")
	}
	s := &Session{pkg: pkg, docPt: docPt, root: root, body: body, st: newStore(), added: map[string]bool{}, stash: map[string]*stashedImage{}}

	// Styles and numbering.
	var stylesRoot, numRoot *xnode
	s.stylesPart, s.numPart = "word/styles.xml", "word/numbering.xml"
	if r, ok := findRel(pkg, docPt, "/styles"); ok {
		if t, ok := opc.ResolveTarget(docPt, r); ok && pkg.Has(t) {
			s.stylesPart = t
			if b, err := pkg.ReadPart(t); err == nil {
				stylesRoot, _ = parseXML(b, maxDocXMLNode)
				if stylesRoot != nil && !stylesRoot.is(nsW, "styles") {
					stylesRoot = nil
				}
			}
		}
	}
	if r, ok := findRel(pkg, docPt, "/numbering"); ok {
		if t, ok := opc.ResolveTarget(docPt, r); ok && pkg.Has(t) {
			s.numPart = t
			if b, err := pkg.ReadPart(t); err == nil {
				numRoot, _ = parseXML(b, maxDocXMLNode)
				if numRoot != nil && !numRoot.is(nsW, "numbering") {
					numRoot = nil
				}
			}
		}
	}
	s.styles = newStyleSet(stylesRoot)
	s.num = newNumberingSet(numRoot)

	// The final section properties stay with the session; everything else of the body is content.
	var content []*xnode
	for i := len(body.Kids) - 1; i >= 0; i-- {
		if body.Kids[i].is(nsW, "sectPr") {
			s.sect = body.Kids[i]
			break
		}
	}
	for _, k := range body.Kids {
		if k != s.sect {
			content = append(content, k)
		}
	}
	s.nextDocPr = 1
	root.walk(func(e *xnode) {
		if e.Local == "docPr" && e.NS == nsWP {
			if v, ok := atoiStrict(attrOf(e, "id")); ok && v >= s.nextDocPr {
				s.nextDocPr = v + 1
			}
		}
	})

	rels := map[string]opc.Relationship{}
	rs, err := pkg.Rels(docPt)
	if err != nil {
		return nil, nil, wrapOPC(err)
	}
	for _, r := range rs {
		rels[r.ID] = r
	}
	rd := &reader{st: s.st, styles: s.styles, num: s.num, pkg: pkg, rels: rels, source: docPt, seenImg: map[string]bool{}}
	doc := &Node{Type: NodeDoc, Content: rd.blocks(content)}
	if len(doc.Content) == 0 {
		doc.Content = []*Node{{Type: NodeParagraph}}
	}
	if err := canonicalize(doc, 0); err != nil {
		return nil, nil, err
	}
	s.reasons = s.scanReadOnly()
	s.readOnly = len(s.reasons) > 0
	s.baseline, err = json.Marshal(doc)
	if err != nil {
		return nil, nil, invalid("the document cannot be encoded: %v", err)
	}
	res := &Result{Doc: doc, Styles: s.styles.infos(), Section: s.section(), ReadOnly: s.readOnly, Reasons: s.reasons, Images: rd.images}
	if res.Images == nil {
		res.Images = []ImageInfo{}
	}
	if len(s.reasons) > 0 {
		res.Reason = s.reasons[0]
	}
	return s, res, nil
}

func (s *Session) section() Section {
	sec := Section{PageW: 12240, PageH: 15840, MarginTop: 1440, MarginRight: 1440, MarginBottom: 1440, MarginLeft: 1440, Header: 720, Footer: 720, Columns: 1}
	if s.sect == nil {
		return sec
	}
	num := func(n *xnode, name string, dst *int) {
		if n == nil {
			return
		}
		if v, ok := n.wattr(name); ok {
			if i, ok := atoiStrict(v); ok && i >= 0 && i < 1_000_000 {
				*dst = i
			}
		}
	}
	if sz := s.sect.child(nsW, "pgSz"); sz != nil {
		num(sz, "w", &sec.PageW)
		num(sz, "h", &sec.PageH)
		if o, _ := sz.wattr("orient"); o == "landscape" {
			sec.Landscape = true
		}
	}
	if mar := s.sect.child(nsW, "pgMar"); mar != nil {
		num(mar, "top", &sec.MarginTop)
		num(mar, "right", &sec.MarginRight)
		num(mar, "bottom", &sec.MarginBottom)
		num(mar, "left", &sec.MarginLeft)
		num(mar, "header", &sec.Header)
		num(mar, "footer", &sec.Footer)
		num(mar, "gutter", &sec.Gutter)
	}
	if c := s.sect.child(nsW, "cols"); c != nil {
		num(c, "num", &sec.Columns)
		if sec.Columns < 1 {
			sec.Columns = 1
		}
	}
	return sec
}

// Save writes the document back. Parts that were not touched are copied byte for byte; if the
// document is exactly what Open (or the last Save) produced, the whole package is. It fails with
// "read-only:" for a document that opened read-only.
func (s *Session) Save(docJSON []byte) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, invalid("the document is closed")
	}
	if s.readOnly {
		return nil, &Error{Kind: ErrReadOnly, Reason: "the document has " + strings.Join(s.reasons, ", ") + " and cannot be rewritten"}
	}
	if len(docJSON) > MaxDocJSON {
		return nil, tooLarge("the document JSON is %d bytes", len(docJSON))
	}
	var doc Node
	if err := json.Unmarshal(docJSON, &doc); err != nil {
		return nil, &Error{Kind: ErrInvalid, Reason: "the document JSON", Err: err}
	}
	if doc.Type != NodeDoc {
		return nil, invalid("the root node is %q, want %q", doc.Type, NodeDoc)
	}
	if err := canonicalize(&doc, 0); err != nil {
		return nil, err
	}
	canon, err := json.Marshal(&doc)
	if err != nil {
		return nil, invalid("the document cannot be encoded: %v", err)
	}
	if bytes.Equal(canon, s.baseline) {
		out, err := s.pkg.Bytes()
		return out, wrapOPC(err)
	}

	rc := *s.root
	rc.Attr = append([]xattr(nil), s.root.Attr...)
	s.num.cursor = 0
	w := &writer{s: s, reserved: s.stashIDs(), root: &rc, usedOnce: map[string]bool{}, usedRuns: map[string]bool{}, usedImgs: map[string]bool{}, nextDocPr: s.nextDocPr}
	w.b = rootPrefixes(&rc)
	if rs, err := s.pkg.Rels(s.docPt); err == nil {
		w.rels = rs
	} else {
		return nil, wrapOPC(err)
	}
	sec := s.section()
	w.usable = max(sec.PageW-sec.MarginLeft-sec.MarginRight, 1440)
	kids, err := w.blocks(doc.Content, 0)
	if err != nil {
		return nil, err
	}
	if len(kids) == 0 || !kids[len(kids)-1].is(nsW, "p") {
		kids = append(kids, w.emptyP())
	}
	nb := *s.body
	nb.Kids = kids
	if s.sect != nil {
		nb.Kids = append(nb.Kids, s.sect)
	}
	rc.Kids = make([]*xnode, len(s.root.Kids))
	for i, k := range s.root.Kids {
		if k == s.body {
			rc.Kids[i] = &nb
		} else {
			rc.Kids[i] = k
		}
	}
	docXML := serialize(&rc)

	// Commit: nothing above changed the package.
	if err := s.pkg.SetPart(s.docPt, "", docXML); err != nil {
		return nil, wrapOPC(err)
	}
	if s.styles.dirty && s.styles.root != nil {
		if err := s.pkg.SetPart(s.stylesPart, "", serialize(s.styles.root)); err != nil {
			return nil, wrapOPC(err)
		}
		s.styles.dirty = false
	}
	if s.num.dirty && s.num.root != nil {
		if !s.pkg.Has(s.numPart) {
			if err := s.pkg.SetPart(s.numPart, ctNumbering, serialize(s.num.root)); err != nil {
				return nil, wrapOPC(err)
			}
			rel := opc.Relationship{ID: w.newRelID(), Type: relNumbering, Target: relTarget(s.docPt, s.numPart)}
			w.rels = append(w.rels, rel)
			w.relsDirty = true
		} else if err := s.pkg.SetPart(s.numPart, "", serialize(s.num.root)); err != nil {
			return nil, wrapOPC(err)
		}
		s.num.dirty = false
	}
	// Pictures restored from the stash are used by this document: their part comes back.
	for id := range w.restored {
		st := s.stash[id]
		if st == nil {
			continue
		}
		if err := s.pkg.SetPart(st.part, st.contentType, st.data); err != nil {
			return nil, wrapOPC(err)
		}
		delete(s.stash, id)
	}
	// Pictures that AddImage brought and the document does not use are dropped from the written
	// bytes, but kept in the session (a later undo can bring them back).
	if len(s.added) > 0 {
		kept := w.rels[:0:0]
		for _, r := range w.rels {
			if s.added[r.ID] && !w.usedImgs[r.ID] {
				if t, ok := opc.ResolveTarget(s.docPt, r); ok {
					if data, err := s.pkg.ReadPart(t); err == nil {
						s.stash[r.ID] = &stashedImage{rel: r, part: t, contentType: s.pkg.ContentType(t), data: data}
					}
					s.pkg.DeletePart(t)
				}
				w.relsDirty = true
				continue
			}
			kept = append(kept, r)
		}
		w.rels = kept
	}
	if w.relsDirty {
		if err := s.pkg.SetRels(s.docPt, w.rels); err != nil {
			return nil, wrapOPC(err)
		}
	}
	s.root, s.body = &rc, &nb
	s.nextDocPr = w.nextDocPr
	s.baseline = canon
	out, err := s.pkg.Bytes()
	return out, wrapOPC(err)
}

// stashedImage is an AddImage picture that is not in the package at the moment.
type stashedImage struct {
	rel         opc.Relationship
	part        string
	contentType string
	data        []byte
}

func (s *Session) stashIDs() []string {
	ids := make([]string, 0, len(s.stash))
	for id := range s.stash {
		ids = append(ids, id)
	}
	return ids
}

func (s *Session) stashHasPart(name string) bool {
	for _, st := range s.stash {
		if strings.EqualFold(st.part, name) {
			return true
		}
	}
	return false
}

// relTarget is the Target of a relationship from source to target (both part names).
func relTarget(source, target string) string {
	sd := strings.Split(source, "/")
	sd = sd[:len(sd)-1]
	td := strings.Split(target, "/")
	i := 0
	for i < len(sd) && i < len(td)-1 && sd[i] == td[i] {
		i++
	}
	var parts []string
	for j := i; j < len(sd); j++ {
		parts = append(parts, "..")
	}
	parts = append(parts, td[i:]...)
	return strings.Join(parts, "/")
}

// createNum adds a list definition to the numbering part (creating the part if the document has none).
func (s *Session) createNum(ordered bool) string {
	if s.num.root == nil {
		root := &xnode{Prefix: "w", Local: "numbering", NS: nsW, Attr: []xattr{{Prefix: "xmlns", Local: "w", NS: "", Value: nsW}}}
		s.num.root = root
	}
	return s.num.create(ordered, rootPrefixes(s.num.root))
}

// ReadImage returns the bytes and content type of an image relationship of the document.
func (s *Session) ReadImage(rID string) ([]byte, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, "", invalid("the document is closed")
	}
	rels, err := s.pkg.Rels(s.docPt)
	if err != nil {
		return nil, "", wrapOPC(err)
	}
	for _, r := range rels {
		if r.ID != rID {
			continue
		}
		t, ok := opc.ResolveTarget(s.docPt, r)
		if !ok || !strings.HasSuffix(r.Type, "/image") {
			return nil, "", invalid("relationship %q is not an embedded image", rID)
		}
		ct := s.pkg.ContentType(t)
		if !strings.HasPrefix(ct, "image/") {
			return nil, "", unsupported("the content type %q of relationship %q is not an image", ct, rID)
		}
		if n, _ := s.pkg.PartSize(t); n > MaxImageBytes {
			return nil, "", tooLarge("the image is %d bytes (limit %d)", n, MaxImageBytes)
		}
		data, err := s.pkg.ReadPart(t)
		if err != nil {
			return nil, "", wrapOPC(err)
		}
		return data, ct, nil
	}
	return nil, "", invalid("no relationship %q", rID)
}

// AddedImage is what AddImage returns: the relationship to put in an image node and the natural
// size in points when it could be read (0 otherwise).
type AddedImage struct {
	RID    string  `json:"rId"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

var imageTypes = map[string]string{
	"image/png": "png", "image/jpeg": "jpeg", "image/gif": "gif", "image/bmp": "bmp", "image/tiff": "tiff",
}

func sniffImage(data []byte, ct string) bool {
	switch ct {
	case "image/png":
		return bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n"))
	case "image/jpeg":
		return bytes.HasPrefix(data, []byte("\xff\xd8\xff"))
	case "image/gif":
		return bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a"))
	case "image/bmp":
		return bytes.HasPrefix(data, []byte("BM"))
	case "image/tiff":
		return bytes.HasPrefix(data, []byte("II*\x00")) || bytes.HasPrefix(data, []byte("MM\x00*"))
	}
	return false
}

// AddImage stores a picture in the package and returns the relationship the image node refers to.
// A picture the saved document does not use is removed again by Save.
func (s *Session) AddImage(data []byte, contentType string) (AddedImage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return AddedImage{}, invalid("the document is closed")
	}
	if s.readOnly {
		return AddedImage{}, &Error{Kind: ErrReadOnly, Reason: "the document is read-only"}
	}
	ext, ok := imageTypes[contentType]
	if !ok {
		return AddedImage{}, unsupported("the image type %q (PNG, JPEG, GIF, BMP and TIFF are accepted)", contentType)
	}
	if len(data) == 0 || len(data) > MaxImageBytes {
		return AddedImage{}, tooLarge("the image is %d bytes (limit %d)", len(data), MaxImageBytes)
	}
	if !sniffImage(data, contentType) {
		return AddedImage{}, invalid("the picture is not a valid %s", contentType)
	}
	var out AddedImage
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && cfg.Width > 0 && cfg.Height > 0 {
		out.Width, out.Height = math.Round(float64(cfg.Width)*0.75*100)/100, math.Round(float64(cfg.Height)*0.75*100)/100
	}
	rels, err := s.pkg.Rels(s.docPt)
	if err != nil {
		return AddedImage{}, wrapOPC(err)
	}
	name := ""
	for i := 1; ; i++ {
		name = "word/media/clarae-image" + strconv.Itoa(i) + "." + ext
		if !s.pkg.Has(name) && !s.stashHasPart(name) {
			break
		}
	}
	// SetPart declares the content type with an Override unless the Default of the extension says it:
	// an existing Default is never rewritten (it types the other parts with that extension).
	if err := s.pkg.SetPart(name, contentType, data); err != nil {
		return AddedImage{}, wrapOPC(err)
	}
	w := &writer{rels: rels, reserved: s.stashIDs()}
	id := w.newRelID()
	rels = append(rels, opc.Relationship{ID: id, Type: relImage, Target: relTarget(s.docPt, name)})
	if err := s.pkg.SetRels(s.docPt, rels); err != nil {
		return AddedImage{}, wrapOPC(err)
	}
	s.added[id] = true
	out.RID = id
	return out, nil
}
