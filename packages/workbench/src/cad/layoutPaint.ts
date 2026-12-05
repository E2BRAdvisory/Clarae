// Canvas painting of a layout (ADR-0084): the sheet and its printable area, the model seen through each
// viewport (clipped to its frame, and during a pan or zoom inside it moved by the gesture's transform),
// the primitives of the sheet over them, the frame of the selected viewport and the rubber band of a tool.
// The units are millimetres of paper, y up; the view is the one of geometry.ts. No state here.
import type { CadModel } from '../app/api';
import { toScreen, type Size, type Theme, type View } from './geometry';
import { bucket, emptyOverlay, paintOverlay, paintPrims, readTheme, type Buckets } from './paint';
import { rectOf, type LayoutInfo } from './layout';
import type { Shape } from './tools';

export interface LayoutTheme extends Theme {
  /** The sheet itself and what lies around it. */
  paper: string;
  desk: string;
}

/** The colors of the tokens now (they change with the theme): the paper is the editor's background. */
export function readLayoutTheme(el: Element): LayoutTheme {
  const th = readTheme(el);
  const cs = getComputedStyle(el);
  const v = (name: string): string => cs.getPropertyValue(name).trim();
  return { ...th, paper: th.bg, desk: v('--bg-secondary') || th.grid };
}

/** The sheet's primitives and each viewport's, batched by style once per answer. */
export interface LayoutBuckets {
  sheet: Buckets;
  viewports: Map<string, Buckets>;
}

export function bucketsOf(res: CadModel.LayoutResult): LayoutBuckets {
  const viewports = new Map<string, Buckets>();
  for (const v of res.viewports) viewports.set(v.id, bucket([v.primitives]));
  return { sheet: bucket([res.primitives]), viewports };
}

/** A pan or zoom inside a viewport that was not sent yet: scale about the frame's middle, then shift (mm). */
export interface ViewGesture {
  id: string;
  k: number;
  dx: number;
  dy: number;
}

/**
 * What is left of a gesture once part of it was sent and the engine answered: the gesture is the scale k about
 * the middle of the frame and then the shift d, so the steps made after the send are the k and d that, put after
 * the sent ones, give the whole. Null when nothing was made since (or the gesture was of another viewport).
 */
export function gestureAfter(whole: ViewGesture | null, sent: ViewGesture): ViewGesture | null {
  if (!whole || whole.id !== sent.id) return null;
  const k = whole.k / sent.k;
  const dx = whole.dx - k * sent.dx;
  const dy = whole.dy - k * sent.dy;
  const eps = 1e-9;
  return Math.abs(k - 1) < eps && Math.abs(dx) < eps && Math.abs(dy) < eps
    ? null
    : { id: whole.id, k, dx, dy };
}

export interface LayoutPaint {
  res: CadModel.LayoutResult | null;
  buckets: LayoutBuckets | null;
  layout: LayoutInfo;
  view: View;
  size: Size;
  theme: LayoutTheme;
  selected: string;
  active: string;
  gesture: ViewGesture | null;
  preview: Shape[];
}

function clipPath(
  ctx: CanvasRenderingContext2D,
  v: CadModel.LayoutViewport,
  view: View,
  size: Size,
): void {
  const pts = v.clip && v.clip.length >= 6 ? v.clip : null;
  ctx.beginPath();
  if (pts) {
    for (let i = 0; i + 1 < pts.length; i += 2) {
      const p = toScreen(view, size, { x: pts[i] ?? 0, y: pts[i + 1] ?? 0 });
      if (i === 0) ctx.moveTo(p.x, p.y);
      else ctx.lineTo(p.x, p.y);
    }
    ctx.closePath();
    return;
  }
  const r = rectOf(v);
  if (!r) return;
  const a = toScreen(view, size, { x: r.x1, y: r.y2 });
  const b = toScreen(view, size, { x: r.x2, y: r.y1 });
  ctx.rect(a.x, a.y, b.x - a.x, b.y - a.y);
}

export function paintLayout(ctx: CanvasRenderingContext2D, p: LayoutPaint): void {
  const { view, size, theme, layout } = p;
  ctx.fillStyle = theme.desk;
  ctx.fillRect(0, 0, size.w, size.h);
  // the sheet, with a hairline where it ends
  const a = toScreen(view, size, { x: 0, y: layout.paper.h });
  const b = toScreen(view, size, { x: layout.paper.w, y: 0 });
  ctx.fillStyle = theme.paper;
  ctx.fillRect(a.x, a.y, b.x - a.x, b.y - a.y);
  ctx.strokeStyle = theme.grid;
  ctx.lineWidth = 1;
  ctx.setLineDash([]);
  ctx.strokeRect(a.x + 0.5, a.y + 0.5, b.x - a.x, b.y - a.y);
  // the printable area, dashed
  const m = layout.paper.margins;
  const pa = toScreen(view, size, { x: m.l, y: layout.paper.h - m.t });
  const pb = toScreen(view, size, { x: layout.paper.w - m.r, y: m.b });
  if (pb.x > pa.x && pb.y > pa.y) {
    ctx.strokeStyle = theme.muted;
    ctx.setLineDash([4, 4]);
    ctx.strokeRect(pa.x + 0.5, pa.y + 0.5, pb.x - pa.x, pb.y - pa.y);
    ctx.setLineDash([]);
  }
  const res = p.res;
  const bk = p.buckets;
  if (res && bk) {
    for (const v of res.viewports) {
      const vb = bk.viewports.get(v.id);
      if (!vb || v.system || v.frame || !v.on) continue;
      ctx.save();
      clipPath(ctx, v, view, size);
      ctx.clip();
      const g = p.gesture && p.gesture.id === v.id ? p.gesture : null;
      let vv = view;
      if (g) {
        // a pan or zoom under way: the content is the answer of the engine moved by the gesture, on the
        // screen, so the view is shifted and scaled about the middle of the frame
        const r = rectOf(v);
        if (r) {
          const cx = (r.x1 + r.x2) / 2;
          const cy = (r.y1 + r.y2) / 2;
          vv = {
            cx: cx + (view.cx - cx - g.dx) / g.k,
            cy: cy + (view.cy - cy - g.dy) / g.k,
            ppu: view.ppu * g.k,
          };
        }
      }
      paintPrims(ctx, vb, res.styles, vv, size, theme);
      ctx.restore();
    }
    paintPrims(ctx, bk.sheet, res.styles, view, size, theme);
    const sel = res.viewports.find((v) => v.id === p.selected);
    if (sel) {
      ctx.save();
      clipPath(ctx, sel, view, size);
      ctx.strokeStyle = theme.accent;
      ctx.lineWidth = 2.5;
      ctx.setLineDash(p.active === sel.id ? [] : [6, 3]);
      ctx.stroke();
      ctx.restore();
    }
  }
  if (p.preview.length)
    paintOverlay(ctx, { ...emptyOverlay(), preview: p.preview }, () => [], view, size, theme);
}
