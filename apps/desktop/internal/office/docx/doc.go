// Package docx converts a Word document (.docx) to and from the ProseMirror JSON of the document
// editor (ADR-0076, ADR-0074).
//
// The engine is pure: it works on bytes, imports neither the vault nor the app, and builds for
// WebAssembly (it ships in clarae-office.wasm). Open parses the package with internal/office/opc and
// returns the document as ProseMirror JSON (schema.md is the contract with the frontend), the styles,
// the page setup and whether the document must be read-only. The Session keeps the original package:
// Save rebuilds only word/document.xml (and styles.xml, numbering.xml and the document relationships
// when an edit needs it); every other part (headers, footers, notes, comments, settings, theme,
// fonts, custom XML, media) is copied back as the raw bytes it had.
//
// # What is modelled and what is kept
//
// Paragraphs, headings, lists, tables, inline images, breaks, tabs, and the run properties of
// schema.md are modelled. Everything else inside the body is kept as raw XML in the Session and
// referenced from the JSON by an opaque token: unknown paragraph, run, cell and row properties,
// fields, bookmarks, content controls, footnote references, drawings that are not plain pictures.
// Save puts them back where the token is. If the document is identical to what Open produced, Save
// returns the package unchanged.
//
// # Hostile input
//
// The archive is opened with the opc limits (and a smaller part cap); XML is parsed with encoding/xml
// (no entity, no DTD) into a DOM bounded in depth and node count; linked pictures are never loaded;
// links with a script scheme are refused on save. Errors read "invalid-document:", "read-only:",
// "too-large:" or "unsupported:".
package docx
