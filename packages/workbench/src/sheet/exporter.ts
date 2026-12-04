// Export of the sheet in front: CSV (SheetAPI.ExportCSV, the cells as displayed) and PDF (the same
// cells as a table in the print layer). Both read the engine's session, so edits not yet saved to the
// file are in the output.
import { api } from '../app/api';
import { printDocument } from '../export/print';
import { saveTextExport, type OfficeExporter } from '../office/exporters';
import { csvToTable } from './csv';

export function sheetExporter(o: {
  vaultId: string;
  path: string;
  sid: string;
  /** The sheet in front, and how many there are (a name is added to the file when there are several). */
  active: () => { name: string; count: number };
}): OfficeExporter {
  return {
    kind: 'sheet',
    path: o.path,
    actions: ['csv', 'pdf'],
    async run(action) {
      const { name, count } = o.active();
      const csv = await api.sheet.exportCSV(o.sid, name, ',');
      if (action === 'csv') {
        await saveTextExport(o.vaultId, o.path, 'text/csv', csv, count > 1 ? ` - ${name}` : '');
      } else if (action === 'pdf') {
        await printDocument(csvToTable(csv));
      }
    },
  };
}
