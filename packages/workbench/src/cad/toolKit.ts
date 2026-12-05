// Small pure helpers shared by the tool modules (tools.ts and the files it dispatches to). No imports
// from tools.ts at run time, so the modules can import this one without a cycle.
import type { Result, ToolState } from './tools';

export const positive = (n: number): boolean => Number.isFinite(n) && n > 0;
export const nonNegative = (n: number): boolean => Number.isFinite(n) && n >= 0;
export const norm360 = (a: number): number => ((a % 360) + 360) % 360;

/** The input was not accepted: the tool stays as it was and the line says why (office.cad.error.<key>). */
export const stay = (state: ToolState, error: string): Result => ({ state, error });

/** The tool is over; ops, a command or an effect go with it. */
export const done = (extra: Omit<Result, 'state'> = {}): Result => ({ state: null, ...extra });

/** What HATCH starts from (the panel of the tool changes them): Info.hatchPatterns has the names. */
export const HATCH_DEFAULTS = { pattern: 'ANSI31', scale: 1, angle: 0 } as const;

/** The angle of the polar array that fills the circle. */
export const FULL_CIRCLE = 360;

/** The most items of an array the engine takes (maxArrayItems of array.go); asking for more is refused before it is sent. */
export const MAX_ARRAY_ITEMS = 20000;

/** A positive whole number from a typed one (rows, columns, items), or null. */
export const wholeCount = (n: number): number | null => {
  const k = Math.round(n);
  return Number.isFinite(n) && k >= 1 ? k : null;
};

/** A very long way along a direction: the rubber band of a construction line, clipped by the canvas. */
export const FAR = 1e6;
