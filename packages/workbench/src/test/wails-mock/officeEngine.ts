// The document engines of M36 (ADR-0074) behind the Wails mock, for the e2e matrix. In the real desktop they
// are Go services (OfficeAPI, SheetAPI, DocxAPI, PptxAPI, CadAPI); the e2e build of the desktop frontend puts the
// same clarae-office.wasm the web workbench runs, and its worker, next to the page, and these services forward
// every call to it. A spec therefore drives the real engines on both targets (desktop-mock and web-core).
// The worker starts on the first call, as on the web; a build without the module (CLARAE_OFFICE_ENGINE unset, and
// the unit tests, which have no Worker) gets no engine and the mock keeps its placeholders.
type Service = Record<string, (...args: unknown[]) => Promise<unknown>>;

type FromWorker =
  | { type: 'ready'; methods: Record<string, string[]> }
  | { type: 'fatal'; error: string }
  | { type: 'result'; id: number; result?: string; error?: string };

/** The services the module serves (OFFICE_SERVICES of web/src/workbench/core.gen.ts). */
// The mock is a stand-in for the generated bindings of the real host, so it names the services itself.
/* eslint-disable no-restricted-syntax -- service names of the office module, as web/src/workbench/core.gen.ts */
export const OFFICE_SERVICES = ['CadAPI', 'DocxAPI', 'OfficeAPI', 'PptxAPI', 'SheetAPI'] as const;
/* eslint-enable no-restricted-syntax */

const WORKER_URL = '/assets/office-worker.js';
const WASM_URL = '/clarae-office.wasm';

/** Whether this build carries the engines (see apps/desktop/frontend/scripts/esbuild.mjs). */
export function officeEngineAvailable(): boolean {
  return Boolean(import.meta.env.CLARAE_OFFICE_ENGINE) && typeof Worker !== 'undefined';
}

/** The office services, backed by the worker (started by the first call). */
export function createOfficeEngine(): Record<(typeof OFFICE_SERVICES)[number], Service> {
  let started: Promise<Worker> | null = null;
  let next = 1;
  const pending = new Map<number, { ok(v: string): void; fail(e: string): void }>();

  const start = (): Promise<Worker> =>
    new Promise<Worker>((resolve, reject) => {
      const worker = new Worker(WORKER_URL, { type: 'module', name: 'clarae-office-mock' });
      worker.onerror = (e) => reject(new Error(`the office worker failed: ${e.message}`));
      worker.onmessage = (ev: MessageEvent<FromWorker>) => {
        const m = ev.data;
        if (m.type === 'ready') resolve(worker);
        else if (m.type === 'fatal') reject(new Error(m.error));
        else {
          const p = pending.get(m.id);
          pending.delete(m.id);
          if (m.error !== undefined) p?.fail(m.error);
          else p?.ok(m.result ?? 'null');
        }
      };
      worker.postMessage({ type: 'init', asset: { url: WASM_URL } });
    });

  const call = async (service: string, method: string, args: unknown[]): Promise<unknown> => {
    started ??= start().catch((e: unknown) => {
      started = null;
      throw e;
    });
    const worker = await started;
    const id = next++;
    const text = await new Promise<string>((ok, fail) => {
      pending.set(id, { ok, fail: (e) => fail(new Error(e)) });
      worker.postMessage({ type: 'call', id, service, method, args: JSON.stringify(args) });
    }).catch((e: unknown) => {
      // Like Wails, a binding rejects with the message text.
      // eslint-disable-next-line @typescript-eslint/only-throw-error
      throw e instanceof Error ? e.message : String(e);
    });
    return text === '' ? null : JSON.parse(text);
  };

  const out = {} as Record<(typeof OFFICE_SERVICES)[number], Service>;
  for (const service of OFFICE_SERVICES)
    out[service] = new Proxy(
      {},
      {
        get: (_t, method) =>
          typeof method === 'string'
            ? (...args: unknown[]) => call(service, method, args)
            : undefined,
      },
    );
  return out;
}
