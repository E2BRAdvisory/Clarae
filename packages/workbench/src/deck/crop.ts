// Cropping a picture on the stage (ADR-0080): dragging a side or a corner of the frame cuts the picture there
// (or gives back what was cut) and moves the frame with it, so that the part of the picture that stays does not
// move or change scale. Pure functions on the model; the stage turns a drag into one undo step.
import { SIGN, type Handle } from './geometry';
import type { Transform } from './model';

/** Crop of each side, in thousandths of a percent of the picture. */
export interface Crop {
  l: number;
  t: number;
  r: number;
  b: number;
}

export const NO_CROP: Crop = { l: 0, t: 0, r: 0, b: 0 };

/** Every side leaves at least 2% of the picture visible. */
const MIN_VISIBLE = 0.02;
const MIN_EMU = 12700;

const sideX = (handle: Handle, flipH: boolean): 'l' | 'r' | null => {
  const [sx] = SIGN[handle];
  if (sx === 0) return null;
  return sx < 0 !== flipH ? 'l' : 'r';
};
const sideY = (handle: Handle, flipV: boolean): 't' | 'b' | null => {
  const [, sy] = SIGN[handle];
  if (sy === 0) return null;
  return sy < 0 !== flipV ? 't' : 'b';
};

/**
 * The frame and the crop after dragging `handle` by (dx, dy) in slide space (EMU). The drag is taken in the
 * frame's own axes (a rotated picture is cut along its sides); a flipped picture is cut at the side that
 * shows at the handle. A side cannot be given back more than the picture has been cut there.
 */
export function cropByHandle(
  frame: Transform,
  crop: Crop,
  handle: Handle,
  dx: number,
  dy: number,
): { xfrm: Transform; crop: Crop } {
  const [sx, sy] = SIGN[handle];
  const a = ((frame.rot ?? 0) / 60000) * (Math.PI / 180);
  const cos = Math.cos(a);
  const sin = Math.sin(a);
  const ldx = dx * cos + dy * sin;
  const ldy = -dx * sin + dy * cos;
  const next: Crop = { ...crop };

  const axis = (
    size: number,
    delta: number,
    sign: number,
    lo: 'l' | 't',
    hi: 'r' | 'b',
    side: 'l' | 'r' | 't' | 'b' | null,
  ): number => {
    if (sign === 0 || side === null || size <= 0) return size;
    const visible = 1 - (crop[lo] + crop[hi]) / 100000;
    if (visible <= 0) return size;
    // the side cannot be cut under MIN_VISIBLE of the picture, nor given back beyond what was cut
    const max = size * (1 + crop[side] / 100000 / visible);
    const min = Math.max(MIN_EMU, (size * MIN_VISIBLE) / visible);
    const w = Math.min(max, Math.max(Math.min(min, size), size + sign * delta));
    next[side] = Math.max(0, Math.round(crop[side] + (1 - w / size) * visible * 100000));
    return w;
  };

  const w = axis(frame.cx, ldx, sx, 'l', 'r', sideX(handle, !!frame.flipH));
  const h = axis(frame.cy, ldy, sy, 't', 'b', sideY(handle, !!frame.flipV));
  const lx = (sx * (w - frame.cx)) / 2;
  const ly = (sy * (h - frame.cy)) / 2;
  const ccx = frame.x + frame.cx / 2 + lx * cos - ly * sin;
  const ccy = frame.y + frame.cy / 2 + lx * sin + ly * cos;
  return {
    xfrm: {
      ...frame,
      x: Math.round(ccx - w / 2),
      y: Math.round(ccy - h / 2),
      cx: Math.round(w),
      cy: Math.round(h),
    },
    crop: next,
  };
}

/** Whether a crop cuts nothing. */
export const isNoCrop = (c: Crop): boolean => c.l === 0 && c.t === 0 && c.r === 0 && c.b === 0;
