// The command line of the drawing editor: command names and their short aliases, and the parsing of
// what is typed at a prompt (coordinates "x,y", "@dx,dy", polar "d<a", numbers, option letters).
import type { Pt } from './geometry';
import {
  expects,
  promptOf,
  type CommandAction,
  type Input,
  type PromptOption,
  type ToolName,
  type ToolState,
} from './tools';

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
  trim: { tool: 'trim' },
  tr: { tool: 'trim' },
  extend: { tool: 'extend' },
  ex: { tool: 'extend' },
  fillet: { tool: 'fillet' },
  f: { tool: 'fillet' },
  chamfer: { tool: 'chamfer' },
  cha: { tool: 'chamfer' },
  mirror: { tool: 'mirror' },
  mi: { tool: 'mirror' },
  stretch: { tool: 'stretch' },
  s: { tool: 'stretch' },
  break: { tool: 'break' },
  br: { tool: 'break' },
  join: { tool: 'join' },
  j: { tool: 'join' },
  explode: { tool: 'explode' },
  x: { tool: 'explode' },
  ellipse: { tool: 'ellipse' },
  el: { tool: 'ellipse' },
  point: { tool: 'point' },
  po: { tool: 'point' },
  spline: { tool: 'spline' },
  spl: { tool: 'spline' },
  polygon: { tool: 'polygon' },
  pol: { tool: 'polygon' },
  mtext: { tool: 'mtext' },
  mt: { tool: 'mtext' },
  xline: { tool: 'xline' },
  xl: { tool: 'xline' },
  ray: { tool: 'ray' },
  dist: { tool: 'dist' },
  di: { tool: 'dist' },
  area: { tool: 'area' },
  aa: { tool: 'area' },
  list: { tool: 'list' },
  li: { tool: 'list' },
  id: { tool: 'id' },
  hatch: { tool: 'hatch' },
  h: { tool: 'hatch' },
  bhatch: { tool: 'hatch' },
  bh: { tool: 'hatch' },
  dimlinear: { tool: 'dimlinear' },
  dli: { tool: 'dimlinear' },
  dimaligned: { tool: 'dimaligned' },
  dal: { tool: 'dimaligned' },
  dimangular: { tool: 'dimangular' },
  dan: { tool: 'dimangular' },
  dimradius: { tool: 'dimradius' },
  dra: { tool: 'dimradius' },
  dimdiameter: { tool: 'dimdiameter' },
  ddi: { tool: 'dimdiameter' },
  dimordinate: { tool: 'dimordinate' },
  dor: { tool: 'dimordinate' },
  block: { tool: 'block' },
  b: { tool: 'block' },
  insert: { tool: 'insert' },
  i: { tool: 'insert' },
  arrayrect: { tool: 'arrayrect' },
  ar: { tool: 'arrayrect' },
  arraypolar: { tool: 'arraypolar' },
  draworder: { tool: 'draworder' },
  dr: { tool: 'draworder' },
  matchprop: { tool: 'matchprop' },
  ma: { tool: 'matchprop' },
  mview: { tool: 'mview' },
  mv: { tool: 'mview' },
  // the geometric and the dimensional constraints, under the names AutoCAD gives them (ADR-0085)
  gccoincident: { tool: 'conCoincident' },
  gcconcentric: { tool: 'conConcentric' },
  gchorizontal: { tool: 'conHorizontal' },
  gcvertical: { tool: 'conVertical' },
  gcparallel: { tool: 'conParallel' },
  gcperpendicular: { tool: 'conPerpendicular' },
  gctangent: { tool: 'conTangent' },
  gcequal: { tool: 'conEqual' },
  gcfix: { tool: 'conFix' },
  dclinear: { tool: 'conDistance' },
  dcaligned: { tool: 'conDistance' },
  dcradius: { tool: 'conRadius' },
  dcangular: { tool: 'conAngle' },
  ddedit: { action: 'editText' },
  ed: { action: 'editText' },
  undo: { action: 'undo' },
  u: { action: 'undo' },
  redo: { action: 'redo' },
};

/** The names the line completes (not the one-letter aliases, which are typed whole). */
export const COMMAND_NAMES: readonly string[] = Object.keys(COMMANDS)
  .filter((k) => k.length > 2)
  .sort();

/** The command names that start with what is typed, in order, at most `max`. */
export function completeCommand(prefix: string, max = 6): string[] {
  const p = prefix.trim().toLowerCase();
  if (!p || /\s/.test(p)) return [];
  return COMMAND_NAMES.filter((n) => n.startsWith(p) && n !== p).slice(0, max);
}

/** Every tool the command line starts, with the aliases that do (the registry's commands come from here). */
export function commandTable(): { tool: ToolName; names: string[] }[] {
  const by = new Map<ToolName, string[]>();
  for (const [name, hit] of Object.entries(COMMANDS))
    if ('tool' in hit) by.set(hit.tool, [...(by.get(hit.tool) ?? []), name]);
  return [...by].map(([tool, names]) => ({ tool, names }));
}

export type Parsed =
  | { kind: 'tool'; tool: ToolName; option?: string }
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
  if ((first === 'zoom' || first === 'z') && second && second.startsWith('p'))
    return { kind: 'action', action: 'zoomPrevious' };
  if (first === 'zp') return { kind: 'action', action: 'zoomPrevious' };
  if (((first === 'zoom' || first === 'z') && second?.startsWith('w')) || first === 'zw')
    return { kind: 'tool', tool: 'zoom', option: 'window' };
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
export function parseInput(
  state: ToolState,
  text: string,
  anchor: Pt | null,
  /** The translated name of each option key, which can be typed too. */
  labels: Record<string, string> = {},
): Input | null {
  if (text.trim() === '' && !(expects(state).text && state.tool === 'text'))
    return { kind: 'enter' };
  const key = matchOption(promptOf(state).options ?? [], text, labels);
  if (key) return { kind: 'option', key };
  const want = expects(state);
  // the constraint tools pick objects: a typed point stands for the object there
  if (want.pickPoint) {
    const p = parseCoord(text, anchor);
    if (p) return { kind: 'point', p };
  }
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

/** The key of the option a typed text names: its key, its letter, its translated name or a unique prefix. */
export function matchOption(
  options: readonly PromptOption[],
  text: string,
  labels: Record<string, string> = {},
): string | null {
  const t = text.trim().toLowerCase();
  if (!t) return null;
  const names = (o: PromptOption): string[] =>
    [o.key, o.short ?? o.key.charAt(0), labels[o.key] ?? ''].map((x) => x.toLowerCase());
  const exact = options.find((o) => names(o).includes(t));
  if (exact) return exact.key;
  if (t.length < 2) return null;
  const starts = options.filter((o) =>
    [o.key, labels[o.key] ?? ''].some((x) => x.toLowerCase().startsWith(t)),
  );
  return starts.length === 1 ? (starts[0]?.key ?? null) : null;
}
