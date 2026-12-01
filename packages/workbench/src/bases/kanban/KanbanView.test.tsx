import { beforeEach, describe, expect, it, vi } from 'vitest';
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { api } from '../../app/api';
import { initI18n } from '../../i18n';
import { installWailsMock, type WailsMock } from '../../test/wails-mock';
import { useAppStore } from '../../state/store';
import { BaseView } from '../BaseView';

let mock: WailsMock;
let vaultId: string;
const note = (fm: string) => `---\n${fm}\n---\nbody\n`;

beforeEach(async () => {
  initI18n('en');
  mock = installWailsMock();
  act(() => useAppStore.getState().setVault(null));
  const info = await api.vault.open('/vaults/Notes');
  vaultId = info.id;
  const files = mock.vaults.get(vaultId)!.files;
  files.set('Work/Write spec.md', note('status: Todo\npriority: high\norder: 1\neffort: 3'));
  files.set('Work/Fix bug.md', note('status: Todo\norder: 2\ndue: 2020-01-01'));
  files.set('Work/Ship.md', note('status: Doing'));
  files.set('Work/Loose.md', note('title: none'));
  files.set(
    'Work/Board.base',
    (await api.bases.newKanbanContent('Work')) + '      meta:\n        - effort\n',
  );
  act(() => useAppStore.getState().setVault(info));
});

const lane = (name: string): HTMLElement => screen.getByRole('region', { name });
const card = (name: string): HTMLElement => screen.getByRole('listitem', { name });
const read = (p: string): string => mock.vaults.get(vaultId)!.files.get(p) ?? '';

describe('the kanban view', () => {
  it('shows a column per status, in the configured order, with the notes as cards', async () => {
    render(<BaseView vaultId={vaultId} path="Work/Board.base" />);
    await screen.findByRole('listitem', { name: 'Write spec' });
    const lanes = screen.getAllByRole('region').map((r) => r.getAttribute('aria-label'));
    expect(lanes).toEqual(['Todo', 'Doing', 'Done', 'No status']);
    expect(
      within(lane('Todo'))
        .getAllByRole('listitem')
        .map((c) => c.getAttribute('aria-label')),
    ).toEqual(['Write spec', 'Fix bug']);
    expect(within(card('Write spec')).getByText('effort: 3')).toBeInTheDocument();
    expect(within(card('Fix bug')).getByText(/Overdue by/)).toBeInTheDocument();
  });

  it('cycles the priority from the chevron without opening the note', async () => {
    const open = vi.spyOn(useAppStore.getState(), 'openNote');
    render(<BaseView vaultId={vaultId} path="Work/Board.base" />);
    await screen.findByRole('listitem', { name: 'Write spec' });
    fireEvent.click(within(card('Write spec')).getByRole('button', { name: /Priority: High/ }));
    await waitFor(() => expect(read('Work/Write spec.md')).toContain('priority: medium'));
    expect(open).not.toHaveBeenCalled();
  });

  it('opens the note in a new tab from the card', async () => {
    render(<BaseView vaultId={vaultId} path="Work/Board.base" />);
    fireEvent.click(await screen.findByRole('listitem', { name: 'Ship' }));
    await waitFor(() => expect(useAppStore.getState().layout).toMatchObject({}));
    const tabs = JSON.stringify(useAppStore.getState().layout);
    expect(tabs).toContain('Work/Ship.md');
  });

  it('moves a card to another column, writing the status and the date of the change', async () => {
    render(<BaseView vaultId={vaultId} path="Work/Board.base" />);
    await screen.findByRole('listitem', { name: 'Ship' });
    const data = new Map<string, string>();
    const dataTransfer = {
      get types() {
        return [...data.keys()];
      },
      setData: (k: string, v: string) => void data.set(k, v),
      getData: (k: string) => data.get(k) ?? '',
      dropEffect: 'none',
      effectAllowed: 'all',
    };
    fireEvent.dragStart(card('Ship'), { dataTransfer });
    const target = within(lane('Done')).getByRole('list');
    fireEvent.dragOver(target, { dataTransfer, clientY: 0 });
    fireEvent.drop(target, { dataTransfer, clientY: 0 });
    await waitFor(() => expect(read('Work/Ship.md')).toContain('status: Done'));
    expect(read('Work/Ship.md')).toMatch(/status_changed: \d{4}-\d{2}-\d{2}/);
    expect(read('Work/Ship.md')).toContain('order: 1');
  });

  it('moves a card to the next column with Alt+Right', async () => {
    render(<BaseView vaultId={vaultId} path="Work/Board.base" />);
    const c = await screen.findByRole('listitem', { name: 'Fix bug' });
    fireEvent.keyDown(c, { key: 'ArrowRight', altKey: true });
    await waitFor(() => expect(read('Work/Fix bug.md')).toContain('status: Doing'));
  });
});
