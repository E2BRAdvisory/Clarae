import { beforeEach, describe, expect, it, vi } from 'vitest';
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { api } from '../app/api';
import { initI18n } from '../i18n';
import { installWailsMock, type WailsMock } from '../test/wails-mock';
import { useAppStore } from '../state/store';
import { useSync } from '../state/sync';
import { BaseView } from './BaseView';

// The CodeMirror editor has its own tests (editor/source): here a text field stands for it and shows
// what the base hands it.
vi.mock('../editor/source/YamlEditor', () => ({
  YamlEditor: (p: {
    doc: string;
    locked: unknown;
    readOnly: boolean;
    label: string;
    onChange: (text: () => string) => void;
    onSave: () => void;
  }) => (
    <div>
      <textarea
        aria-label={p.label}
        defaultValue={p.doc}
        readOnly={p.readOnly}
        onChange={(e) => {
          const v = e.target.value;
          p.onChange(() => v);
        }}
      />
      <output data-testid="locked">{JSON.stringify(p.locked)}</output>
    </div>
  ),
}));

let mock: WailsMock;
let vaultId: string;
const note = (fm: string) => `---\n${fm}\n---\nbody\n`;
const BOARD = 'Work/Board.base';
const PLAIN = 'Work/Plain.base';

beforeEach(async () => {
  initI18n('en');
  useSync.setState({ info: {} });
  mock = installWailsMock();
  act(() => useAppStore.getState().setVault(null));
  const info = await api.vault.open('/vaults/Notes');
  vaultId = info.id;
  const files = mock.vaults.get(vaultId)!.files;
  files.set('Work/Write spec.md', note('status: Todo'));
  files.set(BOARD, await api.bases.newKanbanContent('Work'));
  files.set(PLAIN, await api.bases.newContent('Work'));
  act(() => useAppStore.getState().setVault(info));
});

const read = (p: string): string => mock.vaults.get(vaultId)!.files.get(p) ?? '';
const openYaml = async (path = BOARD): Promise<HTMLTextAreaElement> => {
  render(<BaseView vaultId={vaultId} path={path} />);
  if (path === BOARD) await screen.findByRole('toolbar', { name: 'Base options' });
  fireEvent.click(await screen.findByRole('button', { name: 'Edit YAML' }));
  return screen.findByRole<HTMLTextAreaElement>('textbox', { name: 'Base YAML' });
};
const edit = (field: HTMLElement, value: string): void => {
  fireEvent.change(field, { target: { value } });
};

describe('the YAML editor of a base', () => {
  it('opens on the text of the file with the lines the core locks', async () => {
    const field = await openYaml();
    expect(field.value).toBe(read(BOARD));
    const info = await api.bases.load(vaultId, BOARD);
    expect(info.protectedLines.length).toBeGreaterThan(0);
    expect(JSON.parse(screen.getByTestId('locked').textContent ?? '[]')).toEqual(
      info.protectedLines,
    );
    expect(screen.getByText(/highlighted lines are managed by the app/)).toBeInTheDocument();
  });

  it('writes the text with WriteSource, guarded by the hash it was opened on, and closes', async () => {
    const spy = vi.spyOn(api.bases, 'writeSource');
    const field = await openYaml();
    const hash = (await api.bases.load(vaultId, BOARD)).hash;
    const text = read(BOARD).replace('name: Kanban', 'name: Roadmap');
    edit(field, text);
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(read(BOARD)).toBe(text));
    expect(spy).toHaveBeenCalledWith(vaultId, BOARD, text, hash);
    await waitFor(() => expect(screen.queryByRole('textbox', { name: 'Base YAML' })).toBeNull());
    spy.mockRestore();
  });

  it('says so when the core restored the system filters, and shows the file as written', async () => {
    const field = await openYaml();
    edit(field, 'views:\n  - type: kanban\n    name: Kanban\n');
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    const status = await screen.findByText(/System filters restored/);
    expect(status).toHaveAttribute('role', 'status');
    // The file has them back, and the editor stays open on that text.
    expect(read(BOARD)).toContain('kind: kanban');
    expect(read(BOARD)).toContain("file.ext == 'md'");
    const again = await screen.findByRole<HTMLTextAreaElement>('textbox', { name: 'Base YAML' });
    await waitFor(() => expect(again.value).toBe(read(BOARD)));
    // The message goes away with the next edit.
    edit(again, again.value + '# note\n');
    await waitFor(() => expect(screen.queryByText(/System filters restored/)).toBeNull());
  });

  it('shows a refusal in the editor, not in a dialog, and can read the file again', async () => {
    const field = await openYaml();
    edit(field, read(BOARD) + '# mine\n');
    // The file changes elsewhere meanwhile.
    mock.vaults.get(vaultId)!.files.set(BOARD, read(BOARD) + '# theirs\n');
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('changed on disk');
    expect(read(BOARD)).toContain('# theirs');
    fireEvent.click(screen.getByRole('button', { name: 'Reload from file' }));
    await waitFor(() =>
      expect(
        screen.getByRole<HTMLTextAreaElement>('textbox', { name: 'Base YAML' }).value,
      ).toContain('# theirs'),
    );
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('serves a base that is not a managed kanban: nothing locked, written as it is', async () => {
    const field = await openYaml(PLAIN);
    expect(JSON.parse(screen.getByTestId('locked').textContent ?? 'null')).toEqual([]);
    expect(screen.queryByText(/highlighted lines/)).toBeNull();
    const text = read(PLAIN) + '# free text\n';
    edit(field, text);
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(read(PLAIN)).toBe(text));
    expect(screen.queryByText(/System filters restored/)).toBeNull();
  });

  it('leaves without writing on Cancel', async () => {
    const before = read(BOARD);
    const field = await openYaml();
    edit(field, 'nothing');
    const view = screen
      .getByRole('textbox', { name: 'Base YAML' })
      .closest('.base-yaml') as HTMLElement;
    fireEvent.click(within(view).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(screen.queryByRole('textbox', { name: 'Base YAML' })).toBeNull());
    expect(read(BOARD)).toBe(before);
  });

  it('cannot save in a vault that is read only', async () => {
    useSync.setState({ info: { [vaultId]: { readOnly: true } } as never });
    await openYaml();
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
  });
});
