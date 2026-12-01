import { beforeEach, describe, expect, it } from 'vitest';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { api } from '../app/api';
import { renameEntry } from '../app/actions';
import { initI18n } from '../i18n';
import { installWailsMock, type WailsMock } from '../test/wails-mock';
import { useAppStore } from '../state/store';
import { FileExplorer } from '../sidebar/FileExplorer';
import { IconPicker } from './IconPicker';
import { useIconPicker, useIcons } from './store';

let mock: WailsMock;
let vaultId: string;

function renderAll() {
  return render(
    <QueryClientProvider
      client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
    >
      <FileExplorer vaultId={vaultId} />
      <PickerGate />
    </QueryClientProvider>,
  );
}

function PickerGate() {
  return useIconPicker((s) => s.target) ? <IconPicker /> : null;
}

const row = (name: string): HTMLElement =>
  screen.getByText(name).closest('[role="treeitem"]') as HTMLElement;

beforeEach(async () => {
  initI18n('en');
  mock = installWailsMock();
  act(() => useAppStore.getState().setVault(null));
  const info = await api.vault.open('/vaults/Notes');
  vaultId = info.id;
  const files = mock.vaults.get(vaultId)!.files;
  files.set('Projects/plan.md', 'x');
  files.set('Top.md', 'x');
  act(() => useAppStore.getState().setVault(info));
  await waitFor(() => expect(useIcons.getState().vaultId).toBe(vaultId));
});

describe('custom icons', () => {
  it('are chosen from the context menu and drawn in the tree', async () => {
    renderAll();
    await screen.findByText('Projects');
    fireEvent.contextMenu(row('Projects'));
    fireEvent.click(await screen.findByRole('menuitem', { name: 'Change icon…' }));
    const search = await screen.findByRole('searchbox', { name: 'Search icons' });
    fireEvent.change(search, { target: { value: 'rocket launch' } });
    fireEvent.click(await screen.findByRole('button', { name: 'RocketLaunch' }));
    expect(useIcons.getState().map['Projects']).toBe('mui:RocketLaunch');
    await waitFor(() => expect(row('Projects').querySelector('.custom-icon')).not.toBeNull());
    // Saved to the vault's .clarae/icons.json.
    await waitFor(
      async () =>
        expect(await api.vault.readConfig(vaultId, 'icons.json')).toContain('mui:RocketLaunch'),
      { timeout: 2000 },
    );
  });

  it('can be taken from Font Awesome and removed again', async () => {
    renderAll();
    await screen.findByText('Top');
    act(() => useIconPicker.getState().open('Top.md'));
    fireEvent.click(await screen.findByRole('radio', { name: 'Font Awesome (solid)' }));
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'star' } });
    fireEvent.click(await screen.findByRole('button', { name: 'star' }));
    expect(useIcons.getState().map['Top.md']).toBe('fa-solid:star');
    fireEvent.contextMenu(row('Top'));
    fireEvent.click(await screen.findByRole('menuitem', { name: 'Remove icon' }));
    expect(useIcons.getState().map['Top.md']).toBeUndefined();
  });

  it('follow a folder that is renamed', async () => {
    renderAll();
    await screen.findByText('Projects');
    act(() => {
      useIcons.getState().set('Projects', 'mui:Star');
      useIcons.getState().set('Projects/plan.md', 'fa-solid:star');
    });
    await act(async () => {
      await renameEntry('Projects', 'Work');
    });
    expect(useIcons.getState().map).toEqual({ Work: 'mui:Star', 'Work/plan.md': 'fa-solid:star' });
  });
});
