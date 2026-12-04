// The exporters of the four office views, on the live model each one reads.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { api } from '../app/api';
import { cadExporter } from '../cad/exporter';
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

  it('prints the same cells as a table', async () => {
    vi.spyOn(api.sheet, 'exportCSV').mockResolvedValue('Name,Qty\nnut,3\n');
    await make().run('pdf');
    expect(mock.prints).toBe(1);
    expect(layer()?.querySelectorAll('thead th')).toHaveLength(2);
    expect(layer()?.querySelector('tbody td')?.textContent).toBe('nut');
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
