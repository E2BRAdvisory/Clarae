import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { api, linkInfo, type VaultInfo } from '../app/api';
import { initI18n } from '../i18n';
import { useAppStore } from '../state/store';
import { useSync } from '../state/sync';
import { dialog } from '../ui/dialogs';
import { decodeBase64, encodeBase64 } from '../util/base64';
import { installWailsMock, type WailsMock } from '../test/wails-mock';
import { openExternal } from '../util/external';
import { TextDocView } from './TextDocView';

vi.mock('../util/external', () => ({ openExternal: vi.fn() }));

const revoke = vi.fn();
let mock: WailsMock;
let vault: VaultInfo;

const DOC = {
  type: 'doc',
  content: [
    {
      type: 'heading',
      attrs: { level: 1, style: 'Heading1' },
      content: [{ type: 'text', text: 'Quarterly report' }],
    },
    {
      type: 'paragraph',
      content: [
        { type: 'text', text: 'Revenue grew ', marks: [{ type: 'bold' }] },
        { type: 'image', attrs: { rId: 'rId7', width: 30, height: 20, alt: 'chart' } },
      ],
    },
  ],
};

const STYLES = [
  { id: 'Normal', name: 'Normal', kind: 'paragraph', default: true },
  { id: 'Heading1', name: 'Heading 1', kind: 'paragraph', heading: 1 },
];

function opened(over: Record<string, unknown> = {}, token = 'tok1') {
  return {
    token,
    doc: JSON.stringify(DOC),
    styles: STYLES,
    section: {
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
    },
    readOnly: false,
    reason: '',
    reasons: [],
    images: [{ rId: 'rId7', contentType: 'image/png' }],
    ...over,
  };
}

const docx = {
  open: vi.fn(),
  save: vi.fn(),
  close: vi.fn(),
  read: vi.fn(),
  add: vi.fn(),
};

beforeEach(async () => {
  initI18n('en');
  mock = installWailsMock();
  vault = await api.vault.open('/vaults/Docs');
  useAppStore.getState().setVault(vault);
  useSync.setState({ info: {} });
  mock.vaults
    .get(vault.id)
    ?.binaries.set('Report.docx', encodeBase64(new TextEncoder().encode('PK-ORIGINAL')));
  Object.values(docx).forEach((f) => f.mockReset());
  docx.open.mockResolvedValue(opened());
  docx.save.mockResolvedValue(encodeBase64(new TextEncoder().encode('PK-SAVED')));
  docx.close.mockResolvedValue(undefined);
  docx.read.mockResolvedValue({
    data: encodeBase64(new Uint8Array([1, 2, 3])),
    contentType: 'image/png',
  });
  docx.add.mockResolvedValue({ rId: 'rId9', width: 40, height: 30 });
  vi.spyOn(api.docx, 'openDocx').mockImplementation(docx.open);
  vi.spyOn(api.docx, 'saveDocx').mockImplementation(docx.save);
  vi.spyOn(api.docx, 'closeDocx').mockImplementation(docx.close);
  vi.spyOn(api.docx, 'readImage').mockImplementation(docx.read);
  vi.spyOn(api.docx, 'addDocxImage').mockImplementation(docx.add);
  revoke.mockReset();
  URL.createObjectURL = vi.fn(() => 'blob:picture');
  URL.revokeObjectURL = revoke;
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const mount = () => render(<TextDocView vaultId={vault.id} path="Report.docx" />);
const paper = async (): Promise<HTMLElement> => {
  const el = await screen.findByTestId('textdoc-paper');
  await waitFor(() => expect(el.querySelector('.ProseMirror')).not.toBeNull());
  return el;
};
const savedBytes = (): string | undefined => mock.vaults.get(vault.id)?.binaries.get('Report.docx');

describe('TextDocView', () => {
  it('opens the file in the engine, shows the document on a sheet with its looks', async () => {
    mount();
    const el = await paper();
    expect(docx.open).toHaveBeenCalledTimes(1);
    expect(new TextDecoder().decode(decodeBase64(docx.open.mock.calls[0]?.[0] as string))).toBe(
      'PK-ORIGINAL',
    );
    expect(el.querySelector('h1')?.textContent).toBe('Quarterly report');
    expect(el.querySelector('strong')?.textContent).toBe('Revenue grew ');
    // the sheet takes the size of the section, in CSS pixels (twips / 15)
    expect(el.style.getPropertyValue('--td-page-w')).toBe(11906 / 15 + 'px');
    expect(el.style.getPropertyValue('--td-ml')).toBe('96px');
    // the picture is read through the session and shown as a blob: URL
    await waitFor(() => expect(el.querySelector('img')?.getAttribute('src')).toBe('blob:picture'));
    expect(docx.read).toHaveBeenCalledWith('tok1', 'rId7');
    // the cursor starts in the first block, a heading: the gallery shows its style
    expect(screen.getByRole('combobox', { name: 'Paragraph style' })).toHaveValue('Heading1');
    expect(screen.queryByTestId('textdoc-readonly')).toBeNull();
    expect(screen.getByText('Saved')).toBeInTheDocument();
  });

  it('saves after a pause, once, through the engine, with the unchanged tokens', async () => {
    mount();
    await paper();
    fireEvent.click(screen.getByRole('button', { name: 'Insert page break' }));
    expect(screen.getByText('Unsaved changes')).toBeInTheDocument();
    // nothing serialized yet: the serializer is lazy
    expect(docx.save).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Bold' }));
    await waitFor(() => expect(docx.save).toHaveBeenCalledTimes(1), { timeout: 4000 });
    const [token, json] = docx.save.mock.calls[0] as [string, string];
    expect(token).toBe('tok1');
    expect(json).toContain('page_break');
    expect(JSON.parse(json)).toMatchObject({ type: 'doc' });
    await waitFor(() => expect(screen.getByText('Saved')).toBeInTheDocument());
    expect(new TextDecoder().decode(decodeBase64(savedBytes() ?? ''))).toBe('PK-SAVED');
  });

  it('undoes and redoes from the toolbar', async () => {
    mount();
    await paper();
    const undo = screen.getByRole('button', { name: 'Undo' });
    expect(undo).toBeDisabled();
    fireEvent.click(screen.getByRole('button', { name: 'Insert table' }));
    expect(screen.getByRole('group', { name: 'Table tools' })).toBeInTheDocument();
    expect(undo).toBeEnabled();
    fireEvent.click(undo);
    expect(screen.queryByRole('group', { name: 'Table tools' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Redo' }));
    expect(screen.getByRole('group', { name: 'Table tools' })).toBeInTheDocument();
  });

  it('inserts an image through the engine and shows it from the bytes it already has', async () => {
    mount();
    const el = await paper();
    const file = new File([new Uint8Array([9, 9])], 'dot.png', { type: 'image/png' });
    fireEvent.change(screen.getByTestId('textdoc-image'), { target: { files: [file] } });
    await waitFor(() => expect(docx.add).toHaveBeenCalledTimes(1));
    expect(docx.add.mock.calls[0]?.[0]).toBe('tok1');
    expect(docx.add.mock.calls[0]?.[2]).toBe('image/png');
    await waitFor(() => expect(el.querySelectorAll('img.td-image')).toHaveLength(2));
    expect(docx.read).toHaveBeenCalledTimes(1); // only the one that was in the file
  });

  it('opens only http, https and mailto links, with Ctrl/Cmd+click', async () => {
    const doc = {
      type: 'doc',
      content: [
        {
          type: 'paragraph',
          content: [
            {
              type: 'text',
              text: 'good',
              marks: [{ type: 'link', attrs: { href: 'https://example.org/' } }],
            },
            {
              type: 'text',
              text: 'bad',
              marks: [{ type: 'link', attrs: { href: 'javascript:alert(1)' } }],
            },
          ],
        },
      ],
    };
    docx.open.mockResolvedValue(opened({ doc: JSON.stringify(doc) }));
    mount();
    const el = await paper();
    const [good, bad] = Array.from(el.querySelectorAll('a'));
    vi.mocked(openExternal).mockClear();
    fireEvent.click(bad as Element, { ctrlKey: true });
    expect(openExternal).not.toHaveBeenCalled();
    fireEvent.click(good as Element, { ctrlKey: true });
    expect(openExternal).toHaveBeenCalledWith('https://example.org/');
  });

  it('asks for a link, refuses an unsafe address and says so', async () => {
    mount();
    await paper();
    vi.spyOn(dialog, 'prompt').mockResolvedValue('javascript:alert(1)');
    fireEvent.click(screen.getByRole('button', { name: 'Link' }));
    expect(
      await screen.findByText('Only http, https and mailto addresses can be used as a link.'),
    ).toBeInTheDocument();
    expect(screen.getByText('Saved')).toBeInTheDocument();
  });

  it('shows a document with revisions read-only, with the reason, and never writes it', async () => {
    docx.open.mockResolvedValue(
      opened({ readOnly: true, reason: 'revisions', reasons: ['revisions', 'comments'] }),
    );
    mount();
    await paper();
    const banner = screen.getByTestId('textdoc-readonly');
    expect(banner).toHaveTextContent('it has tracked changes; it has comments');
    expect(
      screen.getByRole('button', { name: /Download|Open with default app/ }),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Bold' })).toBeDisabled();
    expect(screen.getByRole('combobox', { name: 'Paragraph style' })).toBeDisabled();
    expect(document.querySelector('.ProseMirror')?.getAttribute('contenteditable')).toBe('false');
    await new Promise((r) => setTimeout(r, 1300));
    expect(docx.save).not.toHaveBeenCalled();
  });

  it('is read-only on a read-only vault', async () => {
    useSync.setState({
      info: {
        [vault.id]: linkInfo({ linked: true, mount: true, permission: 'viewer', readOnly: true }),
      },
    });
    mount();
    await paper();
    expect(screen.getByTestId('textdoc-readonly')).toHaveTextContent('the vault is read-only');
    expect(screen.getByRole('button', { name: 'Insert table' })).toBeDisabled();
    expect(document.querySelector('.ProseMirror')?.getAttribute('contenteditable')).toBe('false');
  });

  it('shows the engine error of a file it cannot open, with a way out', async () => {
    docx.open.mockRejectedValue(new Error('unsupported: encrypted package'));
    mount();
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'This document uses features the editor does not support (encrypted package).',
    );
    expect(
      screen.getByRole('button', { name: /Download|Open with default app/ }),
    ).toBeInTheDocument();
    expect(screen.queryByTestId('textdoc-paper')).toBeNull();
  });

  it('offers reload, overwrite and keep both when the file changed on disk', async () => {
    mount();
    await paper();
    vi.spyOn(api.vault, 'writeBinary').mockRejectedValue(new Error('conflict: changed on disk'));
    fireEvent.click(screen.getByRole('button', { name: 'Insert page break' }));
    expect(
      await screen.findByRole('button', { name: 'Overwrite' }, { timeout: 4000 }),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Reload' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Overwrite' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Keep both' })).toBeInTheDocument();
  });

  it('reopens the session when the file is reloaded from disk, closing the old one', async () => {
    docx.open.mockResolvedValueOnce(opened({}, 'tok1')).mockResolvedValueOnce(opened({}, 'tok2'));
    vi.spyOn(api.vault, 'writeBinary').mockRejectedValue(new Error('conflict: changed on disk'));
    mount();
    await paper();
    fireEvent.click(screen.getByRole('button', { name: 'Insert page break' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Reload' }, { timeout: 4000 }));
    await waitFor(() => expect(docx.open).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(docx.close).toHaveBeenCalledWith('tok1'));
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Reload' })).toBeNull());
    expect(docx.close).not.toHaveBeenCalledWith('tok2');
  });

  it('saves the last edit and then closes the session when the tab is closed', async () => {
    const view = mount();
    await paper();
    fireEvent.click(screen.getByRole('button', { name: 'Insert page break' }));
    act(() => view.unmount());
    await waitFor(() => expect(docx.close).toHaveBeenCalledWith('tok1'));
    // the edit was serialized before the session went away, and written
    expect(docx.save).toHaveBeenCalledTimes(1);
    expect(docx.save.mock.invocationCallOrder[0]).toBeLessThan(
      docx.close.mock.invocationCallOrder[0] as number,
    );
    await waitFor(() =>
      expect(new TextDecoder().decode(decodeBase64(savedBytes() ?? ''))).toBe('PK-SAVED'),
    );
    // the blob: URLs of the pictures are given back
    expect(revoke).toHaveBeenCalledWith('blob:picture');
  });

  it('closes the session of a tab left untouched without saving', async () => {
    const view = mount();
    await paper();
    view.unmount();
    await waitFor(() => expect(docx.close).toHaveBeenCalledWith('tok1'));
    expect(docx.save).not.toHaveBeenCalled();
  });
});
