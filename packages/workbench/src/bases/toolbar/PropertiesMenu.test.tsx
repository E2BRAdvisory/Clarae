import { beforeEach, describe, expect, it } from 'vitest';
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
const TABLE = '  - type: table\n    name: Table\n    order:\n      - file.name\n';

beforeEach(async () => {
  initI18n('en');
  useSync.setState({ info: {} });
  mock = installWailsMock();
  act(() => useAppStore.getState().setVault(null));
  const info = await api.vault.open('/vaults/Notes');
  vaultId = info.id;
  const files = mock.vaults.get(vaultId)!.files;
  files.set('Work/Write spec.md', note('status: Todo\npriority: high\norder: 1\neffort: 3'));
  files.set('Work/Ship.md', note('status: Doing\npriority: medium\neffort: 5'));
  files.set(BOARD, (await api.bases.newKanbanContent('Work')) + TABLE);
  act(() => useAppStore.getState().setVault(info));
});

const read = (): string => mock.vaults.get(vaultId)!.files.get(BOARD) ?? '';
const toolbar = (): HTMLElement => screen.getByRole('toolbar', { name: 'Base options' });
const shown = async (): Promise<void> => {
  render(<BaseView vaultId={vaultId} path={BOARD} />);
  await screen.findByRole('listitem', { name: 'Write spec' });
};
const openProps = (): HTMLElement => {
  fireEvent.click(within(toolbar()).getByRole('button', { name: 'Properties' }));
  return screen.getByRole('dialog', { name: 'Properties' });
};
const box = (panel: HTMLElement, name: string): HTMLInputElement =>
  within(panel).getByRole<HTMLInputElement>('checkbox', { name });

describe('the Properties panel', () => {
  it('lists the properties, with the fixed fields of a card shown and locked', async () => {
    await shown();
    const panel = openProps();
    await waitFor(() =>
      expect(within(panel).getByRole('checkbox', { name: 'effort' })).toBeInTheDocument(),
    );
    for (const fixed of ['status', 'priority', 'File name']) {
      expect(box(panel, fixed)).toBeChecked();
      expect(box(panel, fixed)).toBeDisabled();
    }
    expect(box(panel, 'effort')).not.toBeChecked();
    expect(box(panel, 'effort')).toBeEnabled();
  });

  it('shows a property of a kanban as a chip of its card (kanban.meta) and hides it again', async () => {
    await shown();
    const panel = openProps();
    fireEvent.click(await within(panel).findByRole('checkbox', { name: 'effort' }));
    await waitFor(() => expect(read()).toMatch(/meta:\n\s+- effort/), SLOW);
    await waitFor(() => expect(box(openOrSame(), 'effort')).toBeChecked(), SLOW);
    // The card shows it.
    const card = screen.getByRole('listitem', { name: 'Write spec' });
    await waitFor(() => expect(within(card).getByText('effort: 3')).toBeInTheDocument(), SLOW);
    fireEvent.click(box(openOrSame(), 'effort'));
    await waitFor(() => expect(read()).not.toMatch(/- effort/), SLOW);
  });

  it('creates a frontmatter property for the view', async () => {
    await shown();
    const panel = openProps();
    const field = within(panel).getByRole('searchbox', { name: 'Search or create…' });
    fireEvent.change(field, { target: { value: 'two words' } });
    expect(within(panel).queryByRole('button', { name: /Create/ })).toBeNull();
    expect(within(panel).getByText(/letters, digits/)).toBeInTheDocument();
    fireEvent.change(field, { target: { value: 'risk' } });
    fireEvent.click(within(panel).getByRole('button', { name: 'Create “risk”' }));
    await waitFor(() => expect(read()).toMatch(/meta:\n\s+- risk/), SLOW);
    expect(field).toHaveValue('');
  });

  it('creates with Enter when nothing matches, and Enter on a match toggles it', async () => {
    await shown();
    const panel = openProps();
    const field = within(panel).getByRole('searchbox', { name: 'Search or create…' });
    fireEvent.change(field, { target: { value: 'budget' } });
    fireEvent.keyDown(field, { key: 'Enter' });
    await waitFor(() => expect(read()).toMatch(/- budget/), SLOW);
    fireEvent.change(field, { target: { value: 'effor' } });
    fireEvent.keyDown(field, { key: 'Enter' });
    await waitFor(() => expect(read()).toMatch(/- effort/), SLOW);
  });

  it('names a property for the view with its option step', async () => {
    await shown();
    const panel = openProps();
    fireEvent.click(await within(panel).findByRole('button', { name: 'Options of effort' }));
    const name = screen.getByRole('textbox', { name: 'Display name' });
    fireEvent.change(name, { target: { value: 'Effort points' } });
    fireEvent.keyDown(name, { key: 'Enter' });
    await waitFor(() => expect(read()).toMatch(/effort:\n\s+displayName: Effort points/), SLOW);
    // It is the name the step shows next time; empty puts the default back.
    await waitFor(() => expect(name).toHaveValue('Effort points'));
    fireEvent.change(name, { target: { value: '' } });
    fireEvent.blur(name);
    await waitFor(() => expect(read()).not.toMatch(/displayName/), SLOW);
  });

  it('edits the order of a view that is a table', async () => {
    await shown();
    fireEvent.click(within(toolbar()).getByRole('button', { name: 'View' }));
    fireEvent.click(await screen.findByRole('button', { name: /^Table$/ }));
    await screen.findByRole('table');
    const panel = openProps();
    expect(box(panel, 'File name')).toBeChecked();
    expect(box(panel, 'File name')).toBeEnabled();
    fireEvent.click(await within(panel).findByRole('checkbox', { name: 'priority' }));
    await waitFor(() => expect(read()).toMatch(/order:\n\s+- file\.name\n\s+- priority/), SLOW);
    await waitFor(
      () => expect(screen.getByRole('columnheader', { name: /priority/ })).toBeInTheDocument(),
      SLOW,
    );
  });

  it('cannot be used in a vault that is read only', async () => {
    useSync.setState({ info: { [vaultId]: { readOnly: true } } as never });
    await shown();
    const panel = openProps();
    expect(await within(panel).findByRole('checkbox', { name: 'effort' })).toBeDisabled();
  });
});

/** The panel is open (it stays open across the reload of the base). */
function openOrSame(): HTMLElement {
  return screen.queryByRole('dialog', { name: 'Properties' }) ?? openProps();
}
