import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { api } from '../app/api';
import { initI18n } from '../i18n';
import { configurePlatform } from '../platform';
import { queryClient } from '../state/queryClient';
import { useAppStore } from '../state/store';
import { useSync } from '../state/sync';
import { installWailsMock, type WailsMock } from '../test/wails-mock';
import { DialogHost } from '../ui/dialogs';
import { emptyLayout } from '../workspace/layout';
import { FileExplorer } from './FileExplorer';

let mock: WailsMock;
let vaultId: string;

const renderExplorer = () =>
  render(
    <QueryClientProvider client={queryClient}>
      <DialogHost />
      <FileExplorer vaultId={vaultId} />
    </QueryClientProvider>,
  );

const setup = async (kind: 'desktop' | 'web') => {
  initI18n('en');
  mock = installWailsMock();
  queryClient.clear();
  configurePlatform({ kind });
  useSync.setState({ info: {} });
  act(() => useAppStore.getState().setVault(null));
  const info = await api.vault.open('/vaults/OpenWith');
  vaultId = info.id;
  const v = mock.vaults.get(vaultId)!;
  v.files.set('Notes/plan.md', '# Plan');
  v.binaries.set('Docs/report.odt', btoa('docx'));
  act(() => {
    useAppStore.getState().setVault(info);
    useAppStore.setState({ layout: emptyLayout() });
  });
};

const menuOf = async (name: string): Promise<HTMLElement> => {
  fireEvent.contextMenu(await screen.findByText(name));
  return screen.findByRole('menu');
};

afterEach(() => {
  cleanup();
  configurePlatform();
});

describe('"Open with default app" in the explorer context menu', () => {
  describe('on the desktop', () => {
    beforeEach(() => setup('desktop'));

    it('is offered for a file the app opens in a tab, and opens it with the system app', async () => {
      renderExplorer();
      fireEvent.click(await screen.findByText('Notes'));
      const menu = await menuOf('plan');
      fireEvent.click(within(menu).getByRole('menuitem', { name: 'Open with default app' }));
      await waitFor(() => expect(mock.systemOpens).toEqual([`${vaultId}:Notes/plan.md`]));
      // the note is not opened in a tab
      expect(JSON.stringify(useAppStore.getState().layout)).not.toContain('Notes/plan.md');
    });

    it('is offered once for a file the app does not show', async () => {
      renderExplorer();
      fireEvent.click(await screen.findByText('Docs'));
      const menu = await menuOf('report.odt');
      expect(within(menu).getAllByRole('menuitem', { name: 'Open with default app' })).toHaveLength(
        1,
      );
    });
  });

  describe('in the browser', () => {
    beforeEach(() => setup('web'));

    it('offers a download instead, for every file', async () => {
      renderExplorer();
      fireEvent.click(await screen.findByText('Notes'));
      const menu = await menuOf('plan');
      expect(within(menu).queryByRole('menuitem', { name: 'Open with default app' })).toBeNull();
      fireEvent.click(within(menu).getByRole('menuitem', { name: 'Download' }));
      await waitFor(() => expect(mock.downloads).toEqual([`${vaultId}:Notes/plan.md`]));
    });
  });
});
