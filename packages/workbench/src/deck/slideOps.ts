// Operations on slides (ADR-0080): the layout of a slide, resetting it, hiding it, and moving several at
// once. Pure functions on the model; the actions (actions.ts) turn them into undoable steps.
import {
  derivedOf,
  emptyPlaceholder,
  isHeaderFooter,
  layoutOf,
  mapSlide,
  type Deck,
  type Paragraph,
  type Placeholder,
  type Run,
  type Shape,
} from './model';

/** The family a placeholder type belongs to: a title is not a body, a picture is not a date. */
const family = (type: string | undefined): string => {
  switch (type) {
    case 'title':
    case 'ctrTitle':
      return 'title';
    case undefined:
    case 'body':
    case 'obj':
    case 'subTitle':
      return 'body';
    default:
      return type;
  }
};

/**
 * The placeholder of a layout each placeholder of the slide takes: within the same family the one with
 * the same index, else the same type, else the first left (the order of the file). A placeholder with no
 * counterpart maps to nothing and keeps what it has.
 */
export function matchPlaceholders(
  shapes: readonly Shape[],
  layout: readonly Placeholder[],
): Map<number, Placeholder> {
  const free = layout.filter((p) => !isHeaderFooter(p.type));
  const out = new Map<number, Placeholder>();
  for (const s of shapes) {
    if (s.kind !== 'placeholder' || !s.ph) continue;
    const fam = free.filter((p) => family(p.type) === family(s.ph!.type));
    const pick =
      fam.find((p) => p.idx === s.ph!.idx && p.type === s.ph!.type) ??
      fam.find((p) => p.idx === s.ph!.idx) ??
      fam.find((p) => p.type === s.ph!.type) ??
      fam[0];
    if (!pick) continue;
    out.set(s.id, pick);
    free.splice(free.indexOf(pick), 1);
  }
  return out;
}

/**
 * The slide moved to another layout: its placeholders take the match they have in the new layout (so
 * they inherit its position and format), and the placeholders of the layout nothing matched are added
 * empty. Every shape the slide had stays.
 */
export function changeLayout(deck: Deck, slideId: string, layoutId: string): Deck {
  const target = layoutOf(deck, layoutId);
  if (!target) return deck;
  return mapSlide(deck, slideId, (slide) => {
    if (slide.layoutId === layoutId) return slide;
    const matches = matchPlaceholders(slide.shapes, target.layout.placeholders);
    const used = new Set(matches.values());
    const shapes: Shape[] = slide.shapes.map((s) => {
      const p = matches.get(s.id);
      if (!p) return s;
      return {
        ...s,
        ph: { ...(p.type ? { type: p.type } : {}), ...(p.idx !== undefined ? { idx: p.idx } : {}) },
        derived: derivedOf(p),
      };
    });
    for (const p of target.layout.placeholders)
      if (!used.has(p) && !isHeaderFooter(p.type)) shapes.push(emptyPlaceholder(p));
    return { ...slide, layoutId, shapes };
  });
}

const RUN_MARKS = ['bold', 'italic', 'underline', 'strike', 'color', 'size', 'font'] as const;

const cleanRun = (r: Run): Run => {
  if (r.break || r.field) return r;
  const out = { ...r };
  for (const k of RUN_MARKS) delete out[k];
  return out;
};

const cleanParagraph = (p: Paragraph): Paragraph => {
  const { align: _a, bullet: _b, marL: _m, indent: _i, ...rest } = p;
  void [_a, _b, _m, _i];
  return { ...rest, runs: p.runs.map(cleanRun) };
};

/**
 * The slide with its placeholders back as their layout has them (the same as the engine does with
 * slide.reset): own position, fill, outline, body settings and the formatting of paragraphs and runs
 * are dropped; text and the other shapes stay. The flag asks the engine for the same on the file.
 */
export function resetSlide(deck: Deck, slideId: string): Deck {
  return mapSlide(deck, slideId, (slide) => {
    const found = layoutOf(deck, slide.layoutId);
    const matches = matchPlaceholders(slide.shapes, found?.layout.placeholders ?? []);
    const shapes = slide.shapes.map((s) => {
      const p = matches.get(s.id);
      if (!p) return s;
      const { xfrm: _x, fill: _f, line: _l, ...rest } = s;
      void [_x, _f, _l];
      const out: Shape = { ...rest, derived: derivedOf(p) };
      if (s.text) {
        const { autofit: _af, anchor: _an, wrap: _w, ...text } = s.text;
        void [_af, _an, _w];
        out.text = { ...text, paragraphs: s.text.paragraphs.map(cleanParagraph) };
      }
      return out;
    });
    return { ...slide, shapes, reset: true };
  });
}

/** The `reset` flag taken off every slide (after the save that carried it); the deck itself when none has it. */
export function clearResets(deck: Deck): Deck {
  if (!deck.slides.some((s) => s.reset)) return deck;
  return {
    ...deck,
    slides: deck.slides.map((s) => {
      if (!s.reset) return s;
      const { reset: _r, ...rest } = s;
      void _r;
      return rest;
    }),
  };
}

/** The slides with ids `ids` hidden (or shown again when all of them are hidden). */
export function toggleHidden(deck: Deck, ids: readonly string[]): Deck {
  const chosen = deck.slides.filter((s) => ids.includes(s.id));
  if (chosen.length === 0) return deck;
  const hide = !chosen.every((s) => s.hidden);
  return {
    ...deck,
    slides: deck.slides.map((s) => {
      if (!ids.includes(s.id) || !!s.hidden === hide) return s;
      if (hide) return { ...s, hidden: true };
      const { hidden: _h, ...rest } = s;
      void _h;
      return rest;
    }),
  };
}

/** The slides `ids` moved, as a block in their own order, to stand before slide `before` (the end for null). */
export function moveSlidesBefore(deck: Deck, ids: readonly string[], before: string | null): Deck {
  const picked = deck.slides.filter((s) => ids.includes(s.id));
  if (picked.length === 0 || (before !== null && ids.includes(before))) return deck;
  const rest = deck.slides.filter((s) => !ids.includes(s.id));
  const at = before === null ? rest.length : rest.findIndex((s) => s.id === before);
  if (at < 0) return deck;
  const slides = [...rest.slice(0, at), ...picked, ...rest.slice(at)];
  return slides.every((s, i) => s === deck.slides[i]) ? deck : { ...deck, slides };
}
