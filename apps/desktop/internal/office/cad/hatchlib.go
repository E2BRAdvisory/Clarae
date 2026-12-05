package cad

import (
	"fmt"
	"math"
	"strings"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
)

// A hatch pattern is a set of families of parallel lines: the angle of the lines, an origin one of
// them passes through, the offset between successive lines (dx along the line, dy across it) and the
// dashes (positive: a stroke, negative: a gap, 0: a dot). The patterns here are the editor's own, drawn
// from the description of the pattern line in the DXF Reference; their unit is one drawing unit, the
// scale of the hatch multiplies it.
type patDef struct {
	angle, x0, y0, dx, dy float64
	dashes                []float64
}

// hatchLibrary maps the pattern names to their definition at scale 1 and angle 0.
var hatchLibrary = map[string][]patDef{
	"LINES45":    {{angle: 45, dy: 1}},
	"LINES135":   {{angle: 135, dy: 1}},
	"HORIZONTAL": {{angle: 0, dy: 1}},
	"VERTICAL":   {{angle: 90, dy: 1}},
	"CROSS":      {{angle: 0, dy: 1}, {angle: 90, dy: 1}},
	"CROSS45":    {{angle: 45, dy: 1}, {angle: 135, dy: 1}},
	"DOTS":       {{angle: 0, dy: 1, dashes: []float64{0, -1}}},
	// courses of bricks 1 high and 2 long: a line for each course and the joints, staggered
	"BRICKS": {{angle: 0, dy: 1}, {angle: 90, dy: 2, dashes: []float64{1, -1}}, {angle: 90, x0: 1, y0: 1, dy: 2, dashes: []float64{1, -1}}},
	// the 45 degree lines at 3.175, the spacing of the ANSI31 pattern
	"ANSI31": {{angle: 45, dy: 3.175}},
}

// hatchPatternNames are the names of Info.HatchPatterns, in the order the interface lists them.
var hatchPatternNames = []string{"SOLID", "LINES45", "LINES135", "HORIZONTAL", "VERTICAL", "CROSS", "CROSS45", "DOTS", "BRICKS", "ANSI31"}

// patternLines instantiates a pattern: the angle of the lines is turned by angle (degrees), the sizes
// are multiplied by scale. The numbers are what a HATCH stores (53, 43/44, 45/46, 79/49).
func patternLines(name string, scale, angle float64) ([]patDef, bool) {
	def, ok := hatchLibrary[strings.ToUpper(name)]
	if !ok {
		return nil, false
	}
	rot := geom.Rotate(geom.Rad(angle), geom.Pt{})
	out := make([]patDef, len(def))
	for i, l := range def {
		o := rot.Apply(geom.Pt{X: l.x0 * scale, Y: l.y0 * scale})
		// 45/46 are the offset between lines as a vector in the world, so it is turned with the line
		off := geom.Rotate(geom.Rad(l.angle+angle), geom.Pt{}).Apply(geom.Pt{X: l.dx * scale, Y: l.dy * scale})
		out[i] = patDef{angle: math.Mod(l.angle+angle, 360), x0: o.X, y0: o.Y, dx: off.X, dy: off.Y}
		if out[i].angle < 0 {
			out[i].angle += 360
		}
		for _, v := range l.dashes {
			out[i].dashes = append(out[i].dashes, v*scale)
		}
	}
	return out, true
}

// patternPairs are the pairs of a HATCH from 52 (the pattern angle) to the last pattern line.
func patternPairs(lines []patDef, scale, angle float64) []dxf.Pair {
	ps := []dxf.Pair{fp(52, angle), fp(41, scale), {Code: 77, Value: "0"}, {Code: 78, Value: fmt.Sprint(len(lines))}}
	for _, l := range lines {
		ps = append(ps, fp(53, l.angle), fp(43, l.x0), fp(44, l.y0), fp(45, l.dx), fp(46, l.dy), dxf.Pair{Code: 79, Value: fmt.Sprint(len(l.dashes))})
		for _, v := range l.dashes {
			ps = append(ps, fp(49, v))
		}
	}
	return ps
}
