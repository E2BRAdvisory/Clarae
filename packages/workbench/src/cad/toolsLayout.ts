// The tool of the layouts (ADR-0084): MVIEW makes a viewport on the sheet from two corners, in millimetres of
// paper. The view fills in the layout the tool was started on (the tool does not know it).
import type { Pt } from './geometry';
import { done, stay } from './toolKit';
import type { Expect, Prompt, Result, Shape, ToolImpl } from './tools';

export type MviewState = { tool: 'mview'; corner: Pt | null };
/** The window of a plot drawn on the screen (two corners, drawing units): the plot dialog comes back with it. */
export type PlotWindowState = { tool: 'plotwindow'; corner: Pt | null };

const mview: ToolImpl<MviewState> = {
  begin: () => ({ state: { tool: 'mview', corner: null } }),
  expects: (): Expect => ({ point: true }),
  prompt: (s): Prompt => ({ key: s.corner ? 'mview_second' : 'mview_first' }),
  anchor: (s) => s.corner,
  feed(s, input): Result {
    if (input.kind === 'cancel' || input.kind === 'enter') return done();
    if (input.kind !== 'point') return stay(s, 'point');
    if (!s.corner) return { state: { tool: 'mview', corner: input.p } };
    if (input.p.x === s.corner.x || input.p.y === s.corner.y) return stay(s, 'flatRect');
    return done({
      ops: [{ op: 'addViewport', rect: [s.corner.x, s.corner.y, input.p.x, input.p.y] }],
    });
  },
  preview(s, cursor): Shape[] {
    const c = s.corner;
    if (!c) return [];
    return [
      {
        kind: 'poly',
        pts: [c, { x: cursor.x, y: c.y }, cursor, { x: c.x, y: cursor.y }],
        closed: true,
      },
    ];
  },
};

const plotwindow: ToolImpl<PlotWindowState> = {
  begin: () => ({ state: { tool: 'plotwindow', corner: null } }),
  expects: (): Expect => ({ point: true }),
  prompt: (s): Prompt => ({ key: s.corner ? 'plotwindow_second' : 'plotwindow_first' }),
  anchor: (s) => s.corner,
  feed(s, input): Result {
    if (input.kind === 'cancel' || input.kind === 'enter') return done({ plotWindow: null });
    if (input.kind !== 'point') return stay(s, 'point');
    if (!s.corner) return { state: { tool: 'plotwindow', corner: input.p } };
    if (input.p.x === s.corner.x || input.p.y === s.corner.y) return stay(s, 'flatRect');
    return done({ plotWindow: { a: s.corner, b: input.p } });
  },
  preview(s, cursor): Shape[] {
    const c = s.corner;
    if (!c) return [];
    return [
      {
        kind: 'poly',
        pts: [c, { x: cursor.x, y: c.y }, cursor, { x: c.x, y: cursor.y }],
        closed: true,
      },
    ];
  },
};

export const LAYOUT_IMPLS = { mview, plotwindow } as const;
