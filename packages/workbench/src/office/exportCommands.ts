// Export commands of the office documents (ADR-0074 §9): CSV and PDF of a sheet, PDF and Markdown of a
// document, PDF of a slide deck, SVG and PDF of a technical drawing. Each one is enabled only while a
// file of its kind is the active tab, and runs on the live model the view registered
// (office/exporters.ts). Spread into the registry (commands/registry.ts); titles are
// "commands.<id>" with ':' and '-' mapped to '_'.
import type { Command } from '../commands/registry';
import { dialog } from '../ui/dialogs';
import { activeExporter, type ExportAction } from './exporters';
import { OFFICE_PARITY, officeFlagOn } from './flags';
import type { OfficeKind } from './types';

const command = (kind: OfficeKind, action: ExportAction, id: string): Command => ({
  id,
  group: 'file',
  feature: OFFICE_PARITY[kind],
  defaults: [],
  // Exporting changes nothing in the vault: a vault the user may only read can be exported.
  enabled: () => officeFlagOn(kind) && !!activeExporter(kind)?.actions.includes(action),
  run: async () => {
    try {
      await activeExporter(kind)?.run(action);
    } catch (e) {
      await dialog.error(e);
    }
  },
});

export const exportCommands: Command[] = [
  command('sheet', 'csv', 'sheet:export-csv'),
  command('sheet', 'pdf', 'sheet:export-pdf'),
  command('textdoc', 'pdf', 'textdoc:export-pdf'),
  command('textdoc', 'md', 'textdoc:export-md'),
  command('textdoc', 'html', 'textdoc:export-html'),
  command('deck', 'pdf', 'deck:export-pdf'),
  command('cad', 'svg', 'cad:export-svg'),
  command('cad', 'pdf', 'cad:export-pdf'),
  command('cad', 'png', 'cad:export-png'),
];
