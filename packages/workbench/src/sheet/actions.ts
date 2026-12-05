// What the sheet's formatting, layout and data commands do (ADR-0080): the toolbar, the dialogs, the
// context menus, the hotkeys and the registry's commands all come here. It builds the engine's
// commands from the selection and the style of the cell in front (format.ts, data.ts) and hands them to
// the view's run(); the view owns the selection, the cache and the dialogs, and gives them through the
// context. Nothing here touches React, so it is tried on its own with a fake context.
import i18next from 'i18next';
import type { SheetModel } from '../app/api';
import { api } from '../app/api';
import { dialog } from '../ui/dialogs';
import { canvasMeasure, fitColumnChars, fitRowPoints, type FitCell } from './autofit';
import type { CellCache } from './cache';
import { clearFilterOp, filterOp } from './data';
import {
  borderOps,
  formatState,
  mkOp,
  presetCode,
  setStyleOp,
  stepDecimals,
  type BorderPreset,
  type FormatState,
  type StylePatch,
} from './format';
import { cfQuickKind, numberPreset, VIEW_ACTIONS, type SheetAction } from './controller';
import type { QuickKind } from './cf';
import {
  ZOOM_STEP,
  cellKey,
  clampZoom,
  growToMerges,
  isSingle,
  selRect,
  type Geometry,
  type Rect,
  type Sel,
} from './model';

type Op = SheetModel.Op;
type Patch = SheetModel.Patch;

export interface ActionsCtx {
  cache: CellCache;
  sid: string;
  lang(): 'it' | 'en';
  readOnly(): boolean;
  sheet(): string;
  sel(): Sel;
  geo(): Geometry;
  sheets(): SheetModel.SheetInfo[];
  zoom(): number;
  /** The UI font family the grid is drawn with (the measure of the autofit). */
  fontFamily(): string;
  /** Sends the commands as one undoable step; null when the engine refused (the view shows why). */
  run(ops: Op[], onApplied?: () => void): Promise<Patch | null>;
  mergeSel(merge: boolean, center?: boolean): Promise<void>;
  /** Shows the failure of something that is not a command (a read for the autofit). */
  fail(e: unknown): void;
  sortQuick(desc: boolean): void;
  ui: {
    openFormatCells(): void;
    openSort(): void;
    openDuplicates(): void;
    openFunction(): void;
    setZoom(z: number): void;
    toggleFormulas(): void;
    activateSheet(name: string): Promise<void>;
    // second wave (ADR-0080)
    openNames(startNew?: boolean): void;
    defineNameFromSelection(): void;
    openValidation(): void;
    circleInvalid(): void;
    clearCircles(): void;
    openCfRules(): void;
    openCfQuick(kind: QuickKind): void;
    clearRules(): void;
    noteEdit(): void;
    noteDelete(): void;
    noteToggle(): void;
    // third wave (ADR-0081, ADR-0082)
    openChartInsert(): void;
    chartEdit(): void;
    chartDelete(): void;
    pivotInsert(): void;
    pivotFields(): void;
    pivotRefresh(): void;
    pivotRefreshAll(): void;
    pivotDelete(): void;
  };
  /** What the second wave's actions need to know to tell whether they apply. */
  ext: {
    hasCircles(): boolean;
    noteHere(): 'none' | 'note' | 'thread';
    chartSelected(): boolean;
    /** The pivot table the cell in front is in. */
    pivotHere(): { readOnlyReason?: string | undefined } | undefined;
    hasPivots(): boolean;
    hasPivotsOnSheet(): boolean;
  };
}

/** The colours offered for the tab of a sheet ("" takes the colour away). */
export const TAB_COLORS: readonly { id: string; hex: string }[] = [
  { id: 'red', hex: '#e53935' },
  { id: 'orange', hex: '#fb8c00' },
  { id: 'yellow', hex: '#fdd835' },
  { id: 'green', hex: '#43a047' },
  { id: 'teal', hex: '#00897b' },
  { id: 'blue', hex: '#1e88e5' },
  { id: 'purple', hex: '#8e24aa' },
  { id: 'gray', hex: '#757575' },
  { id: 'none', hex: '' },
];

/** Rows and columns an autofit reads at most, and the cells of a block of rows. */
const FIT_MAX_ROWS = 5000;
const FIT_MAX_COLS = 200;
const HIDE_MAX = 20_000;

const t = (key: string, o?: Record<string, unknown>): string =>
  o ? i18next.t(key, o) : i18next.t(key);

export function makeSheetActions(ctx: ActionsCtx) {
  const rect = (): Rect => growToMerges(selRect(ctx.sel()), ctx.geo().merges);
  const used = (): { rows: number; cols: number } => {
    const u = ctx.sheets().find((s) => s.name === ctx.sheet());
    return { rows: u?.rows ?? 0, cols: u?.cols ?? 0 };
  };

  const styleAt = (r: number, c: number): SheetModel.StyleDTO | undefined => {
    const cell = ctx.cache.cells.get(cellKey(r, c));
    return ctx.cache.styles[cell?.s ?? 0];
  };

  /** What the toolbar shows: the style of the active cell. */
  const state = (): FormatState => {
    const s = ctx.sel();
    return formatState(styleAt(s.ar, s.ac), !!ctx.geo().merges.at(s.ar, s.ac));
  };

  const patch = (p: StylePatch): Promise<Patch | null> =>
    ctx.run([setStyleOp(ctx.sheet(), rect(), p)]);

  const toggleMark = (m: 'bold' | 'italic' | 'underline' | 'strike'): Promise<Patch | null> => {
    const on = state()[m];
    const key = { bold: 'Bold', italic: 'Italic', underline: 'Underline', strike: 'Strike' }[m] as
      'Bold' | 'Italic' | 'Underline' | 'Strike';
    return patch({ [key]: !on });
  };

  const align = (h: 'left' | 'center' | 'right'): Promise<Patch | null> =>
    // pressing the active alignment again goes back to the general one, as in every spreadsheet
    patch({ HAlign: state().hAlign === h ? 'general' : h });

  const indent = (delta: 1 | -1): Promise<Patch | null> => {
    const s = state();
    const next = Math.max(0, Math.min(15, s.indent + delta));
    if (next === s.indent) return Promise.resolve(null);
    // an indent only shows on a left or right aligned cell
    return patch({
      Indent: next,
      ...(s.hAlign === 'general' || s.hAlign === 'center' ? { HAlign: 'left' } : {}),
    });
  };

  const borders = (preset: BorderPreset, style: string, color: string): Promise<Patch | null> =>
    ctx.run(borderOps(ctx.sheet(), rect(), preset, style, color));

  // ---- the size of rows and columns ----

  const resize = (
    axis: 'col' | 'row',
    index: number,
    count: number,
    size: number,
  ): Promise<Patch | null> =>
    ctx.run([mkOp({ op: 'resize', sheet: ctx.sheet(), axis, index, count, size })]);

  /** The cells of a column (up to the used rows) with their styles, for the autofit. */
  async function columnCells(c: number): Promise<FitCell[]> {
    const rows = Math.min(Math.max(used().rows, 1), FIT_MAX_ROWS);
    const cells = (await api.sheet.query(ctx.sid, ctx.sheet(), 0, c, rows - 1, c)) ?? [];
    await ctx.cache.syncStyles(cells);
    return cells.map((x) => ({ text: x.t, style: x.s ? ctx.cache.styles[x.s] : undefined }));
  }

  const autofit = async (
    axis: 'col' | 'row',
    range?: { from: number; to: number },
  ): Promise<void> => {
    try {
      await fit(axis, range);
    } catch (e) {
      ctx.fail(e);
    }
  };

  const fit = async (axis: 'col' | 'row', range?: { from: number; to: number }): Promise<void> => {
    const r = rect();
    const u = used();
    const measure = canvasMeasure();
    const family = ctx.fontFamily();
    const g = ctx.geo();
    const ops: Op[] = [];
    if (axis === 'col') {
      const from = range?.from ?? r.c1;
      const to = Math.min(range?.to ?? r.c2, Math.max(u.cols - 1, from), from + FIT_MAX_COLS - 1);
      const f = g.filter;
      for (let c = from; c <= to; c++) {
        const cells = await columnCells(c);
        const withButton = !!f && c >= f.range.c1 && c <= f.range.c2;
        const chars = fitColumnChars(cells, measure, family, withButton);
        ops.push(mkOp({ op: 'resize', sheet: ctx.sheet(), axis: 'col', index: c, size: chars }));
      }
    } else {
      const from = range?.from ?? r.r1;
      const to = Math.min(range?.to ?? r.r2, Math.max(u.rows - 1, from), from + FIT_MAX_ROWS - 1);
      const cols = Math.min(Math.max(u.cols, 1), FIT_MAX_COLS);
      const cells = (await api.sheet.query(ctx.sid, ctx.sheet(), from, 0, to, cols - 1)) ?? [];
      await ctx.cache.syncStyles(cells);
      const byRow = new Map<number, (FitCell & { width: number })[]>();
      for (const x of cells) {
        const list = byRow.get(x.r) ?? [];
        list.push({
          text: x.t,
          style: x.s ? ctx.cache.styles[x.s] : undefined,
          width: g.cols.size(x.c) / g.zoom,
        });
        byRow.set(x.r, list);
      }
      for (let i = from; i <= to; i++) {
        const points = fitRowPoints(byRow.get(i) ?? [], measure, family, 15);
        ops.push(mkOp({ op: 'resize', sheet: ctx.sheet(), axis: 'row', index: i, size: points }));
      }
    }
    if (ops.length > 0) await ctx.run(ops);
  };

  // ---- hide and show ----

  const lines = (axis: 'col' | 'row'): { index: number; count: number } => {
    const r = rect();
    const [a, b] = axis === 'row' ? [r.r1, r.r2] : [r.c1, r.c2];
    return { index: a, count: Math.min(b - a + 1, HIDE_MAX) };
  };

  const hidden = (axis: 'col' | 'row'): boolean => {
    const { index, count } = lines(axis);
    const set = axis === 'row' ? ctx.geo().hiddenRows : ctx.geo().hiddenCols;
    // the lines that hide are beside the selection too: the header of the one before is not selected
    for (let i = Math.max(0, index - 1); i <= index + count; i++) if (set.has(i)) return true;
    return false;
  };

  const hide = (axis: 'col' | 'row', show: boolean): Promise<Patch | null> => {
    const { index, count } = lines(axis);
    if (!show) {
      return ctx.run([mkOp({ op: 'hide', sheet: ctx.sheet(), axis, index, count })]);
    }
    // unhide the selection and the hidden lines right beside it (their headers are not selected)
    const set = axis === 'row' ? ctx.geo().hiddenRows : ctx.geo().hiddenCols;
    let from = index;
    let to = index + count - 1;
    while (from > 0 && set.has(from - 1)) from--;
    while (set.has(to + 1)) to++;
    return ctx.run([
      mkOp({
        op: 'unhide',
        sheet: ctx.sheet(),
        axis,
        index: from,
        count: Math.min(to - from + 1, HIDE_MAX),
      }),
    ]);
  };

  // ---- the filter ----

  const toggleFilter = (): Promise<Patch | null> => {
    const sheet = ctx.sheet();
    if (ctx.geo().filter) return ctx.run([clearFilterOp(sheet, undefined, true)]);
    const r = rect();
    const u = used();
    // a single cell takes the block around it, in the engine; a selection is cut to the used area
    const range: Rect = isSingle(ctx.sel())
      ? r
      : {
          r1: r.r1,
          c1: r.c1,
          r2: Math.min(r.r2, Math.max(u.rows - 1, r.r1)),
          c2: Math.min(r.c2, Math.max(u.cols - 1, r.c1)),
        };
    return ctx.run([filterOp(sheet, range, [])]);
  };

  const filterIsActive = (): boolean => !!ctx.geo().filter?.columns?.some((c) => c.active);

  // ---- the sheets ----

  const visibleSheets = (): SheetModel.SheetInfo[] => ctx.sheets().filter((s) => !s.hidden);

  const hideSheet = async (): Promise<void> => {
    const name = ctx.sheet();
    const left = visibleSheets().filter((s) => s.name !== name);
    const next = left[0];
    if (!next) return;
    const p = await ctx.run([mkOp({ op: 'hideSheet', sheet: name })]);
    if (p) await ctx.ui.activateSheet(next.name);
  };

  const unhideSheet = async (name?: string): Promise<void> => {
    const hiddenList = ctx.sheets().filter((s) => s.hidden && !s.veryHidden);
    let pick = name ?? hiddenList[0]?.name;
    if (!name && hiddenList.length > 1) {
      pick =
        (await dialog.pick(
          t('office.sheet.unhideSheet'),
          hiddenList.map((s) => ({ value: s.name, label: s.name })),
        )) ?? undefined;
    }
    if (!pick) return;
    const p = await ctx.run([mkOp({ op: 'unhideSheet', sheet: pick })]);
    if (p) await ctx.ui.activateSheet(pick);
  };

  const tabColor = async (sheet = ctx.sheet(), hex?: string): Promise<void> => {
    let color = hex;
    if (color === undefined) {
      const id = await dialog.pick(
        t('office.sheet.tabColor'),
        TAB_COLORS.map((c) => ({ value: c.id, label: t(`office.sheet.tabColors.${c.id}`) })),
      );
      if (id === null) return;
      color = TAB_COLORS.find((c) => c.id === id)?.hex ?? '';
    }
    await ctx.run([mkOp({ op: 'tabColor', sheet, color })]);
  };

  const moveSheet = async (sheet: string, toIndex: number): Promise<void> => {
    if (toIndex < 0 || toIndex >= ctx.sheets().length) return;
    if (ctx.sheets().findIndex((s) => s.name === sheet) === toIndex) return;
    await ctx.run([mkOp({ op: 'moveSheet', sheet, index: toIndex })]);
  };

  /** One step to the left or the right among the visible sheets. */
  const nudgeSheet = async (delta: -1 | 1): Promise<void> => {
    const all = ctx.sheets();
    const vis = visibleSheets();
    const at = vis.findIndex((s) => s.name === ctx.sheet());
    const neighbour = vis[at + delta];
    if (at < 0 || !neighbour) return;
    await moveSheet(
      ctx.sheet(),
      all.findIndex((s) => s.name === neighbour.name),
    );
  };

  // ---- the commands of the registry ----

  const can = (a: SheetAction): boolean => {
    if (ctx.readOnly() && !VIEW_ACTIONS.has(a)) return false;
    switch (a) {
      case 'filter-clear':
        return filterIsActive();
      case 'unhide-rows':
        return hidden('row');
      case 'unhide-columns':
        return hidden('col');
      case 'hide-sheet':
        return visibleSheets().length > 1;
      case 'unhide-sheet':
        return ctx.sheets().some((s) => s.hidden && !s.veryHidden);
      case 'move-sheet-left': {
        const vis = visibleSheets();
        return vis.findIndex((s) => s.name === ctx.sheet()) > 0;
      }
      case 'move-sheet-right': {
        const vis = visibleSheets();
        const i = vis.findIndex((s) => s.name === ctx.sheet());
        return i >= 0 && i < vis.length - 1;
      }
      case 'zoom-in':
        return ctx.zoom() < 2;
      case 'zoom-out':
        return ctx.zoom() > 0.5;
      case 'zoom-reset':
        return ctx.zoom() !== 1;
      case 'clear-circles':
        return ctx.ext.hasCircles();
      // a threaded comment is shown and kept: the notes' commands leave it alone
      case 'note-edit':
        return ctx.ext.noteHere() !== 'thread';
      case 'note-delete':
      case 'note-toggle':
        return ctx.ext.noteHere() === 'note';
      case 'chart-edit':
      case 'chart-delete':
        return ctx.ext.chartSelected();
      case 'pivot-fields':
        return ctx.ext.hasPivotsOnSheet();
      case 'pivot-refresh':
      case 'pivot-delete': {
        const p = ctx.ext.pivotHere();
        return !!p && !p.readOnlyReason;
      }
      case 'pivot-refresh-all':
        return ctx.ext.hasPivots();
      default:
        return true;
    }
  };

  const run = async (a: SheetAction): Promise<void> => {
    if (!can(a)) return;
    const preset = numberPreset(a);
    if (preset) {
      await patch({ NumFmt: presetCode(preset, ctx.lang()) });
      return;
    }
    switch (a) {
      case 'bold':
      case 'italic':
      case 'underline':
      case 'strike':
        await toggleMark(a);
        return;
      case 'format-cells':
        ctx.ui.openFormatCells();
        return;
      case 'decimals-more':
      case 'decimals-less':
        await patch({ NumFmt: stepDecimals(state().numFmt, a === 'decimals-more' ? 1 : -1) });
        return;
      case 'align-left':
      case 'align-center':
      case 'align-right':
        await align(a.slice('align-'.length) as 'left' | 'center' | 'right');
        return;
      case 'merge-center':
        await ctx.mergeSel(!state().merged, true);
        return;
      case 'wrap': {
        const on = !state().wrap;
        await patch({ Wrap: on });
        // a wrapped text needs the height to show: the rows fit it, as a spreadsheet does
        if (on) await autofit('row');
        return;
      }
      case 'indent-more':
      case 'indent-less':
        await indent(a === 'indent-more' ? 1 : -1);
        return;
      case 'border-all':
      case 'border-outside':
      case 'border-inside':
      case 'border-none':
        await borders(a.slice('border-'.length) as BorderPreset, 'thin', '');
        return;
      case 'autofit-columns':
        await autofit('col');
        return;
      case 'autofit-rows':
        await autofit('row');
        return;
      case 'hide-rows':
        await hide('row', false);
        return;
      case 'unhide-rows':
        await hide('row', true);
        return;
      case 'hide-columns':
        await hide('col', false);
        return;
      case 'unhide-columns':
        await hide('col', true);
        return;
      case 'filter':
        await toggleFilter();
        return;
      case 'filter-clear':
        await ctx.run([clearFilterOp(ctx.sheet())]);
        return;
      case 'sort':
        ctx.ui.openSort();
        return;
      case 'sort-asc':
      case 'sort-desc':
        ctx.sortQuick(a === 'sort-desc');
        return;
      case 'remove-duplicates':
        ctx.ui.openDuplicates();
        return;
      case 'insert-function':
        ctx.ui.openFunction();
        return;
      case 'zoom-in':
        ctx.ui.setZoom(clampZoom(ctx.zoom() + ZOOM_STEP));
        return;
      case 'zoom-out':
        ctx.ui.setZoom(clampZoom(ctx.zoom() - ZOOM_STEP));
        return;
      case 'zoom-reset':
        ctx.ui.setZoom(1);
        return;
      case 'show-formulas':
        ctx.ui.toggleFormulas();
        return;
      case 'hide-sheet':
        await hideSheet();
        return;
      case 'unhide-sheet':
        await unhideSheet();
        return;
      case 'tab-color':
        await tabColor();
        return;
      case 'move-sheet-left':
        await nudgeSheet(-1);
        return;
      case 'move-sheet-right':
        await nudgeSheet(1);
        return;
      case 'names-manager':
        ctx.ui.openNames();
        return;
      case 'define-name':
        ctx.ui.defineNameFromSelection();
        return;
      case 'validation':
        ctx.ui.openValidation();
        return;
      case 'circle-invalid':
        ctx.ui.circleInvalid();
        return;
      case 'clear-circles':
        ctx.ui.clearCircles();
        return;
      case 'cf-rules':
        ctx.ui.openCfRules();
        return;
      case 'cf-clear':
        ctx.ui.clearRules();
        return;
      case 'note-edit':
        ctx.ui.noteEdit();
        return;
      case 'note-delete':
        ctx.ui.noteDelete();
        return;
      case 'note-toggle':
        ctx.ui.noteToggle();
        return;
      case 'chart-insert':
        ctx.ui.openChartInsert();
        return;
      case 'chart-edit':
        ctx.ui.chartEdit();
        return;
      case 'chart-delete':
        ctx.ui.chartDelete();
        return;
      case 'pivot-insert':
        ctx.ui.pivotInsert();
        return;
      case 'pivot-fields':
        ctx.ui.pivotFields();
        return;
      case 'pivot-refresh':
        ctx.ui.pivotRefresh();
        return;
      case 'pivot-refresh-all':
        ctx.ui.pivotRefreshAll();
        return;
      case 'pivot-delete':
        ctx.ui.pivotDelete();
        return;
      default: {
        const quick = cfQuickKind(a);
        if (quick) ctx.ui.openCfQuick(quick);
      }
    }
  };

  return {
    state,
    patch,
    toggleMark,
    align,
    indent,
    borders,
    resize,
    autofit,
    hide,
    hidden,
    toggleFilter,
    hideSheet,
    unhideSheet,
    tabColor,
    moveSheet,
    can,
    run,
  };
}

export type SheetActions = ReturnType<typeof makeSheetActions>;

/** What the views call (toolbar, menus, tabs): the actions that do not read the state of the sheet. */
export type ActionsApi = Pick<
  SheetActions,
  | 'run'
  | 'can'
  | 'patch'
  | 'borders'
  | 'resize'
  | 'autofit'
  | 'moveSheet'
  | 'tabColor'
  | 'hideSheet'
  | 'unhideSheet'
>;
