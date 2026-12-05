// The sections and the pages of the document view (ADR-0083): the section breaks and the page setup reach the engine through
// SaveDocxFull.sections, the editor draws where a section ends, and the paged preview opens and closes. The measure of the
// pages needs a real layout: jsdom has none (every block is 0 high, so a document is one page), so the numbers of pages are
// the business of the unit tests of layout/ and of the e2e spec.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { api, type VaultInfo } from '../app/api';
import { initI18n } from '../i18n';
import { useAppStore } from '../state/store';
import { useSync } from '../state/sync';
import { encodeBase64 } from '../util/base64';
import { installWailsMock, type WailsMock } from '../test/wails-mock';
import { TextDocView } from './TextDocView';

let mock: WailsMock;
let vault: VaultInfo;

const para = (t: string, attrs?: Record<string, unknown>) => ({
  type: 'paragraph',
  ...(attrs ? { attrs } : {}),
  content: [{ type: 'text', text: t }],
});
const DOC = JSON.stringify({
  type: 'doc',
  content: [para('First section', { sect: 's1' }), para('Second section')],
});

const section = (id: string, o: Record<string, unknown> = {}) => ({
  id,
  type: 'nextPage',
  pageW: 11906,
  pageH: 16838,
  marginTop: 1440,
  marginRight: 1440,
  marginBottom: 1440,
  marginLeft: 1440,
  header: 720,
  footer: 720,
  gutter: 0,
  landscape: false,
  columns: 1,
  colSpace: 720,
  colSep: false,
  equalWidth: true,
  titlePg: false,
  headerRefs: {},
  footerRefs: {},
  final: false,
  anchored: true,
  ...o,
});

function opened(over: Record<string, unknown> = {}) {
  return {
    token: 'tok1',
    doc: DOC,
    styles: [{ id: 'Normal', name: 'Normal', kind: 'paragraph', default: true }],
    section: section('s2', { final: true }),
    sections: [section('s1'), section('s2', { final: true, anchored: false })],
    hfParts: {},
    renderedBreaks: [],
    readOnly: false,
    reason: '',
    reasons: [],
    images: [],
    comments: [],
    notes: { footnotes: [], endnotes: [] },
    trackChanges: false,
    ...over,
  };
}

const SAVED = encodeBase64(new TextEncoder().encode('PK-SAVED'));
const open = vi.fn();
const full = vi.fn();

beforeEach(async () => {
  initI18n('en');
  mock = installWailsMock();
  vault = await api.vault.open('/vaults/Docs');
  useAppStore.getState().setVault(vault);
  useSync.setState({ info: {} });
  mock.vaults
    .get(vault.id)
    ?.binaries.set('Report.docx', encodeBase64(new TextEncoder().encode('PK-ORIGINAL')));
  for (const f of [open, full]) f.mockReset();
  open.mockResolvedValue(opened());
  full.mockResolvedValue(SAVED);
  vi.spyOn(api.docx, 'openDocx').mockImplementation(open);
  vi.spyOn(api.docx, 'saveDocx').mockResolvedValue(SAVED);
  vi.spyOn(api.docx, 'saveDocxFull').mockImplementation(full);
  vi.spyOn(api.docx, 'closeDocx').mockResolvedValue(undefined);
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const mount = async (): Promise<HTMLElement> => {
  render(<TextDocView vaultId={vault.id} path="Report.docx" />);
  const el = await screen.findByTestId('textdoc-paper');
  await waitFor(() => expect(el.querySelector('.ProseMirror')).not.toBeNull());
  return el;
};

interface SavedInput {
  doc: string;
  sections?: {
    id: string;
    remove?: boolean;
    type?: string;
    pageW?: number;
    pageH?: number;
    landscape?: boolean;
    marginTop?: number;
    columns?: { num: number };
  }[];
}
const saved = async (): Promise<SavedInput> => {
  await waitFor(() => expect(full).toHaveBeenCalled(), { timeout: 4000 });
  return full.mock.calls.at(-1)?.[1] as SavedInput;
};

/** Puts the cursor in the paragraph that starts with `text` (jsdom has no layout: the DOM selection is set and the editor told). */
const cursorIn = (el: HTMLElement, text: string): void => {
  const pm = el.querySelector<HTMLElement>('.ProseMirror')!;
  const p = [...el.querySelectorAll('p')].find((x) => x.textContent?.startsWith(text))!;
  pm.tabIndex = 0;
  pm.focus();
  const sel = window.getSelection()!;
  sel.collapse(p.firstChild, 3);
  document.dispatchEvent(new Event('selectionchange'));
};

describe('sections in the editor', () => {
  it('keeps the id of the paragraph that ends a section, and writes nothing when nothing changed', async () => {
    const el = await mount();
    expect(el.querySelectorAll('p')).toHaveLength(2);
    // the mark of the end of the section is drawn out of the flow, by the layout
    await waitFor(() => expect(el.querySelector('.td-sect-mark')).not.toBeNull());
    expect(el.querySelector('.td-sect-mark')!.textContent).toBe('Section break (next page)');
    expect(full).not.toHaveBeenCalled();
  });

  it('opens a document with columns as editable, with a notice that says where to see them', async () => {
    open.mockResolvedValue(
      opened({ sections: [section('s1', { columns: 2 }), section('s2', { final: true })] }),
    );
    const el = await mount();
    await waitFor(() => expect(el.querySelector('.td-col-notice')).not.toBeNull());
    expect(el.querySelector('.td-col-notice')!.textContent).toBe('2 columns: shown in the preview');
    expect(screen.queryByTestId('textdoc-readonly')).toBeNull();
  });

  it('inserts a section break from the toolbar and sends it with the document (SaveDocxFull.sections)', async () => {
    const el = await mount();
    cursorIn(el, 'Second');
    fireEvent.click(screen.getByTestId('textdoc-section-menu'));
    fireEvent.click(screen.getByTestId('textdoc-section-break-continuous'));
    expect(el.querySelectorAll('p')).toHaveLength(3);
    const input = await saved();
    const doc = JSON.parse(input.doc) as { content: { attrs?: { sect?: string } }[] };
    const carriers = doc.content.map((n) => n.attrs?.sect).filter(Boolean);
    expect(carriers).toHaveLength(2);
    const added = carriers.find((c) => c !== 's1')!;
    const ids = input.sections!.map((s) => s.id).sort();
    // the new section, and the one it splits (the last), which says how it starts now
    expect(ids).toEqual([added, 's2'].sort());
    expect(input.sections!.find((s) => s.id === 's2')!.type).toBe('continuous');
  });

  it('has the commands in the palette order and a hotkey for the next-page break', async () => {
    const { commandById } = await import('../commands/registry');
    expect(commandById.get('textdoc:section-break-next')?.defaults).toContain('Mod-Alt-Enter');
    for (const id of [
      'textdoc:page-setup',
      'textdoc:section-break-next',
      'textdoc:section-break-continuous',
      'textdoc:section-break-even',
      'textdoc:section-break-odd',
      'textdoc:print-preview',
    ])
      expect(commandById.get(id), id).toBeDefined();
  });
});

describe('page setup', () => {
  it('writes the edit of the section the cursor is in, and only what changed', async () => {
    const el = await mount();
    cursorIn(el, 'Second');
    fireEvent.click(screen.getByRole('button', { name: 'Page setup' }));
    const dlg = await screen.findByTestId('textdoc-page-setup');
    expect(within(dlg).getByRole('combobox', { name: 'Size' })).toHaveValue('a4');
    fireEvent.change(within(dlg).getByRole('combobox', { name: 'Orientation' }), {
      target: { value: 'landscape' },
    });
    fireEvent.change(within(dlg).getByRole('spinbutton', { name: 'Top' }), {
      target: { value: '3' },
    });
    fireEvent.submit(dlg);
    const input = await saved();
    expect(input.sections).toHaveLength(1);
    expect(input.sections![0]).toMatchObject({
      id: 's2',
      pageW: 16838,
      pageH: 11906,
      landscape: true,
      marginTop: 1701,
    });
    expect(input.sections![0]).not.toHaveProperty('marginLeft');
  });

  it('refuses a value the engine would refuse, and says why', async () => {
    const el = await mount();
    cursorIn(el, 'Second');
    fireEvent.click(screen.getByRole('button', { name: 'Page setup' }));
    const dlg = await screen.findByTestId('textdoc-page-setup');
    fireEvent.change(within(dlg).getByRole('spinbutton', { name: 'Number of columns' }), {
      target: { value: '30' },
    });
    fireEvent.submit(dlg);
    expect(within(dlg).getByRole('alert')).toHaveTextContent('whole number from 1 to 12');
    expect(full).not.toHaveBeenCalled();
  });

  it('takes a break away from the dialog of the section it ends', async () => {
    const el = await mount();
    cursorIn(el, 'First');
    fireEvent.click(screen.getByRole('button', { name: 'Page setup' }));
    const dlg = await screen.findByTestId('textdoc-page-setup');
    fireEvent.click(within(dlg).getByTestId('textdoc-section-remove'));
    const input = await saved();
    expect(input.sections).toEqual([{ id: 's1', remove: true }]);
    expect(JSON.parse(input.doc)).toMatchObject({ content: [{ attrs: { sect: null } }, {}] });
  });

  it('is not offered in the last section as a break to remove', async () => {
    const el = await mount();
    cursorIn(el, 'Second');
    fireEvent.click(screen.getByRole('button', { name: 'Page setup' }));
    const dlg = await screen.findByTestId('textdoc-page-setup');
    expect(within(dlg).queryByTestId('textdoc-section-remove')).toBeNull();
  });
});

describe('the paged preview', () => {
  it('opens in place of the editor, draws the pages, and closes with Escape', async () => {
    await mount();
    fireEvent.click(screen.getByTestId('textdoc-preview-toggle'));
    const view = await screen.findByTestId('textdoc-preview-view');
    await waitFor(() =>
      expect(within(view).getByTestId('textdoc-preview').querySelector('.td-pg')).not.toBeNull(),
    );
    expect(within(view).getByTestId('textdoc-preview').textContent).toContain('First section');
    expect(screen.getByTestId('textdoc-preview-toggle')).toHaveAttribute('aria-pressed', 'true');
    // the editor stays mounted, out of sight: nothing is lost
    expect(screen.getByTestId('textdoc-paper').closest('.td-main')).toHaveAttribute('hidden');
    fireEvent.keyDown(within(view).getByRole('region'), { key: 'Escape' });
    await waitFor(() => expect(screen.queryByTestId('textdoc-preview-view')).toBeNull());
    expect(screen.getByTestId('textdoc-paper').closest('.td-main')).not.toHaveAttribute('hidden');
  });
});
