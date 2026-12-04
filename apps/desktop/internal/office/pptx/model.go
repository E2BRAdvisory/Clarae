package pptx

// The model below is what the frontend edits (see model.md for the JSON and an example). Colors,
// sizes and geometry are the values of the file; the fields under Derived, Info and the layout and
// master shapes are read-only context for drawing and are never written back.

// Deck is a presentation.
type Deck struct {
	SlideW  int64    `json:"slideW"` // EMU
	SlideH  int64    `json:"slideH"` // EMU
	Theme   Theme    `json:"theme"`
	Masters []Master `json:"masters"`
	Slides  []Slide  `json:"slides"`
}

// Theme is the first master's theme: the fonts and the colors a Scheme name resolves to.
type Theme struct {
	MajorFont string            `json:"majorFont,omitempty"`
	MinorFont string            `json:"minorFont,omitempty"`
	Colors    map[string]string `json:"colors,omitempty"` // dk1, lt1, accent1... -> "#RRGGBB"
}

// Master is a slide master with its layouts. Read-only.
type Master struct {
	ID         string   `json:"id"` // the part name
	Name       string   `json:"name,omitempty"`
	Background *Fill    `json:"background,omitempty"`
	Shapes     []Shape  `json:"shapes,omitempty"` // the shapes that are not placeholders
	Layouts    []Layout `json:"layouts"`
}

// Layout is a slide layout. Read-only: a new slide is created from it.
type Layout struct {
	ID               string        `json:"id"` // the part name
	Name             string        `json:"name,omitempty"`
	Type             string        `json:"type,omitempty"`
	ShowMasterShapes bool          `json:"showMasterShapes"`
	Background       *Fill         `json:"background,omitempty"`
	Shapes           []Shape       `json:"shapes,omitempty"`
	Placeholders     []Placeholder `json:"placeholders"`
}

// Placeholder is a placeholder of a layout with its geometry and text style resolved through the
// layout and the master.
type Placeholder struct {
	Type   string      `json:"type,omitempty"` // "" is obj
	Idx    *int        `json:"idx,omitempty"`
	Name   string      `json:"name,omitempty"`
	Xfrm   *Transform  `json:"xfrm,omitempty"`
	Prompt string      `json:"prompt,omitempty"`
	Levels []TextLevel `json:"levels,omitempty"`
	Anchor string      `json:"anchor,omitempty"`
}

// Slide is one slide. ID is the part name and the sldId ("ppt/slides/slide1.xml#256"); a slide with an
// ID the file does not know is new.
type Slide struct {
	ID         string   `json:"id"`
	LayoutID   string   `json:"layoutId"`
	Background *Fill    `json:"background,omitempty"`
	Shapes     []Shape  `json:"shapes"`
	Notes      []string `json:"notes"` // plain paragraphs
	Hidden     bool     `json:"hidden,omitempty"`
	// DuplicateOf, on a new slide, names the slide it is a copy of: the copy starts from the part of
	// the original (transition, animations, unknown XML) and the shapes below are applied on top.
	DuplicateOf string     `json:"duplicateOf,omitempty"`
	Info        *SlideInfo `json:"info,omitempty"` // read-only
}

// SlideInfo says what the file has that the editor keeps but does not run.
type SlideInfo struct {
	Transition bool `json:"transition,omitempty"`
	Animations bool `json:"animations,omitempty"`
}

// Shape kinds.
const (
	KindTextbox     = "textbox"
	KindPlaceholder = "placeholder"
	KindShape       = "shape"
	KindPicture     = "picture"
	KindTable       = "table"
	KindGroup       = "group"
	KindOpaque      = "opaque"
)

// Shape is one drawing object. The ID is the cNvPr id, unique in the slide; the order of the
// slice is the z-order.
type Shape struct {
	ID       int        `json:"id"`
	Kind     string     `json:"kind"`
	Name     string     `json:"name,omitempty"`
	Hidden   bool       `json:"hidden,omitempty"`
	Xfrm     *Transform `json:"xfrm,omitempty"` // nil: inherited from the layout
	Ph       *PhRef     `json:"ph,omitempty"`
	Geom     string     `json:"geom,omitempty"` // preset geometry name
	Fill     *Fill      `json:"fill,omitempty"`
	Line     *Line      `json:"line,omitempty"`
	Text     *TextBody  `json:"text,omitempty"`
	Picture  *Picture   `json:"picture,omitempty"`
	Table    *Table     `json:"table,omitempty"`
	Children []Shape    `json:"children,omitempty"`
	Opaque   *Opaque    `json:"opaque,omitempty"`
	Derived  *Derived   `json:"derived,omitempty"` // read-only
}

// PhRef marks a placeholder.
type PhRef struct {
	Type string `json:"type,omitempty"`
	Idx  *int   `json:"idx,omitempty"`
}

// Transform is a position and size in EMU, rotation in 60000ths of a degree. A group also carries
// its child coordinate space (ChX, ChY, ChCx, ChCy).
type Transform struct {
	X     int64  `json:"x"`
	Y     int64  `json:"y"`
	Cx    int64  `json:"cx"`
	Cy    int64  `json:"cy"`
	Rot   int64  `json:"rot,omitempty"`
	FlipH bool   `json:"flipH,omitempty"`
	FlipV bool   `json:"flipV,omitempty"`
	ChX   *int64 `json:"chX,omitempty"`
	ChY   *int64 `json:"chY,omitempty"`
	ChCx  *int64 `json:"chCx,omitempty"`
	ChCy  *int64 `json:"chCy,omitempty"`
}

// Color is an RGB value ("#RRGGBB") and, when the file used a theme color, its name. When both are
// set and Hex is what the name resolves to, the file keeps the theme color on save.
type Color struct {
	Hex    string `json:"hex,omitempty"`
	Scheme string `json:"scheme,omitempty"`
}

// Fill is a fill: "none", "solid", or "other" (gradient, picture, pattern: kept, not editable).
type Fill struct {
	Type  string `json:"type"`
	Color *Color `json:"color,omitempty"`
}

// Line is an outline.
type Line struct {
	None  bool   `json:"none,omitempty"`
	Color *Color `json:"color,omitempty"`
	Width int64  `json:"width,omitempty"` // EMU
	Dash  string `json:"dash,omitempty"`  // prstDash value
	Head  string `json:"head,omitempty"`  // line end type
	Tail  string `json:"tail,omitempty"`
}

// TextBody is the text of a shape.
type TextBody struct {
	Paragraphs []Paragraph `json:"paragraphs"`
	Autofit    string      `json:"autofit,omitempty"` // "", "none", "shrink", "resize"
	Anchor     string      `json:"anchor,omitempty"`  // t, ctr, b...
	Wrap       string      `json:"wrap,omitempty"`    // square, none
}

// Paragraph is a paragraph. Nil and zero values mean inherited.
type Paragraph struct {
	Runs   []Run   `json:"runs"`
	Align  string  `json:"align,omitempty"` // l, ctr, r, just
	Level  int     `json:"level,omitempty"` // 0..8
	Bullet *Bullet `json:"bullet,omitempty"`
	MarL   *int64  `json:"marL,omitempty"`
	Indent *int64  `json:"indent,omitempty"`
}

// Bullet is a list marker: Type "none", "char" (Char) or "auto" (Auto, an autonumber scheme).
type Bullet struct {
	Type string `json:"type"`
	Char string `json:"char,omitempty"`
	Auto string `json:"auto,omitempty"`
}

// Run is a stretch of text with marks, a line break (Break) or a field (Field: slidenum, datetime...)
// whose Text is the cached value.
type Run struct {
	Text      string `json:"text,omitempty"`
	Break     bool   `json:"break,omitempty"`
	Field     string `json:"field,omitempty"`
	Bold      *bool  `json:"bold,omitempty"`
	Italic    *bool  `json:"italic,omitempty"`
	Underline *bool  `json:"underline,omitempty"`
	Strike    *bool  `json:"strike,omitempty"`
	Color     *Color `json:"color,omitempty"`
	Size      int    `json:"size,omitempty"` // hundredths of a point, 0 inherited
	Font      string `json:"font,omitempty"` // typeface or a theme token (+mn-lt)
}

// Picture is an image. RID names its relationship (ReadMedia returns the bytes); Media carries the
// bytes of a new picture the file does not have yet.
type Picture struct {
	RID   string    `json:"rId,omitempty"`
	Alt   string    `json:"alt,omitempty"`
	Crop  *Crop     `json:"crop,omitempty"` // read-only, thousandths of a percent
	Media *NewMedia `json:"media,omitempty"`
}

// Crop is a:srcRect.
type Crop struct {
	L int `json:"l"`
	T int `json:"t"`
	R int `json:"r"`
	B int `json:"b"`
}

// NewMedia is an image to add to the package.
type NewMedia struct {
	ContentType string `json:"contentType"` // image/png, image/jpeg, image/gif, image/svg+xml
	Data        string `json:"data"`        // base64
}

// Table is a table.
type Table struct {
	Cols []int64    `json:"cols"` // column widths
	Rows []TableRow `json:"rows"`
}

// TableRow is a row.
type TableRow struct {
	H     int64       `json:"h"`
	Cells []TableCell `json:"cells"`
}

// TableCell is a cell; the spans are the merge attributes of the file.
type TableCell struct {
	Text     TextBody `json:"text"`
	GridSpan int      `json:"gridSpan,omitempty"`
	RowSpan  int      `json:"rowSpan,omitempty"`
	HMerge   bool     `json:"hMerge,omitempty"`
	VMerge   bool     `json:"vMerge,omitempty"`
}

// Opaque is an element the model does not edit: it is drawn as a box, can be moved and resized, and
// is kept as it is. Raw is its XML.
type Opaque struct {
	Label string `json:"label"` // chart, diagram, alternate-content, media, custom-geometry...
	Raw   string `json:"raw,omitempty"`
}

// Derived is what a shape inherits, resolved for drawing: the geometry from the layout and the master
// when the shape has none of its own, and the text style per level.
type Derived struct {
	Xfrm   *Transform  `json:"xfrm,omitempty"`
	Levels []TextLevel `json:"levels,omitempty"`
	Anchor string      `json:"anchor,omitempty"`
}

// TextLevel is the paragraph and run style of one outline level, resolved from the master text
// styles, the master and layout placeholders and the shape's own list style.
type TextLevel struct {
	Size   int     `json:"size,omitempty"`
	Bold   *bool   `json:"bold,omitempty"`
	Italic *bool   `json:"italic,omitempty"`
	Color  *Color  `json:"color,omitempty"`
	Font   string  `json:"font,omitempty"`
	Align  string  `json:"align,omitempty"`
	MarL   *int64  `json:"marL,omitempty"`
	Indent *int64  `json:"indent,omitempty"`
	Bullet *Bullet `json:"bullet,omitempty"`
}

// normalized returns the slide as the diff and the hash see it: without the read-only parts.
func (s Slide) normalized() Slide {
	s.Info = nil
	s.ID = ""
	s.DuplicateOf = ""
	s.Shapes = normShapes(s.Shapes)
	return s
}

func normShapes(in []Shape) []Shape {
	if in == nil {
		return nil
	}
	out := make([]Shape, len(in))
	for i, sh := range in {
		sh.Derived = nil
		sh.Children = normShapes(sh.Children)
		out[i] = sh
	}
	return out
}

// hash is the digest of the normalized slide, compared between open and save.
func (s Slide) hash() string { return digest(s.normalized()) }
