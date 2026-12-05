// What the interface does once a path of the open vault is renamed, moved or removed: open tabs, bookmarks
// and icons follow it. The user's own rename and delete (actions.ts) and the ones an agent makes through
// the MCP server (ADR-0079; the core says so with vault:paths-renamed and vault:path-removed, because the
// watcher alone cannot tell a rename from a delete plus a create) go through the same two functions.
import { useBookmarks } from '../bookmarks/store';
import { useIcons } from '../icons/store';
import { useAppStore } from '../state/store';
import { api } from './api';
import { Events } from './events';

/** Tabs, bookmarks and icons of the path (a folder moves everything below it) follow its new place. */
export function applyPathRenamed(from: string, to: string): void {
  useAppStore.getState().pathRenamed(from, to);
  useBookmarks.getState().pathRenamed(from, to);
  useIcons.getState().pathRenamed(from, to);
}

/** The tabs of the path (or of everything below a folder) close and its icon goes. */
export function applyPathRemoved(path: string): void {
  useAppStore.getState().pathRemoved(path);
  useIcons.getState().pathRemoved(path);
}

/**
 * Listens to the renames and removals the core reports on its own. Only the vault in front matters:
 * the layout, bookmarks and icons in memory are its own. Returns the function that stops listening.
 */
export function watchExternalPaths(): () => void {
  const inFront = (vaultId: string): boolean => useAppStore.getState().vault?.id === vaultId;
  const offRenamed = api.on(Events.vaultPathsRenamed, (p) => {
    if (inFront(p.vaultId)) applyPathRenamed(p.from, p.to);
  });
  const offRemoved = api.on(Events.vaultPathRemoved, (p) => {
    if (inFront(p.vaultId)) applyPathRemoved(p.path);
  });
  return () => {
    offRenamed();
    offRemoved();
  };
}
