// What the editors backed by a session of the Go engine (sheet, drawing; ADR-0074) have in common:
// the commands in flight that a closing session must wait for (InFlight), and the life of the session
// itself, one per version of the bytes on screen (useEngineSession): opened when the document is ready
// or is replaced from disk, and closed late, after the pending save has read it.
//
// The rest differs on purpose and stays in the editors. The drawing is text (useNoteDocument) and
// serializes after a quiet time; the sheet is binary (useBinaryDocument) and serializes lazily when
// the save runs. The document and the deck (ADR-0076, ADR-0077) save through their own pipelines and
// keep their own sessions.
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { errorMessage } from '../util/errors';

/** The commands sent to the engine and not answered yet: closing waits for them, they are edits too. */
export class InFlight {
  private readonly set = new Set<Promise<unknown>>();

  get size(): number {
    return this.set.size;
  }

  /** Registers `p` until it settles (either way); resolves with it, so it is used inline. */
  track<T>(p: Promise<T>): Promise<T> {
    const done: Promise<void> = p.then(
      () => void this.set.delete(done),
      () => void this.set.delete(done),
    );
    this.set.add(done);
    return p;
  }

  /** Waits until nothing is in flight (what is sent meanwhile too); true when it had to wait. */
  async idle(): Promise<boolean> {
    let waited = false;
    while (this.set.size > 0) {
      waited = true;
      await Promise.all([...this.set]);
    }
    return waited;
  }
}

export interface EngineOpened<T> {
  /** The engine's session id; empty when the engine opened nothing to close (a format it cannot take). */
  id: string;
  value: T;
}

export interface EngineSessionOptions<T> {
  /** The document has its bytes (status 'ready'). */
  ready: boolean;
  /** Changes when the bytes are replaced from disk: a new session is opened. */
  version: number;
  /** Anything else that makes it another file (vault, path): a new session too. */
  key: string;
  /** Opens a session on the bytes on screen. A throw is the failure to show. */
  open: () => Promise<EngineOpened<T>>;
  /**
   * Runs before the session is closed, when the view goes away or reloads: hands the edits not saved
   * yet to the document (they still need the session). `unmounting` tells a closed tab from a reload.
   */
  beforeClose?: (id: string, unmounting: boolean) => Promise<void>;
  /** Called with a session that is going to be shown (never one replaced meanwhile), before it is. */
  onOpened?: (o: EngineOpened<T>) => void;
  /** Called with the failure to open (not one of a version replaced meanwhile). */
  onFailed?: (e: unknown) => void;
  /** Releases the session (best effort: a failure is not worth telling the user). */
  close: (id: string) => Promise<void> | void;
}

export interface EngineSession<T> {
  /** What was opened last, of this version or an older one (see `fresh`); null before and after a failure. */
  value: T | null;
  /** True when `value` is of the version of the bytes now on screen. */
  fresh: boolean;
  /** The failure to open the current version, translated. */
  error: string;
  /** Replaces `value` (the engine's summary changed under a patch). */
  setValue: (update: (v: T) => T) => void;
}

export function useEngineSession<T>(opts: EngineSessionOptions<T>): EngineSession<T> {
  const [state, setState] = useState<{ version: number; value: T } | null>(null);
  const [failed, setFailed] = useState<{ version: number; error: string } | null>(null);
  const latest = useRef(opts);
  useLayoutEffect(() => {
    latest.current = opts;
  });

  // Set first on unmount (cleanups run in declaration order), so the session cleanup can tell a close
  // from a reload.
  const unmounting = useRef(false);
  useEffect(() => {
    unmounting.current = false;
    return () => {
      unmounting.current = true;
    };
  }, []);

  const { ready, version, key } = opts;
  useEffect(() => {
    if (!ready) return;
    let cancelled = false;
    let id = '';
    void (async () => {
      try {
        const o = await latest.current.open();
        if (cancelled) {
          // replaced before it was shown: nothing was edited, nothing to wait for
          if (o.id) void Promise.resolve(latest.current.close(o.id)).catch(() => undefined);
          return;
        }
        id = o.id;
        latest.current.onOpened?.(o);
        setFailed(null);
        setState({ version, value: o.value });
      } catch (e) {
        if (!cancelled) {
          latest.current.onFailed?.(e);
          setState(null);
          setFailed({ version, error: errorMessage(e) });
        }
      }
    })();
    return () => {
      cancelled = true;
      const closing = id;
      if (!closing) return;
      void (async () => {
        try {
          await latest.current.beforeClose?.(closing, unmounting.current);
        } catch {
          // a failed save is reported by the document itself
        }
        try {
          await latest.current.close(closing);
        } catch {
          // nothing to release any more
        }
      })();
    };
  }, [ready, version, key]);

  const setValue = useCallback(
    (update: (v: T) => T) => setState((s) => (s ? { ...s, value: update(s.value) } : s)),
    [],
  );
  return {
    value: state?.value ?? null,
    fresh: state?.version === version,
    error: failed?.version === version ? failed.error : '',
    setValue,
  };
}
