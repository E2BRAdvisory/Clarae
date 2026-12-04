import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { api } from '../app/api';
import { initI18n } from '../i18n';
import { configurePlatform } from '../platform';
import { useManaged } from '../state/managed';
import { queryClient } from '../state/queryClient';
import { useAppStore } from '../state/store';
import { useSync } from '../state/sync';
import { installWailsMock, type WailsMock } from '../test/wails-mock';
import { DialogHost } from '../ui/dialogs';
import { emptyLayout } from '../workspace/layout';
import { FileExplorer } from './FileExplorer';

let mock: WailsMock;
let vaultId: string;
const files = (): Map<string, string> => mock.vaults.get(vaultId)!.files;
const binaries = (): Map<string, string> => mock.vaults.get(vaultId)!.binaries;

const renderExplorer = () =>
  render(
    <QueryClientProvider client={queryClient}>
      <DialogHost />
      <FileExplorer vaultId={vaultId} />
    </QueryClientProvider>,
  );

const NEW = ['New spreadsheet', 'New document', 'New slide deck', 'New technical drawing'];
const ALL_ON = { sheets: true, documents: true, decks: true, cad: true };

beforeEach(async () => {
  initI18n('en');
  mock = installWailsMock();
  queryClient.clear();
  configurePlatform();
  useSync.setState({ info: {} });
  useManaged.setState({ features: { sheets: false, documents: false, decks: false, cad: false } });
  act(() => useAppStore.getState().setVault(null));
  const info = await api.vault.open('/vaults/Office');
  vaultId = info.id;
  files().set('Projects/plan.md', 'x');
  act(() => {
    useAppStore.getState().setVault(info);
    useAppStore.setState({ layout: emptyLayout() });
  });
});
afterEach(() => {
  cleanup();
  useManaged.setState({ features: {} });
});

const menuOf = async (target: () => Element | Promise<Element>): Promise<HTMLElement> => {
  fireEvent.contextMenu(await target());
  return screen.findByRole('menu');
};

describe('the file explorer new office documents (ADR-0074)', () => {
  it('offers none of them with the flags off', async () => {
    renderExplorer();
    const menu = await menuOf(() => screen.getByRole('tree'));
    for (const n of NEW) expect(within(menu).queryByText(n)).toBeNull();
  });

  it('offers each one on the background and on a folder with its flag on', async () => {
    useManaged.setState({ features: ALL_ON });
    renderExplorer();
    let menu = await menuOf(() => screen.getByRole('tree'));
    for (const n of NEW) expect(within(menu).getByText(n)).toBeInTheDocument();
    fireEvent.keyDown(menu, { key: 'Escape' });
    menu = await menuOf(() => screen.findByText('Projects'));
    for (const n of NEW) expect(within(menu).getByText(n)).toBeInTheDocument();
  });

  it('follows each flag on its own', async () => {
    useManaged.setState({
      features: { ...{ sheets: false, documents: false, decks: false, cad: false }, cad: true },
    });
    renderExplorer();
    const menu = await menuOf(() => screen.getByRole('tree'));
    expect(within(menu).getByText('New technical drawing')).toBeInTheDocument();
    expect(within(menu).queryByText('New spreadsheet')).toBeNull();
  });

  it('creates the file in the folder it was asked on', async () => {
    useManaged.setState({ features: { sheets: true } });
    renderExplorer();
    const menu = await menuOf(() => screen.findByText('Projects'));
    fireEvent.click(within(menu).getByText('New spreadsheet'));
    await waitFor(() =>
      expect(
        [...binaries().keys()].some((p) => p.startsWith('Projects/') && p.endsWith('.xlsx')),
      ).toBe(true),
    );
  });
});
