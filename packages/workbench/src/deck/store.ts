// The state of one deck tab: the model is the source of truth, every change is a command on the undo
// stack, and gestures (a drag, a resize) draw a preview that only becomes a command when they end.
// The store is created per tab, so nothing outlives it (no stale state after a vault switch).
import { createStore, type StoreApi } from 'zustand/vanilla';
import { CommandStack, snapshotCommand, type Command } from './history';
import type { Guide } from './geometry';
import type { CellRange } from './tableOps';
import type { TextRange } from './text';
import { adoptIds, slideIndex, type Deck, type IdMap } from './model';
import { adoptSchema } from './schema';
import { clearResets } from './slideOps';

export interface DeckState {
  deck: Deck;
  /** The model as confirmed by the last edit, load or undo: what a save sends (never a preview). */
  committed: Deck;
  /** Id of the slide on the stage. */
  slideId: string;
  /** Selected shapes of that slide (ids). */
  selection: number[];
  /** The shape whose text is being edited in place (a table, when `editCell` names the cell). */
  editing: number | null;
  /** The cell of the table `editing` whose text is being edited in place. */
  editCell: { r: number; c: number } | null;
  /** The selected picture shows its crop handles instead of the resize ones. */
  cropping: boolean;
  /** The comment (its thread) the comments pane and the pin on the slide have in front. */
  activeComment: string | null;
  /** Counts the starts of text editing: the editor's identity, which an id renumbering keeps. */
  editSerial: number;
  /** Bumped by every change of the model that must be saved (not by loads or id adoption). */
  revision: number;
  canUndo: boolean;
  canRedo: boolean;
  undoLabel: string;
  redoLabel: string;
  /** The merge key of the last step: a step with none stands on its own. */
  undoMergeKey: string;
  /** Alignment guides of the gesture in progress. */
  guides: Guide[];
  /** The side pane in front: the format pane, the selection pane, the comments, the design, or none. */
  pane: 'none' | 'format' | 'selection' | 'comments' | 'design' | 'styles';
  /** The main view: the slide on its stage, the grid of slides (sequence), or the master and layouts (schema). */
  view: 'normal' | 'sorter' | 'master';
  /** What is selected in the text being edited (offsets of its plain text); null outside editing. */
  textRange: TextRange;
  /** The slides picked in the thumbnails or the sequence view (the current one is among them). */
  slideSel: string[];
  /** The cells picked in the table that is the selection. */
  cells: { shapeId: number; range: CellRange } | null;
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
  /** Starts editing the text of a cell of a table in place (null ends it). */
  setEditingCell(cell: { shapeId: number; r: number; c: number } | null): void;
  setCropping(on: boolean): void;
  setActiveComment(id: string | null): void;
  setPane(pane: DeckState['pane']): void;
  setView(view: DeckState['view']): void;
  setTextRange(range: TextRange): void;
  /** Picks slides (the first of the list becomes the current one when it is not among them already). */
  selectSlides(ids: string[]): void;
  selectCells(cells: DeckState['cells']): void;
  /**
   * Adopts the ids and relationship ids the core assigned at a save (model, history, selection) and, when the
   * deck read back is given, what the core resolved of the masters and layouts (the model, not the history).
   */
  adopt(map: IdMap, saved?: Deck): void;
  /** Takes the write-only "reset" flag off the slides after the save that carried it (no history step). */
  clearResets(): void;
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

/** The picked slides that still exist; the current one when none is left. */
function keepSlides(deck: Deck, picked: string[], current: string): string[] {
  const alive = picked.filter((id) => slideIndex(deck, id) >= 0);
  return alive.length > 0 && alive.includes(current) ? alive : current ? [current] : [];
}

export function createDeckStore(initial: Deck, now: () => number = Date.now): DeckStore {
  const stack = new CommandStack<Deck>(now);
  const store = createStore<DeckState>(() => ({
    deck: initial,
    committed: initial,
    slideId: initial.slides[0]?.id ?? '',
    selection: [],
    editing: null,
    editCell: null,
    cropping: false,
    activeComment: null,
    editSerial: 0,
    revision: 0,
    canUndo: false,
    canRedo: false,
    undoLabel: '',
    redoLabel: '',
    undoMergeKey: '',
    guides: [],
    pane: 'none',
    view: 'normal',
    textRange: null,
    slideSel: initial.slides[0] ? [initial.slides[0].id] : [],
    cells: null,
  }));
  const flags = (): Pick<
    DeckState,
    'canUndo' | 'canRedo' | 'undoLabel' | 'redoLabel' | 'undoMergeKey'
  > => ({
    canUndo: stack.canUndo,
    canRedo: stack.canRedo,
    undoLabel: stack.undoLabel,
    redoLabel: stack.redoLabel,
    undoMergeKey: stack.undoMergeKey,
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
      editCell: null,
      cropping: s.cropping && at.selection.length === 1 && at.slideId === s.slideId,
      guides: [],
      textRange: null,
      slideSel: keepSlides(deck, s.slideSel, at.slideId),
      cells: s.cells && at.selection.includes(s.cells.shapeId) ? s.cells : null,
      revision: s.revision + 1,
      ...flags(),
    };
  };

  // A gesture draws on a preview; the ids a save assigns meanwhile wait for its end, so that the
  // gesture's base, its frames and the history all speak the same ids when it commits.
  let gesturing = false;
  const pending: { map: IdMap; saved: Deck | undefined }[] = [];
  const applyAdopt = (map: IdMap, saved?: Deck): void => {
    if (map.slides.size === 0 && map.layouts.size === 0 && map.trees.size === 0 && !saved) return;
    const fn = (d: Deck): Deck => adoptIds(d, map);
    // what the core resolved is the model's context only: a step of the history keeps its own
    const ctx = (d: Deck): Deck => (saved ? adoptSchema(fn(d), saved) : fn(d));
    stack.remap(fn);
    const s = store.getState();
    const slide = map.slides.get(s.slideId);
    store.setState({
      deck: ctx(s.deck),
      committed: ctx(s.committed),
      slideId: slide?.id ?? s.slideId,
      slideSel: s.slideSel.map((id) => map.slides.get(id)?.id ?? id),
      selection: s.selection.map((id) => slide?.shapes.get(id)?.id ?? id),
      editing: s.editing === null ? null : (slide?.shapes.get(s.editing)?.id ?? s.editing),
    });
  };
  const endGesture = (): void => {
    gesturing = false;
    for (const p of pending.splice(0)) applyAdopt(p.map, p.saved);
  };

  const api: DeckStore = {
    store,
    load(deck) {
      stack.clear();
      const s = store.getState();
      const at = settle(deck, s.slideId, [], slideIndex(s.deck, s.slideId));
      gesturing = false;
      pending.length = 0;
      store.setState({
        deck,
        committed: deck,
        ...at,
        editing: null,
        editCell: null,
        cropping: false,
        activeComment: null,
        guides: [],
        textRange: null,
        slideSel: at.slideId ? [at.slideId] : [],
        cells: null,
        ...flags(),
      });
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
        ...(opts.keepEditing
          ? { editing, editCell: store.getState().editCell, textRange: store.getState().textRange }
          : {}),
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
      store.setState({
        selection: ids,
        editing: null,
        editCell: null,
        cropping: false,
        textRange: null,
        cells: null,
      });
    },
    setSlide(id) {
      const s = store.getState();
      if (slideIndex(s.deck, id) < 0) return;
      if (id === s.slideId) {
        if (s.slideSel.length !== 1 || s.slideSel[0] !== id) store.setState({ slideSel: [id] });
        return;
      }
      store.setState({
        slideId: id,
        selection: [],
        editing: null,
        editCell: null,
        cropping: false,
        activeComment: null,
        guides: [],
        textRange: null,
        slideSel: [id],
        cells: null,
      });
    },
    setEditing(id) {
      const s = store.getState();
      store.setState({
        editing: id,
        editCell: null,
        textRange: null,
        ...(id !== null ? { editSerial: s.editSerial + 1 } : {}),
      });
    },
    setEditingCell(cell) {
      const s = store.getState();
      if (!cell) {
        if (s.editing !== null || s.editCell)
          store.setState({ editing: null, editCell: null, textRange: null });
        return;
      }
      store.setState({
        editing: cell.shapeId,
        editCell: { r: cell.r, c: cell.c },
        textRange: null,
        editSerial: s.editSerial + 1,
      });
    },
    setCropping(on) {
      if (store.getState().cropping !== on) store.setState({ cropping: on });
    },
    setActiveComment(id) {
      if (store.getState().activeComment !== id) store.setState({ activeComment: id });
    },
    setPane(pane) {
      if (store.getState().pane !== pane) store.setState({ pane });
    },
    setView(view) {
      if (store.getState().view !== view) store.setState({ view });
    },
    setTextRange(range) {
      const cur = store.getState().textRange;
      if (cur?.from === range?.from && cur?.to === range?.to) return;
      store.setState({ textRange: range });
    },
    selectSlides(ids) {
      const s = store.getState();
      const alive = ids.filter((id) => slideIndex(s.deck, id) >= 0);
      if (alive.length === 0) return;
      if (alive.includes(s.slideId)) {
        store.setState({ slideSel: alive });
        return;
      }
      store.setState({
        slideId: alive[0]!,
        slideSel: alive,
        selection: [],
        editing: null,
        editCell: null,
        cropping: false,
        guides: [],
        textRange: null,
        cells: null,
      });
    },
    selectCells(cells) {
      store.setState({ cells });
    },
    adopt(map, saved) {
      if (gesturing) pending.push({ map, saved });
      else applyAdopt(map, saved);
    },
    clearResets() {
      const s = store.getState();
      const deck = clearResets(s.deck);
      const committed = clearResets(s.committed);
      if (deck !== s.deck || committed !== s.committed) store.setState({ deck, committed });
    },
  };
  return api;
}
