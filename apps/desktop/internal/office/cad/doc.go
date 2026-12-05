// Package cad is the technical-drawing engine behind the DXF editor (ADR-0078): a Drawing holds the
// model of a DXF file in memory, answers the viewport queries of the canvas, applies edits with undo
// and redo, snaps, picks, exports to SVG and serializes back to DXF.
//
// The engine is pure: it takes bytes or text and returns bytes or text, imports no vault or app
// package and runs in clarae-office.wasm as well as natively. The layers below it are in
// sub-packages: dxf (the file format), geom (geometry), rtree (spatial index).
//
// What is modelled and what is kept. The drawing keeps the DXF objects as lists of group-code
// pairs. The entities the editor changes (LINE, CIRCLE, ARC, LWPOLYLINE, POLYLINE 2D, ELLIPSE,
// POINT, TEXT, MTEXT, INSERT) are read from their pairs and written back by editing those pairs,
// so a group code the engine does not know stays where it was. Everything else (SPLINE, HATCH,
// DIMENSION, LEADER, SOLID, 3DFACE are drawn; unknown entities, OBJECTS, CLASSES, the layouts, the
// paper space, extended data) is kept verbatim and written back in order. A drawing that has not
// been edited serializes to the bytes it was opened from.
//
// # The second wave of the editor (contract for the frontend)
//
// Angles are in degrees, counter-clockwise, in the ops; ids are the handles of the drawing; "picks"
// and "pts" are x, y pairs in drawing units. Every op is undoable and part of the one step an Apply
// is; an id an op cannot change (a locked layer, a type it does not handle, nothing to do) goes to
// Patch.Skipped, a malformed op fails the whole Apply with "invalid: ..." and a stable code
// ("too-large", "layer-in-use", "layer-current", "layer-protected") first when the error has one.
//
// Modify ops (Op fields in parentheses):
//
//	{"op":"trim","ids":["A"],"edges":["B","C"],"extendEdges":false,"picks":[8,0]}
//	    Cuts each id at the edges (none given: every other visible entity) and removes the part under
//	    the pick, one x y pair per id. Lines, arcs, circles (the result is an arc) and LWPOLYLINEs; a
//	    closed polyline becomes an open one. Edges: lines, arcs, circles, polylines, ellipses, splines,
//	    XLINE and RAY; extendEdges takes lines and arcs as their whole line or circle.
//	{"op":"extend","ids":["A"],"edges":["B"],"extendEdges":true,"picks":[3,0]}
//	    Prolongs the end of each open id nearest to its pick to the nearest edge (lines, arcs, open
//	    polylines: the end segment).
//	{"op":"fillet","ids":["A","B"],"radius":2,"picks":[8,0,0,8],"noTrim":false}
//	    Two lines or arcs, one pick on each; radius 0 makes a sharp corner. The picks choose among the
//	    possible results. The arc is added (Patch.Added), the two entities are trimmed or extended.
//	{"op":"chamfer","ids":["A","B"],"distance":2,"distance2":3,"picks":[8,0,0,8]}
//	    Two lines; distance from the corner on the first, distance2 on the second.
//	{"op":"mirror","ids":["A"],"pts":[5,0,5,10],"deleteSource":false}
//	    Axis through two points. Copies (Patch.Added) unless deleteSource. Texts are moved but not
//	    reflected (MIRRTEXT 0). A block instance gets a negative y scale; an array instance is skipped.
//	{"op":"stretch","ids":["A"],"pts":[8,-1,12,11],"dx":5,"dy":0}
//	    Moves the vertices inside the window (the ids are normally the crossing selection): line ends,
//	    polyline and spline points; a circle, ellipse, point, text, block or construction line whose
//	    anchor is inside; whole entities inside. An arc with one end inside is skipped.
//	{"op":"break","ids":["A"],"pts":[4,1]} / {"op":"break","ids":["A"],"pts":[7,5,3,5]}
//	    At a point (two entities) or between two points (what is between goes). A circle needs two
//	    points (the result is the arc from the second point to the first, counter-clockwise).
//	{"op":"join","ids":["A","B","C"]}
//	    Collinear lines (a gap is bridged) make a line, arcs of one circle an arc or a circle, anything
//	    else touching end to end (within 1e-6) a polyline (closed when it comes round). Entities that
//	    do not connect are skipped; nothing to join is an error.
//	{"op":"explode","ids":["A"]}
//	    A polyline into lines and arcs; a block instance into the entities of its block, transformed,
//	    with layer 0 and ByBlock resolved against the instance and the attribute values as texts. A
//	    block with a hatch, a dimension or other entities the engine cannot transform is skipped whole.
//	    An instance scaled non-uniformly explodes only if made of lines, points, straight polylines
//	    and circles (which become ellipses).
//	{"op":"setGeometry","ids":["A"],"index":2,"pts":[6,2]}
//	    Moves grip index of the single id to the point (see CadAPI.Grips).
//
// Entity types of the add op (type, pts and the extra fields):
//
//	"ellipse"  pts: cx cy mx my ratio [a0 a1]  (mx, my: vector to the end of the major axis; a0 a1:
//	           parameter angles in degrees, both or none; Describe returns radians for these)
//	"point"    pts: x y
//	"spline"   pts: x y ... (control points; with "fit":true the points the curve passes through, "degree"
//	           default 3, "closed" repeats the first point)
//	"polygon"  "sides", pts: cx cy x y (a vertex; with "circumscribed":true the middle of a side) or, with
//	           "edge":true, pts: x1 y1 x2 y2 (one side, counter-clockwise); a closed polyline
//	"mtext"    pts: x y, "text" (newlines allowed), "height", "width" (0: no wrapping), "rotation", "attach" 1..9
//	"xline"    pts: x1 y1 x2 y2 (a point and a second point for the direction)
//	"ray"      the same, from the first point
//
// An XLINE or a RAY has no box: it is drawn clipped to the viewport (QueryViewport resends it for every
// new view), it does not count in the extents, a window selection does not take it, and the snaps and the
// trim and extend edges see it as a segment of 1e7 units each way.
//
// Layer ops add to LayerOp: "freeze", "thaw", "delete" (a layer with no entity, not 0, not DEFPOINTS,
// not the current one) and "purge" (deletes every such layer: Patch.Purged lists them). Color,
// linetype and lineweight were already there.
//
// Queries: CadAPI.Grips (grips per entity: index, kind, point), CadAPI.Measure ("dist", "area", "list",
// "id"), CadAPI.Construct (circle 2P, 3P and tangent-tangent-radius, arc 3P: computed here, in the layout
// of the add op, so the frontend only previews and adds them) and CadAPI.SnapWith (a Snap with the
// start point of the line being drawn and the hovered lines). Snap results carry Candidates, nearest
// first, for the Tab key. New snap modes: quadrant, perpendicular, tangent, node, insertion, extension,
// parallel.
//
// # The third wave of the editor: hatches, dimensions, blocks, arrays and draw order (contract for the frontend)
//
// Info gains Blocks (name, baseX, baseY, entities, bounds, attributes: the ATTDEF of the block), DimStyles
// (name, current, scale, textSize, arrow, decimals), DimStyle (the current one) and HatchPatterns. Describe
// gains Attributes (INSERT), Hatch (HATCH: pattern, solid, gradient, scale, angle, loops) and Dim (DIMENSION:
// kind, measurement, text, style, block, pts in the order of the grips). Patch gains Reordered (query the
// viewport again: the draw order changed) and Blocks (read Info again). Stable error codes: "hatch-no-boundary",
// "block-exists", "too-large".
//
// Hatches:
//
//	{"op":"add","type":"hatch","ids":["C1","P2"],"pattern":"CROSS","patternScale":2,"patternAngle":30}
//	    The boundary is the closed entities in ids: circle, closed polyline, full ellipse, closed spline (the
//	    others go to Skipped). Pattern is one of Info.HatchPatterns (SOLID, LINES45, LINES135, HORIZONTAL,
//	    VERTICAL, CROSS, CROSS45, DOTS, BRICKS, ANSI31; default SOLID), scale (default 1, one unit of spacing)
//	    and angle in degrees. Props (layer, colour...) apply as for every add.
//	{"op":"add","type":"hatch","pts":[12,7]}   {"op":"add","type":"hatch","pts":[12,7],"ids":["A","B"]}
//	    The closed area around the point among the lines, arcs, polylines, circles, ellipses and splines of
//	    the drawing (ids limit the candidates; hidden layers do not count). The curves are cut where they cross
//	    and touch, the area is the smallest one that holds the point, the pieces inside it (islands) are left
//	    out and the ones nested in them hatched again (normal style). Arcs come out as bulges, ellipses and
//	    splines as the lines of their tessellation. No area: "hatch-no-boundary".
//	{"op":"setHatch","ids":["H"],"pattern":"BRICKS","patternScale":3,"patternAngle":0,"props":{"color":1}}
//	    Changes the pattern, the scale and the angle (a missing value keeps the hatch's own; a pattern the
//	    library does not know is kept as it is and only recoloured: the hatch goes to Skipped when a scale or
//	    angle is asked for). A gradient is kept until a pattern or SOLID is asked for.
//	A hatch moves, rotates and scales with move, copy, rotate and scale (boundary, pattern and seed); mirror
//	skips it. A HATCH read from a file keeps every group it has (the gradient, the associativity).
//
// Dimensions: add with type "dimension" and kind:
//
//	{"op":"add","type":"dimension","kind":"linear","pts":[x1,y1,x2,y2,lx,ly],"angle":0}   horizontal (0), vertical (90), rotated
//	{"op":"add","type":"dimension","kind":"aligned","pts":[x1,y1,x2,y2,lx,ly]}
//	{"op":"add","type":"dimension","kind":"angular","ids":["L1","L2"],"pts":[ax,ay]}    two lines and a point of the arc
//	{"op":"add","type":"dimension","kind":"angular","pts":[l1a, l1b, l2a, l2b, arc point]}  (ten numbers)
//	{"op":"add","type":"dimension","kind":"angular3p","pts":[vx,vy,p1x,p1y,p2x,p2y,ax,ay]} the vertex first
//	{"op":"add","type":"dimension","kind":"radius","ids":["C1"],"pts":[px,py]}   or pts:[cx,cy,px,py]
//	{"op":"add","type":"dimension","kind":"diameter","ids":["C1"],"pts":[px,py]} or pts:[x1,y1,x2,y2]
//	{"op":"add","type":"dimension","kind":"ordinate","axis":"x","pts":[ox,oy,fx,fy,ex,ey]} origin, feature, leader end
//	    "text" replaces the measurement ("<>" stands for it, " " hides it). The entity gets the definition
//	    points and an anonymous block (*D1, *D2...) with the extension lines, the dimension line, the arrowheads
//	    (closed filled SOLID, or ticks with DIMTSZ) and the text (MTEXT, ByBlock), generated from the current
//	    DIMSTYLE: DIMSCALE, DIMTXT, DIMASZ, DIMEXO, DIMEXE, DIMGAP, DIMDEC, DIMADEC, DIMLFAC, DIMRND, DIMZIN,
//	    DIMDSEP, DIMPOST, DIMTAD, DIMTIH, DIMSE1, DIMSE2, DIMTSZ, DIMDLE (what a style leaves out takes the ISO-25
//	    value, in millimetres). The measurement of an angular dimension is in radians, the text in degrees.
//	{"op":"setDimText","ids":["D"],"text":"approx <>"}    "" shows the measurement again
//	{"op":"setDimStyle","name":"ISO-25"}                  the current style; with "ids" it is also set on those dimensions
//	{"op":"setGeometry","ids":["D"],"index":2,"pts":[x,y]}  the grips of a dimension (CadAPI.Grips) are its definition
//	    points in the order of DimInfo.Pts and, last, the text (which then stays where it is dropped)
//	    The block is rebuilt in place when only this dimension draws it, otherwise the dimension gets its own.
//	    move, copy and rotate carry the dimension with its block (what another program drew is kept), scale
//	    rebuilds it (the text and the arrowheads keep the style's size); mirror and stretch skip it.
//
// Blocks:
//
//	{"op":"block","name":"PLATE","ids":["A","B"],"baseX":0,"baseY":0,"mode":"convert"}
//	    A definition from the entities (copies; the block keeps their coordinates and has the base point), mode
//	    keep (the default: the originals stay), convert (they become an INSERT at the base point) or delete.
//	    The name must be new ("block-exists"), not start with * and have none of <>/\":;?*|=`.
//	{"op":"insert","name":"PLATE","pts":[x,y],"factor":2,"factorY":2,"angle":90,"attributes":{"TAG":"value"}}
//	    An INSERT with an ATTRIB for each attribute definition of the block that is not constant (the value is
//	    the one given by tag, or the default); the attribute definitions are not drawn, a constant one is.
//	{"op":"setAttribute","ids":["I"],"name":"TAG","text":"new value"}
//	    Sets the value of the attributes of the inserts with that tag (the others go to Skipped).
//	Attribute definitions (ATTDEF) are read from files and listed in Info.Blocks[].attributes; the editor does
//	not create them.
//
// Arrays (copies, not associative):
//
//	{"op":"array","kind":"rect","ids":["A"],"rows":3,"cols":4,"dx":10,"dy":8}    dx between columns, dy between rows
//	{"op":"array","kind":"polar","ids":["A"],"count":6,"baseX":0,"baseY":0,"angle":360,"rotateItems":true}
//	    count includes the original; over 360 degrees the last item is not on the first; without rotateItems the
//	    items keep their direction and move with the centre of the selection. At most 20000 items and 200000
//	    entities ("too-large").
//
// Draw order:
//
//	{"op":"drawOrder","ids":["A","B"],"mode":"front"}      front, back, above or below (the last two with "ref")
//	    The entities keep their order among themselves; QueryViewport lists Visible in draw order and the file is
//	    written in it (the SORTENTSTABLE of a file, which is read, is rewritten to list every entity). A new
//	    entity is drawn last.
//
// What is not done: trim, extend, fillet and chamfer do not work on polylines with per-vertex widths or on
// entities with a mirrored or other extrusion (they are skipped, never changed); fillet and chamfer do not
// work on polyline vertices; an array instance is not mirrored. Hatches are not associative (the editor writes
// none and keeps the association a file has, which a moved boundary does not follow); the boundary around a
// point cuts ellipses and splines into straight pieces; a hatch is not mirrored. A dimension generated by the
// editor has no centre marks, no tolerances, no alternate units and only decimal degrees for angles; setDimStyle
// changes $DIMSTYLE but does not refresh the $DIM* header variables that AutoCAD keeps for the current style; a
// dimension block of another program that is edited (not just moved) is replaced by the editor's own. There is
// no op for attribute definitions, for a block's base point, to rename or purge blocks, or for the arrays of
// INSERT (MINSERT) beyond what files bring.
//
// # Layouts, viewports and plot in scale (ADR-0084; contract for the frontend)
//
// Info gains Layouts (the Model tab first, then each layout in tab order: name, handle, tab, paper {w, h in
// millimetres as the layout shows it, units, margins {l, b, r, t}}, rotation 0/90/180/270 of the plot on the
// physical sheet, plotArea, window, scale {num, den}, fit, center, styleSheet, viewports, warnings) and PaperSizes
// (the named sheets). Patch gains Layouts: a layout or a viewport changed, query the sheet again and read Info.
// A layout with no sensible paper (0 or out of 1 mm .. 20 m) reports the default 420 x 297 with the warning
// "paper-default"; a file with paper-space entities and no LAYOUT object gets an implicit layout (implicit true)
// that can be queried and plotted but has no page setup to change, rename, copy or delete.
//
// CadAPI.QueryLayout(sid, {layout, minX, minY, maxX, maxY (mm of paper, all zero: the sheet), pixelsPerUnit (per
// mm), known}) answers {layout, primitives, visible, viewports[], styles, truncated}: primitives are the entities
// of the sheet and the frames of the viewports (id: the viewport; a clipped viewport's frame is its polygon),
// viewports[] has for each viewport its ViewportInfo (id, number, layer, rect [x1 y1 x2 y2], center and height of
// the view in the model, twist in degrees, scale = paper per model unit, on, locked, frame, frozen layers, clip
// polygon, warnings) and the primitives of the model already in sheet coordinates (scaled, rotated by the twist,
// clipped to the frame, the layers frozen in that viewport left out; ids are the model entities'). Draw the
// viewports first and primitives over them. A viewport is shown as a frame only (frame true, a warning says
// why) when its view is 3D or perspective, its numbers are not finite or out of 1e-6 .. 1e6, or it is over the
// 64 live ones of a layout (at most 512 viewports and 256 layouts are read, the rest is kept in the file). A
// clip is used when it is a closed convex LWPOLYLINE without bulges (at most 10000 vertices); any other clip
// falls back to the frame, with the warning clip-not-polygonal or clip-not-convex. The model view of a
// viewport is: sheet = twist-rotated (model - center) * scale + centre of the frame, the twist being turned
// clockwise as the view is turned counter-clockwise (DVIEW TWIST). The entities of the sheet (title block,
// text, dimensions) are drawn but not editable (the ops of the entities skip them).
//
// Ops (one undo step each; ids are handles; a layout is named by "layout"):
//
//	{"op":"addLayout","name":"Sheet A","paper":{"name":"A3"},"rotation":0}      paper: a name of PaperSizes or {"w":420,"h":297}
//	{"op":"renameLayout","layout":"Sheet A","newName":"Plan"}
//	{"op":"deleteLayout","layout":"Plan"}                  not Model, not the last layout (code layout-protected); its
//	                                                        viewports and sheet entities go with it; undo brings them back
//	{"op":"copyLayout","layout":"Plan","newName":"Plan (2)"}   page setup, viewports and sheet entities are copied
//	{"op":"setPageSetup","layout":"Plan","paper":{"name":"A4"},"pageRotation":90,"units":1,"margins":[5,5,5,5],
//	    "plotArea":"window","window":[0,0,100,100],"scale":{"num":1,"den":50},"plotCenter":true}
//	    Every field is optional (one at least); scale {0,0} is fit to paper; plotArea is layout, extents, limits,
//	    view, window or display.
//	{"op":"addViewport","layout":"Plan","rect":[10,10,110,110],"scale":{"num":1,"den":2},"center":[50,50]}
//	    scale, or "height" (of the view, model units), or neither (the model extents fit the frame); center
//	    defaults to the middle of the extents. Patch.Added has the id.
//	{"op":"setViewport","ids":["2A"],"scale":{"num":1,"den":50},"center":[x,y],"height":h,"twist":0,
//	    "freeze":["HID"],"thaw":["X"],"on":true,"locked":false}
//	    A locked viewport keeps its view (the id goes to Skipped) unless the same op sets "locked":false; the
//	    system viewport (number 1) is skipped; unknown layers are an error.
//	{"op":"deleteViewport","ids":["2A"]}                   the clip boundary of a clipped viewport goes with it
//
// Errors carry stable codes: layout-exists, layout-not-found, layout-protected, too-large. The ops of the
// layouts change only the groups they own: a LAYOUT, a VIEWPORT or a dictionary the model does not know is
// written back as it was. A new layout is made like those of a new drawing (LAYOUT object, paper-space block
// *Paper_SpaceN and block record, entry of the ACAD_LAYOUT dictionary); the entities of the first layout stay in
// the ENTITIES section (group 67 = 1) and those of the others in their own block.
//
// CadAPI.Plot(sid, {source, layout, area, window, paper, orientation, margins, scale, center, offset, lineweights,
// minLineMM, color}) returns an SVG document in millimetres: width and height in mm and the viewBox the same, to
// be put on a page of that size (@page { size; margin: 0 }). source "layout" plots the sheet of the layout at the
// scale of each viewport (rotation applied: the page is the physical sheet; margins of the layout, or those of
// the request; the viewports' frames only when the layout asks for them); source "model" plots an area (extents,
// limits, display = the last view queried, window) on a paper (name or w, h; default A4) with an orientation
// (default by the shape of the area) at a scale {num, den} = num mm of paper for den drawing units converted by
// $INSUNITS (nil or {0,0}: fit) centred in the printable area (center false: at its corner; offset moves it). A
// drawing with no units is plotted as millimetres and the SVG says so in a comment. Strokes are physical: the
// weight of the entity in hundredths of a millimetre (-1 layer, -2 block, -3 or none: $LWDEFAULT, 0.25 mm) but
// not under minLineMM (0.05); lineweights false draws everything at the minimum; the dashes follow the scale;
// color mono is all black, gray the luminance, ACI 7 is black. A plot over the limits of a query (1000000
// primitives, 2000000 entities visited, counted once for the plot) fails with "too-large" and produces no file.
// Not done: .ctb and .stb files (ignored), plotters and system printers, 3D and perspective viewports, clips
// that are not convex polygons, viewport-specific layer colours, linetype scale of the sheet (PSLTSCALE), the
// MVSETUP layouts; the exact size of a PDF depends on the WebView's print dialog (proof of ADR-0084 §3).
//
// # Parametric constraints (ADR-0085; contract for the frontend)
//
// A constraint ties entities of model space by handle. They live in the file, in the dictionary
// CLARAE_CONSTRAINTS of the root dictionary: one XRECORD per constraint (group 1 "CLARAE-CONSTRAINT", 90 the
// version, 2 the type, 70 flags (1 reference, 2 internal tangent), 40 the value, 41 the coordinates a fix holds,
// and for each reference 331 the entity handle, 71 the part, 91 the index), so a DXF stays an ordinary
// file: AutoCAD and QCAD keep the records and ignore them. Constraints of AutoCAD (ASSOC objects) are kept
// and not applied: Info.Warnings has "autocad-constraints" (the editor warns that moving geometry here may
// leave AutoCAD to recompute it); the editing is not blocked. A drawing that was not edited serializes to
// the bytes it came from; an edit of the geometry leaves the records as they were; only an edit of the
// constraints rewrites the dictionary.
//
// Types (addConstraint "type") and the references ("refs": [{"id", "part", "index"}], parts: "" whole entity,
// "start", "end" of a line, "center" of a circle or arc, "vertex" and "segment" of an LWPOLYLINE with the
// index; an arc end and a segment with a bulge are not nameable):
//
//	coincident     two points (line ends, centres, vertices, POINT)
//	concentric     two circles or arcs (whole)
//	horizontal, vertical      one line or segment, or two points
//	parallel, perpendicular   two lines or segments
//	tangent        a line or segment and a circle or arc, or two circles or arcs (outside or inside, by how they lie)
//	equal          two lines or segments (length) or two circles or arcs (radius)
//	fix            a point, or a whole line, circle, arc or polyline: held where it is
//	distance       two points, or one line or segment (its length); "value"
//	radius         a circle or arc; "value"
//	angle          two lines or segments, from the first to the second; "value" in degrees
//
// A dimension (distance, radius, angle) takes "value" or, when absent, the measure now; "reference": true makes
// it a dimension that shows the measure (Constraints reports it) and does not drive. Entities that are not
// lines, circles, arcs, points or LWPOLYLINEs, in a mirrored or other extrusion, on paper space or inside
// blocks cannot be constrained.
//
// Ops (one undo step each; ids of constraints are the handles of their records, returned in Patch.Added):
//
//	{"op":"addConstraint","type":"horizontal","refs":[{"id":"A"}]}
//	{"op":"addConstraint","type":"distance","refs":[{"id":"A","part":"end"},{"id":"B","part":"start"}],"value":50}
//	{"op":"setConstraint","ids":["1F"],"value":60}          the value of a dimension; the group is solved again
//	{"op":"deleteConstraint","ids":["1F"]}
//	{"op":"solve"}                                          solves every group again (after a file was changed elsewhere)
//	{"op":"solve","drag":{"id":"A","part":"end","x":30,"y":20}}   takes the point there and lets the rest follow: held at
//	    (x, y) when the constraints allow it, otherwise pulled back to the nearest place that satisfies them
//
// addConstraint solves the connected group at once; a constraint that would make the group over-constrained
// (redundant, even if consistent) or in conflict is not applied and the error, with the stable code
// constraint-conflict, lists the constraints involved; a group that does not converge within the limits
// fails with constraint-unsolved and nothing changes. After every other op of an Apply that changes the
// geometry (move, rotate, scale, mirror, setGeometry, stretch, offset, fillet...) the groups it touched are
// solved: what the ops set is held where they put it (a moved point stays at the point), the rest of the
// connected geometry follows, an entity on a locked layer does not move; an edit that cannot be satisfied (a
// fixed line moved, a horizontal line rotated) fails the whole Apply with constraint-conflict and nothing is
// applied. Erasing, trimming, breaking or exploding an entity takes its constraints away in the same step
// (Patch.RemovedConstraints; undo brings them back). Patch.Constraints says that the list changed.
//
// CadAPI.Constraints returns {constraints: [{id, type, refs, value, reference, state, reason}], components: [{entities,
// constraints, dof, status, redundant, conflicting}]}. state is ok, redundant (adds nothing; consistent),
// conflict, orphan (an entity it names is gone: kept in the file, ignored by the solver, shown without a
// reference), unsupported (a type, part or entity the solver does not handle, or a record of another format:
// kept, ignored), reference or over-limit. status of a component is under, full, over, conflict or unsolved; dof
// is the unknowns left minus the rank of the Jacobian. A line has four unknowns, a circle three, an arc five, a
// point two, a polyline two for each vertex.
//
// Limits: 10000 constraints in a drawing (the rest of a file's records are kept and not read), 8 references
// each, 2000 unknowns in a group, 100 iterations, values finite and within 1e12, 4096 vertices of a polyline.
// The work of a solve is counted, not timed (100 million matrix updates), and a solve over it is unsolved.
// Not done: the 3D constraints, constraints inside blocks, symmetric, midpoint and smooth, automatic
// inference of constraints, tables of variables, the ends of an arc as points; the constraints of AutoCAD
// are neither read nor written (ADR-0085 §2). The solver is package solve.
package cad

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"clarae/apps/desktop/internal/office/cad/dxf"
	"clarae/apps/desktop/internal/office/cad/geom"
	"clarae/apps/desktop/internal/office/cad/rtree"
)

// Limits of ADR-0078 §6.
const (
	MaxEntities = 500_000
	MaxBytes    = 32 << 20
	maxHistory  = 200
)

// Reason codes of a read-only drawing (ADR-0078 §5).
const (
	ReasonBinary   = "binary"
	ReasonSolid3D  = "solid3d"
	ReasonProxy    = "proxy"
	ReasonTooMany  = "too-many-entities"
	ReasonEncoding = "encoding"
	ReasonLegacy   = "legacy"
)

// maxEntities is MaxEntities; a variable so a test can lower it.
var maxEntities = MaxEntities

type layer struct {
	name   string
	obj    *dxf.Object
	aci    int // 1..255
	tc     int // true color or -1
	on     bool
	frozen bool
	locked bool
	ltype  string
	ltU    string // upper case
	lw     int
	sig    uint32
}

func parseLayer(o *dxf.Object) *layer {
	l := &layer{obj: o, name: o.Str(2, "0"), tc: -1, lw: -3, ltype: "CONTINUOUS", on: true}
	fl := o.Int(70, 0)
	l.frozen = fl&1 != 0
	l.locked = fl&4 != 0
	c := o.Int(62, 7)
	if c < 0 {
		l.on = false
		c = -c
	}
	if c < 1 || c > 255 {
		c = 7
	}
	l.aci = c
	if v, ok := o.Get(420); ok {
		l.tc = dxf.ParseInt(v, -1) & 0xFFFFFF
	}
	l.ltype = o.Str(6, "CONTINUOUS")
	l.ltU = strings.ToUpper(l.ltype)
	l.lw = o.Int(370, -3)
	l.sig = mix(contentHash(o), 0x9e3779b9)
	return l
}

func (l *layer) visible() bool { return l.on && !l.frozen }

func (l *layer) rgb() uint32 {
	if l.tc >= 0 {
		return uint32(l.tc) //nolint:gosec // tc is masked to 24 bits when read
	}
	return ACIColor(l.aci)
}

type ltype struct {
	name string
	dash []float64 // alternating on/off lengths; nil for continuous
}

type block struct {
	name  string
	base  geom.Pt
	ents  []*ent
	bbox  geom.BBox
	state uint8 // 0 not computed, 1 computing, 2 done
	hash  uint32
	hs    uint8
	br    string // handle of the block record (the owner of the entities), "" in a file with none

	// A block the editor created (a definition from a selection, an anonymous dimension block) has no
	// objects in the file yet: they are made here and written at the end of the BLOCKS and the
	// BLOCK_RECORD table.
	added      bool
	begin, end dxf.Object
	rec        dxf.Object
}

// Drawing is an open DXF document. It is safe for concurrent use: every method takes its lock.
type Drawing struct {
	mu sync.Mutex

	file    *dxf.File
	version string
	orig    []byte
	origUTF bool // orig is valid text that can be returned as it is

	readOnly   bool
	reasonCode string
	reason     string
	closed     bool

	ents    map[string]*ent
	byRid   []*ent
	tree    *rtree.Tree
	seed    uint64
	modelBR string           // handle of the *Model_Space block record
	inf     map[int]struct{} // rids of the construction lines (XLINE, RAY): outside the R-tree, see infinite.go

	layers    []*layer
	layerDups map[int]bool      // index in the TABLES section of the LAYER records that repeat a name
	layerIdx  map[string]int    // upper-case name -> index
	lmemo     map[string]*layer // layerFor's cache by the name as written; reset when a layer changes
	ltypes    map[string]*ltype
	ltNames   []string
	blocks    map[string]*block
	clayer    string
	units     int
	ltscale   float64
	hdrExt    geom.BBox

	// Wave 3 of the editor: dimension styles (the DIMSTYLE records by upper-case name), the current one
	// ($DIMSTYLE) and the one the file had; the handle of the BLOCK_RECORD table; the blocks created
	// by the editor in order; the draw order keys (see draworder.go).
	dimStyles   map[string]*dxf.Object
	dimNames    []string
	dimCur      string
	dimOrig     string
	brTable     string
	blockAt     map[int]*block // the block read from the BEGIN object at this index of the BLOCKS section
	dimUse      map[string]int // see dimUseIdx
	dimInBlocks int
	anonNext    int
	addedBlocks []*block
	ord         map[int]float64

	styles   []Style
	styleLW  []int16 // the line weight of styles[i] as the file says it (hundredths of a mm, -3 default)
	styleIdx map[styleKey]int
	epoch    uint32

	// The layouts (ADR-0084): the state read from the file and the current one.
	lay, layOrig *layoutSet

	// The parametric constraints (ADR-0085): the state read from the file and the current one; whether the
	// file holds constraints of AutoCAD (ASSOC objects), which are kept and not applied.
	cons, consOrig *conSet
	assoc          bool

	hist     []*step
	pos      int
	cleanPos int // the history position the document was opened at; -1 once that step is dropped
	rec      *step

	view struct {
		q     ViewportQuery
		valid bool
	}
}

// Kind is the kind of the session in the registry of the office module.
func (d *Drawing) Kind() string { return "cad" }

// Close releases the model.
func (d *Drawing) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed = true
	d.file, d.ents, d.byRid, d.tree, d.blocks, d.hist, d.orig = nil, nil, nil, nil, nil, nil, nil
	return nil
}

// ErrClosed is returned by a method called after Close.
var ErrClosed = errors.New("no-session: the drawing is closed")

// OpenText opens a DXF given as text (already decoded: ReadNote's result).
func OpenText(text string) (*Drawing, error) {
	f, err := dxf.Parse(text, dxf.Limits{MaxBytes: MaxBytes})
	if err != nil {
		return nil, wrapOpen(err)
	}
	d := &Drawing{orig: []byte(text), origUTF: true}
	if dxf.VersionNumber(f.Version()) < 1021 && !utf8.ValidString(text) {
		d.origUTF = false
	}
	note := ""
	if dxf.VersionNumber(f.Version()) < 1021 && strings.ContainsRune(text, utf8.RuneError) {
		note = "the text holds characters that could not be decoded"
	}
	return d.load(f, note)
}

// OpenBytes opens a DXF from its bytes: ASCII with a code page, UTF-8 or binary.
func OpenBytes(data []byte) (*Drawing, error) {
	f, lossy, err := dxf.ParseBytes(data, dxf.Limits{MaxBytes: MaxBytes})
	if err != nil {
		return nil, wrapOpen(err)
	}
	d := &Drawing{orig: data}
	d.origUTF = utf8.Valid(data) && !f.Binary
	return d.load(f, lossy)
}

func wrapOpen(err error) error {
	if errors.Is(err, dxf.ErrTooLarge) {
		return err
	}
	var de *dxf.Error
	if errors.As(err, &de) {
		return err
	}
	return fmt.Errorf("invalid-document: %w", err)
}

// New returns a new empty drawing (AC1032, layer 0, millimetres).
func New() *Drawing {
	text, _ := dxf.Write(newSkeleton(skeletonOptions{Units: 4}))
	d, err := OpenText(text)
	if err != nil {
		panic("cad: the blank drawing does not load: " + err.Error()) // cannot happen: a test covers it
	}
	d.orig = nil // a new drawing has no source: it is always written
	return d
}

func (d *Drawing) setReadOnly(code, reason string) {
	if !d.readOnly {
		d.readOnly, d.reasonCode, d.reason = true, code, reason
	}
}

func (d *Drawing) load(f *dxf.File, lossy string) (*Drawing, error) {
	d.version = f.Version()
	d.ents = map[string]*ent{}
	d.layerIdx = map[string]int{}
	d.ltypes = map[string]*ltype{}
	d.blocks = map[string]*block{}
	d.inf = map[int]struct{}{}
	d.styleIdx = map[styleKey]int{}
	d.ltscale = 1
	d.hdrExt = geom.EmptyBox()
	d.units = 0
	d.clayer = "0"
	d.blockAt = map[int]*block{}
	d.dimStyles = map[string]*dxf.Object{}
	d.dimCur, d.dimOrig = "Standard", "Standard"
	if f.Binary {
		d.setReadOnly(ReasonBinary, "a binary DXF is read-only")
	}
	if lossy != "" {
		d.setReadOnly(ReasonEncoding, "the text could not be decoded faithfully: "+lossy)
	}
	vn := dxf.VersionNumber(d.version)
	if vn > 1032 {
		d.setReadOnly(ReasonLegacy, "unsupported DXF version "+d.version)
	}
	if !f.Binary && lossy == "" && vn > 0 && vn < 1012 {
		if nf, err := modernize(f); err == nil {
			f = nf
		} else {
			d.setReadOnly(ReasonLegacy, "this old DXF version holds entities the editor cannot convert: "+err.Error())
		}
	}
	d.file = f
	d.readHeader()
	d.readTables()
	d.readBlocks()
	d.readEntities()
	d.readSortTable()
	if _, ok := d.layerIdx["0"]; !ok {
		// Every layer lookup and every new entity relies on layer 0: without its table the drawing
		// can be shown but not edited (a write could not add layers to a table that is not there).
		d.setReadOnly(ReasonLegacy, "the drawing has no layer 0")
	}
	d.styles = []Style{}
	d.styleLW = nil
	d.readLayouts()
	d.readConstraints()
	return d, nil
}

func (d *Drawing) readHeader() {
	f := d.file
	if v, ok := f.HeaderString("$CLAYER"); ok && v != "" {
		d.clayer = v
	}
	if v, ok := f.HeaderString("$DIMSTYLE"); ok && v != "" {
		d.dimCur, d.dimOrig = v, v
	}
	if v, ok := f.HeaderString("$INSUNITS"); ok {
		d.units = dxf.ParseInt(v, 0)
	}
	if v, ok := f.HeaderString("$LTSCALE"); ok {
		if x := dxf.ParseFloat(v, 1); x > 0 {
			d.ltscale = x
		}
	}
	if v, ok := f.HeaderString("$HANDSEED"); ok {
		if n, err := strconv.ParseUint(strings.TrimSpace(v), 16, 64); err == nil {
			d.seed = n
		}
	}
	mn, ok1 := f.HeaderVar("$EXTMIN")
	mx, ok2 := f.HeaderVar("$EXTMAX")
	if ok1 && ok2 && len(mn) >= 2 && len(mx) >= 2 {
		lo := geom.Pt{X: dxf.ParseFloat(mn[0].Value, 0), Y: dxf.ParseFloat(mn[1].Value, 0)}
		hi := geom.Pt{X: dxf.ParseFloat(mx[0].Value, 0), Y: dxf.ParseFloat(mx[1].Value, 0)}
		// AutoCAD writes 1e20 / -1e20 for an empty drawing.
		if lo.X <= hi.X && lo.Y <= hi.Y && abs(lo.X) < 1e15 && abs(hi.X) < 1e15 && abs(lo.Y) < 1e15 && abs(hi.Y) < 1e15 {
			d.hdrExt = geom.BoxOf(lo, hi)
		}
	}
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func (d *Drawing) readTables() {
	sec := d.file.Section("TABLES")
	if sec == nil {
		return
	}
	table := ""
	for i := range sec.Objects {
		o := &sec.Objects[i]
		switch o.Type() {
		case "TABLE":
			table = strings.ToUpper(o.Str(2, ""))
		case "ENDTAB":
			table = ""
		case "LAYER":
			if table == "LAYER" {
				l := parseLayer(o)
				key := strings.ToUpper(l.name)
				if _, dup := d.layerIdx[key]; dup {
					// A repeated layer: the first one wins and the record stays in the file, where
					// the table rewrite of an edit keeps it as it is.
					if d.layerDups == nil {
						d.layerDups = map[int]bool{}
					}
					d.layerDups[i] = true
					continue
				}
				d.layerIdx[key] = len(d.layers)
				d.layers = append(d.layers, l)
			}
		case "LTYPE":
			if table == "LTYPE" {
				name := o.Str(2, "")
				lt := &ltype{name: name}
				// Elements: 49 is the length; a complex element (74 with text or shape) carries a
				// 49 as well, which is kept as a gap of that size (the text is not drawn).
				lt.dash = o.Floats(49)
				d.ltypes[strings.ToUpper(name)] = lt
				d.ltNames = append(d.ltNames, name)
			}
		case "BLOCK_RECORD":
			if table == "BLOCK_RECORD" && strings.EqualFold(o.Str(2, ""), "*Model_Space") {
				d.modelBR = o.Handle()
			}
		case "DIMSTYLE":
			if table == "DIMSTYLE" {
				key := strings.ToUpper(o.Str(2, ""))
				if _, dup := d.dimStyles[key]; !dup && key != "" {
					d.dimStyles[key] = o
					d.dimNames = append(d.dimNames, o.Str(2, ""))
				}
			}
		}
		if o.Type() == "TABLE" && table == "BLOCK_RECORD" {
			d.brTable = o.Handle()
		}
	}
}

func (d *Drawing) readBlocks() {
	sec := d.file.Section("BLOCKS")
	if sec == nil {
		return
	}
	var cur *block
	for i := range sec.Objects {
		o := &sec.Objects[i]
		switch o.Type() {
		case "BLOCK":
			cur = &block{name: o.Str(2, ""), base: pt(o, 10, 20), bbox: geom.EmptyBox(), br: o.Str(330, "")}
			d.blocks[strings.ToUpper(cur.name)] = cur
			d.blockAt[i] = cur
		case "ENDBLK":
			cur = nil
		default:
			if cur != nil {
				cur.ents = append(cur.ents, d.newEnt(o))
				d.checkReadOnlyType(o.Type())
			}
		}
	}
}

func (d *Drawing) newEnt(o *dxf.Object) *ent {
	e := &ent{obj: o, kind: kindOfObject(o), layer: o.Str(8, "0"), bbox: geom.EmptyBox()}
	e.handle = o.Handle()
	e.paper = o.Int(67, 0) == 1
	return e
}

func (d *Drawing) checkReadOnlyType(t string) {
	switch t {
	case "3DSOLID", "BODY", "REGION", "MESH", "SURFACE", "EXTRUDEDSURFACE", "LOFTEDSURFACE", "REVOLVEDSURFACE", "SWEPTSURFACE", "PLANESURFACE", "NURBSURFACE":
		d.setReadOnly(ReasonSolid3D, "the drawing holds 3D solids or meshes ("+t+")")
	case "ACAD_PROXY_ENTITY":
		d.setReadOnly(ReasonProxy, "the drawing holds proxy entities of a third-party application")
	}
}

func (d *Drawing) readEntities() {
	sec := d.file.Section("ENTITIES")
	if sec == nil {
		sec = &dxf.Section{Name: "ENTITIES"}
		d.file.Sections = append(d.file.Sections, sec)
	}
	// Seed the handle allocator above every handle in the file.
	maxH := d.maxHandle()
	if d.seed <= maxH {
		d.seed = maxH + 1
	}
	if len(sec.Objects) > maxEntities {
		d.setReadOnly(ReasonTooMany, fmt.Sprintf("the drawing has more than %d entities", maxEntities))
	}
	items := make([]rtree.Item, 0, len(sec.Objects))
	d.byRid = make([]*ent, 0, len(sec.Objects))
	for i := range sec.Objects {
		o := &sec.Objects[i]
		d.checkReadOnlyType(o.Type())
		e := d.newEnt(o)
		if e.handle == "" || d.ents[e.handle] != nil {
			e.handle = d.newHandle()
			setHandle(o, e.handle)
		}
		e.rid = len(d.byRid)
		d.byRid = append(d.byRid, e)
		d.ents[e.handle] = e
		d.computeBBox(e)
		if e.infinite() {
			if !e.paper {
				d.inf[e.rid] = struct{}{}
			}
		} else if !e.paper && e.bbox.Finite() {
			items = append(items, rtree.Item{ID: e.rid, Rect: toRect(e.bbox)})
		}
	}
	d.tree = rtree.BulkLoad(items)
}

func setHandle(o *dxf.Object, h string) {
	if i := o.Index(5, 0); i >= 0 {
		o.Pairs[i].Value = h
		return
	}
	o.Pairs = append(o.Pairs, dxf.Pair{})
	copy(o.Pairs[2:], o.Pairs[1:])
	o.Pairs[1] = dxf.Pair{Code: 5, Value: h}
}

func toRect(b geom.BBox) rtree.Rect {
	return rtree.Rect{MinX: b.MinX, MinY: b.MinY, MaxX: b.MaxX, MaxY: b.MaxY}
}

// maxHandle scans the file for the largest handle (codes 5 and 105 of every object).
func (d *Drawing) maxHandle() uint64 {
	var m uint64
	scan := func(o *dxf.Object) {
		for i := range o.Pairs {
			if c := o.Pairs[i].Code; c == 5 || c == 105 {
				if n, err := strconv.ParseUint(strings.TrimSpace(o.Pairs[i].Value), 16, 64); err == nil && n > m && n < 1<<62 {
					m = n
				}
			}
		}
	}
	for _, s := range d.file.Sections {
		if s.Name == "HEADER" {
			continue
		}
		for i := range s.Objects {
			scan(&s.Objects[i])
			for j := range s.Objects[i].Sub {
				scan(&s.Objects[i].Sub[j])
			}
		}
	}
	return m
}

func (d *Drawing) newHandle() string {
	if d.seed == 0 {
		d.seed = 1
	}
	h := strings.ToUpper(strconv.FormatUint(d.seed, 16))
	d.seed++
	return h
}

// ---- queries on the model ----

func (d *Drawing) layerFor(name string) *layer {
	if l, ok := d.lmemo[name]; ok {
		return l
	}
	var l *layer
	if i, ok := d.layerIdx[strings.ToUpper(name)]; ok {
		l = d.layers[i]
	}
	if d.lmemo == nil {
		d.lmemo = map[string]*layer{}
	}
	d.lmemo[name] = l
	return l
}

// modelEntities is the number of entities in model space.
func (d *Drawing) modelEntities() int {
	n := 0
	for _, e := range d.byRid {
		if e != nil && !e.paper {
			n++
		}
	}
	return n
}

// extents is the box of the model: the entities, and the header's extents for what has none (a
// solid the engine does not draw).
func (d *Drawing) extents() geom.BBox {
	b := geom.EmptyBox()
	if r, ok := d.tree.Bounds(); ok {
		b = geom.BBox{MinX: r.MinX, MinY: r.MinY, MaxX: r.MaxX, MaxY: r.MaxY}
	}
	if d.readOnly && d.reasonCode == ReasonSolid3D {
		b = b.Union(d.hdrExt)
	}
	if b.Empty() {
		b = d.hdrExt
	}
	return b
}

func (d *Drawing) layerInfos() []LayerInfo {
	out := make([]LayerInfo, len(d.layers))
	for i, l := range d.layers {
		out[i] = LayerInfo{Name: l.name, Color: l.aci, TrueColor: l.tc, RGB: l.rgb(), Linetype: l.ltype, Lineweight: l.lw,
			Visible: l.on && !l.frozen, Frozen: l.frozen, Locked: l.locked, Current: strings.EqualFold(l.name, d.clayer)}
	}
	return out
}

// Info summarizes the drawing.
func (d *Drawing) Info() (Info, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return Info{}, ErrClosed
	}
	return d.info(), nil
}

func (d *Drawing) info() Info {
	return Info{
		Version: d.version, WriteVersion: d.writeVersion(), ReadOnly: d.readOnly, ReasonCode: d.reasonCode, Reason: d.reason,
		Layers: d.layerInfos(), Linetypes: append([]string(nil), d.ltNames...), Extents: extentsOf(d.extents()),
		Entities: d.modelEntities(), Units: d.units, CurrentLayer: d.clayer, Dirty: !d.pristine(),
		Blocks: d.blockInfos(), DimStyles: d.dimStyleInfos(), DimStyle: d.dimCur, HatchPatterns: append([]string(nil), hatchPatternNames...),
		Layouts: d.layoutInfos(), PaperSizes: PaperSizes, Warnings: d.warnings(),
	}
}

// warnings are the notices of Info: "autocad-constraints" when the file holds constraints or associations
// of AutoCAD (ASSOC objects), which are kept but not applied: moving geometry here may leave AutoCAD to
// recompute it.
func (d *Drawing) warnings() []string {
	if d.assoc {
		return []string{"autocad-constraints"}
	}
	return nil
}

// pristine reports whether the drawing is what it was opened as.
func (d *Drawing) pristine() bool { return d.orig != nil && d.pos == d.cleanPos }

func (d *Drawing) writeVersion() string {
	vn := dxf.VersionNumber(d.version)
	switch {
	case vn >= 1015 && vn <= 1032:
		return d.version
	case vn >= 1012 && vn < 1015:
		return "AC1015"
	}
	return "AC1032"
}

func (d *Drawing) sortedEnts() []*ent {
	out := make([]*ent, 0, len(d.ents))
	for _, e := range d.byRid {
		if e != nil {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		ki, kj := d.drawKey(out[i].rid), d.drawKey(out[j].rid)
		if ki != kj {
			return ki < kj
		}
		return out[i].rid < out[j].rid
	})
	return out
}
