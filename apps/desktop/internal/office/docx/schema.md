# ProseMirror schema of the document editor (contract with the frontend)

`internal/office/docx` converts a .docx to and from the JSON of this schema (`Node.toJSON()` of
ProseMirror). The frontend (`packages/workbench/src/textdoc/schema.ts`) must define exactly these
nodes, marks and attributes. Sizes of the page are twips (1/20 pt); sizes of images and fonts are
points.

The service is `DocxAPI` (`internal/officeapi/docx.go`):

| Method                                                                                 | Result                                                                                                                                                 |
| -------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `OpenDocx(dataBase64)`                                                                 | `{token, doc, styles, section, readOnly, reason, reasons, images, headerFooter, comments, notes, trackChanges}`; `doc` is the JSON text of this schema |
| `SaveDocx(token, docJSON)`                                                             | the .docx as base64                                                                                                                                    |
| `SaveDocxFull(token, {doc, styles?, headerFooter?, comments?, notes?, trackChanges?})` | the .docx as base64; also writes new and changed styles, the headers and footers, the comments, the notes and the track-changes flag (see below)       |
| `EditableCopy(token)`                                                                  | `{data (base64), lost}`: a copy of a read-only document that can be edited (see below)                                                                 |
| `ReadImage(token, rId)`                                                                | `{data (base64), contentType}` for a `blob:` URL                                                                                                       |
| `AddDocxImage(token, dataBase64, contentType)`                                         | `{rId, width, height}` for a new `image` node                                                                                                          |
| `CloseDocx(token)`                                                                     | the tab closes its session                                                                                                                             |

## Rules for the frontend

1. **Keep every `opaque` attribute.** An `opaque` token stands for XML the engine does not model (see
   below). The schema must declare the attribute on every node and mark that has it, with default
   `null`, and editing commands must not drop it. A node copied inside the document keeps its token
   (an opaque atom is written once, the first time; paragraph properties are written for each copy).
2. **Order of marks** is the order of the table below (the order of `MarkSpec` in the schema), so that
   `toJSON()` of an untouched document equals what `OpenDocx` returned. Null attributes and
   `colspan`/`rowspan` equal to 1 are ignored when the documents are compared: if the document is
   unchanged `SaveDocx` copies the package byte for byte.
3. **Inline atoms may carry marks** (`tab`, `hard_break`, `page_break`, `field`: all marks; `image`,
   `opaque_inline`: only `link`). Declare `marks: "_"` on them.
4. **Links:** `href` comes from the file. Open only `http:`, `https:` and `mailto:` ones from the UI; the
   engine refuses to write `javascript:`, `vbscript:` and `data:` (a document that has one shows it as
   an opaque atom, not as a link).
5. A document with `readOnly: true` is shown but cannot be saved (`SaveDocx` fails with
   `read-only:`). Tracked changes and comments are modelled (below) and do not make a document read-only; the
   tracked changes the engine does not model (section, table, cell merge and grid changes) do.
6. Errors start with a code: `invalid-document:`, `read-only:`, `too-large:`, `unsupported:`,
   `no-session:`, `too-many-sessions:`.

## Nodes

| Node                                              | Content                                                 | Attributes                                                                                                                                                                                                                                             |
| ------------------------------------------------- | ------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `doc`                                             | `block+`                                                | none                                                                                                                                                                                                                                                   |
| `paragraph`                                       | `inline*`                                               | `style` (style id, from `styles`), `align` (`left`, `center`, `right`, `justify`), `indent` (`{left, right, firstLine, hanging}` in twips, each optional), the paragraph properties below, `opaque`                                                    |
| `heading`                                         | `inline*`                                               | `level` (1 to 6), `style`, `align`, `indent`, the paragraph properties below, `opaque`                                                                                                                                                                 |
| `bullet_list`, `ordered_list`                     | `list_item+`                                            | `numId`, `level` (the `ilvl` of its items), and for `ordered_list` `format` (`decimal`, `lowerLetter`...) and `start` (the number of its first item)                                                                                                   |
| `list_item`                                       | `(paragraph \| heading) (bullet_list \| ordered_list)*` | none                                                                                                                                                                                                                                                   |
| `table`                                           | `table_row+`                                            | `opaque`                                                                                                                                                                                                                                               |
| `table_row`                                       | `table_cell+`                                           | `header` (bool: a header row, repeated on each page, `w:tblHeader`), `revision` (an inserted or deleted row, see Tracked changes), `opaque`                                                                                                            |
| `table_cell`                                      | `block+`                                                | `colspan` (1), `rowspan` (1), `colwidth` (twips of the grid columns the cell covers: `[w]`, or `[w1, w2]` for a span), `opaque`                                                                                                                        |
| `image` (inline, atom)                            | none                                                    | `rId`, `width`, `height` (points, written back to `wp:extent`), `alt` (written to `wp:docPr descr`), `anchored` (bool: a floating picture, written back as it was), `opaque`                                                                           |
| `hard_break`, `page_break`, `tab` (inline, atoms) | none                                                    | none                                                                                                                                                                                                                                                   |
| `text`                                            | none                                                    | none                                                                                                                                                                                                                                                   |
| `field` (inline, atom)                            | none                                                    | `instr` (`PAGE`, `NUMPAGES` or `SECTIONPAGES`, with its switches), `result` (the text last calculated), `opaque`; marks as a text node                                                                                                                 |
| `comment_anchor` (inline, atom)                   | none                                                    | `id` (a comment of `comments` anchored at a point: it covers no text)                                                                                                                                                                                  |
| `footnote_ref`, `endnote_ref` (inline, atoms)     | none                                                    | `id` (a note of `notes`); marks as a text node                                                                                                                                                                                                         |
| `opaque_inline` (inline, atom)                    | none                                                    | `opaque`, `kind` (`field`, `bookmark`, `note` (a reference with a custom mark), `noteref` (the number of a note inside it), `comment`, `hyperlink`, `sdt`, `drawing`, `picture`, `symbol`, `equation`, `other`), `label` (text to show, may be absent) |
| `opaque_block` (block, atom)                      | none                                                    | `opaque`, `kind` (`field` for a table of contents, `sdt`, `bookmark`, `other`), `label`                                                                                                                                                                |

Notes:

- `block` is `paragraph | heading | bullet_list | ordered_list | table | opaque_block`; `inline` is `text | image | hard_break | page_break | tab | field | comment_anchor | footnote_ref | endnote_ref | opaque_inline`.
- Every inline node (images and `opaque_inline` too) can carry the marks `insertion`, `deletion` and `comment`: declare `marks: "_"` on them.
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

## Paragraph properties

A `paragraph` or `heading` models these attributes (twips unless noted). An attribute is only present when the file
says it and the engine can write it back exactly; a variant it cannot hold (`w:spacing w:beforeAutospacing`, a `num`
tab stop, `w:keepNext w:val="0"`, a border with a theme color) stays in `opaque` and the attribute is absent. A
`null`, an empty object or array and a `false` flag mean "absent". The writer drops a modelled element from `opaque`
when the attribute is written, so removing an attribute removes the property.

| Attribute                                  | Value                                                                                                                                                                                                                                    | WordprocessingML             |
| ------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------- |
| `spacing`                                  | `{before, after, line, lineRule}`, each optional; `lineRule` is `auto` (`line` in 240ths of a line), `exact` or `atLeast` (`line` in twips); values 0 to 31680                                                                           | `w:spacing`                  |
| `keepNext`, `keepLines`, `pageBreakBefore` | `true`                                                                                                                                                                                                                                   | the toggles of the same name |
| `tabs`                                     | `[{pos, align, leader?}]` in file order, up to 256; `align` is `left`, `center`, `right`, `decimal`, `bar` or `clear`; `leader` is `dot`, `hyphen`, `underscore`, `heavy` or `middleDot` (absent: none)                                  | `w:tabs`                     |
| `borders`                                  | `{top?, left?, bottom?, right?, between?, bar?}`, each `{style, size?, space?, color?}`: `style` is a `ST_Border` name (`single`, `double`, `dotted`...), `size` in eighths of a point, `space` in points, `color` is `RRGGBB` or `auto` | `w:pBdr`                     |
| `shading`                                  | `{pattern, fill?, color?}`: `pattern` is a `ST_Shd` name (`clear`, `solid`...), `fill` and `color` are `RRGGBB` or `auto`                                                                                                                | `w:shd`                      |

## Marks

In this order (canonical):

| Mark                       | Attributes                                                                                     | WordprocessingML                                                |
| -------------------------- | ---------------------------------------------------------------------------------------------- | --------------------------------------------------------------- |
| `link`                     | `href` (external) or `anchor` (a bookmark), `opaque` (the other attributes of `w:hyperlink`)   | `w:hyperlink` (`r:id` to an External relationship, `w:anchor`)  |
| `insertion`                | `id`, `author`, `date`, `move` (bool), `opaque` (other attributes of the element)              | `w:ins`, `w:moveTo` (`move`)                                    |
| `deletion`                 | `id`, `author`, `date`, `move` (bool), `opaque`                                                | `w:del`, `w:moveFrom` (`move`)                                  |
| `comment`                  | `id` (a comment of `comments`)                                                                 | `w:commentRangeStart`/`End` and the reference run               |
| `bold`, `italic`, `strike` | none                                                                                           | `w:b`, `w:i`, `w:strike` (a `w:b w:val="0"` stays in `opaque`)  |
| `underline`                | `style` (`single`, `double`, `dotted`...), `opaque`                                            | `w:u`                                                           |
| `sup`, `sub`               | none                                                                                           | `w:vertAlign`                                                   |
| `color`                    | `value` (`RRGGBB`), `opaque` (theme color attributes)                                          | `w:color`                                                       |
| `highlight`                | `value` (a name of `ST_HighlightColor`: `yellow`, `cyan`...), `opaque`                         | `w:highlight`                                                   |
| `fontSize`                 | `value` (points, multiples of 0.5), `opaque`                                                   | `w:sz`                                                          |
| `fontFamily`               | `value`, `opaque` (the other `w:rFonts` attributes)                                            | `w:rFonts` (written as `ascii`, `hAnsi` and `cs`)               |
| `lang`                     | `value` (a language tag, `w:lang w:val`), `opaque` (`eastAsia`, `bidi`)                        | `w:lang`                                                        |
| `formatChange`             | `id`, `author`, `date`, `before` (the marks the run had: a list of `{type, attrs?}`), `opaque` | `w:rPrChange`                                                   |
| `opaque`                   | `opaque`                                                                                       | the other run properties (`w:rStyle`, `w:noProof`, `w:szCs`...) |

## Tracked changes

`w:ins` and `w:del` (and `w:moveTo`, `w:moveFrom`, with `move: true`) around runs are the marks `insertion` and `deletion`; they
nest as Word does (`w:ins` around `w:del` is a node with both marks). Text of a deletion is `w:delText` in the file and plain
`text` in the JSON. The marks carry `id`, `author` and `date` (an ISO date-time) of the element; the frontend that
records a change adds a mark with its `author` and `date` and no `id` (or any id): on save every revision gets a
unique `w:id` (the one it has when it is a valid number nobody else uses, otherwise a fresh one above all the ids of
the file), an empty author is written as `Unknown`, a date that is not an ISO date-time is not written. Accepting a
change is removing its mark (and the nodes of a deletion); rejecting it is the opposite. Marks of the same revision
that are next to each other are written in one element. The `w:moveFromRangeStart`... markers are kept as
`opaque_inline` atoms of kind `bookmark`.

- **Format changes.** `w:rPrChange` is the mark `formatChange` on the runs: `before` is what the run looked like
  before the change, as marks (to reject the change put them back and drop the mark). `w:pPrChange` is the paragraph
  attribute `formatChange`: `{id, author, date, before: {style?, align?, indent?, spacing?, ..., opaque?}, opaque?}`, where
  `before` has the attributes of the paragraph properties table that the paragraph had before.
- **Rows.** A row that is a tracked insertion or deletion (`w:trPr/w:ins`, `w:del`) has the `table_row` attribute
  `revision: {type: "insertion" | "deletion", id, author, date}`. A cell marked `w:cellIns` or `w:cellDel` keeps it in its
  `opaque` (kept as it is).
- **Settings.** `trackChanges` of `OpenDocx` is `w:trackRevisions`; `SaveDocxFull` takes `trackChanges` (true or false) to
  change it and leaves it alone when absent.
- **Not modelled**: changes of section (`w:sectPrChange`), table, row and cell properties (`w:tblPrChange`, `w:trPrChange`,
  `w:tcPrChange`), the grid, numbering, and `w:cellMerge`: the document stays read-only (`revisions`, EditableCopy accepts them).
  A revision in a header or footer is modelled; a header or footer with comment anchors is `locked`.

## Comments

`comments` of `OpenDocx` (and of `SaveDocxFull`) is `[{id, author, initials?, date?, text, parentId?, done?}]` in file order.
`id` is the `w:id` of the file; a new comment can have any unique string (up to 64 characters), the engine gives it a
numeric `w:id` and remembers the string for the rest of the session. `text` is plain text, a newline between paragraphs;
`parentId` is the comment this one replies to (`commentsExtended`), `done` is a resolved one.

The anchors are in the document: the mark `comment {id}` on every inline node a range covers (several comments can
overlap, a range can span paragraphs), and the inline node `comment_anchor {id}` for a comment that covers no text (a
collapsed range, or a bare reference). The range markers and the reference run are written by the engine; the run with
the reference is dropped when read.

`SaveDocxFull` with `comments` takes the whole list the document has now: new ones are added, changed ones updated, the
ones not listed are removed with their anchors (also in the notes). An absent or `null` `comments` leaves the comments as
they are; `[]` removes all. A comment whose `text` did not change keeps its XML (formatting, links) as it was; a changed
`text` is written as plain paragraphs with the properties and the annotation reference the comment had. A new comment
with no `parentId` must be anchored by a mark or an anchor node in the document (otherwise `invalid-document:`); a new reply
with no anchor of its own is anchored where its parent is. A mark whose `id` is not in the list is not written. The parts
`commentsExtended` (created when a reply or a resolved comment needs it), `commentsIds` and `commentsExtensible` (when the
file has them) are kept in step, `w14:paraId` of the last paragraph of each comment is kept and given to the new ones.
`people.xml` is not touched. A comments part the engine cannot read or whose ids repeat keeps the document read-only
(`comments`).

## Footnotes and endnotes

`notes` of `OpenDocx` is `{footnotes: [{id, doc, locked?}], endnotes: [...]}`: each note is a document of this schema (the
text of `w:footnote` or `w:endnote`, in file order). The reference in the text is the inline node `footnote_ref {id}` or
`endnote_ref {id}` (marks as a text node: a reference made by the engine has the opaque mark of its character style; a
reference with a custom mark stays an `opaque_inline` of kind `note`). The run of the note's own number
(`w:footnoteRef`) at the start of its first paragraph is not in `doc`: the engine writes it back. `locked` is a note with
content the editor cannot rewrite (text box, equation, a change that is not modelled): `doc` is absent and it is kept as
it is. The separator notes (`w:type` separator, continuationSeparator, continuationNotice, ids -1 and 0) and the numbering
and format set in the sections are never touched. A comment anchor in a note stays an `opaque_inline`.

`SaveDocxFull` with `notes: {footnotes?: [{id, doc}], endnotes?: [...]}` writes the notes listed (`doc` is the JSON text):
a note that is not in the file yet is added (a new `id` is any unique string, it gets the next free `w:id`; a new note that
the text does not refer to is dropped), a changed one is rewritten, one that is equal to what was read is not touched.
A note whose reference node is no longer in the document is removed, listed or not. A reference to a note that does not
exist (not in the file, not listed) fails with `invalid-document:`; so does listing a locked note. The first note creates
`word/footnotes.xml` (or `endnotes.xml`) with the two separators; links and pictures of a note belong to the relationships of
its part. A new note's first paragraph gets the style `FootnoteText` (`EndnoteText`) and a space after its number when the
document has them; the reference run gets `FootnoteReference` (or a superscript).

## Fields

A field made of runs inside one paragraph (`w:fldChar` begin, `w:instrText`, separate, the result, end) or a
`w:fldSimple` whose instruction is `PAGE`, `NUMPAGES` or `SECTIONPAGES` is a `field` node: `instr` is the instruction
without the surrounding spaces, `result` the cached text, the marks are those of the result run. Written back untouched
the original runs are kept; when `instr`, `result` or the marks change the field is rebuilt (a complex field, or a
`w:fldSimple` if it was one). `SaveDocx` refuses a `field` node with any other instruction (a field can reach
outside the document: `INCLUDETEXT`, `DDE`, `LINK`): those fields stay `opaque_inline` of kind `field`.

## Styles

`styles` of `OpenDocx` and `SaveDocxFull` is `[{id, name, kind, basedOn?, default?, heading?, next?, qFormat?, pPr?, rPr?}]`.
`pPr` (paragraph styles) has the attributes of the table above, plus `align` and `indent`. `rPr` (paragraph and
character styles) has the keys `bold`, `italic`, `strike` (`true`), `underline` (a `w:u` value), `vertAlign`
(`superscript` or `subscript`), `color` (`RRGGBB`), `highlight`, `fontSize` (points), `fontFamily`, `lang`. What a style
has beyond that (theme colors, `numPr`, `outlineLvl`, table properties...) is kept by the engine and not shown.

`SaveDocxFull` upserts the styles it is given by id: a new one is added (`w:customStyle`), an existing one gets the
given `name`, `basedOn`, `next`, `qFormat`, `pPr` and `rPr` in place of the modelled ones while its other children are
kept; a style that equals the file is not touched. Styles that are not listed are kept (nothing is deleted); table and
numbering styles cannot be changed (a listed one that equals the file is ignored); `basedOn` and `next` must name a
style of the file or of the same call. The whole call is refused (`invalid-document:`) if any style is bad; a document
without a styles part answers `unsupported:`.

## Headers and footers

`headerFooter` of `OpenDocx`: `{titlePg, evenAndOddHeaders, header, footer}` for the last (or only) section; `header` and
`footer` are `{default?, first?, even?}` and each present part is `{doc, inherited?, locked?}`. `doc` is the JSON text
of a document of this schema (any `block`; lists, tables and links are supported, pictures are not: a picture in a
header or footer stays an `opaque_inline` and a `SaveDocxFull` that writes an `image` node there answers
`unsupported:`). `first` is used with `titlePg`, `even` with `evenAndOddHeaders`. `inherited` marks a part the last
section takes from a previous one; changing it gives the last section a copy of its own (the shared part is never
edited in place, and neither is a part used by two references). `locked` marks a part with content the editor cannot
rewrite (tracked changes that are not modelled, text boxes, equations, comment anchors, or an unreadable part): `doc` is absent and writing it fails.
The other sections of the document keep their headers and footers as they are.

`SaveDocxFull(token, {doc, headerFooter: {titlePg, evenAndOddHeaders, header: {default?, first?, even?}, footer: {...}}})`:
each given part is the JSON text of a document; an empty string leaves the part as it is, and a part equal to what was
read is not rewritten. A part cannot be deleted: write an empty paragraph. `titlePg` is written in the last `w:sectPr`,
`evenAndOddHeaders` in `settings.xml` (created when missing). `headerFooter` absent leaves everything as it is.

## Sections (ADR-0083)

`sections` of `OpenDocx` lists every `w:sectPr` in document order, up to 1000 (a longer list is cut to the first 999
and the last). Each is `{id, type, pageW, pageH, marginTop, marginRight, marginBottom, marginLeft, header, footer,
gutter, landscape, columns, colSpace, colSep, equalWidth, cols?, titlePg, pageNumStart?, pageNumFmt?, headerRefs,
footerRefs, final, anchored, warnings?}`, in twips:

- `id` is `"s1"`, `"s2"`... The paragraph that ends a section (the `w:sectPr` in its `w:pPr`) has the attribute
  `sect` (the id) in the schema: declare `sect` on `paragraph` and `heading` (default none) and keep it through edits.
  The last section has no paragraph (`final`); `anchored` is true when a paragraph of the document carries the id.
  A frontend that does not declare `sect` loses nothing: the `w:sectPr` stays in the paragraph's `opaque` and is
  written back, and a document that differs from what was read only by the missing `sect` is not an edit.
- `type`: how the section starts, `nextPage` (default), `continuous`, `evenPage`, `oddPage`, `nextColumn`.
- `columns`, `colSpace`, `colSep`, `equalWidth` and, when `equalWidth` is false, `cols: [{w, space}]`. A document with
  several columns is editable (in one column); the engine keeps `w:cols` unless an edit changes it.
- `titlePg`: the section's own first-page flag (not inherited). `pageNumStart`: `w:pgNumType w:start` (the numbering
  restarts there), `pageNumFmt` its format (`decimal`, `lowerRoman`...).
- `headerRefs`, `footerRefs`: `{default?, first?, even?}` of `{rid, inherited?}` with the inheritance resolved (a section
  without a part of its own shows the one of the previous section; `inherited` marks it). `rid` is the key of the
  top-level `hfParts`: `{[rid]: {doc?, locked?}}`, one entry per distinct part referenced by any section (the documents
  are of this schema; the parts of sections other than the last are for display, at most 200 of them are read, the others
  are `locked`). `headerFooter` stays the view of the last section and is the only one `SaveDocxFull` writes.
- `warnings`: a value read from the file outside the limits fell back to the default (`page-size`: a page side outside
  1 cm to 2 m; `margin`: a margin, header or footer distance or gutter above half the page; `columns`: more than 12;
  `value`: not a number in range). The file is not refused.
- `pages`: the page count Word saved (`docProps/app.xml`, 0 when absent). `renderedBreaks: [{para, offset}]`: where Word's
  last pagination broke a page (`w:lastRenderedPageBreak`): `para` is the ordinal of the paragraph or heading among all
  of the document (depth first, 0 based, tables and lists included), `offset` the UTF-16 length of that paragraph's `w:t`
  text before the break (atoms are not counted). Calibration hints only: not saved, nothing changes with them.

`SaveDocxFull(token, {doc, sections: [edit]})`. An edit is `{id, remove?, type?, pageW?, pageH?, landscape?, marginTop?,
marginRight?, marginBottom?, marginLeft?, header?, footer?, gutter?, columns?: {num, space?, sep?, widths?: [{w, space}]},
titlePg?, pageNum?: {start?, fmt?}}`; only the present fields are written (`pgSz`, `pgMar`, `cols`, `type`,
`pgNumType`, `titlePg`; everything else of the `w:sectPr` (`w:docGrid`, `w:printerSettings`, borders, references) is kept).
`pageNum.start` absent removes the restart; `pageNum.fmt` empty keeps the format. `columns.widths` has `num` entries and
turns `equalWidth` off. Limits (else `invalid-document:`, the whole call refused): pages 567 to 113386 twips per side,
margins 0 to half the page, 1 to 12 columns, at most 1000 edits, one edit per id.

- **Last section:** `id` is the `final` one; its `titlePg` can also come from `headerFooter` (the section edit wins).
- **Insert a break:** put a new `sect` (any id not in `sections`, e.g. `"n1"`) on the paragraph that ends the new section
  and send an edit for it. Its `w:sectPr` starts as a copy of the one of the section it splits (the next one in the
  document, header and footer references included; a shared part is copied before it is edited, never changed in place),
  then the edit applies. `type` of the new section is how the _first half_ starts; to make the break continuous, edit
  `type` of the section that follows (its own id). An id with no edit that is not a section of the document is ignored.
- **Remove a break:** `{id, remove: true}` (not the last section): the paragraph is written without its `w:sectPr` and the
  text joins the next section. Dropping the attribute is not a removal.
- A section edit rewrites the body from `doc` (not byte for byte); an edit that changes nothing writes nothing.
- Edited and new ids stay valid for the rest of the session (a later save without edits keeps what an earlier one wrote).

## Tables

- **Column widths.** `colwidth` of a cell is read from `w:tblGrid`. On save, the first cell that covers a column and has a
  `colwidth` for it sets the width of that column (`w:gridCol`, every `w:tcW`, and `w:tblW` when it is in `dxa`). A cell
  without `colwidth` leaves the grid as it is, so a frontend that does not carry the attribute changes nothing.
- **Merged cells.** `colspan` and `rowspan` are rebuilt as `w:gridSpan` and `w:vMerge` (also for a table the editor
  creates, which gets a grid from the `colwidth` values or an even one).
- **Header row.** `header` of a `table_row` is `w:tblHeader`.

## Editable copy

`EditableCopy(token)` is for a document that opened read-only (ADR-0076 §4): it returns the document without what made it
read-only, to be saved by the frontend as a new file, and `lost`, the codes of what the copy does not keep (stable, in
this order). It only changes what makes the document read-only: tracked changes and comments that are modelled stay as
they are. `revisions` (only when the document has unmodelled tracked changes: all of them are accepted: insertions kept,
deletions removed, property changes dropped, track changes off), `comments` (only for a comments part that cannot be
modelled: comments, their anchors and parts removed), `protected` (`documentProtection` removed),
`signed` (signature parts removed), `textbox` (text boxes and shapes replaced by plain text runs with their text),
`equation` (equations replaced by their linear text), `unreadable`
(`settings.xml` replaced by an empty one). A code is listed only if the copy changed that. The copy is opened again
before it is returned: it is never read-only (otherwise the call fails with `unsupported:`). The session and the original
bytes are not touched; a document that is not read-only comes back unchanged with `lost: []`.

## Result of `OpenDocx`

- `styles`: see Styles; `heading` is 1 to 6 for a heading style.
- `section`: the page setup of the last section, in twips: `{pageW, pageH, marginTop, marginRight, marginBottom,
marginLeft, header, footer, gutter, landscape, columns}`. It is the last section, as `sections[last]`.
- `sections`, `hfParts`, `pages`, `renderedBreaks`: see Sections.
- `images`: `[{rId, contentType}]` of the embedded pictures.
- `headerFooter`: see Headers and footers.
- `comments`, `notes`, `trackChanges`: see Comments, Footnotes and endnotes, Tracked changes.
- `readOnly`, `reason` (the first of `reasons`), `reasons`: `revisions` (tracked changes that are not modelled),
  `comments` (a comments part that cannot be read or modelled), `protected` (`w:documentProtection` with enforcement), `signed`, `textbox` (text boxes and shapes with
  text), `equation` (`m:oMath`), `unreadable` (the settings cannot be read). `columns` is no longer produced (ADR-0083): a
  section with several columns opens editable, in one column, and its `w:cols` is kept as it is.

## Opaque tokens

`o1`, `o2`... name raw XML kept in the session: the unknown children of `w:pPr`, `w:rPr`, `w:tcPr`, `w:trPr`, `w:tblPr`,
the attributes of the element (`w14:paraId`), fields (`w:fldSimple`, complex fields, also across
paragraphs), bookmarks, `w:proofErr`, content controls, references to notes with a custom mark, comment anchors in notes,
drawings that are not plain pictures, the other attributes of a revision. Tokens are valid for the session only: do not store them.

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
      "attrs": {
        "align": "justify",
        "indent": { "left": 720, "firstLine": 360 },
        "spacing": { "before": 120, "after": 120, "line": 276, "lineRule": "auto" },
        "keepNext": true,
        "tabs": [{ "pos": 4680, "align": "center" }]
      },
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
        { "type": "field", "attrs": { "instr": "PAGE", "result": "1" } }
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
