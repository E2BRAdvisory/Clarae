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
	// Blocks are the named block definitions the user can insert (anonymous blocks, model and paper
	// space are not listed), by name. DimStyles are the dimension styles of the file and DimStyle the
	// current one; HatchPatterns the names the add hatch and setHatch ops take.
	Blocks        []BlockInfo    `json:"blocks"`
	DimStyles     []DimStyleInfo `json:"dimStyles"`
	DimStyle      string         `json:"dimStyle"`
	HatchPatterns []string       `json:"hatchPatterns"`
	// Layouts are the tabs of the drawing (ADR-0084): the Model tab first, then the layouts in tab order.
	// PaperSizes is the list of named sheets a PaperSpec takes.
	Layouts    []LayoutInfo `json:"layouts"`
	PaperSizes []PaperSize  `json:"paperSizes"`
	// Warnings are notices about the file: "autocad-constraints" (it holds constraints or associations of
	// AutoCAD, which are kept and not applied; ADR-0085).
	Warnings []string `json:"warnings,omitempty"`
}

// BlockInfo describes a block definition: its name, base point, the number of entities, the attribute
// definitions (ATTDEF) and the box of the block in its own coordinates (before the base point is
// subtracted).
type BlockInfo struct {
	Name       string          `json:"name"`
	BaseX      float64         `json:"baseX"`
	BaseY      float64         `json:"baseY"`
	Entities   int             `json:"entities"`
	Bounds     Extents         `json:"bounds"`
	Attributes []AttributeInfo `json:"attributes,omitempty"`
}

// AttributeInfo is an attribute: in a block the ATTDEF (Value is the default), in an INSERT the ATTRIB
// (Value is the text shown).
type AttributeInfo struct {
	Tag       string `json:"tag"`
	Prompt    string `json:"prompt,omitempty"`
	Value     string `json:"value"`
	Invisible bool   `json:"invisible,omitempty"`
	Constant  bool   `json:"constant,omitempty"`
}

// DimStyleInfo is a dimension style with the variables the generator of the dimension blocks reads
// (the values it falls back on when the style leaves one out are those of the ISO-25 style).
type DimStyleInfo struct {
	Name    string  `json:"name"`
	Current bool    `json:"current"`
	Scale   float64 `json:"scale"`    // DIMSCALE
	TextH   float64 `json:"textSize"` // DIMTXT
	Arrow   float64 `json:"arrow"`    // DIMASZ
	Decimal int     `json:"decimals"` // DIMDEC
}

// HatchInfo is what Describe says of a HATCH.
type HatchInfo struct {
	Pattern  string  `json:"pattern"`
	Solid    bool    `json:"solid"`
	Gradient bool    `json:"gradient,omitempty"`
	Scale    float64 `json:"scale"`
	Angle    float64 `json:"angle"` // degrees
	Loops    int     `json:"loops"`
}

// DimInfo is what Describe says of a DIMENSION: Kind is linear, aligned, angular, angular3p, radius,
// diameter or ordinate; Measurement is in drawing units (radians for the angular kinds); Text is the
// replacement text ("" when the measurement is shown); Shown is the text the dimension displays.
type DimInfo struct {
	Kind        string    `json:"kind"`
	Measurement float64   `json:"measurement"`
	Text        string    `json:"text,omitempty"`
	Style       string    `json:"style"`
	Block       string    `json:"block"`
	Pts         []float64 `json:"pts"` // the definition points, in the order of the grips
}

// Props are the properties an op sets; a nil field is left alone.
type Props struct {
	Layer      *string `json:"layer,omitempty"`
	Color      *int    `json:"color,omitempty"`      // ACI 1..255, 0 ByBlock, 256 ByLayer
	TrueColor  *int    `json:"trueColor,omitempty"`  // 0xRRGGBB, -1 clears
	Linetype   *string `json:"linetype,omitempty"`   // a name, "BYLAYER" or "BYBLOCK"
	Lineweight *int    `json:"lineweight,omitempty"` // hundredths of a millimetre; -1 ByLayer, -2 ByBlock, -3 default
}

// LayerOp changes the layer table. Actions: new, rename, visible, lock, color, current, linetype,
// lineweight, freeze, thaw, delete (a layer with no entity that is neither 0, nor DEFPOINTS, nor the
// current one: otherwise the error code is layer-in-use, layer-current or layer-protected) and purge
// (deletes every such layer; Patch.Purged lists them; Name is not used).
type LayerOp struct {
	Action     string `json:"action"`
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

	// trim, extend: the boundary entities (none: every other entity of model space), whether they
	// are taken as their whole line or circle, and the pick point (x, y) on each entity of IDs, which
	// tells the part to remove (trim) or the end to prolong (extend).
	Edges       []string  `json:"edges,omitempty"`
	ExtendEdges bool      `json:"extendEdges,omitempty"`
	Picks       []float64 `json:"picks,omitempty"`

	// fillet: Radius (0 makes a sharp corner); chamfer: Distance and Distance2 from the corner on the
	// first and the second entity. Both take two ids and a pick point on each (Picks), which choose
	// among the possible results; NoTrim keeps the two entities as they are.
	Radius    float64 `json:"radius,omitempty"`
	Distance2 float64 `json:"distance2,omitempty"`
	NoTrim    bool    `json:"noTrim,omitempty"`

	// mirror: the axis is Pts (x1 y1 x2 y2); DeleteSource moves the entities instead of copying them.
	DeleteSource bool `json:"deleteSource,omitempty"`

	// setGeometry: the grip Index (see Grips) of the single entity in IDs moves to Pts (x y).
	Index int `json:"index,omitempty"`

	// add polygon: Sides, and either a vertex (Pts: cx cy x y), the middle of a side with Circumscribed,
	// or one whole side with Edge (Pts: x1 y1 x2 y2, counter-clockwise).
	// add spline: Degree (default 3), Fit when Pts are points the curve passes through.
	// add mtext: Width of the text box (0: no wrapping), Attach the attachment point 1..9 (default 1,
	// top left).
	Sides         int     `json:"sides,omitempty"`
	Circumscribed bool    `json:"circumscribed,omitempty"`
	Edge          bool    `json:"edge,omitempty"`
	Degree        int     `json:"degree,omitempty"`
	Fit           bool    `json:"fit,omitempty"`
	Width         float64 `json:"width,omitempty"`
	Attach        int     `json:"attach,omitempty"`

	// add hatch: the boundary is the closed entities in IDs (circle, closed polyline, full ellipse,
	// closed spline) or, with Pts (x y), the closed area around that point found among the lines, arcs,
	// polylines, circles, ellipses and splines of the drawing (IDs, when given, limit the candidates);
	// the islands inside are left out (normal style). Pattern is a name of Info.HatchPatterns (default
	// SOLID); PatternScale (default 1) and PatternAngle (degrees, default 0) apply to the others.
	// setHatch changes Pattern, PatternScale and PatternAngle of the hatches in IDs (a nil value keeps
	// what the hatch has) and, when given, Props.
	Pattern      string   `json:"pattern,omitempty"`
	PatternScale *float64 `json:"patternScale,omitempty"`
	PatternAngle *float64 `json:"patternAngle,omitempty"`

	// add dimension: Kind is linear (Angle: 0 horizontal, 90 vertical, any other rotated), aligned,
	// angular (IDs: two lines and Pts: the point of the arc; or Pts: ten numbers), angular3p, radius and
	// diameter (IDs: a circle or arc and Pts: a point on it; or Pts as listed in the contract), ordinate
	// (Axis x or y). Text replaces the measurement ("<>" stands for it).
	// Also the kind of an array: rect or polar.
	Kind string `json:"kind,omitempty"`
	Axis string `json:"axis,omitempty"`

	// block: Name of the new definition, IDs the entities, BaseX/BaseY the base point, Mode keep (the
	// default), convert (the entities become an INSERT) or delete. insert: Name, Pts (x y), Factor and
	// FactorY (scales, default 1), Angle, Attributes (tag -> value). setAttribute: IDs the INSERTs, Name
	// the tag, Text the value. setDimStyle: Name. drawOrder: Mode front, back, above or below, Ref the
	// entity the last two refer to.
	Name       string            `json:"name,omitempty"`
	Mode       string            `json:"mode,omitempty"`
	FactorY    float64           `json:"factorY,omitempty"`
	Attributes map[string]string `json:"attributes,omitempty"`
	Ref        string            `json:"ref,omitempty"`

	// array: rect needs Rows, Cols and the spacing Dx (between columns) and Dy (between rows); polar needs
	// Count (items, the original included), BaseX/BaseY (the centre), Angle (the angle to fill, default
	// 360) and RotateItems.
	// Layouts and viewports (ADR-0084; see the contract in the package documentation): Layout names the
	// layout (NewName for a rename or a copy; Name is the new layout of addLayout); Paper, PageRotation (0, 90,
	// 180, 270), PaperUnits (0 inches, 1 mm, 2 pixels), Margins (l b r t), PlotArea, Window (x1 y1 x2 y2), Scale
	// (a page scale as num mm = den units, a viewport scale as paper : model), PlotCenter; Rect (x1 y1 x2 y2 on the
	// sheet), Center (x y of the model), Height (of the view, model units), Twist (degrees), Freeze and Thaw (layer
	// names), On and Locked for the viewports.
	// Constraints (ADR-0085): addConstraint takes Type (see the contract), Refs, Value (a length, a radius or an
	// angle in degrees; absent: the current measure) and Reference (a dimension that shows and does not drive);
	// setConstraint and deleteConstraint take the ids in IDs; solve takes an optional Drag.
	Refs      []ConstraintRef `json:"refs,omitempty"`
	Value     *float64        `json:"value,omitempty"`
	Reference bool            `json:"reference,omitempty"`
	Drag      *DragSpec       `json:"drag,omitempty"`

	Layout     string     `json:"layout,omitempty"`
	NewName    string     `json:"newName,omitempty"`
	Paper      *PaperSpec `json:"paper,omitempty"`
	PageRotate *float64   `json:"pageRotation,omitempty"`
	PaperUnits *int       `json:"units,omitempty"`
	Margins    []float64  `json:"margins,omitempty"`
	PlotArea   string     `json:"plotArea,omitempty"`
	Window     []float64  `json:"window,omitempty"`
	Scale      *Scale     `json:"scale,omitempty"`
	PlotCenter *bool      `json:"plotCenter,omitempty"`
	Rect       []float64  `json:"rect,omitempty"`
	Center     []float64  `json:"center,omitempty"`
	Twist      *float64   `json:"twist,omitempty"`
	Freeze     []string   `json:"freeze,omitempty"`
	Thaw       []string   `json:"thaw,omitempty"`
	On         *bool      `json:"on,omitempty"`
	Locked     *bool      `json:"locked,omitempty"`

	Rows        int  `json:"rows,omitempty"`
	Cols        int  `json:"cols,omitempty"`
	Count       int  `json:"count,omitempty"`
	RotateItems bool `json:"rotateItems,omitempty"`
}

// Patch is what an Apply, an Undo or a Redo changed, for the canvas: the primitives to replace
// (those in the last viewport), the ids to forget and the new extents.
type Patch struct {
	Upserted []RenderPrimitive `json:"upserted"`
	Deleted  []string          `json:"deleted"`
	Added    []string          `json:"added,omitempty"`   // ids of the entities an op created
	Skipped  []string          `json:"skipped,omitempty"` // ids an op could not change (locked layer, not editable)
	Layers   []LayerInfo       `json:"layers,omitempty"`  // the whole table, when a layer changed
	Purged   []string          `json:"purged,omitempty"`  // names of the layers a purge deleted
	Styles   []Style           `json:"styles"`
	Extents  Extents           `json:"extents"`
	Dirty    bool              `json:"dirty"`
	// Truncated: the redraw stopped at a budget (see ViewportResult.Truncated).
	Truncated bool `json:"truncated,omitempty"`
	CanUndo   bool `json:"canUndo"`
	CanRedo   bool `json:"canRedo"`
	// Reordered: the draw order changed; the client asks for the viewport again to see the new order
	// (QueryViewport lists Visible in draw order).
	Reordered bool `json:"reordered,omitempty"`
	// Constraints: the constraints changed (CadAPI.Constraints); RemovedConstraints are the ids of those an
	// op took away together with the entity they referred to (erase, trim, break, explode).
	Constraints        bool     `json:"constraints,omitempty"`
	RemovedConstraints []string `json:"removedConstraints,omitempty"`
	// Layouts: a layout or a viewport changed (query the layout again and read Info.Layouts).
	Layouts bool `json:"layouts,omitempty"`
	// Blocks: the block definitions or the dimension styles changed (Info lists them).
	Blocks bool `json:"blocks,omitempty"`
}

// Snap modes.
const (
	SnapEndpoint     = "endpoint"
	SnapMidpoint     = "midpoint"
	SnapCenter       = "center"
	SnapIntersection = "intersection"
	SnapNearest      = "nearest"

	// SnapQuadrant: the points of a circle, arc or ellipse at 0, 90, 180 and 270 degrees (the ends of
	// the axes of an ellipse). SnapPerpendicular and SnapTangent need the point the line starts from
	// (SnapRequest.From). SnapNode: POINT entities. SnapInsertion: the insertion point of a text, an
	// MTEXT or a block. SnapExtension: the prolongation of a line or arc beyond its ends. SnapParallel:
	// the direction of the lines in SnapRequest.RefIDs, from From.
	SnapQuadrant      = "quadrant"
	SnapPerpendicular = "perpendicular"
	SnapTangent       = "tangent"
	SnapNode          = "node"
	SnapInsertion     = "insertion"
	SnapExtension     = "extension"
	SnapParallel      = "parallel"
)

// SnapResult is the point a snap found.
type SnapResult struct {
	Found bool    `json:"found"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Kind  string  `json:"kind,omitempty"`
	ID    string  `json:"id,omitempty"`
	// Candidates are all the snaps within the aperture, nearest first (the first is the result
	// itself), for the Tab key to cycle through. Their own Candidates is empty.
	Candidates []SnapResult `json:"candidates,omitempty"`
}

// SnapRequest is a snap query with the context some modes need.
type SnapRequest struct {
	X        float64  `json:"x"`
	Y        float64  `json:"y"`
	Aperture float64  `json:"aperture"`
	Modes    []string `json:"modes"`
	// From is the first point of the line being drawn (perpendicular, tangent, parallel).
	FromX *float64 `json:"fromX,omitempty"`
	FromY *float64 `json:"fromY,omitempty"`
	// RefIDs are the lines the cursor has hovered, for the parallel snap.
	RefIDs []string `json:"refIds,omitempty"`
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
	// Attributes: of an INSERT, its ATTRIB entities. Hatch: of a HATCH. Dim: of a DIMENSION.
	Attributes []AttributeInfo `json:"attributes,omitempty"`
	Hatch      *HatchInfo      `json:"hatch,omitempty"`
	Dim        *DimInfo        `json:"dim,omitempty"`
}
