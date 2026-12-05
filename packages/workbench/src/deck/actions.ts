// What the toolbar, the panes, the thumbnails and the palette commands do to a deck: each is one undoable
// step on the tab's store. Nothing here touches the disk or the engine; saving follows the model's changes.
// The text actions work on the text being edited in place (over the range selected in it) or, when no text
// is being edited, on the whole text of the selected shapes.
import i18next from 'i18next';
import { ensureAuthor } from '../office/author';
import { dialog } from '../ui/dialogs';
import { encodeBase64 } from '../util/base64';
import {
  alignShapes,
  distributeShapes,
  flipShapes,
  groupShapes,
  mapShapeList,
  setFrame as frameOf,
  ungroupShapes,
  type AlignMode,
  type DistributeAxis,
} from './arrange';
import {
  copyShapes as clipShapes,
  copySlides as clipSlides,
  getClip,
  shapesToPaste,
  slidesToPaste,
} from './clipboard';
import {
  addComment,
  anchorForSelection,
  deleteComment,
  newComment,
  reanchor,
  toggleDone,
} from './comments';
import { replaceMatches, type Match } from './find';
import type { MediaCache } from './media';
import type { FindQuery } from '../office/types';
import {
  addShape,
  canDuplicate,
  copyShape,
  deleteSlide,
  duplicateSlide,
  insertSlide,
  mapShapes,
  mapSlide,
  moveSlide,
  newChartShape,
  newMediaShape,
  newPicture,
  newPresetShape,
  newSlide,
  newTextbox,
  removeShapes,
  reorder,
  slideIndex,
  takesText,
  tempShapeId,
  levelOf,
  resolveRun,
  EMU_PX,
  type Bullet,
  type Fill,
  type Line,
  type MediaPlayback,
  type Paragraph,
  type Shape,
  type Spacing,
  type TextBody,
  type ZOrder,
} from './model';
import {
  MAX_MEDIA_PER_DECK,
  MAX_MEDIA_PER_SLIDE,
  isMedia,
  readMediaFile,
  type MediaKind,
} from './mediaOps';
import {
  MAX_CHARTS_PER_SLIDE,
  isChart,
  patchChart,
  sampleTable,
  type ChartPatch,
} from './chartOps';
import { applyAdjust } from './presets';
import { changeLayout, moveSlidesBefore, resetSlide, toggleHidden } from './slideOps';
import type { DeckStore } from './store';
import {
  mergeRange,
  newTable,
  normalizeRange,
  setBorders,
  setCellFill,
  setCellText,
  splitCell,
  insertColumn,
  insertRow,
  deleteColumn,
  deleteRow,
  type BorderMode,
} from './tableOps';
import {
  BULLET_CHAR,
  BULLET_NUMBER,
  hasBullet,
  patchParagraph,
  patchParagraphs,
  patchRuns,
  shiftLevel,
  snapshot,
  withBullet,
  mapRunsIn,
  type RunPatch,
  type TextRange,
  type TextSnapshot,
} from './text';

/** Pictures the core can add to a file (model.md) and the size the bridge is asked to carry. */
const IMAGE_TYPES = ['image/png', 'image/jpeg', 'image/gif'];
const MAX_IMAGE = 20 << 20;

const ALIGN_OUT = { left: 'l', center: 'ctr', right: 'r', justify: 'just' } as const;
export type Align = keyof typeof ALIGN_OUT;

/** A line with some of its values set; null takes a value off. */
export type LinePatch = { [K in keyof Line]?: Line[K] | null };

const sel = (ds: DeckStore) => {
  const s = ds.store.getState();
  return { ...s, slide: s.deck.slides.find((x) => x.id === s.slideId) };
};

const selectedShapes = (ds: DeckStore): Shape[] => {
  const { slide, selection } = sel(ds);
  return slide ? slide.shapes.filter((s) => selection.includes(s.id)) : [];
};

/** The cell of a table being typed in, as a text box that holds only its text (the model of every text action). */
function cellTarget(ds: DeckStore): { shapeId: number; r: number; c: number; shape: Shape } | null {
  const { slide, editing, editCell } = sel(ds);
  if (editing === null || !editCell) return null;
  const table = slide?.shapes.find((x) => x.id === editing);
  const cell = table?.table?.rows[editCell.r]?.cells[editCell.c];
  if (!table || !cell) return null;
  return {
    shapeId: table.id,
    r: editCell.r,
    c: editCell.c,
    shape: { id: table.id, kind: 'textbox', text: cell.text },
  };
}

/** The shapes the text actions reach: the one being edited, else the selected ones that take text. */
function textTargets(ds: DeckStore): Shape[] {
  const cell = cellTarget(ds);
  if (cell) return [cell.shape];
  const { slide, editing } = sel(ds);
  if (editing !== null) {
    const s = slide?.shapes.find((x) => x.id === editing);
    return s?.text ? [s] : [];
  }
  return selectedShapes(ds).filter((s) => takesText(s) && s.text);
}

const textRange = (ds: DeckStore): TextRange => {
  const { editing, textRange: r } = ds.store.getState();
  return editing !== null ? r : null;
};

const applyLine = (line: Line | undefined, patch: LinePatch): Line => {
  const out: Record<string, unknown> = { ...(line ?? {}) };
  for (const [k, v] of Object.entries(patch)) {
    if (v === null) delete out[k];
    else if (v !== undefined) out[k] = v;
  }
  return out;
};

const IS_PAINTED = (s: Shape): boolean => s.kind === 'shape' || s.kind === 'textbox';

export function deckActions(ds: DeckStore, media?: MediaCache) {
  // a shape that leaves the slide hands its comments a point to stay at (the core refuses an anchor on nothing)
  const edit: DeckStore['edit'] = (label, fn, opts) =>
    ds.edit(label, (d) => reanchor(d, fn(d)), opts);
  const ids = (list: Shape[]): number[] => list.map((s) => s.id);

  /** Runs `fn` over the shapes of the slide in front as one undoable step. */
  const onShapes = (
    label: string,
    which: number[],
    fn: (s: Shape) => Shape,
    opts: { mergeKey?: string; keepEditing?: boolean } = {},
  ): void => {
    const { slideId } = sel(ds);
    edit(label, (d) => mapShapes(d, slideId, which, fn), opts);
  };

  const formatText = (
    label: string,
    fn: (s: Shape, range: TextRange) => Shape,
    mergeKey?: string,
  ): void => {
    const cell = cellTarget(ds);
    if (cell) {
      const body = cell.shape.text as TextBody;
      onShapes(
        label,
        [cell.shapeId],
        (s) => {
          const out = fn(cell.shape, textRange(ds)).text;
          return out && out !== body && s.table
            ? { ...s, table: setCellText(s.table, cell.r, cell.c, out) }
            : s;
        },
        {
          keepEditing: true,
          ...(mergeKey ? { mergeKey: `${mergeKey}:${cell.shapeId}:${cell.r}:${cell.c}` } : {}),
        },
      );
      return;
    }
    const targets = textTargets(ds);
    if (targets.length === 0) return;
    const range = textRange(ds);
    const editing = ds.store.getState().editing !== null;
    onShapes(label, ids(targets), (s) => fn(s, range), {
      keepEditing: editing,
      ...(mergeKey ? { mergeKey: `${mergeKey}:${ids(targets).join(',')}` } : {}),
    });
  };

  /** How the text under the toolbar looks: the first target at the range (null for nothing to format). */
  const textState = (): TextSnapshot | null => {
    const first = textTargets(ds)[0];
    return first ? snapshot(ds.store.getState().deck, first, textRange(ds)) : null;
  };

  const act = {
    undo: () => ds.undo(),
    redo: () => ds.redo(),

    // ---- slides --------------------------------------------------------------------------------------

    addSlide(layoutId?: string): void {
      const { deck, slide, slideId } = sel(ds);
      const lid = layoutId ?? slide?.layoutId ?? deck.masters[0]?.layouts[0]?.id;
      if (!lid) return;
      const ns = newSlide(deck, lid);
      edit('addSlide', (d) => insertSlide(d, ns, slideIndex(d, slideId) + 1), { slideId: ns.id });
    },

    /** Duplicates the picked slides (each right after its original). */
    duplicateSlide(): void {
      const { deck, slideId, slideSel } = sel(ds);
      const picked = deck.slides.filter((s) => slideSel.includes(s.id));
      if (picked.length <= 1) {
        const r = duplicateSlide(deck, slideId);
        if (r) edit('duplicateSlide', () => r.deck, { slideId: r.slideId });
        return;
      }
      edit('duplicateSlide', (d) => {
        let out = d;
        for (const s of picked) out = duplicateSlide(out, s.id)?.deck ?? out;
        return out;
      });
    },

    /** Deletes the picked slides; the deck keeps one at least. */
    deleteSlide(): void {
      const { deck, slideId, slideSel } = sel(ds);
      const gone = slideSel.length > 0 ? slideSel : [slideId];
      if (gone.length >= deck.slides.length) return;
      const i = slideIndex(deck, slideId);
      const next =
        deck.slides.slice(i + 1).find((s) => !gone.includes(s.id))?.id ??
        deck.slides
          .slice(0, i)
          .reverse()
          .find((s) => !gone.includes(s.id))?.id;
      edit('deleteSlide', (d) => gone.reduce((acc, id) => deleteSlide(acc, id), d), {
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
    /** The picked slides as a block before slide `before` (the end for null): the sequence view's drag. */
    moveSlidesBefore(slideIds: string[], before: string | null): void {
      edit('moveSlide', (d) => moveSlidesBefore(d, slideIds, before));
    },

    /** Hides the picked slides from the presentation, or shows them again. */
    toggleHidden(): void {
      const { slideId, slideSel } = sel(ds);
      edit('hideSlide', (d) => toggleHidden(d, slideSel.length > 0 ? slideSel : [slideId]));
    },

    /** The slide in front on another layout: its placeholders follow it, and the layout's empty ones are added. */
    changeLayout(layoutId: string): void {
      const { slideId } = sel(ds);
      edit('layout', (d) => changeLayout(d, slideId, layoutId));
    },

    /** The placeholders of the slide in front as their layout has them. */
    resetSlide(): void {
      const { slideId } = sel(ds);
      edit('resetSlide', (d) => resetSlide(d, slideId));
    },

    /** The background of the slide in front: null inherits the layout's. */
    setBackground(fill: Fill | null): void {
      const { slideId } = sel(ds);
      edit('background', (d) =>
        mapSlide(d, slideId, (s) => {
          if (fill === null) {
            if (!s.background) return s;
            const { background: _b, ...rest } = s;
            void _b;
            return rest;
          }
          return { ...s, background: fill };
        }),
      );
    },

    // ---- insert -------------------------------------------------------------------------------------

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

    addTable(rows = 3, cols = 3): void {
      const { deck, slideId } = sel(ds);
      const cx = Math.round(deck.slideW * 0.7);
      const cy = Math.round(deck.slideH * 0.1 * rows);
      const shape: Shape = {
        id: tempShapeId(),
        kind: 'table',
        xfrm: {
          x: Math.round((deck.slideW - cx) / 2),
          y: Math.round((deck.slideH - cy) / 2),
          cx,
          cy,
        },
        table: newTable(rows, cols, cx, cy),
      };
      edit('addTable', (d) => addShape(d, slideId, shape), { select: [shape.id] });
    },

    async addPicture(file: File): Promise<void> {
      const { media: m, ratio } = await readPicture(file);
      const { deck, slideId } = sel(ds);
      const shape = newPicture(deck, m, ratio, file.name);
      edit('addPicture', (d) => addShape(d, slideId, shape), { select: [shape.id] });
    },

    /**
     * A video or a sound from a file the user picked, embedded in the slide in front (ADR-0086): it is a shape
     * with its bytes in `media.new`, which the core writes at the next save. Rejects with the reason (translated)
     * when the file cannot be embedded.
     */
    async addMedia(kind: MediaKind, file: File): Promise<void> {
      const { deck, slideId } = sel(ds);
      const inSlide = deck.slides.find((s) => s.id === slideId)?.shapes.filter(isMedia).length ?? 0;
      const inDeck = deck.slides.reduce((n, s) => n + s.shapes.filter(isMedia).length, 0);
      if (inSlide >= MAX_MEDIA_PER_SLIDE || inDeck >= MAX_MEDIA_PER_DECK)
        throw new Error(i18next.t('office.deck.media.errLimit'));
      const { media: m, ratio } = await readMediaFile(kind, file);
      const now = sel(ds);
      const shape = newMediaShape(now.deck, m, ratio);
      edit('addMedia', (d) => addShape(d, now.slideId, shape), { select: [shape.id] });
    },

    /** A chart of `kind` with sample data in the middle of the slide in front (ADR-0081), selected. */
    addChart(kind = 'column'): void {
      const { deck, slide, slideId } = sel(ds);
      if (!slide || slide.shapes.filter(isChart).length >= MAX_CHARTS_PER_SLIDE) return;
      const shape = newChartShape(deck, kind, sampleTable(kind));
      edit('addChart', (d) => addShape(d, slideId, shape), { select: [shape.id] });
    },

    /** The selected chart's kind, titles, legend or data table (the pane's edits; the same key folds typing). */
    setChart(patch: ChartPatch, mergeKey?: string): void {
      const only = selectedShapes(ds).filter(isChart);
      if (only.length !== 1) return;
      onShapes(
        'chart',
        ids(only),
        (s) => (s.chart ? { ...s, chart: patchChart(s.chart, patch) } : s),
        mergeKey ? { mergeKey: `${mergeKey}:${only[0]!.id}` } : {},
      );
    },

    /** The playback options of the selected video or sound (start, repeat, volume, mute). */
    setPlayback(patch: Partial<MediaPlayback>, mergeKey?: string): void {
      const only = selectedShapes(ds).filter(isMedia);
      if (only.length === 0) return;
      onShapes(
        'mediaPlayback',
        ids(only),
        (s) =>
          s.media
            ? { ...s, media: { ...s.media, playback: { ...s.media.playback, ...patch } } }
            : s,
        mergeKey ? { mergeKey: `${mergeKey}:${ids(only).join(',')}` } : {},
      );
    },

    /** The image of the selected picture replaced by another, keeping its frame, crop and effects. */
    async changePicture(file: File): Promise<void> {
      const { media: m } = await readPicture(file);
      const only = selectedShapes(ds).find((s) => s.kind === 'picture' && s.picture);
      if (!only) return;
      onShapes('changePicture', [only.id], (s) =>
        s.picture ? { ...s, picture: { ...s.picture, media: m } } : s,
      );
    },

    /** The crop of the selected picture, in thousandths of a percent of each side (all zero takes it off). */
    setCrop(crop: { l: number; t: number; r: number; b: number }, mergeKey?: string): void {
      const only = selectedShapes(ds).filter((s) => s.kind === 'picture' && s.picture);
      if (only.length === 0) return;
      const c = {
        l: clampCrop(crop.l),
        t: clampCrop(crop.t),
        r: clampCrop(crop.r),
        b: clampCrop(crop.b),
      };
      // the sides leave something of the picture
      if (c.l + c.r >= 100000 || c.t + c.b >= 100000) return;
      const none = c.l === 0 && c.t === 0 && c.r === 0 && c.b === 0;
      onShapes(
        'crop',
        ids(only),
        (s) => {
          if (!s.picture) return s;
          const { crop: _old, ...pic } = s.picture;
          void _old;
          return { ...s, picture: none ? pic : { ...pic, crop: c } };
        },
        mergeKey ? { mergeKey } : {},
      );
    },

    // ---- the selection ------------------------------------------------------------------------------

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

    /** A shape moved to a place in the z-order (0 is the back): the selection pane's drag and arrows. */
    moveShapeTo(id: number, index: number): void {
      const { slideId } = sel(ds);
      edit('zorder', (d) =>
        mapShapeList(d, slideId, (list) => {
          const from = list.findIndex((s) => s.id === id);
          if (from < 0) return list;
          const to = Math.min(Math.max(index, 0), list.length - 1);
          if (from === to) return list;
          const out = list.slice();
          const [m] = out.splice(from, 1);
          out.splice(to, 0, m!);
          return out;
        }),
      );
    },

    renameShape(id: number, name: string): void {
      const trimmed = name.trim();
      onShapes('rename', [id], (s) => {
        if ((s.name ?? '') === trimmed) return s;
        if (trimmed === '') {
          const { name: _n, ...rest } = s;
          void _n;
          return rest;
        }
        return { ...s, name: trimmed };
      });
    },

    /** Shows or hides a shape in the slide (a hidden shape is not drawn in the presentation). */
    toggleShapeHidden(id: number): void {
      onShapes('hideShape', [id], (s) => {
        if (!s.hidden) return { ...s, hidden: true };
        const { hidden: _h, ...rest } = s;
        void _h;
        return rest;
      });
    },

    // ---- arrange ------------------------------------------------------------------------------------

    align(mode: AlignMode, toSlide = false): void {
      const { deck, slideId, selection } = sel(ds);
      if (selection.length === 0) return;
      edit('align', (d) =>
        mapShapeList(d, slideId, (list) => alignShapes(deck, list, selection, mode, toSlide)),
      );
    },

    distribute(axis: DistributeAxis): void {
      const { slideId, selection } = sel(ds);
      if (selection.length < 3) return;
      edit('distribute', (d) =>
        mapShapeList(d, slideId, (list) => distributeShapes(list, selection, axis)),
      );
    },

    flip(axis: 'h' | 'v'): void {
      const { slideId, selection } = sel(ds);
      if (selection.length === 0) return;
      edit('flip', (d) => mapShapeList(d, slideId, (list) => flipShapes(list, selection, axis)));
    },

    group(): void {
      const { slideId, selection } = sel(ds);
      const r = groupShapes(sel(ds).slide?.shapes ?? [], selection);
      if (!r) return;
      edit('group', (d) => mapShapeList(d, slideId, () => r.shapes), { select: [r.id] });
    },

    ungroup(): void {
      const { slideId, selection } = sel(ds);
      const r = ungroupShapes(sel(ds).slide?.shapes ?? [], selection);
      if (!r) return;
      edit('ungroup', (d) => mapShapeList(d, slideId, () => r.shapes), { select: r.freed });
    },

    /** The frame of the selected shape with some numbers set (EMU; rotation in 60000ths of a degree). */
    setFrame(patch: Partial<{ x: number; y: number; cx: number; cy: number; rot: number }>): void {
      const only = selectedShapes(ds);
      if (only.length !== 1) return;
      onShapes('frame', ids(only), (s) => frameOf(s, patch));
    },

    // ---- fill and line ------------------------------------------------------------------------------

    setFill(fill: Fill | string): void {
      const f: Fill = typeof fill === 'string' ? { type: 'solid', color: { hex: fill } } : fill;
      onShapes('fill', ids(selectedShapes(ds).filter(IS_PAINTED)), (s) => ({ ...s, fill: f }));
    },

    /** Same as setFill, folding the steps of a drag (a slider, a stop's position) into one. */
    setFillLive(fill: Fill, mergeKey: string): void {
      const list = selectedShapes(ds).filter(IS_PAINTED);
      onShapes('fill', ids(list), (s) => ({ ...s, fill }), {
        mergeKey: `${mergeKey}:${ids(list).join(',')}`,
      });
    },

    setLine(patch: LinePatch, mergeKey?: string): void {
      const list = selectedShapes(ds).filter(IS_PAINTED);
      onShapes(
        'line',
        ids(list),
        (s) => ({ ...s, line: applyLine(s.line, patch) }),
        mergeKey ? { mergeKey: `${mergeKey}:${ids(list).join(',')}` } : {},
      );
    },

    /** The adjust values of a preset (the yellow handles); the ones not given keep what they are. */
    setAdjust(id: number, values: Record<string, number>): void {
      onShapes('adjust', [id], (s) => ({ ...s, adj: applyAdjust(s.adj, values) }), {
        mergeKey: `adj:${id}`,
      });
    },

    // ---- text ---------------------------------------------------------------------------------------

    textState,

    setRun(patch: RunPatch, mergeKey?: string): void {
      formatText(
        'format',
        (s, r) => (s.text ? { ...s, text: patchRuns(s.text, r, patch) } : s),
        mergeKey,
      );
    },

    /** Bold, italic, underline or strike over the text: off when the first run has it on. */
    toggleMark(mark: 'bold' | 'italic' | 'underline' | 'strike'): void {
      const now = textState();
      if (!now) return;
      act.setRun({ [mark]: !now[mark] });
    },

    setColor(hex: string | null): void {
      act.setRun(
        { color: hex === null ? null : { hex: '#' + hex.replace('#', '').toUpperCase() } },
        'color',
      );
    },

    /** The text colored with a color of the theme (it follows the theme when this changes). */
    setThemeColor(key: string): void {
      const hex = ds.store.getState().deck.theme.colors?.[key];
      act.setRun({ color: { scheme: key, ...(hex ? { hex } : {}) } }, 'color');
    },

    setFont(name: string | null): void {
      act.setRun({ font: name });
    },

    /** The size in hundredths of a point (null: the inherited size). */
    setSize(size: number | null): void {
      act.setRun({ size: size === null ? null : Math.min(20000, Math.max(100, Math.round(size))) });
    },

    bumpSize(delta: number): void {
      const { deck } = sel(ds);
      formatText(
        'size',
        (s, r) =>
          s.text
            ? {
                ...s,
                text: mapRunsIn(s.text, r, (run, p) => {
                  const cur = resolveRun(deck.theme, levelOf(s, p.level ?? 0), run).size;
                  return { ...run, size: Math.min(20000, Math.max(600, cur + delta)) };
                }),
              }
            : s,
        'size',
      );
    },

    setAlign(a: Align): void {
      const v = ALIGN_OUT[a];
      formatText('align', (s, r) =>
        s.text
          ? { ...s, text: patchParagraphs(s.text, r, (p) => patchParagraph(p, { align: v })) }
          : s,
      );
    },

    /** A bulleted or numbered list on the paragraphs; the same kind again takes it off. */
    setBullet(kind: 'char' | 'auto'): void {
      const now = textState();
      const bullet: Bullet | null =
        now?.bullet === kind ? null : kind === 'char' ? BULLET_CHAR : BULLET_NUMBER;
      formatText('bullet', (s, r) =>
        s.text
          ? {
              ...s,
              text: patchParagraphs(s.text, r, (p) =>
                withBullet(p, bullet, s.kind === 'placeholder' && hasBullet(s, p)),
              ),
            }
          : s,
      );
    },

    /** The line spacing (or the space before or after) of the paragraphs; null gives it back to the level. */
    setSpacing(which: 'lineSpacing' | 'spaceBefore' | 'spaceAfter', value: Spacing | null): void {
      formatText('spacing', (s, r) =>
        s.text
          ? { ...s, text: patchParagraphs(s.text, r, (p) => patchParagraph(p, { [which]: value })) }
          : s,
      );
    },

    /** One level deeper (+1) or shallower (-1), as Tab and Shift+Tab do in a list. */
    indent(by: 1 | -1): void {
      formatText('indent', (s, r) =>
        s.text
          ? { ...s, text: patchParagraphs(s.text, r, (p: Paragraph) => shiftLevel(p, by)) }
          : s,
      );
    },

    /** Takes off the marks the text carries of its own (back to what its level gives it). */
    clearFormat(): void {
      act.setRun({
        bold: null,
        italic: null,
        underline: null,
        strike: null,
        color: null,
        size: null,
        font: null,
      });
    },

    // ---- tables -------------------------------------------------------------------------------------

    setCellFill(fill: Fill): void {
      tableEdit('cellFill', (t, range) => setCellFill(t, range, fill));
    },
    setBorders(mode: BorderMode, line: Line | null): void {
      tableEdit('borders', (t, range) => setBorders(t, range, mode, line));
    },
    mergeCells(): void {
      tableEdit('merge', (t, range) => mergeRange(t, range));
    },
    splitCells(): void {
      tableEdit('split', (t, range) => splitCell(t, range.r1, range.c1));
    },
    insertRow(below: boolean): void {
      tableEdit('row', (t, range) => insertRow(t, below ? range.r2 : range.r1 - 1));
    },
    insertColumn(after: boolean): void {
      tableEdit('column', (t, range) => insertColumn(t, after ? range.c2 : range.c1 - 1));
    },
    deleteRow(): void {
      tableEdit('row', (t, range) => deleteRow(t, range.r1));
    },
    deleteColumn(): void {
      tableEdit('column', (t, range) => deleteColumn(t, range.c1));
    },

    // ---- clipboard ----------------------------------------------------------------------------------

    /** Copies the selected shapes; resolves how many could not be copied. */
    copyShapes(cut = false): number {
      const { slide, selection } = sel(ds);
      if (!slide || selection.length === 0 || !media) return 0;
      const { clip, skipped } = clipShapes(ds, slide, selection, media);
      if (cut && clip && clip.kind === 'shapes') {
        const copied = new Set(
          slide.shapes.filter((s) => selection.includes(s.id) && canDuplicate(s)).map((s) => s.id),
        );
        edit('cut', (d) => removeShapes(d, slide.id, [...copied]), { select: [] });
      }
      return skipped;
    },

    async pasteShapes(): Promise<void> {
      const clip = getClip();
      if (clip?.kind !== 'shapes') return;
      await clip.ready;
      const { slideId } = sel(ds);
      const fresh = shapesToPaste(clip, 20 * EMU_PX);
      if (fresh.length === 0) return;
      edit('paste', (d) => fresh.reduce((acc, c) => addShape(acc, slideId, c), d), {
        select: fresh.map((c) => c.id),
      });
    },

    /** Copies the picked slides. */
    copySlides(cut = false): void {
      const { deck, slideId, slideSel } = sel(ds);
      if (!media) return;
      const picked = slideSel.length > 0 ? slideSel : [slideId];
      if (!clipSlides(ds, deck, picked, media, cut)) return;
      if (cut) act.deleteSlide();
    },

    async pasteSlides(): Promise<void> {
      const clip = getClip();
      if (clip?.kind !== 'slides') return;
      await clip.ready;
      const { deck, slideSel, slideId } = sel(ds);
      const fresh = slidesToPaste(clip, ds, deck);
      if (fresh.length === 0) return;
      // into another presentation: what could not travel is said, not dropped silently
      if (clip.origin !== ds && clip.skipped > 0)
        void dialog.alert(
          i18next.t('office.deck.pasteSkippedTitle'),
          i18next.t('office.deck.pasteSkipped', { count: clip.skipped }),
        );
      const last = Math.max(
        ...(slideSel.length > 0 ? slideSel : [slideId]).map((id) => slideIndex(deck, id)),
      );
      edit('paste', (d) => fresh.reduce((acc, s, i) => insertSlide(acc, s, last + 1 + i), d), {
        slideId: fresh[0]!.id,
      });
    },

    // ---- comments -----------------------------------------------------------------------------------

    /**
     * Writes a comment on the slide in front, signed with the author's name (asked the first time): on the
     * selected shape, or on the slide; with `parentId` a reply to that thread. Resolves the id it has in
     * the model, null when the author's name was not given.
     */
    async addComment(text: string, parentId?: string): Promise<string | null> {
      const body = text.trim();
      if (body === '') return null;
      const author = await ensureAuthor();
      if (author === null) return null;
      const { slide, selection, slideId } = sel(ds);
      const c = newComment({
        author,
        text: body,
        parentId,
        anchor: parentId === undefined ? anchorForSelection(slide, selection) : undefined,
      });
      edit(parentId === undefined ? 'comment' : 'commentReply', (d) => addComment(d, slideId, c));
      return c.id;
    },

    /** Resolves a thread, or opens it again. */
    toggleCommentDone(id: string): void {
      const { slideId } = sel(ds);
      edit('commentDone', (d) => toggleDone(d, slideId, id));
    },

    /** Deletes a reply, or a thread with its replies. */
    deleteComment(id: string): void {
      const { slideId } = sel(ds);
      edit('commentDelete', (d) => deleteComment(d, slideId, id));
    },

    /** Shows the crop handles of the selected picture on the stage (or takes them away). */
    toggleCropping(): void {
      const { cropping } = sel(ds);
      const picked = selectedShapes(ds);
      ds.setCropping(!cropping && picked.length === 1 && !!picked[0]!.picture);
    },

    // ---- find ---------------------------------------------------------------------------------------

    /** Replaces the matches of the query (all, or the one given) as one undoable step; resolves how many. */
    replace(q: FindQuery, replacement: string, only?: Match): number {
      const before = ds.store.getState().deck;
      const r = replaceMatches(before, q, replacement, only);
      if (r.count === 0) return 0;
      edit('replace', () => r.deck);
      return r.count;
    },
  };

  /** Runs a table change on the range of cells picked in the selected table (the whole table without one). */
  function tableEdit(
    label: string,
    fn: (
      t: NonNullable<Shape['table']>,
      range: ReturnType<typeof normalizeRange>,
    ) => NonNullable<Shape['table']>,
  ): void {
    const { cells } = sel(ds);
    const only = selectedShapes(ds).filter((s) => s.kind === 'table' && s.table);
    if (only.length !== 1) return;
    const table = only[0]!.table!;
    const range =
      cells && cells.shapeId === only[0]!.id
        ? normalizeRange(cells.range)
        : { r1: 0, c1: 0, r2: table.rows.length - 1, c2: table.cols.length - 1 };
    onShapes(label, ids(only), (s) => (s.table ? { ...s, table: fn(s.table, range) } : s));
  }

  return act;
}

function clampCrop(v: number): number {
  return Math.min(Math.max(Math.round(Number.isFinite(v) ? v : 0), 0), 99000);
}

/** What the core needs to add a picture: its type and bytes (base64), and its proportions when the host can tell. */
async function readPicture(
  file: File,
): Promise<{ media: { contentType: string; data: string }; ratio: number }> {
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
  return { media: { contentType: file.type, data: encodeBase64(bytes) }, ratio };
}

export type DeckActions = ReturnType<typeof deckActions>;
