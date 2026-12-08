// The spreadsheet editor (ADR-0075), lazy-loaded by NoteView. The XLSX is opened in the Go engine
// (api.sheet): the view keeps a window of formatted cells around the viewport, draws it on a <canvas>
// (paint.ts) and sends every edit as a command (Apply), saving with the serialized workbook.
import i18next from 'i18next';
import {
  useCallback,
  useEffect,
  useId,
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
import { displayName, displayPath } from '../embeds/media';
import { registerOffice } from '../office/controller';
import type { OfficeFind } from '../office/types';
import { DocumentBanners } from '../office/ui/DocumentBanners';
import { FindBar } from '../office/ui/FindBar';
import { OfficeToolbar, ToolButton } from '../office/ui/OfficeToolbar';
import { registerExporter } from '../office/exporters';
import { useEngineSession } from '../office/useEngineSession';
import { useBinaryDocument, type Serializer } from '../editor/useBinaryDocument';
import { infoOf, useSync } from '../state/sync';
import { Icon } from '../shell/icons';
import { ContextMenu, type MenuItem } from '../ui/ContextMenu';
import { dialog } from '../ui/dialogs';
import { decodeBase64, encodeBase64 } from '../util/base64';
import { errorMessage } from '../util/errors';
import { makeSheetActions, type ActionsApi, type SheetActions } from './actions';
import {
  CellCache,
  hasOpsInFlight,
  opsSettled,
  registerDraft,
  settleSession,
  trackOp,
} from './cache';
import { registerSheet } from './controller';
import { criterionFromConds, filterOp, removeDuplicatesOp, sortOp, type Cond } from './data';
import { sheetExporter } from './exporter';
import { createSheetFind } from './find';
import { FilterMenu } from './FilterMenu';
import { FormatBar } from './FormatBar';
import { offeredNames } from './names';
import { useSheetExtras } from './SheetExtras';
import { explainEngineError, useSheetObjects } from './SheetObjects';
import { borderOps, formatState, setStyleOp, type StylePatch } from './format';
import { FORMULA_HELP_ID, FormulaHelp } from './FormulaHelp';
import { functionIndex, loadFunctions } from './functions';
import { gridKeyCommand } from './gridKeys';
import { verdictOf, type Verdict } from './validation';
import {
  cellKey,
  HEADER_H,
  HEADER_W,
  MAX_COL,
  MAX_ROW,
  ZOOM_MAX,
  ZOOM_MIN,
  ZOOM_STEP,
  clampZoom,
  colName,
  contains,
  cssColor,
  filterButtons,
  geometryOf,
  growToMerges,
  indexAtScreen,
  jumpEdge,
  pxToChars,
  pxToPoints,
  rangeRef,
  refOf,
  resizeEdgeAt,
  selRect,
  single,
  step,
  tsvOf,
  tsvSize,
  type Geometry,
  type LayoutData,
  type Rect,
  type Sel,
} from './model';
import {
  filterButtonBox,
  paintGrid,
  partsOf,
  readTheme,
  scrollSpans,
  screenRect,
  visibleQuads,
} from './paint';
import {
  ConditionsDialog,
  DuplicatesDialog,
  FormatCellsDialog,
  FunctionDialog,
  SortDialog,
  type SortChoice,
} from './SheetDialogs';
import { callAt, namePrefixAt, type FuncInfo } from './signature';
import type { SparkPaint } from './sparkline';
import './sheet.css';

type Op = SheetModel.Op;
const mkOp = (o: Partial<Op> & { op: string }): Op => o;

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
  const vaultReadOnly = useSync((s) => infoOf(s, vaultId).readOnly);
  const fileName = displayName(path);

  // A session per version of the bytes: a reload from disk opens the new file; the old session is
  // closed once the pending save has read it (the serializer of useBinaryDocument needs it open).
  const { status, version } = doc;
  const engine = useEngineSession<Session>({
    ready: status === 'ready',
    version,
    key: path,
    open: async () => {
      const o = await api.sheet.open(
        encodeBase64(docRef.current.data),
        path.split('/').pop() ?? path,
      );
      const sid = o.sessionId;
      if (sid) {
        try {
          await api.sheet.setLocale(sid, lang());
        } catch (e) {
          void api.sheet.close(sid).catch(() => undefined);
          throw e;
        }
      }
      return { id: sid, value: { sid, opened: o } };
    },
    beforeClose: async (id, unmounting) => {
      // On a close the draft and the commands in flight are finished and saved first; on a reload
      // from disk the user chose to drop them.
      const worked = await settleSession(id, unmounting);
      if (unmounting) {
        // A save that ran while a command was still in flight did not hold it: save again.
        if (worked)
          docRef.current.markDirty(async () => decodeBase64(await api.sheet.serialize(id)));
        await docRef.current.finish();
      } else await docRef.current.current();
    },
    close: (id) => api.sheet.close(id).catch(() => undefined),
  });

  const keepBoth = async (): Promise<void> => {
    try {
      const copy = await doc.keepBoth();
      if (copy)
        await dialog.alert(t('editor.keptBothTitle'), t('office.sheet.keptBoth', { path: copy }));
    } catch (e) {
      await dialog.error(e);
    }
  };

  const session = engine.fresh ? engine.value : null;
  const openError = engine.error;
  const saveLabel = t(`office.save.${doc.save}`);
  const opened = session?.opened;
  const unsupported = opened?.reason?.startsWith('unsupported-format') === true && !session?.sid;
  const readOnly = (opened?.readOnly ?? false) || vaultReadOnly;
  const reason = opened?.reason?.replace(/^unsupported-format:\s*/, '') ?? '';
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
      <DocumentBanners
        path={path}
        banners={[
          doc.save === 'conflict' && {
            kind: 'conflict',
            text: t('editor.conflict'),
            onReload: () => void doc.reload(),
            onOverwrite: () => void doc.overwrite(),
            onKeepBoth: () => void keepBoth(),
          },
          (doc.status === 'error' || openError) && {
            kind: 'error',
            className: 'sheet-error',
            text:
              doc.status === 'error'
                ? doc.error
                : t('office.sheet.openFailed', { error: openError }),
          },
          unsupported && {
            kind: 'status',
            text: t('office.sheet.unsupported', { reason }),
            openOutside: true,
          },
          !!session?.sid &&
            !!opened?.readOnly && {
              kind: 'status',
              text: t('office.sheet.readOnlyFile', { reason: opened.reason ?? '' }),
              openOutside: true,
            },
          !!session?.sid &&
            !opened?.readOnly &&
            vaultReadOnly && {
              kind: 'status',
              text: t('office.sheet.readOnlyVault'),
              openOutside: true,
            },
        ]}
      />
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

interface Cell {
  r: number;
  c: number;
}

/** A reference put into the formula by pointing: where it sits in the text and the cells it names. */
interface Pointing {
  start: number;
  end: number;
  anchor: Cell;
  focus: Cell;
}

const spanRect = (a: Cell, b: Cell): Rect => ({
  r1: Math.min(a.r, b.r),
  c1: Math.min(a.c, b.c),
  r2: Math.max(a.r, b.r),
  c2: Math.max(a.c, b.c),
});

/** What comes before a reference in a formula: after it, a click or an arrow points at a cell. */
const POINT_AFTER = /[=(,;+\-*/^&<>:]$/;

/**
 * Whether the caret of a formula being typed is where a reference can go: right after an operator, an
 * opening parenthesis or a separator, or at the end of the reference being pointed (it is replaced).
 */
export function canPoint(value: string, caret: number, pointing: Pointing | null): boolean {
  if (!value.startsWith('=')) return false;
  if (pointing && caret === pointing.end) return true;
  return POINT_AFTER.test(value.slice(0, caret).trimEnd());
}

/** The text of a pointed reference: a cell, or a range from its top-left to its bottom-right corner. */
export function pointedRef(a: Cell, b: Cell): string {
  const r = spanRect(a, b);
  return r.r1 === r.r2 && r.c1 === r.c2
    ? refOf(r.r1, r.c1)
    : refOf(r.r1, r.c1) + ':' + refOf(r.r2, r.c2);
}

type Dlg =
  | { kind: 'format' }
  | { kind: 'sort'; range: Rect; hasHeader: boolean }
  | { kind: 'duplicates'; range: Rect; hasHeader: boolean }
  | { kind: 'function' }
  | { kind: 'conditions'; col: number };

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
  const namesListId = useId();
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
  const [, setLoaded] = useState(0);
  const loadedRef = useRef<() => void>(() => undefined);
  useLayoutEffect(() => {
    loadedRef.current = () => setLoaded((n) => n + 1);
  }, []);
  const [grow, setGrow] = useState({ rows: 0, cols: 0 });
  const [size, setSize] = useState({ w: 0, h: 0 });
  // Scroll position as the render needs it (the edit box follows the cell); the painter reads the ref.
  const [scrollView, setScrollView] = useState({ left: 0, top: 0 });
  const [warn, setWarn] = useState('');
  const [marching, setMarching] = useState<Rect | null>(null);
  const [fillPreview, setFillPreview] = useState<Rect | null>(null);
  const [refDraft, setRefDraft] = useState<string | null>(null);
  const [zoom, setZoomState] = useState(1);
  const [showFormulas, setShowFormulas] = useState(false);
  const [dialogState, setDialogState] = useState<Dlg | null>(null);
  const [filterMenu, setFilterMenu] = useState<{ col: number; x: number; y: number } | null>(null);
  const [findOpen, setFindOpen] = useState<{ replace: boolean; n: number } | null>(null);
  const [caret, setCaret] = useState(0);
  const [functions, setFunctions] = useState<{
    list: FuncInfo[];
    index: ReadonlyMap<string, FuncInfo>;
  } | null>(null);
  const [functionsError, setFunctionsError] = useState('');
  const [guide, setGuide] = useState<{ axis: 'col' | 'row'; at: number } | null>(null);
  const [dragTab, setDragTab] = useState<{ name: string; over: string | null } | null>(null);
  // the defined names of the workbook (SheetAPI.Names, then the patches that change them)
  const [names, setNames] = useState<SheetModel.NameInfo[]>([]);
  const circlesRef = useRef<readonly { r: number; c: number }[]>([]);
  // the third wave (charts, sparklines, pivot tables): what the painter and the handlers read before the hook exists
  const sparkRef = useRef<ReadonlyMap<number, SparkPaint>>(new Map());
  const objectsPatch = useRef<(p: SheetModel.Patch) => void>(() => undefined);
  const protectedRef = useRef<(r: number, c: number) => { name: string } | undefined>(
    () => undefined,
  );
  const trackScroll = useRef(false);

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
  const zoomRef = useRef(1);
  const repaintRef = useRef<() => void>(() => undefined);
  const showFormulasRef = useRef(false);
  const layoutRef = useRef<LayoutData | null>(null);
  const pendingCaret = useRef<number | null>(null);
  // while Insert Function is open the field being typed in loses the focus but keeps its edit
  const holdEdit = useRef(false);
  const insertFunctionRef = useRef<() => void>(() => undefined);
  const savedCaret = useRef<number | null>(null);
  /** The reference being pointed at while a formula is typed (clicks and arrows, as in Excel). */
  const pointRef = useRef<Pointing | null>(null);
  /** The field whose caret pendingCaret puts (the formula bar when the pointing started there). */
  const pendingField = useRef<HTMLInputElement | null>(null);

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
  // "show formulas" is the engine's view (QueryFormulas): the cache holds the formula text of those cells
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
      pointing: pointRef.current ? spanRect(pointRef.current.anchor, pointRef.current.focus) : null,
      circles: circlesRef.current,
      sparklines: sparkRef.current,
    });
  }, [cache, readOnly, viewBox]);
  const schedulePaint = useCallback(() => {
    if (!rafRef.current) rafRef.current = raf(paint);
  }, [paint]);
  useLayoutEffect(() => {
    repaintRef.current = schedulePaint;
  }, [schedulePaint]);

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
        if (ok) {
          schedulePaint();
          // what the cells carry (a drop-down arrow, a note) is read from the cache when drawn over the grid
          loadedRef.current();
        } else st.again = true;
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
      layoutRef.current = l;
      const g = geometryOf(l, zoomRef.current);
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
      objectsPatch.current(p);
      await cache.patch(p);
      if (!alive.current) return;
      setSheets(p.sheets);
      sheetsRef.current = p.sheets;
      if (p.names) setNames(p.names);
      setHistory({ canUndo: p.canUndo, canRedo: p.canRedo });
      try {
        const here = p.sheets.find((s) => s.name === activeRef.current);
        if (!here || here.hidden) {
          // The active sheet is gone (deleted) or hidden (a hide, or the undo of a show): move to one that
          // is left, not to its stale layout.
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
    async (ops: Op[], onApplied?: () => void): Promise<SheetModel.Patch> => {
      // Marked before the command is sent: the serializer reads the engine when the save runs, which
      // is after this command, so closing the tab or a reload from disk cannot lose it.
      markDirty(serializer());
      const p = await trackOp(sid, api.sheet.apply(sid, ops, cache.window() ?? NO_WINDOW));
      onApplied?.();
      await afterChange(
        p,
        ops.some((o) => o.op !== 'setCell' && o.op !== 'clear'),
      );
      return p;
    },
    [afterChange, cache, markDirty, serializer, sid],
  );

  /** Runs commands as one undoable step; the patch, or null when the engine refused (shown as an error). */
  const runPatch = useCallback(
    async (ops: Op[], onApplied?: () => void): Promise<SheetModel.Patch | null> => {
      if (readOnly) return null;
      try {
        const p = await applyOps(ops, onApplied);
        if (alive.current) setError('');
        return p;
      } catch (e) {
        if (alive.current) setError(explainEngineError(errorMessage(e)));
        return null;
      }
    },
    [applyOps, readOnly],
  );

  const run = useCallback(
    async (ops: Op[], onApplied?: () => void): Promise<boolean> =>
      (await runPatch(ops, onApplied)) !== null,
    [runPatch],
  );

  /** Sends commands as one undoable step; the engine's refusal as text (for a dialog), null when it went through. */
  const tryRun = useCallback(
    async (ops: Op[]): Promise<string | null> => {
      if (readOnly) return i18next.t('office.sheet.readOnlyShort');
      try {
        await applyOps(ops);
        if (alive.current) setError('');
        return null;
      } catch (e) {
        return explainEngineError(errorMessage(e));
      }
    },
    [applyOps, readOnly],
  );

  const history1 = useCallback(
    async (undo: boolean): Promise<void> => {
      if (readOnly) return;
      try {
        // an undo right after Enter acts on that edit, not before it: wait for the commands in flight
        await opsSettled(sid);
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
    if (editRef.current || trackScroll.current) setScrollView({ ...scrollRef.current });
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

  // What the generic commands (office:undo, office:redo: Ctrl+Z, Ctrl+Y, the palette) act on while this
  // tab is in front. The keys are the registry's: a cell being edited and the formula bar are text
  // fields, which undo their own text (textFieldHasFocus in office/historyCommands.ts).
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
      // a paint that was cancelled is not pending any more (the effect runs again in StrictMode)
      rafRef.current = 0;
    };
  }, [firstSheet, loadLayout]);

  // The defined names: read once; the patches that change them carry the new list.
  useEffect(() => {
    let live = true;
    void Promise.resolve()
      .then(() => api.sheet.info(sid))
      .then((i) => live && setNames(i.names ?? []))
      // the list is a nicety (the box and the manager): a failure leaves it empty
      .catch(() => undefined);
    return () => {
      live = false;
    };
  }, [sid]);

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
  }, [
    geo,
    size,
    extent,
    sel,
    marching,
    fillPreview,
    rev,
    scrollView,
    edit,
    showFormulas,
    zoom,
    schedulePaint,
    pump,
  ]);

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
      // the cells of a pivot table are its result: the Fields pane changes it, not a keystroke
      const owner = protectedRef.current(r, c);
      if (owner) {
        setError(i18next.t('office.pivot.protectedNamed', { name: owner.name }));
        return;
      }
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
    pointRef.current = null;
    editRef.current = null;
    setEdit(null);
  }, []);

  /**
   * Whether the value typed into a cell is let in by its data validation: a stop refuses it (the edit
   * goes on), a warning asks whether to keep it, an information only says so.
   */
  const acceptTyped = useCallback(
    async (r: number, c: number, value: string): Promise<boolean> => {
      let verdict: Verdict;
      try {
        verdict = verdictOf(await api.sheet.checkValue(sid, activeRef.current, r, c, value));
      } catch {
        // no verdict (the engine could not be asked): the command that follows has its own answer
        return true;
      }
      if (verdict.kind === 'accept') return true;
      holdEdit.current = true;
      try {
        if (verdict.kind === 'refuse') {
          await dialog.alert(verdict.title, verdict.message);
          return false;
        }
        if (verdict.kind === 'ask') return await dialog.confirm(verdict.title, verdict.message);
        await dialog.alert(verdict.title, verdict.message);
        return true;
      } finally {
        holdEdit.current = false;
        // a refused value stays in its field, for the user to correct
        if (editRef.current) (editorRef.current ?? barRef.current)?.focus();
      }
    },
    [sid],
  );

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
        // the rule of the cell may refuse what was typed, or ask, or only say so
        if (!(await acceptTyped(e.r, e.c, e.value))) return;
        const ok = await run([
          mkOp({ op: 'setCell', sheet: activeRef.current, row: e.r, col: e.c, value: e.value }),
        ]);
        if (ok && alive.current) moveAfter();
      } finally {
        committing.current = false;
      }
    },
    [acceptTyped, endEdit, run, select],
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

  /** The field of the edit that has the focus (the cell editor or the formula bar). */
  const editField = (): HTMLInputElement | null => {
    const a = document.activeElement;
    if (a === barRef.current || a === editorRef.current) return a as HTMLInputElement;
    return null;
  };

  /** Whether a click or an arrow now points at a cell instead of ending the edit or moving the caret. */
  const pointable = (): boolean => {
    const e = editRef.current;
    const field = editField();
    if (!e || !field || readOnly) return false;
    const caret = field.selectionStart ?? e.value.length;
    if (field.selectionEnd !== null && field.selectionEnd !== caret) return false;
    return canPoint(e.value, caret, pointRef.current);
  };

  /** Puts the reference of the cells pointed at into the formula, in place of the one pointed before. */
  const pointAt = (anchor: Cell, focus: Cell): void => {
    const e = editRef.current;
    const field = editField();
    if (!e) return;
    const p = pointRef.current;
    const caret = field?.selectionStart ?? e.value.length;
    const start = p ? p.start : caret;
    const end = p ? p.end : caret;
    const text = pointedRef(anchor, focus);
    pointRef.current = { start, end: start + text.length, anchor, focus };
    pendingField.current = field;
    pendingCaret.current = start + text.length;
    setDraft(e.value.slice(0, start) + text + e.value.slice(end));
    ensureVisible(focus.r, focus.c);
    schedulePaint();
  };

  /** Typing or moving the caret ends the pointing: the next reference goes where the caret is. */
  const stopPointing = (): void => {
    if (!pointRef.current) return;
    pointRef.current = null;
    schedulePaint();
  };

  const ARROWS: Record<string, [number, number]> = {
    ArrowUp: [-1, 0],
    ArrowDown: [1, 0],
    ArrowLeft: [0, -1],
    ArrowRight: [0, 1],
  };

  const editorKeys = (ev: ReactKeyboardEvent<HTMLInputElement>): void => {
    if (ev.nativeEvent.isComposing) return;
    const arrow = ARROWS[ev.key];
    // In the cell, an arrow after an operator points at a cell (Shift: a range), as in Excel.
    if (
      arrow &&
      !ev.altKey &&
      !ev.ctrlKey &&
      !ev.metaKey &&
      ev.currentTarget === editorRef.current &&
      pointable()
    ) {
      ev.preventDefault();
      const e = editRef.current!;
      const p = pointRef.current;
      const from = p ? p.focus : { r: e.r, c: e.c };
      const to = step(from.r, from.c, arrow[0], arrow[1], geoRef.current.merges);
      pointAt(ev.shiftKey && p ? p.anchor : to, to);
      return;
    }
    if (ev.key === 'F3' && ev.shiftKey) {
      // Insert Function while typing: the text field keeps its keys, so the registry's hotkey is blocked here
      ev.preventDefault();
      insertFunctionRef.current();
      return;
    }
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
    if (holdEdit.current) return; // a dialog of this view has the focus for a moment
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

  const mergeSel = async (merge: boolean, center = false): Promise<void> => {
    if (readOnly) return;
    const range = growToMerges(selRect(selRef.current), geoRef.current.merges);
    const sheet = activeRef.current;
    // "merge and center" is the merge and the centred alignment of the merged cell, one step
    const centre = merge && center ? [setStyleOp(sheet, range, { HAlign: 'center' })] : [];
    try {
      await applyOps([mkOp({ op: merge ? 'merge' : 'unmerge', sheet, range }), ...centre]);
      setError('');
    } catch (e) {
      // The engine refuses to drop content silently: ask, then repeat with force.
      if (merge && /repeat with force/.test(errorMessage(e))) {
        if (
          await dialog.confirm(t('office.sheet.mergeTitle'), t('office.sheet.mergeDiscard'), true)
        )
          await run([mkOp({ op: 'merge', sheet, range, force: true }), ...centre]);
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

  // ---- formatting, layout and data: the actions of the toolbar, the dialogs, the menus and the commands ----
  const zoomScroll = useRef<number | null>(null);
  const setZoom = (z: number): void => {
    const next = clampZoom(z);
    const old = zoomRef.current;
    if (next === old) return;
    zoomRef.current = next;
    zoomScroll.current = next / old;
    setZoomState(next);
    const g = geometryOf(layoutRef.current, next);
    geoRef.current = g;
    setGeo(g);
  };

  // the scroll position follows the zoom once the new size of the grid is in place
  useLayoutEffect(() => {
    const k = zoomScroll.current;
    const el = gridRef.current;
    if (k === null || !el) return;
    zoomScroll.current = null;
    el.scrollLeft = el.scrollLeft * k;
    el.scrollTop = el.scrollTop * k;
    scrollRef.current = { left: el.scrollLeft, top: el.scrollTop };
    setScrollView({ ...scrollRef.current });
  }, [geo]);

  /** The cells to sort or compare: a single cell is the table around it (the used area). */
  const tableRect = (): Rect => {
    const r = selRect(selRef.current);
    const u = sheetsRef.current.find((s) => s.name === activeRef.current);
    const whole = r.r1 === r.r2 && r.c1 === r.c2;
    return whole
      ? { r1: 0, c1: 0, r2: Math.max((u?.rows ?? 1) - 1, 0), c2: Math.max((u?.cols ?? 1) - 1, 0) }
      : usedRect(r);
  };
  const hasHeaderGuess = (): boolean => geoRef.current.frozenRows > 0 || !!geoRef.current.filter;

  const closeDialog = (): void => {
    setDialogState(null);
    holdEdit.current = false;
    // an edit that was waiting for the dialog goes on in its field
    if (editRef.current) editorRef.current?.focus();
    else focusGrid();
  };

  const openFunctionDialog = (): void => {
    holdEdit.current = !!editRef.current;
    const field = document.activeElement === barRef.current ? barRef.current : editorRef.current;
    savedCaret.current = editRef.current ? (field?.selectionStart ?? null) : null;
    setDialogState({ kind: 'function' });
  };

  useLayoutEffect(() => {
    insertFunctionRef.current = openFunctionDialog;
  });

  const toggleFormulas = (): void => {
    showFormulasRef.current = !showFormulasRef.current;
    // the cells are asked for again, with their formulas (or their values)
    cache.showFormulas(showFormulasRef.current);
    setShowFormulas(showFormulasRef.current);
    schedulePaint();
    void pump();
  };

  // ---- names, validation, conditional formatting and notes (SheetExtras.tsx) ----
  const vbNow = {
    width: size.w || 800,
    height: size.h || 480,
    geo,
    scrollLeft: scrollView.left,
    scrollTop: scrollView.top,
    extent,
  };
  const partsNow = partsOf(vbNow);
  const extras = useSheetExtras({
    sid,
    readOnly,
    active,
    rev,
    cache,
    names,
    sheets,
    sel,
    selRef,
    activeRef,
    detail,
    editing: !!edit,
    cellDropdown: cache.cells.get(cellKey(sel.ar, sel.ac))?.dropdown === true,
    boxOf: (a) => screenRect(partsNow.rows, partsNow.cols, a, extent),
    run: runPatch,
    tryRun,
    select: (s) => select(s),
    activate: (name) => activate(name, activeRef.current),
    focusGrid,
    fail: (e) => setError(errorMessage(e)),
    hold: (on) => {
      holdEdit.current = on && !!editRef.current;
    },
  });
  useLayoutEffect(() => {
    circlesRef.current = extras.circles;
    schedulePaint();
  }, [extras.circles, schedulePaint]);

  // ---- charts, sparklines and pivot tables (SheetObjects.tsx) ----
  const objects = useSheetObjects({
    sid,
    readOnly,
    active,
    rev,
    sheets,
    sel,
    selRef,
    activeRef,
    geo,
    scroll: scrollView,
    size,
    gridRef,
    cache,
    tableRect,
    boxOf: (a) => screenRect(partsNow.rows, partsNow.cols, a, extent),
    run: runPatch,
    select: (s) => select(s),
    activate: (name) => activate(name, activeRef.current),
    focusGrid,
    fail: (e) => setError(errorMessage(e)),
    hold: (on) => {
      holdEdit.current = on && !!editRef.current;
    },
    scrollBy: (dx, dy) => gridRef.current?.scrollBy(dx, dy),
    openMenu: (x, y, items) => setMenu({ x, y, items }),
  });
  useLayoutEffect(() => {
    objectsPatch.current = objects.notePatch;
    protectedRef.current = objects.protectedAt;
    trackScroll.current = objects.tracksScroll;
  });
  useLayoutEffect(() => {
    sparkRef.current = objects.sparklines;
    schedulePaint();
  }, [objects.sparklines, schedulePaint]);

  const actionsRef = useRef<SheetActions | null>(null);
  useLayoutEffect(() => {
    actionsRef.current = makeSheetActions({
      cache,
      sid,
      lang,
      readOnly: () => readOnly,
      sheet: () => activeRef.current,
      sel: () => selRef.current,
      geo: () => geoRef.current,
      sheets: () => sheetsRef.current,
      zoom: () => zoomRef.current,
      fontFamily: () => (canvasRef.current ? readTheme(canvasRef.current).font : 'sans-serif'),
      run: runPatch,
      mergeSel,
      fail: (e) => setError(errorMessage(e)),
      sortQuick: sortSel,
      ui: {
        openFormatCells: () => setDialogState({ kind: 'format' }),
        openSort: () =>
          setDialogState({ kind: 'sort', range: tableRect(), hasHeader: hasHeaderGuess() }),
        openDuplicates: () =>
          setDialogState({ kind: 'duplicates', range: tableRect(), hasHeader: hasHeaderGuess() }),
        openFunction: openFunctionDialog,
        setZoom,
        toggleFormulas,
        activateSheet: (name) => activate(name, activeRef.current),
        ...extras.ui,
        ...objects.ui,
      },
      ext: {
        ...extras.state,
        chartSelected: objects.state.chartSelected,
        pivotHere: objects.state.pivotHere,
        hasPivots: objects.state.hasPivots,
        hasPivotsOnSheet: objects.state.hasPivotsOnSheet,
      },
    });
  });
  // What the toolbar, the menus and the tabs call: the actions of the latest render, which read the
  // selection, the cache and the engine's answers when they run (never while the view is drawn).
  const actions = useMemo<ActionsApi>(
    () => ({
      run: (a) => actionsRef.current?.run(a) ?? Promise.resolve(),
      can: (a) => actionsRef.current?.can(a) ?? false,
      patch: (p) => actionsRef.current?.patch(p) ?? Promise.resolve(null),
      borders: (p, s, c) => actionsRef.current?.borders(p, s, c) ?? Promise.resolve(null),
      resize: (axis, i, n, size) =>
        actionsRef.current?.resize(axis, i, n, size) ?? Promise.resolve(null),
      autofit: (axis, range) => actionsRef.current?.autofit(axis, range) ?? Promise.resolve(),
      moveSheet: (name, to) => actionsRef.current?.moveSheet(name, to) ?? Promise.resolve(),
      tabColor: (name, hex) => actionsRef.current?.tabColor(name, hex) ?? Promise.resolve(),
      hideSheet: () => actionsRef.current?.hideSheet() ?? Promise.resolve(),
      unhideSheet: (name) => actionsRef.current?.unhideSheet(name) ?? Promise.resolve(),
    }),
    [],
  );

  const applyFormat = async (
    patch: StylePatch,
    border: { preset: Parameters<typeof borderOps>[2]; style: string; color: string } | null,
  ): Promise<void> => {
    const sheet = activeRef.current;
    const r = growToMerges(selRect(selRef.current), geoRef.current.merges);
    const ops: Op[] = [];
    if (Object.keys(patch).length > 0) ops.push(setStyleOp(sheet, r, patch));
    if (border) ops.push(...borderOps(sheet, r, border.preset, border.style, border.color));
    if (ops.length > 0) await runPatch(ops);
  };

  const applySort = async (range: Rect, c: SortChoice): Promise<void> => {
    await runPatch([sortOp(activeRef.current, range, c.keys, c.hasHeader, c.orientation)]);
  };

  const applyDuplicates = async (
    range: Rect,
    hasHeader: boolean,
    cols: number[],
  ): Promise<void> => {
    const p = await runPatch([
      removeDuplicatesOp(activeRef.current, range, hasHeader, cols, range.c2 - range.c1 + 1),
    ]);
    if (!p) return;
    const count = p.count ?? 0;
    await dialog.alert(
      t('commands.sheet_remove_duplicates'),
      count === 0 ? t('office.sheet.dup.none') : t('office.sheet.dup.done', { count }),
    );
  };

  const applyConditions = async (col: number, conds: Cond[], and: boolean): Promise<void> => {
    await runPatch([filterOp(activeRef.current, undefined, [criterionFromConds(col, conds, and)])]);
  };

  const openFilterMenu = (
    col: number,
    box?: { x: number; y: number; w: number; h: number },
  ): void => {
    const el = gridRef.current;
    if (!el || !geoRef.current.filter) return;
    const at = el.getBoundingClientRect();
    const b = box ?? filterBoxOf(col);
    setFilterMenu({
      col,
      x: at.left + (b?.x ?? HEADER_W),
      y: at.top + (b ? b.y + b.h + 2 : HEADER_H),
    });
  };

  const filterBoxOf = (col: number) => {
    const f = geoRef.current.filter;
    if (!f) return null;
    const { rows, cols } = partsOf(viewBox());
    return filterButtonBox(rows, cols, f.range.r1, col);
  };

  // the text of the cell that heads a column, to name it in the dialogs and the filter
  const headerText = (c: number, row = 0): string => cache.text(row, c);

  // ---- find and replace (FindBar) ----
  const findRef = useRef<OfficeFind | null>(null);
  useLayoutEffect(() => {
    findRef.current = createSheetFind({
      sid,
      sheet: () => activeRef.current,
      active: () => ({ r: selRef.current.ar, c: selRef.current.ac }),
      goTo: (r, c) => select(single(r, c)),
      run: runPatch,
      report: (count, skipped) =>
        void dialog.alert(
          i18next.t('office.find.replaceTitle'),
          skipped > 0
            ? i18next.t('office.sheet.replacedSkipped', { count, skipped })
            : i18next.t('office.sheet.replaced', { count }),
        ),
    });
  }, [sid, runPatch, select]);
  // what the find bar and the registered controller call: the search of the latest render
  const find = useMemo<OfficeFind>(
    () => ({
      search: (q) => findRef.current?.search(q) ?? Promise.resolve({ count: 0, current: -1 }),
      next: () => findRef.current?.next(),
      prev: () => findRef.current?.prev(),
      replace: (w, all) => findRef.current?.replace(w, all) ?? Promise.resolve(0),
    }),
    [],
  );

  const ctl = useRef({ history, readOnly, go: history1 });
  useLayoutEffect(() => {
    ctl.current = { history, readOnly, go: history1 };
  });
  useEffect(
    () =>
      registerOffice({
        kind: 'sheet',
        path,
        readOnly: () => ctl.current.readOnly,
        // a command still in flight is a step too: an undo right after Enter must not be lost
        canUndo: () => ctl.current.history.canUndo || hasOpsInFlight(sid),
        canRedo: () => ctl.current.history.canRedo,
        undo: () => void ctl.current.go(true),
        redo: () => void ctl.current.go(false),
        // the search bar and its engine-backed search (office:find, office:replace)
        find,
        openFind: (replace) => setFindOpen((o) => ({ replace, n: (o?.n ?? 0) + 1 })),
      }),
    [path, sid, find],
  );

  // What the sheet commands (sheet:bold, sheet:filter...) act on while this tab is in front.
  useEffect(
    () =>
      registerSheet({
        path,
        readOnly: () => ctl.current.readOnly,
        can: (a) => actions.can(a),
        run: (a) => void actions.run(a),
      }),
    [path, sid, actions],
  );

  /** Puts the formula bar's or the cell editor's caret where it is asked to be. */
  useLayoutEffect(() => {
    const c = pendingCaret.current;
    if (c === null || !edit) return;
    const el = pendingField.current ?? editorRef.current ?? barRef.current;
    if (!el) return;
    pendingCaret.current = null;
    pendingField.current = null;
    el.focus();
    el.setSelectionRange(c, c);
    setCaret(c);
  }, [edit]);

  /** Insert Function: the name goes into the formula being typed, or starts one. */
  const insertFunction = (name: string): void => {
    const call = '=' + name + '(';
    const e = editRef.current;
    holdEdit.current = false;
    setDialogState(null);
    if (!e) {
      void startEdit(call).then(() => {
        pendingCaret.current = call.length;
        setCaret(call.length);
      });
      return;
    }
    const pos = Math.min(savedCaret.current ?? e.value.length, e.value.length);
    if (!e.value.startsWith('=')) {
      pendingCaret.current = call.length;
      setDraft(call);
      return;
    }
    const prefix = namePrefixAt(e.value, pos);
    const before = e.value.slice(0, pos - prefix.length);
    const after = e.value.slice(pos);
    pendingCaret.current = before.length + call.length - 1;
    setDraft(before + call.slice(1) + after);
  };

  /** A column of the filter named by its header cell, else by its letter. */
  const columnLabelOf = (col: number): string => {
    const head = geo.filter ? headerText(col, geo.filter.range.r1).trim() : '';
    return head !== '' ? head : colName(col);
  };

  // the catalog of functions: asked for when a formula is typed or Insert Function opens
  const wantFunctions = dialogState?.kind === 'function' || !!edit?.value.startsWith('=');
  useEffect(() => {
    if (!wantFunctions || functions) return;
    let live = true;
    loadFunctions().then(
      (list) => live && setFunctions({ list, index: functionIndex(list) }),
      (e: unknown) => live && setFunctionsError(errorMessage(e)),
    );
    return () => {
      live = false;
    };
  }, [wantFunctions, functions]);

  /** The notes' entries of the context menu: what they offer depends on the cell. */
  const noteItems = (): MenuItem[] => {
    const here = extras.state.noteHere();
    return [
      {
        label: here === 'note' ? t('office.sheet.notes.edit') : t('office.sheet.notes.new'),
        separator: true,
        disabled: readOnly || here === 'thread',
        onSelect: () => void actions.run('note-edit'),
      },
      ...(here === 'note'
        ? [
            {
              label: t('commands.sheet_note_delete'),
              disabled: readOnly,
              danger: true,
              onSelect: () => void actions.run('note-delete'),
            },
            {
              label: t('commands.sheet_note_toggle'),
              disabled: readOnly,
              onSelect: () => void actions.run('note-toggle'),
            },
          ]
        : []),
    ];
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
      {
        label: t('commands.sheet_sort'),
        disabled: readOnly,
        onSelect: () => void actions.run('sort'),
      },
      {
        label: g.filter ? t('office.sheet.filter.remove') : t('commands.sheet_filter'),
        disabled: readOnly,
        onSelect: () => void actions.run('filter'),
      },
      {
        label: t('commands.sheet_format_cells'),
        separator: true,
        disabled: readOnly,
        onSelect: () => void actions.run('format-cells'),
      },
      ...noteItems(),
      {
        label: t('commands.sheet_validation'),
        separator: true,
        disabled: readOnly,
        onSelect: () => void actions.run('validation'),
      },
      {
        label: t('commands.sheet_define_name'),
        disabled: readOnly,
        onSelect: () => void actions.run('define-name'),
      },
      {
        label: t('commands.sheet_cf_rules'),
        onSelect: () => void actions.run('cf-rules'),
      },
      {
        label: t('commands.sheet_chart_insert'),
        separator: true,
        disabled: readOnly,
        onSelect: () => void actions.run('chart-insert'),
      },
      {
        label: t('commands.sheet_pivot_insert'),
        disabled: readOnly,
        onSelect: () => void actions.run('pivot-insert'),
      },
      ...(objects.state.pivotHere()
        ? [
            {
              label: t('commands.sheet_pivot_refresh'),
              disabled: !actions.can('pivot-refresh'),
              onSelect: () => void actions.run('pivot-refresh'),
            },
            {
              label: t('commands.sheet_pivot_fields'),
              onSelect: () => void actions.run('pivot-fields'),
            },
          ]
        : []),
      ...(wholeCols
        ? [
            {
              label: t('commands.sheet_hide_columns'),
              separator: true,
              disabled: readOnly,
              onSelect: () => void actions.run('hide-columns'),
            },
            {
              label: t('commands.sheet_unhide_columns'),
              disabled: !actions.can('unhide-columns'),
              onSelect: () => void actions.run('unhide-columns'),
            },
            {
              label: t('commands.sheet_autofit_columns'),
              disabled: readOnly,
              onSelect: () => void actions.run('autofit-columns'),
            },
          ]
        : []),
      ...(wholeRows
        ? [
            {
              label: t('commands.sheet_hide_rows'),
              separator: true,
              disabled: readOnly,
              onSelect: () => void actions.run('hide-rows'),
            },
            {
              label: t('commands.sheet_unhide_rows'),
              disabled: !actions.can('unhide-rows'),
              onSelect: () => void actions.run('unhide-rows'),
            },
            {
              label: t('commands.sheet_autofit_rows'),
              disabled: readOnly,
              onSelect: () => void actions.run('autofit-rows'),
            },
          ]
        : []),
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

    // the combinations the grid takes for itself: bold, the filter, find, the zoom... (gridKeys.ts)
    const own = gridKeyCommand(e.nativeEvent);
    if (own) {
      e.preventDefault();
      void own.run();
      return;
    }
    // Alt+Down on a cell of the header row of a filter opens the list of its column
    const fr = geoRef.current.filter?.range;
    if (e.altKey && key === 'ArrowDown' && fr && s.ar === fr.r1 && s.ac >= fr.c1 && s.ac <= fr.c2) {
      e.preventDefault();
      openFilterMenu(s.ac);
      return;
    }

    // Alt+Down on a cell with a list validation opens its list
    if (e.altKey && key === 'ArrowDown' && extras.state.hasList()) {
      e.preventDefault();
      extras.ui.openList();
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
        // Shift+F2 is the note's: the registry's command takes it
        if (e.shiftKey) return;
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
    // While a formula is typed, a click on a cell (a drag: a range) puts its reference in the formula.
    if (pointable()) {
      const h0 = hitTest(pt.x, pt.y);
      if (h0.kind === 'cell') {
        e.preventDefault(); // the field keeps the focus, and the edit goes on
        const at = (h: { r: number; c: number }): Cell => {
          const m = geoRef.current.merges.at(h.r, h.c);
          return m ? { r: m.r1, c: m.c1 } : { r: h.r, c: h.c };
        };
        const cell = at(h0);
        const anchor = e.shiftKey && pointRef.current ? pointRef.current.anchor : cell;
        pointAt(anchor, cell);
        let last = cell;
        const move = (ev: MouseEvent): void => {
          const el = gridRef.current;
          if (!el) return;
          const p = local(ev);
          const box2 = el.getBoundingClientRect();
          const hh = hitTest(p?.x ?? ev.clientX - box2.left, p?.y ?? ev.clientY - box2.top);
          if (hh.kind !== 'cell') return;
          const next = at(hh);
          if (next.r === last.r && next.c === last.c) return;
          last = next;
          pointAt(anchor, next);
        };
        const cleanup = (): void => {
          window.removeEventListener('mousemove', move);
          window.removeEventListener('mouseup', cleanup);
          dragCleanup.current = null;
        };
        dragCleanup.current?.();
        window.addEventListener('mousemove', move);
        window.addEventListener('mouseup', cleanup);
        dragCleanup.current = cleanup;
        return;
      }
    }
    setMenu(null);
    objects.deselect();
    const vb = viewBox();
    const { rows, cols } = partsOf(vb);
    const cur = selRef.current;
    // The drop-down button of a filter column.
    const fb = filterButtons(geoRef.current.filter);
    if (fb) {
      for (const b of fb.cols) {
        const bx = filterButtonBox(rows, cols, fb.row, b.col);
        if (bx && pt.x >= bx.x && pt.x <= bx.x + bx.w && pt.y >= bx.y && pt.y <= bx.y + bx.h) {
          e.preventDefault();
          select(single(fb.row, b.col), false);
          openFilterMenu(b.col, bx);
          return;
        }
      }
    }
    // The edge of a row or column header: drag it to resize.
    const edge = readOnly ? null : resizeEdgeAt(geoRef.current, scrollRef.current, pt.x, pt.y);
    if (edge) {
      e.preventDefault();
      beginResize(edge, pt);
      return;
    }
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

  /** The lines a resize or an autofit of one edge acts on: the whole selection when the edge is in it. */
  const linesOfEdge = (axis: 'col' | 'row', index: number): { from: number; to: number } => {
    const r = selRect(selRef.current);
    if (axis === 'col' && r.r1 === 0 && r.r2 === MAX_ROW && index >= r.c1 && index <= r.c2)
      return { from: r.c1, to: r.c2 };
    if (axis === 'row' && r.c1 === 0 && r.c2 === MAX_COL && index >= r.r1 && index <= r.r2)
      return { from: r.r1, to: r.r2 };
    return { from: index, to: index };
  };

  const beginResize = (
    edge: { axis: 'col' | 'row'; index: number },
    pt: { x: number; y: number },
  ): void => {
    const g = geoRef.current;
    const startSize = edge.axis === 'col' ? g.cols.size(edge.index) : g.rows.size(edge.index);
    const startAt = edge.axis === 'col' ? pt.x : pt.y;
    const at = (ev: { clientX: number; clientY: number }): number => {
      const box = gridRef.current?.getBoundingClientRect();
      return edge.axis === 'col' ? ev.clientX - (box?.left ?? 0) : ev.clientY - (box?.top ?? 0);
    };
    const floor = edge.axis === 'col' ? 12 : 6;
    const move = (ev: MouseEvent): void => {
      const size = Math.max(floor, startSize + at(ev) - startAt);
      // the guide shows where the edge would be
      const base = edge.axis === 'col' ? g.cols.offset(edge.index) : g.rows.offset(edge.index);
      const sc = edge.axis === 'col' ? scrollRef.current.left : scrollRef.current.top;
      const frozen = edge.axis === 'col' ? g.frozenCols : g.frozenRows;
      const head = edge.axis === 'col' ? HEADER_W : HEADER_H;
      setGuide({ axis: edge.axis, at: head + base + size - (edge.index >= frozen ? sc : 0) });
    };
    const finish = (): void => {
      window.removeEventListener('mousemove', move);
      window.removeEventListener('mouseup', up);
      dragCleanup.current = null;
      setGuide(null);
    };
    const up = (ev: MouseEvent): void => {
      finish();
      const delta = at(ev) - startAt;
      if (Math.abs(delta) < 1) return;
      const px = Math.max(floor, startSize + delta);
      const { from, to } = linesOfEdge(edge.axis, edge.index);
      const size = edge.axis === 'col' ? pxToChars(px, g.zoom) : pxToPoints(px, g.zoom);
      void actions.resize(edge.axis, from, to - from + 1, size);
    };
    dragCleanup.current?.();
    window.addEventListener('mousemove', move);
    window.addEventListener('mouseup', up);
    dragCleanup.current = finish;
  };

  const onMouseMoveGrid = (e: ReactMouseEvent<HTMLDivElement>): void => {
    const el = gridRef.current;
    const pt = local(e);
    if (!el) return;
    let cursor = '';
    if (pt) {
      const edge = readOnly ? null : resizeEdgeAt(geoRef.current, scrollRef.current, pt.x, pt.y);
      if (edge) cursor = edge.axis;
    }
    if (el.dataset.cursor !== cursor) {
      if (cursor) el.dataset.cursor = cursor;
      else delete el.dataset.cursor;
    }
    // the note of the cell under the pointer is shown as a tooltip
    const over = pt ? hitTest(pt.x, pt.y) : null;
    extras.setHover(
      over?.kind === 'cell' && cache.cells.get(cellKey(over.r, over.c))?.note
        ? { r: over.r, c: over.c }
        : null,
    );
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
    // a double click on the edge of a header fits the line to its text
    const edge = readOnly ? null : resizeEdgeAt(geoRef.current, scrollRef.current, pt.x, pt.y);
    if (edge) {
      void actions.autofit(edge.axis, linesOfEdge(edge.axis, edge.index));
      return;
    }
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
    // a press on a tab brings its sheet in front: the commands below act on the sheet in front
    if (name !== activeRef.current) void activate(name, activeRef.current);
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
        {
          label: t('commands.sheet_move_sheet_left'),
          separator: true,
          disabled: readOnly || !visibleIndexIs(name, 'not-first'),
          onSelect: () => void actions.moveSheet(name, neighbourIndex(name, -1)),
        },
        {
          label: t('commands.sheet_move_sheet_right'),
          disabled: readOnly || !visibleIndexIs(name, 'not-last'),
          onSelect: () => void actions.moveSheet(name, neighbourIndex(name, 1)),
        },
        {
          label: t('commands.sheet_tab_color'),
          disabled: readOnly,
          onSelect: () => void actions.tabColor(name),
        },
        {
          label: t('commands.sheet_hide_sheet'),
          separator: true,
          disabled: readOnly || visible <= 1,
          onSelect: () => void actions.hideSheet(),
        },
        {
          label: t('commands.sheet_unhide_sheet'),
          disabled: readOnly || !sheets.some((s) => s.hidden && !s.veryHidden),
          onSelect: () => void actions.unhideSheet(),
        },
      ],
    });
  };

  /** The position (in the whole list, hidden sheets too) of the visible sheet next to `name`. */
  const neighbourIndex = (name: string, delta: -1 | 1): number => {
    const all = sheetsRef.current;
    const vis = all.filter((s) => !s.hidden);
    const n = vis[vis.findIndex((s) => s.name === name) + delta];
    return n ? all.findIndex((s) => s.name === n.name) : -1;
  };
  const visibleIndexIs = (name: string, where: 'not-first' | 'not-last'): boolean => {
    const vis = sheets.filter((s) => !s.hidden);
    const i = vis.findIndex((s) => s.name === name);
    return where === 'not-first' ? i > 0 : i >= 0 && i < vis.length - 1;
  };

  // ---- reference box ----
  const gotoRef = (text: string): void => {
    setRefDraft(null);
    // a cell, a range or a defined name; what is none of them is said, not ignored
    void extras.goto(text).then((problem) => {
      if (problem) setError(problem);
      else focusGrid();
    });
  };

  // ---- render ----
  const r = selRect(sel);
  const spacerW = HEADER_W + geo.cols.offset(extent.cols);
  const spacerH = HEADER_H + geo.rows.offset(extent.rows);
  const parts = partsNow;
  const box = edit
    ? screenRect(parts.rows, parts.cols, { r1: edit.r, c1: edit.c, r2: edit.r, c2: edit.c }, extent)
    : null;
  const formulaText = edit ? edit.value : (detail?.input ?? '');
  const reference = refDraft ?? extras.nameFor(r) ?? rangeRef(r);
  const fmtCell = cache.cells.get(cellKey(sel.ar, sel.ac));
  const fmt = formatState(cache.styles[fmtCell?.s ?? 0], !!geo.merges.at(sel.ar, sel.ac));
  const sep = lang() === 'it' ? ';' : ',';
  const call = edit && functions ? callAt(edit.value, caret, sep) : null;
  const helpOn = !!call && !!functions?.index.has(call.name);

  return (
    <>
      <OfficeToolbar className="sheet-toolbar" label={t('office.sheet.toolbar')}>
        {/* a press takes the focus as before: the cell being edited commits before the undo runs */}
        <ToolButton
          className="icon-button"
          keepSelection={false}
          label={t('office.sheet.undo')}
          disabled={readOnly || !history.canUndo}
          onClick={() => void history1(true)}
        >
          <Icon name="undo" size={16} />
        </ToolButton>
        <ToolButton
          className="icon-button"
          keepSelection={false}
          label={t('office.sheet.redo')}
          disabled={readOnly || !history.canRedo}
          onClick={() => void history1(false)}
        >
          <Icon name="redo" size={16} />
        </ToolButton>
        <input
          className="sheet-ref"
          list={namesListId}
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
        <datalist id={namesListId}>
          {offeredNames(names, active).map((n) => (
            <option key={(n.scope ?? '') + n.name} value={n.name} />
          ))}
        </datalist>
        <button
          type="button"
          className="sheet-fx"
          aria-label={t('office.sheet.functionList')}
          title={t('office.sheet.functionList') + ' (Shift+F3)'}
          disabled={readOnly}
          // the field being edited keeps the focus (and its caret: the function goes there)
          onMouseDown={(ev) => ev.preventDefault()}
          onClick={() => insertFunctionRef.current()}
        >
          fx
        </button>
        <input
          ref={barRef}
          className="sheet-formula"
          aria-label={t('office.sheet.formulaBar')}
          value={formulaText}
          readOnly={readOnly}
          spellCheck={false}
          aria-describedby={helpOn ? FORMULA_HELP_ID : undefined}
          onFocus={() => {
            if (!readOnly && !editRef.current) void startEdit();
          }}
          onChange={(ev) => {
            stopPointing();
            setDraft(ev.target.value);
            setCaret(ev.target.selectionStart ?? ev.target.value.length);
          }}
          onSelect={(ev) => {
            const at = ev.currentTarget.selectionStart ?? 0;
            if (pointRef.current && at !== pointRef.current.end) stopPointing();
            setCaret(at);
          }}
          onKeyDown={editorKeys}
          onBlur={(ev) => editorBlur(ev, 'cell')}
        />
      </OfficeToolbar>
      <FormatBar
        state={fmt}
        actions={actions}
        readOnly={readOnly}
        hasFilter={!!geo.filter}
        onFind={() => setFindOpen((o) => ({ replace: false, n: (o?.n ?? 0) + 1 }))}
        focusGrid={focusGrid}
        pivots={objects.pivotFlags}
      />
      {edit && (
        <FormulaHelp
          text={edit.value}
          caret={caret}
          lang={lang()}
          functions={functions?.index ?? null}
        />
      )}
      {findOpen && (
        <FindBar
          key={findOpen.n}
          find={find}
          readOnly={readOnly}
          focusReplace={findOpen.replace}
          wholeWordLabel={t('office.sheet.matchEntireCell')}
          onClose={() => {
            setFindOpen(null);
            focusGrid();
          }}
        />
      )}
      <div className="sheet-body">
        <div
          ref={gridRef}
          className="sheet-scroll"
          role="application"
          aria-roledescription={t('office.sheet.grid')}
          aria-label={fileName}
          tabIndex={0}
          aria-describedby={extras.describedBy}
          onScroll={onScroll}
          onKeyDown={onKeyDown}
          onMouseDown={onMouseDown}
          onDoubleClick={onDoubleClick}
          onContextMenu={onContextMenu}
          onMouseMove={onMouseMoveGrid}
          onMouseLeave={() => extras.setHover(null)}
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
            aria-describedby={helpOn ? FORMULA_HELP_ID : undefined}
            style={{
              left: box.x,
              top: box.y,
              minWidth: box.w,
              height: box.h,
            }}
            onChange={(ev) => {
              stopPointing();
              setDraft(ev.target.value);
              setCaret(ev.target.selectionStart ?? ev.target.value.length);
            }}
            onSelect={(ev) => {
              const at = ev.currentTarget.selectionStart ?? 0;
              if (pointRef.current && at !== pointRef.current.end) stopPointing();
              setCaret(at);
            }}
            onKeyDown={editorKeys}
            onBlur={(ev) => editorBlur(ev, 'bar')}
          />
        )}
        {extras.overlays}
        {objects.layer}
        {objects.badges}
        {guide && (
          <div
            className={'sheet-guide ' + guide.axis}
            aria-hidden="true"
            style={guide.axis === 'col' ? { left: guide.at } : { top: guide.at }}
          />
        )}
        {objects.pane}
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
              draggable={!readOnly}
              className={`sheet-tab${s.name === active ? ' active' : ''}${cssColor(s.tabColor) ? ' colored' : ''}${
                dragTab?.over === s.name && dragTab.name !== s.name ? ' drop-target' : ''
              }`}
              style={cssColor(s.tabColor) ? { borderBottomColor: cssColor(s.tabColor) } : undefined}
              onClick={() => s.name !== active && void activate(s.name, active)}
              onDoubleClick={() => void renameSheet(s.name)}
              onContextMenu={(e) => tabMenu(e, s.name)}
              onDragStart={(e) => {
                e.dataTransfer.setData('text/plain', s.name);
                e.dataTransfer.effectAllowed = 'move';
                setDragTab({ name: s.name, over: null });
              }}
              onDragOver={(e) => {
                if (!dragTab) return;
                e.preventDefault();
                if (dragTab.over !== s.name) setDragTab({ ...dragTab, over: s.name });
              }}
              onDrop={(e) => {
                e.preventDefault();
                const from = dragTab?.name ?? e.dataTransfer.getData('text/plain');
                setDragTab(null);
                const to = sheetsRef.current.findIndex((x) => x.name === s.name);
                if (from && to >= 0 && from !== s.name) void actions.moveSheet(from, to);
              }}
              onDragEnd={() => setDragTab(null)}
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
        {sheets.some((s) => s.hidden && !s.veryHidden) && (
          <button
            className="sheet-hidden-sheets"
            disabled={readOnly}
            title={t('commands.sheet_unhide_sheet')}
            onClick={() => void actions.unhideSheet()}
          >
            {t('office.sheet.hiddenSheets', {
              count: sheets.filter((s) => s.hidden && !s.veryHidden).length,
            })}
          </button>
        )}
        {warn && <span className="sheet-warn">{warn}</span>}
        <div className="sheet-status" role="group" aria-label={t('office.sheet.view')}>
          <button
            className="sheet-show-formulas"
            aria-label={t('commands.sheet_show_formulas')}
            aria-pressed={showFormulas}
            title={t('commands.sheet_show_formulas')}
            onClick={() => toggleFormulas()}
          >
            fx
          </button>
          <button
            className="icon-button"
            aria-label={t('commands.sheet_zoom_out')}
            title={t('commands.sheet_zoom_out')}
            disabled={zoom <= ZOOM_MIN}
            onClick={() => setZoom(zoom - ZOOM_STEP)}
          >
            <Icon name="zoomOut" size={16} />
          </button>
          <input
            type="range"
            className="sheet-zoom"
            aria-label={t('office.sheet.zoom')}
            min={ZOOM_MIN * 100}
            max={ZOOM_MAX * 100}
            step={10}
            value={Math.round(zoom * 100)}
            onChange={(e) => setZoom(Number(e.target.value) / 100)}
          />
          <button
            className="icon-button"
            aria-label={t('commands.sheet_zoom_in')}
            title={t('commands.sheet_zoom_in')}
            disabled={zoom >= ZOOM_MAX}
            onClick={() => setZoom(zoom + ZOOM_STEP)}
          >
            <Icon name="zoomIn" size={16} />
          </button>
          <button
            className="sheet-zoom-value"
            title={t('commands.sheet_zoom_reset')}
            onClick={() => setZoom(1)}
          >
            {Math.round(zoom * 100)}%
          </button>
        </div>
      </div>
      <div className="sr-only" role="status" aria-live="polite">
        {refOf(sel.ar, sel.ac)}: {detail?.text ?? ''}
      </div>
      {dialogState?.kind === 'format' && (
        <FormatCellsDialog
          state={fmt}
          lang={lang()}
          onClose={closeDialog}
          onApply={(p, b) => {
            closeDialog();
            void applyFormat(p, b);
          }}
        />
      )}
      {dialogState?.kind === 'sort' && (
        <SortDialog
          range={dialogState.range}
          hasHeader={dialogState.hasHeader}
          headerText={(c) => headerText(c, dialogState.range.r1)}
          onClose={closeDialog}
          onApply={(c) => {
            const range = dialogState.range;
            closeDialog();
            void applySort(range, c);
          }}
        />
      )}
      {dialogState?.kind === 'duplicates' && (
        <DuplicatesDialog
          range={dialogState.range}
          hasHeader={dialogState.hasHeader}
          headerText={(c) => headerText(c, dialogState.range.r1)}
          onClose={closeDialog}
          onApply={(h, cols) => {
            const range = dialogState.range;
            closeDialog();
            void applyDuplicates(range, h, cols);
          }}
        />
      )}
      {dialogState?.kind === 'function' && (
        <FunctionDialog
          functions={functions?.list ?? null}
          error={functionsError}
          lang={lang()}
          onClose={closeDialog}
          onPick={insertFunction}
        />
      )}
      {dialogState?.kind === 'conditions' && geo.filter && (
        <ConditionsDialog
          columnLabel={columnLabelOf(dialogState.col)}
          criterion={geo.filter.columns?.find((c) => c.col === dialogState.col)}
          onClose={closeDialog}
          onApply={(conds, and) => {
            const col = dialogState.col;
            closeDialog();
            void applyConditions(col, conds, and);
          }}
        />
      )}
      {filterMenu && geo.filter && (
        <FilterMenu
          sid={sid}
          sheet={active}
          filter={geo.filter}
          col={filterMenu.col}
          columnLabel={columnLabelOf(filterMenu.col)}
          x={filterMenu.x}
          y={filterMenu.y}
          readOnly={readOnly}
          onApply={async (ops) => {
            await runPatch(ops);
          }}
          onConditions={() => {
            const col = filterMenu.col;
            setFilterMenu(null);
            setDialogState({ kind: 'conditions', col });
          }}
          onClose={() => {
            setFilterMenu(null);
            focusGrid();
          }}
        />
      )}
      {extras.dialogs}
      {objects.dialogs}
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
