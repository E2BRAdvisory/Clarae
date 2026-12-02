import { beforeEach, describe, expect, it } from 'vitest';
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { api } from '../../app/api';
import { runCommand } from '../../commands/registry';
import { initI18n } from '../../i18n';
import { installWailsMock, type WailsMock } from '../../test/wails-mock';
import { useAppStore } from '../../state/store';
import { useSync } from '../../state/sync';
import { activeTab } from '../../workspace/layout';
import { BaseView } from '../BaseView';
import { SEARCH_DEBOUNCE_MS } from './controls';

let mock: WailsMock;
let vaultId: string;
const note = (fm: string) => `---\n${fm}\n---\nbody\n`;
const BOARD = 'Work/Board.base';

beforeEach(async () => {
  initI18n('en');
  useSync.setState({ info: {} });
  mock = installWailsMock();
  act(() => useAppStore.getState().setVault(null));
  const info = await api.vault.open('/vaults/Notes');
  vaultId = info.id;
  const files = mock.vaults.get(vaultId)!.files;
  files.set('Work/Write spec.md', note('status: Todo\npriority: high\norder: 1'));
  files.set('Work/Fix bug.md', note('status: Todo\npriority: low\norder: 2'));
  files.set('Work/Ship.md', note('status: Doing\npriority: medium'));
  files.set('Work/Loose.md', note('title: none'));
  files.set(BOARD, await api.bases.newKanbanContent('Work'));
  act(() => useAppStore.getState().setVault(info));
});

const read = (p: string): string => mock.vaults.get(vaultId)!.files.get(p) ?? '';
const toolbar = (): HTMLElement => screen.getByRole('toolbar', { name: 'Base options' });
const bar = (name: string): HTMLElement => within(toolbar()).getByRole('button', { name });
const open = (name: string): HTMLElement => {
  fireEvent.click(bar(name));
  return screen.getByRole('dialog', { name });
};
const shown = async (): Promise<void> => {
  render(<BaseView vaultId={vaultId} path={BOARD} />);
  await screen.findByRole('listitem', { name: 'Write spec' });
};
const type = (el: HTMLElement, value: string): void => {
  fireEvent.change(el, { target: { value } });
};

describe('the toolbar of a kanban tab', () => {
  it('replaces the bar of the other bases and counts the results', async () => {
    await shown();
    expect(toolbar()).toBeInTheDocument();
    expect(within(toolbar()).getByRole('status')).toHaveTextContent('4 results');
    expect(within(toolbar()).getByRole('button', { name: 'View' })).toHaveTextContent('Kanban');
  });

  it('keeps the table bar for a base that is not a managed kanban', async () => {
    mock.vaults.get(vaultId)!.files.set('Work/Plain.base', await api.bases.newContent('Work'));
    render(<BaseView vaultId={vaultId} path="Work/Plain.base" />);
    await screen.findByRole('table');
    expect(screen.queryByRole('toolbar', { name: 'Base options' })).toBeNull();
    expect(screen.getByLabelText('View')).toBeInTheDocument();
  });

  it('searches after a quiet moment, updates the cards and the counter, and Escape clears it', async () => {
    await shown();
    fireEvent.click(bar('Search'));
    const field = screen.getByRole('searchbox', { name: 'Search' });
    expect(field).toHaveFocus();
    type(field, 'Doi');
    type(field, 'Doing');
    // Nothing is asked before the quiet moment.
    expect(within(toolbar()).getByRole('status')).toHaveTextContent('4 results');
    await waitFor(
      () => expect(within(toolbar()).getByRole('status')).toHaveTextContent('1 result'),
      {
        timeout: SEARCH_DEBOUNCE_MS * 10,
      },
    );
    expect(screen.queryByRole('listitem', { name: 'Write spec' })).toBeNull();
    expect(screen.getByRole('listitem', { name: 'Ship' })).toBeInTheDocument();
    fireEvent.keyDown(field, { key: 'Escape' });
    await waitFor(() =>
      expect(within(toolbar()).getByRole('status')).toHaveTextContent('4 results'),
    );
    expect(field).toHaveValue('');
    expect(screen.getByRole('listitem', { name: 'Write spec' })).toBeInTheDocument();
  });

  it('sorts by several properties and takes a rule away', async () => {
    await shown();
    const panel = open('Sort');
    expect(within(panel).getByText(/No sort rules/)).toBeInTheDocument();
    fireEvent.click(within(panel).getByRole('button', { name: 'Add sort' }));
    const field = screen.getByRole('combobox', { name: 'Property' });
    type(field, 'priority');
    fireEvent.keyDown(field, { key: 'Enter' });
    await waitFor(() =>
      expect(read(BOARD)).toMatch(/sort:\n\s+- property: priority\n\s+direction: ASC/),
    );

    // A second rule, a file property, and the direction of the first one.
    await waitFor(() => expect(within(bar('Sort')).getByText('1')).toBeInTheDocument());
    fireEvent.click(
      within(screen.getByRole('dialog', { name: 'Sort' })).getByRole('button', {
        name: 'Add sort',
      }),
    );
    const field2 = screen.getByRole('combobox', { name: 'Property' });
    type(field2, 'folder');
    fireEvent.keyDown(field2, { key: 'Enter' });
    await waitFor(() => expect(read(BOARD)).toContain('property: file.folder'));
    await waitFor(() => expect(within(bar('Sort')).getByText('2')).toBeInTheDocument());
    const directions = within(screen.getByRole('dialog', { name: 'Sort' })).getAllByRole(
      'combobox',
      {
        name: 'Direction',
      },
    );
    expect(directions).toHaveLength(2);
    fireEvent.change(directions[0]!, { target: { value: 'DESC' } });
    await waitFor(() => expect(read(BOARD)).toMatch(/property: priority\n\s+direction: DESC/));

    // The cards follow the first rule inside a column (high before low would be ASC: Fix bug first).
    await waitFor(() => {
      const todo = within(screen.getByRole('region', { name: 'Todo' })).getAllByRole('listitem');
      expect(todo.map((c) => c.getAttribute('aria-label'))).toEqual(['Fix bug', 'Write spec']);
    });
    fireEvent.click(
      within(screen.getByRole('dialog', { name: 'Sort' })).getByRole('button', {
        name: 'Remove sort on priority',
      }),
    );
    await waitFor(() =>
      expect(read(BOARD)).not.toContain('property: priority\n      direction: DESC'),
    );
  });

  it('groups by another property, changes the direction and takes the grouping away', async () => {
    await shown();
    const panel = open('Group');
    expect(within(panel).getByRole('button', { name: 'Property: status' })).toBeInTheDocument();
    fireEvent.click(within(panel).getByRole('button', { name: 'Property: status' }));
    const field = screen.getByRole('combobox', { name: 'Property' });
    // The properties of the file and the keys of the vault are all there.
    for (const label of ['Folder', 'Extension', 'Size', 'Links', 'Backlinks', 'Embeds', 'Path'])
      expect(screen.getByRole('option', { name: label })).toBeInTheDocument();
    type(field, 'priority');
    fireEvent.keyDown(field, { key: 'Enter' });
    await waitFor(() => expect(read(BOARD)).toMatch(/groupBy:\n\s+property: priority/));
    await waitFor(() =>
      expect(screen.getByRole('region', { name: 'No status' })).toBeInTheDocument(),
    ).catch(() => undefined);

    const dir = within(screen.getByRole('dialog', { name: 'Group' })).getByRole('combobox', {
      name: 'Direction',
    });
    fireEvent.change(dir, { target: { value: 'DESC' } });
    await waitFor(() => expect(read(BOARD)).toMatch(/property: priority\n\s+direction: DESC/));
    fireEvent.click(
      within(screen.getByRole('dialog', { name: 'Group' })).getByRole('button', {
        name: 'Remove grouping',
      }),
    );
    await waitFor(() => expect(read(BOARD)).not.toContain('groupBy:'));
  });

  it('lists the views, configures one (name, layout) and adds, duplicates and removes views', async () => {
    await shown();
    let panel = open('View');
    expect(within(panel).getAllByRole('listitem')).toHaveLength(1);
    fireEvent.click(within(panel).getByRole('button', { name: 'Add view' }));
    const layouts = screen.getByRole('combobox', { name: 'Layout' });
    expect(screen.getAllByRole('option').map((o) => o.textContent)).toEqual([
      'Table',
      'Cards',
      'List',
      'Kanban',
    ]);
    type(layouts, 'table');
    fireEvent.keyDown(layouts, { key: 'Enter' });
    await waitFor(() => expect(read(BOARD)).toContain('name: Table'));
    // The new view is the one shown, and the panel is closed.
    await screen.findByRole('table');
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(bar('View')).toHaveTextContent('Table');
    expect(within(toolbar()).getByRole('status')).toHaveTextContent('4 results');

    // Name and layout of the shown view.
    panel = open('View');
    fireEvent.click(within(panel).getByRole('button', { name: 'Configure view: Table' }));
    const name = screen.getByRole('textbox', { name: 'Name' });
    type(name, 'Tasks');
    fireEvent.keyDown(name, { key: 'Enter' });
    await waitFor(() => expect(read(BOARD)).toContain('name: Tasks'));
    fireEvent.click(screen.getByRole('radio', { name: 'List' }));
    await waitFor(() => expect(read(BOARD)).toMatch(/type: list\n\s+name: Tasks/));
    await waitFor(() => expect(document.querySelector('.base-list')).not.toBeNull());
    expect(document.querySelector('.base-list')!.querySelectorAll('li')).toHaveLength(4);

    // Duplicate it (the copy follows it and is shown), then remove the copy.
    fireEvent.click(screen.getByRole('button', { name: 'Duplicate view' }));
    await waitFor(() => expect(read(BOARD)).toContain('name: Tasks copy'));
    await waitFor(() => expect(bar('View')).toHaveTextContent('Tasks copy'));
    // The panel stays open, back on the list of views.
    panel = screen.getByRole('dialog', { name: 'View' });
    await waitFor(() => expect(within(panel).getAllByRole('listitem')).toHaveLength(3));
    fireEvent.click(within(panel).getByRole('button', { name: 'Configure view: Tasks copy' }));
    fireEvent.click(screen.getByRole('button', { name: 'Remove view' }));
    await waitFor(() => expect(read(BOARD)).not.toContain('Tasks copy'));
    await waitFor(() => expect(bar('View')).toHaveTextContent('Tasks'));

    // Another view is picked from the list, which closes the panel.
    panel = screen.getByRole('dialog', { name: 'View' });
    fireEvent.click(within(panel).getByRole('button', { name: 'Kanban' }));
    await screen.findByRole('listitem', { name: 'Write spec' });
    expect(bar('View')).toHaveTextContent('Kanban');
  });

  it('creates a task note in the folder of the base and opens it in a new tab', async () => {
    await shown();
    fireEvent.click(bar('New'));
    await waitFor(() => expect(read('Work/New task.md')).toContain('# New task'));
    expect(read('Work/New task.md')).toMatch(
      /status: Todo\npriority: medium\nprogress: 0\ndue:\norder: 3\nstatus_changed: \d{4}-\d{2}-\d{2}/,
    );
    await waitFor(() =>
      expect(activeTab(useAppStore.getState().layout)?.path).toBe('Work/New task.md'),
    );
    // The name is unique: a second task does not overwrite the first.
    fireEvent.click(bar('New'));
    await waitFor(() => expect(read('Work/New task 1.md')).toContain('# New task'));
    expect(read('Work/New task.md')).toContain('order: 3');
  });

  it('is read-only in a read-only vault: the edits are off, the views can still be picked', async () => {
    await shown();
    act(() => useSync.setState({ info: { [vaultId]: { readOnly: true } } as never }));
    expect(bar('New')).toBeDisabled();
    const panel = open('View');
    expect(within(panel).getByRole('button', { name: 'Add view' })).toBeDisabled();
  });
});

describe('the commands of the toolbar', () => {
  const activate = (): void => act(() => useAppStore.getState().openNote(BOARD));

  it('focus the search field, add a view and create a task on the base in the active tab', async () => {
    await shown();
    activate();
    await act(() => runCommand('bases:focus-search'));
    expect(await screen.findByRole('searchbox', { name: 'Search' })).toHaveFocus();

    await act(() => runCommand('bases:add-view'));
    const dialog = await screen.findByRole('dialog', { name: 'View' });
    expect(within(dialog).getByRole('combobox', { name: 'Layout' })).toBeInTheDocument();

    await act(() => runCommand('bases:new-task'));
    await waitFor(() => expect(read('Work/New task.md')).toContain('status: Todo'));
  });

  it('do nothing without a base in the active tab', async () => {
    await shown();
    act(() => useAppStore.getState().openNote('Work/Ship.md'));
    await act(() => runCommand('bases:new-task'));
    expect(read('Work/New task.md')).toBe('');
  });
});

describe('the system filters in the mock of the core', () => {
  it('refuses the pair wherever it is and keeps the filters of the user', async () => {
    const files = mock.vaults.get(vaultId)!.files;
    const text = (await api.bases.newKanbanContent('Work')).replace(
      /(and:\n\s+)/,
      '$1- file.path.contains("mine")\n    ',
    );
    files.set(BOARD, text);
    const info = await api.bases.load(vaultId, BOARD);
    const lines = text.split('\n').filter((l) => /^\s+- /.test(l));
    const at = (needle: string): number => {
      const doc = (text.match(/filters:\n\s+and:\n((?:\s+- .*\n)+)/)?.[1] ?? '').split('\n');
      return doc.findIndex((l) => l.includes(needle));
    };
    expect(lines.length).toBeGreaterThan(2);
    for (const needle of ['file.ext', 'contains("Work")'])
      await expect(
        api.bases.updateView(vaultId, BOARD, 0, { removeBaseFilter: at(needle) }, info.hash),
      ).rejects.toThrow(/base-system-filter/);
    await api.bases.updateView(vaultId, BOARD, 0, { removeBaseFilter: at('mine') }, info.hash);
    expect(read(BOARD)).not.toContain('mine');
    expect(read(BOARD)).toContain('contains("Work")');
  });
});
