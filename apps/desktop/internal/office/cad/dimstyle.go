package cad

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"clarae/apps/desktop/internal/office/cad/dxf"
)

// dimStyle is the part of a DIMSTYLE the generator of the dimension blocks reads. A variable a style
// leaves out takes the value of the ISO-25 style (millimetres), not AutoCAD's imperial defaults: the
// editor's drawings are metric.
type dimStyle struct {
	name                                     string
	scale, asz, exo, exe, gap, txt, tsz, dle float64
	lfac, rnd                                float64
	dec, adec, zin, tad, tih, se1, se2       int
	dsep                                     string
	post                                     string
}

func defaultDimStyle(name string) dimStyle {
	return dimStyle{name: name, scale: 1, asz: 2.5, exo: 0.625, exe: 1.25, gap: 0.625, txt: 2.5, lfac: 1, dec: 2, adec: -1, tad: 1, dsep: "."}
}

// dimStyleFrom reads a DIMSTYLE record.
func dimStyleFrom(o *dxf.Object) dimStyle {
	s := defaultDimStyle(o.Str(2, "Standard"))
	f := func(code int, p *float64, min float64) {
		if v, ok := o.Get(code); ok {
			if x := dxf.ParseFloat(v, *p); x >= min && x <= 1e9 {
				*p = x
			}
		}
	}
	f(40, &s.scale, 1e-9)
	f(41, &s.asz, 0)
	f(42, &s.exo, 0)
	f(44, &s.exe, 0)
	f(147, &s.gap, 0)
	f(140, &s.txt, 1e-9)
	f(142, &s.tsz, 0)
	f(46, &s.dle, 0)
	f(144, &s.lfac, -1e9)
	f(45, &s.rnd, 0)
	n := func(code int, p *int, lo, hi int) {
		if v, ok := o.Get(code); ok {
			if x := dxf.ParseInt(v, *p); x >= lo && x <= hi {
				*p = x
			}
		}
	}
	n(271, &s.dec, 0, 16)
	n(179, &s.adec, -1, 8)
	n(78, &s.zin, 0, 15)
	n(77, &s.tad, 0, 4)
	n(73, &s.tih, 0, 1)
	n(75, &s.se1, 0, 1)
	n(76, &s.se2, 0, 1)
	if s.lfac == 0 {
		s.lfac = 1
	}
	if v, ok := o.Get(278); ok {
		if c := dxf.ParseInt(v, 46); c > 0 && c < 128 {
			s.dsep = string(rune(c))
		}
	}
	s.post = dxf.DecodeText(o.Str(3, ""))
	return s
}

// dimStyleNamed finds a style by name (the default style when the file has none of that name).
func (d *Drawing) dimStyleNamed(name string) dimStyle {
	if o, ok := d.dimStyles[strings.ToUpper(name)]; ok {
		return dimStyleFrom(o)
	}
	return defaultDimStyle(name)
}

func (d *Drawing) dimStyleInfos() []DimStyleInfo {
	out := []DimStyleInfo{}
	for _, n := range d.dimNames {
		s := d.dimStyleNamed(n)
		out = append(out, DimStyleInfo{Name: n, Current: strings.EqualFold(n, d.dimCur), Scale: s.scale, TextH: s.txt, Arrow: s.asz, Decimal: s.dec})
	}
	return out
}

// format writes a measurement the way the style says: DIMLFAC and DIMRND applied, DIMDEC decimals,
// DIMZIN's suppression of leading (4) and trailing (8) zeros, DIMDSEP, and DIMPOST around it ("<>" in
// DIMPOST stands for the number; without it DIMPOST is a suffix).
func (s *dimStyle) format(v float64) string {
	v *= s.lfac
	if s.rnd > 0 {
		v = math.Round(v/s.rnd) * s.rnd
	}
	return s.withPost(s.number(v, s.dec))
}

func (s *dimStyle) number(v float64, dec int) string {
	txt := strconv.FormatFloat(v, 'f', dec, 64)
	if strings.Contains(txt, ".") && s.zin&8 != 0 {
		txt = strings.TrimRight(strings.TrimRight(txt, "0"), ".")
	}
	if s.zin&4 != 0 {
		switch {
		case strings.HasPrefix(txt, "0."):
			txt = txt[1:]
		case strings.HasPrefix(txt, "-0."):
			txt = "-" + txt[2:]
		}
	}
	if txt == "-0" || txt == "" {
		txt = "0"
	}
	if s.dsep != "." {
		txt = strings.Replace(txt, ".", s.dsep, 1)
	}
	return txt
}

func (s *dimStyle) withPost(num string) string {
	switch {
	case s.post == "":
		return num
	case strings.Contains(s.post, "<>"):
		return strings.Replace(s.post, "<>", num, 1)
	}
	return num + s.post
}

// angle formats an angle given in radians, in decimal degrees with DIMADEC decimals (DIMDEC when
// DIMADEC is -1).
func (s *dimStyle) angle(rad float64) string {
	dec := s.adec
	if dec < 0 {
		dec = s.dec
	}
	return s.number(rad*180/math.Pi, dec) + "°"
}

// textWidth is the width the generator assumes for a text: the engine has no font metrics (see textBox).
func textWidth(s string, h float64) float64 { return float64(utf8.RuneCountInString(s)) * h * 0.6 }
