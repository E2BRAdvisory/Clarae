# Slide deck model (ADR-0077)

`OpenPptx` returns a `Deck`; the frontend edits it and hands the whole deck back to `SavePptx`
(JSON, field names as below). Go types: `model.go`. All geometry is in EMU, rotation in 60000ths of a
degree, font sizes in hundredths of a point, colors `#RRGGBB`.

## What is read-only

`theme`, `masters`, `layouts` (and the `shapes` and `placeholders` in them), `derived`, `slide.info`,
`picture.crop`, the slide size. They are context for drawing. Slides are created from a layout, never
edited in it.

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

| kind          | fields                                                               | notes                                                                                                                                                                                                                                               |
| ------------- | -------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `textbox`     | `xfrm`, `text`, `fill`, `line`, `geom`                               | `txBox` shapes                                                                                                                                                                                                                                      |
| `placeholder` | `ph{type,idx}`, `text`, `xfrm`?                                      | no `xfrm`: geometry inherited, see `derived.xfrm`                                                                                                                                                                                                   |
| `shape`       | `geom`, `fill`, `line`, `text`                                       | presets: rect roundRect ellipse triangle rtTriangle diamond parallelogram trapezoid pentagon hexagon octagon line straightConnector1 rightArrow leftArrow upArrow downArrow leftRightArrow chevron homePlate plus star5                             |
| `picture`     | `picture{rId,alt,crop,media}`                                        | `media` (png, jpeg, gif; base64) adds an image; `ReadMedia` returns the bytes of `rId`                                                                                                                                                              |
| `table`       | `table{cols,rows[{h,cells[{text,gridSpan,rowSpan,hMerge,vMerge}]}]}` | rows and columns can be added and removed                                                                                                                                                                                                           |
| `group`       | `children`, `xfrm` with `chX,chY,chCx,chCy`                          | moving a group keeps its child space                                                                                                                                                                                                                |
| `opaque`      | `opaque{label,raw}`, `xfrm`                                          | charts, SmartArt, OLE, media, custom geometry, unsupported presets, connectors with bends, `mc:AlternateContent`. Move and resize only. `raw` is self-contained XML; a pasted copy on another slide is refused when it points at parts of its slide |

Text: `text{paragraphs[{runs[], align, level, bullet, marL, indent}], autofit, anchor, wrap}`. A run is
`{text}`, `{break:true}` or `{field,text}`, with optional `bold italic underline strike` (tri-state:
absent inherits), `color{hex,scheme}`, `size`, `font`. A newline inside `text` is written as a break.
A color with a `scheme` and the `hex` it resolves to is kept as a theme color; a different `hex` becomes
sRGB.

`derived.levels[0..8]` is the style a placeholder inherits per outline level (presentation defaults,
master text styles, master and layout placeholders, the shape's own list style), with theme fonts and
colors resolved.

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

Comments, custom shows by name, slide size, master and layout edits, hyperlinks, text insets and vertical
text, gradients and picture fills (kept, shown as `type: "other"`). Transitions and animations are kept
but not run. `docProps/app.xml` (slide count, titles) is not refreshed.
