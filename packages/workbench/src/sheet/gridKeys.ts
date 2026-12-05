// The keys the grid takes for itself (ADR-0080): the combinations the registry gives to other commands
// (the note editor's bold, italic and search; the sidebar; the terminal; the zoom of the page) are
// free while the grid has the focus, so the grid runs the sheet's command for them from its own keyboard
// handler. The registry keeps one owner per combination (no two defaults the same), which is why these
// have no default of their own there; a user can still bind them in Settings > Hotkeys.
import { combosFromEvent, normalizeCombo } from '../commands/hotkeys';
import { commandById, isEnabled, type Command } from '../commands/registry';

export const GRID_KEYS: Readonly<Record<string, string>> = {
  'Mod-b': 'sheet:bold',
  'Mod-i': 'sheet:italic',
  'Mod-u': 'sheet:underline',
  'Mod-5': 'sheet:strike',
  'Mod-1': 'sheet:format-cells',
  'Mod-Shift-l': 'sheet:filter',
  'Mod-Shift-`': 'sheet:number-general',
  'Mod-Shift-~': 'sheet:number-general',
  'Mod-f': 'office:find',
  'Mod-=': 'sheet:zoom-in',
  'Mod-+': 'sheet:zoom-in',
  'Mod-Shift-+': 'sheet:zoom-in',
  'Mod--': 'sheet:zoom-out',
  'Mod-0': 'sheet:zoom-reset',
};

const NORMALIZED = new Map(Object.entries(GRID_KEYS).map(([k, id]) => [normalizeCombo(k), id]));

/** The enabled command the grid takes this key for, if any. */
export function gridKeyCommand(e: KeyboardEvent): Command | null {
  for (const combo of combosFromEvent(e)) {
    const id = NORMALIZED.get(normalizeCombo(combo));
    const c = id ? commandById.get(id) : undefined;
    if (c && isEnabled(c)) return c;
  }
  return null;
}
