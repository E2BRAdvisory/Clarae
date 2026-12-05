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

// Theme is the first master's theme: the fonts and the colors a Scheme name resolves to. The fields
// are read-only in a save: ApplyTheme, SetThemeColors and SetThemeFonts change the theme (ADR-0080).
type Theme struct {
	Name      string            `json:"name,omitempty"`   // a:theme name
	Preset    string            `json:"preset,omitempty"` // id of the built-in theme whose colors and fonts these are exactly
	MajorFont string            `json:"majorFont,omitempty"`
	MinorFont string            `json:"minorFont,omitempty"`
	Colors    map[string]string `json:"colors,omitempty"` // dk1, lt1, accent1... -> "#RRGGBB"
}

// Master is a slide master with its layouts (ADR-0087). A save writes the changes of Background, Tree
// and TextStyles to the master part and those of Layouts to the layout list; Shapes (and every
// Derived) is context for drawing and is never written. A master the engine cannot rewrite without
// losing information has ReadOnly set to the reason and refuses changes.
type Master struct {
	ID         string  `json:"id"` // the part name
	Name       string  `json:"name,omitempty"`
	Background *Fill   `json:"background,omitempty"`
	Shapes     []Shape `json:"shapes,omitempty"` // the shapes that are not placeholders; read-only
	// Tree is every shape of the master in z-order, placeholders included (they are also what
	// Placeholders of its layouts inherit from). A save with a nil Tree leaves the shapes as they are.
	Tree []Shape `json:"tree,omitempty"`
	// TextStyles are the title, body and other text styles per level (p:txStyles). Nil on a save: not
	// changed.
	TextStyles *TextStyles `json:"textStyles,omitempty"`
	// Layouts is the ordered list of layouts. A layout of the list the file does not have is created
	// (DuplicateOf names the layout it starts from, or it is one a save of this session deleted,
	// which comes back); a layout of the file that the list leaves out is deleted, which is refused
	// while a slide uses it. The order is the order of the file's list. A nil list: not changed.
	Layouts  []Layout `json:"layouts"`
	ReadOnly string   `json:"readOnly,omitempty"` // why the master is not edited, "" when it is
}

// TextStyles are the three text styles of a master, nine levels each.
type TextStyles struct {
	Title [9]TextLevel `json:"title"`
	Body  [9]TextLevel `json:"body"`
	Other [9]TextLevel `json:"other"`
}

// Layout is a slide layout: a new slide is created from it. Name, ShowMasterShapes, Background and
// Tree are written by a save (ADR-0087); Shapes and Placeholders are context for drawing and are not.
type Layout struct {
	ID               string        `json:"id"` // the part name; any unused text on a new layout
	Name             string        `json:"name,omitempty"`
	Type             string        `json:"type,omitempty"`
	ShowMasterShapes bool          `json:"showMasterShapes"`
	Background       *Fill         `json:"background,omitempty"`
	Shapes           []Shape       `json:"shapes,omitempty"`
	Placeholders     []Placeholder `json:"placeholders"`
	// Tree is every shape of the layout in z-order, placeholders included, as the schema view edits
	// them. A save with a nil Tree leaves the shapes as they are. A placeholder added here is not
	// added to the slides that use the layout.
	Tree []Shape `json:"tree,omitempty"`
	// DuplicateOf, on a layout the file does not have, names the layout of the same master it is a
	// copy of: the copy starts from its part (and what the model does not carry) and the fields above
	// are applied on top. Slides may name the new layout by its ID in the same save. Never read.
	DuplicateOf string `json:"duplicateOf,omitempty"`
	ReadOnly    string `json:"readOnly,omitempty"` // why the layout is not edited, "" when it is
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
	// Comments are the comments of the slide, replies included (a reply follows its thread, ParentID
	// names the first comment). Always present when read. A save whose slide has no "comments" field
	// (nil) leaves the comments of the file as they are; an empty list deletes them (ADR-0080).
	Comments []Comment `json:"comments"`
	Hidden   bool      `json:"hidden,omitempty"`
	// Reset, on a save, restores the placeholders of the slide to what its layout says: position and
	// size, fill and outline, text body settings and the character and paragraph formatting set on
	// them (ADR-0080). The text stays. It is never read: a slide read from a file has it false.
	Reset bool `json:"reset,omitempty"`
	// DuplicateOf, on a new slide, names the slide it is a copy of: the copy starts from the part of
	// the original (transition, animations, unknown XML) and the shapes below are applied on top.
	DuplicateOf string     `json:"duplicateOf,omitempty"`
	Info        *SlideInfo `json:"info,omitempty"` // read-only
}

// SlideInfo says what the file has that the editor keeps but does not write: the transition and the
// build steps are read to be shown and played, and the XML of p:transition and p:timing is never
// touched by a save.
type SlideInfo struct {
	Transition *Transition `json:"transition,omitempty"`
	Animations bool        `json:"animations,omitempty"` // the slide has p:timing
	Builds     []Build     `json:"builds,omitempty"`     // the main sequence, in order
}

// Transition kinds (Transition.Type); anything else the file uses is "other" (see Transition.Effect).
const (
	TransFade    = "fade"
	TransPush    = "push"
	TransWipe    = "wipe"
	TransSplit   = "split"
	TransCover   = "cover"
	TransUncover = "uncover"
	TransZoom    = "zoom"
	TransCut     = "cut"
	TransOther   = "other"
)

// Transition is the slide transition, simplified. Read-only.
type Transition struct {
	Type string `json:"type"`
	// Effect is the element name the file uses (fade, randomBar, vortex...), for "other" and for the
	// ones that Type merges.
	Effect string `json:"effect,omitempty"`
	// Dir is the direction as in the file: l r u d lu ru ld rd for push, wipe, cover and uncover; in
	// or out for split and zoom. Defaults of the format are applied.
	Dir    string `json:"dir,omitempty"`
	Orient string `json:"orient,omitempty"` // split: horz or vert
	// DurationMs is p14:dur, or what the speed (slow, med, fast) stands for.
	DurationMs     int  `json:"durationMs"`
	AdvanceOnClick bool `json:"advanceOnClick"`
	// AdvanceAfterMs is the automatic advance time (advTm), absent when the slide waits for a click.
	AdvanceAfterMs *int `json:"advanceAfterMs,omitempty"`
}

// Build effect kinds, triggers and effects.
const (
	BuildEntrance = "entr"
	BuildExit     = "exit"
	BuildEmphasis = "emph"
	BuildPath     = "path"

	TriggerClick = "click"
	TriggerWith  = "with"
	TriggerAfter = "after"

	EffectAppear = "appear"
	EffectFade   = "fade"
	EffectFly    = "fly"
	EffectZoom   = "zoom"
	EffectWipe   = "wipe"
	EffectOther  = "other"
)

// Build is one animation step of the main sequence of a slide: an effect on a shape or on a range of
// its paragraphs. Read-only.
type Build struct {
	ShapeID    int    `json:"shapeId"`
	Effect     string `json:"effect"`        // appear, fade, fly, zoom, wipe, other
	Kind       string `json:"kind"`          // entr, exit, emph, path
	Trigger    string `json:"trigger"`       // click, with, after
	Dir        string `json:"dir,omitempty"` // fly and wipe: the side the effect starts from (l r u d)
	DelayMs    int    `json:"delayMs,omitempty"`
	DurationMs int    `json:"durationMs,omitempty"`
	Paragraph  bool   `json:"paragraph,omitempty"` // the target is a range of paragraphs of the shape
	ParaStart  *int   `json:"paraStart,omitempty"`
	ParaEnd    *int   `json:"paraEnd,omitempty"`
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
	KindMedia       = "media" // an embedded video or audio (ADR-0086)
	KindChart       = "chart" // a chart with its model and data table (ADR-0081)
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
	Geom     string     `json:"geom,omitempty"` // preset geometry name (any ST_ShapeType)
	Adj      []Adjust   `json:"adj,omitempty"`  // the adjust values of the preset (a:avLst)
	Fill     *Fill      `json:"fill,omitempty"`
	Line     *Line      `json:"line,omitempty"`
	Text     *TextBody  `json:"text,omitempty"`
	Picture  *Picture   `json:"picture,omitempty"`
	Table    *Table     `json:"table,omitempty"`
	Children []Shape    `json:"children,omitempty"`
	Opaque   *Opaque    `json:"opaque,omitempty"`
	Media    *Media     `json:"media,omitempty"`   // kind "media" (ADR-0086)
	Chart    *Chart     `json:"chart,omitempty"`   // kind "chart" (ADR-0081)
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

// Adjust is one a:gd of the a:avLst of a preset. Val is set when the formula is "val N" (the usual
// case); any other formula is kept in Fmla.
type Adjust struct {
	Name string `json:"name"`
	Val  *int64 `json:"val,omitempty"`
	Fmla string `json:"fmla,omitempty"`
}

// Color is an RGB value ("#RRGGBB") and, when the file used a theme color, its name. When both are
// set and Hex is what the name resolves to, the file keeps the theme color on save. Alpha is the
// opacity in thousandths of a percent (100000 opaque, 0 transparent), nil when the file has none.
type Color struct {
	Hex    string `json:"hex,omitempty"`
	Scheme string `json:"scheme,omitempty"`
	Alpha  *int   `json:"alpha,omitempty"`
}

// Fill is a fill: "none", "solid", "gradient", or "other" (picture, pattern, group fill, and the
// gradients the model cannot carry: kept, not editable).
type Fill struct {
	Type     string    `json:"type"`
	Color    *Color    `json:"color,omitempty"`
	Gradient *Gradient `json:"gradient,omitempty"`
}

// Gradient kinds.
const (
	GradLinear = "linear"
	GradRadial = "radial" // path="circle"
	GradRect   = "rect"
	GradShape  = "shape"
)

// Gradient is a gradient fill. Angle is for the linear kind, in 60000ths of a degree clockwise from
// the x axis. Focus (a:fillToRect, thousandths of a percent) is for the others; absent it is the
// center. Stops are at Pos in thousandths of a percent, in the order of the file.
type Gradient struct {
	Kind         string         `json:"kind"`
	Angle        int64          `json:"angle,omitempty"`
	Scaled       *bool          `json:"scaled,omitempty"`
	RotWithShape *bool          `json:"rotWithShape,omitempty"`
	Focus        *Crop          `json:"focus,omitempty"`
	Stops        []GradientStop `json:"stops"`
}

// GradientStop is a color stop.
type GradientStop struct {
	Pos   int    `json:"pos"`
	Color *Color `json:"color"`
}

// Line is an outline. Its opacity is Color.Alpha. Head and Tail are the line end types (none,
// triangle, stealth, diamond, oval, arrow) with their width and length (sm, med, lg).
type Line struct {
	None    bool   `json:"none,omitempty"`
	Color   *Color `json:"color,omitempty"`
	Width   int64  `json:"width,omitempty"` // EMU
	Dash    string `json:"dash,omitempty"`  // prstDash value
	Cap     string `json:"cap,omitempty"`   // flat, rnd, sq
	Join    string `json:"join,omitempty"`  // round, bevel, miter
	Head    string `json:"head,omitempty"`
	HeadW   string `json:"headW,omitempty"`
	HeadLen string `json:"headLen,omitempty"`
	Tail    string `json:"tail,omitempty"`
	TailW   string `json:"tailW,omitempty"`
	TailLen string `json:"tailLen,omitempty"`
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
	// LineSpacing (a:lnSpc), SpaceBefore (a:spcBef) and SpaceAfter (a:spcAft); nil is inherited.
	LineSpacing *Spacing `json:"lineSpacing,omitempty"`
	SpaceBefore *Spacing `json:"spaceBefore,omitempty"`
	SpaceAfter  *Spacing `json:"spaceAfter,omitempty"`
}

// Spacing is a paragraph spacing: Pct in thousandths of a percent of the line (100000 is single
// spacing; spcPct) or Pts in hundredths of a point (spcPts). Exactly one is set.
type Spacing struct {
	Pct *int `json:"pct,omitempty"`
	Pts *int `json:"pts,omitempty"`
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
	RID  string `json:"rId,omitempty"`
	Alt  string `json:"alt,omitempty"`
	Crop *Crop  `json:"crop,omitempty"` // thousandths of a percent; nil or all zero: no crop
	// Media, on a picture the file has, replaces its image and keeps the geometry (change picture); on
	// a new picture it is the image. It is never read.
	Media *NewMedia `json:"media,omitempty"`
}

// Media kinds, start modes and bounds (ADR-0086).
const (
	MediaVideo = "video"
	MediaAudio = "audio"

	StartClick = "click" // the media plays when the shape is clicked (or on the click that calls it)
	StartAuto  = "auto"  // it plays as the slide comes in

	// DefaultVolume is the volume (thousandths of a percent) of a media the file gives none to
	// (the default of p:cMediaNode).
	DefaultVolume = 50000
	MaxVolume     = 100000
)

// Media is an embedded video or audio, a p:pic with a:videoFile or a:audioFile. ReadMedia(slide,
// rId) returns the bytes of RID (the media file), PosterRID (the preview image) and EmbedRID. A
// p:pic that refers to a linked file (TargetMode External), to a missing part or that is not made
// like this stays an opaque shape. Everything but Alt, Playback and New is read-only: Trim, the
// fade and the bookmarks of the file are kept as they are on a save.
type Media struct {
	Kind        string        `json:"kind"`                  // video or audio
	RID         string        `json:"rId,omitempty"`         // r:link of a:videoFile / a:audioFile
	EmbedRID    string        `json:"embedRId,omitempty"`    // r:embed of p14:media (same part as RID)
	PosterRID   string        `json:"posterRId,omitempty"`   // the preview image (blip)
	ContentType string        `json:"contentType,omitempty"` // of the media part
	Name        string        `json:"name,omitempty"`        // file name of the part
	Size        int64         `json:"size,omitempty"`        // bytes of the part
	Alt         string        `json:"alt,omitempty"`         // cNvPr descr
	Trim        *MediaTrim    `json:"trim,omitempty"`        // p14:trim, ms; read-only, honoured by the player
	Playback    MediaPlayback `json:"playback"`
	// New, on a shape the file does not have, is the file to embed (the shape id and geometry are the
	// shape's). A shape whose New is nil and whose relationships the slide still has (an undo of a
	// deletion) takes them over again. It is never read.
	New *NewMediaFile `json:"new,omitempty"`
}

// MediaTrim is p14:trim: the media plays from StartMs to EndMs (0 EndMs: to the end).
type MediaTrim struct {
	StartMs int64 `json:"startMs"`
	EndMs   int64 `json:"endMs,omitempty"`
}

// MediaPlayback is what the p:video or p:audio node of the slide timing says about a media: how it
// starts, whether it loops, its volume and whether it is muted.
type MediaPlayback struct {
	Start string `json:"start"` // click or auto; "" on a write keeps what the file has (click for a new one)
	Loop  bool   `json:"loop,omitempty"`
	// Volume is in thousandths of a percent (100000 full), always set when read. On a write nil keeps
	// the file's volume (full, 100000, for a new media).
	Volume *int `json:"volume,omitempty"`
	Muted  bool `json:"muted,omitempty"`
}

// NewMediaFile is a media file to embed in the package: mp4 and m4v for video; mp3, m4a and wav for
// audio. The type is taken from the extension of Name and the first bytes of Data, never from
// ContentType (which only names the extension when Name has none).
type NewMediaFile struct {
	Name        string    `json:"name,omitempty"`
	ContentType string    `json:"contentType,omitempty"`
	Data        string    `json:"data"`             // base64
	Poster      *NewMedia `json:"poster,omitempty"` // the preview image (png, jpeg, gif); a plain one when absent
}

// Crop is a:srcRect (and, for a gradient, a:fillToRect).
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
	// Fill and Borders are a:tcPr. A merge (GridSpan, RowSpan) is written as the spans on the first
	// cell and hMerge/vMerge on the cells it covers, which keep an empty text.
	Fill    *Fill        `json:"fill,omitempty"`
	Borders *CellBorders `json:"borders,omitempty"`
}

// CellBorders are the outlines of a cell: left, right, top, bottom and the two diagonals.
type CellBorders struct {
	L      *Line `json:"l,omitempty"`
	R      *Line `json:"r,omitempty"`
	T      *Line `json:"t,omitempty"`
	B      *Line `json:"b,omitempty"`
	TlToBr *Line `json:"tlToBr,omitempty"`
	BlToTr *Line `json:"blToTr,omitempty"`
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
	// LineSpacing, SpaceBefore and SpaceAfter are what the level inherits (a:lnSpc, a:spcBef, a:spcAft
	// of the master text styles, the placeholders and the list style of the shape).
	LineSpacing *Spacing `json:"lineSpacing,omitempty"`
	SpaceBefore *Spacing `json:"spaceBefore,omitempty"`
	SpaceAfter  *Spacing `json:"spaceAfter,omitempty"`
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
