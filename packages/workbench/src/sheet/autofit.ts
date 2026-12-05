// Fitting a column to its text and a row to its height (a double click on the edge of a header). The
// text is measured with the canvas the grid is drawn with, over the cells of the line, so what the
// user sees is what decides; the engine only receives the size (a resize command).
import { FILTER_BTN, pxToChars, pxToPoints } from './model';
import type { StyleDTO } from './format';

/** The width in px of a text in a CSS font. */
export type Measure = (font: string, text: string) => number;

export interface FitCell {
  text: string;
  style?: StyleDTO | undefined;
}

const PAD = 4;

/** The CSS font of a cell style (the size is in px, at 100%). */
export function cssFont(st: StyleDTO | undefined, family: string): string {
  const px = Math.max(4, Math.round(((st?.fontSize || 11) * 96) / 72));
  const name = st?.fontName ? `"${st.fontName.replace(/"/g, '')}", ${family}` : family;
  return `${st?.italic ? 'italic ' : ''}${st?.bold ? 'bold ' : ''}${px}px ${name}`;
}

/** A measure on a canvas; without one (a test, a detached document) the width is estimated. */
export function canvasMeasure(): Measure {
  const ctx =
    typeof document === 'undefined' ? null : document.createElement('canvas').getContext('2d');
  if (!ctx) {
    return (font, text) => {
      const px = Number(/(\d+(?:\.\d+)?)px/.exec(font)?.[1] ?? 14);
      return text.length * px * 0.55;
    };
  }
  let current = '';
  return (font, text) => {
    if (font !== current) {
      ctx.font = font;
      current = font;
    }
    return ctx.measureText(text).width;
  };
}

/**
 * The width, in characters, that shows every text of a column on one line; 0 when there is nothing to
 * fit (the width goes back to the default). Wrapped cells do not count: their height follows the width.
 * `filterButton` makes room for the drop-down button of an auto filter over the header cell.
 */
export function fitColumnChars(
  cells: readonly FitCell[],
  measure: Measure,
  family: string,
  filterButton = false,
): number {
  let widest = 0;
  let any = false;
  for (const c of cells) {
    if (c.text === '' || c.style?.wrap) continue;
    any = true;
    const font = cssFont(c.style, family);
    const indent = c.style?.hAlign === 'left' || !c.style?.hAlign ? (c.style?.indent ?? 0) * 8 : 0;
    let w = 0;
    for (const line of c.text.split('\n')) w = Math.max(w, measure(font, line));
    widest = Math.max(widest, w + 2 * PAD + indent);
  }
  if (!any) return 0;
  if (filterButton) widest += FILTER_BTN;
  return Math.min(255, Math.ceil(pxToChars(widest, 1) * 10) / 10);
}

/** The lines a text takes in a width (px): words wrap, a line break starts a line. */
export function wrapCount(measure: Measure, font: string, text: string, width: number): number {
  let lines = 0;
  for (const para of text.split('\n')) {
    let cur = '';
    lines++;
    for (const word of para.split(' ')) {
      const next = cur ? `${cur} ${word}` : word;
      if (cur && measure(font, next) > width) {
        lines++;
        cur = word;
      } else cur = next;
    }
  }
  return lines;
}

/**
 * The height, in points, of a row that shows its cells whole; 0 when it is not worth a custom height
 * (nothing in it is larger than the default row). `widthOf` is the width in px of the cell's column.
 */
export function fitRowPoints(
  cells: readonly (FitCell & { width: number })[],
  measure: Measure,
  family: string,
  defaultPoints: number,
): number {
  let tallest = 0;
  for (const c of cells) {
    const font = cssFont(c.style, family);
    const px = Math.max(4, Math.round(((c.style?.fontSize || 11) * 96) / 72));
    const lines =
      c.style?.wrap && c.text !== '' ? wrapCount(measure, font, c.text, c.width - 2 * PAD) : 1;
    tallest = Math.max(tallest, lines * Math.round(px * 1.25) + (lines > 1 ? 4 : 0));
  }
  if (tallest === 0) return 0;
  const points = pxToPoints(tallest, 1);
  return points <= defaultPoints ? 0 : Math.ceil(points * 4) / 4;
}
