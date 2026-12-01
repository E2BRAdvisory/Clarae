import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { api } from '../app/api';
import { initI18n } from '../i18n';
import { installWailsMock, type WailsMock } from '../test/wails-mock';
import { defaultExplorer, useAppStore } from '../state/store';
import { useExpanded } from './expanded';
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

/** One DataTransfer for a whole drag, as the browser keeps it from dragstart to drop. */
function transfer() {
  const data = new Map<string, string>();
  return {
    get types() {
      return [...data.keys()];
    },
    setData: (k: string, v: string) => void data.set(k, v),
    getData: (k: string) => data.get(k) ?? '',
    dropEffect: 'none',
    effectAllowed: 'all',
  };
}

const row = (name: string): HTMLElement =>
  screen.getByText(name).closest('[role="treeitem"]') as HTMLElement;

function drag(from: string, to: string, drop = true) {
  const dataTransfer = transfer();
  fireEvent.dragStart(row(from), { dataTransfer });
  fireEvent.dragOver(row(to), { dataTransfer, clientX: 10, clientY: 10 });
  if (drop) fireEvent.drop(row(to), { dataTransfer });
  return dataTransfer;
}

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
  files.set('Other.md', 'x');
  files.set('Projects/Alpha/plan.md', 'x');
  files.set('Projects/readme.md', 'x');
  files.set('Archive/Top.md', 'x');
  act(() => useAppStore.getState().setVault(info));
});

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe('drag and drop in the explorer', () => {
  it('moves into the folder it is dropped on, once (the drop does not reach the tree)', async () => {
    const apply = vi.spyOn(api.links, 'applyRename');
    renderExplorer();
    await screen.findByText('Projects');
    drag('Other', 'Projects');
    await waitFor(() => expect(apply).toHaveBeenCalledTimes(1));
    expect(apply.mock.calls[0]?.slice(1, 3)).toEqual(['Other.md', 'Projects/Other.md']);
  });

  it('moves into the folder of the file it is dropped on', async () => {
    const apply = vi.spyOn(api.links, 'applyRename');
    act(() => useExpanded.getState().toggle('Projects'));
    renderExplorer();
    await screen.findByText('readme');
    drag('Other', 'readme');
    await waitFor(() => expect(apply).toHaveBeenCalledTimes(1));
    expect(apply.mock.calls[0]?.slice(1, 3)).toEqual(['Other.md', 'Projects/Other.md']);
  });

  it('marks the destination and says where the drop goes', async () => {
    renderExplorer();
    await screen.findByText('Projects');
    const dt = drag('Other', 'Projects', false);
    expect(row('Projects')).toHaveClass('drop');
    expect(dt.dropEffect).toBe('move');
    expect(screen.getAllByText('Move to Projects').length).toBeGreaterThan(0);
  });

  it('refuses a folder into one of its subfolders, and a name already taken', async () => {
    const apply = vi.spyOn(api.links, 'applyRename');
    act(() => useExpanded.getState().toggle('Projects'));
    renderExplorer();
    await screen.findByText('Alpha');
    const dt = drag('Projects', 'Alpha', false);
    expect(dt.dropEffect).toBe('none');
    expect(row('Alpha')).toHaveClass('drop-invalid');
    expect(screen.getAllByText(/cannot go into one of its subfolders/).length).toBeGreaterThan(0);
    fireEvent.drop(row('Alpha'), { dataTransfer: dt });
    drag('Top', 'Archive');
    await new Promise((r) => setTimeout(r, 20));
    expect(apply).not.toHaveBeenCalled();
  });

  it('opens a closed folder the pointer rests on while dragging', async () => {
    renderExplorer();
    await screen.findByText('Projects');
    vi.useFakeTimers();
    drag('Other', 'Projects', false);
    expect(useExpanded.getState().open.has('Projects')).toBe(false);
    act(() => {
      vi.advanceTimersByTime(700);
    });
    expect(useExpanded.getState().open.has('Projects')).toBe(true);
  });
});
