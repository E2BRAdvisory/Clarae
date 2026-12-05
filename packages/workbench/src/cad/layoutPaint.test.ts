import { describe, expect, it } from 'vitest';
import type { CadModel } from '../app/api';
import { bucketsOf, gestureAfter, paintLayout, type LayoutTheme } from './layoutPaint';
import type { LayoutInfo } from './layout';

const theme: LayoutTheme = {
  bg: '#fff',
  fg: '#000',
  grid: '#ccc',
  accent: '#00f',
  danger: '#f00',
  muted: '#888',
  paper: '#fff',
  desk: '#eee',
};
const layout = {
  name: 'L',
  paper: { w: 100, h: 50, units: 1, margins: { l: 5, b: 5, r: 5, t: 5 } },
} as LayoutInfo;

/** A context that records the calls it gets (name and the arguments that matter here). */
function recorder() {
  const calls: string[] = [];
  const ctx = new Proxy(
    {},
    {
      get: (_t, name: string) => {
        if (name === 'measureText') return () => ({ width: 10 });
        return (...a: unknown[]) => {
          calls.push(
            name +
              (name === 'fillRect' || name === 'strokeRect'
                ? ':' + a.map((x) => Math.round(Number(x))).join(',')
                : ''),
          );
        };
      },
      set: () => true,
    },
  ) as unknown as CanvasRenderingContext2D;
  return { ctx, calls };
}

const vp = (extra: Partial<CadModel.LayoutViewport> = {}) =>
  ({
    id: 'V2',
    number: 2,
    layer: '0',
    rect: [10, 10, 60, 40],
    center: [0, 0],
    height: 10,
    twist: 0,
    scale: 1,
    on: true,
    primitives: [{ id: 'E', hash: 1, kind: 'line', pts: [0, 0, 5, 5], style: 0 }],
    ...extra,
  }) as CadModel.LayoutViewport;
const result = (vps: CadModel.LayoutViewport[]) =>
  ({
    layout,
    primitives: [
      {
        id: 'V2',
        hash: 1,
        kind: 'polyline',
        pts: [10, 10, 60, 10, 60, 40, 10, 40],
        closed: true,
        style: 0,
      },
    ],
    visible: [],
    viewports: vps,
    styles: [{ color: 0xffffff, aci: 7, weight: 0 }],
  }) as unknown as CadModel.LayoutResult;

const paint = (res: CadModel.LayoutResult | null, extra: Record<string, unknown> = {}) => {
  const { ctx, calls } = recorder();
  paintLayout(ctx, {
    res,
    buckets: res ? bucketsOf(res) : null,
    layout,
    view: { cx: 50, cy: 25, ppu: 4 },
    size: { w: 400, h: 200 },
    theme,
    selected: '',
    active: '',
    gesture: null,
    preview: [],
    ...extra,
  });
  return calls;
};

describe('paintLayout', () => {
  it('paints the desk, the sheet and the dashed printable area, with nothing else before the answer', () => {
    const calls = paint(null);
    // the desk is the whole canvas, the sheet 400 x 200 pixels at 4 px per millimetre
    expect(calls[0]).toBe('fillRect:0,0,400,200');
    expect(calls).toContain('fillRect:0,0,400,200');
    expect(calls.filter((c) => c.startsWith('strokeRect')).length).toBe(2);
    expect(calls).not.toContain('clip');
  });

  it('clips each viewport to its frame before painting the model through it', () => {
    const calls = paint(result([vp()]));
    const clip = calls.indexOf('clip');
    expect(clip).toBeGreaterThan(0);
    expect(calls.indexOf('save')).toBeLessThan(clip);
    expect(calls.slice(clip).includes('stroke')).toBe(true);
    expect(calls.lastIndexOf('restore')).toBeGreaterThan(clip);
  });

  it('paints a frame, a viewport that is off and the system one without the model', () => {
    for (const v of [vp({ frame: true }), vp({ on: false }), vp({ system: true })])
      expect(paint(result([v]))).not.toContain('clip');
  });

  it('marks the selected viewport with its frame, and moves the content of one being panned', () => {
    const selected = paint(result([vp()]), { selected: 'V2' });
    const plain = paint(result([vp()]));
    // the frame is one more path stroked
    expect(selected.filter((c) => c === 'stroke').length).toBe(
      plain.filter((c) => c === 'stroke').length + 1,
    );
    expect(selected.filter((c) => c === 'clip').length).toBe(1);
    expect(paint(result([vp()]), { gesture: { id: 'V2', k: 2, dx: 3, dy: -1 } })).toContain('clip');
  });
});

describe('gestureAfter', () => {
  const sent = { id: 'V2', k: 2, dx: 3, dy: -1 };
  it('keeps the steps made after what was sent, and nothing when there were none', () => {
    expect(gestureAfter(sent, sent)).toBeNull();
    expect(gestureAfter(null, sent)).toBeNull();
    expect(gestureAfter({ ...sent, id: 'V3' }, sent)).toBeNull();
    // a zoom by 1.5 and a shift of (2, 0) after the sent ones: the whole is k 3, d = 1.5 * (3, -1) + (2, 0)
    const whole = { id: 'V2', k: 3, dx: 1.5 * 3 + 2, dy: 1.5 * -1 };
    const rest = gestureAfter(whole, sent);
    expect(rest?.k).toBeCloseTo(1.5);
    expect(rest?.dx).toBeCloseTo(2);
    expect(rest?.dy).toBeCloseTo(0);
  });
});
