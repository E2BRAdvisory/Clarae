package cad

import "clarae/apps/desktop/internal/office/cad/geom"

// Primitive kinds of RenderPrimitive.Kind.
const (
	KindLine     = "line"      // pts: x1 y1 x2 y2
	KindPolyline = "polyline"  // pts: x y ...; Closed
	KindArc      = "arc"       // pts: cx cy r a0 a1 (radians, counter-clockwise from a0 to a1)
	KindCircle   = "circle"    // pts: cx cy r
	KindEllipse  = "ellipse"   // pts: cx cy rx ry rotation t0 t1 (radians, as Canvas ellipse)
	KindText     = "text"      // pts: x y height rotation widthFactor hAlign vAlign; Text
	KindPoint    = "point"     // pts: x y
	KindLODPoint = "lod_point" // pts: x y (the entity is under 1.5 pixels)
	KindFill     = "fill"      // pts: the rings one after the other; Rings: points in each (even-odd)
)

// RenderPrimitive is what the canvas draws. Several primitives can share an id (a block, a hatch):
// the id is the handle of the entity the user selects.
type RenderPrimitive struct {
	ID     string    `json:"id"`
	Hash   uint32    `json:"hash"`
	Kind   string    `json:"kind"`
	Pts    []float64 `json:"pts"`
	Style  int       `json:"style"` // index into the Styles table (stable for the session)
	Text   string    `json:"text,omitempty"`
	Closed bool      `json:"closed,omitempty"`
	Rings  []int     `json:"rings,omitempty"`
}

// Style is a resolved drawing style: ByLayer and ByBlock are already applied.
type Style struct {
	Color  uint32    `json:"color"`          // 0xRRGGBB
	ACI    int       `json:"aci"`            // the color index, 0 for a true color; 7 inverts on the background
	Dash   []float64 `json:"dash,omitempty"` // alternating dash and gap lengths in drawing units
	Weight float64   `json:"weight"`         // millimetres; 0 is the thinnest line
}

// ViewportQuery asks for what is visible in a box.
type ViewportQuery struct {
	MinX          float64           `json:"minX"`
	MinY          float64           `json:"minY"`
	MaxX          float64           `json:"maxX"`
	MaxY          float64           `json:"maxY"`
	PixelsPerUnit float64           `json:"pixelsPerUnit"`
	Known         map[string]uint32 `json:"known,omitempty"` // id -> hash the client already holds
}

// ViewportResult is the answer: the primitives of the entities whose hash the client does not hold,
// the ids of everything in the box (so the client can forget the rest) and the styles table.
type ViewportResult struct {
	Primitives []RenderPrimitive `json:"primitives"`
	Visible    []string          `json:"visible"`
	Styles     []Style           `json:"styles"`
	Extents    Extents           `json:"extents"`
	// Truncated is true when the walk of the box stopped at a budget (primitives or entities and
	// block instances visited): the drawing nests blocks so deeply that part of it is not shown.
	Truncated bool `json:"truncated,omitempty"`
}

// Extents is a bounding box in drawing units.
type Extents struct {
	Valid bool    `json:"valid"`
	MinX  float64 `json:"minX"`
	MinY  float64 `json:"minY"`
	MaxX  float64 `json:"maxX"`
	MaxY  float64 `json:"maxY"`
}

func extentsOf(b geom.BBox) Extents {
	if !b.Finite() {
		return Extents{}
	}
	return Extents{true, b.MinX, b.MinY, b.MaxX, b.MaxY}
}

// LayerInfo describes a layer.
type LayerInfo struct {
	Name       string `json:"name"`
	Color      int    `json:"color"`     // ACI, 1..255
	TrueColor  int    `json:"trueColor"` // 0xRRGGBB or -1
	RGB        uint32 `json:"rgb"`       // the displayed color
	Linetype   string `json:"linetype"`
	Lineweight int    `json:"lineweight"` // hundredths of a millimetre, -3 default
	Visible    bool   `json:"visible"`
	Frozen     bool   `json:"frozen"`
	Locked     bool   `json:"locked"`
	Current    bool   `json:"current"`
}

// Info is the summary of an open drawing.
type Info struct {
	Version      string      `json:"version"`
	WriteVersion string      `json:"writeVersion"`
	ReadOnly     bool        `json:"readOnly"`
	ReasonCode   string      `json:"reasonCode,omitempty"`
	Reason       string      `json:"reason,omitempty"`
	Layers       []LayerInfo `json:"layers"`
	Linetypes    []string    `json:"linetypes"`
	Extents      Extents     `json:"extents"`
	Entities     int         `json:"entities"`
	Units        int         `json:"units"`
	CurrentLayer string      `json:"currentLayer"`
	Dirty        bool        `json:"dirty"`
}

// Props are the properties an op sets; a nil field is left alone.
type Props struct {
	Layer      *string `json:"layer,omitempty"`
	Color      *int    `json:"color,omitempty"`      // ACI 1..255, 0 ByBlock, 256 ByLayer
	TrueColor  *int    `json:"trueColor,omitempty"`  // 0xRRGGBB, -1 clears
	Linetype   *string `json:"linetype,omitempty"`   // a name, "BYLAYER" or "BYBLOCK"
	Lineweight *int    `json:"lineweight,omitempty"` // hundredths of a millimetre; -1 ByLayer, -2 ByBlock, -3 default
}

// LayerOp changes the layer table.
type LayerOp struct {
	Action     string `json:"action"` // new, rename, visible, lock, color, current, linetype, lineweight
	Name       string `json:"name"`
	NewName    string `json:"newName,omitempty"`
	Visible    *bool  `json:"visible,omitempty"`
	Locked     *bool  `json:"locked,omitempty"`
	Color      int    `json:"color,omitempty"`
	Linetype   string `json:"linetype,omitempty"`
	Lineweight *int   `json:"lineweight,omitempty"`
}

// Op is one edit of Apply. Angles are in degrees, counter-clockwise.
type Op struct {
	Op string `json:"op"` // add, move, copy, rotate, scale, erase, offset, setProps, layer

	// add
	Type     string    `json:"type,omitempty"` // line, polyline, circle, arc, rect, text
	Pts      []float64 `json:"pts,omitempty"`  // line: x1 y1 x2 y2; polyline: x y ...; circle: cx cy r; arc: cx cy r a0 a1; rect: x1 y1 x2 y2; text: x y
	Bulges   []float64 `json:"bulges,omitempty"`
	Closed   bool      `json:"closed,omitempty"`
	Text     string    `json:"text,omitempty"`
	Height   float64   `json:"height,omitempty"`
	Rotation float64   `json:"rotation,omitempty"`

	// move, copy, rotate, scale, erase, offset, setProps
	IDs      []string `json:"ids,omitempty"`
	Dx       float64  `json:"dx,omitempty"`
	Dy       float64  `json:"dy,omitempty"`
	BaseX    float64  `json:"baseX,omitempty"`
	BaseY    float64  `json:"baseY,omitempty"`
	Angle    float64  `json:"angle,omitempty"`
	Factor   float64  `json:"factor,omitempty"`
	Distance float64  `json:"distance,omitempty"`
	ThruX    *float64 `json:"thruX,omitempty"` // offset: a point on the side of the new curve
	ThruY    *float64 `json:"thruY,omitempty"`

	Props *Props   `json:"props,omitempty"`
	Layer *LayerOp `json:"layer,omitempty"`
}

// Patch is what an Apply, an Undo or a Redo changed, for the canvas: the primitives to replace
// (those in the last viewport), the ids to forget and the new extents.
type Patch struct {
	Upserted []RenderPrimitive `json:"upserted"`
	Deleted  []string          `json:"deleted"`
	Added    []string          `json:"added,omitempty"`   // ids of the entities an op created
	Skipped  []string          `json:"skipped,omitempty"` // ids an op could not change (locked layer, not editable)
	Layers   []LayerInfo       `json:"layers,omitempty"`  // the whole table, when a layer changed
	Styles   []Style           `json:"styles"`
	Extents  Extents           `json:"extents"`
	Dirty    bool              `json:"dirty"`
	// Truncated: the redraw stopped at a budget (see ViewportResult.Truncated).
	Truncated bool `json:"truncated,omitempty"`
	CanUndo   bool `json:"canUndo"`
	CanRedo   bool `json:"canRedo"`
}

// Snap modes.
const (
	SnapEndpoint     = "endpoint"
	SnapMidpoint     = "midpoint"
	SnapCenter       = "center"
	SnapIntersection = "intersection"
	SnapNearest      = "nearest"
)

// SnapResult is the point a snap found.
type SnapResult struct {
	Found bool    `json:"found"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Kind  string  `json:"kind,omitempty"`
	ID    string  `json:"id,omitempty"`
}

// PickHit is an entity near a point.
type PickHit struct {
	ID       string  `json:"id"`
	Distance float64 `json:"distance"`
}

// EntityInfo describes an entity for the properties panel.
type EntityInfo struct {
	ID         string    `json:"id"`
	Type       string    `json:"type"`
	Layer      string    `json:"layer"`
	Color      int       `json:"color"`      // ACI as stored: 256 ByLayer, 0 ByBlock
	TrueColor  int       `json:"trueColor"`  // -1 when none
	Linetype   string    `json:"linetype"`   // as stored, BYLAYER by default
	Lineweight int       `json:"lineweight"` // as stored, -1 ByLayer
	Editable   bool      `json:"editable"`
	Text       string    `json:"text,omitempty"`
	Pts        []float64 `json:"pts,omitempty"` // the defining points (LINE: x1 y1 x2 y2; CIRCLE: cx cy r; ...)
	Block      string    `json:"block,omitempty"`
	Bounds     Extents   `json:"bounds"`
	Reason     string    `json:"reason,omitempty"` // why Editable is false when the entity is a type the editor changes: "extrusion"
}
