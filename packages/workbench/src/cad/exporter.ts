// Export of the technical drawing in front: SVG (CadAPI.ExportSVG, model space on a white page) and PDF
// (the same SVG in the print layer). The core's session is the live drawing, so edits not yet saved to
// the file are in the output; the commands still queued are awaited first.
import { api } from '../app/api';
import { printCss } from '../export/css';
import { printDocument } from '../export/print';
import { saveTextExport, type OfficeExporter } from '../office/exporters';
import { sanitizeSvg } from '../util/sanitize';

const CAD_PRINT_CSS = `@media print {
  .cad-print svg { display: block; max-width: 100%; max-height: 265mm; height: auto; margin: 0 auto; }
}`;

export function cadExporter(o: {
  vaultId: string;
  path: string;
  sid: string;
  /** Resolves when the commands sent to the core so far have been applied. */
  settled: () => Promise<unknown>;
}): OfficeExporter {
  return {
    kind: 'cad',
    path: o.path,
    actions: ['svg', 'pdf'],
    async run(action) {
      await o.settled().catch(() => undefined);
      const svg = await api.cad.exportSVG(o.sid);
      if (action === 'svg') {
        await saveTextExport(o.vaultId, o.path, 'image/svg+xml', svg);
      } else if (action === 'pdf') {
        await printDocument(sanitizeSvg(svg), {
          css: `${printCss()}\n${CAD_PRINT_CSS}`,
          className: 'cad-print',
        });
      }
    },
  };
}
