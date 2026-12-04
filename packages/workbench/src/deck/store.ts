// The state of one deck tab: the model is the source of truth, every change is a command on the undo
// stack, and gestures (a drag, a resize) draw a preview that only becomes a command when they end.
// The store is created per tab, so nothing outlives it (no stale state after a vault switch).
import { createStore, type StoreApi } from 'zustand/vanilla';
import { CommandStack, snapshotCommand, type Command } from './history';
import type { Guide } from './geometry';
import { adoptIds, slideIndex, type Deck, type IdMap } from './model';

export interface DeckState {
  deck: Deck;
  /** The model as confirmed by the last edit, load or undo: what a save sends (never a preview). */
  committed: Deck;
  /** Id of the slide on the stage. */
  slideId: string;
  /** Selected shapes of that slide (ids). */
  selection: number[];
  /** The shape whose text is being edited in place. */
  editing: number | null;
  /** Counts the starts of text editing: the editor's identity, which an id renumbering keeps. */
  editSerial: number;
  /** Bumped by every change of the model that must be saved (not by loads or id adoption). */
  revision: number;
  canUndo: boolean;
  canRedo: boolean;
  undoLabel: string;
  redoLabel: string;
  /** Alignment guides of the gesture in progress. */
  guides: Guide[];
}

export interface DeckStore {
  store: StoreApi<DeckState>;
  /** Replaces the whole deck (open, reload from disk): the history starts over. */
  load(deck: Deck): void;
  /** Records a command and applies it. */
  execute(cmd: Command<Deck>): void;
  /** Applies `fn` to the deck as one command (nothing recorded when it changes nothing). */
  edit(
    label: string,
    fn: (d: Deck) => Deck,
    opts?: {
      mergeKey?: string;
      select?: number[];
      /** The slide to show after the change (default: the current one). */
      slideId?: string;
      /** The slide to show when the change is undone (default: the current one). */
      undoFocus?: string;
      keepEditing?: boolean;
    },
  ): void;
  /** Shows a deck while a gesture is in progress, without recording anything. */
  preview(deck: Deck, guides?: Guide[]): void;
  /** Ends a gesture that previewed from `base`: records base to the current deck as one step. */
  commit(label: string, base: Deck, opts?: { mergeKey?: string }): void;
  /** Ends a gesture without a change: back to the confirmed model. */
  cancel(): void;
  undo(): void;
  redo(): void;
  select(ids: number[]): void;
  setSlide(id: string): void;
  setEditing(id: number | null): void;
  /** Adopts the ids and relationship ids the core assigned at a save (model, history, selection). */
  adopt(map: IdMap): void;
}

const mergeEq = <T>(a: T[], b: T[]): boolean =>
  a.length === b.length && a.every((x, i) => x === b[i]);

/** A slide to show and a selection that exist in `deck`, as close as possible to the wanted ones. */
function settle(
  deck: Deck,
  slideId: string,
  selection: number[],
  fallbackIndex: number,
): { slideId: string; selection: number[] } {
  let i = slideIndex(deck, slideId);
  if (i < 0) i = Math.min(Math.max(fallbackIndex, 0), deck.slides.length - 1);
  const slide = deck.slides[i];
  if (!slide) return { slideId: '', selection: [] };
  const ids = new Set(slide.shapes.map((s) => s.id));
  const kept = selection.filter((id) => ids.has(id));
  return {
    slideId: slide.id,
    selection: slide.id === slideId && mergeEq(kept, selection) ? selection : kept,
  };
}

export function createDeckStore(initial: Deck, now: () => number = Date.now): DeckStore {
  const stack = new CommandStack<Deck>(now);
  const store = createStore<DeckState>(() => ({
    deck: initial,
    committed: initial,
    slideId: initial.slides[0]?.id ?? '',
    selection: [],
    editing: null,
    editSerial: 0,
    revision: 0,
    canUndo: false,
    canRedo: false,
    undoLabel: '',
    redoLabel: '',
    guides: [],
  }));
  const flags = (): Pick<DeckState, 'canUndo' | 'canRedo' | 'undoLabel' | 'redoLabel'> => ({
    canUndo: stack.canUndo,
    canRedo: stack.canRedo,
    undoLabel: stack.undoLabel,
    redoLabel: stack.redoLabel,
  });

  const moved = (deck: Deck, focus?: string): Partial<DeckState> => {
    const s = store.getState();
    const want = focus && slideIndex(deck, focus) >= 0 ? focus : s.slideId;
    const at = settle(
      deck,
      want,
      want === s.slideId ? s.selection : [],
      slideIndex(s.deck, s.slideId),
    );
    return {
      deck,
      committed: deck,
      ...at,
      editing: null,
      guides: [],
      revision: s.revision + 1,
      ...flags(),
    };
  };

  // A gesture draws on a preview; the ids a save assigns meanwhile wait for its end, so that the
  // gesture's base, its frames and the history all speak the same ids when it commits.
  let gesturing = false;
  const pending: IdMap[] = [];
  const applyAdopt = (map: IdMap): void => {
    if (map.slides.size === 0) return;
    const fn = (d: Deck): Deck => adoptIds(d, map);
    stack.remap(fn);
    const s = store.getState();
    const slide = map.slides.get(s.slideId);
    store.setState({
      deck: fn(s.deck),
      committed: fn(s.committed),
      slideId: slide?.id ?? s.slideId,
      selection: s.selection.map((id) => slide?.shapes.get(id)?.id ?? id),
      editing: s.editing === null ? null : (slide?.shapes.get(s.editing)?.id ?? s.editing),
    });
  };
  const endGesture = (): void => {
    gesturing = false;
    for (const m of pending.splice(0)) applyAdopt(m);
  };

  const api: DeckStore = {
    store,
    load(deck) {
      stack.clear();
      const s = store.getState();
      const at = settle(deck, s.slideId, [], slideIndex(s.deck, s.slideId));
      gesturing = false;
      pending.length = 0;
      store.setState({ deck, committed: deck, ...at, editing: null, guides: [], ...flags() });
    },
    execute(cmd) {
      const next = stack.execute(cmd, store.getState().deck);
      store.setState(moved(next, cmd.focus));
    },
    edit(label, fn, opts = {}) {
      const before = store.getState().deck;
      const after = fn(before);
      if (after === before) return;
      const current = store.getState().slideId;
      const show = opts.slideId ?? current;
      const next = stack.execute(
        snapshotCommand(label, before, after, {
          mergeKey: opts.mergeKey,
          focus: opts.undoFocus ?? current,
        }),
        before,
      );
      const editing = store.getState().editing;
      store.setState({
        ...moved(next, show),
        ...(opts.select ? { selection: opts.select } : {}),
        ...(opts.keepEditing ? { editing } : {}),
      });
    },
    preview(deck, guides = []) {
      gesturing = true;
      store.setState({ deck, guides });
    },
    cancel() {
      store.setState({ deck: store.getState().committed, guides: [] });
      endGesture();
    },
    commit(label, base, opts = {}) {
      const after = store.getState().deck;
      if (after === base) {
        store.setState({ guides: [] });
        endGesture();
        return;
      }
      const focus = store.getState().slideId;
      const next = stack.execute(snapshotCommand(label, base, after, { ...opts, focus }), base);
      store.setState(moved(next, focus));
      endGesture();
    },
    undo() {
      const r = stack.undo(store.getState().deck);
      if (r) store.setState(moved(r.state, r.cmd.focus));
    },
    redo() {
      const r = stack.redo(store.getState().deck);
      if (r) store.setState(moved(r.state, r.cmd.focus));
    },
    select(ids) {
      const s = store.getState();
      if (mergeEq(ids, s.selection) && s.editing === null) return;
      store.setState({ selection: ids, editing: null });
    },
    setSlide(id) {
      const s = store.getState();
      if (id === s.slideId || slideIndex(s.deck, id) < 0) return;
      store.setState({ slideId: id, selection: [], editing: null, guides: [] });
    },
    setEditing(id) {
      const s = store.getState();
      store.setState({ editing: id, ...(id !== null ? { editSerial: s.editSerial + 1 } : {}) });
    },
    adopt(map) {
      if (gesturing) pending.push(map);
      else applyAdopt(map);
    },
  };
  return api;
}
