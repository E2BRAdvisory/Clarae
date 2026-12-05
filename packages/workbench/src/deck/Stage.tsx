// The stage: the current slide at scale, with selection, move, resize, rotate, alignment guides and
// in-place text editing. Gestures draw a preview and become one undo step when they end. Pointer
// listeners live on the window only while a gesture runs and are removed when it ends or the stage goes.
import {
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
  type PointerEvent,
} from 'react';
import { useTranslation } from 'react-i18next';
import { useStore } from 'zustand';
import { isEnabled } from '../commands/registry';
import { getClip } from './clipboard';
import { deckActions } from './actions';
import { commentsOf, pinPoint } from './comments';
import { cropByHandle, isNoCrop, NO_CROP, type Crop } from './crop';
import {
  HANDLES,
  moveShape,
  resizeFrame,
  rotationAt,
  snapMove,
  snapTargets,
  type Handle,
  type Targets,
} from './geometry';
import type { MediaCache } from './media';
import {
  EMU_PX,
  ROT_UNIT,
  applyPlainText,
  cssFont,
  levelOf,
  mapShapes,
  plainText,
  px,
  resolveRun,
  takesText,
  xfrmOf,
  type Deck,
  type Shape,
  type TextBody,
  type TextLevel,
  type Transform,
} from './model';
import { applyAdjust, presetGeometry, type AdjHandle } from './presets';
import { SlideRender } from './SlideRender';
import { stageKeyCommand } from './stageKeys';
import { firstEditable, nextCell, normalizeRange, setCellText } from './tableOps';
import { hasBullet } from './text';
import type { DeckStore } from './store';
import { useFit } from './useFit';

const SNAP_PX = 6;
const DRAG_PX = 3;
const PAD = 32;
const NUDGE = EMU_PX;

type Gesture =
  | {
      kind: 'move';
      base: Deck;
      x0: number;
      y0: number;
      ids: number[];
      frames: Map<number, Shape>;
      targets: Targets;
      moved: boolean;
    }
  | {
      kind: 'resize';
      base: Deck;
      id: number;
      frame: Transform;
      x0: number;
      y0: number;
      handle: Handle;
      ratio: boolean;
      moved: boolean;
    }
  | { kind: 'rotate'; base: Deck; id: number; frame: Transform; moved: boolean }
  | {
      kind: 'crop';
      base: Deck;
      id: number;
      frame: Transform;
      crop: Crop;
      x0: number;
      y0: number;
      handle: Handle;
      moved: boolean;
    }
  | {
      kind: 'adjust';
      base: Deck;
      id: number;
      handle: AdjHandle;
      defaults: Record<string, number>;
      frame: Transform;
      moved: boolean;
    };

/** The pointer (slide EMU) as a point of a shape's own box in pixels (rotation and flips undone). */
function toLocal(frame: Transform, p: { x: number; y: number }): { x: number; y: number } {
  const w = px(frame.cx);
  const h = px(frame.cy);
  const a = -((frame.rot ?? 0) / ROT_UNIT) * (Math.PI / 180);
  const dx = px(p.x - (frame.x + frame.cx / 2));
  const dy = px(p.y - (frame.y + frame.cy / 2));
  let x = dx * Math.cos(a) - dy * Math.sin(a) + w / 2;
  let y = dx * Math.sin(a) + dy * Math.cos(a) + h / 2;
  if (frame.flipH) x = w - x;
  if (frame.flipV) y = h - y;
  return { x, y };
}

interface EditorProps {
  ds: DeckStore;
  /** The editSerial this editor was started for: it ends editing only while it is still the current one. */
  serial: number;
  deck: Deck;
  body: TextBody | undefined;
  /** Where it sits on the slide, in pixels (a shape's frame), and the rotation of the shape (60000ths of a degree). */
  rect?: { left: number; top: number; width: number; height: number };
  /** Without a `rect`: puts the box in its place after every render (a cell, whose box is the drawn one). */
  place?: (el: HTMLTextAreaElement) => void;
  rot?: number | undefined;
  /** The text level the style of the first paragraph is read from. */
  level: (paragraph: number) => TextLevel;
  /** The change the user typed: one undo step, merged with the typing before it. */
  apply: (value: string) => void;
  /** Tab: true when it was handled (the editor then leaves the key alone). */
  onTab: (shift: boolean) => boolean;
}

/** The text box over the slide in which the text of a shape or of a table cell is typed. */
function TextEditor({
  ds,
  serial,
  deck,
  body,
  rect,
  place,
  rot,
  level,
  apply,
  onTab,
}: EditorProps) {
  const { t } = useTranslation();
  const [value, setValue] = useState(() => plainText(body));
  const ref = useRef<HTMLTextAreaElement>(null);
  useEffect(() => {
    const el = ref.current;
    el?.focus();
    el?.setSelectionRange(el.value.length, el.value.length);
    ds.setTextRange({ from: el?.value.length ?? 0, to: el?.value.length ?? 0 });
    // once per editor: the range follows the user's selection after it
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  // the box of a cell follows the drawn table, which has just changed when this renders
  useLayoutEffect(() => {
    if (place && ref.current) place(ref.current);
  });
  const first = body?.paragraphs[0];
  const rs = resolveRun(
    deck.theme,
    level(first?.level ?? 0),
    first?.runs.find((r) => !r.break) ?? {},
  );
  return (
    <textarea
      ref={ref}
      className="pp-editor"
      aria-label={t('office.deck.editText')}
      value={value}
      style={{
        ...(rect
          ? {
              left: rect.left,
              top: rect.top,
              width: rect.width,
              height: Math.max(rect.height, 24),
            }
          : {}),
        transform: rot ? `rotate(${rot / ROT_UNIT}deg)` : undefined,
        fontSize: (rs.size / 100) * (96 / 72),
        fontFamily: cssFont(rs.font),
        fontWeight: rs.bold ? 700 : 400,
        fontStyle: rs.italic ? 'italic' : 'normal',
      }}
      onChange={(e) => {
        const v = e.target.value;
        setValue(v);
        apply(v);
      }}
      onBlur={() => {
        // a Tab that moved to another cell has started another editor: that one stays
        if (ds.store.getState().editSerial === serial) ds.setEditing(null);
      }}
      onSelect={(e) => {
        const el = e.currentTarget;
        ds.setTextRange({ from: el.selectionStart, to: el.selectionEnd });
      }}
      onKeyDown={(e) => {
        e.stopPropagation(); // the slide's shortcuts (Delete, arrows) are not for the text
        if (e.key === 'Escape') {
          e.preventDefault();
          ds.setEditing(null);
          return;
        }
        // the marks and the alignment keys apply to the selected text
        const c = stageKeyCommand(e.nativeEvent);
        if (c && c.id !== 'deck:arrange-group' && c.id !== 'deck:arrange-ungroup') {
          e.preventDefault();
          if (isEnabled(c)) void c.run();
          return;
        }
        if (e.key === 'Tab' && !e.ctrlKey && !e.metaKey && !e.altKey && onTab(e.shiftKey))
          e.preventDefault();
      }}
    />
  );
}

/** The editor of the text of a shape, over the shape's frame. */
function ShapeEditor({
  ds,
  shape,
  slideId,
  deck,
  serial,
}: {
  ds: DeckStore;
  shape: Shape;
  slideId: string;
  deck: Deck;
  serial: number;
}) {
  const frame = xfrmOf(shape);
  if (!frame) return null;
  return (
    <TextEditor
      ds={ds}
      serial={serial}
      deck={deck}
      body={shape.text}
      rect={{ left: px(frame.x), top: px(frame.y), width: px(frame.cx), height: px(frame.cy) }}
      rot={frame.rot}
      level={(i) => levelOf(shape, i)}
      apply={(v) =>
        ds.edit(
          'text',
          (d) =>
            mapShapes(d, slideId, [shape.id], (s) => ({ ...s, text: applyPlainText(s.text, v) })),
          { mergeKey: `text:${shape.id}`, keepEditing: true },
        )
      }
      // Tab and Shift+Tab change the level of a list; elsewhere they leave the text as usual
      onTab={(shift) => {
        const cur = ds.store.getState();
        const slide = cur.deck.slides.find((s) => s.id === slideId);
        const sh = slide?.shapes.find((s) => s.id === shape.id);
        const listy = !!sh?.text?.paragraphs.some((p) => hasBullet(sh, p) || (p.level ?? 0) > 0);
        if (!listy || !cur.textRange) return false;
        deckActions(ds).indent(shift ? -1 : 1);
        return true;
      }}
    />
  );
}

/**
 * The editor of the text of one cell of a table, over the cell as the slide draws it (the rows grow with
 * their text, so its box is read from the drawn table). Tab and Shift+Tab move to the next and previous cell.
 */
function CellEditor({
  ds,
  shape,
  cell,
  slideId,
  deck,
  serial,
  box,
}: {
  ds: DeckStore;
  shape: Shape;
  cell: { r: number; c: number };
  slideId: string;
  deck: Deck;
  serial: number;
  box: React.RefObject<HTMLDivElement | null>;
}) {
  const frame = xfrmOf(shape);
  const table = shape.table;
  const body = table?.rows[cell.r]?.cells[cell.c]?.text;
  if (!table || !frame) return null;
  return (
    <TextEditor
      ds={ds}
      serial={serial}
      deck={deck}
      body={body}
      place={(el) => {
        const td = box.current?.querySelector<HTMLElement>(
          `[data-shape-id="${shape.id}"] td[data-r="${cell.r}"][data-c="${cell.c}"]`,
        );
        const tbl = td?.closest<HTMLElement>('table');
        if (!td || !tbl) return;
        el.style.left = `${px(frame.x) + tbl.offsetLeft + td.offsetLeft}px`;
        el.style.top = `${px(frame.y) + tbl.offsetTop + td.offsetTop}px`;
        el.style.width = `${td.offsetWidth}px`;
        el.style.height = `${Math.max(td.offsetHeight, 24)}px`;
      }}
      level={() => ({})}
      apply={(v) =>
        ds.edit(
          'text',
          (d) =>
            mapShapes(d, slideId, [shape.id], (s) => {
              const cur = s.table?.rows[cell.r]?.cells[cell.c]?.text;
              return s.table && cur
                ? { ...s, table: setCellText(s.table, cell.r, cell.c, applyPlainText(cur, v)) }
                : s;
            }),
          { mergeKey: `text:${shape.id}:${cell.r}:${cell.c}`, keepEditing: true },
        )
      }
      onTab={(shift) => {
        const to = nextCell(table, cell.r, cell.c, shift ? -1 : 1);
        if (to) ds.setEditingCell({ shapeId: shape.id, ...to });
        else ds.setEditing(null);
        return true;
      }}
    />
  );
}

export function Stage({
  ds,
  media,
  readOnly,
  label: stageLabel,
}: {
  ds: DeckStore;
  media: MediaCache;
  readOnly: boolean;
  /** Names what is on the stage when it is not a numbered slide (a master or a layout of the schema view). */
  label?: string;
}) {
  const { t } = useTranslation();
  const deck = useStore(ds.store, (s) => s.deck);
  const slideId = useStore(ds.store, (s) => s.slideId);
  const selection = useStore(ds.store, (s) => s.selection);
  const editing = useStore(ds.store, (s) => s.editing);
  const editSerial = useStore(ds.store, (s) => s.editSerial);
  const editCell = useStore(ds.store, (s) => s.editCell);
  const cropping = useStore(ds.store, (s) => s.cropping);
  const activeComment = useStore(ds.store, (s) => s.activeComment);
  const guides = useStore(ds.store, (s) => s.guides);
  const area = useRef<HTMLDivElement>(null);
  const box = useRef<HTMLDivElement>(null);
  const scale = useFit(area, px(deck.slideW), px(deck.slideH), PAD);
  const index = deck.slides.findIndex((s) => s.id === slideId);
  const slide = deck.slides[index];
  const actions = useMemo(() => deckActions(ds, media), [ds, media]);
  const cells = useStore(ds.store, (s) => s.cells);
  // Why Ctrl+D did nothing: shown until the selection changes.
  const [noticeFor, setNoticeFor] = useState<number[] | null>(null);
  const notice = noticeFor === selection;
  const gesture = useRef<Gesture | null>(null);
  const stop = useRef<(() => void) | null>(null);
  const selected = useMemo(
    () => (slide ? slide.shapes.filter((s) => selection.includes(s.id)) : []),
    [slide, selection],
  );

  // The cells picked in a table are marked on the slide (a class, taken off when the pick changes).
  useEffect(() => {
    const root = box.current;
    if (!root || !cells) return;
    const table = root.querySelector<HTMLElement>(`[data-shape-id="${cells.shapeId}"]`);
    if (!table) return;
    const g = normalizeRange(cells.range);
    const marked: HTMLElement[] = [];
    for (const td of table.querySelectorAll<HTMLElement>('td[data-r]')) {
      const r = Number(td.dataset.r);
      const c = Number(td.dataset.c);
      if (r >= g.r1 && r <= g.r2 && c >= g.c1 && c <= g.c2) {
        td.classList.add('pp-cell-sel');
        marked.push(td);
      }
    }
    return () => marked.forEach((td) => td.classList.remove('pp-cell-sel'));
  }, [cells, deck, slideId]);

  // A gesture in progress when the stage goes away (tab closed) must not leave listeners behind.
  useEffect(() => () => stop.current?.(), []);

  if (!slide) return <div className="pp-stage-area" ref={area} />;

  const toSlide = (e: { clientX: number; clientY: number }): { x: number; y: number } => {
    const r = box.current?.getBoundingClientRect();
    return {
      x: ((e.clientX - (r?.left ?? 0)) / scale) * EMU_PX,
      y: ((e.clientY - (r?.top ?? 0)) / scale) * EMU_PX,
    };
  };

  const begin = (g: Gesture, e: PointerEvent): void => {
    stop.current?.();
    gesture.current = g;
    const sx = e.clientX;
    const sy = e.clientY;
    const onMove = (ev: globalThis.PointerEvent): void => {
      const cur = gesture.current;
      if (!cur) return;
      const p = toSlide(ev);
      if (!cur.moved && Math.hypot(ev.clientX - sx, ev.clientY - sy) < DRAG_PX) return;
      cur.moved = true;
      if (cur.kind === 'move') {
        const frames = [...cur.frames.values()]
          .map((s) => xfrmOf(s))
          .filter((x): x is Transform => !!x);
        const x1 = Math.min(...frames.map((f) => f.x));
        const y1 = Math.min(...frames.map((f) => f.y));
        const x2 = Math.max(...frames.map((f) => f.x + f.cx));
        const y2 = Math.max(...frames.map((f) => f.y + f.cy));
        const raw = { dx: p.x - cur.x0, dy: p.y - cur.y0 };
        const snapped = ev.altKey
          ? { ...raw, guides: [] }
          : snapMove(
              { x: x1, y: y1, cx: x2 - x1, cy: y2 - y1 },
              raw.dx,
              raw.dy,
              cur.targets,
              (SNAP_PX / scale) * EMU_PX,
            );
        ds.preview(
          mapShapes(cur.base, slideId, cur.ids, (s) =>
            moveShape(cur.frames.get(s.id) ?? s, snapped.dx, snapped.dy),
          ),
          snapped.guides,
        );
      } else if (cur.kind === 'adjust') {
        const l = toLocal(cur.frame, p);
        const values = cur.handle.set(l.x, l.y);
        ds.preview(
          mapShapes(cur.base, slideId, [cur.id], (s) => ({
            ...s,
            adj: applyAdjust(s.adj, values),
          })),
        );
      } else if (cur.kind === 'crop') {
        const r = cropByHandle(cur.frame, cur.crop, cur.handle, p.x - cur.x0, p.y - cur.y0);
        ds.preview(
          mapShapes(cur.base, slideId, [cur.id], (s) => {
            if (!s.picture) return s;
            const { crop: _old, ...pic } = s.picture;
            void _old;
            return {
              ...s,
              xfrm: r.xfrm,
              picture: isNoCrop(r.crop) ? pic : { ...pic, crop: r.crop },
            };
          }),
        );
      } else if (cur.kind === 'resize') {
        const f = resizeFrame(cur.frame, cur.handle, p.x - cur.x0, p.y - cur.y0, {
          keepRatio: cur.ratio || ev.shiftKey,
        });
        ds.preview(mapShapes(cur.base, slideId, [cur.id], (s) => ({ ...s, xfrm: f })));
      } else {
        const f = { ...cur.frame, rot: rotationAt(cur.frame, p.x, p.y, ev.shiftKey) };
        ds.preview(mapShapes(cur.base, slideId, [cur.id], (s) => ({ ...s, xfrm: f })));
      }
    };
    const end = (): void => {
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', end);
      window.removeEventListener('pointercancel', end);
      stop.current = null;
      const cur = gesture.current;
      gesture.current = null;
      if (!cur) return;
      const label =
        cur.kind === 'move'
          ? 'move'
          : cur.kind === 'resize'
            ? 'resize'
            : cur.kind === 'adjust'
              ? 'adjust'
              : cur.kind === 'crop'
                ? 'crop'
                : 'rotate';
      if (cur.moved) ds.commit(label, cur.base);
      else ds.cancel();
    };
    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', end);
    window.addEventListener('pointercancel', end);
    stop.current = end;
  };

  const onPointerDown = (e: PointerEvent<HTMLDivElement>): void => {
    if (e.button !== 0) return;
    area.current?.focus({ preventScroll: true });
    const target = e.target as HTMLElement;
    if (target.closest('.pp-editor')) return;
    const handle = target.closest<HTMLElement>('[data-handle]');
    const only = selected.length === 1 ? selected[0] : undefined;
    const frame = only ? xfrmOf(only) : undefined;
    const adjust = target.closest<HTMLElement>('[data-adj]');
    if (adjust && only && frame && !readOnly) {
      const geo = presetGeometry(only.geom, px(frame.cx), px(frame.cy), only.adj);
      const h = geo?.handles[Number(adjust.dataset.adj)];
      if (geo && h) {
        begin(
          {
            kind: 'adjust',
            base: deck,
            id: only.id,
            handle: h,
            defaults: geo.adj,
            frame,
            moved: false,
          },
          e,
        );
        e.preventDefault();
        return;
      }
    }
    const cropHandle = target.closest<HTMLElement>('[data-crop]');
    if (cropHandle && only?.picture && frame && !readOnly) {
      const p = toSlide(e);
      begin(
        {
          kind: 'crop',
          base: deck,
          id: only.id,
          frame,
          crop: only.picture.crop ?? NO_CROP,
          x0: p.x,
          y0: p.y,
          handle: cropHandle.dataset.crop as Handle,
          moved: false,
        },
        e,
      );
      e.preventDefault();
      return;
    }
    if (handle && only && frame && !readOnly) {
      const p = toSlide(e);
      const kind = handle.dataset.handle;
      if (kind === 'rotate')
        begin({ kind: 'rotate', base: deck, id: only.id, frame, moved: false }, e);
      else
        begin(
          {
            kind: 'resize',
            base: deck,
            id: only.id,
            frame,
            x0: p.x,
            y0: p.y,
            handle: kind as Handle,
            ratio: only.kind === 'picture',
            moved: false,
          },
          e,
        );
      e.preventDefault();
      return;
    }
    const el = target.closest<HTMLElement>('[data-shape-id]');
    if (!el) {
      ds.select([]);
      return;
    }
    const id = Number(el.dataset.shapeId);
    let next = selection;
    if (e.shiftKey)
      next = selection.includes(id) ? selection.filter((x) => x !== id) : [...selection, id];
    else if (!selection.includes(id)) next = [id];
    ds.select(next);
    const td = target.closest<HTMLElement>('td[data-r]');
    if (td && el.classList.contains('pp-table')) {
      const r = Number(td.dataset.r);
      const c = Number(td.dataset.c);
      const prev = ds.store.getState().cells;
      const from =
        e.shiftKey && prev && prev.shapeId === id ? prev.range : { r1: r, c1: c, r2: r, c2: c };
      ds.selectCells({ shapeId: id, range: { r1: from.r1, c1: from.c1, r2: r, c2: c } });
    }
    if (readOnly || !next.includes(id)) return;
    const frames = new Map<number, Shape>();
    for (const s of slide.shapes) if (next.includes(s.id) && xfrmOf(s)) frames.set(s.id, s);
    if (frames.size === 0) return; // nothing with a frame to move (an empty inherited placeholder)
    const p = toSlide(e);
    begin(
      {
        kind: 'move',
        base: deck,
        x0: p.x,
        y0: p.y,
        ids: [...frames.keys()],
        frames,
        targets: snapTargets(deck, slide, next),
        moved: false,
      },
      e,
    );
  };

  const onDoubleClick = (e: React.MouseEvent): void => {
    if (readOnly) return;
    const el = (e.target as HTMLElement).closest<HTMLElement>('[data-shape-id]');
    const s = el ? slide.shapes.find((x) => x.id === Number(el.dataset.shapeId)) : undefined;
    if (s && takesText(s)) {
      ds.select([s.id]);
      ds.setEditing(s.id);
      return;
    }
    // a cell of a table is typed in where it was double-clicked
    const td = (e.target as HTMLElement).closest<HTMLElement>('td[data-r]');
    if (s?.table && td) {
      const at = firstEditable(s.table, Number(td.dataset.r), Number(td.dataset.c));
      if (!at) return;
      ds.select([s.id]);
      ds.setEditingCell({ shapeId: s.id, ...at });
    }
  };

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>): void => {
    if (e.target !== e.currentTarget) return;
    const mod = e.ctrlKey || e.metaKey;
    const ids = selected.map((s) => s.id);
    // the keys the notes' editor and the shell use are the deck's own while the slide has the focus
    const sc = stageKeyCommand(e.nativeEvent);
    if (sc) {
      e.preventDefault();
      if (isEnabled(sc)) void sc.run();
      return;
    }
    if (mod && !e.shiftKey && !e.altKey && ['c', 'x', 'v', 'C', 'X', 'V'].includes(e.key)) {
      e.preventDefault();
      const k = e.key.toLowerCase();
      if (k === 'v') {
        if (!readOnly)
          void (getClip()?.kind === 'slides' ? actions.pasteSlides() : actions.pasteShapes());
      } else if (ids.length > 0) {
        const skipped = actions.copyShapes(k === 'x' && !readOnly);
        setNoticeFor(skipped > 0 ? selection : null);
      }
      return;
    }
    const step = e.shiftKey ? NUDGE * 10 : NUDGE;
    const nudge = (dx: number, dy: number): void => {
      if (readOnly || ids.length === 0) return;
      ds.edit('move', (d) => mapShapes(d, slideId, ids, (s) => moveShape(s, dx, dy)), {
        mergeKey: `nudge:${ids.join(',')}`,
      });
    };
    switch (e.key) {
      case 'ArrowLeft':
        nudge(-step, 0);
        break;
      case 'ArrowRight':
        nudge(step, 0);
        break;
      case 'ArrowUp':
        nudge(0, -step);
        break;
      case 'ArrowDown':
        nudge(0, step);
        break;
      case 'Delete':
      case 'Backspace':
        if (readOnly || ids.length === 0) return;
        actions.deleteShapes();
        break;
      case 'd':
      case 'D':
        if (!mod || readOnly) return;
        setNoticeFor(actions.duplicateShapes() > 0 ? selection : null);
        break;
      case 'a':
      case 'A':
        if (!mod) return;
        ds.select(slide.shapes.filter((s) => !s.hidden).map((s) => s.id));
        break;
      case 'Enter':
      case 'F2': {
        const only = selected.length === 1 ? selected[0] : undefined;
        if (readOnly || !only) return;
        if (only.table) {
          const g = cells && cells.shapeId === only.id ? normalizeRange(cells.range) : null;
          const at = firstEditable(only.table, g?.r1 ?? 0, g?.c1 ?? 0);
          if (!at) return;
          ds.setEditingCell({ shapeId: only.id, ...at });
          break;
        }
        if (!takesText(only)) return;
        ds.setEditing(only.id);
        break;
      }
      case 'Escape':
        if (cropping) {
          ds.setCropping(false);
          break;
        }
        if (selection.length === 0) return;
        ds.select([]);
        break;
      case 'Tab': {
        const all = slide.shapes.filter((s) => !s.hidden).map((s) => s.id);
        const at = selection.length === 1 ? all.indexOf(selection[0]!) : -1;
        const to = at + (e.shiftKey ? -1 : 1);
        if (all.length === 0 || to < 0 || to >= all.length) {
          if (selection.length > 0) ds.select([]);
          return; // leave the stage: Tab keeps moving the focus on
        }
        ds.select([all[to]!]);
        break;
      }
      default:
        return;
    }
    e.preventDefault();
  };

  const only = selected.length === 1 ? selected[0] : undefined;
  const editShape = editing !== null ? slide.shapes.find((s) => s.id === editing) : undefined;
  const hs = 10 / scale;
  const label = only
    ? t('office.deck.selected', {
        name: only.name ?? t(`office.deck.kind.${only.kind}`, { defaultValue: only.kind }),
      })
    : selected.length > 1
      ? t('office.deck.selectedMany', { count: selected.length })
      : '';

  return (
    <div
      className="pp-stage-area"
      ref={area}
      tabIndex={0}
      role="group"
      aria-label={stageLabel ?? t('office.deck.stage', { n: index + 1, total: deck.slides.length })}
      onKeyDown={onKeyDown}
    >
      <div
        className="pp-stage-box"
        ref={box}
        data-testid="deck-stage"
        onPointerDown={onPointerDown}
        onDoubleClick={onDoubleClick}
      >
        <SlideRender
          deck={deck}
          slide={slide}
          index={index}
          media={media}
          scale={scale}
          prompts
          pickable
          editingId={editing}
          editingCell={editCell}
        >
          {selected.map((s) => {
            const f = xfrmOf(s);
            if (!f) return null;
            return (
              <div
                key={s.id}
                className="pp-sel"
                data-testid="deck-selection"
                style={{
                  left: px(f.x),
                  top: px(f.y),
                  width: px(f.cx),
                  height: px(f.cy),
                  transform: f.rot ? `rotate(${f.rot / ROT_UNIT}deg)` : undefined,
                  outlineWidth: 1.5 / scale,
                }}
              >
                {only && !readOnly && editing === null && cropping && only.picture && (
                  <>
                    {HANDLES.map((h) => (
                      <div
                        key={h}
                        className={`pp-handle pp-crop pp-h-${h}`}
                        data-crop={h}
                        title={t('office.deck.cropHandle')}
                        style={{ width: hs, height: hs, borderWidth: 1 / scale }}
                      />
                    ))}
                  </>
                )}
                {only && !readOnly && editing === null && !cropping && (
                  <>
                    {HANDLES.map((h) => (
                      <div
                        key={h}
                        className={`pp-handle pp-h-${h}`}
                        data-handle={h}
                        style={{ width: hs, height: hs, borderWidth: 1 / scale }}
                      />
                    ))}
                    {presetGeometry(s.geom, px(f.cx), px(f.cy), s.adj)?.handles.map((h, i) => (
                      <div
                        key={i}
                        className="pp-adj"
                        data-adj={i}
                        title={t('office.deck.adjust')}
                        style={{
                          left: f.flipH ? px(f.cx) - h.x : h.x,
                          top: f.flipV ? px(f.cy) - h.y : h.y,
                          width: hs,
                          height: hs,
                          borderWidth: 1 / scale,
                        }}
                      />
                    ))}
                    <div
                      className="pp-rotate"
                      data-handle="rotate"
                      title={t('office.deck.rotate')}
                      style={{ width: hs, height: hs, top: -28 / scale, borderWidth: 1 / scale }}
                    />
                  </>
                )}
              </div>
            );
          })}
          {guides.map((g) => (
            <div
              key={`${g.axis}${g.pos}`}
              className="pp-guide"
              style={
                g.axis === 'x'
                  ? { left: px(g.pos), top: 0, width: 1 / scale, height: px(deck.slideH) }
                  : { top: px(g.pos), left: 0, height: 1 / scale, width: px(deck.slideW) }
              }
            />
          ))}
          {editShape && !readOnly && !editCell && (
            <ShapeEditor
              key={editSerial}
              ds={ds}
              serial={editSerial}
              shape={editShape}
              slideId={slideId}
              deck={deck}
            />
          )}
          {editShape && !readOnly && editCell && editShape.table && (
            <CellEditor
              key={editSerial}
              ds={ds}
              serial={editSerial}
              shape={editShape}
              cell={editCell}
              slideId={slideId}
              deck={deck}
              box={box}
            />
          )}
          {commentsOf(slide).map((c, n) => {
            if (c.parentId !== undefined) return null;
            const at = pinPoint(slide, c.anchor);
            if (!at) return null;
            const roots = commentsOf(slide).filter((x) => x.parentId === undefined);
            const k = roots.indexOf(c) + 1;
            return (
              <button
                key={c.id || n}
                type="button"
                className={
                  'pp-pin' +
                  (c.done ? ' pp-pin-done' : '') +
                  (activeComment === c.id ? ' pp-pin-active' : '')
                }
                data-testid="deck-comment-pin"
                aria-label={t('office.deck.commentPin', { n: k, author: c.author })}
                title={`${c.author}: ${c.text}`}
                style={{
                  left: px(at.x),
                  top: px(at.y),
                  width: 22 / scale,
                  height: 22 / scale,
                  fontSize: 12 / scale,
                  borderWidth: 1 / scale,
                }}
                onPointerDown={(e) => e.stopPropagation()}
                onDoubleClick={(e) => e.stopPropagation()}
                onClick={() => {
                  ds.setActiveComment(c.id);
                  ds.setPane('comments');
                }}
              >
                {k}
              </button>
            );
          })}
        </SlideRender>
      </div>
      <span className="sr-only" role="status" aria-live="polite">
        {label}
      </span>
      {notice && (
        <div className="pp-notice" role="status">
          {t('office.deck.cantDuplicate')}
        </div>
      )}
    </div>
  );
}
