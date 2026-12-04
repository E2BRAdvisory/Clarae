// The scale at which a slide fits its container (the stage, a thumbnail, the presentation).
import { useEffect, useState, type RefObject } from 'react';

/** Used where nothing can be measured (tests, a container not laid out yet). */
const FALLBACK = 0.5;

export function fitScale(boxW: number, boxH: number, w: number, h: number, pad = 0): number {
  if (boxW <= 0 || boxH <= 0 || w <= 0 || h <= 0) return FALLBACK;
  const k = Math.min((boxW - pad) / w, (boxH - pad) / h);
  return Math.min(Math.max(k, 0.05), 4);
}

/** Follows the size of `ref` and returns the scale that fits a w x h slide in it. */
export function useFit(ref: RefObject<HTMLElement | null>, w: number, h: number, pad = 0): number {
  const [scale, setScale] = useState(FALLBACK);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const measure = (): void => setScale(fitScale(el.clientWidth, el.clientHeight, w, h, pad));
    measure();
    if (typeof ResizeObserver === 'undefined') return;
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, [ref, w, h, pad]);
  return scale;
}
