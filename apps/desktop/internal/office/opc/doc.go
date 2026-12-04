// Package opc reads and writes Open Packaging Conventions packages (ECMA-376 Part 2), the ZIP
// container of .xlsx, .docx and .pptx (ADR-0074 §8, §12).
//
// It works on bytes only (no file system, no vault) and is built for fidelity: a part that nobody
// changes is copied to the output as its raw compressed bytes, with its original header, so the
// charts, pivots, themes, signed macros, custom XML and thumbnails that an engine does not model
// survive a save byte for byte. Only the parts an engine replaces (SetPart, SetRels, DeletePart)
// are recompressed, and [Content_Types].xml is rewritten only when a content type changes.
//
// Part names are the ZIP names without the leading slash ("xl/workbook.xml"), compared without
// regard to case as ECMA-376 §10.1.3 asks; the spelling of the file is kept.
//
// # Hostile input
//
// A package can come from sync or from a shared vault, so Open applies Limits before it decodes
// anything: entry count, declared sizes (per part and total), compression ratio (zip bombs), part
// names that are absolute, have "." or ".." segments, backslashes or control characters, names that
// collide ignoring case, encrypted entries and entries whose data overlap. Parts are read with a hard
// cap at their declared size, so a lying header cannot make Part allocate more than the limit.
// XML is read with encoding/xml, which expands no external entity and loads no DTD.
//
// Every error wraps ErrInvalid (a malformed or hostile package) or ErrLimit (a limit exceeded) and
// reads "invalid-document: ...", the message the bindings give the UI.
package opc
