package officeapi

import (
	"encoding/base64"
	"encoding/json"
	"fmt"

	"clarae/apps/desktop/internal/office/pptx"
	"clarae/apps/desktop/internal/office/session"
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
	return sessionAs[*pptx.Doc](a.o.Sessions(), token, func(s session.Session) error {
		return fmt.Errorf("invalid: the session %s is a %s, not a presentation", token, s.Kind())
	})
}

// SavePptx writes the deck (JSON of the model) over the file the session was opened from and returns
// the new file. It fails with "read-only:" for a protected presentation. Besides the slides it writes
// what the model changes of the masters and layouts (ADR-0087: tree, background, text styles, layout
// list) and the media shapes (ADR-0086: a shape of kind "media" with media.new embeds a file).
func (a *PptxAPI) SavePptx(token, deckJSON string) (PptxSaveResult, error) {
	return withSession(a.doc, token, func(d *pptx.Doc) (PptxSaveResult, error) {
		return a.save(d, deckJSON)
	})
}

func (a *PptxAPI) save(d *pptx.Doc, deckJSON string) (PptxSaveResult, error) {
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

// ReadMedia returns an image of a slide (or of a layout or master, by its part name) by relationship id,
// or the file of an embedded video or audio of a slide (the rId, embedRId or posterRId of a shape's
// media; up to 32 MiB, ADR-0086). The response is the same for images.
func (a *PptxAPI) ReadMedia(token, slideID, rID string) (PptxMedia, error) {
	return withSession(a.doc, token, func(d *pptx.Doc) (PptxMedia, error) {
		b, ct, err := d.ReadMedia(slideID, rID)
		if err != nil {
			return PptxMedia{}, err
		}
		return PptxMedia{Data: base64.StdEncoding.EncodeToString(b), ContentType: ct}, nil
	})
}

// PptxThemeResult is the file after a theme change (base64) and the deck read back from it. The
// frontend saves first, then calls the theme operation and adopts Deck: the slides' resolved colors
// change with the theme, and edits not saved before the call are not carried over.
type PptxThemeResult struct {
	Data string    `json:"data"`
	Deck pptx.Deck `json:"deck"`
}

// PptxThemes lists the built-in themes ApplyPptxTheme accepts (no session needed).
func (a *PptxAPI) PptxThemes() []pptx.ThemePreset { return pptx.ThemePresets() }

func themeResult(out []byte, dk pptx.Deck, err error) (PptxThemeResult, error) {
	if err != nil {
		return PptxThemeResult{}, err
	}
	return PptxThemeResult{Data: base64.StdEncoding.EncodeToString(out), Deck: dk}, nil
}

// ApplyPptxTheme gives the presentation the colors, fonts and names of a built-in theme (an id of
// PptxThemes) by changing the theme part of every slide master of the file.
func (a *PptxAPI) ApplyPptxTheme(token, themeID string) (PptxThemeResult, error) {
	return withSession(a.doc, token, func(d *pptx.Doc) (PptxThemeResult, error) {
		out, dk, err := d.ApplyTheme(themeID)
		return themeResult(out, dk, err)
	})
}

// SetPptxThemeColors changes named colors of the theme color scheme (dk1, lt1, dk2, lt2,
// accent1...accent6, hlink, folHlink; "#RRGGBB"); the others stay.
func (a *PptxAPI) SetPptxThemeColors(token string, colors map[string]string) (PptxThemeResult, error) {
	return withSession(a.doc, token, func(d *pptx.Doc) (PptxThemeResult, error) {
		out, dk, err := d.SetThemeColors(colors)
		return themeResult(out, dk, err)
	})
}

// SetPptxThemeFonts changes the heading (major) and body (minor) typeface of the theme; an empty one stays.
func (a *PptxAPI) SetPptxThemeFonts(token, major, minor string) (PptxThemeResult, error) {
	return withSession(a.doc, token, func(d *pptx.Doc) (PptxThemeResult, error) {
		out, dk, err := d.SetThemeFonts(major, minor)
		return themeResult(out, dk, err)
	})
}

// ClosePptx ends the session.
func (a *PptxAPI) ClosePptx(token string) error { return a.o.Sessions().Close(token) }
