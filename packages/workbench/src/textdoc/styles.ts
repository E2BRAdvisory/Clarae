// Styles of the document (ADR-0080): what a style is made of, and the pure functions behind the Styles
// pane: a style from the selection, "update from selection", the values of the edit dialog, and a new
// unique id. The engine takes styles back through SaveDocxFull.styles (schema.md, "Styles"): a style
// has `pPr` (the paragraph properties of the table of the schema, in twips, plus `align` and `indent`)
// and `rPr` (bold, italic, strike, underline, vertAlign, color, highlight, fontSize, fontFamily, lang).
// A character style cannot be put on a run (the run's style stays in the engine's opaque token), so
// applying one gives the text the formatting the style describes.
import type { Mark, Node as PMNode } from '@milkdown/kit/prose/model';
import type { Command, EditorState } from '@milkdown/kit/prose/state';
import type { OfficeModel } from '../app/api';
import { activeMarks, currentBlock } from './editing';
import { applyMark } from './marksState';
import { PARAGRAPH_ATTRS, schema } from './schema';

export type StyleDef = OfficeModel.DocxStyle;
type Bag = Record<string, unknown>;

/** The paragraph properties a style can carry (the schema's, plus alignment and indent). */
const PPR_KEYS = ['align', 'indent', ...PARAGRAPH_ATTRS] as const;

const nonEmpty = (v: unknown): boolean =>
  v !== null &&
  v !== undefined &&
  v !== false &&
  !(Array.isArray(v) && v.length === 0) &&
  !(typeof v === 'object' && !Array.isArray(v) && Object.keys(v).length === 0);

/** The `pPr` of a style from the attributes of a paragraph. */
export function pPrOf(block: PMNode | null): Bag {
  const out: Bag = {};
  for (const k of PPR_KEYS) {
    const v: unknown = block?.attrs[k];
    if (nonEmpty(v)) out[k] = v;
  }
  return out;
}

/** The `rPr` of a style from the marks in force. */
export function rPrOf(marks: readonly Mark[]): Bag {
  const out: Bag = {};
  for (const m of marks) {
    const v: unknown = m.attrs.value;
    switch (m.type.name) {
      case 'bold':
      case 'italic':
      case 'strike':
        out[m.type.name] = true;
        break;
      case 'underline':
        out.underline =
          typeof m.attrs.style === 'string' && m.attrs.style ? m.attrs.style : 'single';
        break;
      case 'sup':
        out.vertAlign = 'superscript';
        break;
      case 'sub':
        out.vertAlign = 'subscript';
        break;
      case 'color':
      case 'highlight':
      case 'fontFamily':
      case 'lang':
        if (typeof v === 'string' && v !== '') out[m.type.name] = v;
        break;
      case 'fontSize':
        if (Number(v) > 0) out.fontSize = Number(v);
        break;
    }
  }
  return out;
}

/** A style id from a name: letters and digits only (as Word does), unique among `taken`. */
export function newStyleId(name: string, taken: readonly string[]): string {
  const base = name.replace(/[^\p{L}\p{N}]+/gu, '') || 'Style';
  const set = new Set(taken.map((t) => t.toLowerCase()));
  for (let n = 0; ; n++) {
    const id = n === 0 ? base : base + n;
    if (!set.has(id.toLowerCase())) return id;
  }
}

/** Whether a name is already used by another style (names are compared case-insensitively). */
export const nameTaken = (styles: readonly StyleDef[], name: string, exceptId?: string): boolean =>
  styles.some(
    (s) => s.id !== exceptId && s.name.trim().toLowerCase() === name.trim().toLowerCase(),
  );

/** The default paragraph style (what a style is based on when it names nothing). */
export const defaultParagraphStyle = (styles: readonly StyleDef[]): StyleDef | undefined =>
  styles.find((s) => s.kind === 'paragraph' && s.default === true);

/** A new paragraph style that looks like the paragraph and the text at the cursor. */
export function styleFromSelection(
  state: EditorState,
  name: string,
  styles: readonly StyleDef[],
): StyleDef {
  const base = defaultParagraphStyle(styles);
  const def: Bag = {
    id: newStyleId(
      name,
      styles.map((s) => s.id),
    ),
    name: name.trim(),
    kind: 'paragraph',
    qFormat: true,
  };
  if (base) {
    def.basedOn = base.id;
    def.next = def.id;
  }
  const pPr = pPrOf(currentBlock(state));
  const rPr = rPrOf(activeMarks(state));
  if (Object.keys(pPr).length > 0) def.pPr = pPr;
  if (Object.keys(rPr).length > 0) def.rPr = rPr;
  return def as unknown as StyleDef;
}

/** A style with the paragraph and character formatting at the cursor in place of its own. */
export function updateFromSelection(state: EditorState, style: StyleDef): StyleDef {
  const next: Bag = { ...style };
  delete next.pPr;
  delete next.rPr;
  const pPr = pPrOf(currentBlock(state));
  const rPr = rPrOf(activeMarks(state));
  if (style.kind === 'paragraph' && Object.keys(pPr).length > 0) next.pPr = pPr;
  if (Object.keys(rPr).length > 0) next.rPr = rPr;
  return next as unknown as StyleDef;
}

/** A style the file lists, or a new one the editor adds, by id: the list with `style` put in it. */
export function upsert(styles: readonly StyleDef[], style: StyleDef): StyleDef[] {
  const i = styles.findIndex((s) => s.id === style.id);
  if (i < 0) return [...styles, style];
  const out = [...styles];
  out[i] = style;
  return out;
}

/** The ids of the styles that differ between two lists (and the new ones). */
export function changedIds(before: readonly StyleDef[], after: readonly StyleDef[]): string[] {
  const was = new Map(before.map((s) => [s.id, JSON.stringify(s)]));
  return after.filter((s) => was.get(s.id) !== JSON.stringify(s)).map((s) => s.id);
}

/**
 * The styles to send with a save: those the user touched in this session, whatever they equal now. The
 * engine's baseline is its last write, not the file as it was opened, so a style brought back to its first
 * values must still be sent. The engine skips a style that equals its own.
 */
export const touchedStyles = (now: readonly StyleDef[], touched: ReadonlySet<string>): StyleDef[] =>
  now.filter((s) => touched.has(s.id));

/** The marks a character style describes, applied as direct formatting to the selection (one step). */
export function applyCharacterStyle(style: StyleDef): Command {
  const r = (style.rPr ?? {}) as Bag;
  const steps: [string, Bag][] = [];
  for (const k of ['bold', 'italic', 'strike'] as const) if (r[k] === true) steps.push([k, {}]);
  if (typeof r.underline === 'string') steps.push(['underline', { style: r.underline }]);
  if (r.vertAlign === 'superscript') steps.push(['sup', {}]);
  if (r.vertAlign === 'subscript') steps.push(['sub', {}]);
  for (const k of ['color', 'highlight', 'fontFamily', 'lang'] as const)
    if (typeof r[k] === 'string') steps.push([k, { value: r[k] }]);
  if (Number(r.fontSize) > 0) steps.push(['fontSize', { value: Number(r.fontSize) }]);
  return (state, dispatch) => {
    if (steps.length === 0) return false;
    if (dispatch) {
      const tr = state.tr;
      for (const [name, attrs] of steps) applyMark(tr, state, schema.marks[name]!, attrs);
      dispatch(tr.scrollIntoView());
    }
    return true;
  };
}

// ---- the edit dialog ----

/** The values of the dialog for one style (strings, as the fields hold them; points for lengths). */
export interface StyleForm {
  name: string;
  basedOn: string;
  next: string;
  fontFamily: string;
  fontSize: string;
  bold: boolean;
  italic: boolean;
  underline: boolean;
  strike: boolean;
  color: string;
  align: string;
  before: string;
  after: string;
  lines: string;
  left: string;
  firstLine: string;
  keepNext: boolean;
  keepLines: boolean;
  pageBreakBefore: boolean;
}

const pt = (twips: unknown): string =>
  typeof twips === 'number' && Number.isFinite(twips)
    ? String(Math.round((twips / 20) * 100) / 100)
    : '';
const twips = (points: string): number | undefined => {
  const n = Number(points.replace(',', '.'));
  return points.trim() !== '' && Number.isFinite(n) && n >= 0
    ? Math.round(Math.min(1584, n) * 20)
    : undefined;
};

export function formOf(style: StyleDef): StyleForm {
  const p = (style.pPr ?? {}) as Bag;
  const r = (style.rPr ?? {}) as Bag;
  const sp = (p.spacing ?? {}) as Bag;
  const ind = (p.indent ?? {}) as Bag;
  const auto = sp.lineRule === undefined || sp.lineRule === 'auto';
  return {
    name: style.name,
    basedOn: style.basedOn ?? '',
    next: style.next ?? '',
    fontFamily: typeof r.fontFamily === 'string' ? r.fontFamily : '',
    fontSize: Number(r.fontSize) > 0 ? String(r.fontSize) : '',
    bold: r.bold === true,
    italic: r.italic === true,
    underline: typeof r.underline === 'string' && r.underline !== 'none',
    strike: r.strike === true,
    color: typeof r.color === 'string' ? r.color : '',
    align: typeof p.align === 'string' ? p.align : '',
    before: pt(sp.before),
    after: pt(sp.after),
    lines:
      auto && typeof sp.line === 'number' ? String(Math.round((sp.line / 240) * 100) / 100) : '',
    left: pt(ind.left),
    firstLine: pt(ind.firstLine),
    keepNext: p.keepNext === true,
    keepLines: p.keepLines === true,
    pageBreakBefore: p.pageBreakBefore === true,
  };
}

/**
 * The style the dialog describes: `style` with the fields in place of the modelled properties. What the
 * form does not show (tabs, borders, shading, a hanging indent, an exact line height) is kept.
 */
export function styleOf(style: StyleDef, f: StyleForm): StyleDef {
  const p: Bag = { ...((style.pPr ?? {}) as Bag) };
  const r: Bag = { ...((style.rPr ?? {}) as Bag) };
  const put = (bag: Bag, k: string, v: unknown): void => {
    if (nonEmpty(v)) bag[k] = v;
    else delete bag[k];
  };
  put(p, 'align', f.align || null);
  const sp: Bag = { ...((p.spacing ?? {}) as Bag) };
  const before = twips(f.before);
  const after = twips(f.after);
  put(sp, 'before', before ?? null);
  put(sp, 'after', after ?? null);
  const lines = Number(f.lines.replace(',', '.'));
  if (f.lines.trim() !== '' && Number.isFinite(lines) && lines > 0) {
    sp.line = Math.round(Math.min(132, lines) * 240);
    sp.lineRule = 'auto';
  } else if (sp.lineRule === undefined || sp.lineRule === 'auto') {
    delete sp.line;
    delete sp.lineRule;
  }
  put(p, 'spacing', sp);
  const ind: Bag = { ...((p.indent ?? {}) as Bag) };
  put(ind, 'left', twips(f.left) ?? null);
  const first = twips(f.firstLine);
  if (first !== undefined) {
    put(ind, 'firstLine', first);
    delete ind.hanging;
  } else if (ind.hanging === undefined) delete ind.firstLine;
  put(p, 'indent', ind);
  put(p, 'keepNext', f.keepNext || null);
  put(p, 'keepLines', f.keepLines || null);
  put(p, 'pageBreakBefore', f.pageBreakBefore || null);
  put(r, 'fontFamily', f.fontFamily || null);
  const size = Number(f.fontSize.replace(',', '.'));
  put(
    r,
    'fontSize',
    Number.isFinite(size) && size > 0 ? Math.round(Math.min(1638, size) * 2) / 2 : null,
  );
  put(r, 'bold', f.bold || null);
  put(r, 'italic', f.italic || null);
  put(r, 'strike', f.strike || null);
  put(
    r,
    'underline',
    f.underline
      ? typeof r.underline === 'string' && r.underline !== 'none'
        ? r.underline
        : 'single'
      : null,
  );
  put(r, 'color', /^[0-9a-fA-F]{6}$/.test(f.color) ? f.color.toUpperCase() : null);
  const next: Bag = { ...style, name: f.name.trim() };
  put(next, 'basedOn', f.basedOn || null);
  put(next, 'next', f.next || null);
  put(next, 'pPr', style.kind === 'paragraph' ? p : null);
  put(next, 'rPr', r);
  return next as unknown as StyleDef;
}

/** A sample of a style for the pane: its font properties as CSS values (set through the CSSOM). */
export function sampleLooks(style: StyleDef): {
  fontFamily?: string;
  fontSize?: string;
  fontWeight?: string;
  fontStyle?: string;
  textDecoration?: string;
  color?: string;
} {
  const r = (style.rPr ?? {}) as Bag;
  const out: ReturnType<typeof sampleLooks> = {};
  if (typeof r.fontFamily === 'string') out.fontFamily = r.fontFamily;
  // the pane is a list: sizes are capped so a title does not take the whole pane
  if (Number(r.fontSize) > 0) out.fontSize = Math.min(18, Math.max(9, Number(r.fontSize))) + 'pt';
  if (r.bold === true) out.fontWeight = 'bold';
  if (r.italic === true) out.fontStyle = 'italic';
  const deco = [
    typeof r.underline === 'string' && r.underline !== 'none' ? 'underline' : '',
    r.strike === true ? 'line-through' : '',
  ]
    .filter(Boolean)
    .join(' ');
  if (deco) out.textDecoration = deco;
  if (typeof r.color === 'string' && /^[0-9a-fA-F]{6}$/.test(r.color)) out.color = '#' + r.color;
  return out;
}

/** The styles that are neither the table nor the numbering ones: the pane lists these. */
export const listedStyles = (styles: readonly StyleDef[]): StyleDef[] =>
  styles.filter((s) => s.kind === 'paragraph' || s.kind === 'character');
