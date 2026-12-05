// Export of the sheet in front: CSV (SheetAPI.ExportCSV, the cells as displayed) and PDF (the used cells
// with their formats, widths and merges, printed through the print layer). Both read the engine's session,
// so edits not yet saved to the file are in the output.
import { api } from '../app/api';
import type { SheetModel } from '../app/api';
import { printDocument } from '../export/print';
import i18next from 'i18next';
import { PRINT_THEME, chartLabel, sceneOf } from '../office/chart/ChartSvg';
import { sceneToSvg } from '../office/chart/scene';
import { saveTextExport, type OfficeExporter } from '../office/exporters';
import { sanitizeSvg } from '../util/sanitize';
import { geometryOf } from './model';
import { anchorBox } from './objects';
import { PRINT_MAX_COLS, PRINT_MAX_ROWS, sheetToTable, type PrintSheet } from './printTable';

/** Rows asked of the engine at a time, so that a long sheet is not one huge answer. */
const CHUNK_ROWS = 2000;

/** The used cells of a sheet with the layout and the styles they need, ready for sheetToTable. */
export async function readPrintSheet(sid: string, name: string): Promise<PrintSheet> {
  const info = await api.sheet.info(sid);
  const used = info.sheets.find((s) => s.name === name) ?? info.sheets[0];
  const rows = Math.min(used?.rows ?? 0, PRINT_MAX_ROWS);
  const cols = Math.min(used?.cols ?? 0, PRINT_MAX_COLS);
  const layout = await api.sheet.layout(sid, name);
  const cells: SheetModel.RenderCell[] = [];
  for (let r = 0; r < rows; r += CHUNK_ROWS) {
    const part = await api.sheet.query(
      sid,
      name,
      r,
      0,
      Math.min(rows, r + CHUNK_ROWS) - 1,
      Math.max(cols - 1, 0),
    );
    cells.push(...(part ?? []));
  }
  const styles = (await api.sheet.styles(sid, 0)) ?? [];
  return { rows, cols, layout, cells, styles };
}

/** A page wide at the most: a chart is printed at the size it has on the grid, no larger than the paper. */
const PRINT_CHART_MAX_W = 700;

/**
 * The charts of a sheet as blocks for the print layer, below its table: each one the SVG of the same
 * scene the sheet draws (dark on white), serialized and sanitized, sized by its anchor. A chart that
 * cannot be read is left out.
 */
export async function readPrintCharts(
  sid: string,
  name: string,
  layout: PrintSheet['layout'],
): Promise<HTMLElement[]> {
  // a chart is an addition to the page: when the engine cannot list them the table is printed alone
  const list = await Promise.resolve()
    .then(() => api.sheet.charts(sid))
    .catch(() => []);
  const geo = geometryOf(layout);
  const out: HTMLElement[] = [];
  for (const c of list ?? []) {
    if (c.sheet !== name || !c.chart) continue;
    const box = anchorBox(c.anchor, geo);
    if (!box) continue;
    const k = Math.min(1, PRINT_CHART_MAX_W / Math.max(box.w, 1));
    const w = Math.round(box.w * k);
    const h = Math.round(box.h * k);
    const scene = sceneOf(c.chart, w, h, PRINT_THEME, i18next.t.bind(i18next));
    const holder = document.createElement('div');
    holder.className = 'sheet-print-chart';
    holder.style.breakInside = 'avoid';
    holder.style.margin = '12px 0';
    holder.innerHTML = sanitizeSvg(
      sceneToSvg(scene, PRINT_THEME.font, chartLabel(c.chart, i18next.t.bind(i18next))),
    );
    out.push(holder);
  }
  return out;
}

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
      if (action === 'csv') {
        const csv = await api.sheet.exportCSV(o.sid, name, ',');
        await saveTextExport(o.vaultId, o.path, 'text/csv', csv, count > 1 ? ` - ${name}` : '');
      } else if (action === 'pdf') {
        const sheet = await readPrintSheet(o.sid, name);
        const charts = await readPrintCharts(o.sid, name, sheet.layout);
        const table = sheetToTable(sheet);
        if (charts.length === 0) await printDocument(table);
        else {
          const page = document.createElement('div');
          page.append(table, ...charts);
          await printDocument(page);
        }
      }
    },
  };
}
