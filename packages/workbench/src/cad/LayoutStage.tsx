// The sheet of a layout on a canvas (ADR-0084): the paper with its margins, the viewports (the model seen
// through each one, already scaled, clipped and without the layers frozen in it by CadAPI.QueryLayout) and the
// entities of the sheet. A click selects a viewport, or gives a point to the tool that waits for one (MVIEW);
// a double click on a viewport enters it: the wheel then zooms the view of that viewport and a drag with the
// middle button (or Space) pans it, one setViewport when the gesture stops. The canvas is painted outside
// React; the answers of the engine are asked again when the drawing changed (rev) and the scale moved.
import {
  useCallback,
  useEffect,
  useImperativeHandle,
  useRef,
  type MutableRefObject,
  type PointerEvent as RPointerEvent,
} from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../app/api';
import type { CadModel } from '../app/api';
import { fitBox, formatNum, panBy, toWorld, zoomAt, type Pt } from './geometry';
import {
  bucketsOf,
  gestureAfter,
  paintLayout,
  readLayoutTheme,
  type LayoutBuckets,
  type LayoutTheme,
  type ViewGesture,
} from './layoutPaint';
import { viewportAt, type LayoutInfo } from './layout';
import type { Shape } from './tools';

/** What the editor can ask of the stage from outside. */
export interface StageHandle {
  setPreview(shapes: Shape[]): void;
  fit(): void;
}

/** A change of the view of a viewport the user made inside it: the scale factor and the shift (sheet mm). */
export interface ViewChange {
  id: string;
  k: number;
  dx: number;
  dy: number;
}

interface Props {
  sid: string;
  layout: LayoutInfo;
  /** Bumped by the editor when the drawing changed: the sheet is asked for again. */
  rev: number;
  readOnly: boolean;
  /** The viewport selected (its id) and the one entered. */
  selected: string;
  active: string;
  /** A tool waits for a point on the sheet: clicks go to it, not to the selection. */
  wantsPoint: boolean;
  handle: MutableRefObject<StageHandle | null>;
  /** The editor's flag of the Space key (pan while it is held) and how to give it the focus. */
  spaceRef: MutableRefObject<boolean>;
  onFocusRequest: () => void;
  onResult: (res: CadModel.LayoutResult) => void;
  onSelect: (id: string) => void;
  onActivate: (id: string) => void;
  onPoint: (p: Pt) => void;
  onCursor: (p: Pt | null) => void;
  onViewChange: (c: ViewChange) => void;
  onError: (e: unknown) => void;
}

const DRAG_PX = 4;
/** Quiet time after a gesture inside a viewport before the one command is sent. */
export const GESTURE_MS = 300;
/** The scale of the picture may move this far from the one the sheet was asked for before it is asked again. */
const RESCALE = 1.5;

export function LayoutStage(p: Props) {
  const { t } = useTranslation();
  const holder = useRef<HTMLDivElement>(null);
  const canvas = useRef<HTMLCanvasElement>(null);
  const state = useRef({
    view: { cx: 0, cy: 0, ppu: 1 },
    size: { w: 0, h: 0 },
    res: null as CadModel.LayoutResult | null,
    buckets: null as LayoutBuckets | null,
    theme: null as LayoutTheme | null,
    preview: [] as Shape[],
    gesture: null as ViewGesture | null,
    /** The gesture last sent, and the sequence number of the query running then: answers to later queries have it. */
    sent: null as { g: ViewGesture; seq: number } | null,
    askedPpu: 0,
    seq: 0,
    /** The stage is gone (or about to be mounted again): what is asked for no longer matters. */
    dead: false,
    raf: 0,
    fitted: '',
    dpr: 1,
  });
  // the props the handlers read, kept current without re-creating them
  const props = useRef(p);
  useEffect(() => {
    props.current = p;
  });
  const gestureTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const rescale = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

  const paint = useCallback(() => {
    const st = state.current;
    st.raf = 0;
    const cv = canvas.current;
    const ctx = cv?.getContext('2d') ?? null;
    if (!cv || !ctx || st.size.w <= 0) return;
    st.theme ??= readLayoutTheme(cv);
    ctx.setTransform(st.dpr, 0, 0, st.dpr, 0, 0);
    paintLayout(ctx, {
      res: st.res,
      buckets: st.buckets,
      layout: props.current.layout,
      view: st.view,
      size: st.size,
      theme: st.theme,
      selected: props.current.selected,
      active: props.current.active,
      gesture: st.gesture,
      preview: st.preview,
    });
  }, []);
  const schedule = useCallback(() => {
    const st = state.current;
    if (!st.raf) st.raf = requestAnimationFrame(paint);
  }, [paint]);

  const query = useCallback(() => {
    const st = state.current;
    const seq = ++st.seq;
    const ppu = st.view.ppu;
    st.askedPpu = ppu;
    api.cad
      .queryLayout(props.current.sid, {
        layout: props.current.layout.name,
        minX: 0,
        minY: 0,
        maxX: 0,
        maxY: 0,
        pixelsPerUnit: ppu,
      })
      .then((res) => {
        // an older answer, or one for a stage that is gone, is not wanted
        if (seq !== st.seq || st.dead) return;
        st.res = res;
        st.buckets = bucketsOf(res);
        // what was sent is in this answer if it was asked for after the send; steps made since stay on the picture
        if (st.sent && seq > st.sent.seq) {
          st.gesture = gestureAfter(st.gesture, st.sent.g);
          st.sent = null;
        }
        props.current.onResult(res);
        schedule();
      })
      .catch((e: unknown) => {
        if (seq === st.seq && !st.dead) props.current.onError(e);
      });
  }, [schedule]);

  const fit = useCallback(() => {
    const st = state.current;
    const { w, h } = props.current.layout.paper;
    st.view = fitBox({ valid: true, minX: 0, minY: 0, maxX: w, maxY: h }, st.size, 0.05);
    schedule();
  }, [schedule]);

  useImperativeHandle(
    p.handle,
    () => ({
      setPreview: (shapes) => {
        state.current.preview = shapes;
        schedule();
      },
      fit: () => {
        fit();
        query();
      },
    }),
    [schedule, fit, query],
  );

  // mounted: what is asked for counts (React may mount, unmount and mount again in development)
  useEffect(() => {
    const st = state.current;
    st.dead = false;
    return () => {
      st.dead = true;
    };
  }, []);

  // the size of the area, and the first fit of each sheet
  useEffect(() => {
    const box = holder.current;
    const cv = canvas.current;
    if (!box || !cv) return;
    const st = state.current;
    const measure = (): void => {
      const r = box.getBoundingClientRect();
      // no layout (jsdom): a default size, so the engine is still asked
      const w = r.width || (typeof ResizeObserver === 'undefined' ? 640 : 0);
      const h = r.height || (typeof ResizeObserver === 'undefined' ? 480 : 0);
      st.size = { w, h };
      st.dpr = window.devicePixelRatio || 1;
      cv.width = Math.max(1, Math.round(w * st.dpr));
      cv.height = Math.max(1, Math.round(h * st.dpr));
      const key =
        props.current.layout.name +
        '|' +
        props.current.layout.paper.w +
        'x' +
        props.current.layout.paper.h;
      if (w > 0 && st.fitted !== key) {
        st.fitted = key;
        fit();
        query();
      }
      schedule();
    };
    measure();
    const ro = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(measure);
    ro?.observe(box);
    // light and dark: the colors are read again
    const refresh = (): void => {
      st.theme = null;
      schedule();
    };
    const mo = typeof MutationObserver === 'undefined' ? null : new MutationObserver(refresh);
    mo?.observe(document.documentElement, { attributes: true });
    return () => {
      ro?.disconnect();
      mo?.disconnect();
      if (st.raf) cancelAnimationFrame(st.raf);
      st.raf = 0;
      clearTimeout(gestureTimer.current);
    };
  }, [p.layout.name, p.layout.paper.w, p.layout.paper.h, fit, query, schedule]);

  // the drawing changed: ask again (the first query is the one of the first fit)
  const firstRev = useRef(p.rev);
  useEffect(() => {
    if (firstRev.current === p.rev) return;
    firstRev.current = p.rev;
    query();
  }, [p.rev, query]);

  // the selection and the entered viewport are painted
  useEffect(() => {
    schedule();
  }, [p.selected, p.active, schedule]);

  const local = (e: { clientX: number; clientY: number }): Pt => {
    const r = canvas.current?.getBoundingClientRect();
    return { x: e.clientX - (r?.left ?? 0), y: e.clientY - (r?.top ?? 0) };
  };
  const sheetPoint = (px: Pt): Pt => toWorld(state.current.view, state.current.size, px.x, px.y);

  const press = useRef<{
    sx: number;
    sy: number;
    lx: number;
    ly: number;
    pan: boolean;
    moved: boolean;
  } | null>(null);

  const settle = useCallback(() => {
    clearTimeout(gestureTimer.current);
    gestureTimer.current = setTimeout(() => {
      const st = state.current;
      const g = st.gesture;
      if (!g) return;
      st.sent = { g: { ...g }, seq: st.seq };
      props.current.onViewChange({ ...g });
      // the picture stays as moved until the answer arrives (query() clears it)
    }, GESTURE_MS);
  }, []);

  /** Moves the view of the entered viewport by a factor and a shift; one command a moment after the last step. */
  const gesture = useCallback(
    (k: number, dx: number, dy: number) => {
      const st = state.current;
      const id = props.current.active;
      if (!id) return false;
      const g = st.gesture && st.gesture.id === id ? st.gesture : { id, k: 1, dx: 0, dy: 0 };
      // the zoom is about the middle of the frame: a shift already made scales with it
      st.gesture = { id, k: g.k * k, dx: g.dx * k + dx, dy: g.dy * k + dy };
      schedule();
      settle();
      return true;
    },
    [schedule, settle],
  );

  const enteredViewport = (): CadModel.LayoutViewport | null => {
    const id = props.current.active;
    return state.current.res?.viewports.find((v) => v.id === id) ?? null;
  };

  const onPointerDown = (e: RPointerEvent<HTMLCanvasElement>): void => {
    if (e.button !== 0 && e.button !== 1) return;
    props.current.onFocusRequest();
    e.currentTarget.setPointerCapture?.(e.pointerId);
    const q = local(e);
    const pan = e.button === 1 || props.current.spaceRef.current;
    if (pan) e.preventDefault();
    press.current = { sx: q.x, sy: q.y, lx: q.x, ly: q.y, pan, moved: false };
  };

  const onPointerMove = (e: RPointerEvent<HTMLCanvasElement>): void => {
    const q = local(e);
    const st = state.current;
    const w = sheetPoint(q);
    props.current.onCursor(w);
    const pr = press.current;
    if (!pr) return;
    if (Math.hypot(q.x - pr.sx, q.y - pr.sy) > DRAG_PX) pr.moved = true;
    if (!pr.pan) return;
    const v = enteredViewport();
    if (v && !v.locked && !props.current.readOnly && v.twist === 0 && st.res) {
      // a drag inside the entered viewport moves its content, in millimetres of sheet
      gesture(1, (q.x - pr.lx) / st.view.ppu, -(q.y - pr.ly) / st.view.ppu);
    } else {
      st.view = panBy(st.view, q.x - pr.lx, q.y - pr.ly);
      schedule();
    }
    pr.lx = q.x;
    pr.ly = q.y;
  };

  const onPointerUp = (e: RPointerEvent<HTMLCanvasElement>): void => {
    const pr = press.current;
    press.current = null;
    e.currentTarget.releasePointerCapture?.(e.pointerId);
    const st = state.current;
    if (pr?.pan && Math.abs(st.askedPpu - st.view.ppu) > 0) query();
    if (!pr || pr.pan || pr.moved) return;
    const w = sheetPoint(local(e));
    if (props.current.wantsPoint) return props.current.onPoint(w);
    const v = st.res ? viewportAt(st.res.viewports, w) : null;
    props.current.onSelect(v?.id ?? '');
  };

  const onDoubleClick = (e: React.MouseEvent<HTMLCanvasElement>): void => {
    if (props.current.wantsPoint) return;
    const st = state.current;
    const v = st.res ? viewportAt(st.res.viewports, sheetPoint(local(e))) : null;
    props.current.onActivate(v && !v.frame ? v.id : '');
  };

  // the wheel: zoom the sheet, or the view of the entered viewport when the pointer is over it
  useEffect(() => {
    const cv = canvas.current;
    if (!cv) return;
    const onWheel = (e: WheelEvent): void => {
      e.preventDefault();
      const st = state.current;
      const q = local(e);
      const unit = e.deltaMode === 1 ? 0.05 : 0.0015;
      const f = Math.min(2, Math.max(0.5, Math.exp(-e.deltaY * unit)));
      const v = enteredViewport();
      const over = v && st.res ? viewportAt(st.res.viewports, sheetPoint(q))?.id === v.id : false;
      if (v && over && !v.locked && !props.current.readOnly) {
        gesture(f, 0, 0);
        return;
      }
      st.view = zoomAt(st.view, st.size, q.x, q.y, f);
      schedule();
      // the picture is asked again once the scale settled
      clearTimeout(rescale.current);
      rescale.current = setTimeout(() => {
        const r = st.view.ppu / (st.askedPpu || 1);
        if (r > RESCALE || r < 1 / RESCALE) query();
      }, 200);
    };
    cv.addEventListener('wheel', onWheel, { passive: false });
    return () => {
      cv.removeEventListener('wheel', onWheel);
      clearTimeout(rescale.current);
    };
  }, [gesture, query, schedule]);
  return (
    <div className="cad-layout-stage" ref={holder} data-testid="cad-layout-stage">
      <canvas
        ref={canvas}
        className={'cad-layout-canvas' + (p.wantsPoint ? ' drawing' : '')}
        role="img"
        aria-label={t('office.cad.layout.canvasLabel', { name: p.layout.name })}
        onPointerDown={onPointerDown}
        onPointerMove={onPointerMove}
        onPointerUp={onPointerUp}
        onPointerCancel={onPointerUp}
        onPointerLeave={() => props.current.onCursor(null)}
        onMouseDown={(e) => {
          if (e.button === 1) e.preventDefault();
        }}
        onDoubleClick={onDoubleClick}
      />
    </div>
  );
}

/** "123.4, 56" for the status bar: a point of the sheet in millimetres. */
export const sheetCoords = (p: Pt): string => formatNum(p.x) + ', ' + formatNum(p.y);
