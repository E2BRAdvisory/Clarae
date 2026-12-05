// The headers and footers of the document (ADR-0080): a model of the parts the engine hands over
// (OpenDocx.headerFooter) with the editor's edits, and the input of SaveDocxFull.headerFooter that
// carries back only what changed (schema.md, "Headers and footers"). Each part is a document of the
// same schema as the body; a locked part has no document and is shown as read-only.
import { Fragment, Slice, type Node as PMNode } from '@milkdown/kit/prose/model';
import type { OfficeModel } from '../app/api';
import { parseDoc } from './editing';
import { schema } from './schema';

export type HFKind = 'header' | 'footer';
export type HFSlot = 'default' | 'first' | 'even';
export const HF_KINDS: readonly HFKind[] = ['header', 'footer'];
export const HF_SLOTS: readonly HFSlot[] = ['default', 'first', 'even'];

export interface HFPart {
  /** The document being edited; null for a part the file does not have, or a locked one. */
  doc: PMNode | null;
  /** The document as the file has it (null: no such part, or locked). */
  original: PMNode | null;
  /** The file has the part (the section may take it from a previous one: `inherited`). */
  present: boolean;
  inherited: boolean;
  /** The part has content the editor cannot rewrite: it is shown as read-only and kept as it is. */
  locked: boolean;
  /**
   * The user edited the part in this session. A touched part is always sent with the save, whatever it
   * equals: the engine's baseline is the last write, not the file as it was opened, so a part brought back
   * to its first content (or emptied) must still reach the file. The engine skips what equals its own.
   */
  touched: boolean;
}

export interface HFModel {
  titlePg: boolean;
  evenAndOdd: boolean;
  originalTitlePg: boolean;
  originalEvenAndOdd: boolean;
  /** A flag was changed in this session: both are sent from then on (same reason as `HFPart.touched`). */
  flagsTouched: boolean;
  header: Record<HFSlot, HFPart>;
  footer: Record<HFSlot, HFPart>;
}

/** A document with one empty paragraph: what a part the file lacks starts as. */
export const emptyPartDoc = (): PMNode => schema.node('doc', null, [schema.node('paragraph')]);

const absent = (): HFPart => ({
  doc: null,
  original: null,
  present: false,
  inherited: false,
  locked: false,
  touched: false,
});

function partOf(p: OfficeModel.DocxHFPart | undefined): HFPart {
  if (!p) return absent();
  if (p.locked || p.doc === undefined || p.doc === '') {
    return {
      doc: null,
      original: null,
      present: true,
      inherited: p.inherited === true,
      locked: true,
      touched: false,
    };
  }
  try {
    const doc = parseDoc(p.doc);
    return {
      doc,
      original: doc,
      present: true,
      inherited: p.inherited === true,
      locked: false,
      touched: false,
    };
  } catch {
    // a part that does not fit the schema is one the editor cannot rewrite
    return {
      doc: null,
      original: null,
      present: true,
      inherited: p.inherited === true,
      locked: true,
      touched: false,
    };
  }
}

const slots = (s: OfficeModel.DocxHFSlots | undefined): Record<HFSlot, HFPart> => ({
  default: partOf(s?.default),
  first: partOf(s?.first),
  even: partOf(s?.even),
});

export function parseHeaderFooter(hf: OfficeModel.DocxHeaderFooter | undefined): HFModel {
  const titlePg = hf?.titlePg === true;
  const evenAndOdd = hf?.evenAndOddHeaders === true;
  return {
    titlePg,
    evenAndOdd,
    originalTitlePg: titlePg,
    originalEvenAndOdd: evenAndOdd,
    flagsTouched: false,
    header: slots(hf?.header),
    footer: slots(hf?.footer),
  };
}

/** The part with `doc` as its document; a part the file lacks starts from an empty one when read. */
export function withPartDoc(m: HFModel, kind: HFKind, slot: HFSlot, doc: PMNode): HFModel {
  const part = m[kind][slot];
  if (part.locked) return m;
  return { ...m, [kind]: { ...m[kind], [slot]: { ...part, doc, touched: true } } };
}

/** The document a view of the part starts with (an empty one for a part the file lacks). */
export const partDocOf = (p: HFPart): PMNode => p.doc ?? emptyPartDoc();

/** Whether the part differs from the file as opened (for the placeholder): an absent part counts as changed once it has more than an empty paragraph. */
export function partChanged(p: HFPart): boolean {
  if (p.locked || !p.doc) return false;
  return !p.doc.eq(p.original ?? emptyPartDoc());
}

export const withFlags = (
  m: HFModel,
  flags: Partial<Pick<HFModel, 'titlePg' | 'evenAndOdd'>>,
): HFModel => ({ ...m, ...flags, flagsTouched: true });

/** Whether the user touched anything in this session (what `hfInput` has to send). */
export function hfChanged(m: HFModel): boolean {
  if (m.flagsTouched) return true;
  return HF_KINDS.some((k) => HF_SLOTS.some((s) => m[k][s].touched && !m[k][s].locked));
}

/** The plain input of SaveDocxFull.headerFooter, with only the parts touched in the session; null when nothing did. */
export function hfInput(m: HFModel): {
  titlePg: boolean;
  evenAndOddHeaders: boolean;
  header: Partial<Record<HFSlot, string>>;
  footer: Partial<Record<HFSlot, string>>;
} | null {
  if (!hfChanged(m)) return null;
  const docs = (kind: HFKind): Partial<Record<HFSlot, string>> => {
    const out: Partial<Record<HFSlot, string>> = {};
    for (const s of HF_SLOTS) {
      const p = m[kind][s];
      if (p.touched && !p.locked && p.doc) out[s] = JSON.stringify(p.doc.toJSON());
    }
    return out;
  };
  return {
    titlePg: m.titlePg,
    evenAndOddHeaders: m.evenAndOdd,
    header: docs('header'),
    footer: docs('footer'),
  };
}

/** The part shown on the page when nothing is being edited: the first page's header when it differs. */
export function displaySlot(m: HFModel, kind: HFKind): HFSlot {
  return kind === 'header' && m.titlePg ? 'first' : 'default';
}

/** A field node for the page number or the number of pages. */
export const pageField = (instr: 'PAGE' | 'NUMPAGES', result = '1'): PMNode =>
  schema.node('field', { instr, result });

/** Whether a document has a picture: the engine refuses one in a header or footer, and then refuses every save. */
export function hasImage(doc: PMNode): boolean {
  let found = false;
  doc.descendants((n) => {
    if (n.type === schema.nodes.image) found = true;
    return !found;
  });
  return found;
}

/** A pasted or dropped slice without its pictures (a header or footer cannot hold them). */
export function withoutImages(slice: Slice): Slice {
  const strip = (f: Fragment): Fragment => {
    const out: PMNode[] = [];
    f.forEach((n) => {
      if (n.type !== schema.nodes.image) out.push(n.copy(strip(n.content)));
    });
    return Fragment.fromArray(out);
  };
  return new Slice(strip(slice.content), slice.openStart, slice.openEnd);
}
