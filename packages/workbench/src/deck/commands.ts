// Commands of the slide deck editor (ADR-0077) that act on the deck tab in front. Spread into the
// registry (commands/registry.ts); titles are "commands.<id>" with ':' and '-' mapped to '_'. The
// keys inside the editor (Ctrl+Z, arrows, Delete) are handled by the view with its focus, so these
// have no default hotkey of their own.
import type { Command } from '../commands/registry';
import { activeDeck } from './controller';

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

export const deckCommands: Command[] = [
  cmd(
    'deck:undo',
    () => !!activeDeck()?.canUndo() && editable(),
    () => activeDeck()?.undo(),
  ),
  cmd(
    'deck:redo',
    () => !!activeDeck()?.canRedo() && editable(),
    () => activeDeck()?.redo(),
  ),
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
];
