// "New base": a minimal .base with a table of the notes of the current folder; "Add kanban": a .base
// with a kanban view of them (ADR-0072).
import { api } from '../app/api';
import { invalidateVault, uniqueName } from '../app/actions';
import { folderOf } from '../drawing/scene';
import { useAppStore } from '../state/store';
import { activeTab } from '../workspace/layout';

/** Creates a base next to the active note (or in opts.dir) and opens it. */
export async function newBase(opts: { dir?: string } = {}): Promise<string> {
  return create(opts.dir, 'Base', (dir) => api.bases.newContent(dir));
}

/** Creates a base with a kanban view of the notes of the folder (opts.dir or the active note's). */
export async function newKanban(opts: { dir?: string } = {}): Promise<string> {
  return create(opts.dir, 'Kanban', (dir) => api.bases.newKanbanContent(dir));
}

async function create(
  dirOpt: string | undefined,
  name: string,
  content: (dir: string) => Promise<string>,
): Promise<string> {
  const { vault, layout } = useAppStore.getState();
  if (!vault) throw new Error('no vault is open');
  const tab = activeTab(layout);
  const dir = dirOpt ?? (tab ? folderOf(tab.path) : '');
  const tree = await api.vault.listTree(vault.id);
  const path = uniqueName(tree, dir, name, '.base');
  await api.vault.writeNote(vault.id, path, await content(dir), '');
  invalidateVault(vault.id);
  useAppStore.getState().openNote(path, { newTab: true });
  return path;
}
