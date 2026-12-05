package pptx

import "math"

// reparent converts the transform of a shape that moves from the group oldParent to the container
// newParent (0 is the top level), when the model left it as it was read: such a transform is in the
// child space of the old group, and the new container needs it in its own. The groups between the two
// are applied from the inside out (offset, scale, flips, rotation); a move to a container that is not
// an ancestor of the old group is left to the model.
func (pc *patchCtx) reparent(n, o Shape, oldParent, newParent int) Shape {
	if o.Xfrm == nil || n.Xfrm == nil || !same(o.Xfrm, n.Xfrm) {
		return n
	}
	var chain []Transform
	cur := oldParent
	for steps := 0; cur != newParent; steps++ {
		g, ok := pc.allOrig[cur]
		if cur == 0 || !ok || g.Xfrm == nil || steps > maxGroupDepth+8 {
			return n
		}
		chain = append(chain, *g.Xfrm)
		cur = pc.parentOf[cur]
	}
	x := *n.Xfrm
	for _, g := range chain {
		x = mapOutOfGroup(g, x)
	}
	n.Xfrm = &x
	return n
}

// mapOutOfGroup maps a transform given in the child space of group g to the space g is in.
func mapOutOfGroup(g, c Transform) Transform {
	chX, chY, chCx, chCy := g.X, g.Y, g.Cx, g.Cy
	if g.ChX != nil && g.ChY != nil && g.ChCx != nil && g.ChCy != nil {
		chX, chY, chCx, chCy = *g.ChX, *g.ChY, *g.ChCx, *g.ChCy
	}
	sx, sy := 1.0, 1.0
	if chCx != 0 {
		sx = float64(g.Cx) / float64(chCx)
	}
	if chCy != 0 {
		sy = float64(g.Cy) / float64(chCy)
	}
	px := float64(g.X) + (float64(c.X)+float64(c.Cx)/2-float64(chX))*sx
	py := float64(g.Y) + (float64(c.Y)+float64(c.Cy)/2-float64(chY))*sy
	gcx, gcy := float64(g.X)+float64(g.Cx)/2, float64(g.Y)+float64(g.Cy)/2
	if g.FlipH {
		px = 2*gcx - px
	}
	if g.FlipV {
		py = 2*gcy - py
	}
	if g.Rot != 0 {
		th := float64(g.Rot) / 60000 * math.Pi / 180
		dx, dy := px-gcx, py-gcy
		px = gcx + dx*math.Cos(th) - dy*math.Sin(th)
		py = gcy + dx*math.Sin(th) + dy*math.Cos(th)
	}
	w, h := float64(c.Cx)*sx, float64(c.Cy)*sy
	out := c
	out.Cx, out.Cy = int64(math.Round(w)), int64(math.Round(h))
	out.X, out.Y = int64(math.Round(px-w/2)), int64(math.Round(py-h/2))
	out.FlipH, out.FlipV = c.FlipH != g.FlipH, c.FlipV != g.FlipV
	rot := c.Rot
	if g.FlipH != g.FlipV {
		rot = -rot
	}
	const turn = 21600000
	out.Rot = ((g.Rot+rot)%turn + turn) % turn
	return out
}
