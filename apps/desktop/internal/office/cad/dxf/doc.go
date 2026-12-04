// Package dxf reads and writes the DXF format (Autodesk, "DXF Reference"): a text file of
// group-code/value pairs, from R12 (AC1009) to 2018 (AC1032), plus a read-only reader of the binary
// variant. It is the lowest layer of the technical-drawing engine (ADR-0078): it knows the structure
// (sections, objects, the vertices of a POLYLINE) and nothing about geometry.
//
// Everything is kept verbatim. A File is a list of sections, a section a list of Objects (split at
// group code 0, or at 9 in the HEADER), an Object its pairs in file order. Values stay strings, so
// an untouched object is written back with the very same pairs; unknown sections, objects and group
// codes survive by construction. The writer emits each code as "%3d", which is what every CAD
// program does, and the line ending the file was read with.
//
// Strings are Unicode in memory. ParseBytes decodes a file written before AutoCAD 2007 with the
// $DWGCODEPAGE it declares; from AC1021 the file is UTF-8. Parse takes text that is already decoded
// (the frontend reads a DXF with ReadNote) and decodes nothing.
package dxf
