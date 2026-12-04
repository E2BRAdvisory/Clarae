// Export commands of the office documents (ADR-0074 §9): CSV and PDF of a sheet, PDF and Markdown of a
// document, PDF of a slide deck, SVG and PDF of a technical drawing. Each one is enabled only while a
// file of its kind is the active tab, and runs on the live model the view registered
// (office/exporters.ts). Spread into the registry (commands/registry.ts); titles are
// "commands.<id>" with ':' and '-' mapped to '_'.
import { Feature } from '@clarae/api-client/features';
import type { Command } from '../commands/registry';
import { featureOn, useManaged } from '../state/managed';
import { dialog } from '../ui/dialogs';
import type { OfficeKind } from './commands';
import { activeExporter, type ExportAction } from './exporters';

type ParityFeature = 'sheets.edit' | 'documents.edit' | 'decks.edit' | 'cad.edit';

const FLAG: Record<OfficeKind, Feature> = {
  sheet: Feature.Sheets,
  textdoc: Feature.Documents,
  deck: Feature.Decks,
  cad: Feature.Cad,
};

const command = (
  kind: OfficeKind,
  action: ExportAction,
  id: string,
  feature: ParityFeature,
): Command => ({
  id,
  group: 'file',
  feature,
  defaults: [],
  // Exporting changes nothing in the vault: a vault the user may only read can be exported.
  enabled: () =>
    featureOn(useManaged.getState().features, FLAG[kind]) &&
    !!activeExporter(kind)?.actions.includes(action),
  run: async () => {
    try {
      await activeExporter(kind)?.run(action);
    } catch (e) {
      await dialog.error(e);
    }
  },
});

export const exportCommands: Command[] = [
  command('sheet', 'csv', 'sheet:export-csv', 'sheets.edit'),
  command('sheet', 'pdf', 'sheet:export-pdf', 'sheets.edit'),
  command('textdoc', 'pdf', 'textdoc:export-pdf', 'documents.edit'),
  command('textdoc', 'md', 'textdoc:export-md', 'documents.edit'),
  command('deck', 'pdf', 'deck:export-pdf', 'decks.edit'),
  command('cad', 'svg', 'cad:export-svg', 'cad.edit'),
  command('cad', 'pdf', 'cad:export-pdf', 'cad.edit'),
];
