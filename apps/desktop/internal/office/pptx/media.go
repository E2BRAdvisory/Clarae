package pptx

import (
	"bytes"
	"encoding/base64"
	"path"
	"strings"
	"unicode"

	"clarae/apps/desktop/internal/office/opc"
)

// Media in slides (ADR-0086, M51). A video or a sound is a p:pic with a:videoFile or a:audioFile
// (r:link to the media part) and, for PowerPoint, the p14:media extension (r:embed to the same part,
// with the trim); its options (start, loop, volume, mute) are the p:video or p:audio node of the slide
// timing and the media call that starts it. The bytes are never decoded here: the player of the
// WebView or the browser does it, and a media the model cannot read whole stays an opaque shape.

const (
	relVideoType = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/video"
	relAudioType = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/audio"
	relMediaType = "http://schemas.microsoft.com/office/2007/relationships/media"

	extMediaURI = "{DAA4B4D4-6D71-4841-9C94-3DE7FCFB9230}"

	maxMediaPerSlide = 64
	maxMediaPerDeck  = 256
	// maxDeckBytes is the size a presentation may reach (ADR-0074 section 12, MaxBinaryBytes).
	maxDeckBytes   = 32 << 20
	maxPosterBytes = 8 << 20
	maxMediaName   = 255
	maxMediaAlt    = 2048
)

// mediaEnv is what the reader needs to resolve a media shape of a slide.
type mediaEnv struct {
	pkg     *opc.Package
	part    string
	rels    []opc.Relationship
	tm      *node // p:timing of the slide, or nil
	n       int   // media shapes read so far in this slide
	nCharts int   // chart shapes read so far
}

func (e *mediaEnv) rel(id string) (opc.Relationship, bool) {
	if id == "" {
		return opc.Relationship{}, false
	}
	for _, r := range e.rels {
		if r.ID == id {
			return r, true
		}
	}
	return opc.Relationship{}, false
}

// target is the internal part a relationship points to; linked files are never followed.
func (e *mediaEnv) target(r opc.Relationship) (string, bool) {
	if strings.EqualFold(r.TargetMode, "External") {
		return "", false
	}
	t, ok := opc.ResolveTarget(e.part, r)
	if !ok || !e.pkg.Has(t) {
		return "", false
	}
	return t, true
}

// mediaLink finds the a:videoFile or a:audioFile of a p:pic and the p14:media of its extension list.
func mediaLink(pic *node) (link, p14 *node) {
	nvPr := nvOf(pic).child(nsP, "nvPr")
	for _, d := range nvPr.elems() {
		if d.space == nsA && (d.local == "videoFile" || d.local == "audioFile") && link == nil {
			link = d
		}
		if d.is(nsP, "extLst") {
			for _, e := range d.elems() {
				for _, m := range e.elems() {
					if m.space == nsP14 && m.local == "media" && p14 == nil {
						p14 = m
					}
				}
			}
		}
	}
	return link, p14
}

// readMedia reads a p:pic as a media shape; nil when it is not one the model carries.
func (e *mediaEnv) readMedia(pic *node, id int) *Media {
	link, p14 := mediaLink(pic)
	if link == nil || e.n >= maxMediaPerSlide {
		return nil
	}
	if nvOf(pic).child(nsP, "nvPr").child(nsP, "ph") != nil {
		return nil
	}
	lr, ok := e.rel(link.rattr("link"))
	if !ok {
		return nil
	}
	mt, ok := e.target(lr)
	if !ok {
		return nil
	}
	m := &Media{Kind: MediaVideo, RID: lr.ID, Name: path.Base(mt), ContentType: e.pkg.ContentType(mt)}
	if link.local == "audioFile" {
		m.Kind = MediaAudio
	}
	if sz, ok := e.pkg.PartSize(mt); ok {
		m.Size = sz
	}
	if p14 != nil {
		if er := p14.rattr("embed"); er != "" {
			rl, ok := e.rel(er)
			if !ok {
				return nil
			}
			et, ok := e.target(rl)
			if !ok || !strings.EqualFold(et, mt) {
				return nil
			}
			m.EmbedRID = er
		}
		if tr := p14.child(nsP14, "trim"); tr != nil {
			t := &MediaTrim{}
			if v, ok := intAttr(tr, "st"); ok && v >= 0 {
				t.StartMs = v
			}
			if v, ok := intAttr(tr, "end"); ok && v >= 0 {
				t.EndMs = v
			}
			if t.StartMs != 0 || t.EndMs != 0 {
				m.Trim = t
			}
		}
	}
	blip := pic.path("p:blipFill", "a:blip")
	br, ok := e.rel(blip.rattr("embed"))
	if !ok || relKind(br.Type) != "image" {
		return nil
	}
	if _, ok := e.target(br); !ok {
		return nil
	}
	m.PosterRID = br.ID
	m.Alt = cNvPrOf(pic).attrOr("descr", "")
	m.Playback = readPlayback(e.tm, id)
	e.n++
	return m
}

// readPlayback reads the options of the media shape id from the timing of the slide.
func readPlayback(tm *node, id int) MediaPlayback {
	vol := DefaultVolume
	pb := MediaPlayback{Start: StartClick, Volume: &vol}
	if tm == nil {
		return pb
	}
	if cm := findMediaNode(tm, id); cm != nil {
		if v, ok := attrInt(cm, "vol"); ok {
			vol = clampInt(v, 0, MaxVolume)
		}
		if b := boolAttr(cm, "mute"); b != nil {
			pb.Muted = *b
		}
		pb.Loop = cm.child(nsP, "cTn").attrOr("repeatCount", "") == "indefinite"
	}
	if ct := findCallEffect(tm, id); ct != nil {
		switch ct.attrOr("nodeType", "") {
		case "withEffect", "afterEffect":
			pb.Start = StartAuto
		}
	}
	pb.Volume = &vol
	return pb
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// targetsShape tells whether the p:tgtEl child of n names the shape id.
func targetsShape(tgt *node, id int) bool {
	if sp := tgt.child(nsP, "spTgt"); sp != nil {
		v, ok := attrInt(sp, "spid")
		return ok && v == id
	}
	return false
}

// findMediaNode finds the p:cMediaNode of the p:video or p:audio that names the shape.
func findMediaNode(tm *node, id int) *node {
	var found *node
	var walk func(n *node, depth int)
	walk = func(n *node, depth int) {
		if found != nil || n.kind != kElem || depth > maxXMLDepth {
			return
		}
		if n.is(nsP, "video") || n.is(nsP, "audio") {
			if cm := n.child(nsP, "cMediaNode"); cm != nil && targetsShape(cm.child(nsP, "tgtEl"), id) {
				found = cm
			}
			return
		}
		for _, k := range n.kids {
			walk(k, depth+1)
		}
	}
	walk(tm, 0)
	return found
}

// findCallEffect finds the cTn of the effect that calls the media of the shape (p:cmd type="call").
func findCallEffect(tm *node, id int) *node {
	var found *node
	var walk func(n, eff *node, depth int)
	walk = func(n, eff *node, depth int) {
		if found != nil || n.kind != kElem || depth > maxXMLDepth {
			return
		}
		if n.is(nsP, "par") && isEffectPar(n) {
			eff = n.child(nsP, "cTn")
		}
		if n.is(nsP, "cmd") && n.attrOr("type", "") == "call" && targetsShape(n.child(nsP, "cBhvr").child(nsP, "tgtEl"), id) {
			found = eff
			return
		}
		for _, k := range n.kids {
			walk(k, eff, depth+1)
		}
	}
	walk(tm, nil, 0)
	return found
}

// mediaCallInteractive tells whether the call of the media is in an interactive sequence (the click
// on a shape starts it): its start mode is that click and is not edited.
func mediaCallInteractive(tm *node, id int) bool {
	var walk func(n *node, inter bool, depth int) bool
	walk = func(n *node, inter bool, depth int) bool {
		if n.kind != kElem || depth > maxXMLDepth {
			return false
		}
		if n.is(nsP, "seq") && n.child(nsP, "cTn").attrOr("nodeType", "") == "interactiveSeq" {
			inter = true
		}
		if n.is(nsP, "cmd") && n.attrOr("type", "") == "call" && targetsShape(n.child(nsP, "cBhvr").child(nsP, "tgtEl"), id) {
			return inter
		}
		for _, k := range n.kids {
			if walk(k, inter, depth+1) {
				return true
			}
		}
		return false
	}
	return walk(tm, false, 0)
}

// ---- writing ----

type mediaKindInfo struct {
	ext, ct string
}

var mediaTypes = map[string]mediaKindInfo{
	"mp4": {"mp4", "video/mp4"}, "m4v": {"m4v", "video/mp4"},
	"mp3": {"mp3", "audio/mpeg"}, "m4a": {"m4a", "audio/mp4"}, "wav": {"wav", "audio/wav"},
}

// extForType names the extension of a declared content type, for a file name without one.
func extForType(ct string) string {
	switch strings.ToLower(ct) {
	case "video/mp4", "video/x-m4v":
		return "mp4"
	case "audio/mpeg", "audio/mp3":
		return "mp3"
	case "audio/mp4", "audio/x-m4a", "audio/m4a":
		return "m4a"
	case "audio/wav", "audio/x-wav", "audio/wave", "audio/vnd.wave":
		return "wav"
	}
	return ""
}

// sniffMedia checks the first bytes against the family of the extension.
func sniffMedia(ext string, b []byte) bool {
	switch ext {
	case "mp4", "m4v", "m4a":
		return len(b) >= 12 && string(b[4:8]) == "ftyp"
	case "mp3":
		return bytes.HasPrefix(b, []byte("ID3")) || (len(b) >= 2 && b[0] == 0xFF && b[1]&0xE0 == 0xE0)
	case "wav":
		return len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WAVE"
	}
	return false
}

// cleanLabel drops control characters and cuts to max characters.
func cleanLabel(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || !validXMLRune(r) {
			return -1
		}
		return r
	}, s)
	if r := []rune(s); len(r) > max {
		s = string(r[:max])
	}
	return s
}

// checkMediaFile validates a file to embed and returns its bytes and type.
func checkMediaFile(kind string, f *NewMediaFile) ([]byte, mediaKindInfo, error) {
	if kind != MediaVideo && kind != MediaAudio {
		return nil, mediaKindInfo{}, invalidf("unknown media kind %q", kind)
	}
	if base64.StdEncoding.DecodedLen(len(f.Data)) > maxDeckBytes {
		return nil, mediaKindInfo{}, tooLargef("a media file larger than %d bytes", maxDeckBytes)
	}
	name := cleanLabel(f.Name, maxMediaName)
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
	if _, ok := mediaTypes[ext]; !ok {
		if e := extForType(f.ContentType); e != "" && ext == "" {
			ext = e
		}
	}
	info, ok := mediaTypes[ext]
	if !ok {
		return nil, mediaKindInfo{}, unsupportedf("%q: PowerPoint does not play this format (video: mp4, m4v; audio: mp3, m4a, wav)", name)
	}
	if (kind == MediaVideo) != strings.HasPrefix(info.ct, "video/") {
		return nil, mediaKindInfo{}, invalidf("%q is not a %s file", name, kind)
	}
	data, err := base64.StdEncoding.DecodeString(f.Data)
	if err != nil {
		return nil, mediaKindInfo{}, invalidf("media data is not base64: %v", err)
	}
	if len(data) == 0 || !sniffMedia(ext, data) {
		return nil, mediaKindInfo{}, invalidf("the data is not a %s file", ext)
	}
	return data, info, nil
}

// slideMediaCount counts the media shapes of the slide.
func slideMediaCount(root *node) int {
	n := 0
	var walk func(x *node, depth int)
	walk = func(x *node, depth int) {
		if x.kind != kElem || depth > maxXMLDepth {
			return
		}
		if x.is(nsP, "pic") {
			if l, _ := mediaLink(x); l != nil {
				n++
			}
			return
		}
		for _, k := range x.kids {
			walk(k, depth+1)
		}
	}
	walk(root, 0)
	return n
}

// deckMediaCount counts the media parts of the package.
func deckMediaCount(pkg *opc.Package) int {
	n := 0
	for _, name := range pkg.Names() {
		ct := pkg.ContentType(name)
		if strings.HasPrefix(ct, "video/") || strings.HasPrefix(ct, "audio/") {
			n++
		}
	}
	return n
}

// defaultPoster is a 16x9 gray PNG, the preview of a media that came without one.
var defaultPoster = mustB64("iVBORw0KGgoAAAANSUhEUgAAABAAAAAJCAAAAAAeQfPuAAAAEklEQVR42mIJZUAFTAyDQwAwADo9AGoQeMH6AAAAAElFTkSuQmCC")

func mustB64(s string) []byte {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

// createMedia builds the p:pic of a media shape the slide does not have: a new file (New) or one whose
// relationships the slide still has.
func (pc *patchCtx) createMedia(n Shape) (*node, error) {
	m := n.Media
	if m == nil {
		return nil, invalidf("media shape %d has no media data", n.ID)
	}
	if m.Kind != MediaVideo && m.Kind != MediaAudio {
		return nil, invalidf("media shape %d: unknown kind %q", n.ID, m.Kind)
	}
	if err := checkPlayback(n.ID, m.Playback); err != nil {
		return nil, err
	}
	if slideMediaCount(pc.root)+pc.mediaNew >= maxMediaPerSlide {
		return nil, tooLargef("more than %d media in a slide", maxMediaPerSlide)
	}
	pc.mediaNew++
	var linkRID, embedRID, posterRID string
	switch {
	case m.New != nil:
		if deckMediaCount(pc.pkg) >= maxMediaPerDeck {
			return nil, tooLargef("more than %d media in a presentation", maxMediaPerDeck)
		}
		data, info, err := checkMediaFile(m.Kind, m.New)
		if err != nil {
			return nil, err
		}
		poster := m.New.Poster
		if poster != nil && base64.StdEncoding.DecodedLen(len(poster.Data)) > maxPosterBytes {
			return nil, tooLargef("a preview image larger than %d bytes", maxPosterBytes)
		}
		if poster == nil {
			poster = &NewMedia{ContentType: "image/png", Data: base64.StdEncoding.EncodeToString(defaultPoster)}
		}
		if pc.s != nil {
			if int64(len(pc.s.d.orig))+pc.s.added+int64(len(data))+int64(base64.StdEncoding.DecodedLen(len(poster.Data))) > maxDeckBytes {
				return nil, tooLargef("the presentation would be larger than %d bytes with this file", maxDeckBytes)
			}
			pc.s.added += int64(len(data)) + int64(base64.StdEncoding.DecodedLen(len(poster.Data)))
		}
		if posterRID, err = pc.addMedia(poster); err != nil {
			return nil, err
		}
		name := nextPart(pc.pkg, "ppt/media/media%d."+info.ext)
		pc.pkg.AddDefault(info.ext, info.ct)
		if err := pc.pkg.SetPart(name, info.ct, data); err != nil {
			return nil, fromOPC(err)
		}
		lt := relVideoType
		if m.Kind == MediaAudio {
			lt = relAudioType
		}
		linkRID = pc.addRel(lt, relPath(pc.part, name))
		embedRID = pc.addRel(relMediaType, relPath(pc.part, name))
		if n.Name == "" {
			n.Name = cleanLabel(path.Base(cleanLabel(m.New.Name, maxMediaName)), maxMediaName)
		}
	default:
		linkRID, embedRID, posterRID = m.RID, m.EmbedRID, m.PosterRID
		take := func(rid string, kinds ...string) (string, error) {
			nid, ok, err := pc.restoreRel(rid, false, kinds...)
			if err != nil {
				return "", err
			}
			if !ok {
				return "", unsupportedf("media shape %d refers to parts of another slide: it cannot be copied (embed a new file instead)", n.ID)
			}
			return nid, nil
		}
		var err error
		if linkRID, err = take(linkRID, "video", "audio"); err != nil {
			return nil, err
		}
		if embedRID != "" {
			if embedRID, err = take(embedRID, "media"); err != nil {
				return nil, err
			}
		}
		if posterRID, err = take(posterRID, "image"); err != nil {
			return nil, err
		}
		for _, id := range []string{linkRID, embedRID, posterRID} {
			delete(pc.orphans, id)
		}
	}
	linkName := "videoFile"
	if m.Kind == MediaAudio {
		linkName = "audioFile"
	}
	pic := newElem("p", "pic")
	cnv := cNvPr(n.ID, n.Name, n.Hidden)
	if alt := cleanLabel(m.Alt, maxMediaAlt); alt != "" {
		cnv.setAttr("descr", alt)
	}
	hl := newElem("a", "hlinkClick", "action", "ppaction://media")
	hl.attrs = append([]attr{{prefix: "r", local: "id", value: ""}}, hl.attrs...)
	cnv.add(hl)
	link := newElem("a", linkName)
	link.attrs = append(link.attrs, attr{prefix: "r", local: "link", value: linkRID})
	nvPr := newElem("p", "nvPr").add(link)
	if embedRID != "" || m.Trim != nil {
		p14 := &node{kind: kElem, space: nsP14, prefix: "p14", local: "media", attrs: []attr{{prefix: "xmlns", local: "p14", value: nsP14}}}
		if embedRID != "" {
			p14.attrs = append(p14.attrs, attr{prefix: "r", local: "embed", value: embedRID})
		}
		if t := m.Trim; t != nil && t.StartMs >= 0 && t.EndMs >= 0 && (t.StartMs != 0 || t.EndMs != 0) {
			tr := &node{kind: kElem, space: nsP14, prefix: "p14", local: "trim"}
			if t.StartMs != 0 {
				tr.attrs = append(tr.attrs, attr{local: "st", value: itoa(t.StartMs)})
			}
			if t.EndMs != 0 {
				tr.attrs = append(tr.attrs, attr{local: "end", value: itoa(t.EndMs)})
			}
			p14.add(tr)
		}
		nvPr.add(newElem("p", "extLst").add(newElem("p", "ext", "uri", extMediaURI).add(p14)))
	}
	pic.add(newElem("p", "nvPicPr").add(cnv,
		newElem("p", "cNvPicPr").add(newElem("a", "picLocks", "noChangeAspect", "1")), nvPr))
	blip := newElem("a", "blip")
	blip.attrs = append(blip.attrs, attr{prefix: "r", local: "embed", value: posterRID})
	pic.add(newElem("p", "blipFill").add(blip, newElem("a", "stretch").add(newElem("a", "fillRect"))))
	spPr := newElem("p", "spPr")
	pic.add(spPr)
	if n.Xfrm != nil {
		setXfrmOne(pic, n.Xfrm)
	}
	spPr.add(newElem("a", "prstGeom", "prst", "rect").add(newElem("a", "avLst")))
	if err := pc.setPlayback(n.ID, m.Kind, MediaPlayback{Start: StartClick, Volume: intPtr(DefaultVolume)}, m.Playback, true); err != nil {
		return nil, err
	}
	return pic, nil
}

func intPtr(v int) *int { return &v }

func checkPlayback(id int, p MediaPlayback) error {
	switch p.Start {
	case "", StartClick, StartAuto:
	default:
		return invalidf("media shape %d: unknown start %q", id, p.Start)
	}
	if p.Volume != nil && (*p.Volume < 0 || *p.Volume > MaxVolume) {
		return invalidf("media shape %d: volume %d out of range", id, *p.Volume)
	}
	return nil
}

// patchMedia writes the changes to a media shape the file has: the alt text and the options.
func (pc *patchCtx) patchMedia(el *node, id int, o, n *Media) error {
	if n.Alt != o.Alt {
		if c := cNvPrOf(el); c != nil {
			if alt := cleanLabel(n.Alt, maxMediaAlt); alt != "" {
				c.setAttr("descr", alt)
			} else {
				c.delAttr("descr")
			}
		}
	}
	if err := checkPlayback(id, n.Playback); err != nil {
		return err
	}
	if same(o.Playback, n.Playback) {
		return nil
	}
	return pc.setPlayback(id, o.Kind, o.Playback, n.Playback, false)
}

// setPlayback brings the timing of the slide in line with the options of a media shape. Only the
// p:cMediaNode of the shape and the media call that starts it are touched; the animations and the
// rest of p:timing stay. A change of the start mode moves the call to where PowerPoint puts it (a new
// click step at the end of the main sequence, or the first step for an automatic start).
func (pc *patchCtx) setPlayback(id int, kind string, o, n MediaPlayback, create bool) error {
	vol := DefaultVolume
	if o.Volume != nil {
		vol = *o.Volume
	}
	if n.Volume != nil {
		vol = *n.Volume
	}
	start := n.Start
	if start == "" {
		start = o.Start
	}
	if start == "" {
		start = StartClick
	}
	tm := pc.root.child(nsP, "timing")
	var cm, call *node
	if tm != nil {
		cm = findMediaNode(tm, id)
		call = findCallEffect(tm, id)
	}
	curStart := StartClick
	if call != nil && (call.attrOr("nodeType", "") == "withEffect" || call.attrOr("nodeType", "") == "afterEffect") {
		curStart = StartAuto
	}
	if !create && cm != nil && call != nil && curStart == start {
		setMediaNodeAttrs(cm, vol, n.Muted, n.Loop)
		return nil
	}
	if !create && cm == nil && call != nil && curStart == start && tm != nil {
		// the call stays where it is; only the node with the options is missing
		if _, root, _ := timingLists(tm); root != nil {
			root.add(mediaNode(&idGen{next: maxCTnID(tm)}, id, kind, vol, n.Muted, n.Loop))
			return nil
		}
	}
	if !create && tm != nil {
		if inter := mediaCallInteractive(tm, id); inter && call != nil && curStart != start {
			return unsupportedf("shape %d: the start of a media triggered by an interactive sequence cannot be changed", id)
		}
	}
	if tm == nil {
		tm = newTimingRoot()
		insertTiming(pc.root, tm)
	}
	list, root, main := timingLists(tm)
	if list == nil || root == nil || main == "" {
		return unsupportedf("shape %d: the p:timing of the slide is not made like the ones PowerPoint writes (no main sequence)", id)
	}
	if tnLst := tm.child(nsP, "tnLst"); tnLst != nil {
		dropMediaTiming(tnLst, id, call != nil || cm != nil)
	}
	ids := &idGen{next: maxCTnID(tm)}
	group := mediaGroup(ids, id, start, main)
	if start == StartAuto {
		list.kids = append([]*node{group}, list.kids...)
	} else {
		list.kids = append(list.kids, group)
	}
	root.add(mediaNode(ids, id, kind, vol, n.Muted, n.Loop))
	return nil
}

func setMediaNodeAttrs(cm *node, vol int, muted, loop bool) {
	cm.setAttr("vol", itoa(int64(vol)))
	if muted {
		cm.setAttr("mute", "1")
	} else {
		cm.delAttr("mute")
	}
	if ct := cm.child(nsP, "cTn"); ct != nil {
		if loop {
			ct.setAttr("repeatCount", "indefinite")
		} else {
			ct.delAttr("repeatCount")
		}
	}
}

type idGen struct{ next int }

func (g *idGen) id() string { g.next++; return itoa(int64(g.next)) }

// maxCTnID is the highest p:cTn id of the timing.
func maxCTnID(tm *node) int {
	max := 0
	var walk func(n *node, depth int)
	walk = func(n *node, depth int) {
		if n.kind != kElem || depth > maxXMLDepth {
			return
		}
		if n.is(nsP, "cTn") {
			if v, ok := attrInt(n, "id"); ok && v > max {
				max = v
			}
		}
		for _, k := range n.kids {
			walk(k, depth+1)
		}
	}
	walk(tm, 0)
	return max
}

func cTnNode(id string, kv ...string) *node {
	return newElem("p", "cTn", append([]string{"id", id}, kv...)...)
}

func condNode(kv ...string) *node { return newElem("p", "cond", kv...) }

func spTgtEl(id int) *node {
	return newElem("p", "tgtEl").add(newElem("p", "spTgt", "spid", itoa(int64(id))))
}

// newTimingRoot is the p:timing PowerPoint writes for a slide with an empty main sequence.
func newTimingRoot() *node {
	sld := func(evt string) *node {
		return newElem("p", "cond", "evt", evt, "delay", "0").add(newElem("p", "tgtEl").add(newElem("p", "sldTgt")))
	}
	main := cTnNode("2", "dur", "indefinite", "nodeType", "mainSeq").add(newElem("p", "childTnLst"))
	seq := newElem("p", "seq", "concurrent", "1", "nextAc", "seek").add(main,
		newElem("p", "prevCondLst").add(sld("onPrev")), newElem("p", "nextCondLst").add(sld("onNext")))
	root := cTnNode("1", "dur", "indefinite", "restart", "never", "nodeType", "tmRoot").add(newElem("p", "childTnLst").add(seq))
	return newElem("p", "timing").add(newElem("p", "tnLst").add(newElem("p", "par").add(root)))
}

// insertTiming puts p:timing after the transition (a p:transition or its mc:AlternateContent) and
// before what follows (extLst).
func insertTiming(root, tm *node) {
	at := 0
	for i, k := range root.kids {
		if k.kind != kElem {
			continue
		}
		switch {
		case k.is(nsP, "cSld"), k.is(nsP, "clrMapOvr"), k.is(nsP, "transition"), k.is(nsMC, "AlternateContent"):
			at = i + 1
		}
	}
	root.kids = append(root.kids[:at:at], append([]*node{tm}, root.kids[at:]...)...)
}

// timingLists finds the child list of the main sequence, the child list of the time root that holds
// it (where p:video and p:audio go) and the id of the main sequence.
func timingLists(tm *node) (list, root *node, mainID string) {
	var walk func(n *node, parentList *node, depth int)
	walk = func(n *node, parentList *node, depth int) {
		if list != nil || n.kind != kElem || depth > maxXMLDepth {
			return
		}
		if n.is(nsP, "seq") {
			if ct := n.child(nsP, "cTn"); ct.attrOr("nodeType", "") == "mainSeq" {
				if cl := ct.child(nsP, "childTnLst"); cl != nil {
					list, root, mainID = cl, parentList, ct.attrOr("id", "")
				}
				return
			}
		}
		for _, k := range n.kids {
			pl := parentList
			if n.is(nsP, "childTnLst") {
				pl = n
			}
			walk(k, pl, depth+1)
		}
	}
	walk(tm, nil, 0)
	return list, root, mainID
}

// mediaGroup is the click step PowerPoint writes for a media: an outer par that waits for the click
// (or starts with the slide), an inner par at 0 and the media call.
func mediaGroup(g *idGen, spid int, start, mainID string) *node {
	outerID, innerID, effID, callID := g.id(), g.id(), g.id(), g.id()
	conds := newElem("p", "stCondLst").add(condNode("delay", "indefinite"))
	nodeType := "clickEffect"
	if start == StartAuto {
		nodeType = "afterEffect"
		conds.add(condNode("evt", "onBegin", "delay", "0").add(newElem("p", "tn", "val", mainID)))
	}
	call := newElem("p", "cmd", "type", "call", "cmd", "playFrom(0.0)").add(
		newElem("p", "cBhvr").add(cTnNode(callID, "dur", "1", "fill", "hold"), spTgtEl(spid)))
	eff := newElem("p", "par").add(cTnNode(effID, "presetID", "1", "presetClass", "mediacall", "presetSubtype", "0", "fill", "hold", "nodeType", nodeType).add(
		newElem("p", "stCondLst").add(condNode("delay", "0")), newElem("p", "childTnLst").add(call)))
	inner := newElem("p", "par").add(cTnNode(innerID, "fill", "hold").add(
		newElem("p", "stCondLst").add(condNode("delay", "0")), newElem("p", "childTnLst").add(eff)))
	return newElem("p", "par").add(cTnNode(outerID, "fill", "hold").add(conds, newElem("p", "childTnLst").add(inner)))
}

// mediaNode is the p:video or p:audio node with the options of the media.
func mediaNode(g *idGen, spid int, kind string, vol int, muted, loop bool) *node {
	name := "video"
	if kind == MediaAudio {
		name = "audio"
	}
	ct := cTnNode(g.id(), "fill", "hold", "display", "0")
	if loop {
		ct.setAttr("repeatCount", "indefinite")
	}
	ct.add(newElem("p", "stCondLst").add(condNode("delay", "indefinite"),
		condNode("evt", "onStopAudio", "delay", "0").add(newElem("p", "tgtEl").add(newElem("p", "sldTgt")))))
	cm := newElem("p", "cMediaNode").add(ct, spTgtEl(spid))
	setMediaNodeAttrs(cm, vol, muted, loop)
	return newElem("p", name).add(cm)
}

// dropMediaTiming removes the media call of the shape (and, with withNode, its p:video or p:audio
// node) from a time node list, with the wrappers it leaves empty.
func dropMediaTiming(list *node, id int, withNode bool) {
	kids := list.kids[:0:0]
	for _, k := range list.kids {
		if k.kind != kElem {
			kids = append(kids, k)
			continue
		}
		switch {
		case withNode && (k.is(nsP, "video") || k.is(nsP, "audio")):
			if cm := k.child(nsP, "cMediaNode"); cm != nil && targetsShape(cm.child(nsP, "tgtEl"), id) {
				continue
			}
		case k.is(nsP, "par") && isEffectPar(k):
			if k.child(nsP, "cTn").attrOr("presetClass", "") == "mediacall" && onlyShape(k, id) {
				continue
			}
		case k.is(nsP, "par"), k.is(nsP, "seq"):
			ct := k.child(nsP, "cTn")
			if cl := ct.child(nsP, "childTnLst"); cl != nil {
				had := len(cl.elems()) > 0
				dropMediaTiming(cl, id, withNode)
				if had && len(cl.elems()) == 0 && ct.attrOr("nodeType", "") != "mainSeq" && ct.attrOr("nodeType", "") != "tmRoot" {
					continue
				}
			}
		}
		kids = append(kids, k)
	}
	list.kids = kids
}

// onlyShape tells whether every target of the subtree is the shape.
func onlyShape(n *node, id int) bool {
	var ids []int
	timingTargets(n, &ids)
	if len(ids) == 0 {
		return false
	}
	for _, v := range ids {
		if v != id {
			return false
		}
	}
	return true
}

// goneMediaNode tells whether n is the p:video or p:audio node of deleted shapes only: it goes with
// their calls (see pruneTiming).
func goneMediaNode(n *node, gone map[int]bool) bool {
	if !n.is(nsP, "video") && !n.is(nsP, "audio") {
		return false
	}
	return onlyGone(n, gone)
}
