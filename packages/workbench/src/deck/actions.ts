// What the toolbar, the thumbnails and the palette commands do to a deck: each is one undoable step
// on the tab's store. Nothing here touches the disk or the engine; saving follows the model's changes.
import i18next from 'i18next';
import { encodeBase64 } from '../util/base64';
import type { DeckStore } from './store';
import {
  addShape,
  canDuplicate,
  copyShape,
  deleteSlide,
  duplicateSlide,
  insertSlide,
  mapShapes,
  mapRuns,
  moveSlide,
  newPicture,
  newPresetShape,
  newSlide,
  newTextbox,
  removeShapes,
  reorder,
  resolveRun,
  levelOf,
  slideIndex,
  takesText,
  EMU_PX,
  type Deck,
  type Shape,
  type ZOrder,
} from './model';

/** Pictures the core can add to a file (model.md) and the size the bridge is asked to carry. */
const IMAGE_TYPES = ['image/png', 'image/jpeg', 'image/gif'];
const MAX_IMAGE = 20 << 20;

const sel = (ds: DeckStore) => {
  const s = ds.store.getState();
  return { ...s, slide: s.deck.slides.find((x) => x.id === s.slideId) };
};

const selectedShapes = (ds: DeckStore): Shape[] => {
  const { slide, selection } = sel(ds);
  return slide ? slide.shapes.filter((s) => selection.includes(s.id)) : [];
};

/** The first run of a shape's text, as it looks (inherited marks included). */
function firstStyle(deck: Deck, s: Shape) {
  const p = s.text?.paragraphs.find((x) => x.runs.some((r) => !r.break));
  return resolveRun(deck.theme, levelOf(s, p?.level ?? 0), p?.runs.find((r) => !r.break) ?? {});
}

export function deckActions(ds: DeckStore) {
  const edit = ds.edit.bind(ds);
  return {
    undo: () => ds.undo(),
    redo: () => ds.redo(),

    addSlide(layoutId?: string): void {
      const { deck, slide, slideId } = sel(ds);
      const lid = layoutId ?? slide?.layoutId ?? deck.masters[0]?.layouts[0]?.id;
      if (!lid) return;
      const ns = newSlide(deck, lid);
      edit('addSlide', (d) => insertSlide(d, ns, slideIndex(d, slideId) + 1), { slideId: ns.id });
    },

    duplicateSlide(): void {
      const { deck, slideId } = sel(ds);
      const r = duplicateSlide(deck, slideId);
      if (r) edit('duplicateSlide', () => r.deck, { slideId: r.slideId });
    },

    deleteSlide(): void {
      const { deck, slideId } = sel(ds);
      const i = slideIndex(deck, slideId);
      const next = deck.slides[i + 1]?.id ?? deck.slides[i - 1]?.id;
      edit('deleteSlide', (d) => deleteSlide(d, slideId), {
        ...(next ? { slideId: next } : {}),
        undoFocus: slideId,
      });
    },

    /** Moves the current slide by `by` places (or to an index with `moveSlideTo`). */
    moveSlide(by: number): void {
      const { deck, slideId } = sel(ds);
      const i = slideIndex(deck, slideId);
      edit('moveSlide', (d) => moveSlide(d, i, i + by), { slideId });
    },
    moveSlideTo(from: number, to: number): void {
      const { deck } = sel(ds);
      const id = deck.slides[from]?.id;
      if (id) edit('moveSlide', (d) => moveSlide(d, from, to), { slideId: id });
    },

    addTextbox(): void {
      const { deck, slideId } = sel(ds);
      const shape = newTextbox(deck);
      edit('addText', (d) => addShape(d, slideId, shape), { select: [shape.id] });
      ds.setEditing(shape.id);
    },

    addShape(geom: string): void {
      const { deck, slideId } = sel(ds);
      const shape = newPresetShape(deck, geom);
      edit('addShape', (d) => addShape(d, slideId, shape), { select: [shape.id] });
    },

    async addPicture(file: File): Promise<void> {
      if (!IMAGE_TYPES.includes(file.type)) throw new Error(i18next.t('office.deck.imageType'));
      if (file.size > MAX_IMAGE) throw new Error(i18next.t('office.deck.imageSize'));
      const bytes = new Uint8Array(await file.arrayBuffer());
      let ratio = 0;
      if (typeof createImageBitmap === 'function') {
        try {
          const bmp = await createImageBitmap(file);
          ratio = bmp.width / bmp.height;
          bmp.close();
        } catch {
          /* the core checks the picture at save; a default shape is drawn meanwhile */
        }
      }
      const { deck, slideId } = sel(ds);
      const shape = newPicture(
        deck,
        { contentType: file.type, data: encodeBase64(bytes) },
        ratio,
        file.name,
      );
      edit('addPicture', (d) => addShape(d, slideId, shape), { select: [shape.id] });
    },

    /** Copies the selection; returns how many shapes could not be copied (see canDuplicate). */
    duplicateShapes(): number {
      const { slideId } = sel(ds);
      const chosen = selectedShapes(ds);
      const copies = chosen.filter(canDuplicate).map((s) => copyShape(s, 20 * EMU_PX, 20 * EMU_PX));
      const skipped = chosen.filter((s) => s.kind !== 'placeholder' && !canDuplicate(s)).length;
      if (copies.length === 0) return skipped;
      edit('duplicate', (d) => copies.reduce((acc, c) => addShape(acc, slideId, c), d), {
        select: copies.map((c) => c.id),
      });
      return skipped;
    },

    deleteShapes(): void {
      const { slideId, selection } = sel(ds);
      if (selection.length === 0) return;
      edit('delete', (d) => removeShapes(d, slideId, selection), { select: [] });
    },

    zOrder(mode: ZOrder): void {
      const { slideId, selection } = sel(ds);
      if (selection.length > 0) edit('zorder', (d) => reorder(d, slideId, selection, mode));
    },

    setFill(hex: string): void {
      const { slideId, selection } = sel(ds);
      edit('fill', (d) =>
        mapShapes(d, slideId, selection, (s) =>
          s.kind === 'shape' || s.kind === 'textbox'
            ? { ...s, fill: { type: 'solid', color: { hex } } }
            : s,
        ),
      );
    },

    /** Bold or italic over the whole text of the selected shapes: off when the first has it on. */
    toggleMark(mark: 'bold' | 'italic'): void {
      const { deck, slideId } = sel(ds);
      const targets = selectedShapes(ds).filter((s) => takesText(s) && s.text);
      const first = targets[0];
      if (!first) return;
      const on = !firstStyle(deck, first)[mark];
      edit('mark', (d) =>
        mapShapes(
          d,
          slideId,
          targets.map((s) => s.id),
          (s) => (s.text ? { ...s, text: mapRuns(s.text, (r) => ({ ...r, [mark]: on })) } : s),
        ),
      );
    },

    bumpSize(delta: number): void {
      const { deck, slideId } = sel(ds);
      const targets = selectedShapes(ds).filter((s) => takesText(s) && s.text);
      if (targets.length === 0) return;
      edit(
        'size',
        (d) =>
          mapShapes(
            d,
            slideId,
            targets.map((s) => s.id),
            (s) =>
              s.text
                ? {
                    ...s,
                    text: mapRuns(s.text, (r, p) => {
                      const cur = resolveRun(deck.theme, levelOf(s, p.level ?? 0), r).size;
                      return { ...r, size: Math.min(20000, Math.max(600, cur + delta)) };
                    }),
                  }
                : s,
          ),
        { mergeKey: `size:${targets.map((s) => s.id).join(',')}` },
      );
    },
  };
}

export type DeckActions = ReturnType<typeof deckActions>;
