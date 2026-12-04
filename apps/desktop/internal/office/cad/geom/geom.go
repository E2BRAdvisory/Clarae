// Package geom is the 2D geometry of the technical-drawing engine (ADR-0078 §3): points, boxes,
// affine transforms, arcs with their bulge form, ellipses, NURBS evaluation, intersections,
// distances and offsets. Everything is float64 with explicit tolerances; there is no state.
package geom

import "math"

// Eps is the absolute tolerance of the intersection and containment tests, in drawing units.
const Eps = 1e-9

// AngEps is the tolerance on angles, in radians.
const AngEps = 1e-9

// Pt is a point or a vector.
type Pt struct{ X, Y float64 }

// Add returns p+q.
func (p Pt) Add(q Pt) Pt { return Pt{p.X + q.X, p.Y + q.Y} }

// Sub returns p-q.
func (p Pt) Sub(q Pt) Pt { return Pt{p.X - q.X, p.Y - q.Y} }

// Mul scales p by k.
func (p Pt) Mul(k float64) Pt { return Pt{p.X * k, p.Y * k} }

// Dot is the scalar product.
func (p Pt) Dot(q Pt) float64 { return p.X*q.X + p.Y*q.Y }

// Cross is the z of the vector product.
func (p Pt) Cross(q Pt) float64 { return p.X*q.Y - p.Y*q.X }

// Len is the length of the vector.
func (p Pt) Len() float64 { return math.Hypot(p.X, p.Y) }

// Dist is the distance between p and q.
func (p Pt) Dist(q Pt) float64 { return math.Hypot(p.X-q.X, p.Y-q.Y) }

// Angle is the direction of the vector from the x axis, in (-pi, pi].
func (p Pt) Angle() float64 { return math.Atan2(p.Y, p.X) }

// Mid is the midpoint of p and q.
func (p Pt) Mid(q Pt) Pt { return Pt{(p.X + q.X) / 2, (p.Y + q.Y) / 2} }

// Unit is the vector of length 1 in the same direction (zero stays zero).
func (p Pt) Unit() Pt {
	l := p.Len()
	if l == 0 {
		return Pt{}
	}
	return Pt{p.X / l, p.Y / l}
}

// Polar is the point at distance r from c in direction a.
func Polar(c Pt, r, a float64) Pt { return Pt{c.X + r*math.Cos(a), c.Y + r*math.Sin(a)} }

// NormAngle maps a to [0, 2*pi).
func NormAngle(a float64) float64 {
	if math.IsNaN(a) || math.IsInf(a, 0) {
		return 0
	}
	a = math.Mod(a, 2*math.Pi)
	if a < 0 {
		a += 2 * math.Pi
	}
	if a >= 2*math.Pi {
		a = 0
	}
	return a
}

// Rad converts degrees to radians.
func Rad(deg float64) float64 { return deg * math.Pi / 180 }

// Deg converts radians to degrees.
func Deg(rad float64) float64 { return rad * 180 / math.Pi }

// BBox is an axis-aligned box. The zero value is NOT empty: use EmptyBox.
type BBox struct{ MinX, MinY, MaxX, MaxY float64 }

// EmptyBox is the box that contains nothing and extends to whatever is added to it.
func EmptyBox() BBox {
	return BBox{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
}

// BoxOf is the box of the given points.
func BoxOf(pts ...Pt) BBox {
	b := EmptyBox()
	for _, p := range pts {
		b.Add(p)
	}
	return b
}

// Empty reports whether the box contains no point.
func (b BBox) Empty() bool { return b.MinX > b.MaxX || b.MinY > b.MaxY }

// Add extends the box to contain p.
func (b *BBox) Add(p Pt) {
	b.MinX = math.Min(b.MinX, p.X)
	b.MinY = math.Min(b.MinY, p.Y)
	b.MaxX = math.Max(b.MaxX, p.X)
	b.MaxY = math.Max(b.MaxY, p.Y)
}

// Union is the smallest box that contains both.
func (b BBox) Union(o BBox) BBox {
	if o.Empty() {
		return b
	}
	if b.Empty() {
		return o
	}
	return BBox{math.Min(b.MinX, o.MinX), math.Min(b.MinY, o.MinY), math.Max(b.MaxX, o.MaxX), math.Max(b.MaxY, o.MaxY)}
}

// Intersects reports whether the boxes share a point.
func (b BBox) Intersects(o BBox) bool {
	if b.Empty() || o.Empty() {
		return false
	}
	return b.MinX <= o.MaxX && o.MinX <= b.MaxX && b.MinY <= o.MaxY && o.MinY <= b.MaxY
}

// ContainsBox reports whether o is entirely inside b.
func (b BBox) ContainsBox(o BBox) bool {
	if b.Empty() || o.Empty() {
		return false
	}
	return b.MinX <= o.MinX && o.MaxX <= b.MaxX && b.MinY <= o.MinY && o.MaxY <= b.MaxY
}

// ContainsPt reports whether p is inside the box.
func (b BBox) ContainsPt(p Pt) bool {
	return p.X >= b.MinX && p.X <= b.MaxX && p.Y >= b.MinY && p.Y <= b.MaxY
}

// Expand grows the box by d on every side.
func (b BBox) Expand(d float64) BBox {
	if b.Empty() {
		return b
	}
	return BBox{b.MinX - d, b.MinY - d, b.MaxX + d, b.MaxY + d}
}

// Width is the extent along x (0 for an empty box).
func (b BBox) Width() float64 {
	if b.Empty() {
		return 0
	}
	return b.MaxX - b.MinX
}

// Height is the extent along y (0 for an empty box).
func (b BBox) Height() float64 {
	if b.Empty() {
		return 0
	}
	return b.MaxY - b.MinY
}

// Center is the middle of the box.
func (b BBox) Center() Pt { return Pt{(b.MinX + b.MaxX) / 2, (b.MinY + b.MaxY) / 2} }

// Finite reports whether every edge is a finite number.
func (b BBox) Finite() bool {
	return !b.Empty() && !math.IsInf(b.MinX, 0) && !math.IsInf(b.MaxX, 0) && !math.IsInf(b.MinY, 0) && !math.IsInf(b.MaxY, 0) &&
		!math.IsNaN(b.MinX) && !math.IsNaN(b.MaxX) && !math.IsNaN(b.MinY) && !math.IsNaN(b.MaxY)
}

// Corners returns the four corners, counter-clockwise from the lower left.
func (b BBox) Corners() [4]Pt {
	return [4]Pt{{b.MinX, b.MinY}, {b.MaxX, b.MinY}, {b.MaxX, b.MaxY}, {b.MinX, b.MaxY}}
}

// Affine is the transform x' = A*x + C*y + E, y' = B*x + D*y + F.
type Affine struct{ A, B, C, D, E, F float64 }

// Identity is the transform that changes nothing.
var Identity = Affine{1, 0, 0, 1, 0, 0}

// Translate moves by (dx, dy).
func Translate(dx, dy float64) Affine { return Affine{1, 0, 0, 1, dx, dy} }

// Rotate turns by angle (radians, counter-clockwise) about c.
func Rotate(angle float64, c Pt) Affine {
	co, si := math.Cos(angle), math.Sin(angle)
	return Affine{co, si, -si, co, c.X - co*c.X + si*c.Y, c.Y - si*c.X - co*c.Y}
}

// ScaleAbout scales by (sx, sy) about c.
func ScaleAbout(sx, sy float64, c Pt) Affine {
	return Affine{sx, 0, 0, sy, c.X - sx*c.X, c.Y - sy*c.Y}
}

// Then returns the transform that applies a and then b.
func (a Affine) Then(b Affine) Affine {
	return Affine{
		A: b.A*a.A + b.C*a.B, B: b.B*a.A + b.D*a.B,
		C: b.A*a.C + b.C*a.D, D: b.B*a.C + b.D*a.D,
		E: b.A*a.E + b.C*a.F + b.E, F: b.B*a.E + b.D*a.F + b.F,
	}
}

// Apply transforms a point.
func (a Affine) Apply(p Pt) Pt { return Pt{a.A*p.X + a.C*p.Y + a.E, a.B*p.X + a.D*p.Y + a.F} }

// ApplyVec transforms a vector (no translation).
func (a Affine) ApplyVec(p Pt) Pt { return Pt{a.A*p.X + a.C*p.Y, a.B*p.X + a.D*p.Y} }

// Det is the determinant of the linear part; negative means the transform mirrors.
func (a Affine) Det() float64 { return a.A*a.D - a.B*a.C }

// IsIdentity reports whether the transform changes nothing.
func (a Affine) IsIdentity() bool { return a == Identity }

// IsSimilarity reports whether the transform keeps angles (rotation, uniform scale, translation,
// optionally a mirror): circles stay circles and arcs stay arcs.
func (a Affine) IsSimilarity() bool {
	l1 := a.A*a.A + a.B*a.B
	l2 := a.C*a.C + a.D*a.D
	if l1 == 0 || l2 == 0 {
		return false
	}
	return math.Abs(l1-l2) <= 1e-9*math.Max(l1, l2) && math.Abs(a.A*a.C+a.B*a.D) <= 1e-9*math.Max(l1, l2)
}

// ScaleFactor is the length factor of a similarity.
func (a Affine) ScaleFactor() float64 { return math.Sqrt(math.Abs(a.Det())) }

// Angle is the rotation of the x axis under the transform.
func (a Affine) Angle() float64 { return math.Atan2(a.B, a.A) }

// BoxOfBox is the box of the four transformed corners of b.
func (a Affine) BoxOfBox(b BBox) BBox {
	if b.Empty() {
		return b
	}
	out := EmptyBox()
	for _, c := range b.Corners() {
		out.Add(a.Apply(c))
	}
	return out
}
