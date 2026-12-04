package officeapi

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"clarae/apps/desktop/internal/office/cad"
	"clarae/apps/desktop/internal/office/session"
)

// CadAPI is the service of the technical-drawing editor (ADR-0078). A drawing is a DXF file opened
// into a session: the frontend reads the text with VaultAPI.ReadNote (or the bytes with
// ReadBinary and OpenData, for a file with a legacy code page or a binary DXF), draws what
// QueryViewport returns, sends its edits with Apply and writes Serialize's text back with
// VaultAPI.WriteNote and the hash of the text it read (ADR-0074 §5). The service reads no file.
//
// Angles are in degrees; coordinates in drawing units. Every method takes the session id Open
// returned and fails with "no-session:" when it is closed. A document the engine cannot edit
// opens read-only (Open's ReadOnly and Reason) and Apply then fails with "read-only:".
//
// A query walks a bounded number of entities and block instances: when a drawing nests blocks so
// deeply that it runs out, QueryViewport and Apply answer with Truncated set and the SVG export
// carries a "truncated" comment. Describe reports Reason "extrusion" for an entity whose extrusion
// direction is not the world Z axis or its opposite: it is drawn but not editable.
type CadAPI struct {
	o *Office
}

// NewCadAPI returns the service.
func NewCadAPI(o *Office) *CadAPI { return &CadAPI{o: o} }

// CadOpenResult is what opening (or creating) a drawing returns: the session id and the summary.
type CadOpenResult struct {
	SessionID string `json:"sessionId"`
	cad.Info
}

func (a *CadAPI) drawing(id string) (*cad.Drawing, error) {
	s, err := a.o.Sessions().Get(id)
	if err != nil {
		return nil, err
	}
	d, ok := s.(*cad.Drawing)
	if !ok {
		return nil, session.ErrNoSession
	}
	return d, nil
}

func (a *CadAPI) register(d *cad.Drawing) (CadOpenResult, error) {
	id, err := a.o.Sessions().Open("cad", d)
	if err != nil {
		_ = d.Close()
		return CadOpenResult{}, err
	}
	info, err := d.Info()
	if err != nil {
		_ = a.o.Sessions().Close(id)
		return CadOpenResult{}, err
	}
	return CadOpenResult{SessionID: id, Info: info}, nil
}

// guard turns a panic of the engine, which hostile input could in theory provoke, into an error
// instead of taking the process (or the WebAssembly module) down.
func guard(err *error) {
	if r := recover(); r != nil {
		*err = fmt.Errorf("invalid-document: internal error: %v", r)
	}
}

// Open opens a DXF given as text.
func (a *CadAPI) Open(text string) (res CadOpenResult, err error) {
	defer guard(&err)
	d, err := cad.OpenText(text)
	if err != nil {
		return CadOpenResult{}, err
	}
	return a.register(d)
}

// OpenData opens a DXF given as its bytes (base64): ASCII with a code page, UTF-8, or binary DXF
// (read-only).
func (a *CadAPI) OpenData(data string) (res CadOpenResult, err error) {
	defer guard(&err)
	if len(data) > base64.StdEncoding.EncodedLen(cad.MaxBytes) {
		return CadOpenResult{}, errors.New("too-large: the drawing is over the limits")
	}
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return CadOpenResult{}, fmt.Errorf("invalid-document: base64: %w", err)
	}
	d, err := cad.OpenBytes(b)
	if err != nil {
		return CadOpenResult{}, err
	}
	return a.register(d)
}

// New creates an empty drawing (AC1032, millimetres, layer 0). It has no source file: Serialize
// always writes it.
func (a *CadAPI) New() (res CadOpenResult, err error) {
	defer guard(&err)
	return a.register(cad.New())
}

// Info returns the summary of an open drawing.
func (a *CadAPI) Info(sessionID string) (info cad.Info, err error) {
	defer guard(&err)
	d, err := a.drawing(sessionID)
	if err != nil {
		return cad.Info{}, err
	}
	return d.Info()
}

// QueryViewport returns the primitives of the entities in the box (with the guard band already
// added by the caller) whose hash the client does not hold. See cad.ViewportQuery.
func (a *CadAPI) QueryViewport(sessionID string, q cad.ViewportQuery) (res cad.ViewportResult, err error) {
	defer guard(&err)
	d, err := a.drawing(sessionID)
	if err != nil {
		return cad.ViewportResult{}, err
	}
	return d.QueryViewport(q)
}

// Apply runs the ops as one undoable step and returns the patch for the canvas. If an op is
// invalid nothing changes. See cad.Op.
func (a *CadAPI) Apply(sessionID string, ops []cad.Op) (p cad.Patch, err error) {
	defer guard(&err)
	d, err := a.drawing(sessionID)
	if err != nil {
		return cad.Patch{}, err
	}
	return d.Apply(ops)
}

// Snap finds the object snap nearest to (x, y) within the aperture. modes are "endpoint",
// "midpoint", "center", "intersection" and "nearest".
func (a *CadAPI) Snap(sessionID string, x, y float64, modes []string, aperture float64) (r cad.SnapResult, err error) {
	defer guard(&err)
	d, err := a.drawing(sessionID)
	if err != nil {
		return cad.SnapResult{}, err
	}
	return d.Snap(x, y, modes, aperture)
}

// Pick returns the entities within the aperture of the point, nearest first.
func (a *CadAPI) Pick(sessionID string, x, y, aperture float64) (hits []cad.PickHit, err error) {
	defer guard(&err)
	d, err := a.drawing(sessionID)
	if err != nil {
		return nil, err
	}
	return d.Pick(x, y, aperture)
}

// SelectBox returns the ids of the entities inside (window) or touching (crossing) a box.
func (a *CadAPI) SelectBox(sessionID string, minX, minY, maxX, maxY float64, crossing bool) (ids []string, err error) {
	defer guard(&err)
	d, err := a.drawing(sessionID)
	if err != nil {
		return nil, err
	}
	return d.SelectBox(minX, minY, maxX, maxY, crossing)
}

// Describe returns the properties of the entities, for the properties panel.
func (a *CadAPI) Describe(sessionID string, ids []string) (infos []cad.EntityInfo, err error) {
	defer guard(&err)
	d, err := a.drawing(sessionID)
	if err != nil {
		return nil, err
	}
	return d.Describe(ids)
}

// Undo reverts the last Apply and returns the patch.
func (a *CadAPI) Undo(sessionID string) (p cad.Patch, err error) {
	defer guard(&err)
	d, err := a.drawing(sessionID)
	if err != nil {
		return cad.Patch{}, err
	}
	return d.Undo()
}

// Redo applies again what Undo reverted and returns the patch.
func (a *CadAPI) Redo(sessionID string) (p cad.Patch, err error) {
	defer guard(&err)
	d, err := a.drawing(sessionID)
	if err != nil {
		return cad.Patch{}, err
	}
	return d.Redo()
}

// Serialize returns the DXF text: the text the drawing was opened from if it was not edited,
// otherwise the edited drawing (AC1015..AC1032 as opened, AC1032 for older and new ones).
func (a *CadAPI) Serialize(sessionID string) (text string, err error) {
	defer guard(&err)
	d, err := a.drawing(sessionID)
	if err != nil {
		return "", err
	}
	return d.Serialize()
}

// ExportSVG returns model space as an SVG document, for ExportAPI.SaveFile.
func (a *CadAPI) ExportSVG(sessionID string) (svg string, err error) {
	defer guard(&err)
	d, err := a.drawing(sessionID)
	if err != nil {
		return "", err
	}
	return d.ExportSVG()
}

// Close closes the session. Closing one that is not open is not an error.
func (a *CadAPI) Close(sessionID string) error {
	if !strings.HasPrefix(sessionID, "cad-") {
		return nil
	}
	return a.o.Sessions().Close(sessionID)
}
