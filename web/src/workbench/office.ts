/**
 * The page side of the office module (ADR-0074 §6): the document engines run in clarae-office.wasm, a
 * second Go module in a Web Worker of its own, started on the first call of one of the services in
 * OFFICE_SERVICES (core.gen.ts), so a user who never opens a document never downloads it.
 *
 * The page calls the bindings as always (window.go.app.OfficeAPI.Blank, see installWailsGlobals); the
 * bridge sends a call of an office service here and every other to the core. Errors and timeouts
 * behave as the core's do (bridge.ts): a binding's error rejects with its message text, a call that gets
 * no answer within `callTimeoutMs` with a CoreTimeoutError, and a call that is waiting when the module
 * stops with a CoreDeadError. Unlike the core the module is stateless, so after it stopped the next call
 * starts a fresh worker.
 */
import { CoreDeadError, CoreTimeoutError, VerifiedWorker } from './bridge';
import type { AssetRef, OfficeFromWorker, OfficeToWorker } from './protocol';

export interface OfficeOptions {
  /** The module as the build recorded it; absent in a build made without it (calls then reject). */
  asset?: AssetRef | undefined;
  /** Worker factory (the default is the bundled, integrity-checked office worker); for tests. */
  createWorker?(): Worker;
  /** How long the module may take to load and answer `ready` (0: no limit). */
  readyTimeoutMs?: number;
  /** How long a call may take (0: no limit). */
  callTimeoutMs?: number;
}

export interface OfficeHandle {
  /** The worker was started (and has not been shut down since). */
  readonly started: boolean;
  /** Calls a method of an office service: JSON arguments in, parsed result out. */
  call<T = unknown>(service: string, method: string, ...args: unknown[]): Promise<T>;
  /** Asks the module to close what it holds, then stops the worker. Resolves at once when it never started. */
  shutdown(timeoutMs?: number): Promise<void>;
  /** Stops the worker now. */
  terminate(): void;
}

/** The bundled office worker, its script checked with the integrity the build recorded (as the core's). */
export const createOfficeWorker = (): Worker =>
  new VerifiedWorker(__CLARAE_OFFICE_WORKER__, __CLARAE_OFFICE_WORKER_INTEGRITY__, {
    type: 'module',
    name: 'clarae-office',
  }) as unknown as Worker;

interface Running {
  worker: Worker;
  send(m: OfficeToWorker): void;
  request(
    build: (id: number) => OfficeToWorker,
    ms?: number,
    timeout?: () => Error,
  ): Promise<string>;
  die(reason: string): void;
}

export function createOffice(options: OfficeOptions = {}): OfficeHandle {
  let running: Promise<Running> | null = null;
  let live: Running | null = null;

  /** Starts the worker and resolves once the module answers `ready`. */
  const start = (): Promise<Running> =>
    new Promise<Running>((resolve, reject) => {
      if (!options.asset) {
        return reject(new Error('this build has no office module (clarae-office.wasm)'));
      }
      let worker: Worker;
      try {
        worker = (options.createWorker ?? createOfficeWorker)();
      } catch (e) {
        return reject(e instanceof Error ? e : new Error(String(e)));
      }
      let next = 1;
      const pending = new Map<number, { resolve(v: string): void; reject(e: unknown): void }>();
      let deadReason: string | null = null;
      let settled = false;
      let readyTimer: ReturnType<typeof setTimeout> | undefined;

      const run: Running = {
        worker,
        send: (m) => worker.postMessage(m),
        request: (build, ms = 0, timeout) =>
          new Promise<string>((res, rej) => {
            if (deadReason !== null) return rej(new CoreDeadError(deadReason));
            const id = next++;
            let timer: ReturnType<typeof setTimeout> | undefined;
            const done = (): void => {
              clearTimeout(timer);
              pending.delete(id);
            };
            pending.set(id, {
              resolve: (v) => (done(), res(v)),
              // eslint-disable-next-line @typescript-eslint/prefer-promise-reject-errors -- an Error, or the binding's text
              reject: (e) => (done(), rej(e)),
            });
            // A late answer finds no entry and is dropped.
            if (timeout && ms > 0) timer = setTimeout(() => (done(), rej(timeout())), ms);
            worker.postMessage(build(id));
          }),
        die: (reason) => {
          if (deadReason !== null) return;
          deadReason = reason;
          clearTimeout(readyTimer);
          const waiting = [...pending.values()];
          pending.clear();
          for (const p of waiting) p.reject(new CoreDeadError(reason));
          // The next call starts a new worker: the module keeps nothing worth keeping.
          if (live === run) {
            live = null;
            running = null;
          }
          worker.terminate();
        },
      };

      const fatal = (message: string): void => {
        const wasSettled = settled;
        run.die(message);
        if (!wasSettled) reject(new Error(message));
      };

      const readyMs = options.readyTimeoutMs ?? 0;
      if (readyMs > 0)
        readyTimer = setTimeout(() => {
          if (!settled)
            fatal(`the office module did not start within ${Math.round(readyMs / 1000)} s`);
        }, readyMs);

      worker.onerror = (e) => fatal(`the office worker failed: ${e.message || 'unknown error'}`);
      worker.onmessage = (ev: MessageEvent<OfficeFromWorker>) => {
        const m = ev.data;
        switch (m.type) {
          case 'ready':
            clearTimeout(readyTimer);
            settled = true;
            live = run;
            resolve(run);
            return;
          case 'fatal':
            fatal(m.error);
            return;
          case 'result': {
            const p = pending.get(m.id);
            if (!p) return;
            if (m.error !== undefined) p.reject(new Error(m.error));
            else p.resolve(m.result ?? 'null');
            return;
          }
        }
      };
      worker.postMessage({ type: 'init', asset: options.asset } satisfies OfficeToWorker);
    });

  const ensure = (): Promise<Running> => {
    running ??= start().catch((e: unknown) => {
      running = null; // a failed start is tried again by the next call
      throw e;
    });
    return running;
  };

  return {
    get started() {
      return running !== null;
    },
    async call<T>(service: string, method: string, ...args: unknown[]): Promise<T> {
      const ms = options.callTimeoutMs ?? 0;
      const run = await ensure();
      let text: string;
      try {
        text = await run.request(
          (id) => ({ type: 'call', id, service, method, args: JSON.stringify(args) }),
          ms,
          () => new CoreTimeoutError(service, method, ms),
        );
      } catch (e) {
        if (e instanceof CoreDeadError || e instanceof CoreTimeoutError) throw e;
        // Like Wails, the rejection is the message text: the UI is written for that.
        // eslint-disable-next-line @typescript-eslint/only-throw-error
        throw e instanceof Error ? e.message : String(e);
      }
      return (text === '' ? null : JSON.parse(text)) as T;
    },
    async shutdown(timeoutMs = 2000) {
      const run = live;
      if (!run) {
        // Still starting (or never started): nothing to close, just do not leave a worker behind.
        if (running)
          void running.then(
            (r) => r.die('shut down'),
            () => undefined,
          );
        running = null;
        return;
      }
      try {
        await run.request(
          (id) => ({ type: 'shutdown', id }),
          timeoutMs,
          () => new Error('the office module did not shut down in time'),
        );
      } catch {
        // best effort: the worker is stopped below whatever the module answered
      } finally {
        run.die('shut down');
      }
    },
    terminate() {
      if (live) live.die('terminated');
      else if (running)
        void running.then(
          (r) => r.die('terminated'),
          () => undefined,
        );
      running = null;
    },
  };
}
