// The slide deck model of the editor (ADR-0077): plain JSON as the core returns it (see
// apps/desktop/internal/office/pptx/model.md) and pure operations on it. Every operation returns a new
// deck and keeps the identity of what it did not touch, so memoised slides and thumbnails only redraw
// what changed. Geometry is EMU, rotation 60000ths of a degree, font sizes hundredths of a point.

export interface Transform {
  x: number;
  y: number;
  cx: number;
  cy: number;
  rot?: number;
  flipH?: boolean;
  flipV?: boolean;
  chX?: number;
  chY?: number;
  chCx?: number;
  chCy?: number;
}
export interface Color {
  hex?: string;
  scheme?: string;
}
export interface Fill {
  type: string; // none | solid | other
  color?: Color;
}
export interface Line {
  none?: boolean;
  color?: Color;
  width?: number;
  dash?: string;
  head?: string;
  tail?: string;
}
export interface Bullet {
  type: string;
  char?: string;
  auto?: string;
}
export interface Run {
  text?: string;
  break?: boolean;
  field?: string;
  bold?: boolean;
  italic?: boolean;
  underline?: boolean;
  strike?: boolean;
  color?: Color;
  size?: number;
  font?: string;
}
export interface Paragraph {
  runs: Run[];
  align?: string;
  level?: number;
  bullet?: Bullet;
  marL?: number;
  indent?: number;
}
export interface TextBody {
  paragraphs: Paragraph[];
  autofit?: string;
  anchor?: string;
  wrap?: string;
}
export interface TextLevel {
  size?: number;
  bold?: boolean;
  italic?: boolean;
  color?: Color;
  font?: string;
  align?: string;
  marL?: number;
  indent?: number;
  bullet?: Bullet;
}
export interface Derived {
  xfrm?: Transform;
  levels?: TextLevel[];
  anchor?: string;
}
export interface PhRef {
  type?: string;
  idx?: number;
}
export interface Picture {
  rId?: string;
  alt?: string;
  crop?: { l: number; t: number; r: number; b: number };
  media?: { contentType: string; data: string };
}
export interface TableCell {
  text: TextBody;
  gridSpan?: number;
  rowSpan?: number;
  hMerge?: boolean;
  vMerge?: boolean;
}
export interface Table {
  cols: number[];
  rows: { h: number; cells: TableCell[] }[];
}
export interface Shape {
  id: number;
  kind: string;
  name?: string;
  hidden?: boolean;
  xfrm?: Transform;
  ph?: PhRef;
  geom?: string;
  fill?: Fill;
  line?: Line;
  text?: TextBody;
  picture?: Picture;
  table?: Table;
  children?: Shape[];
  opaque?: { label: string; raw?: string };
  derived?: Derived;
}
export interface Slide {
  id: string;
  layoutId: string;
  background?: Fill;
  shapes: Shape[];
  notes: string[];
  hidden?: boolean;
  duplicateOf?: string;
  info?: { transition?: boolean; animations?: boolean };
}
export interface Placeholder {
  type?: string;
  idx?: number;
  name?: string;
  xfrm?: Transform;
  prompt?: string;
  levels?: TextLevel[];
  anchor?: string;
}
export interface Layout {
  id: string;
  name?: string;
  type?: string;
  showMasterShapes: boolean;
  background?: Fill;
  shapes?: Shape[];
  placeholders: Placeholder[];
}
export interface Master {
  id: string;
  name?: string;
  background?: Fill;
  shapes?: Shape[];
  layouts: Layout[];
}
export interface Theme {
  majorFont?: string;
  minorFont?: string;
  colors?: Record<string, string>;
}
export interface Deck {
  slideW: number;
  slideH: number;
  theme: Theme;
  masters: Master[];
  slides: Slide[];
}

/** EMU per CSS pixel at 96 dpi: the slide is drawn at 1 unit = 1 px and scaled as a whole. */
export const EMU_PX = 9525;
export const px = (emu: number): number => emu / EMU_PX;
export const ROT_UNIT = 60000;

// ---- ids of what the file does not know yet ----------------------------------------------------

let seq = 0;
/** A shape id the file does not have: not positive, so the core assigns a real one at save. */
export const tempShapeId = (): number => -++seq;
/** A slide id the file does not know: the core creates the slide on its layout (or as a copy). */
export const tempSlideId = (): string => `new:${++seq}`;

// ---- lookups ----------------------------------------------------------------------------------

export function layoutOf(
  deck: Deck,
  layoutId: string,
): { layout: Layout; master: Master } | undefined {
  for (const master of deck.masters)
    for (const layout of master.layouts) if (layout.id === layoutId) return { layout, master };
  return undefined;
}

export const slideIndex = (deck: Deck, id: string): number =>
  deck.slides.findIndex((s) => s.id === id);

export const xfrmOf = (s: Shape): Transform | undefined => s.xfrm ?? s.derived?.xfrm;

/** Shapes the editor can put text in (a line or a picture has none). */
export function takesText(s: Shape): boolean {
  if (s.kind === 'textbox' || s.kind === 'placeholder') return true;
  return s.kind === 'shape' && !isLineGeom(s.geom);
}

export const isLineGeom = (g?: string): boolean => g === 'line' || g === 'straightConnector1';

// ---- colors and text style --------------------------------------------------------------------

const SCHEME_ALIAS: Record<string, string> = { tx1: 'dk1', tx2: 'dk2', bg1: 'lt1', bg2: 'lt2' };
/** What the file's content falls back on when it names no color: black on white, as Office does. */
export const FALLBACK_INK = '#000000';
export const FALLBACK_PAPER = '#FFFFFF';

export function colorHex(theme: Theme, c: Color | undefined, fallback: string): string {
  if (!c) return fallback;
  if (c.hex) return c.hex;
  if (c.scheme) {
    const key = SCHEME_ALIAS[c.scheme] ?? c.scheme;
    return theme.colors?.[key] ?? fallback;
  }
  return fallback;
}

export interface RunStyle {
  size: number; // hundredths of a point
  bold: boolean;
  italic: boolean;
  underline: boolean;
  strike: boolean;
  color: string;
  font: string;
}

const DEFAULT_SIZE = 1800;

export function themeFont(theme: Theme, font: string | undefined): string {
  if (!font) return theme.minorFont ?? 'sans-serif';
  if (font.startsWith('+mj')) return theme.majorFont ?? 'sans-serif';
  if (font.startsWith('+mn')) return theme.minorFont ?? 'sans-serif';
  return font;
}

/** A font-family value for a file's font name: quoted, with a generic family when the system lacks it. */
export const cssFont = (name: string): string => `"${name.replace(/["\\]/g, '')}", sans-serif`;

export function levelOf(shape: { derived?: Derived } | undefined, level = 0): TextLevel {
  return shape?.derived?.levels?.[Math.min(Math.max(level, 0), 8)] ?? {};
}

/** A run's style: its own marks over the level the paragraph is at (tri-state: absent inherits). */
export function resolveRun(theme: Theme, lvl: TextLevel, run: Run): RunStyle {
  return {
    size: run.size || lvl.size || DEFAULT_SIZE,
    bold: run.bold ?? lvl.bold ?? false,
    italic: run.italic ?? lvl.italic ?? false,
    underline: run.underline ?? false,
    strike: run.strike ?? false,
    color: colorHex(
      theme,
      run.color ?? lvl.color,
      colorHex(theme, { scheme: 'tx1' }, FALLBACK_INK),
    ),
    font: themeFont(theme, run.font ?? lvl.font),
  };
}

// ---- plain text <-> paragraphs -----------------------------------------------------------------

const runText = (r: Run): string => (r.break ? '\n' : (r.text ?? ''));
export const paragraphText = (p: Paragraph): string => p.runs.map(runText).join('');

interface FlatLine {
  text: string;
  para: number;
}

function flatLines(body: TextBody | undefined): FlatLine[] {
  const out: FlatLine[] = [];
  (body?.paragraphs ?? []).forEach((p, para) => {
    for (const text of paragraphText(p).split('\n')) out.push({ text, para });
  });
  return out;
}

export const plainText = (body: TextBody | undefined): string =>
  flatLines(body)
    .map((l) => l.text)
    .join('\n');

const marksOf = (p: Paragraph | undefined): Run => {
  const r = p?.runs.find((x) => !x.break && !x.field) ?? p?.runs[0];
  if (!r) return {};
  const marks: Run = { ...r };
  delete marks.text;
  delete marks.break;
  delete marks.field;
  return marks;
};

/**
 * The text of a shape after the user typed `text` in the edit box. Paragraphs whose lines did not
 * change are kept as they were (their runs, fields and marks stay); the changed stretch becomes new
 * paragraphs that take the paragraph properties and the first run's marks of the one they replace.
 */
export function applyPlainText(body: TextBody | undefined, text: string): TextBody {
  if (body && plainText(body) === text) return body;
  const old = flatLines(body);
  const paras = body?.paragraphs ?? [];
  const lines = text.split('\n');
  let a = 0;
  while (a < old.length && a < lines.length && old[a]!.text === lines[a]) a++;
  let b = 0;
  while (
    b < old.length - a &&
    b < lines.length - a &&
    old[old.length - 1 - b]!.text === lines[lines.length - 1 - b]
  )
    b++;
  const count = (para: number): number => old.filter((l) => l.para === para).length;
  // Paragraphs fully inside the unchanged head, then inside the unchanged tail.
  let front = 0;
  let frontLines = 0;
  while (front < paras.length && frontLines + count(front) <= a) frontLines += count(front++);
  let back = 0;
  let backLines = 0;
  while (
    back < paras.length - front &&
    backLines + count(paras.length - 1 - back) <= b &&
    paras.length - 1 - back >= front
  )
    backLines += count(paras.length - 1 - back++);
  const middleOld = paras.slice(front, paras.length - back);
  const template = middleOld[0] ?? paras[front - 1] ?? paras[paras.length - back] ?? paras[0];
  const middle = lines.slice(frontLines, lines.length - backLines).map((line): Paragraph => {
    const p: Paragraph = { runs: line === '' ? [] : [{ ...marksOf(template), text: line }] };
    if (template?.align) p.align = template.align;
    if (template?.level) p.level = template.level;
    if (template?.bullet) p.bullet = template.bullet;
    if (template?.marL !== undefined) p.marL = template.marL;
    if (template?.indent !== undefined) p.indent = template.indent;
    return p;
  });
  const paragraphs = [...paras.slice(0, front), ...middle, ...paras.slice(paras.length - back)];
  return { ...(body ?? {}), paragraphs: paragraphs.length ? paragraphs : [{ runs: [] }] };
}

/** Applies a patch to every text run of a body (bold, italic, size from the selection's toolbar). */
export function mapRuns(body: TextBody, fn: (r: Run, p: Paragraph) => Run): TextBody {
  return {
    ...body,
    paragraphs: body.paragraphs.map((p) => ({
      ...p,
      runs: p.runs.map((r) => (r.break ? r : fn(r, p))),
    })),
  };
}

// ---- deck operations ----------------------------------------------------------------------------

export function mapSlide(deck: Deck, id: string, fn: (s: Slide) => Slide): Deck {
  let changed = false;
  const slides = deck.slides.map((s) => {
    if (s.id !== id) return s;
    const n = fn(s);
    if (n !== s) changed = true;
    return n;
  });
  return changed ? { ...deck, slides } : deck;
}

export function mapShapes(
  deck: Deck,
  slideId: string,
  ids: readonly number[],
  fn: (s: Shape) => Shape,
): Deck {
  const set = new Set(ids);
  return mapSlide(deck, slideId, (sl) => {
    let changed = false;
    const shapes = sl.shapes.map((s) => {
      if (!set.has(s.id)) return s;
      const n = fn(s);
      if (n !== s) changed = true;
      return n;
    });
    return changed ? { ...sl, shapes } : sl;
  });
}

const isHeaderFooter = (t: string | undefined): boolean =>
  t === 'dt' || t === 'ftr' || t === 'sldNum';

/** A new slide on a layout: its empty placeholders, as PowerPoint makes one. */
export function newSlide(deck: Deck, layoutId: string): Slide {
  const found = layoutOf(deck, layoutId);
  const shapes: Shape[] = (found?.layout.placeholders ?? [])
    .filter((p) => !isHeaderFooter(p.type))
    .map((p) => ({
      id: tempShapeId(),
      kind: 'placeholder',
      ph: { ...(p.type ? { type: p.type } : {}), ...(p.idx !== undefined ? { idx: p.idx } : {}) },
      text: { paragraphs: [{ runs: [] }] },
      derived: {
        ...(p.xfrm ? { xfrm: p.xfrm } : {}),
        ...(p.levels ? { levels: p.levels } : {}),
        ...(p.anchor ? { anchor: p.anchor } : {}),
      },
    }));
  return { id: tempSlideId(), layoutId, shapes, notes: [] };
}

export function insertSlide(deck: Deck, slide: Slide, at: number): Deck {
  const slides = deck.slides.slice();
  slides.splice(Math.min(Math.max(at, 0), slides.length), 0, slide);
  return { ...deck, slides };
}

/**
 * A copy of a slide right after it. A slide the file has starts from the original part (transition,
 * animations, notes, charts); one that is itself new has nothing to start from but its shapes.
 */
export function duplicateSlide(deck: Deck, id: string): { deck: Deck; slideId: string } | null {
  const i = slideIndex(deck, id);
  const src = deck.slides[i];
  if (!src) return null;
  const copy: Slide = { ...(JSON.parse(JSON.stringify(src)) as Slide), id: tempSlideId() };
  const origin = src.duplicateOf ?? (isNewSlide(src.id) ? undefined : src.id);
  if (origin === undefined) delete copy.duplicateOf;
  else copy.duplicateOf = origin;
  return { deck: insertSlide(deck, copy, i + 1), slideId: copy.id };
}

export const isNewSlide = (id: string): boolean => id.startsWith('new:');

export function deleteSlide(deck: Deck, id: string): Deck {
  if (deck.slides.length <= 1) return deck;
  return { ...deck, slides: deck.slides.filter((s) => s.id !== id) };
}

export function moveSlide(deck: Deck, from: number, to: number): Deck {
  if (from === to || from < 0 || from >= deck.slides.length) return deck;
  const t = Math.min(Math.max(to, 0), deck.slides.length - 1);
  const slides = deck.slides.slice();
  const [s] = slides.splice(from, 1);
  slides.splice(t, 0, s!);
  return { ...deck, slides };
}

export const setNotes = (deck: Deck, slideId: string, text: string): Deck =>
  mapSlide(deck, slideId, (s) => {
    const notes = text === '' ? [] : text.split('\n');
    return notes.join('\n') === s.notes.join('\n') ? s : { ...s, notes };
  });

export const addShape = (deck: Deck, slideId: string, shape: Shape): Deck =>
  mapSlide(deck, slideId, (s) => ({ ...s, shapes: [...s.shapes, shape] }));

export const removeShapes = (deck: Deck, slideId: string, ids: readonly number[]): Deck =>
  mapSlide(deck, slideId, (s) => ({ ...s, shapes: s.shapes.filter((x) => !ids.includes(x.id)) }));

export type ZOrder = 'front' | 'back' | 'forward' | 'backward';

/** The shapes in z-order (array order) after moving the selected ones; relative order is kept. */
export function reorderShapes(shapes: Shape[], ids: readonly number[], mode: ZOrder): Shape[] {
  const sel = new Set(ids);
  if (mode === 'front' || mode === 'back') {
    const picked = shapes.filter((s) => sel.has(s.id));
    const rest = shapes.filter((s) => !sel.has(s.id));
    return mode === 'front' ? [...rest, ...picked] : [...picked, ...rest];
  }
  const out = shapes.slice();
  if (mode === 'forward') {
    for (let i = out.length - 2; i >= 0; i--)
      if (sel.has(out[i]!.id) && !sel.has(out[i + 1]!.id))
        [out[i], out[i + 1]] = [out[i + 1]!, out[i]!];
  } else {
    for (let i = 1; i < out.length; i++)
      if (sel.has(out[i]!.id) && !sel.has(out[i - 1]!.id))
        [out[i], out[i - 1]] = [out[i - 1]!, out[i]!];
  }
  return out;
}

export function reorder(deck: Deck, slideId: string, ids: readonly number[], mode: ZOrder): Deck {
  return mapSlide(deck, slideId, (s) => {
    const shapes = reorderShapes(s.shapes, ids, mode);
    return shapes.every((x, i) => x === s.shapes[i]) ? s : { ...s, shapes };
  });
}

// ---- creating shapes -----------------------------------------------------------------------------

const accent = (deck: Deck): Color => ({
  scheme: 'accent1',
  hex: deck.theme.colors?.accent1 ?? '#4472C4',
});

export function newTextbox(deck: Deck): Shape {
  const cx = Math.round(deck.slideW * 0.4);
  const cy = Math.round(deck.slideH * 0.12);
  return {
    id: tempShapeId(),
    kind: 'textbox',
    xfrm: {
      x: Math.round((deck.slideW - cx) / 2),
      y: Math.round((deck.slideH - cy) / 2),
      cx,
      cy,
    },
    text: { paragraphs: [{ runs: [] }], wrap: 'square' },
    fill: { type: 'none' },
  };
}

/** The presets the toolbar offers. */
export const PRESETS = [
  'rect',
  'roundRect',
  'ellipse',
  'triangle',
  'diamond',
  'hexagon',
  'rightArrow',
  'chevron',
  'star5',
  'line',
] as const;

export function newPresetShape(deck: Deck, geom: string): Shape {
  const line = isLineGeom(geom);
  const cx = Math.round(deck.slideW * (line ? 0.3 : 0.2));
  const cy = line ? 0 : Math.round(deck.slideH * 0.2);
  const xfrm: Transform = {
    x: Math.round((deck.slideW - cx) / 2),
    y: Math.round((deck.slideH - cy) / 2),
    cx,
    cy,
  };
  return line
    ? {
        id: tempShapeId(),
        kind: 'shape',
        geom,
        xfrm,
        fill: { type: 'none' },
        line: {
          width: 19050,
          color: { scheme: 'tx1', hex: deck.theme.colors?.dk1 ?? FALLBACK_INK },
        },
      }
    : {
        id: tempShapeId(),
        kind: 'shape',
        geom,
        xfrm,
        fill: { type: 'solid', color: accent(deck) },
        line: { none: true },
        text: { paragraphs: [{ runs: [] }], anchor: 'ctr' },
      };
}

/** A picture that fits the slide's middle half, whatever its size; `media` is what the core adds to the file. */
export function newPicture(
  deck: Deck,
  media: { contentType: string; data: string },
  ratio: number,
  alt: string,
): Shape {
  const maxW = deck.slideW / 2;
  const maxH = deck.slideH / 2;
  const r = ratio > 0 && Number.isFinite(ratio) ? ratio : 4 / 3;
  let cx = maxW;
  let cy = cx / r;
  if (cy > maxH) {
    cy = maxH;
    cx = cy * r;
  }
  cx = Math.round(cx);
  cy = Math.round(cy);
  return {
    id: tempShapeId(),
    kind: 'picture',
    xfrm: {
      x: Math.round((deck.slideW - cx) / 2),
      y: Math.round((deck.slideH - cy) / 2),
      cx,
      cy,
    },
    picture: { alt, media },
  };
}

/** A relationship id in the raw XML of an opaque element: it points at a part of its slide. */
const RELATION = /=\s*["']rId\d+["']/;

/**
 * Whether a shape can be copied inside its slide. A placeholder is the layout's; an opaque element
 * (chart, media, diagram) whose XML points at parts of its slide (relationships) would have a copy
 * pointing at the same parts, which the core refuses.
 */
export function canDuplicate(s: Shape): boolean {
  if (s.kind === 'placeholder') return false;
  if (s.kind === 'opaque' && RELATION.test(s.opaque?.raw ?? '')) return false;
  return (s.children ?? []).every(canDuplicate);
}

/** A copy of a shape a little aside, with an id of its own. */
export function copyShape(s: Shape, dx: number, dy: number): Shape {
  const c = JSON.parse(JSON.stringify(s)) as Shape;
  // Every shape of a group needs an id of its own: the core refuses one used twice in a slide.
  const renumber = (x: Shape): void => {
    x.id = tempShapeId();
    x.children?.forEach(renumber);
  };
  renumber(c);
  const t = c.xfrm ?? c.derived?.xfrm;
  if (t) c.xfrm = { ...t, x: t.x + dx, y: t.y + dy };
  return c;
}

// ---- what the core renumbers at save ---------------------------------------------------------------

export interface ShapeIds {
  id: number;
  rId?: string | undefined;
}
export interface IdMap {
  slides: Map<string, { id: string; shapes: Map<number, ShapeIds> }>;
}

function mapShapeIds(sent: Shape[], saved: Shape[], out: Map<number, ShapeIds>): void {
  if (sent.length !== saved.length) return;
  sent.forEach((s, i) => {
    const n = saved[i]!;
    out.set(s.id, { id: n.id, rId: n.picture?.rId });
    mapShapeIds(s.children ?? [], n.children ?? [], out);
  });
}

/**
 * Pairs the deck that was sent to a save with the deck read back, slide by slide and shape by shape
 * (same order: the core keeps it): the new ids and relationship ids to adopt. A slide whose shape
 * counts differ is left alone, so its new shapes are simply sent as new at the next save.
 */
export function buildIdMap(sent: Deck, saved: Deck): IdMap {
  const slides: IdMap['slides'] = new Map();
  if (sent.slides.length !== saved.slides.length) return { slides };
  sent.slides.forEach((s, i) => {
    const n = saved.slides[i]!;
    const shapes = new Map<number, ShapeIds>();
    mapShapeIds(s.shapes, n.shapes, shapes);
    slides.set(s.id, { id: n.id, shapes });
  });
  return { slides };
}

function adoptShape(sh: Shape, shapes: Map<number, ShapeIds>): Shape {
  const m = shapes.get(sh.id);
  const children = sh.children?.map((c) => adoptShape(c, shapes));
  const childChanged = children !== undefined && children.some((c, i) => c !== sh.children![i]);
  const id = m?.id ?? sh.id;
  const pic = sh.picture;
  const picChanged = !!pic && !!m?.rId && (pic.rId !== m.rId || pic.media !== undefined);
  if (id === sh.id && !picChanged && !childChanged) return sh;
  const out: Shape = { ...sh, id };
  if (childChanged) out.children = children;
  if (picChanged) {
    const rest = { ...pic };
    delete rest.media;
    out.picture = { ...rest, ...(m?.rId ? { rId: m.rId } : {}) };
  }
  return out;
}

/** The deck with the ids of a save adopted; what it does not change keeps its identity. */
export function adoptIds(deck: Deck, map: IdMap): Deck {
  if (map.slides.size === 0) return deck;
  let changed = false;
  const slides = deck.slides.map((s) => {
    const m = map.slides.get(s.id);
    if (!m) return s;
    const shapes = s.shapes.map((x) => adoptShape(x, m.shapes));
    const same = shapes.every((x, i) => x === s.shapes[i]);
    if (same && m.id === s.id && s.duplicateOf === undefined) return s;
    changed = true;
    const rest = { ...s };
    delete rest.duplicateOf;
    return { ...rest, id: m.id, shapes: same ? s.shapes : shapes };
  });
  return changed ? { ...deck, slides } : deck;
}
