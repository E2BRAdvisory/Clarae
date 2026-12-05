import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { SettingsPanel } from './SettingsPanel';
import { parsePort } from './AgentsSection';
import { api } from '../app/api';
import { initI18n } from '../i18n';
import { configurePlatform } from '../platform';
import { useManaged, fromState } from '../state/managed';
import { useAppStore } from '../state/store';
import { installWailsMock, type WailsMock } from '../test/wails-mock';

function renderPanel() {
  return render(
    <QueryClientProvider
      client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
    >
      <SettingsPanel />
    </QueryClientProvider>,
  );
}

describe('parsePort', () => {
  it('accepts whole numbers from 1024 to 65535 only', () => {
    expect(parsePort('2309')).toBe(2309);
    expect(parsePort('1024')).toBe(1024);
    expect(parsePort('65535')).toBe(65535);
    for (const bad of ['', '80', '1023', '65536', '12.5', 'abc', '-3', '1e3'])
      expect(parsePort(bad), bad).toBeNull();
  });
});

describe('settings, agents section', () => {
  let mock: WailsMock;
  beforeEach(async () => {
    initI18n('en');
    mock = installWailsMock({
      recent: [
        { id: 'v1', name: 'Notes', path: '/vaults/Notes', lastOpenedAt: '' },
        { id: 'v2', name: 'Work', path: '/vaults/Work', lastOpenedAt: '' },
      ],
    });
    useAppStore.getState().setSettings(await api.settings.get());
    useManaged.setState({
      ...useManaged.getState(),
      ...fromState({
        managed: false,
        version: 0,
        config: {},
        lockedKeys: [],
        features: {},
      } as never),
    });
    act(() => useAppStore.setState({ settingsOpen: true, settingsSection: 'agents' }));
  });
  afterEach(() => configurePlatform());

  it('is a section of the desktop and not of the browser', async () => {
    const first = renderPanel();
    expect(await screen.findByRole('button', { name: 'Agents (MCP)' })).toBeInTheDocument();
    first.unmount();
    configurePlatform({ kind: 'web' });
    act(() => useAppStore.setState({ settingsSection: 'general' }));
    renderPanel();
    await screen.findByRole('button', { name: 'Sync' });
    expect(screen.queryByRole('button', { name: 'Agents (MCP)' })).not.toBeInTheDocument();
  });

  it('turns the server on and shows where it listens', async () => {
    renderPanel();
    fireEvent.click(await screen.findByLabelText('MCP server on'));
    expect(
      await screen.findByText(/Listening on http:\/\/127\.0\.0\.1:2309\/mcp · 0 agents connected/),
    ).toBeInTheDocument();
    expect(mock.mcp.saved.at(-1)).toMatchObject({ enabled: true, port: 2309 });
    act(() => mock.mcp.setSessions(1));
    expect(await screen.findByText(/1 agent connected/)).toBeInTheDocument();
  });

  it('saves a valid port on blur and refuses an invalid one without saving', async () => {
    renderPanel();
    const port = await screen.findByLabelText('Port');
    fireEvent.change(port, { target: { value: '80' } });
    fireEvent.blur(port);
    expect(await screen.findByRole('alert')).toHaveTextContent('1024 to 65535');
    expect(mock.mcp.saved).toHaveLength(0);
    fireEvent.change(port, { target: { value: '4100' } });
    fireEvent.keyDown(port, { key: 'Enter' });
    await waitFor(() => expect(mock.mcp.saved.at(-1)?.port).toBe(4100));
    expect(screen.getByTestId('snippet-claude-code-cli')).toHaveTextContent('127.0.0.1:4100/mcp');
  });

  it('says the port is in use, translated', async () => {
    mock.mcp.busy.add(2309);
    renderPanel();
    fireEvent.click(await screen.findByLabelText('MCP server on'));
    expect(await screen.findByTestId('mcp-status')).toHaveTextContent(/port is in use/i);
  });

  it('lists recent vaults and saves the ones that are ticked, read-only too', async () => {
    renderPanel();
    const work = await screen.findByLabelText('Work');
    expect(screen.getByLabelText('Notes')).not.toBeChecked();
    fireEvent.click(work);
    await waitFor(() => expect(mock.mcp.saved.at(-1)?.vaults).toEqual(['/vaults/Work']));
    fireEvent.click(screen.getByLabelText('Read-only'));
    await waitFor(() =>
      expect(mock.mcp.saved.at(-1)).toMatchObject({ readOnly: true, vaults: ['/vaults/Work'] }),
    );
    fireEvent.click(work);
    await waitFor(() => expect(mock.mcp.saved.at(-1)?.vaults).toEqual([]));
  });

  it('warns that there is no authentication', async () => {
    renderPanel();
    expect(await screen.findByRole('note')).toHaveTextContent(/no authentication/i);
  });

  it('copies a snippet with the live address', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    renderPanel();
    const snippet = await screen.findByTestId('snippet-claude-code-cli');
    fireEvent.click(within(snippet).getByRole('button'));
    await waitFor(() =>
      expect(writeText).toHaveBeenCalledWith(
        'claude mcp add --transport http clarae http://127.0.0.1:2309/mcp',
      ),
    );
    expect(await within(snippet).findByText('Copied')).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('Agent'), { target: { value: 'codex' } });
    expect(screen.getByTestId('snippet-codex-file')).toHaveTextContent('[mcp_servers.clarae]');
  });

  it('disables the controls and says why when the profile turns the server off', async () => {
    act(() => useManaged.setState({ features: { mcp_server: false } } as never));
    renderPanel();
    expect(await screen.findByLabelText('MCP server on')).toBeDisabled();
    expect(screen.getByText(/administrator turned the MCP server off/i)).toBeInTheDocument();
  });
});
