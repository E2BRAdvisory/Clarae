// The OfficeFind of a deck (ADR-0080): the shared FindBar asks, this searches the model (find.ts), walks the
// matches (it shows the slide and selects the shape, or the table, that holds the current one) and
// replaces through the action, one undoable step.
import type { FindQuery, FindResult, OfficeFind } from '../office/types';
import type { DeckActions } from './actions';
import { findMatches, type Match } from './find';
import { slideIndex, type Shape } from './model';
import type { DeckStore } from './store';

/** The id, among the shapes of the slide itself, of the shape that holds `id` (a group's child → the group). */
function topLevel(shapes: Shape[], id: number): number | undefined {
  const has = (s: Shape): boolean => s.id === id || (s.children ?? []).some(has);
  return shapes.find(has)?.id;
}

export function createDeckFind(ds: DeckStore, actions: DeckActions): OfficeFind {
  let query: FindQuery | null = null;
  let found: Match[] = [];
  let current = -1;

  const show = (i: number): void => {
    const m = found[i];
    if (!m) return;
    current = i;
    ds.setSlide(m.slideId);
    if (m.target.t === 'para') {
      const slide = ds.store.getState().deck.slides.find((s) => s.id === m.slideId);
      const id = slide ? topLevel(slide.shapes, m.target.shapeId) : undefined;
      if (id !== undefined) ds.select([id]);
    } else ds.select([]);
  };

  const run = (q: FindQuery): FindResult => {
    found = findMatches(ds.store.getState().deck, q);
    query = q;
    current = -1;
    return { count: found.length, current };
  };

  const step = (by: 1 | -1): FindResult | void => {
    if (!query || found.length === 0) return;
    let i: number;
    if (current >= 0) i = (current + by + found.length) % found.length;
    else {
      const deck = ds.store.getState().deck;
      const at = slideIndex(deck, ds.store.getState().slideId);
      const first = found.findIndex((m) => slideIndex(deck, m.slideId) >= at);
      i = by === 1 ? (first < 0 ? 0 : first) : first <= 0 ? found.length - 1 : first - 1;
    }
    show(i);
    return { count: found.length, current };
  };

  return {
    search: (q) => Promise.resolve().then(() => run(q)),
    next: () => step(1),
    prev: () => step(-1),
    replace: (replacement, all) =>
      Promise.resolve().then(() => {
        if (!query) return 0;
        const only = all ? undefined : found[current >= 0 ? current : 0];
        if (!all && !only) return 0;
        const n = actions.replace(query, replacement, only);
        run(query);
        return n;
      }),
  };
}
