// The arithmetic of the axes of a chart (ADR-0081): "round" tick values, a linear or logarithmic scale
// and the reduction of a long series to one pair of points (the lowest and the highest) per pixel column.
// No DOM and no React.

/** A "nice" number near `x`: 1, 2, 5 or 10 times a power of ten. `round` picks the nearest, else the next up. */
export function niceNumber(x: number, round: boolean): number {
  if (!(x > 0) || !Number.isFinite(x)) return 1;
  const exp = Math.floor(Math.log10(x));
  const f = x / 10 ** exp;
  let nf: number;
  if (round) nf = f < 1.5 ? 1 : f < 3 ? 2 : f < 7 ? 5 : 10;
  else nf = f <= 1 ? 1 : f <= 2 ? 2 : f <= 5 ? 5 : 10;
  return nf * 10 ** exp;
}

export interface Ticks {
  min: number;
  max: number;
  step: number;
  values: number[];
}

/** Round tick values that cover [min, max], about `count` of them. A fixed bound is kept as it is. */
export function niceTicks(
  min: number,
  max: number,
  count: number,
  fixed: { min?: number | undefined; max?: number | undefined } = {},
): Ticks {
  let lo = fixed.min ?? min;
  let hi = fixed.max ?? max;
  if (!Number.isFinite(lo) || !Number.isFinite(hi)) {
    lo = 0;
    hi = 1;
  }
  if (hi < lo) [lo, hi] = [hi, lo];
  if (hi === lo) {
    // a flat series: a unit of room around it (or above it when it is zero)
    if (lo === 0) hi = 1;
    else {
      const pad = Math.abs(lo) * 0.1 || 1;
      if (fixed.min === undefined) lo -= pad;
      if (fixed.max === undefined) hi += pad;
    }
  }
  const step = niceNumber(niceNumber(hi - lo, false) / Math.max(1, count - 1), true);
  const from = fixed.min ?? Math.floor(lo / step + 1e-9) * step;
  const to = fixed.max ?? Math.ceil(hi / step - 1e-9) * step;
  const values: number[] = [];
  const n = Math.min(200, Math.round((to - from) / step));
  for (let i = 0; i <= n; i++) values.push(round(from + i * step, step));
  if (values.length === 1) values.push(round(from + step, step));
  return { min: from, max: to, step, values };
}

/** Removes the floating point dust a repeated sum leaves (0.30000000000000004). */
function round(v: number, step: number): number {
  const digits = Math.max(0, 2 - Math.floor(Math.log10(step)));
  return Number(v.toFixed(Math.min(12, digits)));
}

/** Ticks of a logarithmic axis: the powers of ten around the data. */
export function logTicks(min: number, max: number): Ticks {
  const lo = Math.floor(Math.log10(Math.max(min, 1e-300)));
  const hi = Math.max(lo + 1, Math.ceil(Math.log10(Math.max(max, 1e-300))));
  const values: number[] = [];
  for (let e = lo; e <= hi && values.length < 40; e++) values.push(10 ** e);
  return { min: 10 ** lo, max: 10 ** hi, step: 10, values };
}

export interface Scale {
  /** The position along the axis, in pixels, of a value (from `from` at the min to `to` at the max). */
  at: (v: number) => number;
  min: number;
  max: number;
}

export function linearScale(min: number, max: number, from: number, to: number): Scale {
  const span = max - min || 1;
  return { at: (v) => from + ((v - min) / span) * (to - from), min, max };
}

export function logScale(min: number, max: number, from: number, to: number): Scale {
  const a = Math.log10(min);
  const span = Math.log10(max) - a || 1;
  return {
    at: (v) => from + ((Math.log10(Math.max(v, min)) - a) / span) * (to - from),
    min,
    max,
  };
}

export interface Point {
  i: number;
  v: number | null;
}

/**
 * Reduces a series of more than `limit` points to the lowest and highest of each of `columns` slices
 * (in their order), so a line of 100,000 points costs a few thousand and keeps its peaks. A series
 * that fits is returned as it is. Blank points (null) are kept as the gaps they are.
 */
export function reduceSeries(
  values: readonly (number | null)[],
  columns: number,
  limit = 5000,
): Point[] {
  const n = values.length;
  if (n <= limit) return values.map((v, i) => ({ i, v }));
  const cols = Math.max(1, Math.floor(columns));
  const out: Point[] = [];
  for (let c = 0; c < cols; c++) {
    const from = Math.floor((c * n) / cols);
    const to = Math.max(from + 1, Math.floor(((c + 1) * n) / cols));
    let lo = -1;
    let hi = -1;
    let blank = -1;
    for (let i = from; i < to; i++) {
      const v = values[i];
      if (v === null || v === undefined || !Number.isFinite(v)) {
        if (blank < 0) blank = i;
        continue;
      }
      if (lo < 0 || v < (values[lo] as number)) lo = i;
      if (hi < 0 || v > (values[hi] as number)) hi = i;
    }
    if (lo < 0) {
      if (blank >= 0) out.push({ i: blank, v: null });
      continue;
    }
    const pair = lo <= hi ? [lo, hi] : [hi, lo];
    out.push({ i: pair[0] as number, v: values[pair[0] as number] ?? null });
    if (pair[1] !== pair[0])
      out.push({ i: pair[1] as number, v: values[pair[1] as number] ?? null });
  }
  return out;
}
