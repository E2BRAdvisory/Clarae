// The slide master and its layouts as the schema view edits them (ADR-0087): pure operations on the model.
// The view works on a projection of the deck in which every master and every layout is a slide of its own
// (its shape tree, placeholders included, are the slide's shapes), so the stage, the format pane and the
// text actions of the slides serve it unchanged; what it changes is merged back into the masters of the
// deck, and the undo stack of the deck is the only one. Nothing here touches the disk or the engine.
import i18next from 'i18next';
import {
  isHeaderFooter,
  plainText,
  tempLayoutId,
  tempShapeId,
  xfrmOf,
  type Deck,
  type Layout,
  type Master,
  type Placeholder,
  type Shape,
  type Slide,
  type TextLevel,
  type TextStyles,
  type Transform,
} from './model';

/** The placeholders a layout can be given, in the order the menu lists them (ADR-0087 decision 1). */
export const LAYOUT_PLACEHOLDERS = [
  'title',
  'subTitle',
  'body',
  'obj',
  'pic',
  'tbl',
  'dt',
  'ftr',
  'sldNum',
] as const;
/** The ones of a master. */
export const MASTER_PLACEHOLDERS = ['title', 'body', 'dt', 'ftr', 'sldNum'] as const;
export type PlaceholderType = (typeof LAYOUT_PLACEHOLDERS)[number];

export type StyleName = 'title' | 'body' | 'other';
export const STYLE_NAMES: readonly StyleName[] = ['title', 'body', 'other'];
export const LEVELS = 9;

/** The longest name of a layout the core writes. */
export const MAX_LAYOUT_NAME = 255;

/** The projection's slide for a part is called by the part's id; its layout by this prefix and the id. */
export const VIEW_LAYOUT = 'view:';

// ---- lookups ----------------------------------------------------------------------------------------

export const isMasterId = (deck: Deck, id: string): boolean =>
  deck.masters.some((m) => m.id === id);

export function findLayout(
  deck: Deck,
  id: string,
): { layout: Layout; master: Master; index: number } | undefined {
  for (const master of deck.masters) {
    const index = master.layouts.findIndex((l) => l.id === id);
    if (index >= 0) return { layout: master.layouts[index]!, master, index };
  }
  return undefined;
}

/** How many slides use a layout: a layout in use cannot be deleted. */
export const layoutUse = (deck: Deck, layoutId: string): number =>
  deck.slides.filter((s) => s.layoutId === layoutId).length;

/** The reason a master or layout cannot be edited (the core's), or '' when it can. */
export function readOnlyReason(deck: Deck, partId: string): string {
  const m = deck.masters.find((x) => x.id === partId);
  if (m) return m.readOnly ?? '';
  const l = findLayout(deck, partId);
  return l ? (l.master.readOnly ?? l.layout.readOnly ?? '') : '';
}

const treeOf = (part: Master | Layout): Shape[] => part.tree ?? [];

const isPlaceholder = (s: Shape): boolean => s.kind === 'placeholder';

// ---- the projection ----------------------------------------------------------------------------------

const classOf = (type: string | undefined): StyleName =>
  type === 'title' || type === 'ctrTitle'
    ? 'title'
    : type === 'dt' || type === 'ftr' || type === 'sldNum'
      ? 'other'
      : 'body';

const samePh = (p: Placeholder, ph: { type?: string; idx?: number }): boolean =>
  ph.idx !== undefined
    ? p.idx === ph.idx
    : p.idx === undefined && (p.type ?? '') === (ph.type ?? '');

/**
 * The shapes of a part as the stage draws them. A placeholder that has no geometry of its own takes the
 * resolved one of its layout (the tree of the core carries no inheritance), and one of a master takes the
 * levels of the master's text styles: the text of a placeholder is drawn at the size its style gives it.
 */
function decorate(shapes: Shape[], layout: Layout | undefined, styles: TextStyles | undefined) {
  return shapes.map((s): Shape => {
    if (!isPlaceholder(s) || !s.ph) return s;
    const found = layout?.placeholders.find((p) => samePh(p, s.ph!));
    const levels = found?.levels ?? styles?.[classOf(s.ph.type)];
    const xfrm = s.xfrm ? undefined : found?.xfrm;
    if (!levels && !xfrm && !found?.anchor) return s;
    return {
      ...s,
      derived: {
        ...(s.derived ?? {}),
        ...(xfrm ? { xfrm } : {}),
        ...(levels ? { levels } : {}),
        ...(found?.anchor ? { anchor: found.anchor } : {}),
      },
    };
  });
}

/**
 * The deck as the schema view works on it: one slide for each master (its tree) and each of its layouts, in
 * the order of the outline, each on a layout of its own that only says whether the master's shapes show under it.
 * `slides` of the result are these; `masters` carry the master's shapes as the context the layouts draw over.
 */
export function projectSchema(deck: Deck): Deck {
  const masters: Master[] = [];
  const slides: Slide[] = [];
  for (const m of deck.masters) {
    const synthetic: Layout[] = [];
    const push = (part: Master | Layout, isMaster: boolean, layout?: Layout): void => {
      const own = VIEW_LAYOUT + part.id;
      synthetic.push({
        id: own,
        ...(part.name ? { name: part.name } : {}),
        showMasterShapes: !isMaster && !!layout?.showMasterShapes,
        placeholders: [],
      });
      slides.push({
        id: part.id,
        layoutId: own,
        shapes: decorate(treeOf(part), layout, m.textStyles),
        notes: [],
        ...(part.background ? { background: part.background } : {}),
        ...(layout?.duplicateOf ? { duplicateOf: layout.duplicateOf } : {}),
      });
    };
    push(m, true);
    for (const l of m.layouts) push(l, false, l);
    masters.push({
      id: m.id,
      ...(m.name ? { name: m.name } : {}),
      ...(m.background ? { background: m.background } : {}),
      shapes: m.shapes ?? m.tree?.filter((s) => !isPlaceholder(s)) ?? [],
      layouts: synthetic,
    });
  }
  return { ...deck, masters, slides };
}

/** The placeholders of a layout as the tree says them: what a new slide or a reset reads from the layout. */
function placeholdersOf(tree: Shape[]): Placeholder[] {
  return tree.filter(isPlaceholder).map((s) => {
    const frame = xfrmOf(s);
    const prompt = s.text ? plainText(s.text) : '';
    return {
      ...(s.ph?.type ? { type: s.ph.type } : {}),
      ...(s.ph?.idx !== undefined ? { idx: s.ph.idx } : {}),
      ...(s.name ? { name: s.name } : {}),
      ...(frame ? { xfrm: frame } : {}),
      ...(prompt ? { prompt } : {}),
      ...(s.derived?.levels ? { levels: s.derived.levels } : {}),
      ...(s.derived?.anchor ? { anchor: s.derived.anchor } : {}),
    };
  });
}

function withTree<T extends Master | Layout>(part: T, slide: Slide): T {
  const { background: _bg, ...rest } = part;
  void _bg;
  return {
    ...rest,
    tree: slide.shapes,
    shapes: slide.shapes.filter((s) => !isPlaceholder(s)),
    ...(slide.background ? { background: slide.background } : {}),
  } as T;
}

/**
 * The masters of `real` with what the projection `proj` changed since `base` (the projection as it was
 * loaded): the tree and the background of the parts whose slide changed. Same deck when nothing did.
 */
export function mergeSchema(real: Deck, proj: Deck, base: Deck): Deck {
  const was = new Map(base.slides.map((s) => [s.id, s]));
  const edited = new Map<string, Slide>();
  for (const s of proj.slides) {
    const b = was.get(s.id);
    if (!b || b.shapes !== s.shapes || b.background !== s.background) edited.set(s.id, s);
  }
  if (edited.size === 0) return real;
  let changed = false;
  const masters = real.masters.map((m) => {
    const me = edited.get(m.id);
    let layoutsChanged = false;
    const layouts = m.layouts.map((l) => {
      const le = edited.get(l.id);
      if (!le) return l;
      layoutsChanged = true;
      const next = withTree(l, le);
      return { ...next, placeholders: placeholdersOf(le.shapes) };
    });
    if (!me && !layoutsChanged) return m;
    changed = true;
    const next = me ? withTree(m, me) : m;
    return { ...next, layouts: layoutsChanged ? layouts : m.layouts };
  });
  return changed ? { ...real, masters } : real;
}

// ---- the layouts of a master -----------------------------------------------------------------------

export function mapLayout(deck: Deck, id: string, fn: (l: Layout) => Layout): Deck {
  let changed = false;
  const masters = deck.masters.map((m) => {
    let hit = false;
    const layouts = m.layouts.map((l) => {
      if (l.id !== id) return l;
      const n = fn(l);
      if (n !== l) hit = true;
      return n;
    });
    if (!hit) return m;
    changed = true;
    return { ...m, layouts };
  });
  return changed ? { ...deck, masters } : deck;
}

/** A layout name as the core takes it: no control characters, at most 255 characters. */
export function cleanName(name: string): string {
  // eslint-disable-next-line no-control-regex
  const s = name.replace(/[\x00-\x1f\x7f-\x9f]/g, ' ').trim();
  return Array.from(s).slice(0, MAX_LAYOUT_NAME).join('');
}

export function renameLayout(deck: Deck, id: string, name: string): Deck {
  const clean = cleanName(name);
  if (clean === '') return deck;
  return mapLayout(deck, id, (l) => (l.name === clean ? l : { ...l, name: clean }));
}

export function setShowMasterShapes(deck: Deck, id: string, show: boolean): Deck {
  return mapLayout(deck, id, (l) =>
    l.showMasterShapes === show ? l : { ...l, showMasterShapes: show },
  );
}

/** The layout moved to position `to` of the list of its master. */
export function moveLayout(deck: Deck, id: string, to: number): Deck {
  const found = findLayout(deck, id);
  if (!found || found.master.readOnly) return deck;
  const at = Math.min(Math.max(to, 0), found.master.layouts.length - 1);
  if (at === found.index) return deck;
  const layouts = found.master.layouts.slice();
  const [l] = layouts.splice(found.index, 1);
  layouts.splice(at, 0, l!);
  return {
    ...deck,
    masters: deck.masters.map((m) => (m === found.master ? { ...m, layouts } : m)),
  };
}

/** A copy of a tree with ids of its own (the core gives them real ones at save). */
function cloneTree(shapes: Shape[]): Shape[] {
  const renumber = (s: Shape): Shape => ({
    ...(JSON.parse(JSON.stringify(s)) as Shape),
    id: tempShapeId(),
    ...(s.children ? { children: s.children.map(renumber) } : {}),
  });
  return shapes.map(renumber);
}

/**
 * A new layout that starts from `sourceId` (a layout of the same master), right after it: its shapes,
 * background and "show the master's shapes" are the source's, and the core copies the rest of the part
 * (transition, extensions, relationships) from it. `name` empty keeps the source's name.
 */
export function duplicateLayout(
  deck: Deck,
  sourceId: string,
  name: string,
): { deck: Deck; id: string } | null {
  const found = findLayout(deck, sourceId);
  if (!found || found.master.readOnly || found.layout.readOnly) return null;
  const src = found.layout;
  const id = tempLayoutId();
  const tree = cloneTree(src.tree ?? []);
  const label = cleanName(name) || src.name;
  const copy: Layout = {
    id,
    ...(label ? { name: label } : {}),
    ...(src.type ? { type: src.type } : {}),
    showMasterShapes: src.showMasterShapes,
    ...(src.background ? { background: src.background } : {}),
    shapes: tree.filter((s) => !isPlaceholder(s)),
    placeholders: placeholdersOf(tree),
    tree,
    // a copy of a layout that is itself new (not saved yet) starts from the layout of the file that one started from
    duplicateOf: src.duplicateOf ?? src.id,
  };
  const layouts = found.master.layouts.slice();
  layouts.splice(found.index + 1, 0, copy);
  return {
    deck: {
      ...deck,
      masters: deck.masters.map((m) => (m === found.master ? { ...m, layouts } : m)),
    },
    id,
  };
}

export type DeleteRefusal = 'in-use' | 'last' | 'read-only' | 'unknown';

/** The deck without a layout, or why it cannot be (the core refuses the same cases at save). */
export function deleteLayout(
  deck: Deck,
  id: string,
): { deck: Deck; next: string } | { refused: DeleteRefusal; count?: number } {
  const found = findLayout(deck, id);
  if (!found) return { refused: 'unknown' };
  if (found.master.readOnly || found.layout.readOnly) return { refused: 'read-only' };
  const count = layoutUse(deck, id);
  if (count > 0) return { refused: 'in-use', count };
  if (found.master.layouts.length <= 1) return { refused: 'last' };
  const layouts = found.master.layouts.filter((l) => l.id !== id);
  const next = (layouts[Math.min(found.index, layouts.length - 1)] ?? layouts[0])!.id;
  return {
    deck: {
      ...deck,
      masters: deck.masters.map((m) => (m === found.master ? { ...m, layouts } : m)),
    },
    next,
  };
}

// ---- placeholders -----------------------------------------------------------------------------------

const sizeOf = (deck: Deck, type: string): Transform => {
  const W = deck.slideW;
  const H = deck.slideH;
  const r = Math.round;
  switch (type) {
    case 'title':
      return { x: r(W * 0.07), y: r(H * 0.06), cx: r(W * 0.86), cy: r(H * 0.18) };
    case 'dt':
      return { x: r(W * 0.07), y: r(H * 0.9), cx: r(W * 0.25), cy: r(H * 0.07) };
    case 'ftr':
      return { x: r(W * 0.35), y: r(H * 0.9), cx: r(W * 0.3), cy: r(H * 0.07) };
    case 'sldNum':
      return { x: r(W * 0.72), y: r(H * 0.9), cx: r(W * 0.21), cy: r(H * 0.07) };
    case 'subTitle':
      return { x: r(W * 0.15), y: r(H * 0.4), cx: r(W * 0.7), cy: r(H * 0.18) };
    default:
      return { x: r(W * 0.07), y: r(H * 0.28), cx: r(W * 0.86), cy: r(H * 0.55) };
  }
};

/**
 * A new placeholder of `type` for a part of the view (a layout, or the master when `master`): the prompt is
 * its text, the index is the first one from 10 up that no placeholder of the part has (a title has none).
 */
export function newPlaceholder(
  deck: Deck,
  tree: Shape[],
  type: PlaceholderType,
  master: boolean,
): Shape {
  const used = new Set(
    tree.flatMap((s) => (isPlaceholder(s) && s.ph?.idx !== undefined ? [s.ph.idx] : [])),
  );
  let idx = 10;
  while (used.has(idx)) idx++;
  const keyed = type === 'title' || master;
  const runs =
    type === 'sldNum'
      ? [{ field: 'slidenum', text: '‹#›' }]
      : [{ text: i18next.t(`office.deck.master.prompt.${type}`) }];
  return {
    id: tempShapeId(),
    kind: 'placeholder',
    ph: { type, ...(keyed ? {} : { idx }) },
    xfrm: sizeOf(deck, type),
    text: { paragraphs: [{ runs }] },
  };
}

/** Whether a placeholder of this type is one of the header and footer fields (date, footer, number). */
export const isFooterType = (type: string): boolean => isHeaderFooter(type);

// ---- text styles ------------------------------------------------------------------------------------

export type LevelPatch = { [K in keyof TextLevel]?: TextLevel[K] | null };

/** A style level with some of its values set; null takes a value off (back to what the file gives). */
export function patchLevel(level: TextLevel | undefined, patch: LevelPatch): TextLevel {
  const out: Record<string, unknown> = { ...(level ?? {}) };
  for (const [k, v] of Object.entries(patch)) {
    if (v === null || v === false) delete out[k];
    else if (v !== undefined) out[k] = v;
  }
  return out;
}

/** The master's `style` with `level` (0..8) changed: nine levels always, the others as they were. */
export function setTextStyle(
  deck: Deck,
  masterId: string,
  style: StyleName,
  level: number,
  patch: LevelPatch,
): Deck {
  const m = deck.masters.find((x) => x.id === masterId);
  if (!m || m.readOnly || !m.textStyles || level < 0 || level >= LEVELS) return deck;
  const levels = Array.from({ length: LEVELS }, (_, i) => m.textStyles![style][i] ?? {});
  const was = levels[level]!;
  const now = patchLevel(was, patch);
  if (JSON.stringify(was) === JSON.stringify(now)) return deck;
  levels[level] = now;
  const textStyles: TextStyles = { ...m.textStyles, [style]: levels };
  return { ...deck, masters: deck.masters.map((x) => (x === m ? { ...x, textStyles } : x)) };
}

// ---- what a save gives back ---------------------------------------------------------------------------

const same = (a: unknown, b: unknown): boolean =>
  a === b || JSON.stringify(a) === JSON.stringify(b);

/**
 * The context the core resolved at a save, adopted into the deck: the placeholders, the context shapes and the
 * "read-only" reason of each master and layout, and what the shapes of the slides inherit (`derived`) from the
 * new geometry and styles. What the user edits (trees, styles, names, order) stays as it is: they may have
 * changed since the save was sent. The same deck when there is nothing to adopt.
 */
export function adoptSchema(deck: Deck, saved: Deck): Deck {
  let changed = false;
  const masters = deck.masters.map((m) => {
    const sm = saved.masters.find((x) => x.id === m.id);
    if (!sm) return m;
    let layoutsChanged = false;
    const layouts = m.layouts.map((l) => {
      const sl = sm.layouts.find((x) => x.id === l.id);
      if (!sl) return l;
      if (
        same(sl.placeholders, l.placeholders) &&
        same(sl.shapes, l.shapes) &&
        sl.readOnly === l.readOnly
      )
        return l;
      layoutsChanged = true;
      const { readOnly: _ro, ...rest } = l;
      void _ro;
      return {
        ...rest,
        placeholders: sl.placeholders,
        ...(sl.shapes ? { shapes: sl.shapes } : {}),
        ...(sl.readOnly ? { readOnly: sl.readOnly } : {}),
      };
    });
    const shapesSame = same(sm.shapes, m.shapes) && sm.readOnly === m.readOnly;
    if (!layoutsChanged && shapesSame) return m;
    changed = true;
    const { readOnly: _ro, ...rest } = m;
    void _ro;
    return {
      ...rest,
      ...(sm.shapes ? { shapes: sm.shapes } : {}),
      ...(sm.readOnly ? { readOnly: sm.readOnly } : {}),
      layouts: layoutsChanged ? layouts : m.layouts,
    };
  });
  const byId = new Map(saved.slides.map((s) => [s.id, s]));
  const slides = deck.slides.map((s) => {
    const ss = byId.get(s.id);
    if (!ss) return s;
    const inherited = new Map(ss.shapes.map((x) => [x.id, x.derived]));
    let shapesChanged = false;
    const shapes = s.shapes.map((x) => {
      if (!inherited.has(x.id) || same(inherited.get(x.id), x.derived)) return x;
      shapesChanged = true;
      const { derived: _d, ...rest } = x;
      void _d;
      const d = inherited.get(x.id);
      return d ? { ...rest, derived: d } : rest;
    });
    return shapesChanged ? { ...s, shapes } : s;
  });
  const slidesChanged = slides.some((s, i) => s !== deck.slides[i]);
  if (!changed && !slidesChanged) return deck;
  return {
    ...deck,
    masters: changed ? masters : deck.masters,
    slides: slidesChanged ? slides : deck.slides,
  };
}
