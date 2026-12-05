// Commands of the slide deck editor (ADR-0077, ADR-0080) that act on the deck tab in front: slides, text
// format, arrangement, the format and selection panes, the layout, the sequence view and tables. Spread
// into the registry (commands/registry.ts); titles are "commands.<id>" with ':' and '-' mapped to '_'.
// Undo, redo, search and the clipboard are the generic office:* commands (the deck:undo / deck:redo aliases
// are in office/historyCommands.ts).
//
// The defaults that are free in the registry are the commands' own. The keys the notes' editor and the shell
// already use (Ctrl+B/I/U, Ctrl+E/R, Ctrl+G, Ctrl+Shift+G, Ctrl+Shift+< and >, Ctrl+C/X/V) are answered by the stage from its own
// keyboard handler (stageKeys.ts) while it has the focus; so no two commands share a default.
import type { Command } from '../commands/registry';
import { officeFlagOn } from '../office/flags';
import { textFieldHasFocus } from '../office/historyCommands';
import { DECK_ACTIONS, activeDeck, type DeckAction } from './controller';

type Feature =
  | 'decks.edit'
  | 'decks.format'
  | 'decks.shapes'
  | 'decks.slides'
  | 'decks.tables'
  | 'decks.comments'
  | 'decks.design'
  | 'decks.media'
  | 'decks.charts'
  | 'decks.master';

const FEATURE: Record<DeckAction, Feature> = {
  bold: 'decks.format',
  italic: 'decks.format',
  underline: 'decks.format',
  strike: 'decks.format',
  'size-up': 'decks.format',
  'size-down': 'decks.format',
  'align-left': 'decks.format',
  'align-center': 'decks.format',
  'align-right': 'decks.format',
  'align-justify': 'decks.format',
  bullets: 'decks.format',
  numbering: 'decks.format',
  'indent-more': 'decks.format',
  'indent-less': 'decks.format',
  'clear-format': 'decks.format',
  'arrange-align-left': 'decks.shapes',
  'arrange-align-center': 'decks.shapes',
  'arrange-align-right': 'decks.shapes',
  'arrange-align-top': 'decks.shapes',
  'arrange-align-middle': 'decks.shapes',
  'arrange-align-bottom': 'decks.shapes',
  'arrange-distribute-h': 'decks.shapes',
  'arrange-distribute-v': 'decks.shapes',
  'arrange-front': 'decks.shapes',
  'arrange-forward': 'decks.shapes',
  'arrange-backward': 'decks.shapes',
  'arrange-back': 'decks.shapes',
  'arrange-group': 'decks.shapes',
  'arrange-ungroup': 'decks.shapes',
  'arrange-flip-h': 'decks.shapes',
  'arrange-flip-v': 'decks.shapes',
  'insert-textbox': 'decks.shapes',
  'insert-table': 'decks.tables',
  'picture-change': 'decks.shapes',
  'format-pane': 'decks.shapes',
  'selection-pane': 'decks.shapes',
  'picture-crop': 'decks.shapes',
  'insert-video': 'decks.media',
  'insert-audio': 'decks.media',
  'media-options': 'decks.media',
  'insert-chart': 'decks.charts',
  'chart-options': 'decks.charts',
  'master-view': 'decks.master',
  'master-close': 'decks.master',
  'layout-add': 'decks.master',
  'layout-duplicate': 'decks.master',
  'layout-rename': 'decks.master',
  'layout-delete': 'decks.master',
  'layout-move-up': 'decks.master',
  'layout-move-down': 'decks.master',
  'placeholder-add': 'decks.master',
  'master-text-styles': 'decks.master',
  'comment-new': 'decks.comments',
  'comments-pane': 'decks.comments',
  'design-pane': 'decks.design',
  'slide-hide': 'decks.slides',
  'slide-layout': 'decks.slides',
  'slide-reset': 'decks.slides',
  'slide-background': 'decks.slides',
  'view-sorter': 'decks.slides',
  'view-normal': 'decks.slides',
  'table-merge': 'decks.tables',
  'table-split': 'decks.tables',
  'table-row-add': 'decks.tables',
  'table-column-add': 'decks.tables',
  'table-row-delete': 'decks.tables',
  'table-column-delete': 'decks.tables',
};

/** The keys that are free in the registry (the others are the stage's own: stageKeys.ts). */
const DEFAULTS: Partial<Record<DeckAction, readonly string[]>> = {
  'align-left': ['Mod-l'],
  'align-justify': ['Mod-j'],
  'arrange-front': ['Mod-Alt-Shift-ArrowUp'],
  'arrange-back': ['Mod-Alt-Shift-ArrowDown'],
  'arrange-forward': ['Mod-Alt-ArrowUp'],
  'arrange-backward': ['Mod-Alt-ArrowDown'],
  'format-pane': ['Mod-Alt-o'],
  'selection-pane': ['Mod-Alt-s'],
  'comment-new': ['Mod-Alt-c'],
  'master-view': ['Mod-Alt-j'],
};

const editable = (): boolean => {
  const d = activeDeck();
  return !!d && !d.readOnly();
};

const cmd = (id: string, enabled: () => boolean, run: () => void): Command => ({
  id,
  group: 'editor',
  feature: 'decks.edit',
  defaults: [],
  enabled,
  run,
});

const GROUP: Partial<Record<DeckAction, 'view'>> = {
  'format-pane': 'view',
  'selection-pane': 'view',
  'comments-pane': 'view',
  'design-pane': 'view',
  'view-sorter': 'view',
  'view-normal': 'view',
  'master-view': 'view',
  'master-close': 'view',
  'master-text-styles': 'view',
};

const action = (a: DeckAction): Command => ({
  id: 'deck:' + a,
  group: GROUP[a] ?? 'editor',
  feature: FEATURE[a],
  defaults: DEFAULTS[a] ?? [],
  // a text field that has the focus (a dialog, the pane's numbers, the search bar) keeps its keys
  hotkeyBlocked: textFieldHasFocus,
  enabled: () => {
    const d = activeDeck();
    return !!d && officeFlagOn('deck') && d.can(a);
  },
  run: () => activeDeck()?.run(a),
});

export const deckCommands: Command[] = [
  cmd('deck:slide-add', editable, () => activeDeck()?.addSlide()),
  cmd('deck:slide-duplicate', editable, () => activeDeck()?.duplicateSlide()),
  cmd('deck:slide-delete', editable, () => activeDeck()?.deleteSlide()),
  cmd(
    'deck:present',
    () => !!activeDeck(),
    () => activeDeck()?.present(true),
  ),
  cmd(
    'deck:present-current',
    () => !!activeDeck(),
    () => activeDeck()?.present(false),
  ),
  ...DECK_ACTIONS.map(action),
];
