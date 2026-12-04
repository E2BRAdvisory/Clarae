package cad

import "math"

// aciRGB is the AutoCAD Color Index table (256 entries, 0xRRGGBB). Index 0 (ByBlock) and 256
// (ByLayer) are not colors; 7 is white and is drawn black on a light background.
var aciRGB = buildACI()

func buildACI() [256]uint32 {
	var t [256]uint32
	base := [10]uint32{0x000000, 0xFF0000, 0xFFFF00, 0x00FF00, 0x00FFFF, 0x0000FF, 0xFF00FF, 0xFFFFFF, 0x808080, 0xC0C0C0}
	copy(t[:10], base[:])
	vals := [5]float64{1, 0.8, 0.6, 0.5, 0.3}
	for i := 10; i < 250; i++ {
		hue := float64((i-10)/10) * 15
		k := (i - 10) % 10
		v := vals[k/2]
		s := 1.0
		if k%2 == 1 {
			s = 0.5
		}
		t[i] = hsv(hue, s, v)
	}
	grey := [6]uint32{51, 91, 132, 173, 214, 255}
	for i, g := range grey {
		t[250+i] = g<<16 | g<<8 | g
	}
	return t
}

func hsv(h, s, v float64) uint32 {
	h = math.Mod(h, 360) / 60
	i := int(h)
	f := h - float64(i)
	p, q, t := v*(1-s), v*(1-s*f), v*(1-s*(1-f))
	var r, g, b float64
	switch i {
	case 0:
		r, g, b = v, t, p
	case 1:
		r, g, b = q, v, p
	case 2:
		r, g, b = p, v, t
	case 3:
		r, g, b = p, q, v
	case 4:
		r, g, b = t, p, v
	default:
		r, g, b = v, p, q
	}
	c := func(x float64) uint32 { return uint32(x*255 + 0.0001) }
	return c(r)<<16 | c(g)<<8 | c(b)
}

// ACIColor is the RGB of an AutoCAD color index (1..255); other values give white.
func ACIColor(i int) uint32 {
	if i < 1 || i > 255 {
		return 0xFFFFFF
	}
	return aciRGB[i]
}
