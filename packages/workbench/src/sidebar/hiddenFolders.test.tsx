import { beforeEach, describe, expect, it } from 'vitest';
import { act, fireEvent, render, screen } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { api } from '../app/api';
import { initI18n } from '../i18n';
import { installWailsMock, type WailsMock } from '../test/wails-mock';
import { defaultExplorer, useAppStore } from '../state/store';
import { useSettings } from '../state/settings';
import { parseExplorer } from '../shell/useVaultSession';
import { FileExplorer } from './FileExplorer';

let mock: WailsMock;
let vaultId: string;

const renderExplorer = () =>
  render(
    <QueryClientProvider
      client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
    >
      <FileExplorer vaultId={vaultId} />
    </QueryClientProvider>,
  );

beforeEach(async () => {
  initI18n('en');
  mock = installWailsMock();
  act(() => {
    useAppStore.getState().setVault(null);
    useAppStore.getState().setExplorer(defaultExplorer);
  });
  const info = await api.vault.open('/vaults/Notes');
  vaultId = info.id;
  const files = mock.vaults.get(vaultId)!.files;
  files.set('Top.md', 'x');
  files.set('_Library/a.md', 'x');
  files.set('CLAUDE/b.md', 'x');
  files.set('claude/c.md', 'x');
  files.set('Notes/Excalidraw/d.md', 'x');
  act(() => {
    useAppStore.getState().setVault(info);
    useSettings.getState().setEditor({
      hiddenFolders: ['startsWith::_', 'CLAUDE', 'endsWith::Excalidraw'],
    });
  });
});

describe('folders hidden by name', () => {
  it('leaves out the folders the rules match, case-sensitively', async () => {
    renderExplorer();
    expect(await screen.findByText('Top')).toBeInTheDocument();
    expect(screen.getByText('claude')).toBeInTheDocument();
    expect(screen.queryByText('_Library')).toBeNull();
    expect(screen.queryByText('CLAUDE')).toBeNull();
  });

  it('shows them again, dimmed, with the eye button left of the sort menu', async () => {
    renderExplorer();
    const toggle = await screen.findByRole('button', { name: 'Show hidden folders' });
    // The button sits right before the sort menu in the toolbar.
    expect(toggle.nextElementSibling).toBe(screen.getByRole('combobox', { name: 'Sort files' }));
    expect(toggle).toHaveAttribute('aria-pressed', 'false');
    fireEvent.click(toggle);
    expect(await screen.findByText('_Library')).toBeInTheDocument();
    expect(screen.getByText('CLAUDE').closest('[role="treeitem"]')).toHaveClass('rule-hidden');
    expect(screen.getByRole('button', { name: 'Hide hidden folders' })).toHaveAttribute(
      'aria-pressed',
      'true',
    );
    expect(useAppStore.getState().explorer.showHidden).toBe(true);
  });

  it('disables the button when no rule is set', async () => {
    act(() => useSettings.getState().setEditor({ hiddenFolders: [] }));
    renderExplorer();
    expect(await screen.findByRole('button', { name: 'Show hidden folders' })).toBeDisabled();
    expect(await screen.findByText('_Library')).toBeInTheDocument();
  });
});

describe('the hiddenFolders setting', () => {
  it('keeps only the strings of a hand-edited list', () => {
    act(() => {
      useSettings.setState({
        user: {
          editor: { hiddenFolders: ['_x', 3, null] as unknown as string[] },
          appearance: {},
          hotkeys: {},
        },
      });
      useSettings.getState().setEditor({});
    });
    expect(useSettings.getState().editor.hiddenFolders).toEqual(['_x']);
  });
});

describe('parseExplorer', () => {
  it('keeps valid options and falls back to the defaults', () => {
    expect(parseExplorer({ sort: 'modified', showHidden: true })).toEqual({
      sort: 'modified',
      showHidden: true,
    });
    expect(parseExplorer({ sort: 'size', showHidden: 'yes' })).toEqual(defaultExplorer);
    expect(parseExplorer(null)).toEqual(defaultExplorer);
  });
});
