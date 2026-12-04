import { describe, expect, it, vi } from 'vitest';
import { CoreDeadError, CoreTimeoutError, installWailsGlobals, type CoreHandle } from './bridge';
import { BINDINGS, OFFICE_SERVICES } from './core.gen';
import { createOffice } from './office';
import type { OfficeFromWorker, OfficeToWorker } from './protocol';

const asset = { url: '/core/clarae-office-x.wasm', integrity: 'sha384-z' };

/** A worker that behaves like office-worker.ts, scripted by the test. */
class FakeWorker {
  onmessage: ((e: MessageEvent<OfficeFromWorker>) => void) | null = null;
  onerror: ((e: ErrorEvent) => void) | null = null;
  sent: OfficeToWorker[] = [];
  terminated = false;
  constructor(private readonly handler: (m: OfficeToWorker, w: FakeWorker) => void) {}
  postMessage(m: OfficeToWorker): void {
    this.sent.push(m);
    queueMicrotask(() => this.handler(m, this));
  }
  emit(m: OfficeFromWorker): void {
    this.onmessage?.({ data: m } as MessageEvent<OfficeFromWorker>);
  }
  terminate(): void {
    this.terminated = true;
  }
}

const methods = { OfficeAPI: ['Blank', 'Kinds'] };
/** Answers init with ready and every call with the arguments it got. */
const echo = (m: OfficeToWorker, w: FakeWorker): void => {
  if (m.type === 'init') w.emit({ type: 'ready', methods });
  else if (m.type === 'call')
    w.emit({
      type: 'result',
      id: m.id,
      result: JSON.stringify({
        service: m.service,
        method: m.method,
        args: JSON.parse(m.args) as unknown,
      }),
    });
  else if (m.type === 'shutdown') w.emit({ type: 'result', id: m.id, result: 'null' });
};

function make(handler = echo, extra: object = {}) {
  const workers: FakeWorker[] = [];
  const create = vi.fn(() => {
    const w = new FakeWorker(handler);
    workers.push(w);
    return w as unknown as Worker;
  });
  const office = createOffice({ asset, createWorker: create, ...extra });
  return { office, workers, create };
}

describe('createOffice', () => {
  it('starts no worker until the first call, then one for all of them', async () => {
    const { office, workers, create } = make();
    expect(office.started).toBe(false);
    expect(create).not.toHaveBeenCalled();
    const [a, b] = await Promise.all([
      office.call('OfficeAPI', 'Blank', 'sheet'),
      office.call('OfficeAPI', 'Kinds'),
    ]);
    expect(create).toHaveBeenCalledTimes(1);
    expect(office.started).toBe(true);
    expect(workers[0]?.sent[0]).toEqual({ type: 'init', asset });
    expect(a).toEqual({ service: 'OfficeAPI', method: 'Blank', args: ['sheet'] });
    expect(b).toEqual({ service: 'OfficeAPI', method: 'Kinds', args: [] });
    await office.call('OfficeAPI', 'Kinds');
    expect(create).toHaveBeenCalledTimes(1);
  });

  it('rejects with the binding message text, like the core', async () => {
    const { office } = make((m, w) => {
      if (m.type === 'init') w.emit({ type: 'ready', methods });
      else if (m.type === 'call')
        w.emit({ type: 'result', id: m.id, error: 'invalid-argument: x' });
    });
    await expect(office.call('OfficeAPI', 'Blank', 'zzz')).rejects.toBe('invalid-argument: x');
  });

  it('rejects with a CoreTimeoutError when a call gets no answer in time', async () => {
    vi.useFakeTimers();
    try {
      const { office } = make(
        (m, w) => {
          if (m.type === 'init') w.emit({ type: 'ready', methods });
        },
        { callTimeoutMs: 1000 },
      );
      const p = office.call('OfficeAPI', 'Blank', 'sheet');
      const caught = p.catch((e: unknown) => e);
      await vi.advanceTimersByTimeAsync(1001);
      expect(await caught).toBeInstanceOf(CoreTimeoutError);
    } finally {
      vi.useRealTimers();
    }
  });

  it('fails the waiting calls with a CoreDeadError when the module stops, and starts again on the next', async () => {
    let first = true;
    const { office, workers, create } = make((m, w) => {
      if (m.type === 'init') return w.emit({ type: 'ready', methods });
      if (m.type === 'call' && first) {
        first = false;
        return w.emit({ type: 'fatal', error: 'the office module stopped: boom' });
      }
      if (m.type === 'call') w.emit({ type: 'result', id: m.id, result: '"again"' });
    });
    await expect(office.call('OfficeAPI', 'Kinds')).rejects.toBeInstanceOf(CoreDeadError);
    expect(workers[0]?.terminated).toBe(true);
    expect(office.started).toBe(false);
    await expect(office.call('OfficeAPI', 'Kinds')).resolves.toBe('again');
    expect(create).toHaveBeenCalledTimes(2);
  });

  it('a failed start rejects the call and is tried again by the next one', async () => {
    let attempt = 0;
    const { office, create } = make((m, w) => {
      if (m.type !== 'init') return echo(m, w);
      if (++attempt === 1) w.emit({ type: 'fatal', error: 'cannot load the module' });
      else w.emit({ type: 'ready', methods });
    });
    await expect(office.call('OfficeAPI', 'Kinds')).rejects.toThrow('cannot load the module');
    await expect(office.call('OfficeAPI', 'Kinds')).resolves.toBeTruthy();
    expect(create).toHaveBeenCalledTimes(2);
  });

  it('rejects when the build has no module, without starting a worker', async () => {
    const create = vi.fn();
    const office = createOffice({ createWorker: create });
    await expect(office.call('OfficeAPI', 'Kinds')).rejects.toThrow('no office module');
    expect(create).not.toHaveBeenCalled();
  });

  it('gives up when the module does not become ready in time', async () => {
    vi.useFakeTimers();
    try {
      const { office, workers } = make(() => undefined, { readyTimeoutMs: 500 });
      const caught = office.call('OfficeAPI', 'Kinds').catch((e: unknown) => e);
      await vi.advanceTimersByTimeAsync(501);
      expect(String(await caught)).toContain('did not start within');
      expect(workers[0]?.terminated).toBe(true);
    } finally {
      vi.useRealTimers();
    }
  });

  it('shutdown does nothing when it never started, and stops a started worker', async () => {
    const idle = make();
    await idle.office.shutdown();
    expect(idle.create).not.toHaveBeenCalled();

    const { office, workers } = make();
    await office.call('OfficeAPI', 'Kinds');
    await office.shutdown();
    expect(workers[0]?.sent.some((m) => m.type === 'shutdown')).toBe(true);
    expect(workers[0]?.terminated).toBe(true);
    expect(office.started).toBe(false);
  });
});

describe('installWailsGlobals routing', () => {
  const coreCalls: string[] = [];
  const core = {
    methods: { VaultAPI: ['ReadNote'] },
    call: (service: string, method: string, ...args: unknown[]) => {
      coreCalls.push(`${service}.${method}(${args.join(',')})`);
      return Promise.resolve('from core');
    },
    on: () => () => undefined,
    off: () => undefined,
  } as unknown as CoreHandle;

  type Go = Record<string, Record<string, (...a: unknown[]) => Promise<unknown>>>;
  const installed = (office?: Parameters<typeof installWailsGlobals>[3]): Go => {
    const target = {} as Window;
    installWailsGlobals(core, target, {}, office);
    return (target as unknown as { go: { app: Go } }).go.app;
  };

  it('sends office services to the office module and every other service to the core', async () => {
    const { office, create } = make();
    const app = installed(office);
    // the methods are known before the module runs
    expect(Object.keys(app['OfficeAPI'] ?? {}).sort()).toEqual([...BINDINGS.OfficeAPI].sort());
    expect(create).not.toHaveBeenCalled();

    expect(await app['VaultAPI']?.['ReadNote']?.('v', 'a.md')).toBe('from core');
    expect(create).not.toHaveBeenCalled(); // core calls never start the module

    expect(await app['OfficeAPI']?.['Blank']?.('deck')).toEqual({
      service: 'OfficeAPI',
      method: 'Blank',
      args: ['deck'],
    });
    expect(create).toHaveBeenCalledTimes(1);
    expect(coreCalls).toEqual(['VaultAPI.ReadNote(v,a.md)']);
  });

  it('every office service of the generated client is routed', () => {
    const app = installed(make().office);
    for (const service of OFFICE_SERVICES) expect(app[service]).toBeDefined();
  });

  it('observes office calls like the core ones', async () => {
    const target = {} as Window;
    const seen: unknown[] = [];
    installWailsGlobals(
      core,
      target,
      { OfficeAPI: { Kinds: (args: unknown[], result: unknown) => seen.push([args, result]) } },
      make().office,
    );
    const app = (target as unknown as { go: { app: Go } }).go.app;
    await app['OfficeAPI']?.['Kinds']?.();
    expect(seen).toHaveLength(1);
  });

  it('rejects office calls on a host without the module', async () => {
    const app = installed(undefined);
    await expect(app['OfficeAPI']?.['Kinds']?.()).rejects.toThrow('no office module');
  });
});
