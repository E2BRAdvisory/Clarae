package cad

// Kinds of grip.
const (
	GripEndpoint  = "endpoint"
	GripMidpoint  = "midpoint"
	GripCenter    = "center"
	GripQuadrant  = "quadrant"
	GripVertex    = "vertex"
	GripInsertion = "insertion"
	GripNode      = "node"
)

// Grip is a handle of an entity the user drags: setGeometry moves the grip of this Index to a point.
type Grip struct {
	Index int     `json:"index"`
	Kind  string  `json:"kind"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

// GripSet is the grips of one entity. Editable is false when the editor cannot change it (a
// locked layer, an unsupported type, an extrusion): its grips are still listed.
type GripSet struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Editable bool   `json:"editable"`
	Grips    []Grip `json:"grips"`
}

// Measure kinds.
const (
	MeasureDist = "dist" // two points
	MeasureArea = "area" // three or more points, or closed entities
	MeasureList = "list" // properties of entities
	MeasureID   = "id"   // one point
)

// MeasureRequest asks for a measurement. Pts are x y pairs; IDs the entities.
type MeasureRequest struct {
	Kind string    `json:"kind"`
	Pts  []float64 `json:"pts,omitempty"`
	IDs  []string  `json:"ids,omitempty"`
}

// MeasureResult is the answer: the fields of the kind asked for are set.
type MeasureResult struct {
	Kind string `json:"kind"`
	// dist
	Distance float64 `json:"distance,omitempty"`
	DX       float64 `json:"dx,omitempty"`
	DY       float64 `json:"dy,omitempty"`
	Angle    float64 `json:"angle,omitempty"` // degrees in the XY plane, 0..360
	// area: of the polygon of Pts, or the sum over the closed entities of IDs
	Area      float64 `json:"area,omitempty"`
	Perimeter float64 `json:"perimeter,omitempty"`
	// id
	X float64 `json:"x,omitempty"`
	Y float64 `json:"y,omitempty"`
	// list
	Items []MeasureItem `json:"items,omitempty"`
	// Skipped are the ids an area or a list could not measure (not found, or not closed).
	Skipped []string `json:"skipped,omitempty"`
}

// MeasureItem lists one entity: its numbers (lengths, areas, radii, angles in degrees, coordinates)
// and strings (text, block name, linetype).
type MeasureItem struct {
	ID      string             `json:"id"`
	Type    string             `json:"type"`
	Layer   string             `json:"layer"`
	Numbers map[string]float64 `json:"numbers"`
	Strings map[string]string  `json:"strings,omitempty"`
}

// Construct kinds.
const (
	ConstructCircle2P  = "circle-2p"  // Pts: the two ends of a diameter
	ConstructCircle3P  = "circle-3p"  // Pts: three points on the circle
	ConstructCircleTTR = "circle-ttr" // IDs: two lines, arcs or circles; Radius; Picks: a point near the tangency of each
	ConstructArc3P     = "arc-3p"     // Pts: start, a point on the arc, end
)

// ConstructRequest asks for a circle or arc the user defines by points or tangents.
type ConstructRequest struct {
	Kind   string    `json:"kind"`
	Pts    []float64 `json:"pts,omitempty"`
	IDs    []string  `json:"ids,omitempty"`
	Radius float64   `json:"radius,omitempty"`
	Picks  []float64 `json:"picks,omitempty"`
}

// Shape is a circle or an arc in the layout of the add op: Type "circle" with Pts cx cy r, or "arc" with
// Pts cx cy r a0 a1 (degrees, counter-clockwise).
type Shape struct {
	Type string    `json:"type"`
	Pts  []float64 `json:"pts"`
}

// ConstructResult lists the solutions, the one nearest to the picks first (a tangent circle has up to
// eight).
type ConstructResult struct {
	Shapes []Shape `json:"shapes"`
}
