import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { cleanup, render, screen, waitFor } from '@testing-library/react';
import { Suspense } from 'react';
import { api, linkInfo, type VaultInfo } from '../app/api';
import { commandById } from '../commands/registry';
import { initI18n } from '../i18n';
import { installWailsMock, type WailsMock } from '../test/wails-mock';
import { useManaged } from '../state/managed';
import { useAppStore } from '../state/store';
import { useSync } from '../state/sync';
import { emptyLayout, activeTab } from '../workspace/layout';
import { decodeBase64, encodeBase64 } from '../util/base64';
import { newOffice } from './commands';
import { OfficePlaceholderView } from './OfficePlaceholderView';

let mock: WailsMock;
let vault: VaultInfo;

beforeEach(async () => {
  initI18n('en');
  mock = installWailsMock();
  useManaged.setState({ features: { sheets: false, documents: false, decks: false, cad: false } });
  useSync.setState({ info: {} });
  vault = await api.vault.open('/vaults/Office');
  useAppStore.getState().setVault(vault);
  useAppStore.setState({ layout: emptyLayout(), explorerFocus: null });
});
afterEach(cleanup);

const IDS = ['sheet:new', 'textdoc:new', 'deck:new', 'cad:new'];

describe('new office document commands', () => {
  it('are registered with their parity feature and hidden behind the reserved flags', () => {
    const features = ['sheets.edit', 'documents.edit', 'decks.edit', 'cad.edit'];
    IDS.forEach((id, i) => {
      const c = commandById.get(id);
      expect(c?.feature).toBe(features[i]);
      expect(c?.enabled?.()).toBe(false);
    });
  });

  it('are enabled by their flag, not on a read-only vault', () => {
    const flags = ['sheets', 'documents', 'decks', 'cad'];
    IDS.forEach((id, i) => {
      useManaged.setState({ features: { [flags[i] as string]: true } });
      expect(commandById.get(id)?.enabled?.()).toBe(true);
    });
    useSync.setState({
      info: {
        [vault.id]: linkInfo({ linked: true, mount: true, permission: 'viewer', readOnly: true }),
      },
    });
    expect(commandById.get('cad:new')?.enabled?.()).toBe(false);
  });

  it('create a binary file with the bytes of the core, and open it', async () => {
    const path = await newOffice('sheet');
    expect(path).toBe('Untitled spreadsheet.xlsx');
    const bin = mock.vaults.get(vault.id)?.binaries.get(path);
    expect(new TextDecoder().decode(decodeBase64(bin ?? ''))).toBe('MOCK-XLSX');
    expect(activeTab(useAppStore.getState().layout)?.path).toBe(path);
    // a second one does not overwrite the first
    expect(await newOffice('sheet')).toBe('Untitled spreadsheet 1.xlsx');
  });

  it('create the DXF as text, in the folder of the explorer', async () => {
    const path = await newOffice('cad', { dir: 'Plans' });
    expect(path).toBe('Plans/Untitled drawing.dxf');
    expect(mock.vaults.get(vault.id)?.files.get(path)).toContain('SECTION');
    expect(mock.vaults.get(vault.id)?.binaries.has(path)).toBe(false);
  });

  it('run through the command', async () => {
    useManaged.setState({ features: { documents: true } });
    await commandById.get('textdoc:new')?.run();
    await waitFor(() =>
      expect(mock.vaults.get(vault.id)?.binaries.has('Untitled document.docx')).toBe(true),
    );
  });
});

describe('OfficePlaceholderView', () => {
  it('shows the name, type and size of a binary document, read-only', async () => {
    useManaged.setState({ features: { sheets: true } });
    mock.vaults.get(vault.id)?.binaries.set('Plan.xlsx', encodeBase64(new Uint8Array(2048)));
    render(
      <Suspense fallback={null}>
        <OfficePlaceholderView vaultId={vault.id} path="Plan.xlsx" />
      </Suspense>,
    );
    expect(await screen.findByText('2.0 KB')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Plan' })).toBeInTheDocument();
    expect(screen.getByText('Spreadsheet')).toBeInTheDocument();
    expect(screen.getByText('Status')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Open with default app' })).toBeInTheDocument();
    // nothing was written
    expect(mock.vaults.get(vault.id)?.binaries.get('Plan.xlsx')).toBe(
      encodeBase64(new Uint8Array(2048)),
    );
  });

  it('loads a DXF as bytes, with its size on disk', async () => {
    mock.vaults
      .get(vault.id)
      ?.binaries.set('Part.dxf', encodeBase64(new TextEncoder().encode('0\nEOF\n')));
    render(<OfficePlaceholderView vaultId={vault.id} path="Part.dxf" />);
    expect(await screen.findByText('Technical drawing')).toBeInTheDocument();
    expect(screen.getByText('6 B')).toBeInTheDocument();
  });

  it('shows the error of a file that cannot be read', async () => {
    render(<OfficePlaceholderView vaultId={vault.id} path="Gone.docx" />);
    expect(await screen.findByRole('alert')).toBeInTheDocument();
  });
});
