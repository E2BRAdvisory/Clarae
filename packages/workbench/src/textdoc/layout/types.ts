// The model of the real pagination (ADR-0083): what the layout reads (the sections, the blocks of the body measured on the
// DOM) and what it gives back (the PageMap every view of the page shares: the editor, the preview and the print).
// Lengths are CSS pixels (twips / 15), offsets are positions of the ProseMirror document relative to the start of the
// top-level block, so a cut can be found again in the document and a slice of a block can be cut out of its node.

export type BreakType = 'nextPage' | 'continuous' | 'evenPage' | 'oddPage' | 'nextColumn';
export const BREAK_TYPES: readonly BreakType[] = [
  'nextPage',
  'continuous',
  'evenPage',
  'oddPage',
  'nextColumn',
];

/** The kinds of a header or footer part of a page. */
export type PartSlot = 'default' | 'first' | 'even';

/** The key of the part to show for each slot (null: the section has none for it). */
export type PartKeys = Partial<Record<PartSlot, string>>;

/** A section as the layout reads it (the values are already inside their limits, see sections.ts). */
export interface LayoutSection {
  id: string;
  type: BreakType;
  pageW: number;
  pageH: number;
  top: number;
  right: number;
  bottom: number;
  left: number;
  /** Distance of the header from the top edge, and of the footer from the bottom edge. */
  header: number;
  footer: number;
  gutter: number;
  landscape: boolean;
  columns: number;
  colSpace: number;
  /** The width of each column when they are not equal (`columns` entries). */
  colWidths?: number[] | undefined;
  titlePg: boolean;
  /** The number the section's first page restarts at. */
  pageNumStart?: number | undefined;
  pageNumFmt: string;
  headerParts: PartKeys;
  footerParts: PartKeys;
}

/** One unit of a block that a page can end after: a line of a paragraph, a row of a table, an item of a list. */
export interface Unit {
  /** Height the unit contributes; the heights of the units of a block add up to the height of the block. */
  h: number;
  /** Where the unit starts, as a position relative to the start of the block (a text line: 1 + the text offset). */
  offset: number;
  /** The footnotes whose reference is in the unit, with the height each one takes at the bottom of the page. */
  notes?: NoteHeight[] | undefined;
  /** A page break (an explicit one) follows the unit: the next unit starts a page. */
  breakAfter?: boolean | undefined;
}

export interface NoteHeight {
  id: string;
  h: number;
}

export type BlockKind = 'flow' | 'rows' | 'solid';

/** A top-level block of the body, measured. */
export interface MeasuredBlock {
  /** Index among the children of the document. */
  index: number;
  /** Index of the section the block belongs to (the section list is in document order). */
  section: number;
  kind: BlockKind;
  /** Height of the block's border box. */
  height: number;
  /** Space between the end of the previous block and the start of this one (margins collapsed). */
  gap: number;
  keepNext: boolean;
  keepLines: boolean;
  pageBreakBefore: boolean;
  /** The block has a footnote reference or an explicit page break: its units are always needed. */
  needsUnits: boolean;
  /** The units of the block (read lazily: for a paragraph they are lines, which costs a pass over the DOM). */
  units: () => Unit[];
  /** The leading rows a table repeats on every page that continues it. */
  headerRows: number;
  /** Size of the node of the block (to close the last slice). */
  size: number;
  /** A block the layout adds after the body: the text of an endnote (the id of the note). */
  endnote?: string | undefined;
}

export interface Slice {
  block: number;
  /** The units of the block this slice shows: [fromUnit, toUnit). */
  fromUnit: number;
  toUnit: number;
  /** The same as positions relative to the block (`toRel` is the block's size when the slice ends it). */
  fromRel: number;
  toRel: number;
  /** The block starts on an earlier page / goes on after this slice. */
  continued: boolean;
  continues: boolean;
  /** Rows to show again above the slice (a table's header). */
  repeat: number;
  /** Space above the slice in its column. */
  gap: number;
  /** Height of the slice (its units, and the repeated rows). */
  h: number;
}

export interface Band {
  section: number;
  /** Columns of the band (1 when the layout is the editor's). */
  cols: number;
  /** Where the band starts in the body of the page. */
  top: number;
  height: number;
  frames: Slice[][];
}

export interface PageNote {
  id: string;
  h: number;
}

export interface Page {
  /** 0-based position in the document. */
  index: number;
  /** The number the page shows (it restarts with the section, and has a format). */
  number: number;
  label: string;
  section: number;
  /** 1-based position among the pages of its section. */
  sectionPage: number;
  /** A page the layout adds so that a section starts on an even or odd page. */
  blank: boolean;
  bands: Band[];
  /** Part keys of the header and footer to draw on the page, null for none. */
  header: string | null;
  footer: string | null;
  /** Space above and below the body (the margin, or the header/footer when taller). */
  topInset: number;
  bottomInset: number;
  /** Height of the body area and what the blocks used of it. */
  bodyHeight: number;
  used: number;
  /** The footnotes at the bottom of the page, and the room they take (with the separator). */
  notes: PageNote[];
  notesHeight: number;
  /** A unit taller than the room it had (it was placed anyway: the page overflows). */
  overflow: boolean;
}

export interface PageMap {
  pages: Page[];
  /** The layout stopped at the limit of pages: the map is partial. */
  truncated: boolean;
  /** The sections the map was made with. */
  sections: LayoutSection[];
  /** Pages of each section. */
  sectionPages: number[];
}

export interface PaginateInput {
  blocks: MeasuredBlock[];
  sections: LayoutSection[];
  /** Height of each header or footer part, by key. */
  partHeights: Record<string, number>;
  /** Space the separator above the footnotes takes. */
  noteSeparator: number;
  /** Fill the columns of a section (preview, print); false lays the text out in one column (the editor). */
  columns: boolean;
  /** Document-wide: even pages have their own header and footer. */
  evenAndOdd: boolean;
  /** Stops at this many pages (ADR-0083, decision 8: 2000). */
  maxPages?: number;
  /** A paragraph is never cut between two pages (the editor's fallback when a WebView cannot show a cut inside a paragraph). */
  unsplitParagraphs?: boolean;
}

export const MAX_PAGES = 2000;
