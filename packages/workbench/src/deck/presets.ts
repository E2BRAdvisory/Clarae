// The geometry of the preset shapes, written from the shape definitions of ECMA-376 (Part 1, 20.1.9 and the
// presetShapeDefinitions the standard describes): a small evaluator of the guide formulas of the standard
// (*/ +- +/ ?: abs at2 cat2 cos max min mod pin sat2 sin sqrt tan val), the path commands (moveTo, lnTo,
// arcTo, cubicBezTo, quadBezTo, close) and the adjust handles. Every definition below is written here from
// that description, none is copied from another project. A preset not defined here is drawn as before (a
// box, or the few outlines of geometry.ts) and stays editable in its other aspects.
import type { Adjust } from './model';

const D2R = Math.PI / 180;
const ANG = 60000; // the unit of an angle in the standard: 60000ths of a degree

type Guides = Record<string, number>;

/** The names every formula may use (the standard's built-in guides). */
function builtins(w: number, h: number): Guides {
  const ss = Math.min(w, h);
  return {
    l: 0,
    t: 0,
    r: w,
    b: h,
    w,
    h,
    hc: w / 2,
    vc: h / 2,
    wd2: w / 2,
    wd4: w / 4,
    wd8: w / 8,
    hd2: h / 2,
    hd4: h / 4,
    hd8: h / 8,
    ss,
    ls: Math.max(w, h),
    ssd2: ss / 2,
    ssd4: ss / 4,
    ssd8: ss / 8,
    cd8: 2700000,
    cd4: 5400000,
    cd2: 10800000,
    '3cd4': 16200000,
    '3cd8': 8100000,
    '5cd8': 13500000,
    '7cd8': 18900000,
  };
}

/** A number, a guide, or a guide with a minus sign in front. */
function operand(s: string, g: Guides): number {
  const n = Number(s);
  if (!Number.isNaN(n)) return n;
  if (s.startsWith('-')) return -(g[s.slice(1)] ?? 0);
  return g[s] ?? 0;
}

function evalFormula(f: string, g: Guides): number {
  const parts = f.trim().split(/\s+/);
  const op = parts[0]!;
  const arg = (i: number): number => {
    const s = parts[i];
    return s === undefined ? 0 : operand(s, g);
  };
  const a = arg(1);
  const b = arg(2);
  const c = arg(3);
  switch (op) {
    case 'val':
      return a;
    case '*/':
      return c === 0 ? 0 : (a * b) / c;
    case '+-':
      return a + b - c;
    case '+/':
      return c === 0 ? 0 : (a + b) / c;
    case '?:':
      return a > 0 ? b : c;
    case 'abs':
      return Math.abs(a);
    case 'at2':
      return (Math.atan2(b, a) / D2R) * ANG;
    case 'cat2':
      return a * Math.cos(Math.atan2(c, b));
    case 'sat2':
      return a * Math.sin(Math.atan2(c, b));
    case 'cos':
      return a * Math.cos((b / ANG) * D2R);
    case 'sin':
      return a * Math.sin((b / ANG) * D2R);
    case 'tan':
      return a * Math.tan((b / ANG) * D2R);
    case 'max':
      return Math.max(a, b);
    case 'min':
      return Math.min(a, b);
    case 'mod':
      return Math.sqrt(a * a + b * b + c * c);
    case 'pin':
      return b < a ? a : b > c ? c : b;
    case 'sqrt':
      return Math.sqrt(a);
    default: {
      // a lone operand: a name or a number
      return operand(op, g);
    }
  }
}

export interface PresetPath {
  d: string;
  /** Painted with the shape's fill. */
  fill: boolean;
  /** Drawn with the shape's outline. */
  stroke: boolean;
}

export interface AdjHandle {
  /** Where the handle sits, in the shape's own box (the same units as the box). */
  x: number;
  y: number;
  /** The adjust values the handle takes when dragged to (x, y) of the box. */
  set(x: number, y: number): Record<string, number>;
}

export interface PresetGeom {
  paths: PresetPath[];
  handles: AdjHandle[];
  /** The adjust values in effect (the shape's, over the preset's defaults). */
  adj: Record<string, number>;
}

interface HandleDef {
  x: string;
  y: string;
  /** The adjust value the horizontal / vertical movement sets, with its range (formulas or numbers). */
  adjX?: { name: string; min: string; max: string };
  adjY?: { name: string; min: string; max: string };
}

interface PathDef {
  /** The commands: "M x y", "L x y", "A wR hR stAng swAng", "C x1 y1 x2 y2 x y", "Q x1 y1 x y", "Z". */
  d: string;
  w?: number;
  h?: number;
  fill?: boolean;
  stroke?: boolean;
}

interface Def {
  adj?: Record<string, number>;
  guides?: [string, string][];
  paths?: PathDef[];
  handles?: HandleDef[];
  /** For the shapes a formula list does not describe well: paths from the evaluated guides. */
  build?: (g: Guides, w: number, h: number) => PathDef[];
}

const f2 = (n: number): string => (Math.round(n * 100) / 100).toString();

/** Turns the commands of a path into SVG path data. */
function toSvg(def: PathDef, g: Guides, w: number, h: number): string {
  const sx = def.w ? w / def.w : 1;
  const sy = def.h ? h / def.h : 1;
  const toks = def.d.trim().split(/\s+/);
  const v = (s: string): number => operand(s, g);
  let out = '';
  let cx = 0;
  let cy = 0;
  let i = 0;
  const X = (s: string): number => v(s) * sx;
  const Y = (s: string): number => v(s) * sy;
  while (i < toks.length) {
    const c = toks[i++]!;
    switch (c) {
      case 'M':
      case 'L': {
        cx = X(toks[i++]!);
        cy = Y(toks[i++]!);
        out += `${c}${f2(cx)} ${f2(cy)}`;
        break;
      }
      case 'C': {
        const p = [0, 1, 2, 3, 4, 5].map((k) => (k % 2 === 0 ? X : Y)(toks[i + k]!));
        i += 6;
        out += `C${p.map(f2).join(' ')}`;
        cx = p[4]!;
        cy = p[5]!;
        break;
      }
      case 'Q': {
        const p = [0, 1, 2, 3].map((k) => (k % 2 === 0 ? X : Y)(toks[i + k]!));
        i += 4;
        out += `Q${p.map(f2).join(' ')}`;
        cx = p[2]!;
        cy = p[3]!;
        break;
      }
      case 'A': {
        const wR = Math.abs(X(toks[i++]!));
        const hR = Math.abs(Y(toks[i++]!));
        const st = v(toks[i++]!);
        const sw = v(toks[i++]!);
        if (wR <= 0 || hR <= 0 || sw === 0) break;
        // the angles of the standard are the ones the eye sees; the ellipse is walked by its own parameter
        const a0 = (st / ANG) * D2R;
        const a1 = ((st + sw) / ANG) * D2R;
        const t0 = Math.atan2(Math.sin(a0) * wR, Math.cos(a0) * hR);
        const t1 = Math.atan2(Math.sin(a1) * wR, Math.cos(a1) * hR);
        const ox = cx - wR * Math.cos(t0);
        const oy = cy - hR * Math.sin(t0);
        const ex = ox + wR * Math.cos(t1);
        const ey = oy + hR * Math.sin(t1);
        out += `A${f2(wR)} ${f2(hR)} 0 ${Math.abs(sw) > 180 * ANG ? 1 : 0} ${sw > 0 ? 1 : 0} ${f2(ex)} ${f2(ey)}`;
        cx = ex;
        cy = ey;
        break;
      }
      case 'Z':
        out += 'Z';
        break;
      default:
        break;
    }
  }
  return out;
}

const RECT = 'M l t L r t L r b L l b Z';
const ellipsePath = (cx: string, cy: string, rx: string, ry: string, dir: 1 | -1): string =>
  dir === 1
    ? `M ${cx === 'hc' ? 'l' : cx} ${cy} A ${rx} ${ry} cd2 cd4 A ${rx} ${ry} 3cd4 cd4 A ${rx} ${ry} 0 cd4 A ${rx} ${ry} cd4 cd4 Z`
    : `M ${cx === 'hc' ? 'l' : cx} ${cy} A ${rx} ${ry} cd2 -cd4 A ${rx} ${ry} cd4 -cd4 A ${rx} ${ry} 0 -cd4 A ${rx} ${ry} 3cd4 -cd4 Z`;

/** A star with `n` points: the outer ring touches the box, the inner one is adj/50000 of it. */
function star(n: number): NonNullable<Def['build']> {
  return (g, w, h) => {
    const k = Math.min(Math.max(g.adj ?? 0, 0), 50000) / 50000;
    const pts: [number, number][] = [];
    for (let i = 0; i < 2 * n; i++) {
      const r = i % 2 === 0 ? 1 : k;
      const a = (-90 + (i * 180) / n) * D2R;
      pts.push([r * Math.cos(a), r * Math.sin(a)]);
    }
    const xs = pts.map((p) => p[0]);
    const ys = pts.map((p) => p[1]);
    const x0 = Math.min(...xs);
    const x1 = Math.max(...xs);
    const y0 = Math.min(...ys);
    const y1 = Math.max(...ys);
    const d =
      pts
        .map(
          ([x, y], i) =>
            `${i ? 'L' : 'M'}${f2(((x - x0) / (x1 - x0)) * w)} ${f2(((y - y0) / (y1 - y0)) * h)}`,
        )
        .join('') + 'Z';
    return [{ d: '', fill: true, stroke: true, raw: d } as PathDef & { raw: string }];
  };
}

const callout =
  (round: boolean, ellipse: boolean): NonNullable<Def['build']> =>
  (g, w, h) => {
    const tx = w / 2 + (w * (g.adj1 ?? -20833)) / 100000;
    const ty = h / 2 + (h * (g.adj2 ?? 62500)) / 100000;
    let d: string;
    if (ellipse) {
      const a = w / 2;
      const b = h / 2;
      const th = Math.atan2((ty - b) / b, (tx - a) / a);
      const del = 0.3;
      const p = (t: number): string => `${f2(a + a * Math.cos(t))} ${f2(b + b * Math.sin(t))}`;
      d = `M${p(th + del)}A${f2(a)} ${f2(b)} 0 1 1 ${p(th - del)}L${f2(tx)} ${f2(ty)}Z`;
    } else {
      const r = round
        ? Math.min(w, h) * (Math.min(Math.max(g.adj3 ?? 16667, 0), 50000) / 100000)
        : 0;
      const dx = tx - w / 2;
      const dy = ty - h / 2;
      const vertical = Math.abs(dy) * w > Math.abs(dx) * h;
      const xa = dx > 0 ? (7 * w) / 12 : (2 * w) / 12;
      const xb = dx > 0 ? (10 * w) / 12 : (5 * w) / 12;
      const ya = dy > 0 ? (7 * h) / 12 : (2 * h) / 12;
      const yb = dy > 0 ? (10 * h) / 12 : (5 * h) / 12;
      const arc = (x: number, y: number): string =>
        r > 0 ? `A${f2(r)} ${f2(r)} 0 0 1 ${f2(x)} ${f2(y)}` : '';
      const top = vertical && dy < 0 ? `L${f2(xa)} 0L${f2(tx)} ${f2(ty)}L${f2(xb)} 0` : '';
      const bottom =
        vertical && dy > 0 ? `L${f2(xb)} ${f2(h)}L${f2(tx)} ${f2(ty)}L${f2(xa)} ${f2(h)}` : '';
      const right =
        !vertical && dx > 0 ? `L${f2(w)} ${f2(ya)}L${f2(tx)} ${f2(ty)}L${f2(w)} ${f2(yb)}` : '';
      const left = !vertical && dx <= 0 ? `L0 ${f2(yb)}L${f2(tx)} ${f2(ty)}L0 ${f2(ya)}` : '';
      d =
        `M0 ${f2(r)}${arc(r, 0)}${top}L${f2(w - r)} 0${arc(w, r)}${right}L${f2(w)} ${f2(h - r)}${arc(w - r, h)}` +
        `${bottom}L${f2(r)} ${f2(h)}${arc(0, h - r)}${left}Z`;
    }
    return [{ d: '', fill: true, stroke: true, raw: d } as PathDef & { raw: string }];
  };

const calloutHandle: HandleDef[] = [
  {
    x: 'tipx',
    y: 'tipy',
    adjX: { name: 'adj1', min: '-100000', max: '200000' },
    adjY: { name: 'adj2', min: '-100000', max: '200000' },
  },
];

const DEFS: Record<string, Def> = {
  rect: { paths: [{ d: RECT }] },
  roundRect: {
    adj: { adj: 16667 },
    guides: [
      ['a', 'pin 0 adj 50000'],
      ['x1', '*/ ss a 100000'],
      ['x2', '+- r 0 x1'],
      ['y2', '+- b 0 x1'],
    ],
    paths: [
      {
        d: 'M l x1 A x1 x1 cd2 cd4 L x2 t A x1 x1 3cd4 cd4 L r y2 A x1 x1 0 cd4 L x1 b A x1 x1 cd4 cd4 Z',
      },
    ],
    handles: [{ x: 'x1', y: 't', adjX: { name: 'adj', min: '0', max: '50000' } }],
  },
  round1Rect: {
    adj: { adj: 16667 },
    guides: [
      ['a', 'pin 0 adj 50000'],
      ['dx', '*/ ss a 100000'],
      ['x1', '+- r 0 dx'],
    ],
    paths: [{ d: 'M l t L x1 t A dx dx 3cd4 cd4 L r b L l b Z' }],
    handles: [{ x: 'x1', y: 't', adjX: { name: 'adj', min: '0', max: '50000' } }],
  },
  round2SameRect: {
    adj: { adj1: 16667, adj2: 0 },
    guides: [
      ['a1', 'pin 0 adj1 50000'],
      ['a2', 'pin 0 adj2 50000'],
      ['dx1', '*/ ss a1 100000'],
      ['dx2', '*/ ss a2 100000'],
      ['x1', '+- r 0 dx1'],
      ['x2', '+- r 0 dx2'],
      ['y1', '+- b 0 dx2'],
    ],
    paths: [
      {
        d: 'M l dx1 A dx1 dx1 cd2 cd4 L x1 t A dx1 dx1 3cd4 cd4 L r y1 A dx2 dx2 0 cd4 L dx2 b A dx2 dx2 cd4 cd4 Z',
      },
    ],
    handles: [
      { x: 'x1', y: 't', adjX: { name: 'adj1', min: '0', max: '50000' } },
      { x: 'x2', y: 'b', adjX: { name: 'adj2', min: '0', max: '50000' } },
    ],
  },
  snip1Rect: {
    adj: { adj: 16667 },
    guides: [
      ['a', 'pin 0 adj 50000'],
      ['dx', '*/ ss a 100000'],
      ['x1', '+- r 0 dx'],
    ],
    paths: [{ d: 'M l t L x1 t L r dx L r b L l b Z' }],
    handles: [{ x: 'x1', y: 't', adjX: { name: 'adj', min: '0', max: '50000' } }],
  },
  snip2SameRect: {
    adj: { adj1: 16667, adj2: 0 },
    guides: [
      ['a1', 'pin 0 adj1 50000'],
      ['a2', 'pin 0 adj2 50000'],
      ['dx1', '*/ ss a1 100000'],
      ['dx2', '*/ ss a2 100000'],
      ['x1', '+- r 0 dx1'],
      ['x2', '+- r 0 dx2'],
      ['y1', '+- b 0 dx2'],
    ],
    paths: [{ d: 'M dx1 t L x1 t L r dx1 L r y1 L x2 b L dx2 b L l y1 L l dx1 Z' }],
    handles: [
      { x: 'x1', y: 't', adjX: { name: 'adj1', min: '0', max: '50000' } },
      { x: 'x2', y: 'b', adjX: { name: 'adj2', min: '0', max: '50000' } },
    ],
  },
  frame: {
    adj: { adj1: 12500 },
    guides: [
      ['a1', 'pin 0 adj1 50000'],
      ['x1', '*/ ss a1 100000'],
      ['x4', '+- r 0 x1'],
      ['y4', '+- b 0 x1'],
    ],
    paths: [{ d: RECT + ' M x1 x1 L x1 y4 L x4 y4 L x4 x1 Z' }],
    handles: [{ x: 'x1', y: 'vc', adjX: { name: 'adj1', min: '0', max: '50000' } }],
  },
  bevel: {
    adj: { adj: 12500 },
    guides: [
      ['a', 'pin 0 adj 50000'],
      ['x1', '*/ ss a 100000'],
      ['x2', '+- r 0 x1'],
      ['y2', '+- b 0 x1'],
    ],
    paths: [
      { d: RECT },
      {
        d: 'M x1 x1 L x2 x1 L x2 y2 L x1 y2 Z M l t L x1 x1 M r t L x2 x1 M r b L x2 y2 M l b L x1 y2',
        fill: false,
      },
    ],
    handles: [{ x: 'x1', y: 'vc', adjX: { name: 'adj', min: '0', max: '50000' } }],
  },
  can: {
    adj: { adj: 25000 },
    guides: [
      ['maxAdj', '*/ 50000 h ss'],
      ['a', 'pin 0 adj maxAdj'],
      ['y1', '*/ ss a 200000'],
      ['y2', '+- y1 y1 0'],
      ['y3', '+- b 0 y1'],
    ],
    paths: [
      { d: 'M l y1 A wd2 y1 cd2 cd2 L r y3 A wd2 y1 0 cd2 Z' },
      { d: 'M l y1 A wd2 y1 cd2 -cd2', fill: false },
    ],
    handles: [{ x: 'hc', y: 'y2', adjY: { name: 'adj', min: '0', max: 'maxAdj' } }],
  },
  cube: {
    adj: { adj: 25000 },
    guides: [
      ['a', 'pin 0 adj 100000'],
      ['y1', '*/ ss a 100000'],
      ['y4', '+- b 0 y1'],
      ['x4', '+- r 0 y1'],
    ],
    paths: [
      { d: 'M l y1 L x4 y1 L x4 b L l b Z' },
      { d: 'M l y1 L y1 t L r t L x4 y1 Z' },
      { d: 'M x4 y1 L r t L r y4 L x4 b Z' },
    ],
    handles: [{ x: 'l', y: 'y1', adjY: { name: 'adj', min: '0', max: '100000' } }],
  },
  ellipse: { paths: [{ d: ellipsePath('l', 'vc', 'wd2', 'hd2', 1) }] },
  triangle: {
    adj: { adj: 50000 },
    guides: [
      ['a', 'pin 0 adj 100000'],
      ['x1', '*/ w a 100000'],
    ],
    paths: [{ d: 'M l b L x1 t L r b Z' }],
    handles: [{ x: 'x1', y: 't', adjX: { name: 'adj', min: '0', max: '100000' } }],
  },
  rtTriangle: { paths: [{ d: 'M l b L l t L r b Z' }] },
  parallelogram: {
    adj: { adj: 25000 },
    guides: [
      ['maxAdj', '*/ 100000 w ss'],
      ['a', 'pin 0 adj maxAdj'],
      ['x2', '*/ ss a 100000'],
      ['x5', '+- r 0 x2'],
    ],
    paths: [{ d: 'M l b L x2 t L r t L x5 b Z' }],
    handles: [{ x: 'x2', y: 't', adjX: { name: 'adj', min: '0', max: 'maxAdj' } }],
  },
  trapezoid: {
    adj: { adj: 25000 },
    guides: [
      ['maxAdj', '*/ 50000 w ss'],
      ['a', 'pin 0 adj maxAdj'],
      ['x2', '*/ ss a 100000'],
      ['x3', '+- r 0 x2'],
    ],
    paths: [{ d: 'M l b L x2 t L x3 t L r b Z' }],
    handles: [{ x: 'x2', y: 't', adjX: { name: 'adj', min: '0', max: 'maxAdj' } }],
  },
  diamond: { paths: [{ d: 'M l vc L hc t L r vc L hc b Z' }] },
  pentagon: {
    guides: [
      ['y1', '*/ h 38197 100000'],
      ['x1', '*/ w 19098 100000'],
      ['x2', '*/ w 80902 100000'],
    ],
    paths: [{ d: 'M hc t L r y1 L x2 b L x1 b L l y1 Z' }],
  },
  hexagon: {
    adj: { adj: 25000 },
    guides: [
      ['maxAdj', '*/ 50000 w ss'],
      ['a', 'pin 0 adj maxAdj'],
      ['x1', '*/ ss a 100000'],
      ['x2', '+- r 0 x1'],
    ],
    paths: [{ d: 'M l vc L x1 t L x2 t L r vc L x2 b L x1 b Z' }],
    handles: [{ x: 'x1', y: 't', adjX: { name: 'adj', min: '0', max: 'maxAdj' } }],
  },
  octagon: {
    adj: { adj: 29289 },
    guides: [
      ['a', 'pin 0 adj 50000'],
      ['x1', '*/ ss a 100000'],
      ['x2', '+- r 0 x1'],
      ['y2', '+- b 0 x1'],
    ],
    paths: [{ d: 'M l x1 L x1 t L x2 t L r x1 L r y2 L x2 b L x1 b L l y2 Z' }],
    handles: [{ x: 'x1', y: 't', adjX: { name: 'adj', min: '0', max: '50000' } }],
  },
  plus: {
    adj: { adj: 25000 },
    guides: [
      ['a', 'pin 0 adj 50000'],
      ['x1', '*/ ss a 100000'],
      ['x2', '+- r 0 x1'],
      ['y2', '+- b 0 x1'],
    ],
    paths: [
      {
        d: 'M l x1 L x1 x1 L x1 t L x2 t L x2 x1 L r x1 L r y2 L x2 y2 L x2 b L x1 b L x1 y2 L l y2 Z',
      },
    ],
    handles: [{ x: 'x1', y: 't', adjX: { name: 'adj', min: '0', max: '50000' } }],
  },
  heart: {
    guides: [
      ['xa', '*/ w 20 100'],
      ['xb', '*/ w 80 100'],
      ['xc', '*/ w 35 100'],
      ['xd', '*/ w 65 100'],
      ['xe', '*/ w 8 100'],
      ['xf', '*/ w 92 100'],
      ['xg', '*/ w 30 100'],
      ['xh', '*/ w 70 100'],
      ['y1', '*/ h 28 100'],
      ['y2', '*/ h 12 100'],
      ['y3', '*/ h 10 100'],
      ['y4', '*/ h 55 100'],
      ['y5', '*/ h 70 100'],
    ],
    paths: [
      {
        d: 'M hc y1 C hc y2 xc t xa t C xe t l y3 l y1 C l y4 xg y5 hc b C xh y5 r y4 r y1 C r y3 xf t xb t C xd t hc y2 hc y1 Z',
      },
    ],
  },
  moon: {
    adj: { adj: 50000 },
    guides: [
      ['a', 'pin 0 adj 87500'],
      ['rx', '*/ w a 100000'],
    ],
    paths: [{ d: 'M r t A w hd2 3cd4 -cd2 A rx hd2 cd4 cd2 Z' }],
    handles: [{ x: 'rx2', y: 'vc', adjX: { name: 'adj', min: '0', max: '87500' } }],
  },
  donut: {
    adj: { adj: 25000 },
    guides: [
      ['a', 'pin 0 adj 50000'],
      ['dr', '*/ ss a 100000'],
      ['iwd2', '+- wd2 0 dr'],
      ['ihd2', '+- hd2 0 dr'],
    ],
    paths: [
      {
        d:
          ellipsePath('l', 'vc', 'wd2', 'hd2', 1) +
          ' M dr vc A iwd2 ihd2 cd2 -cd4 A iwd2 ihd2 3cd4 -cd4 A iwd2 ihd2 0 -cd4 A iwd2 ihd2 cd4 -cd4 Z',
      },
    ],
    handles: [{ x: 'dr', y: 'vc', adjX: { name: 'adj', min: '0', max: '50000' } }],
  },
  teardrop: {
    adj: { adj: 100000 },
    guides: [
      ['a', 'pin 0 adj 200000'],
      ['xp', '+- hc 0 0'],
    ],
    build: (g, w, h) => {
      const a = Math.min(Math.max(g.adj ?? 100000, 0), 200000) / 100000;
      const xp = w / 2 + (w / 2) * a;
      const yp = h / 2 - (h / 2) * a;
      return [
        {
          d: '',
          raw: `M0 ${f2(h / 2)}A${f2(w / 2)} ${f2(h / 2)} 0 0 1 ${f2(w / 2)} 0L${f2(xp)} ${f2(yp)}L${f2(w)} ${f2(h / 2)}A${f2(w / 2)} ${f2(h / 2)} 0 0 1 0 ${f2(h / 2)}Z`,
        } as PathDef & { raw: string },
      ];
    },
    handles: [{ x: 'hx', y: 'hy', adjX: { name: 'adj', min: '0', max: '200000' } }],
  },
  pie: {
    adj: { adj1: 0, adj2: 16200000 },
    guides: [
      ['stAng', 'pin 0 adj1 21599999'],
      ['enAng', 'pin 0 adj2 21599999'],
      ['sw1', '+- enAng 0 stAng'],
      ['sw2', '+- sw1 21600000 0'],
      ['swAng', '?: sw1 sw1 sw2'],
      ['wt1', 'sin wd2 stAng'],
      ['ht1', 'cos hd2 stAng'],
      ['dx1', 'cat2 wd2 ht1 wt1'],
      ['dy1', 'sat2 hd2 ht1 wt1'],
      ['x1', '+/ hc dx1 1'],
      ['y1', '+/ vc dy1 1'],
    ],
    paths: [{ d: 'M x1 y1 A wd2 hd2 stAng swAng L hc vc Z' }],
  },
  chord: {
    adj: { adj1: 2700000, adj2: 16200000 },
    guides: [
      ['stAng', 'pin 0 adj1 21599999'],
      ['enAng', 'pin 0 adj2 21599999'],
      ['sw1', '+- enAng 0 stAng'],
      ['sw2', '+- sw1 21600000 0'],
      ['swAng', '?: sw1 sw1 sw2'],
      ['wt1', 'sin wd2 stAng'],
      ['ht1', 'cos hd2 stAng'],
      ['dx1', 'cat2 wd2 ht1 wt1'],
      ['dy1', 'sat2 hd2 ht1 wt1'],
      ['x1', '+/ hc dx1 1'],
      ['y1', '+/ vc dy1 1'],
    ],
    paths: [{ d: 'M x1 y1 A wd2 hd2 stAng swAng Z' }],
  },
  arc: {
    adj: { adj1: 16200000, adj2: 0 },
    guides: [
      ['stAng', 'pin 0 adj1 21599999'],
      ['enAng', 'pin 0 adj2 21599999'],
      ['sw1', '+- enAng 0 stAng'],
      ['sw2', '+- sw1 21600000 0'],
      ['swAng', '?: sw1 sw1 sw2'],
      ['wt1', 'sin wd2 stAng'],
      ['ht1', 'cos hd2 stAng'],
      ['dx1', 'cat2 wd2 ht1 wt1'],
      ['dy1', 'sat2 hd2 ht1 wt1'],
      ['x1', '+/ hc dx1 1'],
      ['y1', '+/ vc dy1 1'],
    ],
    paths: [
      { d: 'M x1 y1 A wd2 hd2 stAng swAng L hc vc Z', stroke: false },
      { d: 'M x1 y1 A wd2 hd2 stAng swAng', fill: false },
    ],
  },
  blockArc: {
    adj: { adj1: 10800000, adj2: 0, adj3: 25000 },
    guides: [
      ['stAng', 'pin 0 adj1 21599999'],
      ['istAng', 'pin 0 adj2 21599999'],
      ['a3', 'pin 0 adj3 50000'],
      ['sw11', '+- istAng 0 stAng'],
      ['sw12', '+- sw11 21600000 0'],
      ['swAng', '?: sw11 sw11 sw12'],
      ['iswAng', '+- 0 0 swAng'],
      ['dr', '*/ ss a3 100000'],
      ['iwd2', '+- wd2 0 dr'],
      ['ihd2', '+- hd2 0 dr'],
      ['wt1', 'sin wd2 stAng'],
      ['ht1', 'cos hd2 stAng'],
      ['dx1', 'cat2 wd2 ht1 wt1'],
      ['dy1', 'sat2 hd2 ht1 wt1'],
      ['x1', '+/ hc dx1 1'],
      ['y1', '+/ vc dy1 1'],
      ['wt2', 'sin iwd2 istAng'],
      ['ht2', 'cos ihd2 istAng'],
      ['dx2', 'cat2 iwd2 ht2 wt2'],
      ['dy2', 'sat2 ihd2 ht2 wt2'],
      ['x2', '+/ hc dx2 1'],
      ['y2', '+/ vc dy2 1'],
    ],
    paths: [{ d: 'M x1 y1 A wd2 hd2 stAng swAng L x2 y2 A iwd2 ihd2 istAng iswAng Z' }],
  },
  rightArrow: {
    adj: { adj1: 50000, adj2: 50000 },
    guides: [
      ['maxAdj2', '*/ 100000 w ss'],
      ['a1', 'pin 0 adj1 100000'],
      ['a2', 'pin 0 adj2 maxAdj2'],
      ['dx1', '*/ ss a2 100000'],
      ['x1', '+- r 0 dx1'],
      ['dy1', '*/ h a1 200000'],
      ['y1', '+- vc 0 dy1'],
      ['y2', '+- vc dy1 0'],
    ],
    paths: [{ d: 'M l y1 L x1 y1 L x1 t L r vc L x1 b L x1 y2 L l y2 Z' }],
    handles: [
      { x: 'x1', y: 'y1', adjY: { name: 'adj1', min: '0', max: '100000' } },
      { x: 'x1', y: 't', adjX: { name: 'adj2', min: '0', max: 'maxAdj2' } },
    ],
  },
  leftArrow: {
    adj: { adj1: 50000, adj2: 50000 },
    guides: [
      ['maxAdj2', '*/ 100000 w ss'],
      ['a1', 'pin 0 adj1 100000'],
      ['a2', 'pin 0 adj2 maxAdj2'],
      ['x2', '*/ ss a2 100000'],
      ['dy1', '*/ h a1 200000'],
      ['y1', '+- vc 0 dy1'],
      ['y2', '+- vc dy1 0'],
    ],
    paths: [{ d: 'M r y1 L x2 y1 L x2 t L l vc L x2 b L x2 y2 L r y2 Z' }],
    handles: [
      { x: 'x2', y: 'y1', adjY: { name: 'adj1', min: '0', max: '100000' } },
      { x: 'x2', y: 't', adjX: { name: 'adj2', min: '0', max: 'maxAdj2' } },
    ],
  },
  upArrow: {
    adj: { adj1: 50000, adj2: 50000 },
    guides: [
      ['maxAdj2', '*/ 100000 h ss'],
      ['a1', 'pin 0 adj1 100000'],
      ['a2', 'pin 0 adj2 maxAdj2'],
      ['dy2', '*/ ss a2 100000'],
      ['y2', '+- t dy2 0'],
      ['dx1', '*/ w a1 200000'],
      ['x1', '+- hc 0 dx1'],
      ['x2', '+- hc dx1 0'],
      ['ym', '+/ y2 b 2'],
    ],
    paths: [{ d: 'M x1 b L x1 y2 L l y2 L hc t L r y2 L x2 y2 L x2 b Z' }],
    handles: [
      { x: 'x1', y: 'ym', adjX: { name: 'adj1', min: '0', max: '100000' } },
      { x: 'l', y: 'y2', adjY: { name: 'adj2', min: '0', max: 'maxAdj2' } },
    ],
  },
  downArrow: {
    adj: { adj1: 50000, adj2: 50000 },
    guides: [
      ['maxAdj2', '*/ 100000 h ss'],
      ['a1', 'pin 0 adj1 100000'],
      ['a2', 'pin 0 adj2 maxAdj2'],
      ['dy2', '*/ ss a2 100000'],
      ['y2', '+- b 0 dy2'],
      ['dx1', '*/ w a1 200000'],
      ['x1', '+- hc 0 dx1'],
      ['x2', '+- hc dx1 0'],
      ['ym', '+/ t y2 2'],
    ],
    paths: [{ d: 'M x1 t L x2 t L x2 y2 L r y2 L hc b L l y2 L x1 y2 Z' }],
    handles: [
      { x: 'x1', y: 'ym', adjX: { name: 'adj1', min: '0', max: '100000' } },
      { x: 'l', y: 'y2', adjY: { name: 'adj2', min: '0', max: 'maxAdj2' } },
    ],
  },
  leftRightArrow: {
    adj: { adj1: 50000, adj2: 50000 },
    guides: [
      ['maxAdj2', '*/ 50000 w ss'],
      ['a1', 'pin 0 adj1 100000'],
      ['a2', 'pin 0 adj2 maxAdj2'],
      ['dx2', '*/ ss a2 100000'],
      ['x2', '+- l dx2 0'],
      ['x3', '+- r 0 dx2'],
      ['dy1', '*/ h a1 200000'],
      ['y1', '+- vc 0 dy1'],
      ['y2', '+- vc dy1 0'],
    ],
    paths: [{ d: 'M l vc L x2 t L x2 y1 L x3 y1 L x3 t L r vc L x3 b L x3 y2 L x2 y2 L x2 b Z' }],
    handles: [
      { x: 'x3', y: 'y1', adjY: { name: 'adj1', min: '0', max: '100000' } },
      { x: 'x2', y: 't', adjX: { name: 'adj2', min: '0', max: 'maxAdj2' } },
    ],
  },
  upDownArrow: {
    adj: { adj1: 50000, adj2: 50000 },
    guides: [
      ['maxAdj2', '*/ 50000 h ss'],
      ['a1', 'pin 0 adj1 100000'],
      ['a2', 'pin 0 adj2 maxAdj2'],
      ['dy2', '*/ ss a2 100000'],
      ['y2', '+- t dy2 0'],
      ['y3', '+- b 0 dy2'],
      ['dx1', '*/ w a1 200000'],
      ['x1', '+- hc 0 dx1'],
      ['x2', '+- hc dx1 0'],
    ],
    paths: [{ d: 'M hc t L r y2 L x2 y2 L x2 y3 L r y3 L hc b L l y3 L x1 y3 L x1 y2 L l y2 Z' }],
    handles: [
      { x: 'x1', y: 'vc', adjX: { name: 'adj1', min: '0', max: '100000' } },
      { x: 'l', y: 'y2', adjY: { name: 'adj2', min: '0', max: 'maxAdj2' } },
    ],
  },
  chevron: {
    adj: { adj: 50000 },
    guides: [
      ['maxAdj', '*/ 100000 w ss'],
      ['a', 'pin 0 adj maxAdj'],
      ['x1', '*/ ss a 100000'],
      ['x2', '+- r 0 x1'],
    ],
    paths: [{ d: 'M l t L x2 t L r vc L x2 b L l b L x1 vc Z' }],
    handles: [{ x: 'x2', y: 't', adjX: { name: 'adj', min: '0', max: 'maxAdj' } }],
  },
  homePlate: {
    adj: { adj: 50000 },
    guides: [
      ['maxAdj', '*/ 100000 w ss'],
      ['a', 'pin 0 adj maxAdj'],
      ['dx1', '*/ ss a 100000'],
      ['x1', '+- r 0 dx1'],
    ],
    paths: [{ d: 'M l t L x1 t L r vc L x1 b L l b Z' }],
    handles: [{ x: 'x1', y: 't', adjX: { name: 'adj', min: '0', max: 'maxAdj' } }],
  },
  notchedRightArrow: {
    adj: { adj1: 50000, adj2: 50000 },
    guides: [
      ['maxAdj2', '*/ 100000 w ss'],
      ['a1', 'pin 0 adj1 100000'],
      ['a2', 'pin 0 adj2 maxAdj2'],
      ['dx2', '*/ ss a2 100000'],
      ['x2', '+- r 0 dx2'],
      ['dy1', '*/ h a1 200000'],
      ['y1', '+- vc 0 dy1'],
      ['y2', '+- vc dy1 0'],
      ['x1', '*/ dy1 dx2 hd2'],
    ],
    paths: [{ d: 'M l y1 L x2 y1 L x2 t L r vc L x2 b L x2 y2 L l y2 L x1 vc Z' }],
    handles: [
      { x: 'x2', y: 'y1', adjY: { name: 'adj1', min: '0', max: '100000' } },
      { x: 'x2', y: 't', adjX: { name: 'adj2', min: '0', max: 'maxAdj2' } },
    ],
  },
  star4: {
    adj: { adj: 12500 },
    build: star(4),
    handles: [{ x: 'sx', y: 'vc', adjX: { name: 'adj', min: '0', max: '50000' } }],
  },
  star5: {
    adj: { adj: 19098 },
    build: star(5),
    handles: [{ x: 'sx', y: 'vc', adjX: { name: 'adj', min: '0', max: '50000' } }],
  },
  star6: {
    adj: { adj: 28868 },
    build: star(6),
    handles: [{ x: 'sx', y: 'vc', adjX: { name: 'adj', min: '0', max: '50000' } }],
  },
  star8: {
    adj: { adj: 37500 },
    build: star(8),
    handles: [{ x: 'sx', y: 'vc', adjX: { name: 'adj', min: '0', max: '50000' } }],
  },
  star10: {
    adj: { adj: 42533 },
    build: star(10),
    handles: [{ x: 'sx', y: 'vc', adjX: { name: 'adj', min: '0', max: '50000' } }],
  },
  star12: {
    adj: { adj: 37500 },
    build: star(12),
    handles: [{ x: 'sx', y: 'vc', adjX: { name: 'adj', min: '0', max: '50000' } }],
  },
  star16: {
    adj: { adj: 37500 },
    build: star(16),
    handles: [{ x: 'sx', y: 'vc', adjX: { name: 'adj', min: '0', max: '50000' } }],
  },
  star24: {
    adj: { adj: 37500 },
    build: star(24),
    handles: [{ x: 'sx', y: 'vc', adjX: { name: 'adj', min: '0', max: '50000' } }],
  },
  star32: {
    adj: { adj: 37500 },
    build: star(32),
    handles: [{ x: 'sx', y: 'vc', adjX: { name: 'adj', min: '0', max: '50000' } }],
  },
  wedgeRectCallout: {
    adj: { adj1: -20833, adj2: 62500 },
    build: callout(false, false),
    handles: calloutHandle,
  },
  wedgeRoundRectCallout: {
    adj: { adj1: -20833, adj2: 62500, adj3: 16667 },
    build: callout(true, false),
    handles: calloutHandle,
  },
  wedgeEllipseCallout: {
    adj: { adj1: -20833, adj2: 62500 },
    build: callout(false, true),
    handles: calloutHandle,
  },
  flowChartProcess: { paths: [{ d: RECT }] },
  flowChartAlternateProcess: {
    guides: [
      ['x1', '*/ ss 1 6'],
      ['x2', '+- r 0 x1'],
      ['y2', '+- b 0 x1'],
    ],
    paths: [
      {
        d: 'M l x1 A x1 x1 cd2 cd4 L x2 t A x1 x1 3cd4 cd4 L r y2 A x1 x1 0 cd4 L x1 b A x1 x1 cd4 cd4 Z',
      },
    ],
  },
  flowChartDecision: { paths: [{ d: 'M l vc L hc t L r vc L hc b Z' }] },
  flowChartTerminator: {
    guides: [
      ['x1', '*/ w 3475 21600'],
      ['x2', '+- r 0 x1'],
    ],
    paths: [{ d: 'M x1 t L x2 t A x1 hd2 3cd4 cd2 L x1 b A x1 hd2 cd4 cd2 Z' }],
  },
  flowChartData: {
    guides: [
      ['x1', '*/ w 1 5'],
      ['x2', '+- r 0 x1'],
    ],
    paths: [{ d: 'M x1 t L r t L x2 b L l b Z' }],
  },
  flowChartPredefinedProcess: {
    guides: [
      ['x1', '*/ w 1 8'],
      ['x2', '*/ w 7 8'],
    ],
    paths: [{ d: RECT }, { d: 'M x1 t L x1 b M x2 t L x2 b', fill: false }],
  },
  flowChartConnector: { paths: [{ d: ellipsePath('l', 'vc', 'wd2', 'hd2', 1) }] },
  flowChartPreparation: {
    guides: [
      ['x1', '*/ w 1 5'],
      ['x2', '+- r 0 x1'],
    ],
    paths: [{ d: 'M l vc L x1 t L x2 t L r vc L x2 b L x1 b Z' }],
  },
  flowChartDocument: {
    guides: [
      ['y1', '*/ h 17322 21600'],
      ['y2', '*/ h 20172 21600'],
    ],
    paths: [{ d: 'M l t L r t L r y1 C wd2 y1 wd2 y2 l y1 Z' }],
  },
  mathPlus: {
    adj: { adj1: 23520 },
    guides: [
      ['a1', 'pin 0 adj1 73490'],
      ['dx1', '*/ w 73490 200000'],
      ['dy1', '*/ h 73490 200000'],
      ['dx2', '*/ ss a1 200000'],
      ['x1', '+- hc 0 dx1'],
      ['x2', '+- hc 0 dx2'],
      ['x3', '+- hc dx2 0'],
      ['x4', '+- hc dx1 0'],
      ['y1', '+- vc 0 dy1'],
      ['y2', '+- vc 0 dx2'],
      ['y3', '+- vc dx2 0'],
      ['y4', '+- vc dy1 0'],
    ],
    paths: [
      {
        d: 'M x1 y2 L x2 y2 L x2 y1 L x3 y1 L x3 y2 L x4 y2 L x4 y3 L x3 y3 L x3 y4 L x2 y4 L x2 y3 L x1 y3 Z',
      },
    ],
    handles: [{ x: 'x3', y: 'y2', adjX: { name: 'adj1', min: '0', max: '73490' } }],
  },
  mathMinus: {
    adj: { adj1: 23520 },
    guides: [
      ['a1', 'pin 0 adj1 100000'],
      ['dy1', '*/ h a1 200000'],
      ['dx1', '*/ w 73490 200000'],
      ['x1', '+- hc 0 dx1'],
      ['x2', '+- hc dx1 0'],
      ['y1', '+- vc 0 dy1'],
      ['y2', '+- vc dy1 0'],
    ],
    paths: [{ d: 'M x1 y1 L x2 y1 L x2 y2 L x1 y2 Z' }],
  },
  mathEqual: {
    adj: { adj1: 23520, adj2: 11760 },
    guides: [
      ['a1', 'pin 0 adj1 36745'],
      ['a2', 'pin 0 adj2 100000'],
      ['dy1', '*/ h a1 100000'],
      ['dy2', '*/ h a2 200000'],
      ['dx1', '*/ w 73490 200000'],
      ['x1', '+- hc 0 dx1'],
      ['x2', '+- hc dx1 0'],
      ['y2', '+- vc 0 dy2'],
      ['y1', '+- y2 0 dy1'],
      ['y3', '+- vc dy2 0'],
      ['y4', '+- y3 dy1 0'],
    ],
    paths: [{ d: 'M x1 y1 L x2 y1 L x2 y2 L x1 y2 Z M x1 y3 L x2 y3 L x2 y4 L x1 y4 Z' }],
  },
  lightningBolt: {
    paths: [
      {
        w: 21600,
        h: 21600,
        d: 'M 8472 0 L 12860 6080 L 11050 6797 L 16577 12007 L 14767 12877 L 21600 21600 L 10450 14590 L 12310 13750 L 0 3045 Z',
      },
    ],
  },
  line: { paths: [{ d: 'M l t L r b', fill: false }] },
  straightConnector1: { paths: [{ d: 'M l t L r b', fill: false }] },
  bentConnector2: { paths: [{ d: 'M l t L r t L r b', fill: false }] },
  bentConnector3: {
    adj: { adj1: 50000 },
    guides: [['x1', '*/ w adj1 100000']],
    paths: [{ d: 'M l t L x1 t L x1 b L r b', fill: false }],
    handles: [{ x: 'x1', y: 'vc', adjX: { name: 'adj1', min: '-100000', max: '200000' } }],
  },
  curvedConnector3: {
    adj: { adj1: 50000 },
    guides: [
      ['x2', '*/ w adj1 100000'],
      ['x1', '+/ l x2 2'],
      ['x3', '+/ r x2 2'],
      ['y3', '*/ h 3 4'],
    ],
    paths: [{ d: 'M l t C x1 t x2 hd4 x2 vc C x2 y3 x3 b r b', fill: false }],
    handles: [{ x: 'x2', y: 'vc', adjX: { name: 'adj1', min: '-100000', max: '200000' } }],
  },
};

/**
 * The adjust values of a shape with some of them set: the entries the shape has stay as they are (the ones
 * this module does not know, and the formulas of the file), the ones moved are written as plain values.
 */
export function applyAdjust(
  adj: readonly Adjust[] | undefined,
  values: Record<string, number>,
): Adjust[] {
  const out = (adj ?? []).map((a) =>
    a.name in values ? { name: a.name, val: Math.round(values[a.name]!) } : a,
  );
  for (const [name, val] of Object.entries(values))
    if (!out.some((a) => a.name === name)) out.push({ name, val: Math.round(val) });
  return out;
}

/** The presets this module draws. */
export const GENERATED_PRESETS: readonly string[] = Object.keys(DEFS);

export const hasPreset = (geom: string | undefined): boolean => !!geom && geom in DEFS;

/** The presets offered by the gallery, by category (the names are the standard's, ST_ShapeType). */
export const SHAPE_CATEGORIES: readonly { id: string; shapes: readonly string[] }[] = [
  {
    id: 'lines',
    shapes: ['line', 'straightConnector1', 'bentConnector2', 'bentConnector3', 'curvedConnector3'],
  },
  {
    id: 'rectangles',
    shapes: [
      'rect',
      'roundRect',
      'round1Rect',
      'round2SameRect',
      'snip1Rect',
      'snip2SameRect',
      'frame',
      'bevel',
      'can',
      'cube',
    ],
  },
  {
    id: 'basic',
    shapes: [
      'ellipse',
      'triangle',
      'rtTriangle',
      'parallelogram',
      'trapezoid',
      'diamond',
      'pentagon',
      'hexagon',
      'octagon',
      'plus',
      'heart',
      'moon',
      'donut',
      'blockArc',
      'teardrop',
      'pie',
      'chord',
      'arc',
      'lightningBolt',
    ],
  },
  {
    id: 'arrows',
    shapes: [
      'rightArrow',
      'leftArrow',
      'upArrow',
      'downArrow',
      'leftRightArrow',
      'upDownArrow',
      'chevron',
      'homePlate',
      'notchedRightArrow',
    ],
  },
  {
    id: 'stars',
    shapes: ['star4', 'star5', 'star6', 'star8', 'star10', 'star12', 'star16', 'star24', 'star32'],
  },
  { id: 'callouts', shapes: ['wedgeRectCallout', 'wedgeRoundRectCallout', 'wedgeEllipseCallout'] },
  {
    id: 'flowchart',
    shapes: [
      'flowChartProcess',
      'flowChartAlternateProcess',
      'flowChartDecision',
      'flowChartTerminator',
      'flowChartData',
      'flowChartPredefinedProcess',
      'flowChartConnector',
      'flowChartPreparation',
      'flowChartDocument',
    ],
  },
  { id: 'symbols', shapes: ['mathPlus', 'mathMinus', 'mathEqual'] },
];

function guidesFor(def: Def, w: number, h: number, adj: Record<string, number>): Guides {
  const g: Guides = { ...builtins(w, h), ...adj };
  for (const [name, f] of def.guides ?? []) g[name] = evalFormula(f, g);
  return g;
}

/**
 * The outline and the handles of a preset in a w x h box, with the adjust values of the shape
 * (`adj`: the a:gd of the file) over the defaults of the preset; null for a preset not defined here.
 */
export function presetGeometry(
  geom: string | undefined,
  w: number,
  h: number,
  adj?: readonly Adjust[],
): PresetGeom | null {
  const def = geom ? DEFS[geom] : undefined;
  if (!def) return null;
  const values: Record<string, number> = { ...(def.adj ?? {}) };
  for (const a of adj ?? []) if (a.val !== undefined && a.name in values) values[a.name] = a.val;
  const g = guidesFor(def, w, h, values);
  const defs: (PathDef & { raw?: string })[] =
    def.paths ?? def.build?.({ ...g, ...values }, w, h) ?? [];
  const paths = defs.map((p) => ({
    d: p.raw ?? toSvg(p, g, w, h),
    fill: p.fill !== false,
    stroke: p.stroke !== false,
  }));
  const handles: AdjHandle[] = [];
  for (const hd of def.handles ?? []) {
    const pos = (over: Record<string, number>): { x: number; y: number } => {
      const gg = guidesFor(def, w, h, { ...values, ...over });
      const star = geom?.startsWith('star') ?? false;
      if (star) {
        const k = Math.min(Math.max(over.adj ?? values.adj ?? 0, 0), 50000) / 50000;
        return { x: w / 2 + (w / 2) * k, y: h / 2 };
      }
      if (hd.x === 'tipx') {
        return {
          x: w / 2 + (w * (over.adj1 ?? values.adj1 ?? 0)) / 100000,
          y: h / 2 + (h * (over.adj2 ?? values.adj2 ?? 0)) / 100000,
        };
      }
      if (hd.x === 'hx') {
        const a = Math.min(Math.max(over.adj ?? values.adj ?? 0, 0), 200000) / 100000;
        return { x: w / 2 + (w / 2) * a, y: h / 2 - (h / 2) * a };
      }
      if (hd.x === 'rx2') return { x: w - (w * (over.adj ?? values.adj ?? 0)) / 100000, y: h / 2 };
      return { x: gg[hd.x] ?? evalFormula(hd.x, gg), y: gg[hd.y] ?? evalFormula(hd.y, gg) };
    };
    const at = pos({});
    const range = (r: { min: string; max: string }): [number, number] => [
      evalFormula(r.min, g),
      evalFormula(r.max, g),
    ];
    handles.push({
      x: at.x,
      y: at.y,
      set: (x, y) => {
        const out: Record<string, number> = {};
        for (const [axis, spec] of [
          ['x', hd.adjX],
          ['y', hd.adjY],
        ] as const) {
          if (!spec) continue;
          const [lo, hi] = range(spec);
          const p0 = pos({ [spec.name]: lo })[axis];
          const p1 = pos({ [spec.name]: hi })[axis];
          const p = axis === 'x' ? x : y;
          const k = p1 === p0 ? 0 : (p - p0) / (p1 - p0);
          out[spec.name] = Math.round(
            Math.min(Math.max(lo + k * (hi - lo), Math.min(lo, hi)), Math.max(lo, hi)),
          );
        }
        return out;
      },
    });
  }
  return { paths, handles, adj: values };
}
