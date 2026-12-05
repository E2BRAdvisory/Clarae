package officeapi

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"

	"clarae/apps/desktop/internal/office/docx"
	"clarae/apps/desktop/internal/office/session"
)

// maxDocxBytes is the largest document the service takes, in bytes before the base64 (the limit
// of the frontend's binaries, ADR-0074 §12).
const maxDocxBytes = 32 << 20

// DocxStyle is a style of the document for the style gallery.
type DocxStyle struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	BasedOn string `json:"basedOn,omitempty"`
	Default bool   `json:"default,omitempty"`
	Heading int    `json:"heading,omitempty"`
	// Next is the style of the paragraph that follows one of this style; QFormat marks the styles of
	// the gallery. PPr and RPr are the modelled properties (internal/office/docx/schema.md).
	Next    string         `json:"next,omitempty"`
	QFormat bool           `json:"qFormat,omitempty"`
	PPr     map[string]any `json:"pPr,omitempty"`
	RPr     map[string]any `json:"rPr,omitempty"`
}

// DocxSection is the page setup of the document, in twips (1/20 pt).
type DocxSection struct {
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

// DocxImageRef names a picture of the document: read it with ReadImage.
type DocxImageRef struct {
	RID         string `json:"rId"`
	ContentType string `json:"contentType"`
}

// DocxOpenResult is an opened document. Doc is the ProseMirror JSON of the document (a string: the
// frontend parses it with its schema, internal/office/docx/schema.md is the contract). ReadOnly
// documents are shown but SaveDocx refuses them; Reasons are the codes of schema.md.
type DocxOpenResult struct {
	Token    string         `json:"token"`
	Doc      string         `json:"doc"`
	Styles   []DocxStyle    `json:"styles"`
	Section  DocxSection    `json:"section"`
	ReadOnly bool           `json:"readOnly"`
	Reason   string         `json:"reason"`
	Reasons  []string       `json:"reasons"`
	Images   []DocxImageRef `json:"images"`
	// HeaderFooter are the headers and footers of the last section (documents as JSON text).
	HeaderFooter DocxHeaderFooter `json:"headerFooter"`
	// Comments are the comments of the margin in file order; their anchors are the "comment" marks and the
	// comment_anchor nodes of Doc. Notes are the footnotes and endnotes (documents as JSON text); their
	// references are footnote_ref and endnote_ref nodes of Doc. TrackChanges: the document records changes.
	Comments     []DocxComment `json:"comments"`
	Notes        DocxNotes     `json:"notes"`
	TrackChanges bool          `json:"trackChanges"`
	// Sections lists every section of the document in order (ADR-0083); HFParts are the headers and footers
	// they refer to by relationship id (DocxHFRef.Rid), for every section, not only the last. Pages is the page
	// count Word saved (0 when unknown) and RenderedBreaks where Word's last pagination broke a page: hints
	// to calibrate the layout, nothing else.
	Sections       []DocxSectionInfo     `json:"sections"`
	HFParts        map[string]DocxHFPart `json:"hfParts"`
	Pages          int                   `json:"pages,omitempty"`
	RenderedBreaks []DocxRenderedBreak   `json:"renderedBreaks"`
}

// DocxComment is a comment of the margin. ID is the id the "comment" marks of the document use: the file's
// for an existing comment, any unique string for a new one. Text is plain text (a newline between
// paragraphs); ParentID is the comment this one replies to; Done marks a resolved comment.
type DocxComment struct {
	ID       string `json:"id"`
	Author   string `json:"author"`
	Initials string `json:"initials,omitempty"`
	Date     string `json:"date,omitempty"`
	Text     string `json:"text"`
	ParentID string `json:"parentId,omitempty"`
	Done     bool   `json:"done,omitempty"`
}

// DocxNote is a footnote or an endnote: Doc is the JSON text of a document of the schema. Locked: the
// note has content the editor cannot rewrite; Doc is empty and the note is kept as it is.
type DocxNote struct {
	ID     string `json:"id"`
	Doc    string `json:"doc,omitempty"`
	Locked bool   `json:"locked,omitempty"`
}

// DocxNotes are the footnotes and endnotes of a document.
type DocxNotes struct {
	Footnotes []DocxNote `json:"footnotes"`
	Endnotes  []DocxNote `json:"endnotes"`
}

// DocxNoteInput is a note to write: the JSON text of its document.
type DocxNoteInput struct {
	ID  string `json:"id"`
	Doc string `json:"doc"`
}

// DocxNotesInput are the notes SaveDocxFull adds or changes. A note whose reference is no longer in the
// document is removed, listed or not.
type DocxNotesInput struct {
	Footnotes []DocxNoteInput `json:"footnotes,omitempty"`
	Endnotes  []DocxNoteInput `json:"endnotes,omitempty"`
}

// DocxHFPart is one header or footer: Doc is the JSON text of a document of the schema. Inherited:
// the section shows the part of a previous section. Locked: the part has content the editor cannot
// rewrite; Doc is empty and the part is kept as it is.
type DocxHFPart struct {
	Doc       string `json:"doc,omitempty"`
	Inherited bool   `json:"inherited,omitempty"`
	Locked    bool   `json:"locked,omitempty"`
}

// DocxHFSlots are the default, first-page and even-page parts of a kind; nil when the section has none.
type DocxHFSlots struct {
	Default *DocxHFPart `json:"default,omitempty"`
	First   *DocxHFPart `json:"first,omitempty"`
	Even    *DocxHFPart `json:"even,omitempty"`
}

// DocxHeaderFooter is what OpenDocx returns for the headers and footers of the last section.
type DocxHeaderFooter struct {
	TitlePg    bool        `json:"titlePg"`
	EvenAndOdd bool        `json:"evenAndOddHeaders"`
	Header     DocxHFSlots `json:"header"`
	Footer     DocxHFSlots `json:"footer"`
}

// DocxHFDocs are the documents (JSON text) to write for the parts of a kind; "" leaves the part as it is.
type DocxHFDocs struct {
	Default string `json:"default,omitempty"`
	First   string `json:"first,omitempty"`
	Even    string `json:"even,omitempty"`
}

// DocxHFInput writes the headers and footers of the last section: the flags, and the parts to change.
type DocxHFInput struct {
	TitlePg    bool       `json:"titlePg"`
	EvenAndOdd bool       `json:"evenAndOddHeaders"`
	Header     DocxHFDocs `json:"header"`
	Footer     DocxHFDocs `json:"footer"`
}

// DocxSaveInput is the document and the other parts SaveDocxFull writes. Styles are added or changed
// (those not listed are kept); a nil HeaderFooter leaves the headers and footers as they are. Comments,
// when not null (an empty list is not null), is the whole list of comments the document has now: the
// ones not listed are removed with their anchors; null or absent leaves the comments as they are. Notes are added or changed (see
// DocxNotesInput); TrackChanges, when present, turns recording of changes on or off.
type DocxSaveInput struct {
	Doc          string          `json:"doc"`
	Styles       []DocxStyle     `json:"styles,omitempty"`
	HeaderFooter *DocxHFInput    `json:"headerFooter,omitempty"`
	Comments     []DocxComment   `json:"comments"`
	Notes        *DocxNotesInput `json:"notes,omitempty"`
	TrackChanges *bool           `json:"trackChanges,omitempty"`
	// Sections edit the page setup of sections, insert section breaks and remove them (ADR-0083).
	Sections []DocxSectionEdit `json:"sections,omitempty"`
}

// DocxColSpec is one column of a section with columns of different widths, in twips.
type DocxColSpec struct {
	W     int `json:"w"`
	Space int `json:"space"`
}

// DocxHFRef names the header or footer a section shows for a slot: Rid is the key of DocxOpenResult.HFParts.
// Inherited: the section has none of its own and shows the one of a previous section.
type DocxHFRef struct {
	Rid       string `json:"rid"`
	Inherited bool   `json:"inherited,omitempty"`
}

// DocxHFRefSlots are the default, first-page and even-page references of a kind; nil when there is none.
type DocxHFRefSlots struct {
	Default *DocxHFRef `json:"default,omitempty"`
	First   *DocxHFRef `json:"first,omitempty"`
	Even    *DocxHFRef `json:"even,omitempty"`
}

// DocxSectionInfo is one section of the document (one w:sectPr), in document order (ADR-0083). ID is
// "s1", "s2"...; the paragraph that ends the section carries it in its "sect" attribute (Anchored), the
// last section has no paragraph (Final). The embedded DocxSection is the page setup, in twips; Type is how
// the section starts (nextPage, continuous, evenPage, oddPage, nextColumn). Warnings are the codes of the
// values read from the file that were outside the limits and fell back to the defaults ("page-size",
// "margin", "columns", "value").
type DocxSectionInfo struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	DocxSection
	ColSpace     int            `json:"colSpace"`
	ColSep       bool           `json:"colSep"`
	EqualWidth   bool           `json:"equalWidth"`
	Cols         []DocxColSpec  `json:"cols,omitempty"`
	TitlePg      bool           `json:"titlePg"`
	PageNumStart *int           `json:"pageNumStart,omitempty"`
	PageNumFmt   string         `json:"pageNumFmt,omitempty"`
	HeaderRefs   DocxHFRefSlots `json:"headerRefs"`
	FooterRefs   DocxHFRefSlots `json:"footerRefs"`
	Final        bool           `json:"final"`
	Anchored     bool           `json:"anchored"`
	Warnings     []string       `json:"warnings,omitempty"`
}

// DocxRenderedBreak is where Word's last pagination broke a page (w:lastRenderedPageBreak): the ordinal
// of the paragraph or heading among all of the document (depth first, 0 based) and the UTF-16 length of the
// text of that paragraph before the break (text only). A hint to calibrate the layout, never saved.
type DocxRenderedBreak struct {
	Para   int `json:"para"`
	Offset int `json:"offset"`
}

// DocxColumnsEdit sets the columns of a section: Num (1 to 12), Space between them, a separator line when
// Sep; with Widths (Num entries) the columns have those widths, else they are equal.
type DocxColumnsEdit struct {
	Num    int           `json:"num"`
	Space  *int          `json:"space,omitempty"`
	Sep    bool          `json:"sep,omitempty"`
	Widths []DocxColSpec `json:"widths,omitempty"`
}

// DocxPageNumEdit sets the page numbering of a section: Start restarts at that number (absent: the
// numbering continues), Fmt is the number format ("" keeps the current one).
type DocxPageNumEdit struct {
	Start *int   `json:"start,omitempty"`
	Fmt   string `json:"fmt,omitempty"`
}

// DocxSectionEdit changes one section in DocxSaveInput.Sections: only the fields present are written, the
// rest of the w:sectPr is kept. ID is a section of DocxOpenResult.Sections, or a new id carried by the
// "sect" attribute of a paragraph of the document (a section break inserted there: its w:sectPr starts as
// a copy of the one of the section it splits, then the edit applies; the type of the section that follows
// is edited with its own id). Remove deletes a section break (not the last section). Out-of-range
// values are refused with "invalid-document:".
type DocxSectionEdit struct {
	ID           string           `json:"id"`
	Remove       bool             `json:"remove,omitempty"`
	Type         string           `json:"type,omitempty"`
	PageW        *int             `json:"pageW,omitempty"`
	PageH        *int             `json:"pageH,omitempty"`
	Landscape    *bool            `json:"landscape,omitempty"`
	MarginTop    *int             `json:"marginTop,omitempty"`
	MarginRight  *int             `json:"marginRight,omitempty"`
	MarginBottom *int             `json:"marginBottom,omitempty"`
	MarginLeft   *int             `json:"marginLeft,omitempty"`
	Header       *int             `json:"header,omitempty"`
	Footer       *int             `json:"footer,omitempty"`
	Gutter       *int             `json:"gutter,omitempty"`
	Columns      *DocxColumnsEdit `json:"columns,omitempty"`
	TitlePg      *bool            `json:"titlePg,omitempty"`
	PageNum      *DocxPageNumEdit `json:"pageNum,omitempty"`
}

func toDocxRefs(s docx.HFRefSlots) DocxHFRefSlots {
	var out DocxHFRefSlots
	for _, p := range []struct {
		from *docx.HFRef
		to   **DocxHFRef
	}{{s.Default, &out.Default}, {s.First, &out.First}, {s.Even, &out.Even}} {
		if p.from != nil {
			*p.to = &DocxHFRef{Rid: p.from.Rid, Inherited: p.from.Inherited}
		}
	}
	return out
}

func toDocxSection(in docx.SectionInfo) DocxSectionInfo {
	out := DocxSectionInfo{ID: in.ID, Type: in.Type, DocxSection: DocxSection(in.Section), ColSpace: in.ColSpace, ColSep: in.ColSep,
		EqualWidth: in.EqualWidth, TitlePg: in.TitlePg, PageNumStart: in.PageNumStart, PageNumFmt: in.PageNumFmt,
		HeaderRefs: toDocxRefs(in.HeaderRefs), FooterRefs: toDocxRefs(in.FooterRefs), Final: in.Final, Anchored: in.Anchored,
		Warnings: in.Warnings}
	for _, c := range in.Cols {
		out.Cols = append(out.Cols, DocxColSpec(c))
	}
	return out
}

func fromDocxSectionEdit(in DocxSectionEdit) docx.SectionEdit {
	out := docx.SectionEdit{ID: in.ID, Remove: in.Remove, Type: in.Type, PageW: in.PageW, PageH: in.PageH, Landscape: in.Landscape,
		MarginTop: in.MarginTop, MarginRight: in.MarginRight, MarginBottom: in.MarginBottom, MarginLeft: in.MarginLeft,
		Header: in.Header, Footer: in.Footer, Gutter: in.Gutter, TitlePg: in.TitlePg}
	if c := in.Columns; c != nil {
		ce := &docx.ColumnsEdit{Num: c.Num, Space: c.Space, Sep: c.Sep}
		for _, w := range c.Widths {
			ce.Widths = append(ce.Widths, docx.ColSpec(w))
		}
		out.Columns = ce
	}
	if p := in.PageNum; p != nil {
		out.PageNum = &docx.PageNumEdit{Start: p.Start, Fmt: p.Fmt}
	}
	return out
}

// DocxEditableCopy is a copy of a read-only document that can be edited: the .docx (base64) and the
// codes of what the copy does not keep (revisions, comments, protected, signed, textbox, equation,
// columns, unreadable).
type DocxEditableCopy struct {
	Data string   `json:"data"`
	Lost []string `json:"lost"`
}

// DocxImage is a picture of the document: bytes (base64) and content type.
type DocxImage struct {
	Data        string `json:"data"`
	ContentType string `json:"contentType"`
}

// DocxAddedImage is a picture AddDocxImage stored: the relationship for an image node and the
// natural size in points (0 when unknown).
type DocxAddedImage struct {
	RID    string  `json:"rId"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// DocxAPI is the service of the document editor (ADR-0076): .docx to and from ProseMirror JSON. It
// opens no file: the frontend reads and writes the bytes with VaultAPI.ReadBinary and WriteBinary.
// Each open document is a session of the Office, named by its token; the tab closes it.
type DocxAPI struct {
	o *Office
}

// NewDocxAPI returns the service.
func NewDocxAPI(o *Office) *DocxAPI { return &DocxAPI{o: o} }

func (a *DocxAPI) get(token string) (*docx.Session, error) {
	return sessionAs[*docx.Session](a.o.sessions, token, func(session.Session) error {
		return errors.New("invalid: the token is not an open document")
	})
}

func decodeBase64(data string, max int) ([]byte, error) {
	if len(data) > base64.StdEncoding.EncodedLen(max) {
		return nil, fmt.Errorf("too-large: the data is above %d bytes", max)
	}
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, fmt.Errorf("invalid: the data is not base64: %w", err)
	}
	return b, nil
}

// OpenDocx opens a .docx given as base64 and returns the document for the editor and the token of
// its session. Errors start with "invalid-document:", "unsupported:", "too-large:" (this
// document) or "too-many-sessions:".
func (a *DocxAPI) OpenDocx(dataBase64 string) (DocxOpenResult, error) {
	data, err := decodeBase64(dataBase64, maxDocxBytes)
	if err != nil {
		return DocxOpenResult{}, err
	}
	s, res, err := docx.Open(data, docx.DefaultLimits())
	if err != nil {
		return DocxOpenResult{}, err
	}
	doc, err := jsonString(res.Doc)
	if err != nil {
		return DocxOpenResult{}, err
	}
	token, err := a.o.sessions.Open(docx.KindTextDoc, s)
	if err != nil {
		_ = s.Close()
		return DocxOpenResult{}, err
	}
	out := DocxOpenResult{
		Token: token, Doc: doc, ReadOnly: res.ReadOnly, Reason: res.Reason,
		Reasons: append([]string{}, res.Reasons...), Section: DocxSection(res.Section),
		Styles: make([]DocxStyle, 0, len(res.Styles)), Images: make([]DocxImageRef, 0, len(res.Images)),
	}
	for _, st := range res.Styles {
		out.Styles = append(out.Styles, DocxStyle(st))
	}
	for _, im := range res.Images {
		out.Images = append(out.Images, DocxImageRef(im))
	}
	out.TrackChanges = res.TrackChanges
	out.Pages = res.Pages
	out.Sections = make([]DocxSectionInfo, 0, len(res.Sections))
	for _, sc := range res.Sections {
		out.Sections = append(out.Sections, toDocxSection(sc))
	}
	out.RenderedBreaks = make([]DocxRenderedBreak, 0, len(res.RenderedBreaks))
	for _, b := range res.RenderedBreaks {
		out.RenderedBreaks = append(out.RenderedBreaks, DocxRenderedBreak(b))
	}
	out.HFParts = make(map[string]DocxHFPart, len(res.HFParts))
	for rid, p := range res.HFParts {
		dp := DocxHFPart{Locked: p.Locked}
		if p.Doc != nil {
			if dp.Doc, err = jsonString(p.Doc); err != nil {
				_ = s.Close()
				_ = a.o.sessions.Close(token)
				return DocxOpenResult{}, err
			}
		}
		out.HFParts[rid] = dp
	}
	out.Comments = make([]DocxComment, 0, len(res.Comments))
	for _, c := range res.Comments {
		out.Comments = append(out.Comments, DocxComment(c))
	}
	out.Notes = DocxNotes{Footnotes: []DocxNote{}, Endnotes: []DocxNote{}}
	for _, k := range []struct {
		from []docx.Note
		to   *[]DocxNote
	}{{res.Notes.Footnotes, &out.Notes.Footnotes}, {res.Notes.Endnotes, &out.Notes.Endnotes}} {
		for _, n := range k.from {
			dn := DocxNote{ID: n.ID, Locked: n.Locked}
			if n.Doc != nil {
				if dn.Doc, err = jsonString(n.Doc); err != nil {
					_ = s.Close()
					_ = a.o.sessions.Close(token)
					return DocxOpenResult{}, err
				}
			}
			*k.to = append(*k.to, dn)
		}
	}
	hf := res.HeaderFooter
	out.HeaderFooter = DocxHeaderFooter{TitlePg: hf.TitlePg, EvenAndOdd: hf.EvenAndOdd}
	for _, kind := range []struct {
		from *docx.HFSlots
		to   *DocxHFSlots
	}{{&hf.Header, &out.HeaderFooter.Header}, {&hf.Footer, &out.HeaderFooter.Footer}} {
		for _, p := range []struct {
			from *docx.HFPart
			to   **DocxHFPart
		}{{kind.from.Default, &kind.to.Default}, {kind.from.First, &kind.to.First}, {kind.from.Even, &kind.to.Even}} {
			if p.from == nil {
				continue
			}
			part := &DocxHFPart{Inherited: p.from.Inherited, Locked: p.from.Locked}
			if p.from.Doc != nil {
				if part.Doc, err = jsonString(p.from.Doc); err != nil {
					_ = s.Close()
					_ = a.o.sessions.Close(token)
					return DocxOpenResult{}, err
				}
			}
			*p.to = part
		}
	}
	return out, nil
}

// SaveDocx writes the document back: the .docx as base64. Parts the editor does not model are
// copied from the original. A document that opened read-only fails with "read-only:".
func (a *DocxAPI) SaveDocx(token, docJSON string) (string, error) {
	return withSession(a.get, token, func(s *docx.Session) (string, error) {
		out, err := s.Save([]byte(docJSON))
		if err != nil {
			return "", err
		}
		return base64.StdEncoding.EncodeToString(out), nil
	})
}

// SaveDocxFull is SaveDocx that also writes styles (new and changed ones, see DocxStyle) and the
// headers and footers of the last section. Nothing is written when any part is refused: the errors
// are the ones of SaveDocx, plus "invalid-document:" for a bad style or header.
func (a *DocxAPI) SaveDocxFull(token string, in DocxSaveInput) (string, error) {
	return withSessionGuarded(a.get, token, func(s *docx.Session) (string, error) {
		opt := docx.SaveOptions{}
		for _, st := range in.Styles {
			opt.Styles = append(opt.Styles, docx.StyleInfo(st))
		}
		if h := in.HeaderFooter; h != nil {
			opt.HeaderFooter = &docx.HFInput{
				TitlePg: h.TitlePg, EvenAndOdd: h.EvenAndOdd,
				Header: docx.HFDocs{Default: []byte(h.Header.Default), First: []byte(h.Header.First), Even: []byte(h.Header.Even)},
				Footer: docx.HFDocs{Default: []byte(h.Footer.Default), First: []byte(h.Footer.First), Even: []byte(h.Footer.Even)},
			}
		}
		if in.Comments != nil {
			opt.Comments = make([]docx.Comment, 0, len(in.Comments))
			for _, c := range in.Comments {
				opt.Comments = append(opt.Comments, docx.Comment(c))
			}
		}
		if n := in.Notes; n != nil {
			opt.Notes = &docx.NotesInput{}
			for _, x := range n.Footnotes {
				opt.Notes.Footnotes = append(opt.Notes.Footnotes, docx.NoteInput{ID: x.ID, Doc: []byte(x.Doc)})
			}
			for _, x := range n.Endnotes {
				opt.Notes.Endnotes = append(opt.Notes.Endnotes, docx.NoteInput{ID: x.ID, Doc: []byte(x.Doc)})
			}
		}
		opt.TrackChanges = in.TrackChanges
		for _, e := range in.Sections {
			opt.Sections = append(opt.Sections, fromDocxSectionEdit(e))
		}
		out, err := s.SaveWith([]byte(in.Doc), opt)
		if err != nil {
			return "", err
		}
		return base64.StdEncoding.EncodeToString(out), nil
	})
}

// EditableCopy returns the document of the session as a copy that can be edited, for the frontend
// to save as a new file (ADR-0076 §4): what makes a document read-only is removed and the codes of
// what is lost are listed, so that the user confirms first. The file and the session are not
// touched. A document that is not read-only comes back unchanged with an empty list.
func (a *DocxAPI) EditableCopy(token string) (DocxEditableCopy, error) {
	return withSessionGuarded(a.get, token, func(s *docx.Session) (DocxEditableCopy, error) {
		data, lost, err := s.EditableCopy()
		if err != nil {
			return DocxEditableCopy{}, err
		}
		return DocxEditableCopy{Data: base64.StdEncoding.EncodeToString(data), Lost: lost}, nil
	})
}

// ReadImage returns a picture of the document, for the frontend to show through a blob: URL.
func (a *DocxAPI) ReadImage(token, rID string) (DocxImage, error) {
	return withSession(a.get, token, func(s *docx.Session) (DocxImage, error) {
		data, ct, err := s.ReadImage(rID)
		if err != nil {
			return DocxImage{}, err
		}
		return DocxImage{Data: base64.StdEncoding.EncodeToString(data), ContentType: ct}, nil
	})
}

// AddDocxImage stores a picture (PNG, JPEG, GIF, BMP or TIFF, base64) in the document and returns
// the relationship to put in an image node. A picture the saved document does not use is dropped.
func (a *DocxAPI) AddDocxImage(token, dataBase64, contentType string) (DocxAddedImage, error) {
	return withSession(a.get, token, func(s *docx.Session) (DocxAddedImage, error) {
		data, err := decodeBase64(dataBase64, docx.MaxImageBytes)
		if err != nil {
			return DocxAddedImage{}, err
		}
		img, err := s.AddImage(data, contentType)
		if err != nil {
			return DocxAddedImage{}, err
		}
		return DocxAddedImage(img), nil
	})
}

// CloseDocx closes the session of a document; closing a token that is not open is not an error.
func (a *DocxAPI) CloseDocx(token string) error {
	return a.o.sessions.Close(token)
}

var _ session.Session = (*docx.Session)(nil)

func jsonString(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("invalid-document: the document cannot be encoded: %w", err)
	}
	return string(b), nil
}
