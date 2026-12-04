// The command line of the drawing editor: command names and their short aliases, and the parsing of
// what is typed at a prompt (coordinates "x,y", "@dx,dy", polar "d<a", numbers, option letters).
import type { Pt } from './geometry';
import { expects, type CommandAction, type Input, type ToolName, type ToolState } from './tools';

/** The commands the line understands, with their aliases (ADR-0078 §4). */
const COMMANDS: Record<string, { tool: ToolName } | { action: CommandAction }> = {
  line: { tool: 'line' },
  l: { tool: 'line' },
  pline: { tool: 'pline' },
  pl: { tool: 'pline' },
  polyline: { tool: 'pline' },
  circle: { tool: 'circle' },
  c: { tool: 'circle' },
  arc: { tool: 'arc' },
  a: { tool: 'arc' },
  rect: { tool: 'rect' },
  rec: { tool: 'rect' },
  rectangle: { tool: 'rect' },
  rectang: { tool: 'rect' },
  text: { tool: 'text' },
  t: { tool: 'text' },
  dtext: { tool: 'text' },
  move: { tool: 'move' },
  m: { tool: 'move' },
  copy: { tool: 'copy' },
  co: { tool: 'copy' },
  cp: { tool: 'copy' },
  rotate: { tool: 'rotate' },
  ro: { tool: 'rotate' },
  scale: { tool: 'scale' },
  sc: { tool: 'scale' },
  erase: { tool: 'erase' },
  e: { tool: 'erase' },
  delete: { tool: 'erase' },
  offset: { tool: 'offset' },
  o: { tool: 'offset' },
  zoom: { tool: 'zoom' },
  z: { tool: 'zoom' },
  undo: { action: 'undo' },
  u: { action: 'undo' },
  redo: { action: 'redo' },
};

export type Parsed =
  | { kind: 'tool'; tool: ToolName }
  | { kind: 'action'; action: CommandAction }
  | { kind: 'unknown'; word: string };

/** Reads a command typed at the empty prompt: "L", "pline", "ZOOM E", "ze". */
export function parseCommand(text: string): Parsed | null {
  const words = text.trim().toLowerCase().split(/\s+/).filter(Boolean);
  if (!words.length) return null;
  const [first = '', second] = words;
  if ((first === 'zoom' || first === 'z') && second && second.startsWith('e'))
    return { kind: 'action', action: 'zoomExtents' };
  if (first === 'ze') return { kind: 'action', action: 'zoomExtents' };
  const hit = COMMANDS[first];
  if (!hit) return { kind: 'unknown', word: first };
  return 'tool' in hit ? { kind: 'tool', tool: hit.tool } : { kind: 'action', action: hit.action };
}

/** A finite number (also "-.5", "1e3"), or null. */
export function parseNumber(text: string): number | null {
  const t = text.trim();
  if (!/^[+-]?(\d+\.?\d*|\.\d+)(e[+-]?\d+)?$/i.test(t)) return null;
  const n = Number(t);
  return Number.isFinite(n) ? n : null;
}

/**
 * A coordinate: "x,y" absolute, "@dx,dy" relative to `anchor` (the origin when there is none),
 * "d<a" and "@d<a" polar (distance and angle in degrees). Null when it is none of these.
 */
export function parseCoord(text: string, anchor: Pt | null): Pt | null {
  let t = text.trim();
  const relative = t.startsWith('@');
  if (relative) t = t.slice(1);
  const base = relative ? (anchor ?? { x: 0, y: 0 }) : { x: 0, y: 0 };
  const polar = /^([^<,]+)<([^<,]+)$/.exec(t);
  if (polar) {
    const d = parseNumber(polar[1] ?? '');
    const a = parseNumber(polar[2] ?? '');
    if (d === null || a === null) return null;
    const r = (a * Math.PI) / 180;
    return { x: base.x + d * Math.cos(r), y: base.y + d * Math.sin(r) };
  }
  const xy = /^([^,]+),([^,]+)$/.exec(t);
  if (!xy) return null;
  const x = parseNumber(xy[1] ?? '');
  const y = parseNumber(xy[2] ?? '');
  return x === null || y === null ? null : { x: base.x + x, y: base.y + y };
}

/**
 * Turns the text typed at the prompt of a tool into its input: empty is Enter; what the step asks
 * for is tried in order (point, number, text). Null when the text is none of them.
 */
export function parseInput(state: ToolState, text: string, anchor: Pt | null): Input | null {
  if (text.trim() === '' && !(expects(state).text && state.tool === 'text'))
    return { kind: 'enter' };
  const want = expects(state);
  if (want.point) {
    const p = parseCoord(text, anchor);
    if (p) return { kind: 'point', p };
  }
  if (want.number) {
    const n = parseNumber(text);
    if (n !== null) return { kind: 'number', n };
  }
  if (want.text) return { kind: 'text', text };
  return null;
}
