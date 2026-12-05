// The commands of the spreadsheet editor (ADR-0075, ADR-0080) that act on the sheet tab in front:
// formatting, number formats, borders, row and column sizes, the filter and the sort, Insert Function,
// zoom, the formulas, and the tabs of the sheets. Spread into the registry (commands/registry.ts);
// titles are "commands.<id>" with ':' and '-' mapped to '_'. Each command is one action of the sheet
// view (actions.ts), reached through the controller the view registers (controller.ts).
//
// The hotkeys that are free are the commands' own defaults. Those the notes already use for their
// editor or the shell (Ctrl+B/I, Ctrl+1 and 5, Ctrl+Shift+L, Ctrl+F, Ctrl+Shift+~, zoom) are taken by the grid
// from its own keyboard handler (gridKeys.ts), so they work with the grid in focus and never clash with
// the other commands.
import type { Command } from '../commands/registry';
import { textFieldHasFocus } from '../office/historyCommands';
import { officeFlagOn } from '../office/flags';
import { activeSheet, SHEET_ACTIONS, type SheetAction } from './controller';

type Feature =
  | 'sheets.format'
  | 'sheets.layout'
  | 'sheets.data'
  | 'sheets.functions'
  | 'sheets.names'
  | 'sheets.validation'
  | 'sheets.cf'
  | 'sheets.notes'
  | 'sheets.charts'
  | 'sheets.pivot';

const FEATURE: Record<SheetAction, Feature> = {
  bold: 'sheets.format',
  italic: 'sheets.format',
  underline: 'sheets.format',
  strike: 'sheets.format',
  'format-cells': 'sheets.format',
  'number-general': 'sheets.format',
  'number-number': 'sheets.format',
  'number-currency': 'sheets.format',
  'number-accounting': 'sheets.format',
  'number-date': 'sheets.format',
  'number-time': 'sheets.format',
  'number-percent': 'sheets.format',
  'number-fraction': 'sheets.format',
  'number-scientific': 'sheets.format',
  'number-text': 'sheets.format',
  'decimals-more': 'sheets.format',
  'decimals-less': 'sheets.format',
  'align-left': 'sheets.format',
  'align-center': 'sheets.format',
  'align-right': 'sheets.format',
  'merge-center': 'sheets.format',
  wrap: 'sheets.format',
  'indent-more': 'sheets.format',
  'indent-less': 'sheets.format',
  'border-all': 'sheets.format',
  'border-outside': 'sheets.format',
  'border-inside': 'sheets.format',
  'border-none': 'sheets.format',
  'autofit-columns': 'sheets.layout',
  'autofit-rows': 'sheets.layout',
  'hide-rows': 'sheets.layout',
  'unhide-rows': 'sheets.layout',
  'hide-columns': 'sheets.layout',
  'unhide-columns': 'sheets.layout',
  filter: 'sheets.data',
  'filter-clear': 'sheets.data',
  sort: 'sheets.data',
  'sort-asc': 'sheets.data',
  'sort-desc': 'sheets.data',
  'remove-duplicates': 'sheets.data',
  'insert-function': 'sheets.functions',
  'zoom-in': 'sheets.layout',
  'zoom-out': 'sheets.layout',
  'zoom-reset': 'sheets.layout',
  'show-formulas': 'sheets.layout',
  'hide-sheet': 'sheets.layout',
  'unhide-sheet': 'sheets.layout',
  'tab-color': 'sheets.layout',
  'move-sheet-left': 'sheets.layout',
  'move-sheet-right': 'sheets.layout',
  'names-manager': 'sheets.names',
  'define-name': 'sheets.names',
  validation: 'sheets.validation',
  'circle-invalid': 'sheets.validation',
  'clear-circles': 'sheets.validation',
  'cf-rules': 'sheets.cf',
  'cf-clear': 'sheets.cf',
  'cf-greater': 'sheets.cf',
  'cf-less': 'sheets.cf',
  'cf-between': 'sheets.cf',
  'cf-equal': 'sheets.cf',
  'cf-text': 'sheets.cf',
  'cf-date': 'sheets.cf',
  'cf-duplicates': 'sheets.cf',
  'cf-top': 'sheets.cf',
  'cf-bottom': 'sheets.cf',
  'cf-top-percent': 'sheets.cf',
  'cf-bottom-percent': 'sheets.cf',
  'cf-above-average': 'sheets.cf',
  'cf-below-average': 'sheets.cf',
  'cf-data-bars': 'sheets.cf',
  'cf-color-scale': 'sheets.cf',
  'cf-icon-set': 'sheets.cf',
  'note-edit': 'sheets.notes',
  'note-delete': 'sheets.notes',
  'note-toggle': 'sheets.notes',
  'chart-insert': 'sheets.charts',
  'chart-edit': 'sheets.charts',
  'chart-delete': 'sheets.charts',
  'pivot-insert': 'sheets.pivot',
  'pivot-fields': 'sheets.pivot',
  'pivot-refresh': 'sheets.pivot',
  'pivot-refresh-all': 'sheets.pivot',
  'pivot-delete': 'sheets.pivot',
};

/** The defaults that are free in the registry; the others are the grid's own (gridKeys.ts). */
const DEFAULTS: Partial<Record<SheetAction, readonly string[]>> = {
  'show-formulas': ['Mod-Alt-l'],
  'number-number': ['Mod-Shift-1'],
  'number-time': ['Mod-Shift-2'],
  'number-date': ['Mod-Shift-3'],
  'number-currency': ['Mod-Shift-4'],
  'number-percent': ['Mod-Shift-5'],
  'number-scientific': ['Mod-Shift-6'],
  'insert-function': ['Shift-F3'],
  'names-manager': ['Mod-F3'],
  'define-name': ['Mod-Shift-F3'],
  'note-edit': ['Shift-F2'],
  'chart-insert': ['Alt-F1'],
};

const command = (a: SheetAction): Command => ({
  id: 'sheet:' + a,
  group: a.startsWith('zoom') || a === 'show-formulas' ? 'view' : 'editor',
  feature: FEATURE[a],
  defaults: DEFAULTS[a] ?? [],
  // a text field that has the focus (a cell being typed, a dialog) keeps its keys
  hotkeyBlocked: textFieldHasFocus,
  enabled: () => {
    const s = activeSheet();
    return !!s && officeFlagOn('sheet') && s.can(a);
  },
  run: () => activeSheet()?.run(a),
});

export const sheetCommands: Command[] = SHEET_ACTIONS.map(command);
