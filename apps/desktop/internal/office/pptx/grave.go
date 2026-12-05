package pptx

import (
	"strings"

	"clarae/apps/desktop/internal/office/opc"
)

// maxGraveBytes bounds what a session keeps of the parts a save dropped (slides deleted with their
// notes, charts, media). Beyond it the oldest-first rule is not needed: a part that does not fit is
// simply not kept and a slide that needs it comes back as a new one.
const maxGraveBytes = 256 << 20

// gravePart is a part a save dropped from the file, with its relationships.
type gravePart struct {
	name string
	ct   string
	data []byte
	rels []opc.Relationship
}

// graveSlide is a slide a save dropped: where it was.
type graveSlide struct {
	part  string
	sldID int64
}

// grave is what a session keeps, for its whole life, of what saves dropped: the frontend's undo can
// bring a deleted slide back with the id it had (ADR-0077). Guarded by Doc.mu.
type grave struct {
	parts  map[string]*gravePart                  // lower-case part name
	slides map[string]graveSlide                  // slide id
	rels   map[string]map[string]opc.Relationship // lower-case slide part -> relationship id -> image relationship a changed picture left
	bytes  int64
}

func newGrave() *grave {
	return &grave{parts: map[string]*gravePart{}, slides: map[string]graveSlide{}, rels: map[string]map[string]opc.Relationship{}}
}

// graveStage is what one save changes in the grave, applied only when the save succeeds.
type graveStage struct {
	memo     map[string]string // lower-case grave part name -> name it has in the package now
	restored map[string]bool   // lower-case names taken out of the grave
	slides   map[string]bool   // restored slide ids
	dropped  []slideDrop       // slides deleted by this save
	dropRels map[string]map[string]bool
	captured []*gravePart // parts this save drops
	capBytes int64
	relsLeft []leftRel // image relationships this save removes from slides
	relsBack []leftRel // ... and the ones it restores
}

// leftRel is an image relationship of a slide part.
type leftRel struct {
	part string
	rel  opc.Relationship
}

type slideDrop struct {
	id    string
	slide graveSlide
}

func newStage() *graveStage {
	return &graveStage{memo: map[string]string{}, restored: map[string]bool{}, slides: map[string]bool{}, dropRels: map[string]map[string]bool{}}
}

// restoreSlide brings a deleted slide back from the grave: its part and everything only it led to,
// under their old names when free. It returns the part name now.
func (s *saver) restoreSlide(id string) (string, error) {
	gs := s.d.grave.slides[id]
	part, err := s.restorePart(gs.part)
	if err != nil {
		return "", err
	}
	if drop := s.stage.dropRels[part]; len(drop) > 0 {
		data, err := s.pkg.ReadPart(part)
		if err != nil {
			return "", fromOPC(err)
		}
		root, err := parseXML(data)
		if err != nil {
			return "", err
		}
		stripLinks(root, drop)
		if err := s.pkg.SetPart(part, "", root.bytes()); err != nil {
			return "", fromOPC(err)
		}
	}
	s.stage.slides[id] = true
	return part, nil
}

// restorePart puts a part of the grave (and, recursively, the grave parts its relationships lead to)
// back into the package and returns its name there. A part that is not in the grave is returned as is.
func (s *saver) restorePart(name string) (string, error) {
	key := strings.ToLower(name)
	if nn, ok := s.stage.memo[key]; ok {
		return nn, nil
	}
	gp := s.d.grave.parts[key]
	if gp == nil {
		return name, nil
	}
	s.cloned++
	if s.cloned > maxCloneParts*4 {
		return "", tooLargef("a slide that refers to more than %d parts cannot be restored", maxCloneParts*4)
	}
	dst := gp.name
	if s.pkg.Has(dst) {
		dst = uniqueName(s.pkg, gp.name)
	}
	s.stage.memo[key] = dst
	s.stage.restored[key] = true
	if err := s.pkg.SetPart(dst, gp.ct, gp.data); err != nil {
		return "", fromOPC(err)
	}
	out := make([]opc.Relationship, 0, len(gp.rels))
	for _, rl := range gp.rels {
		t, ok := opc.ResolveTarget(gp.name, rl)
		if !ok {
			out = append(out, rl) // external
			continue
		}
		nt := t
		if _, inGrave := s.d.grave.parts[strings.ToLower(t)]; inGrave {
			var err error
			if nt, err = s.restorePart(t); err != nil {
				return "", err
			}
		} else if nn, ok := s.stage.memo[strings.ToLower(t)]; ok {
			nt = nn
		} else if !s.pkg.Has(t) {
			// dangling (a slide it jumped to is gone): the relationship and its hyperlinks go
			if s.stage.dropRels[dst] == nil {
				s.stage.dropRels[dst] = map[string]bool{}
			}
			s.stage.dropRels[dst][rl.ID] = true
			continue
		}
		rl.Target = relPath(dst, nt)
		out = append(out, rl)
	}
	return dst, fromOPC(s.pkg.SetRels(dst, out))
}

// stageHasRel tells whether this save already restored the relationship (it is not restored twice).
func (s *saver) stageHasRel(part, rid string) bool {
	for _, l := range s.stage.relsBack {
		if l.part == part && l.rel.ID == rid {
			return true
		}
	}
	return false
}

// captureGone keeps the parts the save is about to delete.
func (s *saver) captureGone(gone []string, names map[string]string) {
	for _, key := range gone {
		name := names[key]
		if _, dup := s.d.grave.parts[key]; dup || s.d.grave.bytes+s.stage.capBytes > maxGraveBytes {
			continue
		}
		data, err := s.pkg.ReadPart(name)
		if err != nil {
			continue
		}
		rels, _ := s.pkg.Rels(name)
		s.stage.captured = append(s.stage.captured, &gravePart{name: name, ct: s.pkg.ContentType(name), data: data, rels: rels})
		s.stage.capBytes += int64(len(data))
	}
}

// commit applies the stage after a successful save.
func (g *grave) commit(st *graveStage) {
	for key := range st.restored {
		if gp := g.parts[key]; gp != nil {
			g.bytes -= int64(len(gp.data))
			delete(g.parts, key)
		}
	}
	for id := range st.slides {
		delete(g.slides, id)
	}
	for _, l := range st.relsLeft {
		k := strings.ToLower(l.part)
		if g.rels[k] == nil {
			g.rels[k] = map[string]opc.Relationship{}
		}
		g.rels[k][l.rel.ID] = l.rel
	}
	for _, l := range st.relsBack {
		delete(g.rels[strings.ToLower(l.part)], l.rel.ID)
	}
	for _, gp := range st.captured {
		g.parts[strings.ToLower(gp.name)] = gp
		g.bytes += int64(len(gp.data))
	}
	for _, d := range st.dropped {
		if g.parts[strings.ToLower(d.slide.part)] != nil {
			g.slides[d.id] = d.slide
		}
	}
}
