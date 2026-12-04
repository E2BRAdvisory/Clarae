# ProseMirror schema of the document editor (contract with the frontend)

`internal/office/docx` converts a .docx to and from the JSON of this schema (`Node.toJSON()` of
ProseMirror). The frontend (`packages/workbench/src/textdoc/schema.ts`) must define exactly these
nodes, marks and attributes. Sizes of the page are twips (1/20 pt); sizes of images and fonts are
points.

The service is `DocxAPI` (`internal/officeapi/docx.go`):

| Method                                         | Result                                                                                                    |
| ---------------------------------------------- | --------------------------------------------------------------------------------------------------------- |
| `OpenDocx(dataBase64)`                         | `{token, doc, styles, section, readOnly, reason, reasons, images}`; `doc` is the JSON text of this schema |
| `SaveDocx(token, docJSON)`                     | the .docx as base64                                                                                       |
| `ReadImage(token, rId)`                        | `{data (base64), contentType}` for a `blob:` URL                                                          |
| `AddDocxImage(token, dataBase64, contentType)` | `{rId, width, height}` for a new `image` node                                                             |
| `CloseDocx(token)`                             | the tab closes its session                                                                                |

## Rules for the frontend

1. **Keep every `opaque` attribute.** An `opaque` token stands for XML the engine does not model (see
   below). The schema must declare the attribute on every node and mark that has it, with default
   `null`, and editing commands must not drop it. A node copied inside the document keeps its token
   (an opaque atom is written once, the first time; paragraph properties are written for each copy).
2. **Order of marks** is the order of the table below (the order of `MarkSpec` in the schema), so that
   `toJSON()` of an untouched document equals what `OpenDocx` returned. Null attributes and
   `colspan`/`rowspan` equal to 1 are ignored when the documents are compared: if the document is
   unchanged `SaveDocx` copies the package byte for byte.
3. **Inline atoms may carry marks** (`tab`, `hard_break`, `page_break`: all marks; `image`,
   `opaque_inline`: only `link`). Declare `marks: "_"` on them.
4. **Links:** `href` comes from the file. Open only `http:`, `https:` and `mailto:` ones from the UI; the
   engine refuses to write `javascript:`, `vbscript:` and `data:` (a document that has one shows it as
   an opaque atom, not as a link).
5. A document with `readOnly: true` is shown but cannot be saved (`SaveDocx` fails with
   `read-only:`). Its tracked changes arrive as the marks `insertion` and `deletion`.
6. Errors start with a code: `invalid-document:`, `read-only:`, `too-large:`, `unsupported:`,
   `no-session:`, `too-many-sessions:`.

## Nodes

| Node                                              | Content                                                 | Attributes                                                                                                                                                                |
| ------------------------------------------------- | ------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `doc`                                             | `block+`                                                | none                                                                                                                                                                      |
| `paragraph`                                       | `inline*`                                               | `style` (style id, from `styles`), `align` (`left`, `center`, `right`, `justify`), `indent` (`{left, right, firstLine, hanging}` in twips, each optional), `opaque`       |
| `heading`                                         | `inline*`                                               | `level` (1 to 6), `style`, `align`, `indent`, `opaque`                                                                                                                    |
| `bullet_list`, `ordered_list`                     | `list_item+`                                            | `numId`, `level` (the `ilvl` of its items), and for `ordered_list` `format` (`decimal`, `lowerLetter`...) and `start` (the number of its first item)                      |
| `list_item`                                       | `(paragraph \| heading) (bullet_list \| ordered_list)*` | none                                                                                                                                                                      |
| `table`                                           | `table_row+`                                            | `opaque`                                                                                                                                                                  |
| `table_row`                                       | `table_cell+`                                           | `opaque`                                                                                                                                                                  |
| `table_cell`                                      | `block+`                                                | `colspan` (1), `rowspan` (1), `opaque`                                                                                                                                    |
| `image` (inline, atom)                            | none                                                    | `rId`, `width`, `height` (points), `alt`, `anchored` (bool: a floating picture, written back as it was), `opaque`                                                         |
| `hard_break`, `page_break`, `tab` (inline, atoms) | none                                                    | none                                                                                                                                                                      |
| `text`                                            | none                                                    | none                                                                                                                                                                      |
| `opaque_inline` (inline, atom)                    | none                                                    | `opaque`, `kind` (`field`, `bookmark`, `note`, `comment`, `hyperlink`, `sdt`, `drawing`, `picture`, `symbol`, `equation`, `other`), `label` (text to show, may be absent) |
| `opaque_block` (block, atom)                      | none                                                    | `opaque`, `kind` (`field` for a table of contents, `sdt`, `bookmark`, `other`), `label`                                                                                   |

Notes:

- `block` is `paragraph | heading | bullet_list | ordered_list | table | opaque_block`; `inline` is `text | image | hard_break | page_break | tab | opaque_inline`.
- **Lists.** Every numbered paragraph of the file (`w:numPr`) is a `list_item`; a deeper `ilvl` is a list nested
  in the previous item. Bullet or ordered comes from the number format of the level in `numbering.xml`.
  A list that has no `numId` (a new one, or one whose type was changed) gets a definition when saved: bullets
  share one, each ordered list its own (so it restarts at 1). A numbered paragraph with a heading style stays a
  `heading` (its numbering is kept in `opaque`); numbering that comes from a paragraph style is not shown.
- **Headings** are paragraphs whose style is a heading by name (`heading 1`, `Titolo 1`, `Überschrift 1`...),
  by id (`Heading1`) or by outline level (`w:outlineLvl`, also inherited through `basedOn`), levels 1 to 6. When
  `level` changes, the style of that level is used (and added to `styles.xml` if the file has none).
- **Tables.** A merged cell is one node with `colspan`/`rowspan`; the cells it covers do not exist in the JSON
  (Word's `gridSpan` and `vMerge` are rebuilt on save). A vertically merged continuation cell that holds text stays a
  cell of its own.
- **Images** are inline or floating pictures embedded in the package. Linked pictures, charts, shapes, text boxes
  and VML pictures are `opaque_inline` (`kind` `drawing` or `picture`).
- `w:lastRenderedPageBreak` (a cache of Word's last pagination) is dropped; everything else the engine does not
  model is kept.

## Marks

In this order (canonical):

| Mark                       | Attributes                                                                                   | WordprocessingML                                                          |
| -------------------------- | -------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------- |
| `link`                     | `href` (external) or `anchor` (a bookmark), `opaque` (the other attributes of `w:hyperlink`) | `w:hyperlink` (`r:id` to an External relationship, `w:anchor`)            |
| `insertion`                | `author`, `date` (read-only documents)                                                       | `w:ins`, `w:moveTo`                                                       |
| `deletion`                 | `author`, `date` (read-only documents)                                                       | `w:del`, `w:moveFrom`                                                     |
| `bold`, `italic`, `strike` | none                                                                                         | `w:b`, `w:i`, `w:strike` (a `w:b w:val="0"` stays in `opaque`)            |
| `underline`                | `style` (`single`, `double`, `dotted`...), `opaque`                                          | `w:u`                                                                     |
| `sup`, `sub`               | none                                                                                         | `w:vertAlign`                                                             |
| `color`                    | `value` (`RRGGBB`), `opaque` (theme color attributes)                                        | `w:color`                                                                 |
| `highlight`                | `value` (a name of `ST_HighlightColor`: `yellow`, `cyan`...), `opaque`                       | `w:highlight`                                                             |
| `fontSize`                 | `value` (points, multiples of 0.5), `opaque`                                                 | `w:sz`                                                                    |
| `fontFamily`               | `value`, `opaque` (the other `w:rFonts` attributes)                                          | `w:rFonts`                                                                |
| `opaque`                   | `opaque`                                                                                     | the other run properties (`w:rStyle`, `w:lang`, `w:noProof`, `w:szCs`...) |

## Result of `OpenDocx`

- `styles`: `[{id, name, kind (paragraph|character|table|numbering), basedOn?, default?, heading?}]`; `heading` is 1 to 6
  for a heading style.
- `section`: the page setup of the last section, in twips: `{pageW, pageH, marginTop, marginRight, marginBottom,
marginLeft, header, footer, gutter, landscape, columns}`. Pagination is approximate (ADR-0076).
- `images`: `[{rId, contentType}]` of the embedded pictures.
- `readOnly`, `reason` (the first of `reasons`), `reasons`: `revisions` (tracked changes, also in the settings),
  `comments`, `protected` (`w:documentProtection` with enforcement), `signed`, `textbox` (text boxes and shapes with
  text), `equation` (`m:oMath`), `columns` (a section with several columns), `unreadable` (the settings cannot be read).

## Opaque tokens

`o1`, `o2`... name raw XML kept in the session: the unknown children of `w:pPr`, `w:rPr`, `w:tcPr`, `w:trPr`, `w:tblPr`,
the attributes of the element (revision ids, `w14:paraId`), fields (`w:fldSimple`, complex fields, also across
paragraphs), bookmarks, `w:proofErr`, content controls, note and comment references, drawings that are not plain
pictures. Tokens are valid for the session only: do not store them.

## Example

```json
{
  "type": "doc",
  "content": [
    {
      "type": "heading",
      "attrs": { "level": 1, "style": "Heading1", "opaque": "o1" },
      "content": [
        { "type": "opaque_inline", "attrs": { "kind": "bookmark", "opaque": "o2" } },
        { "type": "text", "text": "Introduction" }
      ]
    },
    {
      "type": "paragraph",
      "attrs": { "align": "justify", "indent": { "left": 720, "firstLine": 360 } },
      "content": [
        {
          "type": "text",
          "text": "Bold and red ",
          "marks": [
            { "type": "bold" },
            { "type": "color", "attrs": { "value": "C00000" } },
            { "type": "fontSize", "attrs": { "value": 14 } }
          ]
        },
        {
          "type": "text",
          "text": "a link",
          "marks": [{ "type": "link", "attrs": { "href": "https://example.com/a?b=1&c=2" } }]
        },
        { "type": "tab" },
        { "type": "opaque_inline", "attrs": { "kind": "field", "label": "1", "opaque": "o3" } }
      ]
    },
    {
      "type": "ordered_list",
      "attrs": { "numId": "1", "level": 0, "format": "decimal", "start": 1 },
      "content": [
        {
          "type": "list_item",
          "content": [
            { "type": "paragraph", "content": [{ "type": "text", "text": "First" }] },
            {
              "type": "ordered_list",
              "attrs": { "numId": "1", "level": 1, "format": "lowerLetter", "start": 1 },
              "content": [
                {
                  "type": "list_item",
                  "content": [
                    { "type": "paragraph", "content": [{ "type": "text", "text": "Nested" }] }
                  ]
                }
              ]
            }
          ]
        },
        {
          "type": "list_item",
          "content": [{ "type": "paragraph", "content": [{ "type": "text", "text": "Second" }] }]
        }
      ]
    },
    {
      "type": "table",
      "attrs": { "opaque": "o4" },
      "content": [
        {
          "type": "table_row",
          "content": [
            {
              "type": "table_cell",
              "attrs": { "colspan": 2 },
              "content": [
                { "type": "paragraph", "content": [{ "type": "text", "text": "Spans two" }] }
              ]
            },
            {
              "type": "table_cell",
              "attrs": { "rowspan": 2 },
              "content": [{ "type": "paragraph", "content": [{ "type": "text", "text": "Tall" }] }]
            }
          ]
        },
        {
          "type": "table_row",
          "content": [
            {
              "type": "table_cell",
              "content": [{ "type": "paragraph", "content": [{ "type": "text", "text": "A" }] }]
            },
            {
              "type": "table_cell",
              "content": [{ "type": "paragraph", "content": [{ "type": "text", "text": "B" }] }]
            }
          ]
        }
      ]
    },
    {
      "type": "paragraph",
      "content": [
        {
          "type": "image",
          "attrs": { "rId": "rId11", "width": 100, "height": 50, "alt": "A red dot" }
        }
      ]
    }
  ]
}
```

(The example is a test: `TestSchemaExampleIsAccepted` saves it into a document. The tokens in it only show
the shape: a real one comes from `OpenDocx`.)
