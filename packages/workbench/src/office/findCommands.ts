// The generic search commands (office:find, office:replace) of the document in front, whatever its kind
// (ADR-0074, ADR-0080): they reach the controller its view registered (office/controller.ts) and ask the
// view to show the shared FindBar. Ctrl+Alt+F (Cmd+Alt+F) is the default of the replace (Cmd+H hides the app on macOS); Ctrl+F belongs to the note
// editor's own search command, so an office view takes it from its own keyboard handler, which runs the
// command by its id (office:find).
import type { Command } from '../commands/registry';
import { activeOffice } from './controller';
import { officeFlagOn } from './flags';

const target = () => {
  const c = activeOffice();
  return c && c.openFind && officeFlagOn(c.kind) ? c : null;
};

export const officeFindCommands: Command[] = [
  {
    id: 'office:find',
    group: 'editor',
    feature: 'office.find',
    defaults: [],
    enabled: () => target() !== null,
    run: () => target()?.openFind?.(false),
  },
  {
    id: 'office:replace',
    group: 'editor',
    feature: 'office.find',
    defaults: ['Mod-Alt-f'],
    enabled: () => {
      const c = target();
      return c !== null && !c.readOnly();
    },
    run: () => target()?.openFind?.(true),
  },
];
