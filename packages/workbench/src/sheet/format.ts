// What the formatting commands of the sheet are made of (ADR-0075, ADR-0080), without React or the
// engine: the number-format presets, the decimals, the style of the cell in front as the toolbar shows
// it, and the commands (Op) that apply a format, a border or a merge to a range. The commands go to
// the engine as they are; the toolbar, the dialog and the hotkeys all build them here.
import type { SheetModel } from '../app/api';
import { MAX_COL, MAX_ROW, type Rect } from './model';

type Op = SheetModel.Op;
export const mkOp = (o: Partial<Op> & { op: string }): Op => o;

/** A partial format as the engine takes it (its fields are capitalized: xlsx.StylePatch). */
export interface StylePatch {
  Bold?: boolean;
  Italic?: boolean;
  Underline?: boolean;
  Strike?: boolean;
  FontName?: string;
  FontSize?: number;
  FontColor?: string;
  Fill?: string;
  NumFmt?: string;
  HAlign?: string;
  VAlign?: string;
  Wrap?: boolean;
  Indent?: number;
  Border?: { Edges: string[]; Style: string; Color: string };
}

export const setStyleOp = (sheet: string, range: Rect, style: StylePatch): Op =>
  mkOp({ op: 'setStyle', sheet, range, style: style });

// ---- number formats ----

export type NumFmtId =
  | 'general'
  | 'number'
  | 'currency'
  | 'accounting'
  | 'date'
  | 'time'
  | 'percent'
  | 'fraction'
  | 'scientific'
  | 'text';

export const NUM_FMT_IDS: readonly NumFmtId[] = [
  'general',
  'number',
  'currency',
  'accounting',
  'date',
  'time',
  'percent',
  'fraction',
  'scientific',
  'text',
];

type Lang = 'it' | 'en';

/** The format code of each preset (the file's syntax: "." decimal, "," thousands), by language. */
export function presetCode(id: NumFmtId, lang: Lang): string {
  const it = lang === 'it';
  switch (id) {
    case 'general':
      return 'General';
    case 'number':
      return '0.00';
    case 'currency':
      return it ? '#,##0.00\\ "€"' : '"$"#,##0.00';
    case 'accounting':
      return it
        ? '_-* #,##0.00\\ "€"_-;\\-* #,##0.00\\ "€"_-;_-* "-"??\\ "€"_-;_-@_-'
        : '_("$"* #,##0.00_);_("$"* \\(#,##0.00\\);_("$"* "-"??_);_(@_)';
    case 'date':
      return it ? 'dd/mm/yyyy' : 'm/d/yyyy';
    case 'time':
      return 'hh:mm:ss';
    case 'percent':
      return '0.00%';
    case 'fraction':
      return '# ?/?';
    case 'scientific':
      return '0.00E+00';
    case 'text':
      return '@';
  }
}

/** The preset a format code belongs to ('custom' for any other), whatever the number of decimals. */
export function presetOf(code: string | undefined): NumFmtId | 'custom' {
  const c = (code ?? '').trim();
  if (c === '' || c === 'General') return 'general';
  if (c === '@') return 'text';
  if (/E[+-]0/i.test(c)) return 'scientific';
  if (/^_?\(?.*\*/.test(c) && /[?]{2}/.test(c)) return 'accounting';
  if (/[$€£¥]/.test(c) || /\[\$/.test(c)) return 'currency';
  if (/^[0#,.]*0%$/.test(c) || /^0(\.0+)?%$/.test(c)) return 'percent';
  if (/\?+\/[?\d]+/.test(c)) return 'fraction';
  const stripped = c.replace(/"[^"]*"|\[[^\]]*\]|\\./g, '');
  const hasTime = /[hs]|AM\/PM|A\/P/i.test(stripped);
  if (/[dy]/i.test(stripped) || (!hasTime && /m/i.test(stripped))) return 'date';
  if (hasTime) return 'time';
  if (/^#?,?#*0(\.0+)?$/.test(c)) return 'number';
  return 'custom';
}

/**
 * The code after one more (delta 1) or one less (-1) decimal in its first numeric section. General
 * takes a fixed format on the first increase and stays General on a decrease; text and formats
 * without digits are left alone.
 */
export function stepDecimals(code: string | undefined, delta: 1 | -1): string {
  const c = (code ?? '').trim();
  if (c === '' || c === 'General') return delta > 0 ? '0.0' : 'General';
  // walk the first section, skipping what is quoted, bracketed or escaped
  let i = 0;
  let last = -1; // the last digit placeholder before the exponent
  let dot = -1;
  let decEnd = -1; // the end of the placeholders that follow the decimal point
  scan: while (i < c.length) {
    const ch = c.charAt(i);
    switch (ch) {
      case ';':
        break scan;
      case '/':
        return c; // a fraction has no decimals to step
      case '"': {
        i = c.indexOf('"', i + 1);
        if (i < 0) return c;
        i++;
        continue scan;
      }
      case '[': {
        i = c.indexOf(']', i + 1);
        if (i < 0) return c;
        i++;
        continue scan;
      }
      case '\\':
      case '_':
      case '*':
        i += 2;
        continue scan;
      case 'E':
      case 'e':
        if (c.charAt(i + 1) === '+' || c.charAt(i + 1) === '-') break scan;
        break;
      case '.':
        if (dot < 0 && last === i - 1) {
          dot = i;
          decEnd = i + 1;
        }
        break;
      default:
        if ('0#?'.includes(ch)) {
          if (dot >= 0 && decEnd === i) decEnd = i + 1;
          last = i;
        }
    }
    i++;
  }
  if (last < 0) return c;
  if (delta > 0) {
    if (dot < 0) return c.slice(0, last + 1) + '.0' + c.slice(last + 1);
    return c.slice(0, decEnd) + '0' + c.slice(decEnd);
  }
  if (dot < 0) return c;
  if (decEnd - dot - 1 > 1) return c.slice(0, decEnd - 1) + c.slice(decEnd);
  return c.slice(0, dot) + c.slice(decEnd);
}

/** The decimals of the first numeric section of a code (0 when it has none). */
export function decimalsOf(code: string | undefined): number {
  let n = 0;
  let c = code ?? '';
  // each step towards fewer decimals removes one: count them until there is none
  for (; n < 30; n++) {
    const next = stepDecimals(c, -1);
    if (next === c) break;
    c = next;
  }
  return c === (code ?? '') ? 0 : n;
}

/** The code with exactly `n` decimals (the first numeric section). */
export function withDecimals(code: string, n: number): string {
  let c = code;
  let have = decimalsOf(c);
  for (let i = 0; i < 40 && have !== n; i++) {
    c = stepDecimals(c, have < n ? 1 : -1);
    have = decimalsOf(c);
  }
  return c;
}

// ---- the style of the cell in front ----

export type StyleDTO = SheetModel.StyleDTO;

export interface FormatState {
  fontName: string;
  fontSize: number;
  bold: boolean;
  italic: boolean;
  underline: boolean;
  strike: boolean;
  /** "RRGGBB" or '' (automatic). */
  fontColor: string;
  fill: string;
  hAlign: 'general' | 'left' | 'center' | 'right';
  vAlign: 'top' | 'center' | 'bottom';
  wrap: boolean;
  indent: number;
  numFmt: string;
  preset: NumFmtId | 'custom';
  borders: { l: string; r: string; t: string; b: string };
  merged: boolean;
}

export const DEFAULT_FONT_SIZE = 11;

/** What the toolbar shows for a style (a missing one is the default format of the file). */
export function formatState(st: StyleDTO | undefined, merged = false): FormatState {
  const h = st?.hAlign;
  const v = st?.vAlign;
  const color = (x: string | undefined): string => (x ?? '').replace(/^#/, '').toUpperCase();
  return {
    fontName: st?.fontName ?? '',
    fontSize: st?.fontSize || DEFAULT_FONT_SIZE,
    bold: !!st?.bold,
    italic: !!st?.italic,
    underline: !!st?.underline,
    strike: !!st?.strike,
    fontColor: color(st?.fontColor),
    fill: color(st?.fill),
    hAlign: h === 'left' || h === 'center' || h === 'right' ? h : 'general',
    vAlign: v === 'top' || v === 'center' ? v : 'bottom',
    wrap: !!st?.wrap,
    indent: st?.indent ?? 0,
    numFmt: st?.numFmt ?? 'General',
    preset: presetOf(st?.numFmt),
    borders: {
      l: st?.borderL ?? '',
      r: st?.borderR ?? '',
      t: st?.borderT ?? '',
      b: st?.borderB ?? '',
    },
    merged,
  };
}

// ---- borders ----

export type BorderPreset =
  'all' | 'outside' | 'inside' | 'top' | 'bottom' | 'left' | 'right' | 'none';
export const BORDER_PRESETS: readonly BorderPreset[] = [
  'all',
  'outside',
  'inside',
  'top',
  'bottom',
  'left',
  'right',
  'none',
];
export const BORDER_STYLES = [
  'thin',
  'medium',
  'thick',
  'dashed',
  'dotted',
  'double',
  'hair',
] as const;

const edge = (style: string, color: string, e: string[]): StylePatch => ({
  Border: { Edges: e, Style: style, Color: color },
});

/**
 * The commands that draw a border preset on a range. "outside" is four edges of the cells on the
 * boundary; "inside" the lines between the cells (none for a single cell). "none" clears every edge.
 */
export function borderOps(
  sheet: string,
  r: Rect,
  preset: BorderPreset,
  style: string,
  color: string,
): Op[] {
  const col = color ? (color.startsWith('#') ? color : '#' + color) : '';
  const at = (range: Rect, p: StylePatch): Op => setStyleOp(sheet, range, p);
  const top: Rect = { ...r, r2: r.r1 };
  const bottom: Rect = { ...r, r1: r.r2 };
  const left: Rect = { ...r, c2: r.c1 };
  const right: Rect = { ...r, c1: r.c2 };
  switch (preset) {
    case 'none':
      return [at(r, edge('', '', ['none']))];
    case 'all':
      return [at(r, edge(style, col, ['all']))];
    case 'top':
      return [at(top, edge(style, col, ['top']))];
    case 'bottom':
      return [at(bottom, edge(style, col, ['bottom']))];
    case 'left':
      return [at(left, edge(style, col, ['left']))];
    case 'right':
      return [at(right, edge(style, col, ['right']))];
    case 'outside':
      return [
        at(top, edge(style, col, ['top'])),
        at(bottom, edge(style, col, ['bottom'])),
        at(left, edge(style, col, ['left'])),
        at(right, edge(style, col, ['right'])),
      ];
    case 'inside': {
      const ops: Op[] = [];
      // the lines between rows: the bottom of every row but the last; between columns: the right edge
      if (r.r2 > r.r1) ops.push(at({ ...r, r2: r.r2 - 1 }, edge(style, col, ['bottom'])));
      if (r.c2 > r.c1) ops.push(at({ ...r, c2: r.c2 - 1 }, edge(style, col, ['right'])));
      return ops;
    }
  }
}

/** A selection of whole rows or columns is cut to what holds data for operations that read cells. */
export const isWholeColumns = (r: Rect): boolean => r.r1 === 0 && r.r2 === MAX_ROW;
export const isWholeRows = (r: Rect): boolean => r.c1 === 0 && r.c2 === MAX_COL;

// ---- colours ----

/** "#rrggbb" for the engine from a colour input's value (already "#rrggbb"). */
export const hexOf = (v: string): string => (v.startsWith('#') ? v : '#' + v);

/** "#rrggbb" of a state colour for a colour input (black when it is automatic). */
export const inputColor = (v: string, fallback = '000000'): string =>
  '#' + (/^[0-9a-fA-F]{6}$/.test(v) ? v : fallback).toLowerCase();

export const FONT_SIZES: readonly number[] = [8, 9, 10, 11, 12, 14, 16, 18, 20, 24, 28, 36, 48, 72];

/** Fonts the format bar offers first (the file's own font is added when it is not among them). */
export const FONT_FAMILIES: readonly string[] = [
  'Calibri',
  'Arial',
  'Helvetica',
  'Verdana',
  'Tahoma',
  'Trebuchet MS',
  'Georgia',
  'Times New Roman',
  'Courier New',
  'Consolas',
];
