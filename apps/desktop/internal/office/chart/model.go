// Package chart reads, edits and writes chart parts (DrawingML charts, ECMA-376 Part 1 section 21.2:
// the c:chartSpace part) for the document engines (ADR-0081). It works on bytes and knows no
// workbook, deck or vault: the spreadsheet engine hands it the values its ranges resolve to and the
// deck engine will hand it the cache of the chart. Editing is a patch of the XML tree: only the
// modelled elements change and everything else (c:extLst, mc:AlternateContent, c:userShapes,
// c:externalData, style and colors parts, text and shape properties) is written back as it was
// (ADR-0074 section 8). A chart the model does not draw (radar, bubble, stock, surface, 3-D, chartex)
// is read for its title, type and data and is never rewritten by this package.
package chart

// Limits (ADR-0081 section 10). Beyond them the chart is kept and shown as a frame, never refused.
const (
	MaxSeries = 256
	MaxPoints = 100_000
	// MaxChartPoints is the budget of points of one chart, over all its series and sequences, whether
	// read from the cache or from the cells.
	MaxChartPoints   = 1_000_000
	MaxChartsPerPart = 500 // per sheet or slide, enforced by the callers
)

// Chart types of the model, as the interface names them (Patch.Type, Plot.Type of a read chart is the
// element family: bar, line, area, pie, doughnut, scatter, or another family name).
const (
	TypeColumn          = "column"
	TypeColumnStacked   = "columnStacked"
	TypeColumnPercent   = "columnPercent"
	TypeBar             = "bar"
	TypeBarStacked      = "barStacked"
	TypeBarPercent      = "barPercent"
	TypeLine            = "line"
	TypeLineMarkers     = "lineMarkers"
	TypeLineStacked     = "lineStacked"
	TypeArea            = "area"
	TypeAreaStacked     = "areaStacked"
	TypeAreaPercent     = "areaPercent"
	TypePie             = "pie"
	TypeDoughnut        = "doughnut"
	TypeScatter         = "scatter"
	TypeScatterLines    = "scatterLines"
	TypeScatterSmooth   = "scatterSmooth"
	TypeScatterNoMarker = "scatterLinesNoMarkers"
)

// Data is one sequence of data: the reference of the file (c:f, empty for literals) and its values.
// Num holds numbers (null for a blank point), Str the text of a text sequence. Values come from the
// cache of the file until the owner of the workbook resolves the reference.
type Data struct {
	F      string     `json:"f,omitempty"`
	Kind   string     `json:"kind,omitempty"` // "num" or "str"
	Num    []*float64 `json:"num,omitempty"`
	Str    []string   `json:"str,omitempty"`
	Fmt    string     `json:"fmt,omitempty"`    // format code of the numbers
	Levels int        `json:"levels,omitempty"` // more than 1: a multi-level category, Str is the innermost level
}

// Len is the number of points.
func (d *Data) Len() int {
	if d == nil {
		return 0
	}
	if d.Kind == "str" {
		return len(d.Str)
	}
	return len(d.Num)
}

// Series is one series of a plot.
type Series struct {
	Idx     int    `json:"idx"`
	Order   int    `json:"order"`
	Name    string `json:"name,omitempty"`
	NameRef string `json:"nameRef,omitempty"`
	Cat     *Data  `json:"cat,omitempty"`
	Val     *Data  `json:"val,omitempty"`
	XVal    *Data  `json:"xVal,omitempty"`
	YVal    *Data  `json:"yVal,omitempty"`
	Size    *Data  `json:"size,omitempty"` // bubble sizes
	// Color is "#rrggbb" when the series sets an RGB color; Scheme is the theme color name ("accent1")
	// when it sets one; both empty is the automatic color.
	Color  string `json:"color,omitempty"`
	Scheme string `json:"scheme,omitempty"`
	Marker string `json:"marker,omitempty"` // symbol name, "none" or ""
	Smooth bool   `json:"smooth,omitempty"`
	Labels bool   `json:"labels,omitempty"` // data labels show the value
	// Points holds the colors of single points (pie slices): "#rrggbb" by index, empty if automatic.
	Points []string `json:"points,omitempty"`
}

// Plot is one chart group of the plot area (c:barChart, c:lineChart...).
type Plot struct {
	// Type is the family: bar, line, area, pie, doughnut, scatter; others carry the element name
	// without "Chart" (radar, bubble, stock, surface, bar3D...) or the chartex layout id.
	Type     string   `json:"type"`
	Dir      string   `json:"dir,omitempty"`      // bar: "col" or "bar"
	Grouping string   `json:"grouping,omitempty"` // clustered, stacked, percentStacked, standard
	Overlap  *int     `json:"overlap,omitempty"`
	GapWidth *int     `json:"gapWidth,omitempty"`
	Hole     *int     `json:"hole,omitempty"`    // doughnut hole size in percent
	Vary     bool     `json:"vary,omitempty"`    // varyColors
	Markers  bool     `json:"markers,omitempty"` // line: markers shown
	Style    string   `json:"style,omitempty"`   // scatter: scatterStyle
	AxisIDs  []uint32 `json:"axisIds,omitempty"`
	Series   []Series `json:"series"`
}

// Axis is an axis of the plot area.
type Axis struct {
	ID        uint32   `json:"id"`
	Kind      string   `json:"kind"`          // cat, val, date, ser
	Pos       string   `json:"pos,omitempty"` // b, l, t, r
	Title     string   `json:"title,omitempty"`
	Deleted   bool     `json:"deleted,omitempty"`
	Min       *float64 `json:"min,omitempty"`
	Max       *float64 `json:"max,omitempty"`
	Reverse   bool     `json:"reverse,omitempty"` // orientation maxMin
	NumFmt    string   `json:"numFmt,omitempty"`
	Gridlines bool     `json:"gridlines,omitempty"`
	Log       bool     `json:"log,omitempty"`
	Cross     uint32   `json:"crossAx,omitempty"`
}

// Legend is the legend of a chart; a chart without one has a nil Legend.
type Legend struct {
	Pos     string `json:"pos"` // r, l, t, b, tr
	Overlay bool   `json:"overlay,omitempty"`
}

// Chart is the model of a chart part.
type Chart struct {
	Format       string  `json:"format"` // "c" (c:chartSpace) or "cx" (chartex)
	Title        string  `json:"title,omitempty"`
	AutoTitleDel bool    `json:"autoTitleDeleted,omitempty"`
	Plots        []Plot  `json:"plots"`
	Axes         []Axis  `json:"axes,omitempty"`
	Legend       *Legend `json:"legend,omitempty"`
	PlotVisOnly  bool    `json:"plotVisOnly"`
	DispBlanksAs string  `json:"dispBlanksAs,omitempty"` // gap, zero, span
	Rounded      bool    `json:"roundedCorners,omitempty"`
	// Kind is the type name the interface offers when the chart is one of the editable types (see the
	// Type constants), "combo" for several plots, "other" for the rest.
	Kind string `json:"kind"`
	// Drawn tells whether the interface draws the chart; Editable whether its type and data can be
	// changed (a combination or an undrawn type can be moved, resized and deleted, nothing else).
	Drawn    bool   `json:"drawn"`
	Editable bool   `json:"editable"`
	Reason   string `json:"reason,omitempty"` // why it is not editable or not drawn
	// Truncated is set when a limit cut the series or the points that are reported.
	Truncated bool `json:"truncated,omitempty"`
}

// Patch is a change of a chart. A nil or empty field changes nothing; Title, CatTitle, ValTitle and
// Legend set to a pointer to "" remove the element.
type Patch struct {
	Type         *string       `json:"type,omitempty"`
	Title        *string       `json:"title,omitempty"`
	CatTitle     *string       `json:"catTitle,omitempty"`
	ValTitle     *string       `json:"valTitle,omitempty"`
	Legend       *string       `json:"legend,omitempty"` // "" none, r, l, t, b, tr
	Series       *[]SeriesSpec `json:"series,omitempty"` // the new list of series, in order
	PlotVisOnly  *bool         `json:"plotVisOnly,omitempty"`
	DispBlanksAs *string       `json:"dispBlanksAs,omitempty"`
}

// SeriesSpec is a series of a patch or of a new chart. From is the index (Series.Idx) of the series
// of the chart that this one keeps the unmodelled parts of (nil for a new series); an empty string
// keeps what the series had.
type SeriesSpec struct {
	From    *int   `json:"from,omitempty"`
	Name    string `json:"name,omitempty"`
	NameRef string `json:"nameRef,omitempty"`
	Cat     string `json:"cat,omitempty"`
	Val     string `json:"val,omitempty"`
	XVal    string `json:"xVal,omitempty"`
	YVal    string `json:"yVal,omitempty"`
	Color   string `json:"color,omitempty"` // "#rrggbb"
	Smooth  *bool  `json:"smooth,omitempty"`
}

// Resolver gives the values of a reference (c:f) or false if it cannot be resolved (the cache of the
// file is then kept). num asks for numbers, otherwise text.
type Resolver func(ref string, num bool) (Data, bool)
