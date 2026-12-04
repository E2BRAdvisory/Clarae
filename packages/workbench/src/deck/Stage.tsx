// The stage: the current slide at scale, with selection, move, resize, rotate, alignment guides and
// in-place text editing. Gestures draw a preview and become one undo step when they end. Pointer
// listeners live on the window only while a gesture runs and are removed when it ends or the stage goes.
import { useEffect, useMemo, useRef, useState, type KeyboardEvent, type PointerEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { useStore } from 'zustand';
import { deckActions } from './actions';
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
  type Transform,
} from './model';
import { SlideRender } from './SlideRender';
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
  | { kind: 'rotate'; base: Deck; id: number; frame: Transform; moved: boolean };

function TextEditor({
  ds,
  shape,
  slideId,
  deck,
}: {
  ds: DeckStore;
  shape: Shape;
  slideId: string;
  deck: Deck;
}) {
  const { t } = useTranslation();
  const [value, setValue] = useState(() => plainText(shape.text));
  const ref = useRef<HTMLTextAreaElement>(null);
  const frame = xfrmOf(shape);
  useEffect(() => {
    const el = ref.current;
    el?.focus();
    el?.setSelectionRange(el.value.length, el.value.length);
  }, []);
  if (!frame) return null;
  const first = shape.text?.paragraphs[0];
  const rs = resolveRun(
    deck.theme,
    levelOf(shape, first?.level ?? 0),
    first?.runs.find((r) => !r.break) ?? {},
  );
  return (
    <textarea
      ref={ref}
      className="pp-editor"
      aria-label={t('office.deck.editText')}
      value={value}
      style={{
        left: px(frame.x),
        top: px(frame.y),
        width: px(frame.cx),
        height: Math.max(px(frame.cy), 24),
        transform: frame.rot ? `rotate(${frame.rot / ROT_UNIT}deg)` : undefined,
        fontSize: (rs.size / 100) * (96 / 72),
        fontFamily: cssFont(rs.font),
        fontWeight: rs.bold ? 700 : 400,
        fontStyle: rs.italic ? 'italic' : 'normal',
      }}
      onChange={(e) => {
        const v = e.target.value;
        setValue(v);
        ds.edit(
          'text',
          (d) =>
            mapShapes(d, slideId, [shape.id], (s) => ({ ...s, text: applyPlainText(s.text, v) })),
          { mergeKey: `text:${shape.id}`, keepEditing: true },
        );
      }}
      onBlur={() => ds.setEditing(null)}
      onKeyDown={(e) => {
        e.stopPropagation(); // the slide's shortcuts (Delete, arrows) are not for the text
        if (e.key === 'Escape') {
          e.preventDefault();
          ds.setEditing(null);
        }
      }}
    />
  );
}

export function Stage({
  ds,
  media,
  readOnly,
}: {
  ds: DeckStore;
  media: MediaCache;
  readOnly: boolean;
}) {
  const { t } = useTranslation();
  const deck = useStore(ds.store, (s) => s.deck);
  const slideId = useStore(ds.store, (s) => s.slideId);
  const selection = useStore(ds.store, (s) => s.selection);
  const editing = useStore(ds.store, (s) => s.editing);
  const editSerial = useStore(ds.store, (s) => s.editSerial);
  const guides = useStore(ds.store, (s) => s.guides);
  const area = useRef<HTMLDivElement>(null);
  const box = useRef<HTMLDivElement>(null);
  const scale = useFit(area, px(deck.slideW), px(deck.slideH), PAD);
  const index = deck.slides.findIndex((s) => s.id === slideId);
  const slide = deck.slides[index];
  const actions = useMemo(() => deckActions(ds), [ds]);
  // Why Ctrl+D did nothing: shown until the selection changes.
  const [noticeFor, setNoticeFor] = useState<number[] | null>(null);
  const notice = noticeFor === selection;
  const gesture = useRef<Gesture | null>(null);
  const stop = useRef<(() => void) | null>(null);
  const selected = useMemo(
    () => (slide ? slide.shapes.filter((s) => selection.includes(s.id)) : []),
    [slide, selection],
  );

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
      const label = cur.kind === 'move' ? 'move' : cur.kind === 'resize' ? 'resize' : 'rotate';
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
    }
  };

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>): void => {
    if (e.target !== e.currentTarget) return;
    const mod = e.ctrlKey || e.metaKey;
    const ids = selected.map((s) => s.id);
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
        if (readOnly || !only || !takesText(only)) return;
        ds.setEditing(only.id);
        break;
      }
      case 'Escape':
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
      aria-label={t('office.deck.stage', { n: index + 1, total: deck.slides.length })}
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
                {only && !readOnly && editing === null && (
                  <>
                    {HANDLES.map((h) => (
                      <div
                        key={h}
                        className={`pp-handle pp-h-${h}`}
                        data-handle={h}
                        style={{ width: hs, height: hs, borderWidth: 1 / scale }}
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
          {editShape && !readOnly && (
            <TextEditor key={editSerial} ds={ds} shape={editShape} slideId={slideId} deck={deck} />
          )}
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
