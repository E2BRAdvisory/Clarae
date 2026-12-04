package docx

import (
	"strconv"
)

// numberingSet is numbering.xml: which numIds exist and what each level of them looks like.
type numberingSet struct {
	root  *xnode // nil when the package has no numbering part
	nums  map[string]*xnode
	abs   map[string]*xnode
	dirty bool

	maxAbs, maxNum int
	bullet         string // numId of the bullet list this session created
	// pool holds the numIds of the ordered lists this session created. A list that carries no numId
	// is met again on every save: the k-th such list of a save reuses the k-th definition of the
	// pool, so that repeated saves do not pile up definitions. cursor is reset at the start of a save.
	pool   []string
	cursor int
}

func newNumberingSet(root *xnode) *numberingSet {
	ns := &numberingSet{root: root, nums: map[string]*xnode{}, abs: map[string]*xnode{}}
	if root == nil {
		return ns
	}
	for _, k := range root.Kids {
		switch {
		case k.is(nsW, "abstractNum"):
			if id, ok := k.wattr("abstractNumId"); ok {
				ns.abs[id] = k
				if v, err := strconv.Atoi(id); err == nil && v > ns.maxAbs {
					ns.maxAbs = v
				}
			}
		case k.is(nsW, "num"):
			if id, ok := k.wattr("numId"); ok {
				ns.nums[id] = k
				if v, err := strconv.Atoi(id); err == nil && v > ns.maxNum {
					ns.maxNum = v
				}
			}
		}
	}
	return ns
}

// level returns the number format ("decimal", "bullet"...) and the start value of a level of a list.
func (ns *numberingSet) level(numID string, ilvl int) (format string, start int, ok bool) {
	num := ns.nums[numID]
	if num == nil {
		return "", 0, false
	}
	abs := ns.abs[num.child(nsW, "abstractNumId").wval()]
	if abs == nil {
		return "", 0, false
	}
	want := strconv.Itoa(ilvl)
	var lvl *xnode
	for _, l := range abs.Kids {
		if l.is(nsW, "lvl") {
			if v, _ := l.wattr("ilvl"); v == want {
				lvl = l
				break
			}
		}
	}
	if lvl == nil {
		return "", 0, false
	}
	format = lvl.child(nsW, "numFmt").wval()
	start = 1
	if s := lvl.child(nsW, "start"); s != nil {
		if v, err := strconv.Atoi(s.wval()); err == nil {
			start = v
		}
	}
	for _, ov := range num.Kids {
		if ov.is(nsW, "lvlOverride") {
			if v, _ := ov.wattr("ilvl"); v != want {
				continue
			}
			if so := ov.child(nsW, "startOverride"); so != nil {
				if v, err := strconv.Atoi(so.wval()); err == nil {
					start = v
				}
			}
			if l2 := ov.child(nsW, "lvl"); l2 != nil {
				if f := l2.child(nsW, "numFmt").wval(); f != "" {
					format = f
				}
			}
		}
	}
	if format == "" {
		format = "decimal"
	}
	return format, start, true
}

func isBulletFormat(f string) bool { return f == "bullet" || f == "none" }

// create adds a list definition (nine levels) and returns its numId. An ordered list gets its own
// w:num so that it restarts at 1; bullets share one.
func (ns *numberingSet) create(ordered bool, b builder) string {
	if !ordered && ns.bullet != "" {
		return ns.bullet
	}
	if ordered {
		if ns.cursor < len(ns.pool) {
			id := ns.pool[ns.cursor]
			ns.cursor++
			return id
		}
	}
	ns.maxAbs++
	absID := strconv.Itoa(ns.maxAbs)
	abs := b.el("abstractNum", "abstractNumId", absID)
	abs.Kids = append(abs.Kids, b.el("multiLevelType", "val", "hybridMultilevel"))
	formats := []string{"decimal", "lowerLetter", "lowerRoman"}
	const bulletDot, bulletSquare = "\xe2\x80\xa2", "\xe2\x96\xaa"
	for i := 0; i < 9; i++ {
		format, text := "bullet", bulletDot
		switch {
		case ordered:
			format = formats[i%3]
			text = "%" + strconv.Itoa(i+1) + "."
		case i%3 == 1:
			text = "o"
		case i%3 == 2:
			text = bulletSquare
		}
		lvl := b.el("lvl", "ilvl", strconv.Itoa(i))
		lvl.Kids = append(lvl.Kids,
			b.el("start", "val", "1"),
			b.el("numFmt", "val", format),
			b.el("lvlText", "val", text),
			b.el("lvlJc", "val", "left"),
			b.with(b.el("pPr"), b.el("ind", "left", strconv.Itoa(720*(i+1)), "hanging", "360")),
		)
		abs.Kids = append(abs.Kids, lvl)
	}
	// CT_Numbering: numPicBullet*, abstractNum*, num*, numIdMacAtCleanup?. The abstractNum goes
	// before the first num (or numIdMacAtCleanup), the num before numIdMacAtCleanup.
	at := len(ns.root.Kids)
	for i, k := range ns.root.Kids {
		if k.is(nsW, "num") || k.is(nsW, "numIdMacAtCleanup") {
			at = i
			break
		}
	}
	ns.root.Kids = append(ns.root.Kids[:at], append([]*xnode{abs}, ns.root.Kids[at:]...)...)
	ns.abs[absID] = abs
	ns.maxNum++
	numID := strconv.Itoa(ns.maxNum)
	num := b.with(b.el("num", "numId", numID), b.el("abstractNumId", "val", absID))
	at = len(ns.root.Kids)
	for i, k := range ns.root.Kids {
		if k.is(nsW, "numIdMacAtCleanup") {
			at = i
			break
		}
	}
	ns.root.Kids = append(ns.root.Kids[:at], append([]*xnode{num}, ns.root.Kids[at:]...)...)
	ns.nums[numID] = num
	ns.dirty = true
	if !ordered {
		ns.bullet = numID
	} else {
		ns.pool = append(ns.pool, numID)
		ns.cursor++
	}
	return numID
}
