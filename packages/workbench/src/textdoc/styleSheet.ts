// The look of the paragraph styles of the document (ADR-0080, wave 2). A paragraph that names a style shows
// `data-style` (schema.ts); this turns the styles the document uses into rules for that attribute, so a
// heading, a quotation or a style the user made looks like what the file says. Direct formatting (the
// attributes and marks of the node, set through the CSSOM on its element) is inline and always wins.
//
// The rules are a constructable stylesheet: not a <style> element and not a style attribute, so the CSP
// (no inline style) allows them. A browser without constructable sheets (jsdom) simply shows the plain page.
import type { OfficeModel } from '../app/api';
import { ptToPx, twipToPx } from './schema';

type Style = OfficeModel.DocxStyle;
type Bag = Record<string, unknown>;

const HEX = /^[0-9a-fA-F]{6}$/;

/** A font name as a CSS string: only the characters a font name has, quoted. */
const fontName = (v: string): string => '"' + v.replace(/[^\p{L}\p{N} _.,-]/gu, '') + '"';

/** A style id as an attribute selector value (ids come from the file: quotes and backslashes are escaped). */
const attrValue = (id: string): string =>
  '"' + id.replace(/[\\"\n\r]/g, (c) => '\\' + c.charCodeAt(0).toString(16) + ' ') + '"';

/** The style and the ones it is based on, nearest last, each once (a cycle in a bad file ends the walk). */
function chain(styles: ReadonlyMap<string, Style>, id: string): Style[] {
  const out: Style[] = [];
  const seen = new Set<string>();
  for (
    let cur = styles.get(id);
    cur && !seen.has(cur.id);
    cur = cur.basedOn ? styles.get(cur.basedOn) : undefined
  ) {
    seen.add(cur.id);
    out.unshift(cur);
  }
  return out;
}

const px = (twips: number): string => twipToPx(twips) + 'px';

/** The declarations of one resolved style (pPr then rPr; every value is a number or a checked token). */
export function declarations(pPr: Bag, rPr: Bag): string[] {
  const d: string[] = [];
  if (typeof pPr.align === 'string' && ['left', 'center', 'right', 'justify'].includes(pPr.align))
    d.push('text-align:' + pPr.align);
  const ind = pPr.indent as
    { left?: number; right?: number; firstLine?: number; hanging?: number } | undefined;
  if (ind) {
    if (ind.left) d.push('margin-left:' + px(ind.left));
    if (ind.right) d.push('margin-right:' + px(ind.right));
    if (ind.hanging) d.push('text-indent:' + px(-ind.hanging));
    else if (ind.firstLine) d.push('text-indent:' + px(ind.firstLine));
  }
  const sp = pPr.spacing as
    { before?: number; after?: number; line?: number; lineRule?: string } | undefined;
  if (sp) {
    if (sp.before !== undefined) d.push('margin-top:' + px(sp.before));
    if (sp.after !== undefined) d.push('margin-bottom:' + px(sp.after));
    if (sp.line !== undefined && sp.line > 0) {
      if (sp.lineRule === 'exact') d.push('line-height:' + px(sp.line));
      else if (sp.lineRule === 'atLeast') d.push('min-height:' + px(sp.line));
      else d.push('line-height:' + (sp.line / 240) * 1.4);
    }
  }
  const sh = pPr.shading as { fill?: string } | undefined;
  if (sh && typeof sh.fill === 'string' && HEX.test(sh.fill))
    d.push('background-color:#' + sh.fill);
  const bd = pPr.borders as
    Record<string, { style?: string; size?: number; color?: string } | undefined> | undefined;
  if (bd) {
    for (const side of ['top', 'right', 'bottom', 'left'] as const) {
      const b = bd[side];
      if (!b || !b.style || b.style === 'nil' || b.style === 'none') continue;
      const w = Math.max(1, Math.round((b.size ?? 4) / 6));
      const kind = ['dotted', 'dashed', 'double'].includes(b.style) ? b.style : 'solid';
      const color =
        typeof b.color === 'string' && HEX.test(b.color) ? '#' + b.color : 'currentColor';
      d.push(`border-${side}:${kind === 'double' ? Math.max(3, w * 3) : w}px ${kind} ${color}`);
    }
  }
  if (rPr.bold === true) d.push('font-weight:bold');
  if (rPr.italic === true) d.push('font-style:italic');
  const deco = [
    typeof rPr.underline === 'string' && rPr.underline !== 'none' ? 'underline' : '',
    rPr.strike === true ? 'line-through' : '',
  ].filter(Boolean);
  if (deco.length > 0) d.push('text-decoration:' + deco.join(' '));
  if (typeof rPr.color === 'string' && HEX.test(rPr.color)) d.push('color:#' + rPr.color);
  if (Number(rPr.fontSize) > 0)
    d.push('font-size:' + Math.round(ptToPx(Number(rPr.fontSize)) * 100) / 100 + 'px');
  if (typeof rPr.fontFamily === 'string' && rPr.fontFamily !== '')
    d.push('font-family:' + fontName(rPr.fontFamily));
  return d;
}

/**
 * The CSS of the paragraph styles in `used`: each style with the properties it inherits through basedOn,
 * under `scope` (a class of the one editor, so two documents side by side keep their own looks).
 */
export function styleCss(
  styles: readonly Style[],
  scope: string,
  used?: ReadonlySet<string>,
): string {
  const byId = new Map(styles.map((s) => [s.id, s]));
  const rules: string[] = [];
  const ids = used ?? new Set(styles.filter((s) => s.kind === 'paragraph').map((s) => s.id));
  for (const id of ids) {
    const own = byId.get(id);
    if (!own || own.kind !== 'paragraph') continue;
    let pPr: Bag = {};
    let rPr: Bag = {};
    for (const s of chain(byId, id)) {
      if (s.kind !== 'paragraph') continue;
      pPr = { ...pPr, ...(s.pPr as Bag | undefined) };
      rPr = { ...rPr, ...(s.rPr as Bag | undefined) };
    }
    const d = declarations(pPr, rPr);
    if (d.length > 0) {
      rules.push(`${scope} [data-style=${attrValue(id)}]{${d.join(';')}}`);
      // a paragraph that names no style is of the default one
      if (own.default === true) rules.push(`${scope} p:not([data-style]){${d.join(';')}}`);
    }
  }
  return rules.join('\n');
}

let seq = 0;

/** A class for the page of one editor, to scope its rules. */
export const newScope = (): string => 'td-doc-' + ++seq;

/** A constructable stylesheet of one editor, adopted by the document and dropped with the editor. */
export class DocStyleSheet {
  private sheet: CSSStyleSheet | null = null;
  private css = '';

  constructor() {
    if (typeof CSSStyleSheet === 'function' && 'adoptedStyleSheets' in document) {
      try {
        this.sheet = new CSSStyleSheet();
        document.adoptedStyleSheets = [...document.adoptedStyleSheets, this.sheet];
      } catch {
        this.sheet = null;
      }
    }
  }

  set(css: string): void {
    if (css === this.css) return;
    this.css = css;
    this.sheet?.replaceSync(css);
  }

  dispose(): void {
    if (!this.sheet) return;
    const sheet = this.sheet;
    document.adoptedStyleSheets = document.adoptedStyleSheets.filter((s) => s !== sheet);
    this.sheet = null;
  }
}
