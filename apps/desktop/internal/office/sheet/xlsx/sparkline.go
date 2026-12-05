package xlsx

import (
	"bytes"
	"encoding/xml"
	"strconv"
	"strings"
)

// Sparklines (MS-XLSX, x14:sparklineGroups in the extension list of a sheet) are read, never written:
// they are shown, and moved with their cells by the structural commands (rewriteExt).

// MaxSparklines caps the sparklines the editor reports for a sheet (ADR-0081 section 10).
const MaxSparklines = 10_000

// SparkColor is a color of a sparkline group: an RGB value, or a theme color with a tint.
type SparkColor struct {
	RGB   string  `json:"rgb,omitempty"` // "#rrggbb"
	Theme *int    `json:"theme,omitempty"`
	Tint  float64 `json:"tint,omitempty"`
	Auto  bool    `json:"auto,omitempty"`
}

// Sparkline is one sparkline: the data range and the cell it is drawn in.
type Sparkline struct {
	F   string `json:"f"` // the data, as the file writes it ("Sheet1!A1:E1")
	Row int    `json:"row"`
	Col int    `json:"col"`
}

// SparklineGroup is a group of sparklines that share a style.
type SparklineGroup struct {
	Type          string  `json:"type"`                // line, column, stacked (win/loss)
	EmptyCellsAs  string  `json:"displayEmptyCellsAs"` // gap, zero, span
	Markers       bool    `json:"markers,omitempty"`
	High          bool    `json:"high,omitempty"`
	Low           bool    `json:"low,omitempty"`
	First         bool    `json:"first,omitempty"`
	Last          bool    `json:"last,omitempty"`
	Negative      bool    `json:"negative,omitempty"`
	DisplayXAxis  bool    `json:"displayXAxis,omitempty"`
	DisplayHidden bool    `json:"displayHidden,omitempty"`
	RightToLeft   bool    `json:"rightToLeft,omitempty"`
	DateAxis      bool    `json:"dateAxis,omitempty"`
	LineWeight    float64 `json:"lineWeight"`
	// MinAxis and MaxAxis are "individual" (each sparkline its own), "group" or "custom" (ManualMin,
	// ManualMax).
	MinAxis       string      `json:"minAxis"`
	MaxAxis       string      `json:"maxAxis"`
	ManualMin     *float64    `json:"manualMin,omitempty"`
	ManualMax     *float64    `json:"manualMax,omitempty"`
	ColorSeries   *SparkColor `json:"colorSeries,omitempty"`
	ColorNegative *SparkColor `json:"colorNegative,omitempty"`
	ColorAxis     *SparkColor `json:"colorAxis,omitempty"`
	ColorMarkers  *SparkColor `json:"colorMarkers,omitempty"`
	ColorFirst    *SparkColor `json:"colorFirst,omitempty"`
	ColorLast     *SparkColor `json:"colorLast,omitempty"`
	ColorHigh     *SparkColor `json:"colorHigh,omitempty"`
	ColorLow      *SparkColor `json:"colorLow,omitempty"`
	Sparklines    []Sparkline `json:"sparklines"`
}

func sparkColor(a []xml.Attr) *SparkColor {
	c := &SparkColor{Auto: attrBool(a, "auto")}
	if v, ok := attr(a, "rgb"); ok {
		v = strings.TrimPrefix(strings.TrimSpace(v), "#")
		if len(v) == 8 {
			v = v[2:] // ARGB
		}
		if len(v) == 6 {
			c.RGB = "#" + strings.ToLower(v)
		}
	}
	if _, ok := attr(a, "theme"); ok {
		t := attrInt(a, "theme", 0)
		c.Theme = &t
	}
	c.Tint = attrFloat(a, "tint")
	return c
}

// SparklineGroups reads the sparkline groups of the sheet; the second result is how many sparklines
// were left out by MaxSparklines.
func (s *Sheet) SparklineGroups() (groups []SparklineGroup, skipped int) {
	ext := s.rawFirst("extLst")
	if len(ext) == 0 || !bytes.Contains(ext, []byte("sparklineGroup")) {
		return nil, 0
	}
	dec := xml.NewDecoder(bytes.NewReader(ext))
	var cur *SparklineGroup
	var item *Sparkline
	field := ""
	total := 0
	for {
		tok, err := dec.RawToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "sparklineGroup":
				g := SparklineGroup{Type: "line", EmptyCellsAs: "zero", LineWeight: 0.75, MinAxis: "individual", MaxAxis: "individual"}
				if v, ok := attr(t.Attr, "type"); ok && (v == "column" || v == "stacked") {
					g.Type = v
				}
				if v, ok := attr(t.Attr, "displayEmptyCellsAs"); ok && (v == "gap" || v == "span" || v == "zero") {
					g.EmptyCellsAs = v
				}
				if _, ok := attr(t.Attr, "lineWeight"); ok {
					g.LineWeight = attrFloat(t.Attr, "lineWeight")
				}
				g.Markers, g.High, g.Low = attrBool(t.Attr, "markers"), attrBool(t.Attr, "high"), attrBool(t.Attr, "low")
				g.First, g.Last, g.Negative = attrBool(t.Attr, "first"), attrBool(t.Attr, "last"), attrBool(t.Attr, "negative")
				g.DisplayXAxis, g.DisplayHidden = attrBool(t.Attr, "displayXAxis"), attrBool(t.Attr, "displayHidden")
				g.RightToLeft, g.DateAxis = attrBool(t.Attr, "rightToLeft"), attrBool(t.Attr, "dateAxis")
				for _, k := range []struct {
					name string
					dst  *string
				}{{"minAxisType", &g.MinAxis}, {"maxAxisType", &g.MaxAxis}} {
					if v, ok := attr(t.Attr, k.name); ok && (v == "individual" || v == "group" || v == "custom") {
						*k.dst = v
					}
				}
				for _, k := range []struct {
					name string
					dst  **float64
				}{{"manualMin", &g.ManualMin}, {"manualMax", &g.ManualMax}} {
					if v, ok := attr(t.Attr, k.name); ok {
						if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && f == f {
							*k.dst = &f
						}
					}
				}
				groups = append(groups, g)
				cur = &groups[len(groups)-1]
			case "colorSeries", "colorNegative", "colorAxis", "colorMarkers", "colorFirst", "colorLast", "colorHigh", "colorLow":
				if cur == nil {
					break
				}
				c := sparkColor(t.Attr)
				switch t.Name.Local {
				case "colorSeries":
					cur.ColorSeries = c
				case "colorNegative":
					cur.ColorNegative = c
				case "colorAxis":
					cur.ColorAxis = c
				case "colorMarkers":
					cur.ColorMarkers = c
				case "colorFirst":
					cur.ColorFirst = c
				case "colorLast":
					cur.ColorLast = c
				case "colorHigh":
					cur.ColorHigh = c
				case "colorLow":
					cur.ColorLow = c
				}
			case "sparkline":
				if cur != nil {
					item = &Sparkline{Row: -1}
				}
			case "f", "sqref":
				if item != nil {
					field = t.Name.Local
				}
			}
		case xml.CharData:
			if item != nil && field != "" {
				switch field {
				case "f":
					item.F += string(t)
				case "sqref":
					if r, c, ok := ParseRef(strings.TrimSpace(string(t))); ok {
						item.Row, item.Col = r, c
					}
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "f", "sqref":
				field = ""
			case "sparkline":
				if item != nil && cur != nil && item.Row >= 0 {
					if total < MaxSparklines {
						item.F = strings.TrimSpace(item.F)
						cur.Sparklines = append(cur.Sparklines, *item)
						total++
					} else {
						skipped++
					}
				}
				item = nil
			case "sparklineGroup":
				cur = nil
			}
		}
	}
	return groups, skipped
}
