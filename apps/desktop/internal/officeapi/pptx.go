package officeapi

import (
	"encoding/base64"
	"encoding/json"
	"fmt"

	"clarae/apps/desktop/internal/office/pptx"
)

// maxPptxJSON bounds the deck JSON a save accepts (ADR-0074 section 12).
const maxPptxJSON = 256 << 20

// PptxAPI is the service of the slide deck editor (ADR-0077). The model lives in the frontend; the
// session only keeps the file it was opened from, so a save patches that file.
type PptxAPI struct {
	o *Office
}

// NewPptxAPI returns the service.
func NewPptxAPI(o *Office) *PptxAPI { return &PptxAPI{o: o} }

// PptxOpenResult is what OpenPptx returns. Deck is the model (see the model.md of internal/office/pptx).
type PptxOpenResult struct {
	Token    string    `json:"token"`
	Deck     pptx.Deck `json:"deck"`
	ReadOnly bool      `json:"readOnly"`
	Reason   string    `json:"reason,omitempty"`
}

// PptxSaveResult is the saved file (base64), the id of every slide in it in order, and the deck read
// back from that file. The frontend adopts Deck (or at least its slide and shape ids): shape ids that
// were repeated or missing in the file are renumbered and written at save, and new shapes and slides
// get theirs, so the model it holds must take these before the next save.
type PptxSaveResult struct {
	Data     string    `json:"data"`
	SlideIDs []string  `json:"slideIds"`
	Deck     pptx.Deck `json:"deck"`
}

// PptxMedia is an image of the deck.
type PptxMedia struct {
	Data        string `json:"data"` // base64
	ContentType string `json:"contentType"`
}

// OpenPptx opens a presentation given as base64 and returns its model and a session token. A file that
// cannot be saved safely (modify password, signature) opens read-only with the reason.
func (a *PptxAPI) OpenPptx(data string) (PptxOpenResult, error) {
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return PptxOpenResult{}, fmt.Errorf("invalid-document: the data is not base64: %w", err)
	}
	doc, err := pptx.Open(raw)
	if err != nil {
		return PptxOpenResult{}, err
	}
	token, err := a.o.Sessions().Open(doc.Kind(), doc)
	if err != nil {
		return PptxOpenResult{}, err
	}
	ro, why := doc.ReadOnly()
	return PptxOpenResult{Token: token, Deck: doc.Deck(), ReadOnly: ro, Reason: why}, nil
}

func (a *PptxAPI) doc(token string) (*pptx.Doc, error) {
	s, err := a.o.Sessions().Get(token)
	if err != nil {
		return nil, err
	}
	d, ok := s.(*pptx.Doc)
	if !ok {
		return nil, fmt.Errorf("invalid: the session %s is a %s, not a presentation", token, s.Kind())
	}
	return d, nil
}

// SavePptx writes the deck (JSON of the model) over the file the session was opened from and returns
// the new file. It fails with "read-only:" for a protected presentation.
func (a *PptxAPI) SavePptx(token, deckJSON string) (PptxSaveResult, error) {
	d, err := a.doc(token)
	if err != nil {
		return PptxSaveResult{}, err
	}
	if len(deckJSON) > maxPptxJSON {
		return PptxSaveResult{}, fmt.Errorf("too-large: the deck is %d bytes (limit %d)", len(deckJSON), maxPptxJSON)
	}
	var deck pptx.Deck
	if err := json.Unmarshal([]byte(deckJSON), &deck); err != nil {
		return PptxSaveResult{}, fmt.Errorf("invalid-document: the deck is not valid JSON: %w", err)
	}
	out, saved, err := d.SaveDeck(deck)
	if err != nil {
		return PptxSaveResult{}, err
	}
	ids := make([]string, len(saved.Slides))
	for i, sl := range saved.Slides {
		ids[i] = sl.ID
	}
	return PptxSaveResult{Data: base64.StdEncoding.EncodeToString(out), SlideIDs: ids, Deck: saved}, nil
}

// ReadMedia returns an image of a slide (or of a layout or master, by its part name) by relationship id.
func (a *PptxAPI) ReadMedia(token, slideID, rID string) (PptxMedia, error) {
	d, err := a.doc(token)
	if err != nil {
		return PptxMedia{}, err
	}
	b, ct, err := d.ReadMedia(slideID, rID)
	if err != nil {
		return PptxMedia{}, err
	}
	return PptxMedia{Data: base64.StdEncoding.EncodeToString(b), ContentType: ct}, nil
}

// ClosePptx ends the session.
func (a *PptxAPI) ClosePptx(token string) error { return a.o.Sessions().Close(token) }
