import { useCallback, useEffect, useRef, useState } from 'react';
import { api } from '../app/api';
import { onVaultChanges, type VaultChangeBatch } from '../app/fileChanges';
import { dialog } from '../ui/dialogs';
import { viewIndexByName } from './model';
import type { BaseInfo, BasePatch, BaseResult, ViewPatch } from './types';
import { errorMessage } from '../util/errors';
import { isConfigPath } from '../platform/vaultPaths';

interface Options {
  vaultId: string;
  path: string;
  /** The note containing the base ("this" in expressions); the base itself when opened directly. */
  thisPath: string;
  /** Initial view by name (embeds: `![[x.base#View]]`). */
  viewName?: string;
  /** Embeds return false once their host element left the document, which stops the refresh. */
  isAlive?: () => boolean;
  onDetached?: () => void;
}

export interface BaseState {
  info: BaseInfo | null;
  result: BaseResult | null;
  viewIndex: number;
  error: string;
  loading: boolean;
  selectView: (i: number) => void;
  /** Edits a view of the file: the one shown, or the one at viewIndex. */
  patchView: (patch: ViewPatch, viewIndex?: number) => Promise<void>;
  /**
   * Edits the file as a whole (add, remove or duplicate a view; the filters of every view). Resolves
   * true when it was written; `select` is the view shown afterwards.
   */
  patchBase: (patch: BasePatch, select?: number) => Promise<boolean>;
  /** The full-text search the rows are restricted to ('' = none). */
  query: string;
  setQuery: (q: string) => void;
  setCell: (rowPath: string, key: string, hash: string, value: unknown) => Promise<void>;
  /** Several properties of a row in one write (a kanban card moved, ADR-0072); null removes one. */
  setProps: (rowPath: string, hash: string, props: Record<string, unknown>) => Promise<boolean>;
  reload: () => void;
  /** Like reload, resolved once the base shown is the one just read. */
  refresh: () => Promise<void>;
  /** The hash of the file as the last load or write left it (not the one a render captured). */
  hash: () => string;
  /** Records the hash a write of the file returned, before the next one reads it. */
  track: (hash: string) => void;
}

const message = (e: unknown): string => errorMessage(e);

/** Quiet time after the last vault change before the base runs again. */
export const REFRESH_MS = 300;

const isConfig = isConfigPath;

/**
 * Whether a batch of file changes can change a base's result. Any file of the vault can be a row
 * (file.* properties, attachments included) and any note's properties can match its filters,
 * the containing note's own ("this") among them; only the app's settings under .clarae/ cannot.
 */
export function baseNeedsRefresh(batch: VaultChangeBatch): boolean {
  return batch.unknown || batch.changes.some((c) => !isConfig(c.path));
}

/** The previous value when the new one has the same content: the table is not redrawn. */
function same<T>(prev: T | null, next: T): T {
  return prev !== null && JSON.stringify(prev) === JSON.stringify(next) ? prev : next;
}

/** Loads a .base file and the result of one of its views; refreshes when the vault changes. */
export function useBase(o: Options): BaseState {
  const { vaultId, path, thisPath, viewName, isAlive, onDetached } = o;
  const [info, setInfo] = useState<BaseInfo | null>(null);
  const [result, setResult] = useState<BaseResult | null>(null);
  const [viewIndex, setViewIndex] = useState(-1);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);
  // The search belongs to one base: another base (or vault) starts without it.
  const [asked, setAsked] = useState({ base: '', q: '' });
  const base = `${vaultId}\n${path}`;
  const query = asked.base === base ? asked.q : '';
  const seq = useRef(0);
  const viewRef = useRef(-1);
  const queryRef = useRef('');
  // The last hash known of the file: set by every load and by the answer of every write, so two edits
  // in a row never carry the one a render captured before the first was written.
  const hashRef = useRef('');

  const load = useCallback(async () => {
    const my = ++seq.current;
    try {
      const bi = await api.bases.load(vaultId, path);
      if (my !== seq.current) return;
      hashRef.current = bi.hash;
      setInfo((prev) => same(prev, bi));
      if (bi.parseError) {
        setResult(null);
        setError(bi.parseError);
        return;
      }
      const idx =
        viewRef.current >= 0 && viewRef.current < bi.views.length
          ? viewRef.current
          : viewIndexByName(bi, viewName ?? '');
      if (bi.views.length === 0) {
        setResult(null);
        setError('');
        return;
      }
      const q = queryRef.current.trim();
      const res = q
        ? await api.bases.runWithOptions(vaultId, path, idx, thisPath, { query: q })
        : await api.bases.run(vaultId, path, idx, thisPath);
      if (my !== seq.current) return;
      viewRef.current = idx;
      setViewIndex(idx);
      setResult((prev) => same(prev, res));
      setError('');
    } catch (e) {
      if (my === seq.current) setError(message(e));
    } finally {
      if (my === seq.current) setLoading(false);
    }
  }, [vaultId, path, thisPath, viewName]);

  useEffect(() => {
    viewRef.current = -1;
    queryRef.current = '';
    hashRef.current = '';
    const timer = setTimeout(() => void load(), 0);
    return () => clearTimeout(timer);
  }, [load]);

  // Results of a load that started before the hook unmounted are dropped.
  useEffect(
    () => () => {
      seq.current++;
    },
    [],
  );

  // Refreshes after vault changes: bursts are coalesced, and while a run is in flight (it may take
  // seconds on a large vault) the next one waits for it instead of piling up on the core.
  const loadRef = useRef(load);
  useEffect(() => {
    loadRef.current = load;
  }, [load]);
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout> | undefined;
    let running = false;
    let again = false;
    let stopped = false;
    const refresh = async (): Promise<void> => {
      if (running) {
        again = true;
        return;
      }
      running = true;
      try {
        await loadRef.current();
      } finally {
        running = false;
      }
      if (again && !stopped) {
        again = false;
        void refresh();
      }
    };
    const off = onVaultChanges((batch) => {
      if (batch.vaultId !== vaultId || !baseNeedsRefresh(batch)) return;
      if (isAlive && !isAlive()) {
        onDetached?.();
        return;
      }
      clearTimeout(timer);
      timer = setTimeout(() => void refresh(), REFRESH_MS);
    });
    return () => {
      stopped = true;
      clearTimeout(timer);
      off();
    };
  }, [vaultId, isAlive, onDetached]);

  const selectView = useCallback(
    (i: number) => {
      viewRef.current = i;
      setViewIndex(i);
      void load();
    },
    [load],
  );

  const patchView = useCallback(
    async (patch: ViewPatch, viewIndex?: number) => {
      if (!hashRef.current) return;
      try {
        const res = await api.bases.updateView(
          vaultId,
          path,
          viewIndex ?? Math.max(0, viewRef.current),
          patch,
          hashRef.current,
        );
        hashRef.current = res.hash;
      } catch (e) {
        await dialog.error(e);
      }
      await load();
    },
    [vaultId, path, load],
  );

  const patchBase = useCallback(
    async (patch: BasePatch, select?: number) => {
      if (!hashRef.current) return false;
      let ok = true;
      try {
        const res = await api.bases.updateBase(vaultId, path, patch, hashRef.current);
        hashRef.current = res.hash;
        if (select !== undefined) viewRef.current = select;
      } catch (e) {
        ok = false;
        await dialog.error(e);
      }
      await load();
      return ok;
    },
    [vaultId, path, load],
  );

  const setQuery = useCallback(
    (q: string) => {
      if (queryRef.current === q) return;
      queryRef.current = q;
      setAsked({ base, q });
      void load();
    },
    [load, base],
  );

  const setCell = useCallback(
    async (rowPath: string, key: string, hash: string, value: unknown) => {
      try {
        await api.bases.updateProperty(vaultId, rowPath, key, value, hash);
      } catch (e) {
        await dialog.error(e);
      }
      await load();
    },
    [vaultId, load],
  );

  const setProps = useCallback(
    async (rowPath: string, hash: string, props: Record<string, unknown>) => {
      let ok = true;
      try {
        await api.bases.updateProperties(vaultId, rowPath, props, hash);
      } catch (e) {
        // A note changed meanwhile (another device, an editor) is not overwritten: the board reloads.
        // The dialog is not awaited: the card rolls back and the board reloads behind it.
        ok = false;
        void dialog.error(e);
      }
      await load();
      return ok;
    },
    [vaultId, load],
  );

  return {
    info,
    result,
    viewIndex,
    error,
    loading,
    selectView,
    patchView,
    patchBase,
    query,
    setQuery,
    setCell,
    setProps,
    reload: () => void load(),
    refresh: load,
    hash: () => hashRef.current,
    track: (h: string) => {
      hashRef.current = h;
    },
  };
}
