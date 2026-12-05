// The third wave of the spreadsheet's interface (ADR-0081, ADR-0082): charts over the grid, the sparklines in
// the cells and the pivot tables. The view hands this hook what it owns (the session, the selection, the
// geometry, the way to send commands); it keeps what is on screen: the charts, pivots and sparklines the
// engine lists, which chart is selected, the pane and the dialog that are open. The engine holds the model of
// every object: a command changes it, and the lists are read again when a patch says they changed
// (Patch.chartsChanged, pivotsChanged: an undo or a redo sets both) or the cells under them changed.
import i18next from 'i18next';
import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
  type RefObject,
} from 'react';
import { api, type SheetModel } from '../app/api';
import type { ChartInfo, PivotInfo, SparklineSet } from '../app/sheetModel';
import { useChartTheme } from '../office/chart/ChartSvg';
import { dialog } from '../ui/dialogs';
import { InsertChartDialog, PREVIEW_COLS, PREVIEW_ROWS } from './ChartDialog';
import { ChartLayer } from './ChartLayer';
import { ChartPane, EmptyPane } from './ChartPane';
import type { CellCache } from './cache';
import {
  cellKey,
  colName,
  parseRange,
  rangeRef,
  type Geometry,
  type Rect,
  type Sel,
} from './model';
import { InsertPivotDialog, type NewPivot, type PivotHeader } from './PivotDialog';
import { PivotPane } from './PivotPane';
import type { Box as ScreenBox } from './SheetOverlays';
import { sparkPaints, type SparkPaint } from './sparkline';
import {
  addChartOp,
  addPivotOp,
  chartsOnSheet,
  defaultFields,
  deleteChartOp,
  deletePivotOp,
  moveChartOp,
  pivotAt,
  refreshPivotOp,
  setPivotOp,
  sourceRef,
  touchesPivot,
  type NewChart,
} from './objects';
import type { ChartAnchor } from '../app/sheetModel';

type Op = SheetModel.Op;
type Patch = SheetModel.Patch;

const NO_CHARTS: ChartInfo[] = [];
const NO_PIVOTS: PivotInfo[] = [];
/** Charts on a sheet beyond which the whole list is read again instead of one call each. */
const VALUES_MAX = 24;

export interface ObjectsCtx {
  sid: string;
  readOnly: boolean;
  active: string;
  /** The document version (bumped by every change, an undo included). */
  rev: number;
  sheets: readonly SheetModel.SheetInfo[];
  sel: Sel;
  selRef: { readonly current: Sel };
  activeRef: { readonly current: string };
  geo: Geometry;
  scroll: { left: number; top: number };
  size: { w: number; h: number };
  gridRef: RefObject<HTMLElement | null>;
  cache: CellCache;
  /** The cells a chart or a pivot takes its data from: the selection, or the table around a single cell. */
  tableRect: () => Rect;
  /** The screen rectangle of a range, null when it is not in view. */
  boxOf: (r: Rect) => ScreenBox | null;
  run: (ops: Op[]) => Promise<Patch | null>;
  select: (s: Sel) => void;
  activate: (name: string) => Promise<void>;
  focusGrid: () => void;
  fail: (e: unknown) => void;
  hold: (on: boolean) => void;
  /** Scrolls the grid (a wheel turned over a chart). */
  scrollBy: (dx: number, dy: number) => void;
  openMenu: (
    x: number,
    y: number,
    items: { label: string; danger?: boolean; disabled?: boolean; onSelect: () => void }[],
  ) => void;
}

type Dlg =
  { kind: 'chart'; rect: Rect; block: string[][] | null } | { kind: 'pivot'; source: string };

/** Asks the engine without letting a failure out: the lists are redrawn by the next patch. */
const soft = <T,>(f: () => Promise<T>): Promise<T | null> =>
  Promise.resolve()
    .then(f)
    .catch(() => null);

/** The engine's refusal of a command on the cells of a pivot table, in the words of the interface. */
export function explainEngineError(text: string): string {
  const m = /the cells belong to the pivot table "([^"]*)"/.exec(text);
  if (m) return i18next.t('office.pivot.protectedNamed', { name: m[1] });
  return text;
}

export function useSheetObjects(ctx: ObjectsCtx) {
  const { sid, active, rev } = ctx;
  const [charts, setCharts] = useState<ChartInfo[]>(NO_CHARTS);
  const [pivots, setPivots] = useState<PivotInfo[]>(NO_PIVOTS);
  const [spark, setSpark] = useState<{ sheet: string; set: SparklineSet | null }>({
    sheet: '',
    set: null,
  });
  const [selected, setSelected] = useState<string | null>(null);
  const [pane, setPane] = useState<'chart' | 'pivot' | null>(null);
  const [dlg, setDlg] = useState<Dlg | null>(null);
  const [lastPivot, setLastPivot] = useState<string | null>(null);
  const theme = useChartTheme(ctx.gridRef);
  const c = useRef(ctx);
  useLayoutEffect(() => {
    c.current = ctx;
  });
  const chartsRef = useRef(charts);
  const pivotsRef = useRef(pivots);
  const sparkRef = useRef(spark);
  useLayoutEffect(() => {
    chartsRef.current = charts;
    pivotsRef.current = pivots;
    sparkRef.current = spark;
  });
  // what the patches said changed (read again at the next look), and the last look that is still the latest
  const want = useRef({ charts: true, pivots: true });
  const epochs = useRef({ charts: 0, pivots: 0, spark: 0 });
  const lastSheet = useRef('');
  const alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);

  /** Reads the lists the engine keeps that may have changed. */
  const refresh = useCallback(async (force = false): Promise<void> => {
    const sheet = c.current.activeRef.current;
    // a sheet that comes to the front is read whole; otherwise the charts on it are asked only for their values
    // (SheetAPI.ChartData: the cells under them changed), the whole list when a patch said the charts did
    const arrived = lastSheet.current !== sheet;
    lastSheet.current = sheet;
    const whole = force || arrived || want.current.charts;
    const mine = chartsOnSheet(chartsRef.current, sheet);
    const wantValues = !whole && mine.length > 0 && mine.length <= VALUES_MAX;
    const wantCharts = whole || (!wantValues && chartsRef.current.length > 0);
    const wantPivots = force || want.current.pivots || pivotsRef.current.length > 0;
    const sp = sparkRef.current;
    const wantSpark = force || sp.sheet !== sheet || (sp.set?.groups.length ?? 0) > 0;
    want.current = { charts: false, pivots: false };
    // each list has its own latest look: an answer that a newer look of the same list overtook is dropped
    const e = epochs.current;
    const my = {
      charts: wantCharts || wantValues ? ++e.charts : -1,
      pivots: wantPivots ? ++e.pivots : -1,
      spark: wantSpark ? ++e.spark : -1,
    };
    const [cl, vl, pl, sl] = await Promise.all([
      wantCharts ? soft(() => api.sheet.charts(c.current.sid)) : null,
      wantValues
        ? Promise.all(mine.map((x) => soft(() => api.sheet.chartData(c.current.sid, x.id))))
        : null,
      wantPivots ? soft(() => api.sheet.pivots(c.current.sid, '')) : null,
      wantSpark ? soft(() => api.sheet.sparklines(c.current.sid, sheet)) : null,
    ]);
    if (!alive.current) return;
    if (cl && my.charts === e.charts) setCharts(cl);
    if (vl && my.charts === e.charts) {
      const fresh = new Map(vl.flatMap((x) => (x ? [[x.id, x] as const] : [])));
      if (fresh.size > 0) setCharts((cur) => cur.map((x) => fresh.get(x.id) ?? x));
    }
    if (pl && my.pivots === e.pivots) setPivots(pl);
    if (wantSpark && my.spark === e.spark) setSpark({ sheet, set: sl ?? null });
  }, []);

  // read when the session opens, the sheet changes, and after every change of the document
  useEffect(() => {
    const id = setTimeout(() => void refresh(), 40);
    return () => clearTimeout(id);
  }, [sid, active, rev, refresh]);

  /** Called by the view with every patch: a chart or a pivot may have changed. */
  const notePatch = useCallback((p: Patch): void => {
    if (p.chartsChanged) want.current.charts = true;
    if (p.pivotsChanged) want.current.pivots = true;
  }, []);

  // a selected chart that is gone (deleted, undone) shows nothing and is not in front: selectedInfo is null
  const here = useMemo(() => chartsOnSheet(charts, active), [charts, active]);
  const selectedInfo = here.find((x) => x.id === selected) ?? null;

  // ---- charts ----
  const readBlock = useCallback(async (r: Rect): Promise<string[][]> => {
    const r2 = Math.min(r.r2, r.r1 + PREVIEW_ROWS - 1);
    const c2 = Math.min(r.c2, r.c1 + PREVIEW_COLS - 1);
    const cells =
      (await soft(() =>
        api.sheet.query(c.current.sid, c.current.activeRef.current, r.r1, r.c1, r2, c2),
      )) ?? [];
    const out = Array.from({ length: r2 - r.r1 + 1 }, () =>
      new Array<string>(c2 - r.c1 + 1).fill(''),
    );
    for (const x of cells) {
      const row = out[x.r - r.r1];
      if (row && x.c - r.c1 >= 0 && x.c - r.c1 < row.length) row[x.c - r.c1] = x.t;
    }
    return out;
  }, []);

  const openChartDialog = (): void => {
    if (c.current.readOnly) return;
    const rect = c.current.tableRect();
    c.current.hold(true);
    setDlg({ kind: 'chart', rect, block: null });
    void readBlock(rect).then((block) => {
      if (alive.current) setDlg((d) => (d?.kind === 'chart' ? { ...d, block } : d));
    });
  };

  const closeDialog = (): void => {
    setDlg(null);
    c.current.hold(false);
    c.current.focusGrid();
  };

  const insertChart = async (rect: Rect, n: NewChart): Promise<void> => {
    closeDialog();
    const known = new Set(chartsRef.current.map((x) => x.id));
    const p = await c.current.run([addChartOp(c.current.activeRef.current, rect, n)]);
    if (!p) return;
    want.current.charts = true;
    const list = await soft(() => api.sheet.charts(c.current.sid));
    if (!alive.current || !list) return;
    setCharts(list);
    const added = chartsOnSheet(list, c.current.activeRef.current).find((x) => !known.has(x.id));
    if (added) {
      setSelected(added.id);
      setPane('chart');
    }
  };

  const moveChart = (id: string, anchor: ChartAnchor): void => {
    void c.current.run([moveChartOp(id, anchor)]);
  };

  const deleteChart = (id: string): void => {
    void c.current.run([deleteChartOp(id)]).then(() => {
      setSelected((s) => (s === id ? null : s));
      c.current.focusGrid();
    });
  };

  const chartMenu = (id: string, x: number, y: number): void => {
    c.current.openMenu(x, y, [
      { label: i18next.t('commands.sheet_chart_edit'), onSelect: () => setPane('chart') },
      {
        label: i18next.t('commands.sheet_chart_delete'),
        danger: true,
        disabled: c.current.readOnly,
        onSelect: () => deleteChart(id),
      },
    ]);
  };

  // ---- pivot tables ----
  const hereSel = ctx.sel;
  const pivotNow = pivotAt(pivots, active, hereSel.ar, hereSel.ac);
  if (pivotNow && lastPivot !== pivotNow.id) setLastPivot(pivotNow.id);
  const pivotShown =
    pivotNow ??
    pivots.find((p) => p.id === lastPivot) ??
    pivots.find((p) => p.sheet === active) ??
    null;

  /** The field names of a source range, and what a new pivot puts in its rows and values. */
  const readSource = useCallback(async (source: string): Promise<PivotHeader> => {
    const bad = (): PivotHeader => ({
      names: [],
      row: 0,
      value: 0,
      error: i18next.t('office.pivot.badSource'),
    });
    const i = source.lastIndexOf('!');
    if (i < 1) return bad();
    let sheet = source.slice(0, i).trim();
    if (sheet.startsWith("'") && sheet.endsWith("'") && sheet.length > 1)
      sheet = sheet.slice(1, -1).replace(/''/g, "'");
    const rect = parseRange(
      source
        .slice(i + 1)
        .replace(/\$/g, '')
        .trim(),
    );
    if (!rect || rect.r2 <= rect.r1 || !c.current.sheets.some((s) => s.name === sheet))
      return bad();
    const cells =
      (await soft(() =>
        api.sheet.query(
          c.current.sid,
          sheet,
          rect.r1,
          rect.c1,
          rect.r1 + 1,
          Math.min(rect.c2, rect.c1 + 255),
        ),
      )) ?? [];
    const width = Math.min(rect.c2, rect.c1 + 255) - rect.c1 + 1;
    const head = Array.from({ length: width }, (_, k) => {
      const t = cells.find((x) => x.r === rect.r1 && x.c === rect.c1 + k)?.t ?? '';
      return t !== '' ? t : i18next.t('office.pivot.column', { n: k + 1 });
    });
    const first = Array.from({ length: width }, (_, k) =>
      cells.find((x) => x.r === rect.r1 + 1 && x.c === rect.c1 + k),
    );
    const d = defaultFields(head, first);
    return { names: head, row: d.row, value: d.value, error: '' };
  }, []);

  const openPivotDialog = (): void => {
    if (c.current.readOnly) return;
    const r = c.current.tableRect();
    c.current.hold(true);
    setDlg({ kind: 'pivot', source: sourceRef(c.current.activeRef.current, r, colName) });
  };

  const uniqueSheetName = (): string => {
    const names = new Set(c.current.sheets.map((s) => s.name));
    for (let n = 1; ; n++) {
      const name = i18next.t('office.pivot.sheetName', { n });
      if (!names.has(name)) return name;
    }
  };

  const insertPivot = async (n: NewPivot): Promise<void> => {
    closeDialog();
    const pivot = {
      source: n.source,
      rows: [n.row],
      cols: n.col === null ? [] : [n.col],
      data: [{ field: n.value, fn: n.fn }],
    };
    const known = new Set(pivotsRef.current.map((x) => x.id));
    const ops: Op[] = [];
    let sheet: string;
    let row = 0;
    let col = 0;
    if (n.dest.kind === 'new') {
      sheet = uniqueSheetName();
      ops.push({ op: 'addSheet', newName: sheet, index: c.current.sheets.length });
    } else {
      sheet = n.dest.sheet;
      row = n.dest.row;
      col = n.dest.col;
    }
    ops.push(addPivotOp(sheet, row, col, pivot));
    const p = await c.current.run(ops);
    if (!p) return;
    want.current.pivots = true;
    const list = await soft(() => api.sheet.pivots(c.current.sid, ''));
    if (!alive.current) return;
    if (list) {
      setPivots(list);
      const added = list.find((x) => !known.has(x.id));
      if (added) setLastPivot(added.id);
    }
    if (sheet !== c.current.activeRef.current) await c.current.activate(sheet);
    setPane('pivot');
  };

  const applyPivot = (id: string, change: NonNullable<Op['pivot']>): void => {
    void c.current.run([setPivotOp(id, change)]);
  };

  const refreshPivot = (id: string): void => {
    void c.current.run([refreshPivotOp(id)]);
  };

  const deletePivot = async (id: string): Promise<void> => {
    const p = pivotsRef.current.find((x) => x.id === id);
    const ok = await dialog.confirm(
      i18next.t('commands.sheet_pivot_delete'),
      i18next.t('office.pivot.deleteConfirm', { name: p?.name ?? '' }),
    );
    if (!ok) return;
    await c.current.run([deletePivotOp(id)]);
  };

  // ---- what the commands ask ----
  const state = {
    chartSelected: (): boolean => selectedInfo !== null,
    pivotHere: (): PivotInfo | undefined => {
      const s = c.current.selRef.current;
      return pivotAt(pivotsRef.current, c.current.activeRef.current, s.ar, s.ac);
    },
    hasPivots: (): boolean => pivotsRef.current.length > 0,
    hasPivotsOnSheet: (): boolean =>
      pivotsRef.current.some((p) => p.sheet === c.current.activeRef.current),
    /** The pivot table whose cells a range touches (what a write must leave alone), if any. */
    pivotTouching: (r: Rect): PivotInfo | undefined =>
      touchesPivot(pivotsRef.current, c.current.activeRef.current, r),
  };

  const ui = {
    openChartInsert: openChartDialog,
    chartEdit: (): void => {
      if (selectedInfo) setPane('chart');
    },
    chartDelete: (): void => {
      if (selectedInfo && !c.current.readOnly) deleteChart(selectedInfo.id);
    },
    pivotInsert: openPivotDialog,
    pivotFields: (): void => setPane((p) => (p === 'pivot' ? null : 'pivot')),
    pivotRefresh: (): void => {
      const p = state.pivotHere();
      if (p) refreshPivot(p.id);
    },
    pivotRefreshAll: (): void => refreshPivot(''),
    pivotDelete: (): void => {
      const p = state.pivotHere();
      if (p) void deletePivot(p.id);
    },
  };

  // ---- what is drawn ----
  const sparklines = useMemo(() => {
    const map = new Map<number, SparkPaint>();
    if (spark.sheet !== active || !spark.set) return map;
    for (const s of sparkPaints(spark.set.groups)) map.set(cellKey(s.r, s.c), s);
    return map;
  }, [spark, active]);

  const layer: ReactNode = here.length > 0 && (
    <ChartLayer
      charts={here}
      geo={ctx.geo}
      scroll={ctx.scroll}
      size={ctx.size}
      selected={selected}
      readOnly={ctx.readOnly}
      theme={theme}
      onSelect={setSelected}
      onMove={moveChart}
      onEdit={(id) => {
        setSelected(id);
        setPane('chart');
      }}
      onDelete={deleteChart}
      onMenu={chartMenu}
      onWheel={ctx.scrollBy}
      focusGrid={ctx.focusGrid}
    />
  );

  // the badge of a pivot whose source changed: one press refreshes it
  const stale = pivots.filter(
    (p) => p.sheet === active && p.stale && !p.readOnlyReason && !ctx.readOnly,
  );
  const badges: ReactNode = stale.map((p) => {
    const b = ctx.boxOf(p.location);
    if (!b) return null;
    return (
      <button
        key={p.id}
        type="button"
        className="sheet-pivot-badge"
        data-testid="sheet-pivot-stale-badge"
        style={{ left: b.x + b.w + 6, top: b.y }}
        title={i18next.t('office.pivot.stale')}
        onMouseDown={(e) => e.preventDefault()}
        onClick={() => refreshPivot(p.id)}
      >
        {i18next.t('office.pivot.staleBadge', { name: p.name })}
      </button>
    );
  });

  const paneNode: ReactNode =
    pane === 'chart' ? (
      selectedInfo ? (
        <ChartPane
          key={selectedInfo.id}
          info={selectedInfo}
          readOnly={ctx.readOnly}
          apply={(op) => void ctx.run([op])}
          onDelete={() => deleteChart(selectedInfo.id)}
          onClose={() => {
            setPane(null);
            ctx.focusGrid();
          }}
        />
      ) : (
        <EmptyPane
          title={i18next.t('office.chart.paneTitle')}
          message={i18next.t('office.chart.selectOne')}
          onClose={() => setPane(null)}
        />
      )
    ) : pane === 'pivot' ? (
      pivotShown ? (
        <PivotPane
          key={pivotShown.id}
          pivot={pivotShown}
          readOnly={ctx.readOnly}
          apply={(change) => applyPivot(pivotShown.id, change)}
          onRefresh={() => refreshPivot(pivotShown.id)}
          onRefreshAll={() => refreshPivot('')}
          onDelete={() => void deletePivot(pivotShown.id)}
          onClose={() => {
            setPane(null);
            ctx.focusGrid();
          }}
        />
      ) : (
        <EmptyPane
          title={i18next.t('office.pivot.paneTitle')}
          message={i18next.t('office.pivot.selectOne')}
          onClose={() => setPane(null)}
        />
      )
    ) : null;

  const dialogs: ReactNode = (
    <>
      {dlg?.kind === 'chart' && (
        <InsertChartDialog
          rangeLabel={rangeRef(dlg.rect)}
          block={dlg.block}
          onApply={(n) => void insertChart(dlg.rect, n)}
          onClose={closeDialog}
        />
      )}
      {dlg?.kind === 'pivot' && (
        <InsertPivotDialog
          source={dlg.source}
          sheets={ctx.sheets.filter((s) => !s.veryHidden).map((s) => s.name)}
          active={active}
          read={readSource}
          onApply={(n) => void insertPivot(n)}
          onClose={closeDialog}
        />
      )}
    </>
  );

  return {
    ui,
    state,
    sparklines,
    notePatch,
    layer,
    badges,
    pane: paneNode,
    dialogs,
    /** The pivot table the cell is in: a cell of it is not typed into. */
    protectedAt: (r: number, col: number): PivotInfo | undefined =>
      pivotAt(pivotsRef.current, c.current.activeRef.current, r, col),
    deselect: (): void => setSelected((s) => (s === null ? s : null)),
    /** The view follows the scroll position in its state: the charts and badges are placed from it. */
    /** For the toolbar, which renders before the refs are current: read from the state of this render. */
    pivotFlags: { onSheet: pivots.some((p) => p.sheet === active), any: pivots.length > 0 },
    tracksScroll: here.length > 0 || stale.length > 0,
    /** Reads the lists again now (after a command the view sent by another way). */
    refresh,
  };
}
