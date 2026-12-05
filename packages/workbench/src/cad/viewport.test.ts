import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { CadModel } from '../app/api';
import { SETTLE_MS, Viewport, type ViewportQuery } from './viewport';

const ext = { valid: true, minX: 0, minY: 0, maxX: 100, maxY: 100 };
const answer = (ids: string[]): CadModel.ViewportResult =>
  ({
    primitives: ids.map((id) => ({ id, hash: 1, kind: 'line', pts: [0, 0, 1, 1], style: 0 })),
    visible: ids,
    styles: [{ color: 1, aci: 1, weight: 0 }],
    extents: ext,
  }) as unknown as CadModel.ViewportResult;

let queries: ViewportQuery[];
let reply: (q: ViewportQuery) => Promise<CadModel.ViewportResult>;

function make(opts: { onError?: (e: unknown) => void } = {}) {
  const base = document.createElement('canvas');
  const over = document.createElement('canvas');
  const v = new Viewport(base, over, {
    query: (q) => {
      queries.push(q);
      return reply(q);
    },
    ...opts,
  });
  v.resize(800, 600, 1);
  return v;
}

beforeEach(() => {
  vi.useFakeTimers();
  // jsdom has no canvas: the controller must run (cache, queries, view) without a context
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null);
  queries = [];
  reply = () => Promise.resolve(answer(['a']));
});
afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe('Viewport', () => {
  it('asks for the window with its guard band, at the current scale', async () => {
    const v = make();
    v.setView({ cx: 0, cy: 0, ppu: 2 });
    await v.queryNow();
    expect(queries).toHaveLength(1);
    const q = queries[0] as ViewportQuery;
    expect(q.pixelsPerUnit).toBe(2);
    // window is 400 x 300 units; the guard adds half of each on every side
    expect(q.maxX).toBe(200 + 200);
    expect(q.minY).toBe(-150 - 150);
    expect(q.known).toEqual({});
    expect(v.scene.known()).toEqual({ a: 1 });
    v.dispose();
  });

  it('sends the hashes it holds on the next query', async () => {
    const v = make();
    await v.queryNow();
    reply = () => Promise.resolve(answer(['a']));
    await v.queryNow();
    expect((queries[1] as ViewportQuery).known).toEqual({ a: 1 });
    v.dispose();
  });

  it('does not ask again for a pan inside the guard band, and asks once after a long one', async () => {
    const v = make();
    v.setView({ cx: 0, cy: 0, ppu: 1 });
    await v.queryNow();
    queries.length = 0;

    v.pan(-50, 0); // 50 px: well inside the band
    await vi.advanceTimersByTimeAsync(SETTLE_MS + 10);
    expect(queries).toHaveLength(0);

    for (let i = 0; i < 10; i++) v.pan(-200, 0); // a gesture of many steps, far outside
    expect(queries).toHaveLength(0); // no IPC during the gesture
    await vi.advanceTimersByTimeAsync(SETTLE_MS + 10);
    expect(queries).toHaveLength(1);
    v.dispose();
  });

  it('asks again after a zoom that changes the scale a lot', async () => {
    const v = make();
    await v.queryNow();
    queries.length = 0;
    v.zoom(400, 300, 4);
    await vi.advanceTimersByTimeAsync(SETTLE_MS + 10);
    expect(queries).toHaveLength(1);
    expect((queries[0] as ViewportQuery).pixelsPerUnit).toBe(4);
    v.dispose();
  });

  it('throws away an answer a patch overtook and asks again', async () => {
    const v = make();
    let release: (r: CadModel.ViewportResult) => void = () => undefined;
    reply = () => new Promise((r) => (release = r));
    const first = v.queryNow();
    v.scene.patch({
      upserted: [],
      deleted: [],
      styles: [],
      extents: ext,
    });
    reply = () => Promise.resolve(answer(['fresh']));
    release(answer(['stale']));
    await first;
    expect(queries).toHaveLength(2);
    expect([...v.scene.prims.keys()]).toEqual(['fresh']);
    v.dispose();
  });

  it('reports an engine error and keeps working', async () => {
    const onError = vi.fn();
    const v = make({ onError });
    reply = () => Promise.reject(new Error('no-session: closed'));
    await v.queryNow();
    expect(onError).toHaveBeenCalledOnce();
    reply = () => Promise.resolve(answer(['a']));
    await v.queryNow();
    expect(v.scene.count()).toBe(1);
    v.dispose();
  });

  it('fits the extents the engine reported', () => {
    const v = make();
    v.scene.extents = { valid: true, minX: 0, minY: 0, maxX: 1000, maxY: 500 };
    v.fit();
    expect(v.view.cx).toBe(500);
    expect(v.view.cy).toBe(250);
    expect(v.view.ppu).toBeCloseTo(0.704, 3);
    v.dispose();
  });

  it('releases its timers and observers when disposed', async () => {
    const v = make();
    v.pan(10, 10);
    v.dispose();
    await vi.advanceTimersByTimeAsync(SETTLE_MS * 2);
    expect(queries).toHaveLength(0);
  });

  it('zooms to a window and back to the previous view', async () => {
    const v = make();
    v.setView({ cx: 0, cy: 0, ppu: 1 });
    await v.queryNow();
    v.zoomToBox({ minX: 0, minY: 0, maxX: 10, maxY: 10 });
    expect(v.view.ppu).toBeGreaterThan(30);
    expect(v.previous()).toBe(true);
    expect(v.view).toEqual({ cx: 0, cy: 0, ppu: 1 });
    expect(v.previous()).toBe(false);
    v.dispose();
  });

  it('cannot make a PNG without a canvas context', () => {
    const v = make();
    expect(() => v.exportPNG()).toThrow(/png-unavailable/);
    v.dispose();
  });
});
