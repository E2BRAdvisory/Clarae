import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { api, linkInfo, type VaultInfo } from '../app/api';
import { initI18n } from '../i18n';
import { useAppStore } from '../state/store';
import { useSync } from '../state/sync';
import { dialog } from '../ui/dialogs';
import { encodeBase64 } from '../util/base64';
import { installWailsMock, type WailsMock } from '../test/wails-mock';
import { activeOffice } from '../office/controller';
import { commandById } from '../commands/registry';
import { TextDocView } from './TextDocView';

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
  full: vi.fn(),
  copy: vi.fn(),
  close: vi.fn(),
  read: vi.fn(),
  add: vi.fn(),
};

beforeEach(async () => {
  initI18n('en');
  mock = installWailsMock();
  vault = await api.vault.open('/vaults/Docs');
  useAppStore.getState().setVault(vault);
  useAppStore.getState().openNote('Report.docx');
  useSync.setState({ info: {} });
  mock.vaults
    .get(vault.id)
    ?.binaries.set('Report.docx', encodeBase64(new TextEncoder().encode('PK-ORIGINAL')));
  Object.values(docx).forEach((f) => f.mockReset());
  docx.open.mockResolvedValue(opened());
  docx.save.mockResolvedValue(encodeBase64(new TextEncoder().encode('PK-SAVED')));
  docx.close.mockResolvedValue(undefined);
  docx.full.mockResolvedValue(encodeBase64(new TextEncoder().encode('PK-FULL')));
  docx.read.mockResolvedValue({
    data: encodeBase64(new Uint8Array([1, 2, 3])),
    contentType: 'image/png',
  });
  docx.add.mockResolvedValue({ rId: 'rId9', width: 40, height: 30 });
  vi.spyOn(api.docx, 'openDocx').mockImplementation(docx.open);
  vi.spyOn(api.docx, 'saveDocx').mockImplementation(docx.save);
  vi.spyOn(api.docx, 'saveDocxFull').mockImplementation(docx.full);
  vi.spyOn(api.docx, 'editableCopy').mockImplementation(docx.copy);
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

type DocJson = {
  content: {
    attrs: Record<string, unknown>;
    content: { text?: string; attrs?: Record<string, unknown> }[];
  }[];
};
const docJson = (s: string): DocJson => JSON.parse(s) as DocJson;

const HF = {
  titlePg: false,
  evenAndOddHeaders: false,
  header: {
    default: {
      doc: JSON.stringify({
        type: 'doc',
        content: [{ type: 'paragraph', content: [{ type: 'text', text: 'Company' }] }],
      }),
    },
  },
  footer: { default: { locked: true } },
};

describe('TextDocView features (ADR-0080)', () => {
  it('formats the font and the paragraph, and saves the attributes the engine models', async () => {
    mount();
    const el = await paper();
    fireEvent.keyDown(el.querySelector('.ProseMirror')!, { key: 'a', ctrlKey: true });
    fireEvent.change(screen.getByRole('combobox', { name: 'Font' }), {
      target: { value: 'Georgia' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Larger text' }));
    fireEvent.click(screen.getByTestId('textdoc-paragraph-menu'));
    fireEvent.change(screen.getByRole('combobox', { name: 'Line spacing' }), {
      target: { value: '1.5' },
    });
    fireEvent.click(screen.getByRole('checkbox', { name: 'Keep with next' }));
    await waitFor(() => expect(docx.save).toHaveBeenCalledTimes(1), { timeout: 4000 });
    const json = JSON.parse(docx.save.mock.calls[0]?.[1] as string) as {
      content: { attrs: Record<string, unknown>; content: { marks?: { type: string }[] }[] }[];
    };
    const first = json.content[0]!;
    expect(first.attrs).toMatchObject({
      keepNext: true,
      spacing: { line: 360, lineRule: 'auto' },
      style: 'Heading1',
    });
    expect(JSON.stringify(first.content)).toContain('fontFamily');
    expect(docx.full).not.toHaveBeenCalled();
  });

  it('edits the paragraph in the dialog', async () => {
    mount();
    await paper();
    fireEvent.click(screen.getByTestId('textdoc-paragraph-menu'));
    fireEvent.click(screen.getByRole('button', { name: 'Paragraph options…' }));
    const dialogEl = await screen.findByTestId('textdoc-paragraph-dialog');
    const field = (name: string) => dialogEl.querySelector(`[aria-label="${name}"], select`);
    expect(field('Line spacing')).not.toBeNull();
    fireEvent.change(screen.getByLabelText('Space before (pt)'), { target: { value: '6' } });
    fireEvent.change(screen.getByLabelText('Space after (pt)'), { target: { value: '12' } });
    fireEvent.click(screen.getByLabelText('Page break before'));
    fireEvent.click(screen.getByRole('button', { name: 'Add tab stop' }));
    fireEvent.click(screen.getByRole('button', { name: 'OK' }));
    await waitFor(() => expect(docx.save).toHaveBeenCalledTimes(1), { timeout: 4000 });
    const json = JSON.parse(docx.save.mock.calls[0]?.[1] as string) as {
      content: { attrs: Record<string, unknown> }[];
    };
    expect(json.content[0]!.attrs).toMatchObject({
      spacing: { before: 120, after: 240 },
      pageBreakBefore: true,
      tabs: [{ pos: 1440, align: 'left' }],
    });
  });

  it('creates a style from the selection, applies it and sends it with SaveDocxFull', async () => {
    vi.spyOn(dialog, 'prompt').mockResolvedValue('Callout');
    mount();
    await paper();
    fireEvent.click(screen.getByRole('button', { name: 'Styles' }));
    expect(await screen.findByTestId('textdoc-styles-pane')).toBeInTheDocument();
    expect(
      within(screen.getByTestId('textdoc-styles-pane')).getByText('Heading 1'),
    ).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'New style from selection' }));
    await waitFor(() => expect(docx.full).toHaveBeenCalledTimes(1), { timeout: 4000 });
    const [token, input] = docx.full.mock.calls[0] as [
      string,
      {
        doc: string;
        styles: { id: string; name: string; basedOn?: string }[];
        headerFooter?: unknown;
      },
    ];
    expect(token).toBe('tok1');
    expect(input.styles.map((s) => [s.id, s.name, s.basedOn])).toEqual([
      ['Callout', 'Callout', 'Normal'],
    ]);
    expect(docJson(input.doc).content[0]!.attrs.style).toBe('Callout');
    expect(input.headerFooter).toBeUndefined();
    expect(docx.save).not.toHaveBeenCalled();
  });

  it('refuses a style name that is taken', async () => {
    vi.spyOn(dialog, 'prompt').mockResolvedValue('heading 1');
    docx.open.mockResolvedValue(
      opened({ styles: [...STYLES, { id: 'H', name: 'heading 1', kind: 'paragraph' }] }),
    );
    mount();
    await paper();
    fireEvent.click(screen.getByRole('button', { name: 'Styles' }));
    fireEvent.click(await screen.findByRole('button', { name: 'New style from selection' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'A style with this name already exists.',
    );
    await new Promise((r) => setTimeout(r, 1300));
    expect(docx.full).not.toHaveBeenCalled();
  });

  it('edits a style in its dialog and saves only the changed one', async () => {
    mount();
    await paper();
    fireEvent.click(screen.getByRole('button', { name: 'Styles' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Edit style Heading 1' }));
    const d = await screen.findByTestId('textdoc-style-dialog');
    fireEvent.change(d.querySelector('input[inputmode="decimal"]')!, { target: { value: '30' } });
    fireEvent.click(screen.getByRole('checkbox', { name: 'Bold' }));
    fireEvent.click(screen.getByRole('button', { name: 'OK' }));
    await waitFor(() => expect(docx.full).toHaveBeenCalledTimes(1), { timeout: 4000 });
    const input = docx.full.mock.calls[0]?.[1] as {
      styles: { id: string; rPr: Record<string, unknown> }[];
    };
    expect(input.styles).toHaveLength(1);
    expect(input.styles[0]).toMatchObject({ id: 'Heading1', rPr: { bold: true, fontSize: 30 } });
  });

  it('edits the header (double click), adds the page number and sends only that part', async () => {
    docx.open.mockResolvedValue(opened({ headerFooter: HF }));
    mount();
    await paper();
    const header = await screen.findByTestId('textdoc-header');
    expect(header).toHaveTextContent('Company');
    // the footer is locked: shown as a notice, kept as it is
    expect(screen.getByTestId('textdoc-footer')).toHaveTextContent('cannot change');
    fireEvent.doubleClick(header);
    expect(await screen.findByRole('toolbar', { name: 'Header and footer' })).toBeInTheDocument();
    fireEvent.click(
      within(screen.getByRole('toolbar', { name: 'Header and footer' })).getByRole('button', {
        name: 'Insert page number',
      }),
    );
    await waitFor(() => expect(docx.full).toHaveBeenCalledTimes(1), { timeout: 4000 });
    const input = docx.full.mock.calls[0]?.[1] as {
      doc: string;
      styles?: unknown;
      headerFooter: {
        titlePg: boolean;
        header: { default?: string };
        footer: Record<string, string>;
      };
    };
    expect(input.styles).toBeUndefined();
    expect(Object.keys(input.headerFooter.header)).toEqual(['default']);
    expect(input.headerFooter.footer).toEqual({});
    expect(input.headerFooter.header.default).toContain('"field"');
    expect(input.headerFooter.header.default).toContain('Company');
    // the body is the one of the file
    expect(docJson(input.doc).content[0]!.content[0]!.text).toBe('Quarterly report');
  });

  it('turning on "different first page" is a change of its own', async () => {
    docx.open.mockResolvedValue(opened({ headerFooter: HF }));
    mount();
    await paper();
    fireEvent.doubleClick(await screen.findByTestId('textdoc-header'));
    fireEvent.click(await screen.findByRole('checkbox', { name: 'Different first page' }));
    await waitFor(() => expect(docx.full).toHaveBeenCalledTimes(1), { timeout: 4000 });
    const input = docx.full.mock.calls[0]?.[1] as {
      headerFooter: { titlePg: boolean; header: object };
    };
    expect(input.headerFooter.titlePg).toBe(true);
    expect(input.headerFooter.header).toEqual({});
  });

  it('finds and replaces all in one undo step, with the shared bar', async () => {
    docx.open.mockResolvedValue(
      opened({
        doc: JSON.stringify({
          type: 'doc',
          content: [{ type: 'paragraph', content: [{ type: 'text', text: 'one two one' }] }],
        }),
      }),
    );
    mount();
    const el = await paper();
    act(() => activeOffice('textdoc')?.openFind?.(true));
    const search = await screen.findByRole('textbox', { name: 'Find' });
    fireEvent.change(search, { target: { value: 'one' } });
    expect(await screen.findByText('1 of 2')).toBeInTheDocument();
    await waitFor(() => expect(el.querySelectorAll('.td-find')).toHaveLength(2));
    fireEvent.change(screen.getByRole('textbox', { name: 'Replace with' }), {
      target: { value: 'three' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Replace all' }));
    await waitFor(() =>
      expect(el.querySelector('.ProseMirror')).toHaveTextContent('three two three'),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
    expect(el.querySelector('.ProseMirror')).toHaveTextContent('one two one');
    fireEvent.click(screen.getByRole('button', { name: 'Close find' }));
    expect(screen.queryByRole('textbox', { name: 'Find' })).toBeNull();
    expect(el.querySelectorAll('.td-find')).toHaveLength(0);
  });

  it('lists the headings in the Outline pane, and inserts then updates a table of contents', async () => {
    const doc = {
      type: 'doc',
      content: [
        {
          type: 'heading',
          attrs: { level: 1, style: 'Heading1' },
          content: [{ type: 'text', text: 'Alpha' }],
        },
        { type: 'paragraph', content: [{ type: 'text', text: 'body' }] },
        {
          type: 'heading',
          attrs: { level: 2, style: 'Heading2' },
          content: [{ type: 'text', text: 'Beta' }],
        },
      ],
    };
    docx.open.mockResolvedValue(opened({ doc: JSON.stringify(doc) }));
    mount();
    const el = await paper();
    fireEvent.click(screen.getByRole('button', { name: 'Outline' }));
    const pane = await screen.findByTestId('textdoc-outline-pane');
    expect(pane).toHaveTextContent('Alpha');
    expect(pane).toHaveTextContent('Beta');
    fireEvent.click(screen.getByRole('button', { name: 'Insert or update the table of contents' }));
    await waitFor(() =>
      expect(el.querySelectorAll('p[data-style="TOC1"], p[data-style="TOC2"]')).toHaveLength(2),
    );
    await waitFor(() => expect(docx.full).toHaveBeenCalledTimes(1), { timeout: 4000 });
    const input = docx.full.mock.calls[0]?.[1] as { doc: string; styles: { id: string }[] };
    expect(input.styles.map((s) => s.id)).toEqual(['TOC1', 'TOC2']);
    const toc = docJson(input.doc).content[1];
    expect(toc?.attrs).toMatchObject({ style: 'TOC1', tabs: [{ align: 'right', leader: 'dot' }] });
    // again: updated in place, not duplicated
    fireEvent.click(screen.getByRole('button', { name: 'Insert or update the table of contents' }));
    expect(el.querySelectorAll('p[data-style^="TOC"]')).toHaveLength(2);
  });

  it('says why there is no table of contents to make', async () => {
    docx.open.mockResolvedValue(
      opened({ doc: JSON.stringify({ type: 'doc', content: [{ type: 'paragraph' }] }) }),
    );
    mount();
    await paper();
    fireEvent.click(screen.getByRole('button', { name: 'Insert or update the table of contents' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('There are no headings to list');
  });

  it('sets the alternative text and the width of a picture selected with a click', async () => {
    vi.spyOn(dialog, 'prompt').mockResolvedValue('A chart of revenue');
    mount();
    const el = await paper();
    const wrap = await waitFor(() => {
      const i = el.querySelector<HTMLElement>('.td-image-wrap');
      expect(i).not.toBeNull();
      return i!;
    });
    // jsdom has no layout: the editor finds the picture under the pointer through these two
    document.elementFromPoint = () => wrap;
    (document as unknown as { caretRangeFromPoint: () => Range }).caretRangeFromPoint = () => {
      const r = document.createRange();
      r.setStart(wrap.parentElement!, 0);
      return r;
    };
    fireEvent.mouseDown(wrap, { button: 0, clientX: 1, clientY: 1 });
    fireEvent.mouseUp(wrap, { button: 0, clientX: 1, clientY: 1 });
    const width = await screen.findByRole('spinbutton', { name: 'Width (pt)' });
    expect(width).toHaveValue(30);
    expect(wrap.querySelectorAll('.td-image-handle')).toHaveLength(4);
    fireEvent.change(width, { target: { value: '60' } });
    fireEvent.blur(width);
    await waitFor(() =>
      expect(wrap.querySelector<HTMLElement>('.td-image')!.style.width).toBe('80px'),
    );
    expect(wrap.querySelector<HTMLElement>('.td-image')!.style.height).toBe('53.333333333333336px');
    fireEvent.click(screen.getByRole('button', { name: 'Alternative text' }));
    await waitFor(() =>
      expect(wrap.querySelector('img')!.getAttribute('alt')).toBe('A chart of revenue'),
    );
    await waitFor(() => expect(docx.save).toHaveBeenCalled(), { timeout: 4000 });
    const json = docx.save.mock.calls.at(-1)?.[1] as string;
    expect(docJson(json).content[1]!.content[1]!.attrs).toMatchObject({
      rId: 'rId7',
      alt: 'A chart of revenue',
      width: 60,
      height: 40,
    });
  });

  describe('editable copy of a read-only document', () => {
    const readOnly = () =>
      docx.open.mockResolvedValue(
        opened({ readOnly: true, reason: 'revisions', reasons: ['revisions', 'comments'] }),
      );
    const copyBytes = encodeBase64(new TextEncoder().encode('PK-COPY'));

    it('asks, writes the copy next to the original with a free name and opens it', async () => {
      readOnly();
      docx.copy.mockResolvedValue({ data: copyBytes, lost: ['revisions', 'comments'] });
      const confirm = vi.spyOn(dialog, 'confirm').mockResolvedValue(true);
      mock.vaults.get(vault.id)?.binaries.set('Report (editable).docx', copyBytes);
      mount();
      await paper();
      fireEvent.click(await screen.findByTestId('textdoc-editable-copy'));
      await waitFor(() => expect(confirm).toHaveBeenCalledTimes(1));
      const [title, message] = confirm.mock.calls[0]!;
      expect(title).toBe('Save an editable copy');
      expect(message).toContain('tracked changes are accepted');
      expect(message).toContain('comments are removed');
      // the name "Report (editable)" is taken: the next free one
      await waitFor(() =>
        expect(mock.vaults.get(vault.id)?.binaries.has('Report (editable) 1.docx')).toBe(true),
      );
      expect(docx.copy).toHaveBeenCalledWith('tok1');
      expect(useAppStore.getState().layout).toBeDefined();
      expect(savedBytes()).toBe(encodeBase64(new TextEncoder().encode('PK-ORIGINAL')));
    });

    it('writes nothing when the user does not agree', async () => {
      readOnly();
      docx.copy.mockResolvedValue({ data: copyBytes, lost: ['signed'] });
      vi.spyOn(dialog, 'confirm').mockResolvedValue(false);
      mount();
      await paper();
      fireEvent.click(await screen.findByTestId('textdoc-editable-copy'));
      await waitFor(() => expect(docx.copy).toHaveBeenCalled());
      await new Promise((r) => setTimeout(r, 50));
      expect([...(mock.vaults.get(vault.id)?.binaries.keys() ?? [])]).toEqual(['Report.docx']);
    });

    it('does not ask when nothing is lost, and is not offered on a read-only vault', async () => {
      readOnly();
      docx.copy.mockResolvedValue({ data: copyBytes, lost: [] });
      const confirm = vi.spyOn(dialog, 'confirm').mockResolvedValue(true);
      mount();
      await paper();
      fireEvent.click(await screen.findByTestId('textdoc-editable-copy'));
      await waitFor(() =>
        expect(mock.vaults.get(vault.id)?.binaries.has('Report (editable).docx')).toBe(true),
      );
      expect(confirm).not.toHaveBeenCalled();
      cleanup();
      useSync.setState({
        info: {
          [vault.id]: linkInfo({ linked: true, mount: true, permission: 'viewer', readOnly: true }),
        },
      });
      mount();
      await paper();
      expect(screen.queryByTestId('textdoc-editable-copy')).toBeNull();
    });

    it('is the command textdoc:editable-copy, enabled only for a read-only file in a writable vault', async () => {
      readOnly();
      mount();
      await paper();
      const c = commandById.get('textdoc:editable-copy')!;
      await waitFor(() => expect(c.enabled?.()).toBe(true));
      cleanup();
      docx.open.mockResolvedValue(opened());
      mount();
      await paper();
      expect(c.enabled?.()).toBe(false);
    });
  });

  describe('what is sent after a save is a baseline of the last write, not of the file as opened', () => {
    it('turning "different first page" on, saving, and off again sends both values', async () => {
      docx.open.mockResolvedValue(opened({ headerFooter: HF }));
      mount();
      await paper();
      fireEvent.doubleClick(await screen.findByTestId('textdoc-header'));
      fireEvent.click(await screen.findByRole('checkbox', { name: 'Different first page' }));
      await waitFor(() => expect(docx.full).toHaveBeenCalledTimes(1), { timeout: 4000 });
      fireEvent.click(screen.getByRole('checkbox', { name: 'Different first page' }));
      await waitFor(() => expect(docx.full).toHaveBeenCalledTimes(2), { timeout: 4000 });
      const sent = docx.full.mock.calls.map(
        (c) => (c[1] as { headerFooter: { titlePg: boolean } }).headerFooter.titlePg,
      );
      expect(sent).toEqual([true, false]);
    });

    it('a style changed, saved and brought back to its first values is sent again', async () => {
      mount();
      await paper();
      fireEvent.click(screen.getByRole('button', { name: 'Styles' }));
      const edit = async (size: string): Promise<void> => {
        fireEvent.click(await screen.findByRole('button', { name: 'Edit style Heading 1' }));
        const d = await screen.findByTestId('textdoc-style-dialog');
        fireEvent.change(d.querySelector('input[inputmode="decimal"]')!, {
          target: { value: size },
        });
        fireEvent.click(screen.getByRole('button', { name: 'OK' }));
      };
      await edit('30');
      await waitFor(() => expect(docx.full).toHaveBeenCalledTimes(1), { timeout: 4000 });
      await edit('');
      await waitFor(() => expect(docx.full).toHaveBeenCalledTimes(2), { timeout: 4000 });
      const styles = (n: number) =>
        (docx.full.mock.calls[n]?.[1] as { styles: { id: string; rPr?: { fontSize?: number } }[] })
          .styles;
      expect(styles(0)[0]).toMatchObject({ id: 'Heading1', rPr: { fontSize: 30 } });
      // the first values (no size): the style is still in the call, so the file loses the 30
      expect(styles(1)).toHaveLength(1);
      expect(styles(1)[0]!.id).toBe('Heading1');
      expect(styles(1)[0]!.rPr?.fontSize).toBeUndefined();
    });

    it('a header edited, saved and emptied again is sent again', async () => {
      docx.open.mockResolvedValue(opened({ headerFooter: HF }));
      mount();
      await paper();
      const header = await screen.findByTestId('textdoc-header');
      fireEvent.doubleClick(header);
      fireEvent.click(
        within(await screen.findByRole('toolbar', { name: 'Header and footer' })).getByRole(
          'button',
          {
            name: 'Insert page number',
          },
        ),
      );
      await waitFor(() => expect(docx.full).toHaveBeenCalledTimes(1), { timeout: 4000 });
      fireEvent.keyDown(header.querySelector('.ProseMirror')!, { key: 'z', ctrlKey: true });
      await waitFor(() => expect(docx.full).toHaveBeenCalledTimes(2), { timeout: 4000 });
      const parts = docx.full.mock.calls.map(
        (c) =>
          (c[1] as { headerFooter: { header: { default?: string } } }).headerFooter.header.default,
      );
      expect(parts[0]).toContain('"field"');
      expect(parts[1]).toBeDefined();
      expect(parts[1]).not.toContain('"field"');
    });
  });

  describe('pictures and the header', () => {
    it('does not offer a picture while a header or footer is being edited', async () => {
      docx.open.mockResolvedValue(opened({ headerFooter: HF }));
      mount();
      await paper();
      const insert = screen.getByRole('button', { name: 'Insert image' });
      expect(insert).toBeEnabled();
      fireEvent.doubleClick(await screen.findByTestId('textdoc-header'));
      await screen.findByRole('toolbar', { name: 'Header and footer' });
      await waitFor(() => expect(insert).toBeDisabled());
      // a file that arrives anyway is not sent to the engine
      const file = new File([new Uint8Array([9, 9])], 'dot.png', { type: 'image/png' });
      fireEvent.change(screen.getByTestId('textdoc-image'), { target: { files: [file] } });
      expect(await screen.findByRole('alert')).toHaveTextContent(
        'Pictures cannot be put in a header',
      );
      expect(docx.add).not.toHaveBeenCalled();
    });
  });
});
