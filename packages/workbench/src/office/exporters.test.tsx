// The exporters of the four office views, on the live model each one reads.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { api } from '../app/api';
import { cadExporter, printPlot } from '../cad/exporter';
import { deckExporter, deckPrintCss } from '../deck/exporter';
import { MediaCache } from '../deck/media';
import { testDeck } from '../deck/testFixtures';
import { endPrint } from '../export/print';
import { initI18n } from '../i18n';
import { sheetExporter } from '../sheet/exporter';
import { installWailsMock, type WailsMock } from '../test/wails-mock';
import { dialog } from '../ui/dialogs';
import { decodeBase64 } from '../util/base64';
import { parseDoc } from '../textdoc/editing';
import { docExporter } from '../textdoc/exporter';
import type { ImageStore } from '../textdoc/session';

let mock: WailsMock;
const text = (b64: string): string => new TextDecoder().decode(decodeBase64(b64));
const layer = (): HTMLElement | null => document.getElementById('clarae-print');

beforeEach(() => {
  initI18n('en');
  mock = installWailsMock();
  vi.spyOn(dialog, 'alert').mockResolvedValue(undefined);
});
afterEach(() => {
  endPrint();
  vi.restoreAllMocks();
});

describe('the sheet exporter', () => {
  const make = (count = 1) =>
    sheetExporter({
      vaultId: 'v',
      path: 'Data/Budget.xlsx',
      sid: 's1',
      active: () => ({ name: 'Q1', count }),
    });

  it('saves the CSV of the sheet in front, as the engine displays it', async () => {
    const csv = vi.spyOn(api.sheet, 'exportCSV').mockResolvedValue('a,b\n1,2\n');
    await make().run('csv');
    expect(csv).toHaveBeenCalledWith('s1', 'Q1', ',');
    const f = mock.fileExports.at(-1)!;
    expect([f.mime, f.name, text(f.base64)]).toEqual(['text/csv', 'Budget', 'a,b\n1,2\n']);
  });

  it('names the sheet in the file when the workbook has several', async () => {
    vi.spyOn(api.sheet, 'exportCSV').mockResolvedValue('x\n');
    await make(3).run('csv');
    expect(mock.fileExports.at(-1)!.name).toBe('Budget - Q1');
  });

  it('prints the used cells as a table with their formats, not from the CSV', async () => {
    const csv = vi.spyOn(api.sheet, 'exportCSV');
    vi.spyOn(api.sheet, 'info').mockResolvedValue({
      sheets: [{ name: 'Q1', rows: 2, cols: 2, frozenRows: 1, frozenCols: 0 }],
    } as never);
    vi.spyOn(api.sheet, 'layout').mockResolvedValue({
      defaultColWidth: 8.43,
      defaultRowHeight: 15,
      frozenRows: 1,
      frozenCols: 0,
    });
    vi.spyOn(api.sheet, 'query').mockResolvedValue([
      { r: 0, c: 0, t: 'Name', s: 1 },
      { r: 0, c: 1, t: 'Qty', s: 1 },
      { r: 1, c: 0, t: 'nut', k: 's' },
      { r: 1, c: 1, t: '3', k: 'n' },
    ] as never);
    vi.spyOn(api.sheet, 'styles').mockResolvedValue([{}, { bold: true, fill: 'FFFF00' }] as never);
    await make().run('pdf');
    expect(mock.prints).toBe(1);
    expect(csv).not.toHaveBeenCalled();
    // the frozen row is the header; the bold style and the fill are the file's own
    const heads = layer()?.querySelectorAll<HTMLElement>('thead td');
    expect(heads).toHaveLength(2);
    expect(heads?.[0]?.style.fontWeight).toBe('700');
    expect(heads?.[0]?.style.backgroundColor).not.toBe('');
    expect(layer()?.querySelector('tbody td')?.textContent).toBe('nut');
    expect(layer()?.querySelectorAll<HTMLElement>('tbody td')[1]?.style.textAlign).toBe('right');
  });

  it('prints the charts of the sheet below its table, sized as on the grid and with no markup from the file', async () => {
    vi.spyOn(api.sheet, 'info').mockResolvedValue({
      sheets: [{ name: 'Q1', rows: 1, cols: 1, frozenRows: 0, frozenCols: 0 }],
    } as never);
    vi.spyOn(api.sheet, 'layout').mockResolvedValue({
      defaultColWidth: 8.43,
      defaultRowHeight: 15,
      frozenRows: 0,
      frozenCols: 0,
    });
    vi.spyOn(api.sheet, 'query').mockResolvedValue([{ r: 0, c: 0, t: 'x', k: 's' }] as never);
    vi.spyOn(api.sheet, 'styles').mockResolvedValue([{}] as never);
    const chart = {
      format: 'c',
      kind: 'column',
      drawn: true,
      editable: true,
      plotVisOnly: true,
      title: '<script>alert(1)</script>Sales',
      plots: [
        {
          type: 'bar',
          dir: 'col',
          grouping: 'clustered',
          axisIds: [1, 2],
          series: [{ idx: 0, order: 0, name: 'A', val: { kind: 'num', num: [1, 2] } }],
        },
      ],
      axes: [
        { id: 1, kind: 'cat', pos: 'b' },
        { id: 2, kind: 'val', pos: 'l' },
      ],
    };
    const anchor = {
      kind: 'oneCell',
      from: { col: 2, row: 3 },
      ext: { cx: 9525 * 400, cy: 9525 * 250 },
    };
    vi.spyOn(api.sheet, 'charts').mockResolvedValue([
      { id: 'c1', sheet: 'Q1', anchor, chart },
      { id: 'c2', sheet: 'Other', anchor, chart },
      { id: 'c3', sheet: 'Q1', anchor, error: 'unreadable' },
    ] as never);
    await make().run('pdf');
    const blocks = layer()?.querySelectorAll('.sheet-print-chart');
    expect(blocks).toHaveLength(1);
    const svg = blocks?.[0]?.querySelector('svg');
    expect(svg?.getAttribute('width')).toBe('400');
    expect(svg?.getAttribute('height')).toBe('250');
    expect(layer()?.querySelector('script')).toBeNull();
    expect(svg?.textContent).toContain('Sales');
    // after the table, and in the colors of paper
    expect(
      layer()
        ?.querySelector('table')
        ?.compareDocumentPosition(blocks?.[0] as Node),
    ).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    expect(svg?.querySelector('rect[fill="#ffffff"]')).not.toBeNull();
  });

  it('prints the table alone when the engine cannot list the charts', async () => {
    vi.spyOn(api.sheet, 'info').mockResolvedValue({
      sheets: [{ name: 'Q1', rows: 1, cols: 1, frozenRows: 0, frozenCols: 0 }],
    } as never);
    vi.spyOn(api.sheet, 'layout').mockResolvedValue({
      defaultColWidth: 8.43,
      defaultRowHeight: 15,
      frozenRows: 0,
      frozenCols: 0,
    });
    vi.spyOn(api.sheet, 'query').mockResolvedValue([{ r: 0, c: 0, t: 'x', k: 's' }] as never);
    vi.spyOn(api.sheet, 'styles').mockResolvedValue([{}] as never);
    vi.spyOn(api.sheet, 'charts').mockRejectedValue(new Error('no'));
    await make().run('pdf');
    expect(layer()?.querySelector('table')).not.toBeNull();
    expect(layer()?.querySelector('.sheet-print-chart')).toBeNull();
  });

  it('lets an engine error reach the command', async () => {
    vi.spyOn(api.sheet, 'exportCSV').mockRejectedValue(new Error('gone'));
    await expect(make().run('csv')).rejects.toThrow('gone');
    expect(mock.fileExports).toHaveLength(0);
  });
});

describe('the technical drawing exporter', () => {
  const svg =
    '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="5" height="5"/><script>alert(1)</script></svg>';
  const make = (settled: () => Promise<unknown> = () => Promise.resolve()) =>
    cadExporter({ vaultId: 'v', path: 'Plans/House.dxf', sid: 'c1', settled });

  it('saves the SVG of the session, after the commands still queued', async () => {
    const order: string[] = [];
    vi.spyOn(api.cad, 'exportSVG').mockImplementation(() => {
      order.push('export');
      return Promise.resolve(svg);
    });
    await make(() => {
      order.push('settled');
      return Promise.resolve();
    }).run('svg');
    expect(order).toEqual(['settled', 'export']);
    const f = mock.fileExports.at(-1)!;
    expect([f.mime, f.name]).toEqual(['image/svg+xml', 'House']);
    expect(text(f.base64)).toBe(svg);
  });

  it('prints the SVG with no script in the layer', async () => {
    vi.spyOn(api.cad, 'exportSVG').mockResolvedValue(svg);
    await make().run('pdf');
    expect(mock.prints).toBe(1);
    expect(layer()?.querySelector('.cad-print svg rect')).not.toBeNull();
    expect(layer()?.querySelector('script')).toBeNull();
  });

  it('asks for the plot dialog instead of printing the model when the view has one', async () => {
    const exportSVG = vi.spyOn(api.cad, 'exportSVG').mockResolvedValue(svg);
    const openPlot = vi.fn();
    await cadExporter({
      vaultId: 'v',
      path: 'Plans/House.dxf',
      sid: 'c1',
      settled: () => Promise.resolve(),
      openPlot,
    }).run('pdf');
    expect(openPlot).toHaveBeenCalledTimes(1);
    expect(exportSVG).not.toHaveBeenCalled();
    expect(mock.prints).toBe(0);
  });

  it('prints a plot on a page of the size it declares, with no script in the layer', async () => {
    await printPlot(
      '<svg xmlns="http://www.w3.org/2000/svg" width="297mm" height="210mm" viewBox="0 0 297 210"><rect width="100" height="100"/><script>alert(1)</script></svg>',
    );
    expect(mock.prints).toBe(1);
    expect(layer()?.querySelector('.cad-print svg rect')).not.toBeNull();
    expect(layer()?.querySelector('script')).toBeNull();
    expect(layer()?.querySelector('.cad-print svg')?.getAttribute('width')).toBe('297mm');
    expect(document.getElementById('clarae-print-style')?.textContent).toContain(
      '@page { size: 297mm 210mm; margin: 0; }',
    );
    await expect(printPlot('<svg width="10" height="10"></svg>')).rejects.toThrow('millimetres');
  });

  it('exports even when a queued command failed', async () => {
    vi.spyOn(api.cad, 'exportSVG').mockResolvedValue(svg);
    await make(() => Promise.reject(new Error('op failed'))).run('svg');
    expect(mock.fileExports).toHaveLength(1);
  });
});

describe('the document exporter', () => {
  const json = JSON.stringify({
    type: 'doc',
    content: [
      { type: 'heading', attrs: { level: 1 }, content: [{ type: 'text', text: 'Title' }] },
      {
        type: 'paragraph',
        attrs: { align: 'center' },
        content: [
          { type: 'text', text: 'bold', marks: [{ type: 'bold' }] },
          { type: 'image', attrs: { rId: 'rId9', alt: 'pic', width: 72, height: 36 } },
        ],
      },
    ],
  });
  const doc = parseDoc(json);
  const images = { get: vi.fn(() => Promise.resolve('blob:pic')) } as unknown as ImageStore;
  const make = (d: typeof doc | null = doc) =>
    docExporter({ vaultId: 'v', path: 'Docs/Report.docx', doc: () => d, images: () => images });

  it('saves the live document as Markdown', async () => {
    await make().run('md');
    const f = mock.fileExports.at(-1)!;
    expect([f.mime, f.name]).toEqual(['text/markdown', 'Report']);
    expect(text(f.base64)).toBe('# Title\n\n**bold**pic\n');
  });

  it('prints the live document, with the pictures the editor shows', async () => {
    await make().run('pdf');
    expect(mock.prints).toBe(1);
    expect(layer()?.querySelector('h1')?.textContent).toBe('Title');
    expect(layer()?.querySelector('.td-align-center strong')?.textContent).toBe('bold');
    expect(layer()?.querySelector('img')?.getAttribute('src')).toBe('blob:pic');
    expect(layer()?.querySelector('style')).toBeNull(); // looks go through the CSSOM, never markup
    expect(document.getElementById('clarae-print-style')?.textContent).toContain('td-pagebreak');
  });

  it('does nothing while the editor has no document', async () => {
    await make(null).run('md');
    expect(mock.fileExports).toHaveLength(0);
  });
});

describe('the slide deck exporter', () => {
  const media = () => new MediaCache(() => Promise.reject(new Error('no media')));

  it('sizes the page like the slide, in landscape, with no margin', () => {
    const css = deckPrintCss(testDeck());
    expect(css).toContain('@page { size: 1280px 720px; margin: 0; }');
    expect(css).toContain('break-after: page');
  });

  it('prints one page per shown slide and frees its React root afterwards', async () => {
    const deck = testDeck();
    const hidden = { ...deck.slides[0]!, id: 'hidden', hidden: true };
    const live = { ...deck, slides: [...deck.slides, hidden] };
    await deckExporter({
      path: 'Talks/Intro.pptx',
      live: () => ({ deck: live, media: media() }),
    }).run('pdf');
    expect(mock.prints).toBe(1);
    expect(layer()?.querySelectorAll('.deck-print-page')).toHaveLength(deck.slides.length);
    expect(layer()?.querySelector('.pp-slide')).not.toBeNull();
    endPrint();
    expect(layer()).toBeNull();
  });

  it('does nothing while the deck is loading', async () => {
    await deckExporter({ path: 'a.pptx', live: () => null }).run('pdf');
    expect(mock.prints).toBe(0);
  });
});
