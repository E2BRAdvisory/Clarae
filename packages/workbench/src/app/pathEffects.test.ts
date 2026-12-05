import { beforeEach, describe, expect, it } from 'vitest';
import { api } from './api';
import { applyPathRemoved, applyPathRenamed, watchExternalPaths } from './pathEffects';
import { useBookmarks } from '../bookmarks/store';
import { useIcons } from '../icons/store';
import { selectActivePath, useAppStore } from '../state/store';
import { installWailsMock, type WailsMock } from '../test/wails-mock';

const tabs = (): string[] => {
  const paths: string[] = [];
  const walk = (n: unknown): void => {
    const node = n as { tabs?: { path: string }[]; children?: unknown[] };
    for (const t of node.tabs ?? []) paths.push(t.path);
    for (const c of node.children ?? []) walk(c);
  };
  walk(useAppStore.getState().layout.root);
  return paths;
};

describe('paths changed by an agent (MCP)', () => {
  let mock: WailsMock;
  let off: () => void;
  beforeEach(async () => {
    mock = installWailsMock();
    const info = await api.vault.open('/vaults/Notes');
    useAppStore.getState().setVault(info);
    useAppStore.getState().openNote('Docs/a.md');
    off = watchExternalPaths();
    return () => off();
  });

  it('moves the open tab when the core renames its file or its folder', () => {
    const id = useAppStore.getState().vault!.id;
    mock.emit('vault:paths-renamed', { vaultId: id, from: 'Docs/a.md', to: 'Docs/b.md' });
    expect(selectActivePath(useAppStore.getState())).toBe('Docs/b.md');
    mock.emit('vault:paths-renamed', { vaultId: id, from: 'Docs', to: 'Archive/Docs' });
    expect(selectActivePath(useAppStore.getState())).toBe('Archive/Docs/b.md');
  });

  it('closes the tabs below a path the core moved to the trash', () => {
    const id = useAppStore.getState().vault!.id;
    mock.emit('vault:path-removed', { vaultId: id, path: 'Docs' });
    expect(tabs()).not.toContain('Docs/a.md');
  });

  it('ignores events of another vault and stops after the unsubscribe', () => {
    const id = useAppStore.getState().vault!.id;
    mock.emit('vault:paths-renamed', { vaultId: 'other', from: 'Docs/a.md', to: 'x.md' });
    expect(selectActivePath(useAppStore.getState())).toBe('Docs/a.md');
    off();
    mock.emit('vault:paths-renamed', { vaultId: id, from: 'Docs/a.md', to: 'x.md' });
    expect(selectActivePath(useAppStore.getState())).toBe('Docs/a.md');
    expect(mock.listeners('vault:paths-renamed')).toBe(0);
  });

  it("applies to bookmarks and icons like the interface's own rename", () => {
    const b = useBookmarks.getState().pathRenamed;
    const i = useIcons.getState().pathRenamed;
    const calls: string[] = [];
    useBookmarks.setState({ pathRenamed: (f, t) => calls.push(`b ${f}>${t}`) });
    useIcons.setState({ pathRenamed: (f, t) => calls.push(`i ${f}>${t}`) });
    try {
      applyPathRenamed('a.md', 'c.md');
      expect(calls).toEqual(['b a.md>c.md', 'i a.md>c.md']);
    } finally {
      useBookmarks.setState({ pathRenamed: b });
      useIcons.setState({ pathRenamed: i });
    }
    expect(() => applyPathRemoved('zzz.md')).not.toThrow();
  });
});
