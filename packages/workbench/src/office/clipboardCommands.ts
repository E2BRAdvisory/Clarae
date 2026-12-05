// The generic clipboard commands (office:copy, office:cut, office:paste) of the document in front, whatever
// its kind (ADR-0074, ADR-0080): they reach the controller its view registered (office/controller.ts) and use
// its internal clipboard (shapes and slides of a deck, between the presentations that are open). They have
// no hotkey of their own: Ctrl/Cmd+C, X and V are the browser's and the editors' (the stage of a deck takes
// them itself); the commands are for the palette and for a user who binds them.
import type { Command } from '../commands/registry';
import { activeOffice } from './controller';
import { officeFlagOn } from './flags';
import { textFieldHasFocus } from './historyCommands';

const target = () => {
  const c = activeOffice();
  return c?.clipboard && officeFlagOn(c.kind) ? c : null;
};

const command = (id: string, op: 'copy' | 'cut' | 'paste'): Command => ({
  id,
  group: 'editor',
  feature: 'office.clipboard',
  defaults: [],
  hotkeyBlocked: textFieldHasFocus,
  enabled: () => {
    const c = target();
    return c !== null && (op === 'copy' || !c.readOnly());
  },
  run: () => target()?.clipboard?.[op](),
});

export const officeClipboardCommands: Command[] = [
  command('office:copy', 'copy'),
  command('office:cut', 'cut'),
  command('office:paste', 'paste'),
];
