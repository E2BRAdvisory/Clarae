// The spreadsheet editor (ADR-0075), lazy-loaded by NoteView. The XLSX is opened in the Go engine
// (api.sheet): the view keeps a window of formatted cells around the viewport, draws it on a <canvas>
// (paint.ts) and sends every edit as a command (Apply), saving with the serialized workbook.
import i18next from 'i18next';
import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ClipboardEvent,
  type KeyboardEvent as ReactKeyboardEvent,
  type MouseEvent as ReactMouseEvent,
} from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../app/api';
import type { OfficeModel, SheetModel } from '../app/api';
import { downloadVaultFile, openExternally } from '../app/openFile';
import { displayName, displayPath } from '../embeds/media';
import { registerExporter } from '../office/exporters';
import { useBinaryDocument, type Serializer } from '../editor/useBinaryDocument';
import { useCan } from '../platform';
import { infoOf, useSync } from '../state/sync';
import { Icon } from '../shell/icons';
import { ContextMenu, type MenuItem } from '../ui/ContextMenu';
import { dialog } from '../ui/dialogs';
import { decodeBase64, encodeBase64 } from '../util/base64';
import { errorMessage } from '../util/errors';
import { CellCache, registerDraft, settleSession, trackOp } from './cache';
import { sheetExporter } from './exporter';
import {
  cellKey,
  HEADER_H,
  HEADER_W,
  MAX_COL,
  MAX_ROW,
  contains,
  geometryOf,
  growToMerges,
  indexAtScreen,
  jumpEdge,
  parseRef,
  rangeRef,
  refOf,
  selRect,
  single,
  step,
  tsvOf,
  tsvSize,
  type Geometry,
  type Rect,
  type Sel,
} from './model';
import { paintGrid, partsOf, readTheme, scrollSpans, screenRect, visibleQuads } from './paint';
import './sheet.css';

type Op = SheetModel.Op;
const mkOp = (o: Partial<Op> & { op: string }): Op => o as Op;

const NO_WINDOW = null as unknown as SheetModel.Window;

const lang = (): 'it' | 'en' => (i18next.language.startsWith('it') ? 'it' : 'en');

/** Rows and columns kept around the viewport, in viewports, so a scroll rarely waits for the engine. */
/** A copy beyond this many cells is refused: it would be one huge request and clipboard. */
const COPY_MAX_CELLS = 1_000_000;
const MARGIN_ROWS = 30;
const MARGIN_COLS = 6;

interface Session {
  sid: string;
  opened: OfficeModel.SheetOpened;
}

const raf = (f: () => void): number =>
  typeof requestAnimationFrame === 'function'
    ? requestAnimationFrame(f)
    : (setTimeout(f, 16) as unknown as number);
const caf = (id: number): void =>
  typeof cancelAnimationFrame === 'function' ? cancelAnimationFrame(id) : clearTimeout(id);

/** The tab of a spreadsheet: loads the file, opens a session of the engine and shows the grid. */
export function SheetView({ vaultId, path }: { vaultId: string; path: string }) {
  const { t } = useTranslation();
  const doc = useBinaryDocument(vaultId, path);
  const docRef = useRef(doc);
  useLayoutEffect(() => {
    docRef.current = doc;
  });
  const desktop = useCan('openWithSystemApp');
  const vaultReadOnly = useSync((s) => infoOf(s, vaultId).readOnly);
  // What was opened is tied to the version of the bytes it came from, so a reload shows "loading"
  // without resetting state inside the effect.
  const [opened0, setOpened0] = useState<{ version: number; session: Session } | null>(null);
  const [failed, setFailed] = useState<{ version: number; error: string } | null>(null);
  const fileName = displayName(path);
  // Set first on unmount (cleanups run in declaration order), so the session cleanup can tell a close
  // from a reload.
  const unmounting = useRef(false);
  useEffect(() => {
    unmounting.current = false;
    return () => {
      unmounting.current = true;
    };
  }, []);

  // A session per version of the bytes: a reload from disk opens the new file; the old session is
  // closed once the pending save has read it (the serializer of useBinaryDocument needs it open).
  const { status, version } = doc;
  useEffect(() => {
    if (status !== 'ready') return;
    let cancelled = false;
    let sid = '';
    void (async () => {
      try {
        const o = await api.sheet.open(
          encodeBase64(docRef.current.data),
          path.split('/').pop() ?? path,
        );
        sid = o.sessionId;
        if (cancelled) {
          if (sid) void api.sheet.close(sid).catch(() => undefined);
          return;
        }
        if (sid) await api.sheet.setLocale(sid, lang());
        if (cancelled) return;
        setOpened0({ version, session: { sid, opened: o } });
      } catch (e) {
        if (!cancelled) setFailed({ version, error: errorMessage(e) });
      }
    })();
    return () => {
      cancelled = true;
      const id = sid;
      if (!id) return;
      void (async () => {
        // On a close the draft and the commands in flight are finished and saved first; on a reload
        // from disk the user chose to drop them.
        const worked = await settleSession(id, unmounting.current);
        try {
          if (unmounting.current) {
            // A save that ran while a command was still in flight did not hold it: save again.
            if (worked)
              docRef.current.markDirty(async () => decodeBase64(await api.sheet.serialize(id)));
            await docRef.current.finish();
          } else await docRef.current.current();
        } catch {
          // a failed save is reported by the document itself
        }
        void api.sheet.close(id).catch(() => undefined);
      })();
    };
  }, [status, version, path]);

  const keepBoth = async (): Promise<void> => {
    try {
      const copy = await doc.keepBoth();
      if (copy)
        await dialog.alert(t('editor.keptBothTitle'), t('office.sheet.keptBoth', { path: copy }));
    } catch (e) {
      await dialog.error(e);
    }
  };

  const session = opened0?.version === version ? opened0.session : null;
  const openError = failed?.version === version ? failed.error : '';
  const saveLabel = t(`office.save.${doc.save}`);
  const opened = session?.opened;
  const unsupported = opened?.reason?.startsWith('unsupported-format') === true && !session?.sid;
  const readOnly = (opened?.readOnly ?? false) || vaultReadOnly;
  const reason = opened?.reason?.replace(/^unsupported-format:\s*/, '') ?? '';
  const openOutside = (
    <button onClick={() => void (desktop ? openExternally(path) : downloadVaultFile(path))}>
      {desktop ? t('openFile.openWithApp') : t('openFile.download')}
    </button>
  );

  return (
    <div className="note-view sheet-view" data-testid="sheet-view">
      <div className="note-header">
        <span className="path" title={path}>
          {displayPath(path)}
        </span>
        <span className={`save-state ${doc.save}`} aria-live="polite">
          {doc.save === 'conflict' ? '' : saveLabel}
        </span>
      </div>
      {doc.save === 'conflict' && (
        <div className="banner" role="alert">
          <span>{t('editor.conflict')}</span>
          <button onClick={() => void doc.reload()}>{t('editor.reload')}</button>
          <button onClick={() => void doc.overwrite()}>{t('editor.overwrite')}</button>
          <button onClick={() => void keepBoth()}>{t('editor.keepBoth')}</button>
        </div>
      )}
      {(doc.status === 'error' || openError) && (
        <div className="banner sheet-error" role="alert">
          {doc.status === 'error' ? doc.error : t('office.sheet.openFailed', { error: openError })}
        </div>
      )}
      {unsupported && (
        <div className="banner" role="status">
          <span>{t('office.sheet.unsupported', { reason })}</span>
          {openOutside}
        </div>
      )}
      {session?.sid && opened?.readOnly && (
        <div className="banner" role="status">
          <span>{t('office.sheet.readOnlyFile', { reason: opened.reason ?? '' })}</span>
          {openOutside}
        </div>
      )}
      {session?.sid && !opened?.readOnly && vaultReadOnly && (
        <div className="banner" role="status">
          <span>{t('office.sheet.readOnlyVault')}</span>
          {openOutside}
        </div>
      )}
      {doc.status === 'loading' || (doc.status === 'ready' && !session && !openError) ? (
        <p className="muted sheet-loading">{t('office.loading')}</p>
      ) : null}
      {session?.sid && (
        <SheetGrid
          key={session.sid}
          sid={session.sid}
          vaultId={vaultId}
          path={path}
          sheets={session.opened.sheets}
          fileName={fileName}
          readOnly={readOnly}
          markDirty={doc.markDirty}
        />
      )}
    </div>
  );
}

interface Edit {
  r: number;
  c: number;
  value: string;
  initial: string;
}

interface Clip {
  /** The text on the system clipboard, to recognise our own copy at paste time. */
  tsv: string;
  rect: Rect;
  sheet: string;
  cut: boolean;
}

type Hit =
  | { kind: 'cell'; r: number; c: number }
  | { kind: 'col'; c: number }
  | { kind: 'row'; r: number }
  | { kind: 'corner' };

interface GridProps {
  sid: string;
  vaultId: string;
  path: string;
  sheets: SheetModel.SheetInfo[];
  fileName: string;
  readOnly: boolean;
  markDirty: (s: Serializer) => void;
}

function SheetGrid({
  sid,
  vaultId,
  path,
  sheets: initialSheets,
  fileName,
  readOnly,
  markDirty,
}: GridProps) {
  const { t, i18n } = useTranslation();
  const gridRef = useRef<HTMLDivElement>(null);
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const firstSheet = (initialSheets.find((s) => !s.hidden) ?? initialSheets[0])?.name ?? '';
  const cache = useMemo(() => new CellCache(sid, firstSheet), [sid, firstSheet]);

  const [sheets, setSheets] = useState(initialSheets);
  const [active, setActive] = useState(firstSheet);
  const [geo, setGeo] = useState<Geometry>(() => geometryOf(null));
  const [sel, setSel] = useState<Sel>(() => single(0, 0));
  const [edit, setEdit] = useState<Edit | null>(null);
  const [menu, setMenu] = useState<{ x: number; y: number; items: MenuItem[] } | null>(null);
  const [error, setError] = useState('');
  const [history, setHistory] = useState({ canUndo: false, canRedo: false });
  const [detail, setDetail] = useState<SheetModel.CellDetail | null>(null);
  const [rev, setRev] = useState(0);
  const [grow, setGrow] = useState({ rows: 0, cols: 0 });
  const [size, setSize] = useState({ w: 0, h: 0 });
  // Scroll position as the render needs it (the edit box follows the cell); the painter reads the ref.
  const [scrollView, setScrollView] = useState({ left: 0, top: 0 });
  const [warn, setWarn] = useState('');
  const [marching, setMarching] = useState<Rect | null>(null);
  const [fillPreview, setFillPreview] = useState<Rect | null>(null);
  const [refDraft, setRefDraft] = useState<string | null>(null);

  // What the handlers read: the latest values, without re-creating them on every render.
  const selRef = useRef(sel);
  const geoRef = useRef(geo);
  const activeRef = useRef(active);
  const sheetsRef = useRef(sheets);
  const editRef = useRef<Edit | null>(null);
  const sizeRef = useRef(size);
  const scrollRef = useRef({ left: 0, top: 0 });
  const clipRef = useRef<Clip | null>(null);
  const rafRef = useRef(0);
  const pumpState = useRef({ busy: false, again: false });
  const committing = useRef(false);
  const saved = useRef(new Map<string, { sel: Sel; left: number; top: number }>());
  const dragCleanup = useRef<(() => void) | null>(null);
  const alive = useRef(true);
  const fillPreviewRef = useRef<Rect | null>(null);
  const barRef = useRef<HTMLInputElement>(null);
  const editorRef = useRef<HTMLInputElement>(null);

  const used = sheets.find((s) => s.name === active);
  const extent = useMemo(
    () => ({
      rows: Math.min(MAX_ROW + 1, Math.max((used?.rows ?? 0) + 30, 100, grow.rows)),
      cols: Math.min(MAX_COL + 1, Math.max((used?.cols ?? 0) + 8, 26, grow.cols)),
    }),
    [used?.rows, used?.cols, grow],
  );
  const extentRef = useRef(extent);
  const activateRef = useRef<((name: string, from?: string) => Promise<void>) | null>(null);
  // A cell beyond the drawn grid is revealed once the grid has grown to hold it.
  const pendingReveal = useRef<{ r: number | null; c: number | null } | null>(null);
  useLayoutEffect(() => {
    selRef.current = sel;
    geoRef.current = geo;
    activeRef.current = active;
    sheetsRef.current = sheets;
    sizeRef.current = size;
    extentRef.current = extent;
  });

  const viewBox = useCallback(() => {
    const s = sizeRef.current;
    return {
      width: s.w || 800,
      height: s.h || 480,
      geo: geoRef.current,
      scrollLeft: scrollRef.current.left,
      scrollTop: scrollRef.current.top,
      extent: extentRef.current,
    };
  }, []);

  // ---- painting ----
  const paint = useCallback(() => {
    rafRef.current = 0;
    const canvas = canvasRef.current;
    if (!canvas) return;
    const vb = viewBox();
    const r = selRect(selRef.current);
    paintGrid(canvas.getContext('2d'), {
      ...vb,
      dpr: globalThis.devicePixelRatio || 1,
      theme: readTheme(canvas),
      cells: cache.cells,
      styles: cache.styles,
      sel: r,
      active: { r: selRef.current.ar, c: selRef.current.ac },
      handle: !readOnly && !editRef.current,
      marching:
        clipRef.current && clipRef.current.sheet === activeRef.current
          ? clipRef.current.rect
          : null,
      fillPreview: fillPreviewRef.current,
    });
  }, [cache, readOnly, viewBox]);
  const schedulePaint = useCallback(() => {
    if (!rafRef.current) rafRef.current = raf(paint);
  }, [paint]);

  // ---- data: the window around the viewport, fetched in the background and coalesced ----
  const pump = useCallback(async (): Promise<void> => {
    const st = pumpState.current;
    if (st.busy) {
      st.again = true;
      return;
    }
    st.busy = true;
    try {
      do {
        st.again = false;
        if (!alive.current || !activeRef.current) break;
        const vb = viewBox();
        const quads = visibleQuads(vb);
        if (quads.length === 0) break;
        const { frozenRows: fr, frozenCols: fc } = vb.geo;
        const grew = (q: Rect, mr: number, mc: number): Rect => ({
          r1: q.r1 >= fr ? Math.max(fr, q.r1 - mr) : q.r1,
          r2: q.r1 >= fr ? Math.min(MAX_ROW, q.r2 + mr) : q.r2,
          c1: q.c1 >= fc ? Math.max(fc, q.c1 - mc) : q.c1,
          c2: q.c1 >= fc ? Math.min(MAX_COL, q.c2 + mc) : q.c2,
        });
        // Fetch as soon as the viewport gets within half a margin of the edge of what is loaded.
        if (cache.has(quads.map((q) => grew(q, MARGIN_ROWS / 2, MARGIN_COLS / 2)))) break;
        const ok = await cache.load(quads.map((q) => grew(q, MARGIN_ROWS, MARGIN_COLS)));
        if (!alive.current) break;
        if (ok) schedulePaint();
        else st.again = true;
      } while (st.again);
    } catch (e) {
      if (alive.current) setError(errorMessage(e));
    } finally {
      st.busy = false;
    }
  }, [cache, schedulePaint, viewBox]);

  const loadLayout = useCallback(
    async (name: string): Promise<void> => {
      const l = await api.sheet.layout(sid, name);
      if (!alive.current || activeRef.current !== name) return;
      const g = geometryOf(l);
      geoRef.current = g;
      setGeo(g);
    },
    [sid],
  );

  // ---- history, saving ----
  const serializer = useCallback(
    (): Serializer => async () => decodeBase64(await api.sheet.serialize(sid)),
    [sid],
  );

  const afterChange = useCallback(
    async (p: SheetModel.Patch, structural: boolean): Promise<void> => {
      await cache.patch(p);
      if (!alive.current) return;
      setSheets(p.sheets);
      sheetsRef.current = p.sheets;
      setHistory({ canUndo: p.canUndo, canRedo: p.canRedo });
      try {
        if (!p.sheets.some((s) => s.name === activeRef.current)) {
          // The active sheet is gone (deleted): move to one that is left, not to its stale layout.
          const left = p.sheets.find((s) => !s.hidden) ?? p.sheets[0];
          if (left) await activateRef.current?.(left.name);
        } else if (p.reload || structural) await loadLayout(activeRef.current);
      } catch (e) {
        if (alive.current) setError(errorMessage(e));
      }
      setRev((n) => n + 1);
      schedulePaint();
      void pump();
    },
    [cache, loadLayout, pump, schedulePaint],
  );

  /** Runs commands as one undoable step. Throws the engine's error. */
  const applyOps = useCallback(
    async (ops: Op[], onApplied?: () => void): Promise<void> => {
      // Marked before the command is sent: the serializer reads the engine when the save runs, which
      // is after this command, so closing the tab or a reload from disk cannot lose it.
      markDirty(serializer());
      const p = await trackOp(sid, api.sheet.apply(sid, ops, cache.window() ?? NO_WINDOW));
      onApplied?.();
      await afterChange(
        p,
        ops.some((o) => o.op !== 'setCell' && o.op !== 'clear'),
      );
    },
    [afterChange, cache, markDirty, serializer, sid],
  );

  const run = useCallback(
    async (ops: Op[], onApplied?: () => void): Promise<boolean> => {
      if (readOnly) return false;
      try {
        await applyOps(ops, onApplied);
        if (alive.current) setError('');
        return true;
      } catch (e) {
        if (alive.current) setError(errorMessage(e));
        return false;
      }
    },
    [applyOps, readOnly],
  );

  const history1 = useCallback(
    async (undo: boolean): Promise<void> => {
      if (readOnly) return;
      try {
        const w = cache.window() ?? NO_WINDOW;
        markDirty(serializer());
        const p = await trackOp(sid, undo ? api.sheet.undo(sid, w) : api.sheet.redo(sid, w));
        await afterChange(p, true);
        setError('');
      } catch (e) {
        setError(errorMessage(e));
      }
    },
    [afterChange, cache, markDirty, readOnly, serializer, sid],
  );

  // ---- selection and scrolling ----
  const ensureVisible = useCallback((r: number | null, c: number | null) => {
    const el = gridRef.current;
    if (!el) return;
    const g = geoRef.current;
    const s = sizeRef.current;
    const w = s.w || 800;
    const h = s.h || 480;
    let { left, top } = scrollRef.current;
    if (r !== null && r >= g.frozenRows) {
      const from = g.rows.offset(r) - g.rows.offset(g.frozenRows);
      const to = g.rows.offset(r) + g.rows.size(r) - (h - HEADER_H);
      if (top > from) top = from;
      else if (top < to) top = to;
    }
    if (c !== null && c >= g.frozenCols) {
      const from = g.cols.offset(c) - g.cols.offset(g.frozenCols);
      const to = g.cols.offset(c) + g.cols.size(c) - (w - HEADER_W);
      if (left > from) left = from;
      else if (left < to) left = to;
    }
    left = Math.max(0, left);
    top = Math.max(0, top);
    if (left !== scrollRef.current.left || top !== scrollRef.current.top) {
      el.scrollLeft = left;
      el.scrollTop = top;
      scrollRef.current = { left, top };
      setScrollView({ ...scrollRef.current });
    }
  }, []);

  const select = useCallback(
    (next: Sel, reveal = true) => {
      selRef.current = next;
      setSel(next);
      const rr = next.fr < MAX_ROW ? next.fr : null;
      const cc = next.fc < MAX_COL ? next.fc : null;
      if (reveal) {
        const e0 = extentRef.current;
        if ((rr !== null && rr >= e0.rows) || (cc !== null && cc >= e0.cols))
          pendingReveal.current = { r: rr, c: cc };
        ensureVisible(rr, cc);
      }
      // Typing near the edge of the drawn grid makes room for more.
      const e = extentRef.current;
      if (next.fr < MAX_ROW && next.fr > e.rows - 10)
        setGrow((g) => ({ ...g, rows: Math.min(MAX_ROW + 1, next.fr + 40) }));
      if (next.fc < MAX_COL && next.fc > e.cols - 4)
        setGrow((g) => ({ ...g, cols: Math.min(MAX_COL + 1, next.fc + 10) }));
      schedulePaint();
      void pump();
    },
    [ensureVisible, pump, schedulePaint],
  );

  const onScroll = useCallback(() => {
    const el = gridRef.current;
    if (!el) return;
    scrollRef.current = { left: el.scrollLeft, top: el.scrollTop };
    const e = extentRef.current;
    const s = sizeRef.current;
    const g = geoRef.current;
    // Near the end of the drawn rows or columns: grow, like an unbounded sheet.
    if (el.scrollTop + (s.h || 480) > HEADER_H + g.rows.offset(e.rows) - 200 && e.rows <= MAX_ROW)
      setGrow((x) => ({ ...x, rows: Math.min(MAX_ROW + 1, e.rows + 100) }));
    if (el.scrollLeft + (s.w || 800) > HEADER_W + g.cols.offset(e.cols) - 200 && e.cols <= MAX_COL)
      setGrow((x) => ({ ...x, cols: Math.min(MAX_COL + 1, e.cols + 10) }));
    if (editRef.current) setScrollView({ ...scrollRef.current });
    schedulePaint();
    void pump();
  }, [pump, schedulePaint]);

  // ---- activation of a sheet ----
  const activate = useCallback(
    async (name: string, from?: string): Promise<void> => {
      if (from)
        saved.current.set(from, {
          sel: selRef.current,
          left: scrollRef.current.left,
          top: scrollRef.current.top,
        });
      cache.rename(name);
      cache.clear();
      activeRef.current = name;
      setActive(name);
      setGrow({ rows: 0, cols: 0 });
      setMarching(null);
      try {
        await loadLayout(name);
      } catch (e) {
        if (alive.current) setError(errorMessage(e));
        return;
      }
      const back = saved.current.get(name);
      const next = back?.sel ?? single(0, 0);
      selRef.current = next;
      setSel(next);
      const el = gridRef.current;
      if (el) {
        el.scrollLeft = back?.left ?? 0;
        el.scrollTop = back?.top ?? 0;
        scrollRef.current = { left: el.scrollLeft, top: el.scrollTop };
      }
      setScrollView({ ...scrollRef.current });
      setRev((n) => n + 1);
      schedulePaint();
      void pump();
    },
    [cache, loadLayout, pump, schedulePaint],
  );

  useLayoutEffect(() => {
    activateRef.current = activate;
  }, [activate]);

  // What the export commands (sheet:export-csv, sheet:export-pdf) act on while this tab is in front.
  useEffect(
    () =>
      registerExporter(
        sheetExporter({
          vaultId,
          path,
          sid,
          active: () => ({ name: activeRef.current, count: sheetsRef.current.length }),
        }),
      ),
    [vaultId, path, sid],
  );

  // What an unmount still owes the document: the draft being typed, then the commands in flight.
  useEffect(() => {
    registerDraft(sid, async () => {
      const e = editRef.current;
      if (!e || e.value === e.initial || readOnly) return;
      editRef.current = null;
      try {
        await applyOps([
          mkOp({ op: 'setCell', sheet: activeRef.current, row: e.r, col: e.c, value: e.value }),
        ]);
      } catch (err) {
        // the tab is closing: the engine's refusal has nobody to be shown to
        console.error('clarae: the cell being typed could not be committed', err);
      }
    });
  }, [sid, readOnly, applyOps]);

  useEffect(() => {
    alive.current = true;
    // The first sheet is the initial state; the effect only brings in its geometry and cells.
    if (firstSheet)
      void loadLayout(firstSheet)
        .then(() => {
          setRev((n) => n + 1);
        })
        .catch((e: unknown) => {
          if (alive.current) setError(errorMessage(e));
        });
    return () => {
      alive.current = false;
      dragCleanup.current?.();
      if (rafRef.current) caf(rafRef.current);
    };
  }, [firstSheet, loadLayout]);

  // The language of the numbers and dates follows the interface.
  const langRef = useRef(i18n.language);
  useEffect(() => {
    if (langRef.current === i18n.language) return;
    langRef.current = i18n.language;
    void (async () => {
      try {
        await api.sheet.setLocale(sid, lang());
        cache.clear();
        setRev((n) => n + 1);
        schedulePaint();
        void pump();
      } catch (e) {
        setError(errorMessage(e));
      }
    })();
  }, [i18n.language, sid, cache, pump, schedulePaint]);

  // The size of the viewport.
  useLayoutEffect(() => {
    const el = gridRef.current;
    if (!el) return;
    const measure = (): void => {
      const w = el.clientWidth;
      const h = el.clientHeight;
      setSize((p) => (p.w === w && p.h === h ? p : { w, h }));
    };
    measure();
    if (typeof ResizeObserver === 'undefined') return;
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  useLayoutEffect(() => {
    const p = pendingReveal.current;
    if (p) {
      pendingReveal.current = null;
      ensureVisible(p.r, p.c);
    }
  }, [extent, ensureVisible]);

  // A change of theme repaints the canvas, which reads the tokens only when it draws.
  useEffect(() => {
    if (typeof MutationObserver === 'undefined') return;
    const mo = new MutationObserver(() => schedulePaint());
    mo.observe(document.documentElement, { attributes: true });
    return () => mo.disconnect();
  }, [schedulePaint]);

  useLayoutEffect(() => {
    schedulePaint();
    void pump();
  }, [geo, size, extent, sel, marching, fillPreview, rev, scrollView, edit, schedulePaint, pump]);

  // The formula bar: what the active cell holds.
  useEffect(() => {
    if (!active) return;
    let live = true;
    api.sheet
      .cell(sid, active, sel.ar, sel.ac)
      .then((d) => {
        if (!live) return;
        setDetail(d);
        const w = cache.cells.get(cellKey(sel.ar, sel.ac))?.w;
        setWarn(w ? t(`office.sheet.warn.${w}`, { defaultValue: w }) : '');
      })
      .catch(() => live && setDetail(null));
    return () => {
      live = false;
    };
  }, [sid, active, sel.ar, sel.ac, rev, cache, t]);

  // ---- editing ----
  const focusGrid = (): void => gridRef.current?.focus();

  const startEdit = useCallback(
    async (typed?: string): Promise<void> => {
      if (readOnly || editRef.current) return;
      const { ar: r, ac: c } = selRef.current;
      let initial = typed ?? '';
      if (typed === undefined) {
        try {
          initial = (await api.sheet.cell(sid, activeRef.current, r, c)).input;
        } catch (e) {
          setError(errorMessage(e));
          return;
        }
      }
      const e: Edit = { r, c, value: initial, initial: typed === undefined ? initial : '' };
      editRef.current = e;
      setEdit(e);
    },
    [readOnly, sid],
  );

  useEffect(() => {
    if (!edit || document.activeElement === barRef.current) return;
    const el = editorRef.current;
    if (!el) return;
    el.focus();
    el.setSelectionRange(el.value.length, el.value.length);
    // Only when an edit starts.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [edit === null]);

  const endEdit = useCallback(() => {
    editRef.current = null;
    setEdit(null);
  }, []);

  const commit = useCallback(
    async (dr: number, dc: number): Promise<void> => {
      const e = editRef.current;
      if (!e || committing.current) return;
      committing.current = true;
      try {
        const moveAfter = (): void => {
          endEdit();
          focusGrid();
          if (dr !== 0 || dc !== 0) {
            const to = step(e.r, e.c, dr, dc, geoRef.current.merges);
            select(single(to.r, to.c));
          }
        };
        if (e.value === e.initial) return moveAfter();
        const ok = await run([
          mkOp({ op: 'setCell', sheet: activeRef.current, row: e.r, col: e.c, value: e.value }),
        ]);
        if (ok && alive.current) moveAfter();
      } finally {
        committing.current = false;
      }
    },
    [endEdit, run, select],
  );

  const cancelEdit = useCallback(() => {
    endEdit();
    setError('');
    focusGrid();
  }, [endEdit]);

  const setDraft = (value: string): void => {
    const e = editRef.current;
    if (!e) return;
    const next = { ...e, value };
    editRef.current = next;
    setEdit(next);
  };

  const editorKeys = (ev: ReactKeyboardEvent<HTMLInputElement>): void => {
    if (ev.nativeEvent.isComposing) return;
    if (ev.key === 'Enter') {
      ev.preventDefault();
      void commit(ev.shiftKey ? -1 : 1, 0);
    } else if (ev.key === 'Tab') {
      ev.preventDefault();
      void commit(0, ev.shiftKey ? -1 : 1);
    } else if (ev.key === 'Escape') {
      ev.preventDefault();
      cancelEdit();
    }
  };

  const editorBlur = (ev: React.FocusEvent, other: 'bar' | 'cell'): void => {
    // Focus moving between the cell and the formula bar keeps the edit going.
    const to = other === 'bar' ? barRef.current : editorRef.current;
    if (ev.relatedTarget && ev.relatedTarget === to) return;
    void commit(0, 0);
  };

  // ---- clipboard ----
  const usedRect = (r: Rect): Rect => {
    const u = sheetsRef.current.find((s) => s.name === activeRef.current);
    return {
      r1: r.r1,
      c1: r.c1,
      r2: Math.min(r.r2, Math.max((u?.rows ?? 1) - 1, r.r1)),
      c2: Math.min(r.c2, Math.max((u?.cols ?? 1) - 1, r.c1)),
    };
  };

  const copySel = (e: ClipboardEvent, cut: boolean): void => {
    if (editRef.current) return; // the text field handles its own
    e.preventDefault();
    if (cut && readOnly) return;
    const rect = usedRect(growToMerges(selRect(selRef.current), geoRef.current.merges));
    const sheet = activeRef.current;
    const finish = (tsv: string): void => {
      clipRef.current = { tsv, rect, sheet, cut };
      setMarching(rect);
    };
    if ((rect.r2 - rect.r1 + 1) * (rect.c2 - rect.c1 + 1) > COPY_MAX_CELLS) {
      setError(t('office.sheet.copyTooLarge'));
      return;
    }
    if (cache.has([rect])) {
      const tsv = tsvOf(rect, (r, c) => cache.text(r, c));
      e.clipboardData.setData('text/plain', tsv);
      finish(tsv);
      return;
    }
    // A range the view does not hold: ask the engine, then write the clipboard from the gesture.
    void (async () => {
      let tsv: string;
      try {
        const cells = (await api.sheet.query(sid, sheet, rect.r1, rect.c1, rect.r2, rect.c2)) ?? [];
        const at = new Map(cells.map((c) => [c.r * (MAX_COL + 1) + c.c, c.t]));
        tsv = tsvOf(rect, (r, c) => at.get(r * (MAX_COL + 1) + c) ?? '');
      } catch (err) {
        setError(errorMessage(err));
        return;
      }
      try {
        await navigator.clipboard.writeText(tsv);
      } catch {
        setError(t('office.sheet.copyFailed'));
        return;
      }
      finish(tsv);
    })();
  };

  const pasteText = async (text: string): Promise<void> => {
    if (readOnly || editRef.current) return;
    const r = selRect(selRef.current);
    const sheet = activeRef.current;
    const clip = clipRef.current;
    const norm = (s: string): string => s.replace(/\r\n/g, '\n');
    const own = clip !== null && norm(clip.tsv) === norm(text);
    let dims: { rows: number; cols: number };
    let op: Op;
    if (own && clip) {
      dims = { rows: clip.rect.r2 - clip.rect.r1 + 1, cols: clip.rect.c2 - clip.rect.c1 + 1 };
      op = mkOp({
        op: 'paste',
        sheet,
        row: r.r1,
        col: r.c1,
        source: clip.rect,
        sourceSheet: clip.sheet,
        cut: clip.cut,
      });
    } else {
      dims = tsvSize(text);
      op = mkOp({ op: 'paste', sheet, row: r.r1, col: r.c1, tsv: text });
    }
    if (await run([op])) {
      if (own && clip?.cut) {
        clipRef.current = null;
        setMarching(null);
      }
      select({
        ar: r.r1,
        ac: r.c1,
        fr: Math.min(MAX_ROW, r.r1 + dims.rows - 1),
        fc: Math.min(MAX_COL, r.c1 + dims.cols - 1),
      });
    }
  };

  // ---- commands on the selection ----
  const clearSel = (): void => {
    const range = selRect(selRef.current);
    void run([mkOp({ op: 'clear', sheet: activeRef.current, range: range })]);
  };

  const fillSel = (down: boolean): void => {
    const r = selRect(selRef.current);
    const source = down ? { ...r, r2: r.r1 } : { ...r, c2: r.c1 };
    if (source.r2 === r.r2 && source.c2 === r.c2) return;
    void run([
      mkOp({
        op: 'fill',
        sheet: activeRef.current,
        range: r,
        source: source,
        mode: 'copy',
      }),
    ]);
  };

  const mergeSel = async (merge: boolean): Promise<void> => {
    if (readOnly) return;
    const range = growToMerges(selRect(selRef.current), geoRef.current.merges);
    const sheet = activeRef.current;
    try {
      await applyOps([mkOp({ op: merge ? 'merge' : 'unmerge', sheet, range })]);
      setError('');
    } catch (e) {
      // The engine refuses to drop content silently: ask, then repeat with force.
      if (merge && /repeat with force/.test(errorMessage(e))) {
        if (
          await dialog.confirm(t('office.sheet.mergeTitle'), t('office.sheet.mergeDiscard'), true)
        )
          await run([mkOp({ op: 'merge', sheet, range, force: true })]);
      } else setError(errorMessage(e));
    }
  };

  const sortSel = (desc: boolean): void => {
    const r = selRect(selRef.current);
    const whole = r.r1 === r.r2 && r.c1 === r.c2;
    const u = sheetsRef.current.find((s) => s.name === activeRef.current);
    const g = geoRef.current;
    // A single cell sorts the table around it (the used area); a header is the frozen first row.
    const range: Rect = whole
      ? { r1: 0, c1: 0, r2: Math.max((u?.rows ?? 1) - 1, 0), c2: Math.max((u?.cols ?? 1) - 1, 0) }
      : usedRect(r);
    const col = Math.min(Math.max(selRef.current.ac, range.c1), range.c2);
    void run([
      mkOp({
        op: 'sort',
        sheet: activeRef.current,
        range: range,
        keys: [{ col, desc }],
        hasHeader: range.r1 === 0 && g.frozenRows > 0,
      }),
    ]);
  };

  const menuFor = (): MenuItem[] => {
    const r = selRect(selRef.current);
    const g = geoRef.current;
    const wholeCols = r.r1 === 0 && r.r2 === MAX_ROW;
    const wholeRows = r.c1 === 0 && r.c2 === MAX_COL;
    const sheet = activeRef.current;
    const rows = r.r2 - r.r1 + 1;
    const cols = r.c2 - r.c1 + 1;
    const multi = rows > 1 || cols > 1;
    const frozen = g.frozenRows > 0 || g.frozenCols > 0;
    const inMerge = g.merges.list.some(
      (m) => m.r1 <= r.r2 && m.r2 >= r.r1 && m.c1 <= r.c2 && m.c2 >= r.c1,
    );
    return [
      {
        label: t('office.sheet.insertRows'),
        disabled: readOnly || wholeCols,
        onSelect: () => void run([mkOp({ op: 'insertRows', sheet, row: r.r1, count: rows })]),
      },
      {
        label: t('office.sheet.insertCols'),
        disabled: readOnly || wholeRows,
        onSelect: () => void run([mkOp({ op: 'insertCols', sheet, col: r.c1, count: cols })]),
      },
      {
        label: t('office.sheet.deleteRows'),
        disabled: readOnly || wholeCols,
        danger: true,
        onSelect: () => void run([mkOp({ op: 'deleteRows', sheet, row: r.r1, count: rows })]),
      },
      {
        label: t('office.sheet.deleteCols'),
        disabled: readOnly || wholeRows,
        danger: true,
        onSelect: () => void run([mkOp({ op: 'deleteCols', sheet, col: r.c1, count: cols })]),
      },
      { label: t('office.sheet.clear'), separator: true, disabled: readOnly, onSelect: clearSel },
      {
        label: t('office.sheet.merge'),
        separator: true,
        disabled: readOnly || !multi,
        onSelect: () => void mergeSel(true),
      },
      {
        label: t('office.sheet.unmerge'),
        disabled: readOnly || !inMerge,
        onSelect: () => void mergeSel(false),
      },
      {
        label: frozen ? t('office.sheet.unfreeze') : t('office.sheet.freeze'),
        disabled: readOnly,
        onSelect: () =>
          void run([
            mkOp(
              frozen
                ? { op: 'freeze', sheet, row: 0, col: 0 }
                : { op: 'freeze', sheet, row: selRef.current.ar, col: selRef.current.ac },
            ),
          ]),
      },
      {
        label: t('office.sheet.sortAsc'),
        separator: true,
        disabled: readOnly,
        onSelect: () => sortSel(false),
      },
      { label: t('office.sheet.sortDesc'), disabled: readOnly, onSelect: () => sortSel(true) },
    ];
  };

  // ---- keyboard ----
  const onKeyDown = (e: ReactKeyboardEvent<HTMLDivElement>): void => {
    if (e.target !== e.currentTarget || e.nativeEvent.isComposing) return;
    const mod = e.ctrlKey || e.metaKey;
    const key = e.key;
    const s = selRef.current;
    const g = geoRef.current;
    const k = key.length === 1 ? key.toLowerCase() : key;

    if (mod && k === 'z') {
      e.preventDefault();
      void history1(!e.shiftKey);
      return;
    }
    if (mod && k === 'y') {
      e.preventDefault();
      void history1(false);
      return;
    }
    if (mod && k === 'a') {
      e.preventDefault();
      select({ ar: 0, ac: 0, fr: MAX_ROW, fc: MAX_COL }, false);
      return;
    }
    if (mod && (k === 'd' || k === 'r')) {
      e.preventDefault();
      fillSel(k === 'd');
      return;
    }
    if (mod && (k === 'c' || k === 'x' || k === 'v')) return; // the clipboard events do it

    const arrows: Record<string, [number, number]> = {
      ArrowUp: [-1, 0],
      ArrowDown: [1, 0],
      ArrowLeft: [0, -1],
      ArrowRight: [0, 1],
    };
    const arrow = arrows[key];
    if (arrow) {
      e.preventDefault();
      const [dr, dc] = arrow;
      const from = e.shiftKey ? { r: s.fr, c: s.fc } : { r: s.ar, c: s.ac };
      let to: { r: number; c: number };
      if (mod) {
        const u = sheetsRef.current.find((x) => x.name === activeRef.current);
        const known = cache.loaded[0] ?? { r1: 0, c1: 0, r2: -1, c2: -1 };
        to = jumpEdge(from.r, from.c, dr, dc, (r, c) => cache.text(r, c) !== '', known, {
          rows: u?.rows ?? 0,
          cols: u?.cols ?? 0,
        });
      } else to = step(from.r, from.c, dr, dc, g.merges);
      select(e.shiftKey ? { ...s, fr: to.r, fc: to.c } : single(to.r, to.c));
      return;
    }
    const u = sheetsRef.current.find((x) => x.name === activeRef.current);
    const pageRows = Math.max(
      1,
      scrollSpans(viewBox()).rows.last - scrollSpans(viewBox()).rows.first,
    );
    switch (key) {
      case 'Tab':
        e.preventDefault();
        {
          const to = step(s.ar, s.ac, 0, e.shiftKey ? -1 : 1, g.merges);
          select(single(to.r, to.c));
        }
        return;
      case 'Enter':
        e.preventDefault();
        {
          const to = step(s.ar, s.ac, e.shiftKey ? -1 : 1, 0, g.merges);
          select(single(to.r, to.c));
        }
        return;
      case 'Home': {
        e.preventDefault();
        const to = mod ? { r: 0, c: 0 } : { r: s.fr, c: 0 };
        select(e.shiftKey ? { ...s, fr: to.r, fc: to.c } : single(to.r, to.c));
        return;
      }
      case 'End': {
        e.preventDefault();
        const to = mod
          ? { r: Math.max((u?.rows ?? 1) - 1, 0), c: Math.max((u?.cols ?? 1) - 1, 0) }
          : { r: s.fr, c: Math.max((u?.cols ?? 1) - 1, 0) };
        select(e.shiftKey ? { ...s, fr: to.r, fc: to.c } : single(to.r, to.c));
        return;
      }
      case 'PageDown':
      case 'PageUp': {
        e.preventDefault();
        const d = key === 'PageDown' ? pageRows : -pageRows;
        const r = Math.min(MAX_ROW, Math.max(0, s.fr + d));
        select(e.shiftKey ? { ...s, fr: r } : single(r, s.ac));
        return;
      }
      case 'F2':
        e.preventDefault();
        void startEdit();
        return;
      case 'Delete':
      case 'Backspace':
        e.preventDefault();
        clearSel();
        return;
      case 'Escape':
        if (clipRef.current) {
          clipRef.current = null;
          setMarching(null);
        } else if (
          selRef.current.ar !== selRef.current.fr ||
          selRef.current.ac !== selRef.current.fc
        )
          select(single(s.ar, s.ac), false);
        return;
      case 'ContextMenu':
        e.preventDefault();
        openMenuAtActive();
        return;
    }
    if (key === 'F10' && e.shiftKey) {
      e.preventDefault();
      openMenuAtActive();
      return;
    }
    if (key.length === 1 && !mod && !e.altKey) {
      e.preventDefault();
      void startEdit(key);
    }
  };

  const openMenuAtActive = (): void => {
    const el = gridRef.current;
    if (!el) return;
    const box = el.getBoundingClientRect();
    const vb = viewBox();
    const { rows, cols } = partsOf(vb);
    const at = screenRect(rows, cols, selRect(selRef.current), vb.extent);
    setMenu({
      x: box.left + (at?.x ?? HEADER_W) + 8,
      y: box.top + (at?.y ?? HEADER_H) + 8,
      items: menuFor(),
    });
  };

  // ---- mouse ----
  const local = (e: { clientX: number; clientY: number }): { x: number; y: number } | null => {
    const el = gridRef.current;
    if (!el) return null;
    const box = el.getBoundingClientRect();
    const x = e.clientX - box.left;
    const y = e.clientY - box.top;
    // The scrollbars are outside the canvas.
    if (el.clientWidth && (x > el.clientWidth || y > el.clientHeight)) return null;
    return { x, y };
  };

  const hitTest = (x: number, y: number): Hit => {
    const g = geoRef.current;
    const sc = scrollRef.current;
    if (x < HEADER_W && y < HEADER_H) return { kind: 'corner' };
    const col = indexAtScreen(
      g.cols,
      g.frozenCols,
      sc.left,
      HEADER_W,
      Math.max(x, HEADER_W),
      MAX_COL,
    );
    const row = indexAtScreen(
      g.rows,
      g.frozenRows,
      sc.top,
      HEADER_H,
      Math.max(y, HEADER_H),
      MAX_ROW,
    );
    if (y < HEADER_H) return { kind: 'col', c: col };
    if (x < HEADER_W) return { kind: 'row', r: row };
    return { kind: 'cell', r: row, c: col };
  };

  const selForHit = (h: Hit, anchor: Sel | null): Sel => {
    switch (h.kind) {
      case 'corner':
        return { ar: 0, ac: 0, fr: MAX_ROW, fc: MAX_COL };
      case 'col':
        return { ar: 0, ac: anchor ? anchor.ac : h.c, fr: MAX_ROW, fc: h.c };
      case 'row':
        return { ar: anchor ? anchor.ar : h.r, ac: 0, fr: h.r, fc: MAX_COL };
      case 'cell': {
        const m = geoRef.current.merges.at(h.r, h.c);
        const r = m ? m.r1 : h.r;
        const c = m ? m.c1 : h.c;
        return anchor ? { ...anchor, fr: r, fc: c } : single(r, c);
      }
    }
  };

  const onMouseDown = (e: ReactMouseEvent<HTMLDivElement>): void => {
    if (e.button !== 0) return;
    const pt = local(e);
    if (!pt) return;
    setMenu(null);
    const vb = viewBox();
    const { rows, cols } = partsOf(vb);
    const cur = selRef.current;
    // The fill handle at the corner of the selection.
    const box = screenRect(rows, cols, selRect(cur), vb.extent);
    if (
      !readOnly &&
      box &&
      Math.abs(pt.x - (box.x + box.w)) <= 5 &&
      Math.abs(pt.y - (box.y + box.h)) <= 5
    ) {
      e.preventDefault();
      beginFill(selRect(cur));
      return;
    }
    const h = hitTest(pt.x, pt.y);
    const extend = e.shiftKey && (h.kind === 'cell' || h.kind === 'col' || h.kind === 'row');
    select(selForHit(h, extend ? cur : null), false);
    // Dragging extends the selection to the pointer.
    let anchor = selRef.current;
    if (h.kind === 'corner') return;
    anchor = { ...anchor, fr: anchor.ar, fc: anchor.ac };
    if (extend) anchor = cur;
    const move = (ev: MouseEvent): void => {
      const p = local(ev) ?? undefined;
      const el = gridRef.current;
      if (!el) return;
      const box2 = el.getBoundingClientRect();
      const x = p?.x ?? ev.clientX - box2.left;
      const y = p?.y ?? ev.clientY - box2.top;
      const hh = hitTest(x, y);
      if (h.kind === 'col' && hh.kind !== 'corner') {
        const c = hh.kind === 'cell' || hh.kind === 'col' ? hh.c : 0;
        select({ ...anchor, fr: MAX_ROW, fc: c }, false);
      } else if (h.kind === 'row' && hh.kind !== 'corner') {
        const r = hh.kind === 'cell' || hh.kind === 'row' ? hh.r : 0;
        select({ ...anchor, fr: r, fc: MAX_COL }, false);
      } else if (h.kind === 'cell' && hh.kind === 'cell') select(selForHit(hh, anchor), false);
    };
    const up = (): void => {
      cleanup();
      ensureVisible(
        selRef.current.fr < MAX_ROW ? selRef.current.fr : null,
        selRef.current.fc < MAX_COL ? selRef.current.fc : null,
      );
    };
    const cleanup = (): void => {
      window.removeEventListener('mousemove', move);
      window.removeEventListener('mouseup', up);
      dragCleanup.current = null;
    };
    dragCleanup.current?.();
    window.addEventListener('mousemove', move);
    window.addEventListener('mouseup', up);
    dragCleanup.current = cleanup;
  };

  const beginFill = (src: Rect): void => {
    const target = (ev: { clientX: number; clientY: number }): Rect | null => {
      const el = gridRef.current;
      if (!el) return null;
      const box = el.getBoundingClientRect();
      const h = hitTest(ev.clientX - box.left, ev.clientY - box.top);
      if (h.kind !== 'cell') return null;
      const down = h.r - src.r2;
      const up = src.r1 - h.r;
      const right = h.c - src.c2;
      const left = src.c1 - h.c;
      const best = Math.max(down, up, right, left);
      if (best <= 0) return null;
      if (best === down) return { ...src, r2: h.r };
      if (best === up) return { ...src, r1: h.r };
      if (best === right) return { ...src, c2: h.c };
      return { ...src, c1: h.c };
    };
    let last: Rect | null = null;
    const move = (ev: MouseEvent): void => {
      last = target(ev);
      fillPreviewRef.current = last;
      setFillPreview(last);
    };
    const finish = (): void => {
      window.removeEventListener('mousemove', move);
      window.removeEventListener('mouseup', up);
      dragCleanup.current = null;
      fillPreviewRef.current = null;
      setFillPreview(null);
    };
    const up = (): void => {
      const range = last;
      finish();
      if (!range) return;
      void run([
        mkOp({
          op: 'fill',
          sheet: activeRef.current,
          range: range,
          source: src,
        }),
      ]).then((ok) => {
        if (ok) select({ ar: range.r1, ac: range.c1, fr: range.r2, fc: range.c2 }, false);
      });
    };
    dragCleanup.current?.();
    window.addEventListener('mousemove', move);
    window.addEventListener('mouseup', up);
    dragCleanup.current = finish;
  };

  const onDoubleClick = (e: ReactMouseEvent<HTMLDivElement>): void => {
    const pt = local(e);
    if (!pt) return;
    if (hitTest(pt.x, pt.y).kind === 'cell') void startEdit();
  };

  const onContextMenu = (e: ReactMouseEvent<HTMLDivElement>): void => {
    const pt = local(e);
    if (!pt) return;
    e.preventDefault();
    const h = hitTest(pt.x, pt.y);
    const cur = selRect(selRef.current);
    const inside =
      (h.kind === 'cell' && contains(cur, h.r, h.c)) ||
      (h.kind === 'col' && cur.r1 === 0 && cur.r2 === MAX_ROW && h.c >= cur.c1 && h.c <= cur.c2) ||
      (h.kind === 'row' && cur.c1 === 0 && cur.c2 === MAX_COL && h.r >= cur.r1 && h.r <= cur.r2);
    if (!inside) select(selForHit(h, null), false);
    setMenu({ x: e.clientX, y: e.clientY, items: menuFor() });
  };

  // ---- sheets ----
  const uniqueSheetName = (): string => {
    const names = new Set(sheetsRef.current.map((s) => s.name));
    for (let n = sheetsRef.current.length + 1; ; n++) {
      const name = t('office.sheet.newSheet', { n });
      if (!names.has(name)) return name;
    }
  };

  const addSheet = async (): Promise<void> => {
    if (readOnly) return;
    const name = uniqueSheetName();
    const idx = sheetsRef.current.length;
    if (await run([mkOp({ op: 'addSheet', newName: name, index: idx })]))
      await activate(name, activeRef.current);
  };

  const renameSheet = async (name: string): Promise<void> => {
    if (readOnly) return;
    const typed = await dialog.prompt(t('office.sheet.renameSheet'), name);
    const next = typed?.trim() ?? '';
    if (next === '' || next === name) return;
    // The cache and the layout are keyed by name: follow the rename once the engine has done it.
    await run([mkOp({ op: 'renameSheet', sheet: name, newName: next })], () => {
      if (name !== activeRef.current) return;
      cache.rename(next);
      activeRef.current = next;
      setActive(next);
    });
  };

  const deleteSheet = async (name: string): Promise<void> => {
    if (readOnly) return;
    if (
      !(await dialog.confirm(
        t('office.sheet.deleteSheet'),
        t('office.sheet.deleteSheetConfirm', { name }),
        true,
      ))
    )
      return;
    // If it was the active one, afterChange moves to a sheet that is left.
    await run([mkOp({ op: 'deleteSheet', sheet: name })]);
  };

  const tabMenu = (e: ReactMouseEvent, name: string): void => {
    e.preventDefault();
    const visible = sheets.filter((s) => !s.hidden).length;
    setMenu({
      x: e.clientX,
      y: e.clientY,
      items: [
        {
          label: t('office.sheet.renameSheet'),
          disabled: readOnly,
          onSelect: () => void renameSheet(name),
        },
        {
          label: t('office.sheet.deleteSheet'),
          disabled: readOnly || visible <= 1,
          danger: true,
          onSelect: () => void deleteSheet(name),
        },
      ],
    });
  };

  // ---- reference box ----
  const gotoRef = (text: string): void => {
    const at = parseRef(text);
    setRefDraft(null);
    if (at) {
      select(single(at.r, at.c));
      focusGrid();
    }
  };

  // ---- render ----
  const r = selRect(sel);
  const vb = {
    width: size.w || 800,
    height: size.h || 480,
    geo,
    scrollLeft: scrollView.left,
    scrollTop: scrollView.top,
    extent,
  };
  const spacerW = HEADER_W + geo.cols.offset(extent.cols);
  const spacerH = HEADER_H + geo.rows.offset(extent.rows);
  const parts = partsOf(vb);
  const box = edit
    ? screenRect(parts.rows, parts.cols, { r1: edit.r, c1: edit.c, r2: edit.r, c2: edit.c }, extent)
    : null;
  const formulaText = edit ? edit.value : (detail?.input ?? '');
  const reference = refDraft ?? rangeRef(r);

  return (
    <>
      <div className="sheet-toolbar" role="toolbar" aria-label={t('office.sheet.toolbar')}>
        <button
          className="icon-button"
          aria-label={t('office.sheet.undo')}
          title={t('office.sheet.undo')}
          disabled={readOnly || !history.canUndo}
          onClick={() => void history1(true)}
        >
          <Icon name="undo" size={16} />
        </button>
        <button
          className="icon-button"
          aria-label={t('office.sheet.redo')}
          title={t('office.sheet.redo')}
          disabled={readOnly || !history.canRedo}
          onClick={() => void history1(false)}
        >
          <Icon name="redo" size={16} />
        </button>
        <input
          className="sheet-ref"
          aria-label={t('office.sheet.reference')}
          value={reference}
          onFocus={(ev) => ev.currentTarget.select()}
          onChange={(ev) => setRefDraft(ev.target.value)}
          onBlur={() => setRefDraft(null)}
          onKeyDown={(ev) => {
            if (ev.key === 'Enter') {
              ev.preventDefault();
              gotoRef(ev.currentTarget.value);
            } else if (ev.key === 'Escape') {
              setRefDraft(null);
              focusGrid();
            }
          }}
        />
        <span className="sheet-fx" aria-hidden="true">
          fx
        </span>
        <input
          ref={barRef}
          className="sheet-formula"
          aria-label={t('office.sheet.formulaBar')}
          value={formulaText}
          readOnly={readOnly}
          spellCheck={false}
          onFocus={() => {
            if (!readOnly && !editRef.current) void startEdit();
          }}
          onChange={(ev) => setDraft(ev.target.value)}
          onKeyDown={editorKeys}
          onBlur={(ev) => editorBlur(ev, 'cell')}
        />
      </div>
      <div className="sheet-body">
        <div
          ref={gridRef}
          className="sheet-scroll"
          role="application"
          aria-roledescription={t('office.sheet.grid')}
          aria-label={fileName}
          tabIndex={0}
          onScroll={onScroll}
          onKeyDown={onKeyDown}
          onMouseDown={onMouseDown}
          onDoubleClick={onDoubleClick}
          onContextMenu={onContextMenu}
          onCopy={(e) => copySel(e, false)}
          onCut={(e) => copySel(e, true)}
          onPaste={(e) => {
            if (editRef.current) return;
            e.preventDefault();
            void pasteText(e.clipboardData.getData('text/plain'));
          }}
        >
          <canvas
            ref={canvasRef}
            className="sheet-canvas"
            width={Math.round((size.w || 800) * (globalThis.devicePixelRatio || 1))}
            height={Math.round((size.h || 480) * (globalThis.devicePixelRatio || 1))}
            style={{ width: size.w || 800, height: size.h || 480 }}
            aria-hidden="true"
          />
          <div className="sheet-spacer" style={{ width: spacerW, height: spacerH }} />
        </div>
        {edit && box && (
          <input
            ref={editorRef}
            className="sheet-editor"
            aria-label={t('office.sheet.cellEditor', { ref: refOf(edit.r, edit.c) })}
            value={edit.value}
            spellCheck={false}
            style={{
              left: box.x,
              top: box.y,
              minWidth: box.w,
              height: box.h,
            }}
            onChange={(ev) => setDraft(ev.target.value)}
            onKeyDown={editorKeys}
            onBlur={(ev) => editorBlur(ev, 'bar')}
          />
        )}
      </div>
      {error && (
        <div className="banner sheet-error" role="alert">
          <span>{error}</span>
          <button onClick={() => setError('')}>{t('common.close')}</button>
        </div>
      )}
      <div className="sheet-tabs" role="tablist" aria-label={t('office.sheet.sheets')}>
        {sheets
          .filter((s) => !s.hidden)
          .map((s) => (
            <button
              key={s.name}
              role="tab"
              aria-selected={s.name === active}
              className={`sheet-tab${s.name === active ? ' active' : ''}`}
              onClick={() => s.name !== active && void activate(s.name, active)}
              onDoubleClick={() => void renameSheet(s.name)}
              onContextMenu={(e) => tabMenu(e, s.name)}
            >
              {s.name}
            </button>
          ))}
        <button
          className="icon-button"
          aria-label={t('office.sheet.addSheet')}
          title={t('office.sheet.addSheet')}
          disabled={readOnly}
          onClick={() => void addSheet()}
        >
          <Icon name="plus" size={16} />
        </button>
        {warn && <span className="sheet-warn">{warn}</span>}
      </div>
      <div className="sr-only" role="status" aria-live="polite">
        {refOf(sel.ar, sel.ac)}: {detail?.text ?? ''}
      </div>
      {menu && (
        <ContextMenu
          x={menu.x}
          y={menu.y}
          items={menu.items}
          onClose={() => {
            setMenu(null);
            focusGrid();
          }}
        />
      )}
    </>
  );
}
