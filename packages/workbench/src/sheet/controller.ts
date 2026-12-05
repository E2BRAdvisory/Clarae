// What the registry's sheet commands (sheet/commands.ts) reach: the spreadsheet in the active tab. The
// view registers it while it is mounted, and a command acts on the one whose file is the active tab of
// the active pane, never on one in the background (the same idea as office/controller.ts).
import { useAppStore } from '../state/store';
import { activeTab } from '../workspace/layout';
import type { QuickKind } from './cf';
import type { NumFmtId } from './format';

/** The action ids; the command of an action is "sheet:<id>". */
export const SHEET_ACTIONS = [
  'bold',
  'italic',
  'underline',
  'strike',
  'format-cells',
  'number-general',
  'number-number',
  'number-currency',
  'number-accounting',
  'number-date',
  'number-time',
  'number-percent',
  'number-fraction',
  'number-scientific',
  'number-text',
  'decimals-more',
  'decimals-less',
  'align-left',
  'align-center',
  'align-right',
  'merge-center',
  'wrap',
  'indent-more',
  'indent-less',
  'border-all',
  'border-outside',
  'border-inside',
  'border-none',
  'autofit-columns',
  'autofit-rows',
  'hide-rows',
  'unhide-rows',
  'hide-columns',
  'unhide-columns',
  'filter',
  'filter-clear',
  'sort',
  'sort-asc',
  'sort-desc',
  'remove-duplicates',
  'insert-function',
  'zoom-in',
  'zoom-out',
  'zoom-reset',
  'show-formulas',
  'hide-sheet',
  'unhide-sheet',
  'tab-color',
  'move-sheet-left',
  'move-sheet-right',
  // second wave (ADR-0080): names, data validation, conditional formatting, notes
  'names-manager',
  'define-name',
  'validation',
  'circle-invalid',
  'clear-circles',
  'cf-rules',
  'cf-clear',
  'cf-greater',
  'cf-less',
  'cf-between',
  'cf-equal',
  'cf-text',
  'cf-date',
  'cf-duplicates',
  'cf-top',
  'cf-bottom',
  'cf-top-percent',
  'cf-bottom-percent',
  'cf-above-average',
  'cf-below-average',
  'cf-data-bars',
  'cf-color-scale',
  'cf-icon-set',
  'note-edit',
  'note-delete',
  'note-toggle',
  // third wave (ADR-0081, ADR-0082): charts and pivot tables
  'chart-insert',
  'chart-edit',
  'chart-delete',
  'pivot-insert',
  'pivot-fields',
  'pivot-refresh',
  'pivot-refresh-all',
  'pivot-delete',
] as const;

export type SheetAction = (typeof SHEET_ACTIONS)[number];

/** "number-currency" is the preset "currency". */
export const numberPreset = (a: SheetAction): NumFmtId | null =>
  a.startsWith('number-') ? (a.slice('number-'.length) as NumFmtId) : null;

/** The quick conditional formatting actions ("cf-greater"...): the quick rule each one makes. */
export const cfQuickKind = (a: SheetAction): QuickKind | null =>
  a.startsWith('cf-') && a !== 'cf-rules' && a !== 'cf-clear' ? (a.slice(3) as QuickKind) : null;

/** Actions that change nothing in the file (the view, not the document): allowed in a read-only one. */
export const VIEW_ACTIONS: ReadonlySet<SheetAction> = new Set<SheetAction>([
  'zoom-in',
  'zoom-out',
  'zoom-reset',
  'show-formulas',
  // the manager shows the names and the rules; its buttons stay off in a read-only document
  'names-manager',
  'cf-rules',
  // the circles are drawn, not stored
  'circle-invalid',
  'clear-circles',
  // the panes show a chart and a pivot table; their controls stay off in a read-only document
  'chart-edit',
  'pivot-fields',
]);

export interface SheetController {
  /** The vault path of the file this view shows. */
  path: string;
  readOnly(): boolean;
  /** Whether the action applies now (the selection, the sheet, the filter). */
  can(action: SheetAction): boolean;
  run(action: SheetAction): void;
}

const views: SheetController[] = [];

/** Makes `c` available to the commands; returns the way to take it away. */
export function registerSheet(c: SheetController): () => void {
  views.push(c);
  return () => {
    const i = views.indexOf(c);
    if (i >= 0) views.splice(i, 1);
  };
}

/** The sheet of the active tab, when that tab is a spreadsheet. */
export function activeSheet(): SheetController | null {
  const path = activeTab(useAppStore.getState().layout)?.path;
  if (path === undefined) return null;
  for (let i = views.length - 1; i >= 0; i--) if (views[i]!.path === path) return views[i]!;
  return null;
}
