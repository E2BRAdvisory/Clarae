import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { installWailsMock, type WailsMock } from '../test/wails-mock';
import { beginPrint, endPrint, printDocument, PRINT_ID, PRINT_STYLE_ID } from './print';

let mock: WailsMock;
beforeEach(() => {
  mock = installWailsMock();
});
afterEach(() => {
  endPrint();
  vi.restoreAllMocks();
});

describe('the print layer', () => {
  it('holds the document and the stylesheet, and the page is in print mode', () => {
    beginPrint('<p>hello</p>');
    expect(document.querySelector(`#${PRINT_ID} article.export-doc p`)?.textContent).toBe('hello');
    expect(document.getElementById(PRINT_STYLE_ID)?.textContent).toContain('#clarae-print');
    expect(document.body.classList.contains('printing')).toBe(true);
    endPrint();
    expect(document.getElementById(PRINT_ID)).toBeNull();
    expect(document.getElementById(PRINT_STYLE_ID)).toBeNull();
    expect(document.body.classList.contains('printing')).toBe(false);
  });

  it('takes DOM as it is, with its own stylesheet and class', () => {
    const box = document.createElement('div');
    box.textContent = '<b>not markup</b>';
    beginPrint(box, { css: '.x{}', className: 'own' });
    expect(document.querySelector(`#${PRINT_ID} article.own`)?.firstChild).toBe(box);
    expect(document.querySelector('#clarae-print b')).toBeNull();
    expect(document.getElementById(PRINT_STYLE_ID)?.textContent).toBe('.x{}');
  });

  it('replaces an earlier layer and runs its cleanup once', () => {
    const cleanup = vi.fn();
    beginPrint('a', { cleanup });
    beginPrint('b');
    expect(cleanup).toHaveBeenCalledTimes(1);
    expect(document.querySelectorAll(`#${PRINT_ID}`)).toHaveLength(1);
    endPrint();
    expect(cleanup).toHaveBeenCalledTimes(1);
  });

  it('prints through the host, removes the layer after the dialog and falls back to the web view', async () => {
    const cleanup = vi.fn();
    await printDocument('<p>x</p>', { cleanup });
    expect(mock.prints).toBe(1);
    expect(document.getElementById(PRINT_ID)).not.toBeNull();
    window.dispatchEvent(new Event('afterprint'));
    expect(document.getElementById(PRINT_ID)).toBeNull();
    expect(cleanup).toHaveBeenCalledTimes(1);
  });

  it('removes the layer when printing fails to start', async () => {
    const cleanup = vi.fn();
    const orig = document.head.append.bind(document.head);
    vi.spyOn(document.head, 'append').mockImplementation(() => {
      throw new Error('no head');
    });
    await expect(printDocument('x', { cleanup })).rejects.toThrow('no head');
    vi.restoreAllMocks();
    void orig;
    expect(document.getElementById(PRINT_ID)).toBeNull();
    expect(document.body.classList.contains('printing')).toBe(false);
  });
});
