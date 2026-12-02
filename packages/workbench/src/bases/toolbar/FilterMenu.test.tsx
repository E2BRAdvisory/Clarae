import { beforeEach, describe, expect, it, vi } from 'vitest';
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { api } from '../../app/api';
import { initI18n } from '../../i18n';
import { installWailsMock, type WailsMock } from '../../test/wails-mock';
import { useAppStore } from '../../state/store';
import { useSync } from '../../state/sync';
import { BaseView } from '../BaseView';

let mock: WailsMock;
let vaultId: string;
const note = (fm: string) => `---\n${fm}\n---\nbody\n`;
const BOARD = 'Work/Board.base';
const SLOW = { timeout: 4000 };

async function setup(extra = ''): Promise<void> {
  initI18n('en');
  useSync.setState({ info: {} });
  mock = installWailsMock();
  act(() => useAppStore.getState().setVault(null));
  const info = await api.vault.open('/vaults/Notes');
  vaultId = info.id;
  const files = mock.vaults.get(vaultId)!.files;
  files.set('Work/Write spec.md', note('status: Todo\npriority: high\norder: 1\neffort: 3'));
  files.set('Work/Fix bug.md', note('status: Todo\npriority: low\norder: 2\neffort: 5'));
  files.set('Work/Ship.md', note('status: Doing\npriority: medium'));
  files.set('Work/Loose.md', note('title: none'));
  files.set(BOARD, (await api.bases.newKanbanContent('Work')) + extra);
  act(() => useAppStore.getState().setVault(info));
}

beforeEach(() => setup());

const read = (p: string): string => mock.vaults.get(vaultId)!.files.get(p) ?? '';
const toolbar = (): HTMLElement => screen.getByRole('toolbar', { name: 'Base options' });
const count = (): HTMLElement => within(toolbar()).getByRole('status');
const shown = async (): Promise<void> => {
  render(<BaseView vaultId={vaultId} path={BOARD} />);
  await screen.findByRole('listitem', { name: 'Write spec' });
};
const openFilter = (): HTMLElement => {
  fireEvent.click(within(toolbar()).getByRole('button', { name: 'Filter' }));
  return screen.getByRole('dialog', { name: 'Filter' });
};
const section = (panel: HTMLElement, name: string): Promise<HTMLElement> =>
  within(panel).findByRole('region', { name });
const addRow = (sec: HTMLElement, prop: string, value: string): void => {
  fireEvent.click(within(sec).getAllByRole('button', { name: 'Add filter' }).at(-1)!);
  fireEvent.change(within(sec).getAllByRole('combobox', { name: 'Property' }).at(-1)!, {
    target: { value: prop },
  });
  fireEvent.change(within(sec).getAllByLabelText('Value').at(-1)!, { target: { value } });
};

describe('the Filter panel', () => {
  it('shows the system filters locked, in the section of all the views', async () => {
    await shown();
    const panel = openFilter();
    const all = await screen.findByRole('region', { name: 'All views' });
    const locked = within(all).getByRole('list', { name: 'System filters' });
    const rows = within(locked).getAllByRole('listitem');
    expect(rows).toHaveLength(2);
    expect(rows[0]).toHaveTextContent("file.ext == 'md'");
    expect(rows[1]).toHaveTextContent('file.path.contains("Work")');
    for (const r of rows) {
      expect(r).toHaveAttribute('aria-disabled', 'true');
      expect(r).toHaveAttribute('title', expect.stringContaining('cannot be changed'));
      // Nothing in a locked row edits or removes it.
      expect(within(r).queryByRole('button')).toBeNull();
      expect(within(r).queryByRole('textbox')).toBeNull();
    }
    expect(await section(panel, 'This view')).toBeInTheDocument();
  });

  it('adds a condition to the view after a quiet moment, and the results follow', async () => {
    await shown();
    expect(count()).toHaveTextContent('4 results');
    const sec = await section(openFilter(), 'This view');
    addRow(sec, 'status', 'Todo');
    // Nothing is written while the value is being typed.
    expect(read(BOARD)).not.toMatch(/status ==/);
    await waitFor(() => expect(read(BOARD)).toMatch(/status == ["']Todo["']/), SLOW);
    await waitFor(() => expect(count()).toHaveTextContent('2 results'), SLOW);
    expect(screen.queryByRole('listitem', { name: 'Ship' })).toBeNull();
    // The system filters are where they were.
    expect(read(BOARD)).toMatch(
      /and:\n\s+- file\.ext == 'md'\n\s+- file\.path\.contains\("Work"\)/,
    );
    expect(within(toolbar()).getByRole('button', { name: 'Filter' })).toHaveTextContent('1');
  });

  it('writes a value at once on Enter, and nothing for a row without a value', async () => {
    await shown();
    const sec = await section(openFilter(), 'This view');
    fireEvent.click(within(sec).getByRole('button', { name: 'Add filter' }));
    const value = within(sec).getByLabelText('Value');
    expect(value).toHaveAttribute('placeholder', 'No value');
    fireEvent.change(within(sec).getByRole('combobox', { name: 'Property' }), {
      target: { value: 'status' },
    });
    // No value yet: nothing to write.
    await act(() => new Promise((r) => setTimeout(r, 700)));
    expect(read(BOARD)).toBe(await api.bases.newKanbanContent('Work'));
    fireEvent.change(value, { target: { value: 'Doing' } });
    fireEvent.keyDown(value, { key: 'Enter' });
    await waitFor(() => expect(read(BOARD)).toMatch(/status == ["']Doing["']/));
  });

  it('adds a condition to all the views, behind the system filters', async () => {
    await shown();
    const all = await section(openFilter(), 'All views');
    addRow(all, 'status', 'Doing');
    await waitFor(
      () =>
        expect(read(BOARD)).toMatch(
          /filters:\n\s+and:\n\s+- file\.ext == 'md'\n\s+- file\.path\.contains\("Work"\)\n\s+- status == ["']Doing["']/,
        ),
      SLOW,
    );
    await waitFor(() => expect(count()).toHaveTextContent('1 result'), SLOW);
    expect(read(BOARD)).toContain('clarae:');
  });

  it('removes a condition with its X', async () => {
    await shown();
    const sec = await section(openFilter(), 'This view');
    addRow(sec, 'status', 'Todo');
    await waitFor(() => expect(read(BOARD)).toMatch(/status ==/), SLOW);
    await waitFor(() => expect(count()).toHaveTextContent('2 results'), SLOW);
    fireEvent.click(within(sec).getByRole('button', { name: 'Remove filter' }));
    await waitFor(() => expect(read(BOARD)).not.toMatch(/status ==/), SLOW);
    await waitFor(() => expect(count()).toHaveTextContent('4 results'), SLOW);
  });

  it('nests groups with their own conjunction', async () => {
    await shown();
    const sec = await section(openFilter(), 'This view');
    fireEvent.click(within(sec).getByRole('button', { name: 'Add filter group' }));
    const groups = within(sec).getAllByRole('group', { name: 'Filter group' });
    expect(groups).toHaveLength(2);
    const inner = groups[1]!;
    fireEvent.change(within(inner).getByRole('combobox', { name: 'Match' }), {
      target: { value: 'or' },
    });
    addRow(inner, 'status', 'Todo');
    await waitFor(() => expect(read(BOARD)).toMatch(/or:\n\s+- status == ["']Todo["']/), SLOW);
    // The group takes its own X away.
    fireEvent.click(within(inner).getByRole('button', { name: 'Remove group' }));
    await waitFor(() => expect(read(BOARD)).not.toMatch(/or:/), SLOW);
  });

  it('chooses the operators by the kind of the property', async () => {
    await shown();
    const sec = await section(openFilter(), 'This view');
    fireEvent.click(within(sec).getByRole('button', { name: 'Add filter' }));
    const prop = within(sec).getByRole('combobox', { name: 'Property' });
    const ops = (): string[] =>
      within(within(sec).getByRole('combobox', { name: 'Operator' }))
        .getAllByRole('option')
        .map((o) => o.textContent ?? '');
    expect(ops()).toContain('starts with');
    expect(ops()).not.toContain('is greater than');
    fireEvent.change(prop, { target: { value: 'file.size' } });
    expect(ops()).toContain('is greater than');
    expect(ops()).not.toContain('starts with');
    fireEvent.change(prop, { target: { value: 'file' } });
    expect(ops()).toEqual(
      expect.arrayContaining(['links to', 'is in folder', 'has tag', 'has property']),
    );
    // "Is empty" takes no value.
    fireEvent.change(prop, { target: { value: 'file.name' } });
    fireEvent.change(within(sec).getByRole('combobox', { name: 'Operator' }), {
      target: { value: 'isEmpty' },
    });
    expect(within(sec).queryByLabelText('Value')).toBeNull();
  });

  it('writes a file condition as a function of the file', async () => {
    await shown();
    const sec = await section(openFilter(), 'This view');
    addRow(sec, 'file', 'Other');
    fireEvent.change(within(sec).getByRole('combobox', { name: 'Operator' }), {
      target: { value: 'inFolder' },
    });
    await waitFor(() => expect(read(BOARD)).toMatch(/file\.inFolder\("Other"\)/), SLOW);
    await waitFor(() => expect(count()).toHaveTextContent('0 results'), SLOW);
  });

  it('keeps an expression it does not know as code, byte for byte', async () => {
    const odd = 'file.mtime >   now() - "7d"';
    const files = mock.vaults.get(vaultId)!.files;
    files.set(
      BOARD,
      read(BOARD).replace(
        '    kanban:',
        `    filters:\n      and:\n        - '${odd}'\n    kanban:`,
      ),
    );
    await shown();
    const sec = await section(openFilter(), 'This view');
    const code = within(sec).getByRole('textbox', { name: 'Expression' });
    expect(code).toHaveValue(odd);
    // It does not turn into a condition, and adding a row keeps it untouched.
    fireEvent.click(within(sec).getByRole('button', { name: 'Edit as condition' }));
    expect(within(sec).getByRole('textbox', { name: 'Expression' })).toHaveValue(odd);
    addRow(sec, 'status', 'Todo');
    await waitFor(() => expect(read(BOARD)).toMatch(/status == ["']Todo["']/), SLOW);
    expect(read(BOARD)).toContain(odd);
  });

  it('shows a condition as its expression and reads it back', async () => {
    await shown();
    const sec = await section(openFilter(), 'This view');
    addRow(sec, 'status', 'Todo');
    fireEvent.click(within(sec).getByRole('button', { name: 'Edit as expression' }));
    const code = within(sec).getByRole('textbox', { name: 'Expression' });
    expect(code).toHaveValue('status == "Todo"');
    fireEvent.change(code, { target: { value: 'status == "Doing"' } });
    fireEvent.keyDown(code, { key: 'Enter' });
    await waitFor(() => expect(read(BOARD)).toMatch(/status == ["']Doing["']/), SLOW);
    fireEvent.click(within(sec).getByRole('button', { name: 'Edit as condition' }));
    expect(within(sec).getByLabelText('Value')).toHaveValue('Doing');
  });

  it('shows a refusal of the core without closing the panel, and the rows stay', async () => {
    await shown();
    const spy = vi
      .spyOn(api.bases, 'updateView')
      .mockRejectedValueOnce(new Error('base-system-filter: the system filters cannot be changed'));
    const sec = await section(openFilter(), 'This view');
    addRow(sec, 'status', 'Todo');
    fireEvent.keyDown(within(sec).getByLabelText('Value'), { key: 'Enter' });
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('The system filters of a kanban');
    expect(screen.getByRole('dialog', { name: 'Filter' })).toBeInTheDocument();
    expect(within(sec).getByLabelText('Value')).toHaveValue('Todo');
    spy.mockRestore();
  });

  it('writes what was typed when the panel closes before the quiet moment', async () => {
    await shown();
    const sec = await section(openFilter(), 'This view');
    addRow(sec, 'status', 'Doing');
    fireEvent.keyDown(window, { key: 'Escape' });
    await waitFor(() => expect(screen.queryByRole('dialog', { name: 'Filter' })).toBeNull());
    await waitFor(() => expect(read(BOARD)).toMatch(/status == ["']Doing["']/), SLOW);
  });

  it('follows a change of the file made from outside', async () => {
    await shown();
    const sec = await section(openFilter(), 'This view');
    expect(within(sec).queryByLabelText('Value')).toBeNull();
    await api.bases.updateView(
      vaultId,
      BOARD,
      0,
      { setFilters: 'priority == "high"' },
      (await api.bases.load(vaultId, BOARD)).hash,
    );
    await waitFor(() => expect(within(sec).getByLabelText('Value')).toHaveValue('high'), SLOW);
  });

  it('is read only in a vault that cannot be written', async () => {
    useSync.setState({ info: { [vaultId]: { readOnly: true } } as never });
    await shown();
    const panel = openFilter();
    const sec = await section(panel, 'This view');
    expect(within(sec).getByRole('button', { name: 'Add filter' })).toBeDisabled();
  });
});
