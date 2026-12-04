// The document and the engine session of an open drawing (ADR-0074 §5, ADR-0078). The DXF is text, so
// the file is a useNoteDocument (hash, conflicts, external changes); the engine session is opened
// from its text, closed when the text is replaced from disk or the tab goes, and the edits flow back:
// every Apply, Undo or Redo marks the document as changed and, a moment later (a drag of tools must
// not serialize a megabyte per mouse move), the text of api.cad.serialize is handed to the document,
// which saves it with the hash of what was read. A file the engine cannot take as text (a legacy code
// page, a binary DXF) is read as bytes and opened read-only: it is never written.
import { useCallback, useEffect, useRef, useState } from 'react';
import { api } from '../app/api';
import type { CadModel } from '../app/api';
import { useNoteDocument, type NoteDocument, type SaveState } from '../editor/useNoteDocument';
import { errorMessage } from '../util/errors';
import { registerNoteFlusher, reportFlush } from '../workspaces/flush';

/** Closes a session; a close that fails (the session is gone, the core restarted) is not worth telling. */
async function closeQuietly(id: string): Promise<void> {
  try {
    await api.cad.close(id);
  } catch {
    // nothing to release any more
  }
}

/** A drawing is written whole: a longer delay than a note's, after the serialization one. */
export const CAD_DEBOUNCE_MS = 1000;
/** Quiet time after the last edit before the drawing is serialized for the document. */
export const SERIALIZE_DEBOUNCE_MS = 400;

type Patch = CadModel.Patch;
/** The summary of the drawing; the plain data of cad.Info (its methods are the binding class's). */
type Info = Omit<CadModel.Info, 'convertValues'>;

export interface Session {
  id: string;
  info: Info;
  /** Opened from bytes: the file is not valid text, so it is shown but never written. */
  fromBytes: boolean;
}

const REPLACEMENT = String.fromCharCode(0xfffd);
const NUL = String.fromCharCode(0);

/** True when the text read from a DXF cannot be the file as it is (decoding replaced bytes). */
export function looksUnreadableAsText(text: string): boolean {
  return text.includes(REPLACEMENT) || text.includes(NUL) || text.startsWith('AutoCAD Binary DXF');
}

export interface CadSession {
  doc: NoteDocument;
  session: Session | null;
  /** The drawing could not be opened (the message is translated). */
  error: string;
  /** Edits made in the engine that the document does not hold yet. */
  pending: boolean;
  /** The state to show: the document's, or "unsaved" while edits wait to be serialized. */
  save: SaveState;
  apply: (ops: object[]) => Promise<Patch>;
  undo: () => Promise<Patch>;
  redo: () => Promise<Patch>;
  /** Hands the pending edits to the document and saves them. */
  flush: () => Promise<boolean>;
  /** Reloads from disk, dropping the edits (the user's choice). */
  reload: () => Promise<void>;
  overwrite: () => Promise<boolean>;
  keepBoth: () => Promise<string | null>;
  /** Replaces the summary the session was opened with (a patch changed the layer table). */
  setInfo: (update: (i: Info) => Info) => void;
}

export function useCadSession(vaultId: string, path: string): CadSession {
  const doc = useNoteDocument(vaultId, path, CAD_DEBOUNCE_MS);
  const docRef = useRef(doc);
  useEffect(() => {
    docRef.current = doc;
  });
  const [session, setSession] = useState<Session | null>(null);
  const [error, setError] = useState('');
  const [pending, setPending] = useState(false);
  const idRef = useRef('');
  const pendingRef = useRef(false);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const running = useRef<Promise<void> | null>(null);
  /** Ops sent to the engine and not answered yet: closing waits for them, they are edits too. */
  const ops = useRef(new Set<Promise<unknown>>());
  /** Bumped by every edit, so a serialization knows whether more was drawn while it ran. */
  const editSeq = useRef(0);
  /** Bumped when the drawing is reloaded from disk: what was serialized before is not wanted. */
  const generation = useRef(0);
  /** The latest text the document was given: what its getter returns until the next serialization. */
  const textRef = useRef('');
  /** This mount handed the document at least one edit (so closing has to flush it). */
  const touched = useRef(false);

  const mark = useCallback((p: boolean) => {
    pendingRef.current = p;
    setPending(p);
  }, []);

  // Serializes the session and gives the text to the document; one at a time, after the ops in
  // flight (their edits are part of the text). The drawing counts as handed over only once the
  // document holds the text, so closing in the middle of a serialization still waits for it.
  const commit = useCallback(async (): Promise<void> => {
    clearTimeout(timer.current);
    for (;;) {
      if (ops.current.size) await Promise.allSettled([...ops.current]);
      else if (running.current) await running.current;
      else break;
    }
    if (!pendingRef.current || !idRef.current) return;
    const id = idRef.current;
    const gen = generation.current;
    const seq = editSeq.current;
    const job = (async () => {
      try {
        const text = await api.cad.serialize(id);
        // a reload from disk meanwhile: the edits were discarded on purpose
        if (generation.current !== gen) return;
        textRef.current = text;
        touched.current = true;
        docRef.current.edit(text);
        if (editSeq.current === seq) mark(false); // else more was drawn: it is still pending
      } catch (e) {
        if (generation.current === gen) setError(errorMessage(e));
      }
    })();
    running.current = job;
    try {
      await job;
    } finally {
      running.current = null;
    }
  }, [mark]);

  // The document is marked as changed right away, with the text it has: an external change of the
  // file meanwhile is then a conflict, and never replaces what was drawn and not serialized yet.
  // The text it holds is replaced by the serialization a moment later.
  const dirtyNow = useCallback(() => {
    touched.current = true;
    editSeq.current++;
    docRef.current.edit(() => textRef.current);
    mark(true);
  }, [mark]);

  const schedule = useCallback(() => {
    clearTimeout(timer.current);
    timer.current = setTimeout(() => void commit(), SERIALIZE_DEBOUNCE_MS);
  }, [commit]);

  // Opens the session whenever the text was (re)loaded from disk.
  const { status, version } = doc;
  useEffect(() => {
    if (status !== 'ready') return;
    let cancelled = false;
    let opened = '';
    void (async () => {
      try {
        const text = docRef.current.content;
        let fromBytes = false;
        let res;
        if (looksUnreadableAsText(text)) {
          const bin = await api.vault.readBinary(vaultId, path);
          res = await api.cad.openData(bin.data);
          fromBytes = true;
        } else {
          res = await api.cad.open(text);
        }
        if (cancelled) return void closeQuietly(res.sessionId);
        opened = res.sessionId;
        idRef.current = opened;
        textRef.current = text;
        mark(false);
        setError('');
        setSession({ id: opened, info: res, fromBytes });
      } catch (e) {
        if (!cancelled) {
          idRef.current = '';
          setSession(null);
          setError(errorMessage(e));
        }
      }
    })();
    return () => {
      cancelled = true;
      if (!opened) return;
      const id = opened;
      void (async () => {
        // closing the tab with edits not serialized (or ops not answered): they go to the
        // document first; the session is still the current one while that is awaited
        if (idRef.current === id) await commit();
        if (idRef.current === id) idRef.current = '';
        await closeQuietly(id);
      })();
    };
  }, [status, version, vaultId, path, mark, commit]);

  const run = useCallback(
    async (f: (id: string) => Promise<Patch>): Promise<Patch> => {
      const id = idRef.current;
      if (!id) throw new Error('no-session: the drawing is not open');
      const gen = generation.current;
      // optimistic: the op may be answered after the tab was closed, and must not be lost then
      dirtyNow();
      const call = f(id);
      const tracked = call.then(
        () => undefined,
        () => undefined,
      );
      ops.current.add(tracked);
      try {
        return await call;
      } finally {
        ops.current.delete(tracked);
        if (generation.current === gen) schedule();
      }
    },
    [dirtyNow, schedule],
  );

  const apply = useCallback(
    (ops: object[]) => run((id) => api.cad.apply(id, ops as CadModel.Op[])),
    [run],
  );
  const undo = useCallback(() => run((id) => api.cad.undo(id)), [run]);
  const redo = useCallback(() => run((id) => api.cad.redo(id)), [run]);

  const flush = useCallback(async (): Promise<boolean> => {
    await commit();
    return docRef.current.flush();
  }, [commit]);

  const reload = useCallback(async (): Promise<void> => {
    clearTimeout(timer.current);
    generation.current++;
    mark(false); // the edits are discarded: nothing may be serialized over the reloaded file
    await docRef.current.reload();
  }, [mark]);

  const overwrite = useCallback(async (): Promise<boolean> => {
    await commit();
    return docRef.current.overwrite();
  }, [commit]);

  const keepBoth = useCallback(async (): Promise<string | null> => {
    await commit();
    return docRef.current.keepBoth();
  }, [commit]);

  const setInfo = useCallback((update: (i: Info) => Info) => {
    setSession((s) => (s ? { ...s, info: update(s.info) } : s));
  }, []);

  // Let "load workspace", closing the vault and quitting write the drawing too: its edits live in the
  // engine until serialized, which the document's own flusher does not know.
  useEffect(
    () =>
      registerNoteFlusher({
        vaultId,
        path,
        flush,
        rescue: async () => {
          await commit();
          return docRef.current.keepBoth();
        },
        dirty: () => pendingRef.current || docRef.current.save !== 'saved',
      }),
    [vaultId, path, flush, commit],
  );

  // On closing the tab: what was drawn last goes to the document and is saved (the document's own
  // cleanup has run before this one and saw nothing to save).
  useEffect(
    () => () => {
      clearTimeout(timer.current);
      if (!touched.current) return;
      const d = docRef.current;
      void (async () => {
        await commit();
        if (await d.flush()) return;
        try {
          const copy = await d.keepBoth();
          if (copy) await reportFlush({ failed: [], rescued: [copy] });
        } catch (e) {
          console.error('clarae: unsaved edits of ' + path + ' could not be written', e);
          await reportFlush({ failed: [path], rescued: [] });
        }
      })();
    },
    [path, commit],
  );

  const save: SaveState = pending && doc.save === 'saved' ? 'dirty' : doc.save;
  return {
    doc,
    session,
    error,
    pending,
    save,
    apply,
    undo,
    redo,
    flush,
    reload,
    overwrite,
    keepBoth,
    setInfo,
  };
}
