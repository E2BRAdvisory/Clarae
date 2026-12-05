# Slide deck model (ADR-0077, ADR-0080)

`OpenPptx` returns a `Deck`; the frontend edits it and hands the whole deck back to `SavePptx`
(JSON, field names as below). Go types: `model.go`. All geometry is in EMU, rotation in 60000ths of a
degree, font sizes in hundredths of a point, colors `#RRGGBB`.

## What is read-only

`theme` (changed only by the theme operations below), `derived`, `slide.info` (transition and builds), the slide
size, and the `shapes` and `placeholders` of a master and of its layouts (context for drawing). A master and its
layouts are edited through `tree`, `textStyles`, `background` and the `layouts` list (see "Masters and layouts").

## Identity and diffing

- `slide.id` is `<part name>#<sldId>`, stable while the file is open. A slide whose id the file does
  not know is **new**; it is created on `layoutId` (with the layout's empty placeholders when it has no
  shapes), or as a copy of `duplicateOf` (a slide id) when that is set: the copy starts from the
  original part (transition, animations, charts, notes) and the shapes in the model are applied on top.
- `shape.id` is the cNvPr id, unique in the slide (0 or missing on a new shape: the engine assigns one).
  A file whose ids are missing, not positive or repeated is read with them renumbered; when the slide is
  patched the numbers are written into the file, so file and model agree afterwards.
  The order of `shapes` is the z-order. A shape the model omits is deleted.
- At save the engine compares each slide with the model it read at open (canonical JSON, nulls and empty
  arrays ignored, `derived`/`info` ignored). **An unchanged slide is copied byte for byte.** A changed one
  is patched in its XML: only the fields that differ from the original model are written, everything else
  (extLst, transitions, timing, vendor attributes, run properties the model does not carry) stays.
- After a save the session continues from the file written. `SavePptx` returns `slideIds` and `deck`,
  the deck read back from the file written: the frontend **adopts it** (at least the slide and shape ids)
  instead of keeping its own model, because renumbered and newly assigned shape ids live only there.
- The session keeps, for its whole life, the parts a save dropped (slide XML and relationships, notes,
  charts, media; up to 256 MiB). When the id of a deleted slide comes back in the deck (the frontend's
  undo after an autosave), the slide is restored from those parts with the same id (part name and
  `sldId` when free), its shapes and relationships intact, and the model is applied on top as for an
  existing slide. Slide-jump links to slides deleted in the meantime are dropped. A shape deleted from a
  slide that stays leaves its relationships (chart, diagram, picture) in the slide; an `opaque` shape that
  returns with exactly those relationship ids takes them over again. A copy pasted on another slide is
  still refused.
- Deleting a slide drops, from the slides that stay, the slide-jump relationships to it and the
  `a:hlinkClick`/`a:hlinkHover` that used them (the run text stays), so the deleted slide and its
  notes, charts and media do not remain in the file.

## Shapes

`kind` is one of:

| kind          | fields                                                                                   | notes                                                                                                                                                                                                                                                                                             |
| ------------- | ---------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `textbox`     | `xfrm`, `text`, `fill`, `line`, `geom`                                                   | `txBox` shapes                                                                                                                                                                                                                                                                                    |
| `placeholder` | `ph{type,idx}`, `text`, `xfrm`?                                                          | no `xfrm`: geometry inherited, see `derived.xfrm`                                                                                                                                                                                                                                                 |
| `shape`       | `geom`, `adj`, `fill`, `line`, `text`                                                    | any preset of ECMA-376 (ST_ShapeType, 186 names: rect, star6, cloud, flowChartDecision, bentConnector3...) with its adjust values; connectors (`p:cxnSp`) with a preset are shapes too                                                                                                            |
| `picture`     | `picture{rId,alt,crop,media}`                                                            | `media` (png, jpeg, gif; base64) adds an image, or replaces the image of a picture the file has (the geometry stays); `crop` is written; `ReadMedia` returns the bytes of `rId`                                                                                                                   |
| `table`       | `table{cols,rows[{h,cells[{text,gridSpan,rowSpan,hMerge,vMerge,fill,borders}]}]}`        | rows and columns can be added and removed; cells have a fill and borders; a merge is written with the spans                                                                                                                                                                                       |
| `group`       | `children`, `xfrm` with `chX,chY,chCx,chCy`                                              | moving a group keeps its child space; groups are created and dissolved (see below)                                                                                                                                                                                                                |
| `media`       | `media{kind,rId,embedRId,posterRId,contentType,name,size,alt,trim,playback,new}`, `xfrm` | an embedded video or audio, see "Media" below                                                                                                                                                                                                                                                     |
| `opaque`      | `opaque{label,raw}`, `xfrm`                                                              | charts, SmartArt, OLE, media the model cannot read whole (linked, partial), custom geometry, unsupported presets, connectors with bends, `mc:AlternateContent`. Move and resize only. `raw` is self-contained XML; a pasted copy on another slide is refused when it points at parts of its slide |

Text: `text{paragraphs[{runs[], align, level, bullet, marL, indent, lineSpacing, spaceBefore, spaceAfter}], autofit, anchor, wrap}`.
`lineSpacing` (`a:lnSpc`), `spaceBefore` (`a:spcBef`) and `spaceAfter` (`a:spcAft`) are `{pct}` (thousandths of a
percent of the line, 100000 is single spacing; `spcPct`) or `{pts}` (hundredths of a point; `spcPts`), exactly one
of the two; absent is inherited, null removes it. The rest of `a:pPr` stays. A run is
`{text}`, `{break:true}` or `{field,text}`, with optional `bold italic underline strike` (tri-state:
absent inherits), `color{hex,scheme}`, `size`, `font`. A newline inside `text` is written as a break.
A color with a `scheme` and the `hex` it resolves to is kept as a theme color; a different `hex` becomes
sRGB.

`derived.levels[0..8]` is the style a placeholder inherits per outline level (presentation defaults,
master text styles, master and layout placeholders, the shape's own list style), with theme fonts and
colors resolved. A level carries `lineSpacing`, `spaceBefore` and `spaceAfter` (the `Spacing` of a paragraph:
`{pct}` or `{pts}`) when one of those layers sets them; a paragraph that has none of its own uses them.

## Fills, lines, colors (ADR-0080)

- `color{hex,scheme,alpha}`: `alpha` is the opacity in thousandths of a percent (100000 opaque, 0
  transparent), absent when the file has none. Changing only the alpha of a color keeps the color element
  of the file with its modifiers (lumMod, satMod...).
- `fill{type}`: `none`, `solid` (`color`), `gradient` (`gradient`), `other` (picture, pattern, group fill, and a
  gradient the model cannot carry whole: a stop whose color is not sRGB/theme/system/preset, fewer than 2 stops. It
  is kept as it is and not editable). A gradient that was `other` before ADR-0080 now reads as `gradient`.
- `gradient{kind,angle,scaled,rotWithShape,focus,stops[{pos,color}]}`: `kind` is `linear` (`angle` in 60000ths
  of a degree, clockwise from the x axis), `radial` (circle), `rect` or `shape`; `focus` is the
  `a:fillToRect` `{l,t,r,b}` in thousandths of a percent (absent: the center); `pos` is 0..100000, 2 to 256
  stops. On a save the stops that did not change keep their element, and `flip` and `a:tileRect` of the file stay.
- `line{none,color,width,dash,cap,join,head,headW,headLen,tail,tailW,tailLen}`: `cap` flat|rnd|sq, `join`
  round|bevel|miter, `head`/`tail` none|triangle|stealth|diamond|oval|arrow, the sizes sm|med|lg. The line
  opacity is `color.alpha`. Values outside these sets are refused (`invalid-document:`).
- `adj[{name,val,fmla}]`: the `a:gd` of the preset. `val` for the usual `val N` formula, `fmla` for any
  other. Changing `geom` without changing `adj` clears the adjust values (they belong to the old preset).
- `slide.background`: `solid`, `gradient`, `none`; null inherits (removes `p:bg`). `slide.hidden` is written.
- `picture.crop{l,t,r,b}` in thousandths of a percent; null or all zero removes it. `picture.media` on a
  picture the file has changes the image and keeps position, size, crop and effects; the old image leaves
  the file when nothing else uses it, but the session keeps the relationship and the part: a later deck that
  gives the picture its old `rId` (the frontend's undo) restores both (same id when free). `picture.rId` set to another image relationship of the slide does the same.

## Layout change and reset (ADR-0080)

- `slide.layoutId` set to another layout of the file repoints the slide and keeps every shape. Each
  placeholder takes the `type` and `idx` of the placeholder of the new layout it matches (same index within
  the same class, else same type) so that it inherits position and formatting from it; one with no
  counterpart stays as it is. No placeholder is added or removed: the frontend adds the empty ones of the new
  layout (`layout.placeholders`) as new shapes if it wants them. A `ph` the model changes on a shape is
  written as it is.
- `slide.reset: true` (write-only, never read) restores the placeholders that have a counterpart in the layout
  or the master: the `a:xfrm`, fill, outline and effects, the body settings (insets, anchor, wrap, autofit),
  the shape list style, and the paragraph and character formatting written on the paragraphs (alignment,
  margins, bullets, spacing; size, bold, italic, underline, color, font...). The text and the other shapes
  stay.

## Groups

The shapes of a group are in its child space (`xfrm.chX,chY,chCx,chCy`). A group without `ch*` on a new group
maps its children one to one. **Grouping**: put the shapes in the `children` of a new group (id not used in
the slide) and leave their transforms in slide space: the elements of the file move into the new group with
everything the model does not carry (effects, styles, extensions). **Ungrouping**: delete the group and put its
children in the list of the slide (or of the group above). A child that leaves a group with a transform
unchanged from what was read is converted by the engine into the space it lands in (offset, scale, flips and
rotation of the groups it leaves, applied from the inside out), so it stays where it was drawn; a transform
the model changed is written as given. A shape moved **into** an existing group must be given in that group's
child space by the model.

## Table cells

`cell.text` is a full text body (`paragraphs[]` with `runs[]`, `align`, `level`, `bullet`, `marL`, `indent`,
spacing; run `bold italic underline strike color size font`; `anchor`) written as `a:txBody` of the cell by the
same code as a shape's text: the cell's other XML (`a:tcPr`, row and column ids, extension lists) stays, and a
new row or column clones a cell. Run and paragraph formatting is a diff against what the cell had.

`cell.fill` (the fill types above) and `cell.borders{l,r,t,b,tlToBr,blToTr}` (each a `line`; `{none:true}` is a
cell border switched off) are `a:tcPr`. A merge: `gridSpan`/`rowSpan` on the first cell, `hMerge`/`vMerge` on the
cells it covers (with an empty text); a split clears them. A cell added by a new row or column starts without
the fill and borders of the cell it was cloned from only if the model leaves them out.

## Comments (ADR-0080, M45)

`slide.comments[]` is `{id, author, date, text, parentId, done, anchor}`: `id` a string (a GUID in braces for
modern comments, `legacy-<authorId>-<idx>` for a legacy one); `author` the display name; `date` an RFC 3339 UTC time
(`2026-12-05T10:00:00.000Z`, empty on a new comment means now); `text` plain text, paragraphs separated by a
newline; `parentId` the id of the comment it answers (a thread has one level: a reply to a reply attaches to the
first comment; a reply follows its thread in the list); `done` the resolved status of a thread (on its first
comment); `anchor` `{shapeId}` (the cNvPr id of a shape of the slide) or `{x,y}` (EMU, slide space), absent when
the comment has no anchor. A reply has neither `done` nor `anchor` of its own.

- **Read**: modern comments (`ppt/comments/modernComment_*.xml`, `ppt/authors.xml`, namespace
  `http://schemas.microsoft.com/office/powerpoint/2018/8/main`, `status` resolved/closed is `done`) and legacy ones
  (`ppt/comments/commentN.xml`, `ppt/commentAuthors.xml`; position in 1/576 inch converted to EMU; PowerPoint 2013
  threads from `p15:threadingInfo`; no `done`). A slide is always read with `comments: []` at least. At most 5000
  comments are read per slide; a slide with more is read cut and its comments are never rewritten (a change is
  refused with `unsupported:`).
- **Write**: a slide's comments are written only when the list differs from the one read. A save **writes the
  modern format** (it holds replies, status and anchors, which the legacy one does not). A comment the slide's
  modern part already has is edited in place (only the fields that changed: author, date, status, text, anchor,
  replies; the rest of its element, rich text and extension lists included, stays). **Legacy comments are
  converted**: when the comments of a slide that has a legacy part change, all of them (author, date, text,
  position, thread) are written as new modern comments with GUID ids and the legacy part leaves the slide (the
  legacy extension elements are not carried over; nothing is converted while the comments are unchanged). A new
  comment's id may be anything unused in the slide or empty; it is replaced by a GUID and the `parentId` that named
  it follows. A new author gets a GUID in `ppt/authors.xml` (created when missing). The slide gets the
  `p14:creationId` the modern markers need, and a shape that has a comment gets its `a16:creationId`, when they are
  missing. Authors are matched by display name.
- **Absent vs empty**: a slide in the saved deck with **no `comments` field** leaves the comments of the file as
  they are (a client that does not know them cannot delete them); `comments: []` deletes them all and their part.
- **Refused** (`invalid-document:`): a comment with no text, over 32 KiB of text, an author name over 256 bytes, a
  repeated id, a reply to an unknown comment or a cycle, a date that is not RFC 3339, an anchor on a shape that is
  not on the slide.
- A duplicated slide (`duplicateOf`) starts without comments (their markers name the original slide); the ones in
  its model are written as its own. Deleting a slide keeps its comment parts in the session grave for undo.
- The `saveDeck` result carries the ids as written: **adopt the deck read back**.

## Themes (ADR-0080, M45)

`deck.theme` is `{name, preset, majorFont, minorFont, colors}`: the theme of the first master (`name` is
`a:theme/@name`; `colors` has the 12 scheme colors `dk1 lt1 dk2 lt2 accent1..accent6 hlink folHlink`; `preset` is the
id of the built-in theme whose colors and fonts these are exactly, else absent). Three operations change the file
the session holds, in the theme part of **every slide master** (the notes and handout masters keep theirs), and return
the new file and the deck read back; slides that use scheme colors and theme fonts follow, sRGB colors and named
typefaces do not. They work on the saved file: **save first**, then call, then adopt the returned deck (unsaved edits
are not carried, and the resolved `hex` of scheme colors changes). They fail with `read-only:` on a protected deck.

- `ApplyTheme(id)`: one of the four built-in themes (`ThemePresets()`; original to Clarae): `aurora` (blues and teal,
  Georgia/Verdana), `terra` (earth tones, Palatino Linotype/Trebuchet MS), `granite` (neutral with a red accent,
  Arial), `meadow` (greens, Verdana/Georgia). Sets the 12 colors, the major and minor Latin typeface, and the names of
  the theme, color scheme and font scheme. The format scheme (fills, lines, effects) and the color map are left as
  they are, so all four have a light background (`lt1`) and dark text (`dk1`).
- `SetThemeColors({name: "#RRGGBB"})`: some of the 12 colors; the others stay and an unchanged color keeps its
  element (a system color stays one). The color scheme is renamed `Custom`.
- `SetThemeFonts(major, minor)`: the heading and body Latin typeface; an empty one stays; the font scheme is renamed
  `Custom`. A name is at most 64 bytes without control characters.

## Charts (ADR-0081, deck part)

A `p:graphicFrame` whose `a:graphicData` is of the chart namespace, with a `c:chart r:id` that names an internal chart
part that parses (package `internal/office/chart`), is a shape of `kind: "chart"` (it used to be `opaque` with the label `chart`).
One that does not parse, links outside, or is the 501st of a slide stays `opaque` and is kept as it is.

`chart`: `{rId, kind, title, catTitle, valTitle, legend, drawn, editable, reason, workbook, table, model}`.

- `kind`: `column`, `columnStacked`, `columnPercent`, `bar`, `barStacked`, `barPercent`, `line`, `lineMarkers`, `lineStacked`, `area`,
  `areaStacked`, `areaPercent`, `pie`, `doughnut`, `scatter`, `scatterLines`, `scatterSmooth`, `scatterLinesNoMarkers` (the
  editable types, `chart.Types()`); `combo` and `other` are only read. `title`, `catTitle` (first axis), `valTitle` (second),
  `legend` ("" none, `r` `l` `t` `b` `tr`). `drawn`: the interface draws it; `editable`: type and data can change; `reason` says
  why not. `model` is the read-only chart model of package chart (plots, series, axes, data of the cache).
- `table`: the data as a table: `{categories[], series[{name, values[], x[]}]}`, a `null` value is a blank point; for a scatter
  chart `x` holds the X values of each series and there are no categories. Present only when the chart is editable, has one
  plot, an embedded workbook (`workbook: true`) and at most 20000 values. The values are the **cache of the chart part**
  (the spreadsheet engine is not used).
- Written: a change of `kind`, `title`, `catTitle`, `valTitle` or `legend` is a patch of the chart part (what the model does not
  carry stays: styles, colors parts, `c:extLst`, text and shape properties). A change of `table` writes the cells the series
  refer to in the embedded workbook (numbers as values, text as inline strings, the rest of the sheet untouched) and the
  cache of the chart, together: existing series keep their columns (lengthened or cut to the new number of points, the
  cells left over are cleared), new series take the next free columns, series the table drops leave no data behind. It needs
  every series to be a single column of one sheet; otherwise (and for a chart without workbook, a combination, a
  type the editor does not draw) it fails with `unsupported:`; a title or legend change still works. A `null` table changes no data.
- **New chart**: a shape with an `id` the slide does not have and `chart{kind, title?, catTitle?, valTitle?, legend?, table}` (no
  `rId`): a save writes `ppt/charts/chartN.xml`, a minimal embedded workbook `ppt/embeddings/Microsoft_Excel_SheetN.xlsx` with the
  table in `Sheet1` (categories in A, one series per column with its name in row 1; scatter: X and Y column pairs), their content
  types and relationships and the frame. A pie chart has one series; at most 256 series and 20000 values; at most 500
  charts per slide; the presentation may not pass 32 MiB.
- **Paste / copy**: a chart shape whose `rId` is not a chart of the slide and that has a `table` is created as a new chart
  from its fields; without a table it is refused (`unsupported:`). A duplicated slide copies its charts with their workbooks.
- **Delete and undo**: a deleted chart's relationships stay in the slide (like any deleted shape's); sending the shape back with
  its `rId` takes the chart part over again, whatever its `table`.

## Media (ADR-0086, M51)

A `p:pic` with `a:videoFile` or `a:audioFile` whose `r:link` (and the `r:embed` of `p14:media`, when present)
points at an internal part, with a preview image in its `p:blipFill`, is a shape of `kind: "media"` (it used
to be `opaque` with the label `media`). One that is linked to an address (`TargetMode="External"`), has a relationship
that is missing, whose link and embed name different parts, has no preview image, is in a placeholder, is the 65th of
a slide, or is `a:wavAudioFile`/`a:quickTimeFile`, stays `opaque` (label `media`) and is kept as it is.

`media`:

- `kind` `video` | `audio`; `rId` the media file (`r:link`), `embedRId` the same part through `p14:media`,
  `posterRId` the preview image; `contentType`, `name` (file name of the part), `size` (bytes), `alt` (`descr`).
  `PptxAPI.ReadMedia(token, slideId, rId)` returns the bytes of any of the three ids (media files up to 32 MiB;
  `contentType` is the one of the part, or the one the extension says); the frontend plays them with `<video>` and
  `<audio>` (blob URLs) and never decodes them here.
- `trim{startMs,endMs}` is `p14:trim`, read-only: the player starts at `startMs` and stops at `endMs` (0: the end).
  The fade, the bookmarks and every other extension of the `p:pic` are kept untouched by a save.
- `playback{start,loop,volume,muted}` are the options of the `p:video`/`p:audio` node of the slide timing:
  `start` `click` (the shape's click, or the click step of the main sequence) | `auto` (as the slide comes in:
  `withEffect`/`afterEffect` call); `loop` is `repeatCount="indefinite"`; `volume` is in thousandths of a percent
  (0..100000; 50000 when the file says nothing, the default of `p:cMediaNode`; always set when read); `muted`.
  Written: on a media the file has, the changed options touch the media node and the call of that shape only
  (animations and the rest of `p:timing` stay); a change of `start` moves the call (to the end of the main
  sequence for `click`, to the first step for `auto`). The start of a media that an interactive sequence
  calls cannot be changed (`unsupported:`); its volume, loop and mute can. On a write `start: ""` and
  `volume: null` keep what the file has (a new media starts on `click` at full volume, 100000).
- `new` adds a media file to the package (the shape is new: an `id` the slide does not have):
  `new{name,contentType,data,poster{contentType,data}}`, `data` base64. Accepted: video `.mp4`, `.m4v`; audio `.mp3`,
  `.m4a`, `.wav`; the type comes from the extension of `name` (or of `contentType` when `name` has none) and from
  the first bytes (`ftyp`, `ID3` or MPEG sync, `RIFF…WAVE`), never from what the frontend declares; anything else
  (`.webm`, `.ogg`...) is refused with `unsupported:`. `poster` is the preview (png, jpeg or gif, at most 8 MiB); a plain
  gray one is made when it is missing. A save writes `ppt/mediaN.ext`, its content type, a `video`/`audio` and a `media`
  relationship, the preview image, the `p:pic` (with `ppaction://media`) and the timing nodes. At most 64 media per
  slide and 256 per presentation; the presentation may not pass 32 MiB with the new file (`too-large:`).
- Deletion and undo: a deleted media takes its call and node out of `p:timing`; its relationships stay in the slide
  (like the ones of a deleted chart), so that the frontend's undo can send the shape back **without `new`**
  (its `rId`, `embedRId` and `posterRId` name relationships the slide still has) and gets the file, the options and
  the trim back. A shape that names relationships the slide does not have (a copy pasted from another slide) is
  refused: embed it again with `new`.
- Duplicating a slide shares the media parts with the copy (they are not copied).

## Masters and layouts (ADR-0087, M52)

`masters[]`: `{id, name, background, shapes, tree, textStyles, layouts, readOnly}`. A save writes what the model
changes, compared with the file, and only the parts that changed: `p:transition`, `p:timing`, `p:hf`, `p:extLst`,
`mc:AlternateContent`, `p:clrMap`, `p:clrMapOvr` and the vendor extensions stay as they are. A field the frontend
omits (`tree`, `textStyles`, `layouts` null) is not changed, so a frontend that does not know them loses nothing.

- `tree` (master and layout): every shape of the part in z-order, **placeholders included**, in the same shape model
  as a slide's (`placeholder` with `ph{type,idx}`, `xfrm`, `text` as the prompt, `fill`, `line`; also `shape`,
  `picture`, `textbox`...). Edit it like `slide.shapes`: ids are the `cNvPr` ids of the part (unique in it; `0` or
  missing gets a fresh one), absent shapes are deleted, new ones are created, the order is the z-order.
  `shapes` (non-placeholders) and `placeholders` (resolved geometry and levels) stay as read-only context.
- A **new placeholder** of a layout: `type` one of `title`, `ctrTitle`, `subTitle`, `body`, `obj` (or empty), `pic`, `tbl`,
  `dt`, `ftr`, `sldNum` (a master: `title`, `body`, `dt`, `ftr`, `sldNum`); a missing `idx` is given one from 10 up
  that no placeholder of the part has; an `idx` used twice, out of range, or more than 256 placeholders in a layout
  are refused. The slides that use the layout do not get the new placeholder (as in PowerPoint); a placeholder that is
  deleted leaves the slides' placeholders where they are, with their own geometry.
- `background` (master and layout): as a slide's (`null` removes it: the layout then follows the master).
  `layout.showMasterShapes` is written as `showMasterSp`; **send it explicitly** on a new layout (a missing
  value is false).
- `textStyles{title,body,other}`: nine `TextLevel` each (`size`, `bold`, `italic`, `color`, `font`, `align`, `marL`,
  `indent`, `bullet`, `lineSpacing`, `spaceBefore`, `spaceAfter`), written into `a:lvlNpPr` and its `a:defRPr`;
  only the levels and fields that differ from the file are touched (`defTabSz`, `buFont`, `ea`, `cs`... stay). A field set to
  its zero value (`size` 0, `align` "", null pointers) is removed from the level.
- `layouts` is the ordered list of the master's layouts, and a change to it is the layout operation:
  - **rename**: `name` (at most 255 characters, no control characters).
  - **move**: the order of the list is the order of `p:sldLayoutIdLst`; the ids do not change.
  - **add / duplicate**: an entry whose `id` is not a layout of the master, with `duplicateOf` naming a layout of this
    master. The `id` is any text that is not a part of the file (it is only a handle: slides of the same save
    may name the new layout by it in `layoutId`; the deck returned has the real part names). The copy starts from
    the part of its source (extensions, transition, timing, relationships; shared images are not copied) and
    `name` (empty: the source's), `showMasterShapes`, `background` and `tree` are applied on top. The save writes
    `ppt/slideLayouts/slideLayoutN.xml`, its relationships, its content type, the master's relationship and a
    `p:sldLayoutId` with an id from 2^31 up that no master or layout of the file has.
  - **delete**: a layout of the file that the list leaves out. Refused (`invalid-document:`, with the number of slides)
    while a slide of the saved deck uses it, and refused if it would leave the master with no layout. The part,
    relationships, entry and content type go.
  - **undo of a delete**: the deleted layout stays in the session's grave like a deleted slide; an entry with its old
    `id` and no `duplicateOf` brings it back (a new entry and id, the parts it had; undoing the deletion of a slide
    and of its layout in the same save works). Without the grave (a session that ended) it is refused.
  - At most 256 layouts per master are created; a file with more than 64 masters or 1000 layouts does not open
    (`too-large:`). The master of the notes and the handout master are not edited.
- `readOnly` (master and layout): the reason a part is not rewritten (no shape tree, more than 2000 shapes, an
  `p:sldMasterId`/`p:sldLayoutId` out of 2^31..2^32-1 or used twice). A change to it is refused with `read-only:`; slides
  of the deck stay editable.
- Undo/redo: all of it is model state, so the frontend history covers it; the deck returned by a save is what the
  frontend adopts (slides inherit the new geometry and styles through `derived`).

## Transition and builds (read-only)

`slide.info` carries what the file has in `p:transition` and `p:timing`. Neither is ever written by a save: the
XML stays as it is. (`info.animations` stays `true` when the slide has `p:timing`.)

- `info.transition{type,effect,dir,orient,durationMs,advanceOnClick,advanceAfterMs}`: `type` is one of `fade`,
  `push`, `wipe`, `split`, `cover`, `uncover` (`p:pull`), `zoom`, `cut`, `other`. `effect` is the element
  name in the file (`vortex`, `randomBar`...). For an `mc:AlternateContent` the `Fallback` branch gives
  `type`/`dir` and the other branch the `effect` and `p14:dur`. `dir` is the format's `dir` with its default
  (`l` for push/wipe/cover/uncover; `in`/`out` for split and zoom); `orient` horz|vert for split.
  `durationMs` is `p14:dur`, else slow 1000, med 750, fast 500. `advanceOnClick` defaults to true;
  `advanceAfterMs` (`advTm`) is absent when there is no automatic advance. A `p:transition` with no effect is
  `cut`.
- `info.builds[]` is the main sequence in order: `{shapeId, effect, kind, trigger, dir?, delayMs?, durationMs?,
paragraph?, paraStart?, paraEnd?}`. `kind` entr|exit|emph|path; `trigger` click|with|after (clickEffect,
  withEffect, afterEffect); `effect` appear|fade|fly|zoom|wipe|other, inferred from the behaviors of the effect
  (`animEffect` filter, `ppt_x/ppt_y`, `ppt_w/ppt_h`, the visibility `set`); `dir` is the side a fly or a wipe
  starts from (l r u d). `delayMs` is the start delay of the effect; `durationMs` the longest behavior (0 for
  appear). `paragraph` is true when the target is a paragraph range (`paraStart`..`paraEnd`). `shapeId` is the
  `spid` of the file. Interactive sequences, verbs and media calls are not listed (the options of a media are in
  `media.playback`). At most 5000 steps.
- **A shape deleted by a save takes its animations with it** (M45): the effects that target only that shape (or,
  for a group, any shape inside it) leave `p:timing`, and its `p:bldP`/`p:bldGraphic`/`p:bldDgm`/`p:bldOleChart`
  entries leave `p:bldLst`. The timing that stays is kept consistent: a click step left empty goes; when the
  first effect of a click step went, the next effect starts the step (`withEffect`/`afterEffect` becomes
  `clickEffect`, only when the step waits for a click and has no automatic start); a step that went takes its
  time with it (the later steps of the click group start that much earlier); an interactive sequence whose
  trigger shape went, or that has no effect left, goes; with nothing animated any more `p:timing` itself goes.
  A slide that deletes no shape never has its timing touched. Not done: the animation is not restored when
  the frontend's undo brings the shape back (builds are read-only; the shape returns without its effects).

## Example

```json
{
  "slideW": 12192000,
  "slideH": 6858000,
  "theme": {
    "majorFont": "Calibri Light",
    "minorFont": "Calibri",
    "colors": { "dk1": "#000000", "accent1": "#4472C4" }
  },
  "masters": [
    {
      "id": "ppt/slideMasters/slideMaster1.xml",
      "layouts": [
        {
          "id": "ppt/slideLayouts/slideLayout2.xml",
          "name": "Title and Content",
          "type": "obj",
          "showMasterShapes": true,
          "placeholders": [
            { "type": "title", "xfrm": { "x": 838200, "y": 365125, "cx": 10515600, "cy": 1325563 } }
          ]
        }
      ]
    }
  ],
  "slides": [
    {
      "id": "ppt/slides/slide2.xml#257",
      "layoutId": "ppt/slideLayouts/slideLayout2.xml",
      "notes": ["Say hello"],
      "hidden": false,
      "shapes": [
        {
          "id": 2,
          "kind": "placeholder",
          "ph": { "type": "title" },
          "text": { "paragraphs": [{ "runs": [{ "text": "Quarterly review", "bold": true }] }] },
          "derived": {
            "xfrm": { "x": 838200, "y": 365125, "cx": 10515600, "cy": 1325563 },
            "levels": [{ "size": 4400 }]
          }
        },
        {
          "id": 5,
          "kind": "shape",
          "geom": "roundRect",
          "xfrm": { "x": 5000000, "y": 4800000, "cx": 2000000, "cy": 900000, "rot": 900000 },
          "fill": { "type": "solid", "color": { "scheme": "accent1", "hex": "#4472C4" } },
          "line": { "width": 19050, "dash": "dash" }
        },
        {
          "id": 9,
          "kind": "opaque",
          "opaque": { "label": "chart", "raw": "<p:graphicFrame ...>" },
          "xfrm": { "x": 914400, "y": 3000000, "cx": 4000000, "cy": 1700000 }
        }
      ]
    }
  ]
}
```

## Read-only presentations

`OpenPptx` returns `readOnly` with a reason for a modify password (`p:modifyVerifier`) and for a digital
signature (`_xmlsignatures`); `SavePptx` then fails with `read-only:`. `.ppt` and `.odp` fail to open with
`unsupported:`.

## Errors

Prefixes: `invalid-document:`, `read-only:`, `too-large:`, `unsupported:` (classes ErrInvalid,
ErrReadOnly, ErrTooLarge, ErrUnsupported).

## Not carried

Custom shows by name, slide size, new masters and the deletion of masters, the notes and handout masters, hyperlinks, video and audio that are linked or online, the editing of trim and fade, the removal of the file of a deleted media (its relationships stay in the slide, like those of a deleted chart, so the file stays in the package), hyperlinks, text insets and vertical
text, picture and pattern fills (kept, shown as `type: "other"`), gradient lines, custom dashes. Transitions and
animations are kept and read for display (see above), never written. `docProps/app.xml` (slide count, titles) is not refreshed.
