// The review features of the document view (ADR-0080, wave 2): comments with replies and a resolved state, the
// switch "Track changes" with accept and reject, and the footnotes. Each one reaches the engine through
// SaveDocxFull, with the document and the part (comments, track flag, notes) it changed.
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

const doc = (content: unknown[]) => JSON.stringify({ type: 'doc', content });
const para = (...c: unknown[]) => ({ type: 'paragraph', content: c });
const text = (t: string, marks?: unknown[]) => ({
  type: 'text',
  text: t,
  ...(marks ? { marks } : {}),
});

const BASE_DOC = doc([
  para(text('Hello '), text('world', [{ type: 'comment', attrs: { id: '7' } }])),
]);

function opened(over: Record<string, unknown> = {}) {
  return {
    token: 'tok1',
    doc: BASE_DOC,
    styles: [{ id: 'Normal', name: 'Normal', kind: 'paragraph', default: true }],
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
    images: [],
    comments: [
      { id: '7', author: 'Bob', initials: 'B', date: '2026-01-02T03:04:05Z', text: 'Check this' },
    ],
    notes: { footnotes: [], endnotes: [] },
    trackChanges: false,
    ...over,
  };
}

const SAVED = encodeBase64(new TextEncoder().encode('PK-SAVED'));
const open = vi.fn();
const save = vi.fn();
const full = vi.fn();

beforeEach(async () => {
  initI18n('en');
  localStorage.setItem('clarae.office.author', 'Ada Lovelace');
  mock = installWailsMock();
  vault = await api.vault.open('/vaults/Docs');
  useAppStore.getState().setVault(vault);
  useSync.setState({ info: {} });
  mock.vaults
    .get(vault.id)
    ?.binaries.set('Report.docx', encodeBase64(new TextEncoder().encode('PK-ORIGINAL')));
  for (const f of [open, save, full]) f.mockReset();
  open.mockResolvedValue(opened());
  save.mockResolvedValue(SAVED);
  full.mockResolvedValue(SAVED);
  vi.spyOn(api.docx, 'openDocx').mockImplementation(open);
  vi.spyOn(api.docx, 'saveDocx').mockImplementation(save);
  vi.spyOn(api.docx, 'saveDocxFull').mockImplementation(full);
  vi.spyOn(api.docx, 'closeDocx').mockResolvedValue(undefined);
});
afterEach(() => {
  cleanup();
  localStorage.clear();
  vi.restoreAllMocks();
});

const mount = async (): Promise<HTMLElement> => {
  render(<TextDocView vaultId={vault.id} path="Report.docx" />);
  const el = await screen.findByTestId('textdoc-paper');
  await waitFor(() => expect(el.querySelector('.ProseMirror')).not.toBeNull());
  return el;
};

interface Node {
  type: string;
  text?: string;
  attrs?: Record<string, unknown>;
  marks?: { type: string; attrs?: Record<string, unknown> }[];
  content?: Node[];
}
/** The paragraphs of a document of the engine's JSON. */
const body = (json: string): Node[] => (JSON.parse(json) as Node).content ?? [];
const inlines = (json: string): Node[] => body(json)[0]?.content ?? [];

/** The input of the SaveDocxFull the pipeline sends after a pause in the edits. */
const savedInput = async (): Promise<{
  doc: string;
  comments?: { id: string; text: string; parentId?: string; done?: boolean; author: string }[];
  notes?: { footnotes: { id: string; doc: string }[] };
  trackChanges?: boolean;
}> => {
  await waitFor(() => expect(full).toHaveBeenCalled(), { timeout: 4000 });
  return full.mock.calls.at(-1)?.[1] as never;
};

describe('comments', () => {
  it('shows the thread of a comment next to the text it covers', async () => {
    const paper = await mount();
    expect(paper.querySelector('.td-comment')?.textContent).toBe('world');
    fireEvent.click(screen.getByTestId('textdoc-comments-toggle'));
    const pane = screen.getByTestId('textdoc-comments-pane');
    expect(within(pane).getByText('Check this')).toBeInTheDocument();
    expect(within(pane).getByText('Bob')).toBeInTheDocument();
    // a click on the commented text chooses its thread
    fireEvent.click(paper.querySelector('.td-comment')!);
    expect(within(pane).getByTestId('office-comment-thread')).toHaveAttribute(
      'aria-current',
      'true',
    );
  });

  it('writes a reply and the resolved flag through SaveDocxFull', async () => {
    await mount();
    fireEvent.click(screen.getByTestId('textdoc-comments-toggle'));
    const pane = screen.getByTestId('textdoc-comments-pane');
    fireEvent.click(within(pane).getByRole('button', { name: 'Reply' }));
    const box = within(pane).getByRole('textbox', { name: 'Reply' });
    fireEvent.change(box, { target: { value: 'Done, thanks' } });
    // the second "Reply" is the submit of the composer (the first one opened it)
    const buttons = within(pane).getAllByRole('button', { name: 'Reply' });
    fireEvent.click(buttons[buttons.length - 1]!);
    fireEvent.click(within(pane).getByRole('button', { name: 'Resolve' }));
    expect(within(pane).getByText('Done, thanks')).toBeInTheDocument();
    expect(within(pane).getByText('Resolved')).toBeInTheDocument();

    const input = await savedInput();
    expect(
      input.comments?.map((c) => [c.id === '7' ? 'root' : 'reply', c.text, c.parentId, c.done]),
    ).toEqual([
      ['root', 'Check this', undefined, true],
      ['reply', 'Done, thanks', '7', undefined],
    ]);
    expect(input.comments?.[1]?.author).toBe('Ada Lovelace');
    expect(save).not.toHaveBeenCalled();
  });

  it('adds a comment at the cursor with the name of the author, and anchors it in the text', async () => {
    const paper = await mount();
    fireEvent.click(screen.getByRole('button', { name: 'New comment' }));
    const pane = await screen.findByTestId('textdoc-comments-pane');
    fireEvent.change(within(pane).getByRole('textbox', { name: 'New comment' }), {
      target: { value: 'A thought' },
    });
    fireEvent.click(within(pane).getByRole('button', { name: 'Comment' }));
    expect(paper.querySelector('.td-comment-anchor')).not.toBeNull();
    const input = await savedInput();
    expect(input.comments?.map((c) => c.text)).toEqual(['Check this', 'A thought']);
    const anchor = inlines(input.doc).find((n) => n.type === 'comment_anchor');
    expect(anchor?.attrs?.id).toBe(input.comments?.[1]?.id);
  });

  it('keeps the comments the body cannot anchor, and the replies under them, when a save touches the comments', async () => {
    open.mockResolvedValue(
      opened({
        comments: [
          { id: '7', author: 'Bob', text: 'Check this' },
          { id: 'n1', author: 'Eve', text: 'anchored in a footnote' },
          { id: 'n2', author: 'Bob', text: 'reply', parentId: 'n1' },
          { id: 'n3', author: 'Eve', text: 'reply to the reply', parentId: 'n2' },
        ],
      }),
    );
    await mount();
    fireEvent.click(screen.getByTestId('textdoc-comments-toggle'));
    const pane = screen.getByTestId('textdoc-comments-pane');
    fireEvent.click(within(pane).getAllByRole('button', { name: 'Resolve' })[0]!);
    const input = await savedInput();
    expect(input.comments?.map((c) => c.id)).toEqual(['7', 'n1', 'n2', 'n3']);
  });

  it('removes the thread with its anchor, writes the list without it, and an undo brings it back', async () => {
    const paper = await mount();
    fireEvent.click(screen.getByTestId('textdoc-comments-toggle'));
    const pane = screen.getByTestId('textdoc-comments-pane');
    fireEvent.click(within(pane).getByRole('button', { name: 'Delete' }));
    expect(paper.querySelector('.td-comment')).toBeNull();
    expect(within(pane).queryByText('Check this')).toBeNull();
    const input = await savedInput();
    expect(input.comments).toEqual([]);
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
    expect(paper.querySelector('.td-comment')?.textContent).toBe('world');
    expect(within(pane).getByText('Check this')).toBeInTheDocument();
  });

  it('shows no way to write in a document that cannot be changed', async () => {
    open.mockResolvedValue(opened({ readOnly: true, reason: 'protected', reasons: ['protected'] }));
    await mount();
    fireEvent.click(screen.getByTestId('textdoc-comments-toggle'));
    const pane = screen.getByTestId('textdoc-comments-pane');
    expect(within(pane).getByText('Check this')).toBeInTheDocument();
    expect(within(pane).queryByRole('button', { name: 'Reply' })).toBeNull();
    expect(within(pane).queryByRole('button', { name: 'Delete' })).toBeNull();
  });
});

describe('tracked changes', () => {
  it('records an edit as a revision of the author, writes the flag, and accepts it', async () => {
    const paper = await mount();
    fireEvent.click(screen.getByRole('button', { name: 'Track changes' }));
    // the author is known (stored), so the switch turns on after the question resolves
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Track changes' })).toHaveAttribute(
        'aria-pressed',
        'true',
      ),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Insert page break' }));
    const input = await savedInput();
    expect(input.trackChanges).toBe(true);
    const inserted = inlines(input.doc).find((n) => n.type === 'page_break');
    expect(inserted?.marks?.[0]).toMatchObject({
      type: 'insertion',
      attrs: { author: 'Ada Lovelace' },
    });
    expect(paper.querySelector('.td-pagebreak')?.closest('ins.td-ins')).not.toBeNull();

    fireEvent.click(screen.getByTestId('textdoc-revisions-toggle'));
    const pane = screen.getByTestId('textdoc-revisions-pane');
    expect(within(pane).getByText('Inserted')).toBeInTheDocument();
    fireEvent.click(screen.getByTestId('textdoc-accept-all'));
    expect(paper.querySelector('ins')).toBeNull();
    expect(paper.querySelector('.td-pagebreak')).not.toBeNull();
    expect(within(pane).getByText('No tracked changes.')).toBeInTheDocument();
  });

  it('shows the revisions the file has, rejects them all, and hides the markup on request', async () => {
    open.mockResolvedValue(
      opened({
        doc: doc([
          para(
            text('Kept '),
            text('added', [
              {
                type: 'insertion',
                attrs: { id: '1', author: 'Bob', date: '2026-01-01T00:00:00Z' },
              },
            ]),
            text(' gone', [
              { type: 'deletion', attrs: { id: '2', author: 'Bob', date: '2026-01-01T00:00:00Z' } },
            ]),
          ),
        ]),
        comments: [],
        trackChanges: true,
      }),
    );
    const paper = await mount();
    expect(screen.getByRole('button', { name: 'Track changes' })).toHaveAttribute(
      'aria-pressed',
      'true',
    );
    expect(paper.querySelector('ins.td-ins')?.textContent).toBe('added');
    expect(paper.querySelector('del.td-del')?.textContent).toBe(' gone');
    fireEvent.click(screen.getByTestId('textdoc-revisions-toggle'));
    const pane = screen.getByTestId('textdoc-revisions-pane');
    expect(within(pane).getByText('Inserted')).toBeInTheDocument();
    expect(within(pane).getByText('Deleted')).toBeInTheDocument();
    fireEvent.change(within(pane).getByRole('combobox', { name: 'Show changes' }), {
      target: { value: 'final' },
    });
    expect(document.querySelector('.td-sheet')?.classList.contains('td-markup-final')).toBe(true);
    fireEvent.click(screen.getByTestId('textdoc-reject-all'));
    expect(paper.querySelector('.ProseMirror')?.textContent).toBe('Kept  gone');
    // nothing but the body changed: the plain SaveDocx carries it
    await waitFor(() => expect(save).toHaveBeenCalled(), { timeout: 4000 });
    const json = (save.mock.calls.at(-1) as [string, string])[1];
    expect(inlines(json)).toEqual([{ type: 'text', text: 'Kept  gone' }]);
    expect(full).not.toHaveBeenCalled();
  });
});

describe('notes', () => {
  it('inserts a footnote with its text area, and writes the reference and the note', async () => {
    open.mockResolvedValue(opened({ comments: [], doc: doc([para(text('Body'))]) }));
    const paper = await mount();
    fireEvent.click(screen.getByRole('button', { name: 'Insert a footnote' }));
    expect(paper.querySelector('.td-footnote-ref')).not.toBeNull();
    const area = await screen.findByTestId('textdoc-notes-footnote');
    await waitFor(() => expect(area.querySelector('.ProseMirror')).not.toBeNull());
    const input = await savedInput();
    const ref = inlines(input.doc).find((n) => n.type === 'footnote_ref');
    expect(input.notes?.footnotes.map((n) => n.id)).toEqual([ref?.attrs?.id]);
  });

  it('shows the notes of the file and leaves a locked one alone', async () => {
    open.mockResolvedValue(
      opened({
        comments: [],
        doc: doc([
          para(
            text('A'),
            { type: 'footnote_ref', attrs: { id: '1' } },
            { type: 'footnote_ref', attrs: { id: '2' } },
          ),
        ]),
        notes: {
          footnotes: [
            { id: '1', doc: doc([para(text('First note'))]) },
            { id: '2', locked: true },
          ],
          endnotes: [],
        },
      }),
    );
    await mount();
    const area = await screen.findByTestId('textdoc-notes-footnote');
    await waitFor(() => expect(area.textContent).toContain('First note'));
    expect(area.textContent).toContain('content the editor cannot change');
    expect(full).not.toHaveBeenCalled();
  });
});
