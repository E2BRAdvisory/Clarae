// The keys the stage and the text of a shape take for themselves (ADR-0080): the combinations the registry
// gives to other commands (the notes' bold and italic, the reading mode on Ctrl+E, the sidebar on Ctrl+R,
// the graph on Ctrl+G, the text sizes of the document editor) are free while the slide has the focus, so
// the stage runs the deck's command for them from its own keyboard handler. The registry keeps one owner
// per combination (no two defaults the same), which is why these have no default of their own there; a
// user can still bind them in Settings > Hotkeys.
import { combosFromEvent, normalizeCombo } from '../commands/hotkeys';
import { commandById, type Command } from '../commands/registry';

export const STAGE_KEYS: Readonly<Record<string, string>> = {
  'Mod-b': 'deck:bold',
  'Mod-i': 'deck:italic',
  'Mod-u': 'deck:underline',
  'Mod-e': 'deck:align-center',
  'Mod-r': 'deck:align-right',
  'Mod-g': 'deck:arrange-group',
  'Mod-Shift-g': 'deck:arrange-ungroup',
  'Mod-Shift->': 'deck:size-up',
  'Mod-Shift-<': 'deck:size-down',
  'Mod-Shift-.': 'deck:size-up',
  'Mod-Shift-,': 'deck:size-down',
  'Mod-f': 'office:find',
};

const NORMALIZED = new Map(Object.entries(STAGE_KEYS).map(([k, id]) => [normalizeCombo(k), id]));

/** The command the stage takes this key for, if any (the caller runs it when it is enabled and swallows the key either way). */
export function stageKeyCommand(e: KeyboardEvent): Command | null {
  for (const combo of combosFromEvent(e)) {
    const id = NORMALIZED.get(normalizeCombo(combo));
    const c = id ? commandById.get(id) : undefined;
    if (c) return c;
  }
  return null;
}
