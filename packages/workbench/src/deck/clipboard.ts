// The deck's own clipboard (ADR-0080): shapes and slides copied inside the editor, which can be pasted
// into another open presentation (the system clipboard is the host's, and carries no model). Pictures
// travel with their bytes, so a copy does not depend on the relationships of the slide it came from.
// Pasted shapes and slides get ids of their own.
import { useAppStore } from '../state/store';
import type { MediaCache } from './media';
import {
  canDuplicate,
  isNewSlide,
  layoutOf,
  tempShapeId,
  tempSlideId,
  xfrmOf,
  type Deck,
  type Shape,
  type Slide,
} from './model';

/** Where a copy comes from: the deck it was taken in. */
export type Origin = object;

export type Clip =
  | { kind: 'shapes'; origin: Origin; shapes: Shape[]; ready: Promise<void>; pastes: number }
  | {
      kind: 'slides';
      origin: Origin;
      /** The slides with their pictures carried (for another deck). */
      slides: Slide[];
      /** The slides as they were (for a paste in the deck they came from). */
      raw: Slide[];
      /** The slides were cut: pasted in their own deck they are moved back, not copied. */
      cut: boolean;
      /** The slides already moved back (a second paste is a copy). */
      restored: Set<number>;
      /** How many shapes a paste in another presentation leaves out (parts tied to their slide). */
      skipped: number;
      ready: Promise<void>;
      pastes: number;
    };

let current: Clip | null = null;

// A copy does not outlive the vault it was taken in: nothing crosses from one vault to another.
useAppStore.subscribe((s, prev) => {
  if (s.vault?.id !== prev.vault?.id) current = null;
});

export const getClip = (): Clip | null => current;
export const clearClip = (): void => {
  current = null;
};
/** For the tests: puts a clip as it is. */
export const setClip = (c: Clip | null): void => {
  current = c;
};

const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v)) as T;

/** The shapes with every picture carrying its bytes (and no relationship of the source slide). */
async function carry(shapes: Shape[], owner: string, media: MediaCache): Promise<Shape[]> {
  return Promise.all(
    shapes.map(async (s): Promise<Shape> => {
      let out = s;
      if (s.picture) {
        const bytes = await media.bytesFor(owner, s);
        if (bytes) {
          const { rId: _drop, ...pic } = s.picture;
          void _drop;
          out = { ...s, picture: { ...pic, media: bytes } };
        }
      }
      // a chart travels as its table: it is made again where it is pasted (the part of its slide means nothing there)
      if (s.chart) {
        const { rId: _drop, ...chart } = s.chart;
        void _drop;
        out = { ...out, chart };
      }
      if (s.children) out = { ...out, children: await carry(s.children, owner, media) };
      return out;
    }),
  );
}

/** Whether a picture of the shapes could not be carried (its bytes could not be read). */
const orphan = (s: Shape): boolean =>
  (s.kind === 'picture' && !s.picture?.media) || (s.children ?? []).some(orphan);

/** Copies shapes of a slide; `skipped` is how many could not be (placeholders, parts tied to the slide). */
export function copyShapes(
  origin: Origin,
  slide: Slide,
  ids: readonly number[],
  media: MediaCache,
): { clip: Clip | null; skipped: number } {
  const chosen = slide.shapes.filter((s) => ids.includes(s.id));
  const ok = chosen.filter(canDuplicate);
  const skipped = chosen.length - ok.length;
  if (ok.length === 0) return { clip: null, skipped };
  const owner = slide.duplicateOf ?? slide.id;
  const clip: Clip = {
    kind: 'shapes',
    origin,
    shapes: clone(ok),
    ready: Promise.resolve(),
    pastes: 0,
  };
  clip.ready = carry(clip.shapes, owner, media).then((list) => {
    clip.shapes = list.filter((s) => !orphan(s));
  });
  current = clip;
  return { clip, skipped };
}

/** Copies whole slides (their order in the deck is kept). */
export function copySlides(
  origin: Origin,
  deck: Deck,
  ids: readonly string[],
  media: MediaCache,
  cut = false,
): Clip | null {
  const slides = deck.slides.filter((s) => ids.includes(s.id));
  if (slides.length === 0) return null;
  const clip: Clip = {
    kind: 'slides',
    origin,
    slides: clone(slides),
    raw: clone(slides),
    cut,
    restored: new Set(),
    skipped: 0,
    ready: Promise.resolve(),
    pastes: 0,
  };
  clip.ready = Promise.all(
    clip.slides.map(async (s, i) => {
      const owner = slides[i]!.duplicateOf ?? slides[i]!.id;
      const carried = await carry(s.shapes, owner, media);
      s.shapes = carried.filter((x) => x.kind === 'placeholder' || (!orphan(x) && canDuplicate(x)));
      clip.skipped += carried.length - s.shapes.length;
    }),
  ).then(() => undefined);
  current = clip;
  return clip;
}

const renumber = (s: Shape): Shape => ({
  ...s,
  id: tempShapeId(),
  ...(s.children ? { children: s.children.map(renumber) } : {}),
});

/** The shapes of a clip as new ones on a slide, a little aside more with every paste. */
export function shapesToPaste(clip: Clip & { kind: 'shapes' }, step: number): Shape[] {
  clip.pastes++;
  const d = step * clip.pastes;
  return clip.shapes.map((s) => {
    const c = renumber(clone(s));
    const t = xfrmOf(c);
    if (t) c.xfrm = { ...t, x: t.x + d, y: t.y + d };
    return c;
  });
}

/** A placeholder of a slide that is not on the layout of its new deck: kept as a plain text box. */
function adapt(s: Shape, target: Deck, layoutId: string): Shape {
  if (s.kind !== 'placeholder') return s;
  const found = layoutOf(target, layoutId)?.layout.placeholders.find(
    (p) => p.type === s.ph?.type && p.idx === s.ph?.idx,
  );
  if (found) {
    const derived = {
      ...(found.xfrm ? { xfrm: found.xfrm } : {}),
      ...(found.levels ? { levels: found.levels } : {}),
      ...(found.anchor ? { anchor: found.anchor } : {}),
    };
    return { ...s, derived };
  }
  const t = xfrmOf(s);
  const { ph: _ph, derived: _d, ...rest } = s;
  void _ph;
  void _d;
  return { ...rest, kind: 'textbox', ...(t ? { xfrm: t } : {}) };
}

/**
 * The slides of a clip as new ones in `deck`. A slide that is still in the deck it was copied from
 * starts from its own part (as a duplicate does); one that comes from another presentation is built on
 * the layout of the same name here (else the first), from its shapes.
 */
export function slidesToPaste(
  clip: Clip & { kind: 'slides' },
  origin: Origin,
  deck: Deck,
): Slide[] {
  clip.pastes++;
  const fallback = deck.masters[0]?.layouts[0]?.id ?? '';
  const same = clip.origin === origin;
  return clip.slides.map((carried, i) => {
    const src = clip.raw[i]!;
    const base = src.duplicateOf ?? (isNewSlide(src.id) ? undefined : src.id);
    // a cut slide pasted in its own deck is put back where it was taken from: same id, same shapes (the
    // core restores it from what it kept), not a copy
    if (same && clip.cut && !clip.restored.has(i) && !deck.slides.some((s) => s.id === src.id)) {
      clip.restored.add(i);
      return clone(src);
    }
    const alive =
      same &&
      base !== undefined &&
      deck.slides.some((s) => s.id === base || s.duplicateOf === base);
    if (alive) {
      // a copy of a slide the file has starts from its part: the shapes keep their ids (they are per
      // slide), so the core carries over everything the model does not hold
      const out: Slide = { ...clone(src), id: tempSlideId(), duplicateOf: base };
      delete out.info;
      return out;
    }
    const layoutId = same && layoutOf(deck, src.layoutId) ? src.layoutId : fallback;
    const out: Slide = { ...clone(carried), id: tempSlideId(), layoutId };
    delete out.duplicateOf;
    delete out.info;
    out.shapes = out.shapes.map(renumber).map((s) => adapt(s, deck, layoutId));
    return out;
  });
}
