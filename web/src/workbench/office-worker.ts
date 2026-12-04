/**
 * The Web Worker that runs the document engines (clarae-office.wasm, ADR-0074 §6). Unlike the core's
 * (worker.ts) it needs nothing from the page: the module has no file system, no SQLite, no host and
 * no events, only pure calls on bytes. So the worker only instantiates the module (checked with the
 * Subresource Integrity the build recorded) and forwards calls to `globalThis.__claraeOffice`.
 * Started lazily by office.ts on the first call of an office service.
 */
import type { AssetRef, OfficeFromWorker, OfficeToWorker } from './protocol';

const scope = globalThis as unknown as {
  postMessage(message: unknown): void;
  onmessage: ((ev: MessageEvent<OfficeToWorker>) => void) | null;
};

const post = (m: OfficeFromWorker): void => scope.postMessage(m);

type GoOffice = {
  call(service: string, method: string, argsJSON: string): Promise<string>;
  shutdown(): Promise<void>;
  methods(): string;
};
let office: GoOffice | null = null;

/** Fetches the module with its integrity hash; only E2E builds may load an unpinned file (as worker.ts). */
async function fetchChecked(ref: AssetRef): Promise<Response> {
  if (!ref.integrity && !import.meta.env.CLARAE_E2E)
    throw new Error(`refusing to load ${ref.url} without its integrity hash`);
  const url = new URL(ref.url, location.origin).href;
  const res = await fetch(url, ref.integrity ? { integrity: ref.integrity } : {});
  if (!res.ok) throw new Error(`cannot load ${ref.url}: HTTP ${res.status}`);
  return res;
}

async function init(asset: AssetRef): Promise<void> {
  const ready = new Promise<void>((resolve) => {
    (globalThis as Record<string, unknown>)['__claraeOfficeReady'] = resolve;
  });
  // wasm_exec.js (Go's own loader, evaluated for its side effect) defines globalThis.Go.
  await import('../../../build/wasm/wasm_exec.js');
  const Go = (
    globalThis as unknown as {
      Go: new () => {
        importObject: WebAssembly.Imports;
        env: Record<string, string>;
        argv: string[];
        run(i: WebAssembly.Instance): Promise<void>;
      };
    }
  ).Go;
  const go = new Go();
  go.argv = ['clarae-office'];
  go.env = { TMPDIR: '/tmp', HOME: '/' };
  const res = await fetchChecked(asset);
  let instance: WebAssembly.Instance;
  try {
    ({ instance } = await WebAssembly.instantiateStreaming(res.clone(), go.importObject));
  } catch {
    // Not served as application/wasm: compile from the bytes.
    ({ instance } = await WebAssembly.instantiate(await res.arrayBuffer(), go.importObject));
  }
  void go.run(instance).then(
    () => post({ type: 'fatal', error: 'the office module exited' }),
    (e: unknown) => post({ type: 'fatal', error: `the office module stopped: ${String(e)}` }),
  );
  await ready;
  office = (globalThis as unknown as { __claraeOffice: GoOffice }).__claraeOffice;
  post({
    type: 'ready',
    methods: JSON.parse(office.methods()) as Record<string, string[]>,
  });
}

const settle = (id: number, p: Promise<unknown>): void =>
  void p.then(
    (r) => post({ type: 'result', id, result: typeof r === 'string' ? r : 'null' }),
    (e: unknown) => post({ type: 'result', id, error: e instanceof Error ? e.message : String(e) }),
  );

scope.onmessage = (ev: MessageEvent<OfficeToWorker>) => {
  const m = ev.data;
  switch (m.type) {
    case 'init':
      init(m.asset).catch((e: unknown) =>
        post({ type: 'fatal', error: e instanceof Error ? e.message : String(e) }),
      );
      return;
    case 'call':
      if (!office)
        return post({ type: 'result', id: m.id, error: 'the office module is not ready' });
      settle(m.id, office.call(m.service, m.method, m.args));
      return;
    case 'shutdown':
      settle(m.id, office ? office.shutdown().then(() => 'null') : Promise.resolve('null'));
      return;
  }
};
