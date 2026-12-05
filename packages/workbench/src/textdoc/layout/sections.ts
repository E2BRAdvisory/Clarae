// The sections of the document (ADR-0083): what the engine hands over (OpenDocx.sections), what the user changes
// (page setup, section breaks) and the list the layout reads. The engine already holds a value outside its limits to the
// default and warns; the limits are checked again here because the values are input that is not trusted.
//
// The paragraph that ends a section carries its id in the attribute `sect` (schema.ts); the last section has no paragraph.
// The edits go back with SaveDocxFull.sections: all of them travel with every save (the engine writes only what differs
// from what it holds, so an edit sent again changes nothing).
import type { Node as PMNode } from '@milkdown/kit/prose/model';
import type { OfficeModel } from '../../app/api';
import { twipToPx } from '../schema';
import { BREAK_TYPES, type BreakType, type LayoutSection, type PartKeys } from './types';

export type SectionInfo = Omit<OfficeModel.DocxSectionInfo, 'convertValues'>;

/** An edit of SaveDocxFull.sections (schema.md, "Sections"): only the fields that are present are written. */
export interface SectionEdit {
  id: string;
  remove?: boolean;
  type?: string;
  pageW?: number;
  pageH?: number;
  landscape?: boolean;
  marginTop?: number;
  marginRight?: number;
  marginBottom?: number;
  marginLeft?: number;
  header?: number;
  footer?: number;
  gutter?: number;
  columns?: { num: number; space?: number; sep?: boolean; widths?: { w: number; space: number }[] };
  titlePg?: boolean;
  pageNum?: { start?: number; fmt?: string };
}

/** The limits of ADR-0083, decision 9, in twips. */
export const MIN_PAGE = 567;
export const MAX_PAGE = 113386;
export const MAX_COLUMNS = 12;
export const A4 = { pageW: 11906, pageH: 16838, margin: 1440 };

const clamp = (v: unknown, lo: number, hi: number, dflt: number): number => {
  const n = typeof v === 'number' && Number.isFinite(v) ? Math.round(v) : NaN;
  return Number.isNaN(n) || n < lo || n > hi ? dflt : n;
};

/** A section the way the layout is sure of: every number inside its limits. */
export function checkedInfo(s: SectionInfo): SectionInfo {
  const pageW = clamp(s.pageW, MIN_PAGE, MAX_PAGE, A4.pageW);
  const pageH = clamp(s.pageH, MIN_PAGE, MAX_PAGE, A4.pageH);
  const m = (v: unknown, half: number, d: number): number => clamp(v, 0, Math.floor(half / 2), d);
  const type = (BREAK_TYPES as readonly string[]).includes(s.type) ? s.type : 'nextPage';
  const marginTop = m(s.marginTop, pageH, A4.margin);
  const marginBottom = m(s.marginBottom, pageH, A4.margin);
  const marginLeft = m(s.marginLeft, pageW, A4.margin);
  const marginRight = m(s.marginRight, pageW, A4.margin);
  return {
    ...s,
    type,
    pageW,
    pageH,
    marginTop,
    marginBottom,
    marginLeft,
    marginRight,
    header: m(s.header, pageH, 720),
    footer: m(s.footer, pageH, 720),
    gutter: m(s.gutter, pageW, 0),
    columns: clamp(s.columns, 1, MAX_COLUMNS, 1),
    colSpace: clamp(s.colSpace, 0, MAX_PAGE, 720),
  };
}

export interface SectionsModel {
  /** Every section by id, with the user's edits applied. */
  infos: Map<string, SectionInfo>;
  /** The edits to send with a save. */
  edits: Map<string, SectionEdit>;
  /** The id of the last section: it has no paragraph. */
  finalId: string;
  /** The user changed something: the sections travel with the save from then on. */
  touched: boolean;
}

/** The model of OpenDocx: its sections, or one made of `section` for an engine that lists none. */
export function parseSections(res: OfficeModel.DocxOpenResult): SectionsModel {
  const infos = new Map<string, SectionInfo>();
  let finalId = 's1';
  const list = res.sections ?? [];
  for (const s of list) {
    infos.set(s.id, checkedInfo(s));
    if (s.final) finalId = s.id;
  }
  if (list.length === 0) {
    const s = res.section;
    infos.set(
      finalId,
      checkedInfo({
        id: finalId,
        type: 'nextPage',
        pageW: s?.pageW ?? 0,
        pageH: s?.pageH ?? 0,
        marginTop: s?.marginTop ?? A4.margin,
        marginRight: s?.marginRight ?? A4.margin,
        marginBottom: s?.marginBottom ?? A4.margin,
        marginLeft: s?.marginLeft ?? A4.margin,
        header: s?.header ?? 720,
        footer: s?.footer ?? 720,
        gutter: s?.gutter ?? 0,
        landscape: s?.landscape ?? false,
        columns: s?.columns ?? 1,
        colSpace: 720,
        colSep: false,
        equalWidth: true,
        titlePg: res.headerFooter?.titlePg === true,
        headerRefs: {},
        footerRefs: {},
        final: true,
        anchored: false,
      } as SectionInfo),
    );
  }
  return { infos, edits: new Map(), finalId, touched: false };
}

/** The id of the section that ends at a paragraph or heading of the document, if it does. */
export const sectOf = (node: PMNode): string | null =>
  (node.type.name === 'paragraph' || node.type.name === 'heading') &&
  typeof node.attrs.sect === 'string' &&
  node.attrs.sect !== ''
    ? node.attrs.sect
    : null;

export interface SectionLayout {
  /** The sections in document order (the last is the final one). */
  ids: string[];
  infos: SectionInfo[];
  /** For each child of the document, the index of its section. */
  blockSection: number[];
  /** The child that ends each section (the final one has none: -1). */
  endBlock: number[];
}

/**
 * The sections of a document as its paragraphs say: a paragraph with `sect` ends its section. An id the model does not
 * know (a paragraph pasted from another file) is a section like the one that follows it; an id that comes twice ends the
 * section at its last paragraph (the dedupe plugin of the schema keeps it so).
 */
export function sectionLayout(doc: PMNode, model: SectionsModel): SectionLayout {
  const ids: string[] = [];
  const endBlock: number[] = [];
  const seen = new Set<string>();
  const carriers: { id: string; block: number }[] = [];
  doc.forEach((child, _off, index) => {
    const id = sectOf(child);
    if (id !== null && id !== model.finalId && !seen.has(id)) {
      seen.add(id);
      carriers.push({ id, block: index });
    }
  });
  const blockSection: number[] = new Array<number>(doc.childCount).fill(0);
  let at = 0;
  let k = 0;
  for (const c of carriers) {
    while (k <= c.block) blockSection[k++] = at;
    ids.push(c.id);
    endBlock.push(c.block);
    at++;
  }
  while (k < doc.childCount) blockSection[k++] = at;
  ids.push(model.finalId);
  endBlock.push(-1);
  const fallback = model.infos.get(model.finalId);
  const infos = ids.map((id, i) => {
    const known = model.infos.get(id);
    if (known) return known;
    // not known to the model: like the section that follows
    return (
      model.infos.get(ids[i + 1] ?? model.finalId) ?? fallback ?? checkedInfo({} as SectionInfo)
    );
  });
  return { ids, infos, blockSection, endBlock };
}

const orEmpty = (k: PartKeys): PartKeys => k;

/** The keys of the parts a section shows, from the references of the engine (the last section uses the editor's own). */
export function partKeysOf(info: SectionInfo, kind: 'header' | 'footer', own?: PartKeys): PartKeys {
  if (own) return own;
  const refs = kind === 'header' ? info.headerRefs : info.footerRefs;
  const out: PartKeys = {};
  if (refs?.default?.rid) out.default = refs.default.rid;
  if (refs?.first?.rid) out.first = refs.first.rid;
  if (refs?.even?.rid) out.even = refs.even.rid;
  return orEmpty(out);
}

/** The section as the layout reads it (pixels, with the gutter in the left margin). */
export function toLayoutSection(
  info: SectionInfo,
  parts: { header: PartKeys; footer: PartKeys },
): LayoutSection {
  const s = checkedInfo(info);
  const cols =
    !s.equalWidth && s.cols && s.cols.length === s.columns
      ? s.cols.map((c) => Math.max(1, twipToPx(clamp(c.w, 1, MAX_PAGE, 1))))
      : undefined;
  return {
    id: s.id,
    type: s.type as BreakType,
    pageW: twipToPx(s.pageW),
    pageH: twipToPx(s.pageH),
    top: twipToPx(s.marginTop),
    right: twipToPx(s.marginRight),
    bottom: twipToPx(s.marginBottom),
    left: twipToPx(s.marginLeft + s.gutter),
    header: twipToPx(s.header),
    footer: twipToPx(s.footer),
    gutter: twipToPx(s.gutter),
    landscape: s.landscape === true,
    columns: s.columns,
    colSpace: twipToPx(s.colSpace),
    colWidths: cols,
    titlePg: s.titlePg === true,
    pageNumStart: s.pageNumStart,
    pageNumFmt: s.pageNumFmt && s.pageNumFmt !== '' ? s.pageNumFmt : 'decimal',
    headerParts: parts.header,
    footerParts: parts.footer,
  };
}

/** The width of the text area of a section in pixels, and of one column of it. */
export function textWidth(s: LayoutSection): number {
  return Math.max(24, s.pageW - s.left - s.right);
}
export function columnWidths(s: LayoutSection): number[] {
  const w = textWidth(s);
  if (s.columns <= 1) return [w];
  if (s.colWidths && s.colWidths.length === s.columns) return s.colWidths;
  const each = Math.max(12, (w - s.colSpace * (s.columns - 1)) / s.columns);
  return Array.from({ length: s.columns }, () => each);
}

// ---- edits ----

/** The fields of an edit that change a section (everything of SectionEdit but the id and the removal). */
export type SectionPatch = Partial<Omit<SectionEdit, 'id' | 'remove'>>;

/** The section with a patch applied (the fields of the engine's edit to the fields of its description). */
export function patchInfo(info: SectionInfo, p: SectionPatch): SectionInfo {
  const out: SectionInfo = { ...info };
  if (p.type !== undefined) out.type = p.type;
  if (p.pageW !== undefined) out.pageW = p.pageW;
  if (p.pageH !== undefined) out.pageH = p.pageH;
  if (p.landscape !== undefined) out.landscape = p.landscape;
  if (p.marginTop !== undefined) out.marginTop = p.marginTop;
  if (p.marginRight !== undefined) out.marginRight = p.marginRight;
  if (p.marginBottom !== undefined) out.marginBottom = p.marginBottom;
  if (p.marginLeft !== undefined) out.marginLeft = p.marginLeft;
  if (p.header !== undefined) out.header = p.header;
  if (p.footer !== undefined) out.footer = p.footer;
  if (p.gutter !== undefined) out.gutter = p.gutter;
  if (p.titlePg !== undefined) out.titlePg = p.titlePg;
  if (p.columns) {
    out.columns = p.columns.num;
    if (p.columns.space !== undefined) out.colSpace = p.columns.space;
    out.colSep = p.columns.sep === true;
    const w = p.columns.widths;
    out.equalWidth = !w || w.length === 0;
    if (w && w.length > 0) out.cols = w;
    else delete out.cols;
  }
  if (p.pageNum) {
    if (p.pageNum.start !== undefined) out.pageNumStart = p.pageNum.start;
    else delete out.pageNumStart;
    if (p.pageNum.fmt) out.pageNumFmt = p.pageNum.fmt;
  }
  return checkedInfo(out);
}

/** The model after the user changes a section. */
export function editSection(model: SectionsModel, id: string, patch: SectionPatch): SectionsModel {
  const info = model.infos.get(id);
  if (!info) return model;
  const infos = new Map(model.infos).set(id, patchInfo(info, patch));
  const edits = new Map(model.edits).set(id, { ...model.edits.get(id), ...patch, id });
  return { ...model, infos, edits, touched: true };
}

/** A section id that nothing in the model uses (the engine takes any id that is not one of its own). */
export function newSectionId(model: SectionsModel): string {
  for (let i = 1; ; i++) {
    const id = 'n' + i;
    if (!model.infos.has(id) && !model.edits.has(id)) return id;
  }
}

/**
 * A section break at a paragraph: the new section (which ends at that paragraph) starts as a copy of the one it splits,
 * and `following` (the section after it) starts the way `type` says.
 */
export function addSection(
  model: SectionsModel,
  id: string,
  splits: string,
  following: string,
  type: BreakType,
): SectionsModel {
  const base = model.infos.get(splits);
  if (!base) return model;
  const infos = new Map(model.infos);
  // the new section takes the first half: the engine copies the properties of the section it splits, and it starts as that one did
  infos.set(id, { ...base, id, final: false, anchored: true });
  const after = infos.get(following);
  if (after) infos.set(following, { ...after, type });
  const edits = new Map(model.edits);
  edits.set(id, { ...edits.get(id), id });
  edits.set(following, { ...edits.get(following), id: following, type });
  return { ...model, infos, edits, touched: true };
}

/**
 * A break taken away. The model keeps the description of the section: the removal is not recorded here but read from the
 * document at save time (an id the engine knows that no paragraph carries any more), so an undo that brings the paragraph back
 * brings the section back, before or after a save.
 */
export function removeSection(model: SectionsModel, id: string): SectionsModel {
  if (id === model.finalId) return model;
  return { ...model, touched: true };
}

/**
 * The edits a save carries: those of the sections the document still has, and the removal of every section the engine knows
 * (it was in the file or was sent before) that no paragraph carries any more. Null while the user changed nothing.
 */
export function sectionsOutgoing(model: SectionsModel, doc: PMNode): SectionEdit[] | null {
  if (!model.touched) return null;
  const live = new Set<string>([model.finalId]);
  doc.forEach((c) => {
    const id = sectOf(c);
    if (id !== null) live.add(id);
  });
  const out: SectionEdit[] = [];
  for (const [id, e] of model.edits) if (live.has(id)) out.push(e);
  for (const [id, info] of model.infos)
    if (!live.has(id) && info.anchored !== false) out.push({ id, remove: true });
  return out;
}
