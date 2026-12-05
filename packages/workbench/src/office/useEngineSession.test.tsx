import { afterEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, renderHook, waitFor } from '@testing-library/react';
import { InFlight, useEngineSession, type EngineSessionOptions } from './useEngineSession';

afterEach(cleanup);

const deferred = <T,>() => {
  let resolve!: (v: T) => void;
  let reject!: (e: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
};

describe('InFlight', () => {
  it('waits for what is sent, including what is sent while waiting, and survives failures', async () => {
    const f = new InFlight();
    expect(await f.idle()).toBe(false);
    const a = deferred<number>();
    const b = deferred<number>();
    void f.track(a.promise).catch(() => undefined);
    expect(f.size).toBe(1);
    let done = false;
    const idle = f.idle().then((w) => ((done = true), w));
    a.reject(new Error('x'));
    await Promise.resolve();
    void f.track(b.promise);
    await new Promise((r) => setTimeout(r, 0));
    expect(done).toBe(false);
    b.resolve(1);
    expect(await idle).toBe(true);
    expect(f.size).toBe(0);
  });
});

function setup(over: Partial<EngineSessionOptions<{ n: number }>> = {}, ready = true) {
  let n = 0;
  const open = vi.fn(() => {
    n++;
    return Promise.resolve({ id: 's' + n, value: { n } });
  });
  const close = vi.fn();
  const beforeClose = vi.fn(() => Promise.resolve());
  const hook = renderHook(
    (p: { ready: boolean; version: number }) =>
      useEngineSession<{ n: number }>({ ...p, key: 'k', open, close, beforeClose, ...over }),
    { initialProps: { ready, version: 1 } },
  );
  return { open, close, beforeClose, ...hook };
}

describe('useEngineSession', () => {
  it('waits for the document, opens one session per version, and closes the old one after beforeClose', async () => {
    const s = setup({}, false);
    expect(s.open).not.toHaveBeenCalled();
    s.rerender({ ready: true, version: 1 });
    await waitFor(() => expect(s.result.current.value).toEqual({ n: 1 }));
    expect(s.result.current.fresh).toBe(true);
    s.rerender({ ready: true, version: 2 });
    // the old one is still shown (stale) until the new one opens
    expect(s.result.current.fresh).toBe(false);
    await waitFor(() => expect(s.result.current.value).toEqual({ n: 2 }));
    await waitFor(() => expect(s.close).toHaveBeenCalledWith('s1'));
    expect(s.beforeClose).toHaveBeenCalledWith('s1', false);
    expect(s.beforeClose.mock.invocationCallOrder[0]).toBeLessThan(
      s.close.mock.invocationCallOrder[0]!,
    );
    expect(s.close).not.toHaveBeenCalledWith('s2');
  });

  it('tells a closed tab from a reload', async () => {
    const s = setup();
    await waitFor(() => expect(s.result.current.value).not.toBeNull());
    s.unmount();
    await waitFor(() => expect(s.close).toHaveBeenCalledWith('s1'));
    expect(s.beforeClose).toHaveBeenCalledWith('s1', true);
  });

  it('closes a session that was replaced before it was shown, and never shows it', async () => {
    const first = deferred<{ id: string; value: { n: number } }>();
    const open = vi
      .fn()
      .mockReturnValueOnce(first.promise)
      .mockResolvedValue({ id: 's2', value: { n: 2 } });
    const onOpened = vi.fn();
    const s = setup({ open, onOpened });
    s.rerender({ ready: true, version: 2 });
    await waitFor(() => expect(s.result.current.value).toEqual({ n: 2 }));
    first.resolve({ id: 's1', value: { n: 1 } });
    await waitFor(() => expect(s.close).toHaveBeenCalledWith('s1'));
    expect(onOpened).toHaveBeenCalledTimes(1);
    expect(onOpened).toHaveBeenCalledWith({ id: 's2', value: { n: 2 } });
    expect(s.beforeClose).not.toHaveBeenCalledWith('s1', expect.anything());
  });

  it('reports a failure to open for its version, then clears it on the next success', async () => {
    const onFailed = vi.fn();
    const open = vi
      .fn()
      .mockRejectedValueOnce(new Error('bad file'))
      .mockResolvedValue({ id: 's2', value: { n: 2 } });
    const s = setup({ open, onFailed });
    await waitFor(() => expect(s.result.current.error).toBe('bad file'));
    expect(s.result.current.value).toBeNull();
    expect(onFailed).toHaveBeenCalledTimes(1);
    s.rerender({ ready: true, version: 2 });
    await waitFor(() => expect(s.result.current.value).toEqual({ n: 2 }));
    expect(s.result.current.error).toBe('');
  });

  it('opens nothing to close when the engine gave no session id, and still shows the value', async () => {
    const open = vi.fn(() => Promise.resolve({ id: '', value: { n: 0 } }));
    const s = setup({ open });
    await waitFor(() => expect(s.result.current.value).toEqual({ n: 0 }));
    s.unmount();
    await Promise.resolve();
    expect(s.close).not.toHaveBeenCalled();
    expect(s.beforeClose).not.toHaveBeenCalled();
  });

  it('setValue replaces what was opened', async () => {
    const s = setup();
    await waitFor(() => expect(s.result.current.value).not.toBeNull());
    act(() => s.result.current.setValue((v) => ({ n: v.n + 10 })));
    expect(s.result.current.value).toEqual({ n: 11 });
  });
});
