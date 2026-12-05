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
//
// The hatch, dimension, block, array and draw-order tools are ops of Apply (see the contract in the
// documentation of package cad): "add" with type "hatch" or "dimension", "setHatch", "setDimText",
// "setDimStyle", "block", "insert", "setAttribute", "array" and "drawOrder". Info lists the blocks
// (name, base point, entity count, bounds, attribute definitions), the dimension styles with the
// current one and the hatch patterns; Describe says more of an INSERT (its attributes), a HATCH
// (pattern, scale, angle, loops) and a DIMENSION (kind, measurement, text, style, definition points).
// A hatch with no closed area at the point fails with "hatch-no-boundary:", a block name already in
// use with "block-exists:". Patch.Reordered asks the canvas to query the viewport again (the draw order
// changed) and Patch.Blocks to read Info again.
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
	return sessionAs[*cad.Drawing](a.o.Sessions(), id, func(session.Session) error { return session.ErrNoSession })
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
func (a *CadAPI) Info(sessionID string) (cad.Info, error) {
	return withSessionGuarded(a.drawing, sessionID, func(d *cad.Drawing) (cad.Info, error) {
		return d.Info()
	})
}

// QueryViewport returns the primitives of the entities in the box (with the guard band already
// added by the caller) whose hash the client does not hold. See cad.ViewportQuery.
func (a *CadAPI) QueryViewport(sessionID string, q cad.ViewportQuery) (cad.ViewportResult, error) {
	return withSessionGuarded(a.drawing, sessionID, func(d *cad.Drawing) (cad.ViewportResult, error) {
		return d.QueryViewport(q)
	})
}

// Apply runs the ops as one undoable step and returns the patch for the canvas. If an op is
// invalid nothing changes. See cad.Op.
func (a *CadAPI) Apply(sessionID string, ops []cad.Op) (cad.Patch, error) {
	return withSessionGuarded(a.drawing, sessionID, func(d *cad.Drawing) (cad.Patch, error) {
		return d.Apply(ops)
	})
}

// Snap finds the object snap nearest to (x, y) within the aperture. modes are "endpoint",
// "midpoint", "center", "intersection", "nearest", "quadrant", "node", "insertion" and "extension"
// ("perpendicular", "tangent" and "parallel" need SnapWith). The result carries every candidate in
// the aperture, nearest first, in Candidates.
func (a *CadAPI) Snap(sessionID string, x, y float64, modes []string, aperture float64) (cad.SnapResult, error) {
	return withSessionGuarded(a.drawing, sessionID, func(d *cad.Drawing) (cad.SnapResult, error) {
		return d.Snap(x, y, modes, aperture)
	})
}

// SnapWith is Snap with the context of the perpendicular, tangent and parallel snaps: the point the
// line being drawn starts from and the lines the cursor has hovered. See cad.SnapRequest.
func (a *CadAPI) SnapWith(sessionID string, req cad.SnapRequest) (cad.SnapResult, error) {
	return withSessionGuarded(a.drawing, sessionID, func(d *cad.Drawing) (cad.SnapResult, error) {
		return d.SnapAt(req)
	})
}

// Grips returns the grips of the entities: the points the user drags (ends, midpoints, centres,
// quadrants, vertices), each with an index that Apply's setGeometry op takes.
func (a *CadAPI) Grips(sessionID string, ids []string) ([]cad.GripSet, error) {
	return withSessionGuarded(a.drawing, sessionID, func(d *cad.Drawing) ([]cad.GripSet, error) {
		return d.Grips(ids)
	})
}

// Measure answers the inquiry commands: "dist" (two points), "area" (a polygon or closed entities),
// "list" (the properties of entities) and "id" (a point). See cad.MeasureRequest.
func (a *CadAPI) Measure(sessionID string, req cad.MeasureRequest) (cad.MeasureResult, error) {
	return withSessionGuarded(a.drawing, sessionID, func(d *cad.Drawing) (cad.MeasureResult, error) {
		return d.Measure(req)
	})
}

// Construct computes the circles (2P, 3P, tangent-tangent-radius) and the 3-point arc the drawing
// tools need, in the layout of Apply's add op, so the frontend only previews and adds them.
func (a *CadAPI) Construct(sessionID string, req cad.ConstructRequest) (cad.ConstructResult, error) {
	return withSessionGuarded(a.drawing, sessionID, func(d *cad.Drawing) (cad.ConstructResult, error) {
		return d.Construct(req)
	})
}

// Pick returns the entities within the aperture of the point, nearest first.
func (a *CadAPI) Pick(sessionID string, x, y, aperture float64) ([]cad.PickHit, error) {
	return withSessionGuarded(a.drawing, sessionID, func(d *cad.Drawing) ([]cad.PickHit, error) {
		return d.Pick(x, y, aperture)
	})
}

// SelectBox returns the ids of the entities inside (window) or touching (crossing) a box.
func (a *CadAPI) SelectBox(sessionID string, minX, minY, maxX, maxY float64, crossing bool) ([]string, error) {
	return withSessionGuarded(a.drawing, sessionID, func(d *cad.Drawing) ([]string, error) {
		return d.SelectBox(minX, minY, maxX, maxY, crossing)
	})
}

// Describe returns the properties of the entities, for the properties panel.
func (a *CadAPI) Describe(sessionID string, ids []string) ([]cad.EntityInfo, error) {
	return withSessionGuarded(a.drawing, sessionID, func(d *cad.Drawing) ([]cad.EntityInfo, error) {
		return d.Describe(ids)
	})
}

// QueryLayout returns the sheet of a layout (ADR-0084): its own entities and the frames of its
// viewports, and for each live viewport the model already placed on the sheet (scaled, rotated, clipped
// to the frame, without the layers frozen in the viewport). The ids of a viewport's primitives are those
// of the model entities. See cad.LayoutQuery and cad.LayoutResult. Info.Layouts lists the tabs.
func (a *CadAPI) QueryLayout(sessionID string, q cad.LayoutQuery) (cad.LayoutResult, error) {
	return withSessionGuarded(a.drawing, sessionID, func(d *cad.Drawing) (cad.LayoutResult, error) {
		return d.QueryLayout(q)
	})
}

// Plot draws a layout or an area of the model on a sheet at scale and returns an SVG document in
// millimetres (width, height and viewBox in mm) for the print layer; strokes are physical line weights.
// A plot that is over the limits fails with "too-large". See cad.PlotRequest.
func (a *CadAPI) Plot(sessionID string, req cad.PlotRequest) (string, error) {
	return withSessionGuarded(a.drawing, sessionID, func(d *cad.Drawing) (string, error) {
		return d.Plot(req)
	})
}

// Constraints returns the parametric constraints of the drawing (ADR-0085): each with its type, the entities
// it names, its value, its state (ok, redundant, conflict, orphan, unsupported, reference), and the connected
// groups with their degrees of freedom and status. The ops "addConstraint", "setConstraint",
// "deleteConstraint" and "solve" of Apply change them; Patch.Constraints says to ask again. Info.Warnings
// has "autocad-constraints" when the file holds constraints of AutoCAD, which are kept and not applied.
func (a *CadAPI) Constraints(sessionID string) (cad.ConstraintsResult, error) {
	return withSessionGuarded(a.drawing, sessionID, func(d *cad.Drawing) (cad.ConstraintsResult, error) {
		return d.Constraints()
	})
}

// Undo reverts the last Apply and returns the patch.
func (a *CadAPI) Undo(sessionID string) (cad.Patch, error) {
	return withSessionGuarded(a.drawing, sessionID, func(d *cad.Drawing) (cad.Patch, error) {
		return d.Undo()
	})
}

// Redo applies again what Undo reverted and returns the patch.
func (a *CadAPI) Redo(sessionID string) (cad.Patch, error) {
	return withSessionGuarded(a.drawing, sessionID, func(d *cad.Drawing) (cad.Patch, error) {
		return d.Redo()
	})
}

// Serialize returns the DXF text: the text the drawing was opened from if it was not edited,
// otherwise the edited drawing (AC1015..AC1032 as opened, AC1032 for older and new ones).
func (a *CadAPI) Serialize(sessionID string) (string, error) {
	return withSessionGuarded(a.drawing, sessionID, func(d *cad.Drawing) (string, error) {
		return d.Serialize()
	})
}

// ExportSVG returns model space as an SVG document, for ExportAPI.SaveFile.
func (a *CadAPI) ExportSVG(sessionID string) (string, error) {
	return withSessionGuarded(a.drawing, sessionID, func(d *cad.Drawing) (string, error) {
		return d.ExportSVG()
	})
}

// Close closes the session. Closing one that is not open is not an error.
func (a *CadAPI) Close(sessionID string) error {
	if !strings.HasPrefix(sessionID, "cad-") {
		return nil
	}
	return a.o.Sessions().Close(sessionID)
}
