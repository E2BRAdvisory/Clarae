// The drawing canvas controller (ADR-0078 §3): two stacked canvases (the drawing, and an overlay for
// selection and rubber band), a render loop outside React that paints only when something changed,
// pan and zoom, and the viewport queries. While the view moves the drawing is either repainted from
// the cached primitives (small drawings) or the bitmap of the last paint is transformed (large ones),
// so a gesture costs no IPC and no vector repaint; a short while after it stops the cache is topped up
// with a query (the guard band makes most pans need none) and the vectors are painted sharp again.
import type { CadModel } from '../app/api';
import {
  fitBox,
  panBy,
  toScreen,
  toWorld,
  zoomAt,
  type Size,
  type Theme,
  type View,
} from './geometry';
import {
  bucket,
  emptyOverlay,
  paintGrid,
  paintOverlay,
  paintPrims,
  readTheme,
  type Buckets,
  type OverlayState,
} from './paint';
import { Scene } from './scene';

/** Quiet time after the last pan or zoom step before the cache is topped up and the paint is sharp. */
export const SETTLE_MS = 140;
/** Above this many primitives a gesture transforms the last bitmap instead of repainting. */
export const BITMAP_THRESHOLD = 8000;
const MAX_HISTORY = 30;

export interface ViewportQuery {
  minX: number;
  minY: number;
  maxX: number;
  maxY: number;
  pixelsPerUnit: number;
  known: Record<string, number>;
}

export interface ViewportOptions {
  /** Asks the engine (api.cad.queryViewport with the session). */
  query: (q: ViewportQuery) => Promise<CadModel.ViewportResult>;
  /** The view changed (zoom label, status bar). */
  onView?: (v: View) => void;
  /** The cache changed (truncation banner, extents). */
  onData?: () => void;
  onError?: (e: unknown) => void;
}

const sameView = (a: View, b: View): boolean => a.cx === b.cx && a.cy === b.cy && a.ppu === b.ppu;

export class Viewport {
  readonly scene = new Scene();
  view: View = { cx: 0, cy: 0, ppu: 1 };
  size: Size = { w: 0, h: 0 };
  overlay: OverlayState = emptyOverlay();
  gridOn = true;

  private readonly base: HTMLCanvasElement;
  private readonly over: HTMLCanvasElement;
  private baseCtx: CanvasRenderingContext2D | null = null;
  private overCtx: CanvasRenderingContext2D | null = null;
  private dpr = 1;
  private raf = 0;
  private baseDirty = true;
  private overDirty = true;
  private moving = false;
  private settleTimer: ReturnType<typeof setTimeout> | undefined;
  private snapshot: HTMLCanvasElement | null = null;
  private snapView: View | null = null;
  private paintedView: View | null = null;
  private buckets: Buckets | null = null;
  private bucketRev = -1;
  private theme: Theme | null = null;
  private inflight = false;
  private again = false;
  private disposed = false;
  /** The first query has been asked for: before it, a resize must not start one (the view is not set). */
  private started = false;
  private observers: (() => void)[] = [];
  /** The views before the last jumps (zoom previous); a pan or zoom gesture is one step. */
  private history: View[] = [];
  private restoring = false;

  constructor(
    base: HTMLCanvasElement,
    over: HTMLCanvasElement,
    private readonly opts: ViewportOptions,
  ) {
    this.base = base;
    this.over = over;
    this.baseCtx = ctxOf(base);
    this.overCtx = ctxOf(over);
    this.watchTheme();
  }

  /** Sets the canvas size in CSS pixels and the device pixel ratio. */
  resize(w: number, h: number, dpr = 1): void {
    this.size = { w: Math.max(0, w), h: Math.max(0, h) };
    const grown = this.size.w > 0 && this.started;
    this.dpr = dpr || 1;
    for (const c of [this.base, this.over]) {
      c.width = Math.max(1, Math.round(this.size.w * this.dpr));
      c.height = Math.max(1, Math.round(this.size.h * this.dpr));
    }
    this.snapshot = null;
    this.baseDirty = this.overDirty = true;
    this.schedule();
    if (grown) this.settled();
  }

  /** The drawing point under a pixel of the canvas. */
  toWorld(sx: number, sy: number): { x: number; y: number } {
    return toWorld(this.view, this.size, sx, sy);
  }

  toScreen(p: { x: number; y: number }): { x: number; y: number } {
    return toScreen(this.view, this.size, p);
  }

  /** Replaces the view (a fit, a restored one). */
  setView(v: View): void {
    this.moveTo(v);
  }

  pan(dxPx: number, dyPx: number): void {
    this.moveTo(panBy(this.view, dxPx, dyPx));
  }

  zoom(sx: number, sy: number, factor: number): void {
    this.moveTo(zoomAt(this.view, this.size, sx, sy, factor));
  }

  /** "Zoom extents": the whole drawing, from the extents the engine reported. */
  fit(): void {
    this.moveTo(fitBox(this.scene.extents, this.size));
  }

  /** "Zoom window": the box fills the canvas. */
  zoomToBox(b: { minX: number; minY: number; maxX: number; maxY: number }): void {
    this.moveTo(fitBox({ valid: true, ...b }, this.size, 0.02));
  }

  /** "Zoom previous": the view before the last gesture; false when there is none. */
  previous(): boolean {
    const v = this.history.pop();
    if (!v) return false;
    this.restoring = true;
    try {
      this.moveTo(v);
    } finally {
      this.restoring = false;
    }
    return true;
  }

  /**
   * The picture of what is on the canvas (the drawing, not the grid, the selection or the marks) as
   * base64 PNG on the theme's background. Throws when the canvas cannot draw (no 2D context).
   */
  exportPNG(): string {
    const c = document.createElement('canvas');
    c.width = this.base.width;
    c.height = this.base.height;
    const ctx = ctxOf(c);
    if (!ctx) throw new Error('png-unavailable: the canvas cannot draw');
    const theme = this.currentTheme();
    ctx.setTransform(this.dpr, 0, 0, this.dpr, 0, 0);
    ctx.fillStyle = theme.bg;
    ctx.fillRect(0, 0, this.size.w, this.size.h);
    paintPrims(
      ctx,
      bucket(this.scene.prims.values()),
      this.scene.styles,
      this.view,
      this.size,
      theme,
    );
    const url = c.toDataURL('image/png');
    return url.slice(url.indexOf(',') + 1);
  }

  setGrid(on: boolean): void {
    this.gridOn = on;
    this.baseDirty = true;
    this.snapshot = null;
    this.schedule();
  }

  /** Repaints the drawing after the cache changed. */
  invalidate(): void {
    this.baseDirty = true;
    this.overDirty = true;
    this.schedule();
  }

  /** Repaints only the overlay (selection, rubber band, snap marker). */
  invalidateOverlay(): void {
    this.overDirty = true;
    this.schedule();
  }

  private moveTo(v: View): void {
    if (sameView(v, this.view)) return;
    if (!this.moving && !this.restoring && this.started) {
      this.history.push(this.view);
      if (this.history.length > MAX_HISTORY) this.history.shift();
    }
    if (!this.moving && this.scene.count() > BITMAP_THRESHOLD) this.takeSnapshot();
    this.moving = true;
    this.view = v;
    this.baseDirty = this.overDirty = true;
    this.schedule();
    this.opts.onView?.(v);
    clearTimeout(this.settleTimer);
    this.settleTimer = setTimeout(() => this.settled(), SETTLE_MS);
  }

  private settled(): void {
    this.moving = false;
    this.snapshot = null;
    this.baseDirty = true;
    this.schedule();
    if (this.size.w > 0 && this.scene.needsQuery(this.view, this.size)) void this.queryNow();
  }

  /** Tops up the cache for the window now (the first paint, after a patch that cleared it). */
  async queryNow(): Promise<void> {
    this.started = true;
    if (this.inflight) {
      this.again = true;
      return;
    }
    this.inflight = true;
    try {
      do {
        this.again = false;
        if (this.size.w <= 0 || this.disposed) break;
        const view = this.view;
        const box = this.scene.queryBox(view, this.size);
        const stamp = this.scene.stamp();
        const res = await this.opts.query({
          minX: box.minX,
          minY: box.minY,
          maxX: box.maxX,
          maxY: box.maxY,
          pixelsPerUnit: view.ppu,
          known: this.scene.known(),
        });
        if (this.disposed) return;
        if (!this.scene.apply(res, box, view.ppu, stamp)) this.again = true;
        else {
          this.invalidate();
          this.opts.onData?.();
          // the window moved while the engine worked: the answer may not cover it
          if (!sameView(view, this.view) && this.scene.needsQuery(this.view, this.size))
            this.again = true;
        }
      } while (this.again);
    } catch (e) {
      this.opts.onError?.(e);
    } finally {
      this.inflight = false;
    }
  }

  private takeSnapshot(): void {
    if (!this.paintedView || !this.baseCtx) return;
    const c = document.createElement('canvas');
    c.width = this.base.width;
    c.height = this.base.height;
    c.getContext('2d')?.drawImage(this.base, 0, 0);
    this.snapshot = c;
    this.snapView = this.paintedView;
  }

  private schedule(): void {
    if (this.raf || this.disposed) return;
    this.raf = requestAnimationFrame(() => {
      this.raf = 0;
      this.frame();
    });
  }

  private frame(): void {
    if (this.disposed) return;
    if (this.baseDirty) {
      this.baseDirty = false;
      if (this.snapshot && this.snapView) this.paintSnapshot(this.snapshot, this.snapView);
      else this.paintBase();
    }
    if (this.overDirty) {
      this.overDirty = false;
      this.paintOver();
    }
  }

  private currentTheme(): Theme {
    this.theme ??= readTheme(this.base);
    return this.theme;
  }

  private paintBase(): void {
    const ctx = this.baseCtx;
    if (!ctx) return;
    const { w, h } = this.size;
    const theme = this.currentTheme();
    ctx.setTransform(this.dpr, 0, 0, this.dpr, 0, 0);
    ctx.fillStyle = theme.bg;
    ctx.fillRect(0, 0, w, h);
    if (this.gridOn) paintGrid(ctx, this.view, this.size, theme);
    if (this.bucketRev !== this.scene.revision || !this.buckets) {
      this.buckets = bucket(this.scene.prims.values());
      this.bucketRev = this.scene.revision;
    }
    paintPrims(ctx, this.buckets, this.scene.styles, this.view, this.size, theme);
    this.paintedView = this.view;
  }

  private paintSnapshot(snap: HTMLCanvasElement, at: View): void {
    const ctx = this.baseCtx;
    if (!ctx) return;
    const { w, h } = this.size;
    ctx.setTransform(this.dpr, 0, 0, this.dpr, 0, 0);
    ctx.fillStyle = this.currentTheme().bg;
    ctx.fillRect(0, 0, w, h);
    const k = this.view.ppu / at.ppu;
    const tl = toScreen(this.view, this.size, toWorld(at, this.size, 0, 0));
    ctx.drawImage(snap, 0, 0, snap.width, snap.height, tl.x, tl.y, w * k, h * k);
  }

  private paintOver(): void {
    const ctx = this.overCtx;
    if (!ctx) return;
    ctx.setTransform(this.dpr, 0, 0, this.dpr, 0, 0);
    ctx.clearRect(0, 0, this.size.w, this.size.h);
    paintOverlay(
      ctx,
      this.overlay,
      (ids) => this.scene.of(ids),
      this.view,
      this.size,
      this.currentTheme(),
    );
  }

  /** The theme tokens changed (light and dark): colors are read again on the next paint. */
  private watchTheme(): void {
    const refresh = (): void => {
      this.theme = null;
      this.baseDirty = this.overDirty = true;
      this.snapshot = null;
      this.schedule();
    };
    if (typeof MutationObserver !== 'undefined') {
      const mo = new MutationObserver(refresh);
      mo.observe(document.documentElement, { attributes: true });
      this.observers.push(() => mo.disconnect());
    }
    if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
      const mq = window.matchMedia('(prefers-color-scheme: dark)');
      mq.addEventListener?.('change', refresh);
      this.observers.push(() => mq.removeEventListener?.('change', refresh));
    }
  }

  dispose(): void {
    this.disposed = true;
    if (this.raf) cancelAnimationFrame(this.raf);
    this.raf = 0;
    clearTimeout(this.settleTimer);
    for (const off of this.observers) off();
    this.observers = [];
    this.snapshot = null;
  }
}

function ctxOf(c: HTMLCanvasElement): CanvasRenderingContext2D | null {
  try {
    return c.getContext('2d');
  } catch {
    return null;
  }
}
