import { afterEach, describe, expect, it, vi } from 'vitest';
import { act, renderHook, waitFor } from '@testing-library/react';
import { api } from '../app/api';
import { initI18n } from '../i18n';
import { decodeBase64, encodeBase64 } from '../util/base64';
import { installWailsMock, type WailsMock } from '../test/wails-mock';
import { flushAllNotes, hasUnsavedNotes } from '../workspaces/flush';
import { useBinaryDocument } from './useBinaryDocument';

let mock: WailsMock;
let vaultId = '';

const bytes = (...v: number[]): Uint8Array => new Uint8Array(v);

async function setup(files: Record<string, Uint8Array>) {
  initI18n('en');
  mock = installWailsMock();
  vaultId = (await api.vault.open('/vaults/Bin')).id;
  for (const [p, b] of Object.entries(files))
    mock.vaults.get(vaultId)?.binaries.set(p, encodeBase64(b));
}

const disk = (path: string): Uint8Array | undefined => {
  const b = mock.vaults.get(vaultId)?.binaries.get(path);
  return b === undefined ? undefined : decodeBase64(b);
};

async function ready(path: string, debounceMs = 500) {
  const hook = renderHook(() => useBinaryDocument(vaultId, path, debounceMs));
  await waitFor(() => expect(hook.result.current.status).toBe('ready'));
  return hook;
}

afterEach(() => {
  vi.useRealTimers();
});

describe('useBinaryDocument', () => {
  it('loads the bytes and their hash', async () => {
    await setup({ 'A.xlsx': bytes(1, 2, 3) });
    const { result } = await ready('A.xlsx');
    expect(result.current.data).toEqual(bytes(1, 2, 3));
    expect(result.current.hash).toBe((await api.vault.readBinary(vaultId, 'A.xlsx')).hash);
    expect(result.current.save).toBe('saved');
  });

  it('reports a missing file as an error', async () => {
    await setup({});
    const hook = renderHook(() => useBinaryDocument(vaultId, 'Nope.xlsx'));
    await waitFor(() => expect(hook.result.current.status).toBe('error'));
    expect(hook.result.current.error).not.toBe('');
  });

  it('saves after the debounce with the hash of the last read, and serializes lazily', async () => {
    await setup({ 'A.xlsx': bytes(1) });
    const { result } = await ready('A.xlsx', 300);
    const spy = vi.spyOn(api.vault, 'writeBinary');
    const serialize = vi.fn(() => bytes(9, 9));
    vi.useFakeTimers();
    act(() => result.current.markDirty(serialize));
    act(() => result.current.markDirty(serialize));
    expect(result.current.save).toBe('dirty');
    expect(serialize).not.toHaveBeenCalled();
    const before = result.current.savedHash();
    await act(async () => void (await vi.advanceTimersByTimeAsync(300)));
    vi.useRealTimers();
    await waitFor(() => expect(result.current.save).toBe('saved'));
    expect(serialize).toHaveBeenCalledTimes(1);
    expect(spy).toHaveBeenCalledWith(vaultId, 'A.xlsx', encodeBase64(bytes(9, 9)), before);
    expect(disk('A.xlsx')).toEqual(bytes(9, 9));
    expect(result.current.savedHash()).toBe((await api.vault.readBinary(vaultId, 'A.xlsx')).hash);
    expect(hasUnsavedNotes()).toBe(false);
  });

  it('does not overwrite a file that changed on disk: conflict, then overwrite', async () => {
    await setup({ 'A.xlsx': bytes(1) });
    const { result } = await ready('A.xlsx');
    act(() => result.current.setData(bytes(2)));
    mock.vaults.get(vaultId)?.binaries.set('A.xlsx', encodeBase64(bytes(7))); // watcher not fired
    let saved = true;
    await act(async () => {
      saved = await result.current.flush();
    });
    expect(saved).toBe(false);
    expect(result.current.save).toBe('conflict');
    expect(disk('A.xlsx')).toEqual(bytes(7));

    // edits keep the conflict
    act(() => result.current.setData(bytes(3)));
    expect(result.current.save).toBe('conflict');

    let written = false;
    await act(async () => {
      written = await result.current.overwrite();
    });
    expect(written).toBe(true);
    expect(result.current.save).toBe('saved');
    expect(disk('A.xlsx')).toEqual(bytes(3));
  });

  it('shows the new bytes of an external change when nothing is unsaved', async () => {
    await setup({ 'A.xlsx': bytes(1) });
    const { result } = await ready('A.xlsx');
    const version = result.current.version;
    mock.vaults.get(vaultId)?.binaries.set('A.xlsx', encodeBase64(bytes(5, 5)));
    mock.emit('vault:file-changed', { vaultId, paths: ['A.xlsx'] });
    await waitFor(() => expect(result.current.data).toEqual(bytes(5, 5)));
    expect(result.current.version).toBeGreaterThan(version);
    expect(result.current.save).toBe('saved');
  });

  it('turns an external change into a conflict when edits are unsaved', async () => {
    await setup({ 'A.xlsx': bytes(1) });
    const { result } = await ready('A.xlsx');
    act(() => result.current.setData(bytes(2)));
    mock.vaults.get(vaultId)?.binaries.set('A.xlsx', encodeBase64(bytes(8)));
    mock.emit('vault:file-changed', { vaultId, paths: ['A.xlsx'] });
    await waitFor(() => expect(result.current.save).toBe('conflict'));
    expect(await result.current.current()).toEqual(bytes(2));
    expect(disk('A.xlsx')).toEqual(bytes(8));
  });

  it('ignores the event of its own write', async () => {
    await setup({ 'A.xlsx': bytes(1) });
    const { result } = await ready('A.xlsx');
    act(() => result.current.setData(bytes(4)));
    await act(async () => void (await result.current.flush()));
    const version = result.current.version;
    await waitFor(() => expect(result.current.save).toBe('saved'));
    expect(result.current.version).toBe(version);
    expect(result.current.data).toEqual(bytes(1)); // data is the loaded snapshot; current is the latest
    expect(await result.current.current()).toEqual(bytes(4));
  });

  it('runs an asynchronous serializer inside the save, and keeps an edit made while it runs', async () => {
    await setup({ 'A.xlsx': bytes(1) });
    const { result } = await ready('A.xlsx');
    let release: () => void = () => undefined;
    const gate = new Promise<void>((r) => (release = r));
    act(() =>
      result.current.setData(async () => {
        await gate;
        return bytes(7);
      }),
    );
    const flushing = result.current.flush();
    // Edited again while the engine serializes: the first write lands, the second stays pending.
    act(() => result.current.setData(() => Promise.resolve(bytes(9))));
    release();
    await act(async () => void (await flushing));
    await act(async () => void (await result.current.flush()));
    expect(disk('A.xlsx')).toEqual(bytes(9));
    await waitFor(() => expect(result.current.save).toBe('saved'));
  });

  it('shares a serialization in flight between the save and current()', async () => {
    await setup({ 'A.xlsx': bytes(1) });
    const { result } = await ready('A.xlsx');
    let calls = 0;
    let release: () => void = () => undefined;
    const gate = new Promise<void>((r) => (release = r));
    act(() =>
      result.current.setData(async () => {
        calls++;
        await gate;
        return bytes(3);
      }),
    );
    const flushing = result.current.flush();
    const reading = result.current.current();
    release();
    expect(await reading).toEqual(bytes(3));
    await act(async () => void (await flushing));
    expect(calls).toBe(1);
    expect(disk('A.xlsx')).toEqual(bytes(3));
  });

  it('keepBoth writes the edits to a copy and shows the file', async () => {
    await setup({ 'A.xlsx': bytes(1) });
    const { result } = await ready('A.xlsx');
    act(() => result.current.setData(bytes(2)));
    mock.vaults.get(vaultId)?.binaries.set('A.xlsx', encodeBase64(bytes(6)));
    await act(async () => void (await result.current.flush()));
    expect(result.current.save).toBe('conflict');
    let copy: string | null = null;
    await act(async () => {
      copy = await result.current.keepBoth();
    });
    expect(copy).toMatch(/\.xlsx$/);
    expect(disk(copy ?? '')).toEqual(bytes(2));
    expect(result.current.data).toEqual(bytes(6));
    expect(result.current.save).toBe('saved');
  });

  it('is flushed by flushAllNotes, and registers as dirty', async () => {
    await setup({ 'A.xlsx': bytes(1) });
    const { result } = await ready('A.xlsx');
    act(() => result.current.setData(bytes(3)));
    expect(hasUnsavedNotes()).toBe(true);
    let report = { failed: [] as string[], rescued: [] as string[] };
    await act(async () => {
      report = await flushAllNotes();
    });
    expect(report.failed).toEqual([]);
    expect(disk('A.xlsx')).toEqual(bytes(3));
  });

  it('rescues edits it cannot save when asked to', async () => {
    await setup({ 'A.xlsx': bytes(1) });
    const { result } = await ready('A.xlsx');
    act(() => result.current.setData(bytes(2)));
    mock.vaults.get(vaultId)?.binaries.set('A.xlsx', encodeBase64(bytes(6)));
    let report = { failed: [] as string[], rescued: [] as string[] };
    await act(async () => {
      report = await flushAllNotes({ rescue: true });
    });
    expect(report.rescued).toHaveLength(1);
    expect(disk(report.rescued[0] ?? '')).toEqual(bytes(2));
  });
});
