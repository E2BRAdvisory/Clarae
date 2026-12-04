import { describe, expect, it } from 'vitest';
import type { CadModel } from '../app/api';
import { bucket, paintPrims } from './paint';
import type { Theme } from './geometry';

type Prim = CadModel.RenderPrimitive;
const prim = (
  id: string,
  kind: string,
  pts: number[],
  style = 0,
  extra: Partial<Prim> = {},
): Prim => ({
  id,
  hash: 1,
  kind,
  pts,
  style,
  ...extra,
});
const theme: Theme = { bg: 'bg', fg: 'fg', grid: 'g', accent: 'a', danger: 'd', muted: 'm' };

/** A context that only counts what is called on it. */
function recorder() {
  const calls: Record<string, number> = {};
  const props: Record<string, unknown> = {};
  const ctx = new Proxy(
    {},
    {
      get:
        (_t, k: string) =>
        (...args: unknown[]) => {
          calls[k] = (calls[k] ?? 0) + 1;
          void args;
        },
      set: (_t, k: string, v: unknown) => {
        props[k] = v;
        return true;
      },
    },
  ) as unknown as CanvasRenderingContext2D;
  return { ctx, calls, props };
}

describe('bucket', () => {
  it('keeps fills, strokes by style and texts apart', () => {
    const b = bucket([
      [
        prim('a', 'line', [0, 0, 1, 1], 0),
        prim('a', 'fill', [0, 0, 1, 0, 1, 1], 1, { rings: [3] }),
      ],
      [
        prim('b', 'circle', [0, 0, 1], 2),
        prim('c', 'text', [0, 0, 2, 0, 1, 0, 0], 0, { text: 'x' }),
      ],
    ]);
    expect([...b.fills.keys()]).toEqual([1]);
    expect([...b.strokes.keys()].sort()).toEqual([0, 2]);
    expect(b.texts).toHaveLength(1);
  });
});

describe('paintPrims', () => {
  const v = { cx: 0, cy: 0, ppu: 1 };
  const size = { w: 100, h: 100 };
  const styles = [
    { color: 0xff0000, aci: 1, weight: 0 },
    { color: 0xffffff, aci: 7, weight: 0 },
  ];

  it('strokes all the lines of a style in one call, so 50k entities cost a few draws', () => {
    const many = Array.from({ length: 50000 }, (_, i) => [
      prim('e' + i, 'line', [i, 0, i, 5], i % 2),
    ]);
    const b = bucket(many);
    const { ctx, calls } = recorder();
    paintPrims(ctx, b, styles, v, size, theme);
    expect(calls['stroke']).toBe(2);
    expect(calls['moveTo']).toBe(50000);
  });

  it('paints color 7 in the theme foreground, the rest as RGB', () => {
    const b = bucket([[prim('a', 'line', [0, 0, 1, 1], 0)], [prim('b', 'line', [0, 0, 1, 1], 1)]]);
    const seen: unknown[] = [];
    const { ctx } = recorder();
    const spy = new Proxy(ctx, {
      set: (t, k: string, val: unknown) => {
        if (k === 'strokeStyle') seen.push(val);
        return Reflect.set(t, k, val);
      },
    });
    paintPrims(spy, b, styles, v, size, theme);
    expect(seen).toEqual(['#ff0000', 'fg']);
  });

  it('flips the arc sweep because the screen y goes down', () => {
    const b = bucket([[prim('a', 'arc', [0, 0, 10, 0, Math.PI / 2], 0)]]);
    const args: unknown[][] = [];
    const ctx = new Proxy(
      {},
      {
        get:
          (_t, k: string) =>
          (...a: unknown[]) => {
            if (k === 'arc') args.push(a);
          },
        set: () => true,
      },
    ) as unknown as CanvasRenderingContext2D;
    paintPrims(ctx, b, styles, v, size, theme);
    expect(args[0]).toEqual([50, 50, 10, -0, -Math.PI / 2, true]);
  });
});
