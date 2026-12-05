// The colors of a chart (ADR-0081). A series says its own color (RGB, or the name of a color of the theme
// of the file) or leaves it automatic. The engine does not hand over the theme of the workbook, so a color
// of the theme is read in the default Office palette unless the caller brings its own (a presentation does).
// These are colors of the document, not of the interface, which only uses tokens.
import type { ChartSeries } from '../../app/sheetModel';

/** accent1..accent6 of the default Office theme: what an automatic series cycles through. */
export const DEFAULT_ACCENTS: readonly string[] = [
  '#4472c4',
  '#ed7d31',
  '#a5a5a5',
  '#ffc000',
  '#5b9bd5',
  '#70ad47',
];

const SCHEME_NAMES: Record<string, string> = {
  dk1: '#000000',
  tx1: '#000000',
  lt1: '#ffffff',
  bg1: '#ffffff',
  dk2: '#44546a',
  tx2: '#44546a',
  lt2: '#e7e6e6',
  bg2: '#e7e6e6',
  hlink: '#0563c1',
  folHlink: '#954f72',
};

export type ThemeAccents = readonly string[];

function parseHex(hex: string): [number, number, number] | null {
  const m = /^#([0-9a-f]{6})$/i.exec(hex);
  if (!m) return null;
  const n = parseInt(m[1] as string, 16);
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
}

const toHex = (r: number, g: number, b: number): string =>
  '#' +
  [r, g, b]
    .map((v) =>
      Math.max(0, Math.min(255, Math.round(v)))
        .toString(16)
        .padStart(2, '0'),
    )
    .join('');

/** A color made darker (factor < 1) or lighter (factor > 1). */
export function shade(hex: string, factor: number): string {
  const c = parseHex(hex);
  if (!c) return hex;
  if (factor <= 1) return toHex(c[0] * factor, c[1] * factor, c[2] * factor);
  const k = factor - 1;
  return toHex(c[0] + (255 - c[0]) * k, c[1] + (255 - c[1]) * k, c[2] + (255 - c[2]) * k);
}

/** The color of the automatic series (or slice) number `i`: the accents, then their darker and lighter ones. */
export function autoColor(i: number, accents: ThemeAccents = DEFAULT_ACCENTS): string {
  const n = accents.length || 1;
  const base = accents[i % n] ?? DEFAULT_ACCENTS[i % DEFAULT_ACCENTS.length] ?? '#4472c4';
  const round = Math.floor(i / n);
  if (round === 0) return base;
  return shade(base, round % 2 === 1 ? 0.7 : 1.4);
}

/** A color of the theme by its name ("accent3", "dk2"), or undefined for a name nobody knows. */
export function schemeColor(
  name: string,
  accents: ThemeAccents = DEFAULT_ACCENTS,
): string | undefined {
  const m = /^accent([1-6])$/.exec(name);
  if (m) return accents[Number(m[1]) - 1] ?? DEFAULT_ACCENTS[Number(m[1]) - 1];
  return SCHEME_NAMES[name];
}

/** The color a series is drawn in: its own, its theme color, or the automatic one for its place. */
export function seriesColor(
  s: Pick<ChartSeries, 'color' | 'scheme'>,
  order: number,
  accents: ThemeAccents = DEFAULT_ACCENTS,
): string {
  if (s.color && parseHex(s.color)) return s.color;
  if (s.scheme) {
    const c = schemeColor(s.scheme, accents);
    if (c) return c;
  }
  return autoColor(order, accents);
}

/** Black or white, whichever reads better on a color of the document (labels over a slice). */
export function readableOn(hex: string): string {
  const c = parseHex(hex);
  if (!c) return '#000000';
  const lin = (v: number): number => {
    const x = v / 255;
    return x <= 0.03928 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4;
  };
  const l = 0.2126 * lin(c[0]) + 0.7152 * lin(c[1]) + 0.0722 * lin(c[2]);
  return l > 0.179 ? '#000000' : '#ffffff';
}
