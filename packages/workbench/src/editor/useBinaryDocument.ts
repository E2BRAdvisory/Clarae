import { useCallback, useEffect, useRef, useState } from 'react';
import { api, errorCode } from '../app/api';
import { Events } from '../app/events';
import { decodeBase64, encodeBase64 } from '../util/base64';
import { errorMessage } from '../util/errors';
import { registerNoteFlusher, reportFlush, writeRescueCopyBinary } from '../workspaces/flush';
import type { SaveState } from './useNoteDocument';

export interface BinaryDocument {
  status: 'loading' | 'ready' | 'error';
  /** The bytes as of the last load or save (what an engine opens); edits go through `setData`. */
  data: Uint8Array;
  /** Bumped when the bytes were replaced from disk, so the editor reloads them. */
  version: number;
  hash: string;
  save: SaveState;
  error: string;
  /** The latest bytes, including edits not yet saved (runs a pending serializer). */
  current: () => Promise<Uint8Array>;
  /** Hash of the file version the edits are based on (the last load or successful write). */
  savedHash: () => string;
  /**
   * Call on every edit with the new bytes or a serializer of them: an engine passes the serializer,
   * so a burst of edits serializes the document once, when a save, a flush or `current` needs it.
   * The serializer may be asynchronous (an engine behind the bridge or the office worker): it runs
   * inside the save queue, so it sees the engine's state at the time of the write.
   */
  setData: (data: Uint8Array | Serializer) => void;
  /** Same as `setData`, named for callers that only signal "changed" and serialize lazily. */
  markDirty: (serialize: Serializer) => void;
  /** Saves now, after any write in flight; true when the file holds the latest bytes. */
  flush: () => Promise<boolean>;
  /** Reloads from disk, discarding unsaved edits (the user's explicit choice). */
  reload: () => Promise<void>;
  /** Shows the file's new bytes if it changed on disk; unsaved edits are kept (as a conflict). */
  refresh: () => Promise<void>;
  /** Saves ignoring a conflict: the editor wins. Resolves true once written. */
  overwrite: () => Promise<boolean>;
  /** Ends a conflict keeping both sides: the edits go to a copy next to the file, which is reloaded. */
  keepBoth: () => Promise<string | null>;
  /**
   * What closing the tab does, for an editor whose last edits arrive after the hook's own cleanup
   * (an engine command answered late): saves, else writes the edits to a copy and tells the user.
   */
  finish: () => Promise<void>;
}

/** Produces the bytes of the document when a save needs them. */
export type Serializer = () => Uint8Array | Promise<Uint8Array>;

/** Binary documents are written whole: a longer delay than a note's. */
export const BINARY_DEBOUNCE_MS = 1000;

const FLUSH_ROUNDS = 5;
const OVERWRITE_ATTEMPTS = 3;
const REFRESH_ATTEMPTS = 5;

type Outcome = 'saved' | 'dirty' | 'failed';

const EMPTY = new Uint8Array(0);

/**
 * Loads a binary file (an .xlsx, .docx, .pptx) and keeps it saved, the way useNoteDocument does for
 * text: WriteBinary carries the hash of the last read, so an external edit is a conflict and never
 * overwritten silently; loads and writes run one at a time, and a generation counter lets a read
 * that a write overtook be retried. No merge: the user reloads, overwrites or keeps both.
 */
export function useBinaryDocument(
  vaultId: string,
  path: string,
  debounceMs: number = BINARY_DEBOUNCE_MS,
): BinaryDocument {
  const [state, setState] = useState<{
    status: BinaryDocument['status'];
    data: Uint8Array;
    version: number;
    error: string;
  }>({ status: 'loading', data: EMPTY, version: 0, error: '' });
  const [save, setSave] = useState<SaveState>('saved');
  const [hash, setHash] = useState('');
  const hashRef = useRef('');
  const latest = useRef<Uint8Array | Serializer>(EMPTY);
  // A serialization in flight is shared: the save queue and `current` (a view closing its engine
  // session after the last save) must not serialize the same document twice, concurrently.
  const serializing = useRef<{ of: Serializer; bytes: Promise<Uint8Array> } | null>(null);
  const bytesNow = useCallback(async (): Promise<Uint8Array> => {
    const v = latest.current;
    if (typeof v !== 'function') return v;
    let run = serializing.current;
    if (run?.of !== v) {
      run = { of: v, bytes: Promise.resolve().then(v) };
      serializing.current = run;
    }
    try {
      const bytes = await run.bytes;
      // Edited while serializing: the newer serializer stays pending.
      if (latest.current === v) latest.current = bytes;
      return bytes;
    } finally {
      if (serializing.current === run) serializing.current = null;
    }
  }, []);
  const dirty = useRef(false);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const conflict = useRef(false);
  const chain = useRef<Promise<unknown>>(Promise.resolve());
  const generation = useRef(0);
  const failed = useRef(false);

  const enqueue = useCallback(<T>(job: () => Promise<T>): Promise<T> => {
    const run = chain.current.then(job);
    chain.current = run.catch(() => undefined);
    return run;
  }, []);

  const accepted = useCallback((newHash: string, written: Uint8Array) => {
    hashRef.current = newHash;
    generation.current++;
    conflict.current = false;
    setHash(newHash);
    // The serializer ran for this write, so latest is the same array unless edited since.
    if (latest.current === written) {
      dirty.current = false;
      setSave('saved');
    } else {
      setSave('dirty'); // edited again while saving
    }
  }, []);

  const rejected = useCallback((e: unknown) => {
    const code = errorCode(e);
    if (code === 'conflict' || code === 'not-found') {
      conflict.current = true;
      setSave('conflict');
    } else {
      setState((s) => ({ ...s, error: errorMessage(e) }));
      setSave('error');
    }
  }, []);

  const load = useCallback(
    () =>
      enqueue(async () => {
        try {
          const bin = await api.vault.readBinary(vaultId, path);
          const data = decodeBase64(bin.data);
          hashRef.current = bin.hash;
          latest.current = data;
          dirty.current = false;
          conflict.current = false;
          generation.current++;
          failed.current = false;
          setHash(bin.hash);
          setSave('saved');
          setState((s) => ({ status: 'ready', data, version: s.version + 1, error: '' }));
        } catch (e) {
          failed.current = true;
          setState((s) => ({ ...s, status: 'error', error: errorMessage(e) }));
        }
      }),
    [vaultId, path, enqueue],
  );

  useEffect(() => {
    void load();
  }, [load]);

  const saveOnce = useCallback(
    (): Promise<Outcome> =>
      enqueue(async (): Promise<Outcome> => {
        if (!dirty.current) return 'saved';
        if (conflict.current || hashRef.current === '') return 'failed';
        setSave('saving');
        try {
          const bytes = await bytesNow();
          const res = await api.vault.writeBinary(
            vaultId,
            path,
            encodeBase64(bytes),
            hashRef.current,
          );
          accepted(res.hash, bytes);
          return dirty.current ? 'dirty' : 'saved';
        } catch (e) {
          rejected(e);
          return 'failed';
        }
      }),
    [vaultId, path, enqueue, accepted, rejected, bytesNow],
  );

  const setData = useCallback(
    (data: Uint8Array | Serializer) => {
      latest.current = data;
      dirty.current = true;
      setSave((s) => (s === 'conflict' ? s : 'dirty'));
      clearTimeout(timer.current);
      timer.current = setTimeout(() => void saveOnce(), debounceMs);
    },
    [saveOnce, debounceMs],
  );

  const flush = useCallback(async (): Promise<boolean> => {
    for (let round = 0; round < FLUSH_ROUNDS; round++) {
      clearTimeout(timer.current);
      const outcome = await saveOnce();
      if (outcome !== 'dirty') return outcome === 'saved';
    }
    return !dirty.current;
  }, [saveOnce]);

  // WriteBinary reads an empty expected hash as "create": overwriting means writing over the hash
  // the file has now (or creating it again when it is gone), retried if it keeps changing.
  const overwrite = useCallback(
    (): Promise<boolean> =>
      enqueue(async (): Promise<boolean> => {
        clearTimeout(timer.current);
        setSave('saving');
        let bytes: Uint8Array;
        try {
          bytes = await bytesNow();
        } catch (e) {
          rejected(e);
          return false;
        }
        const body = encodeBase64(bytes);
        for (let attempt = 0; attempt < OVERWRITE_ATTEMPTS; attempt++) {
          let base = '';
          try {
            base = (await api.vault.readBinary(vaultId, path)).hash;
          } catch (e) {
            if (errorCode(e) !== 'not-found') {
              rejected(e);
              return false;
            }
          }
          try {
            const res = await api.vault.writeBinary(vaultId, path, body, base);
            accepted(res.hash, bytes);
            return true;
          } catch (e) {
            const code = errorCode(e);
            if (code !== 'conflict' && code !== 'exists' && code !== 'not-found') {
              rejected(e);
              return false;
            }
          }
        }
        conflict.current = true;
        setSave('conflict');
        return false;
      }),
    [vaultId, path, enqueue, accepted, rejected, bytesNow],
  );

  const refresh = useCallback(async (): Promise<void> => {
    if (failed.current) return load();
    for (let attempt = 0; attempt < REFRESH_ATTEMPTS; attempt++) {
      const before = chain.current;
      await before; // a write of ours in flight lands first
      const gen = generation.current;
      let bin;
      try {
        bin = await api.vault.readBinary(vaultId, path);
      } catch {
        return; // deleted or renamed meanwhile: the tab is closed or retargeted by the store
      }
      // A load or write was queued or landed while reading: the read may predate it.
      if (chain.current !== before || gen !== generation.current) continue;
      if (bin.hash === hashRef.current) return;
      if (!dirty.current) {
        const data = decodeBase64(bin.data);
        hashRef.current = bin.hash;
        latest.current = data;
        generation.current++;
        conflict.current = false;
        setHash(bin.hash);
        setSave('saved');
        setState((s) => ({ ...s, data, version: s.version + 1 }));
      } else {
        conflict.current = true;
        clearTimeout(timer.current);
        setSave('conflict');
      }
      return;
    }
  }, [vaultId, path, load]);

  const rescue = useCallback(
    (): Promise<string | null> =>
      enqueue(async () => {
        if (!dirty.current) return null;
        const bytes = await bytesNow();
        const copy = await writeRescueCopyBinary(vaultId, path, encodeBase64(bytes));
        if (latest.current === bytes) dirty.current = false;
        return copy;
      }),
    [vaultId, path, enqueue, bytesNow],
  );

  const keepBoth = useCallback(async (): Promise<string | null> => {
    clearTimeout(timer.current);
    const copy = await rescue();
    await load();
    return copy;
  }, [rescue, load]);

  useEffect(
    () => registerNoteFlusher({ vaultId, path, flush, rescue, dirty: () => dirty.current }),
    [vaultId, path, flush, rescue],
  );

  const finish = useCallback(async (): Promise<void> => {
    clearTimeout(timer.current);
    if (!dirty.current) return;
    if (await flush()) return;
    if (!dirty.current) return;
    try {
      const copy = await rescue();
      if (copy) await reportFlush({ failed: [], rescued: [copy] });
    } catch (e) {
      console.error(`clarae: unsaved edits of ${path} could not be written`, e);
      await reportFlush({ failed: [path], rescued: [] });
    }
  }, [path, flush, rescue]);

  // Save pending edits when the tab is closed; what cannot be saved goes to a copy, and the user is told.
  useEffect(
    () => () => {
      clearTimeout(timer.current);
      if (dirty.current) void finish();
    },
    [finish],
  );

  // External change of this file (every change, not only text: the file is binary).
  useEffect(() => {
    return api.on(Events.vaultFileChanged, (p) => {
      if (p.vaultId !== vaultId || !p.paths.includes(path)) return;
      void refresh();
    });
  }, [vaultId, path, refresh]);

  useEffect(() => {
    const onFocus = (): void => {
      if (failed.current) void load();
    };
    window.addEventListener('focus', onFocus);
    return () => window.removeEventListener('focus', onFocus);
  }, [load]);

  return {
    status: state.status,
    data: state.data,
    version: state.version,
    hash,
    save,
    error: state.error,
    current: bytesNow,
    savedHash: () => hashRef.current,
    setData,
    markDirty: setData,
    flush,
    reload: load,
    refresh,
    overwrite,
    keepBoth,
    finish,
  };
}
