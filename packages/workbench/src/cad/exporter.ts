// Export of the technical drawing in front: PNG (the canvas, as it is drawn), SVG (CadAPI.ExportSVG, model space on a white page) and PDF
// (the plot dialog of ADR-0084: the sheet, the scale and the strokes are chosen there, CadAPI.Plot answers an SVG in
// millimetres and printPlot puts it on a page of the sheet's size in the print layer). The core's session is the live
// drawing, so edits not yet saved to the file are in the output; the commands still queued are awaited first.
import { api } from '../app/api';
import { printCss } from '../export/css';
import { printDocument } from '../export/print';
import { savePictureExport, saveTextExport, type OfficeExporter } from '../office/exporters';
import { sanitizeSvg } from '../util/sanitize';
import { plotPrintCss, svgSizeMM } from './layout';

const CAD_PRINT_CSS = `@media print {
  .cad-print svg { display: block; max-width: 100%; max-height: 265mm; height: auto; margin: 0 auto; }
}`;

/**
 * Prints an SVG of CadAPI.Plot on a page of the size it declares (@page size, no margin). The system print
 * dialog decides the rest: a scale of 100% keeps the millimetres, "fit to page" would shrink the drawing.
 */
export async function printPlot(svg: string): Promise<void> {
  const size = svgSizeMM(svg);
  if (!size) throw new Error('invalid: the plot has no size in millimetres');
  await printDocument(sanitizeSvg(svg), {
    css: plotPrintCss(printCss(), size.w, size.h),
    className: 'cad-print',
  });
}

export function cadExporter(o: {
  vaultId: string;
  path: string;
  sid: string;
  /** Resolves when the commands sent to the core so far have been applied. */
  settled: () => Promise<unknown>;
  /** The picture of the canvas as base64 PNG (Viewport.exportPNG), when the view can make one. */
  png?: () => string;
  /** Opens the plot dialog: what the PDF action does (without it, the model on one page as before). */
  openPlot?: () => void;
}): OfficeExporter {
  return {
    kind: 'cad',
    path: o.path,
    actions: o.png ? ['svg', 'pdf', 'png'] : ['svg', 'pdf'],
    async run(action) {
      await o.settled().catch(() => undefined);
      if (action === 'png') {
        // the canvas is what the user sees: no engine call, so nothing to wait for but the queued edits
        if (o.png) await savePictureExport(o.vaultId, o.path, o.png());
        return;
      }
      if (action === 'pdf' && o.openPlot) return o.openPlot();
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
