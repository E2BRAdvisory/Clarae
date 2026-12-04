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
	s, err := a.o.sessions.Get(token)
	if err != nil {
		return nil, err
	}
	d, ok := s.(*docx.Session)
	if !ok {
		return nil, errors.New("invalid: the token is not an open document")
	}
	return d, nil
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
	return out, nil
}

// SaveDocx writes the document back: the .docx as base64. Parts the editor does not model are
// copied from the original. A document that opened read-only fails with "read-only:".
func (a *DocxAPI) SaveDocx(token, docJSON string) (string, error) {
	s, err := a.get(token)
	if err != nil {
		return "", err
	}
	out, err := s.Save([]byte(docJSON))
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(out), nil
}

// ReadImage returns a picture of the document, for the frontend to show through a blob: URL.
func (a *DocxAPI) ReadImage(token, rID string) (DocxImage, error) {
	s, err := a.get(token)
	if err != nil {
		return DocxImage{}, err
	}
	data, ct, err := s.ReadImage(rID)
	if err != nil {
		return DocxImage{}, err
	}
	return DocxImage{Data: base64.StdEncoding.EncodeToString(data), ContentType: ct}, nil
}

// AddDocxImage stores a picture (PNG, JPEG, GIF, BMP or TIFF, base64) in the document and returns
// the relationship to put in an image node. A picture the saved document does not use is dropped.
func (a *DocxAPI) AddDocxImage(token, dataBase64, contentType string) (DocxAddedImage, error) {
	s, err := a.get(token)
	if err != nil {
		return DocxAddedImage{}, err
	}
	data, err := decodeBase64(dataBase64, docx.MaxImageBytes)
	if err != nil {
		return DocxAddedImage{}, err
	}
	img, err := s.AddImage(data, contentType)
	if err != nil {
		return DocxAddedImage{}, err
	}
	return DocxAddedImage(img), nil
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
