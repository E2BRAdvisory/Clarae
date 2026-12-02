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
    expect(within(card('Fix bug')).getByText('Due: 2020-01-01')).toBeInTheDocument();
  });

  it('titles a card with the H1 of the note and shows no body', async () => {
    mock.vaults
      .get(vaultId)!
      .files.set('Work/Ship.md', '---\nstatus: Doing\n---\n# Ship it!\nsecret body text\n');
    render(<BaseView vaultId={vaultId} path="Work/Board.base" />);
    await screen.findByRole('listitem', { name: 'Ship it!' });
    expect(screen.queryByText(/secret body text/)).toBeNull();
    expect(screen.queryByText('body')).toBeNull();
  });

  it('says that the manual order is off when sort rules are active, and keeps the sorted order', async () => {
    const files = mock.vaults.get(vaultId)!.files;
    files.set(
      'Work/Board.base',
      files
        .get('Work/Board.base')!
        .replace(
          '    name: Kanban\n',
          '    name: Kanban\n    sort:\n      - property: priority\n        direction: ASC\n',
        ),
    );
    render(<BaseView vaultId={vaultId} path="Work/Board.base" />);
    await screen.findByRole('listitem', { name: 'Write spec' });
    expect(screen.getByRole('note')).toHaveTextContent(/Sort rules are active/);
    // Write spec has order 1 and Fix bug 2, but the sort rule (priority) wins.
    expect(
      within(lane('Todo'))
        .getAllByRole('listitem')
        .map((c) => c.getAttribute('aria-label')),
    ).toEqual(['Fix bug', 'Write spec']);
  });

  describe('the progress slider', () => {
    const slider = (name: string): HTMLInputElement =>
      within(card(name)).getByRole<HTMLInputElement>('slider');

    it('steps by 5 and reads as a percentage', async () => {
      mock.vaults.get(vaultId)!.files.set('Work/Ship.md', note('status: Doing\nprogress: 40'));
      render(<BaseView vaultId={vaultId} path="Work/Board.base" />);
      await screen.findByRole('listitem', { name: 'Ship' });
      const s = slider('Ship');
      expect(s).toHaveAttribute('step', '5');
      expect(s).toHaveAccessibleName(/Ship/);
      expect(s).toHaveAttribute('aria-valuetext', '40%');
      expect(s.value).toBe('40');
    });

    it('writes the progress on release, not while it moves', async () => {
      render(<BaseView vaultId={vaultId} path="Work/Board.base" />);
      await screen.findByRole('listitem', { name: 'Ship' });
      const s = slider('Ship');
      fireEvent.pointerDown(s);
      fireEvent.change(s, { target: { value: '30' } });
      fireEvent.change(s, { target: { value: '65' } });
      expect(read('Work/Ship.md')).not.toContain('progress');
      fireEvent.pointerUp(s);
      await waitFor(() => expect(read('Work/Ship.md')).toContain('progress: 65'));
    });

    it('writes after a quiet moment when moved by the keys', async () => {
      render(<BaseView vaultId={vaultId} path="Work/Board.base" />);
      await screen.findByRole('listitem', { name: 'Ship' });
      fireEvent.change(slider('Ship'), { target: { value: '5' } });
      fireEvent.change(slider('Ship'), { target: { value: '10' } });
      await waitFor(() => expect(read('Work/Ship.md')).toContain('progress: 10'));
    });

    it('does not start a drag or a keyboard move of the card, nor open the note', async () => {
      const open = vi.spyOn(useAppStore.getState(), 'openNote');
      render(<BaseView vaultId={vaultId} path="Work/Board.base" />);
      await screen.findByRole('listitem', { name: 'Fix bug' });
      const s = slider('Fix bug');
      expect(card('Fix bug')).toHaveAttribute('draggable', 'true');
      fireEvent.pointerDown(s);
      expect(card('Fix bug')).toHaveAttribute('draggable', 'false');
      fireEvent.pointerUp(s);
      expect(card('Fix bug')).toHaveAttribute('draggable', 'true');
      fireEvent.keyDown(s, { key: 'ArrowRight', altKey: true });
      fireEvent.click(s);
      await new Promise((r) => setTimeout(r, 50));
      expect(read('Work/Fix bug.md')).toContain('status: Todo');
      expect(open).not.toHaveBeenCalled();
    });

    it('puts the stored value back when the write fails', async () => {
      render(<BaseView vaultId={vaultId} path="Work/Board.base" />);
      await screen.findByRole('listitem', { name: 'Ship' });
      const spy = vi.spyOn(api.bases, 'updateProperties').mockRejectedValue(new Error('stale'));
      try {
        const s = slider('Ship');
        fireEvent.pointerDown(s);
        fireEvent.change(s, { target: { value: '70' } });
        fireEvent.pointerUp(s);
        await waitFor(() => expect(spy).toHaveBeenCalled());
        await waitFor(() => expect(slider('Ship').value).toBe('0'));
      } finally {
        spy.mockRestore();
      }
    });

    it('shows the pill of the estimate', async () => {
      mock.vaults.get(vaultId)!.files.set('Work/Ship.md', note('status: Doing\nprogress: 100'));
      render(<BaseView vaultId={vaultId} path="Work/Board.base" />);
      await screen.findByRole('listitem', { name: 'Ship' });
      expect(within(card('Ship')).getByText('Done')).toBeInTheDocument();
    });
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
