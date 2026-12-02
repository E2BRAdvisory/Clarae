// "New base": a minimal .base with a table of the notes of the current folder; "Add kanban": a .base
// with a kanban view of them (ADR-0072).
import i18next from 'i18next';
import { api } from '../app/api';
import { invalidateVault, uniqueName } from '../app/actions';
import { folderOf } from '../drawing/scene';
import { targetDir } from '../app/targetFolder';
import { useAppStore } from '../state/store';
import { activeTab } from '../workspace/layout';
import type { BaseViewInfo } from './types';

/** Creates a base next to the active note (or in opts.dir) and opens it. */
export async function newBase(opts: { dir?: string } = {}): Promise<string> {
  return create(opts.dir, 'Base', (dir) => api.bases.newContent(dir));
}

/**
 * Creates a base with a kanban view of the notes of a folder: opts.dir, or the folder chosen in the
 * file explorer, or the active document's (targetDir).
 */
export async function newKanban(opts: { dir?: string } = {}): Promise<string> {
  return create(opts.dir ?? targetDir(), 'Kanban', (dir) => api.bases.newKanbanContent(dir));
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

/**
 * Creates a task note in the folder of the kanban at basePath (a new note, "New task" with a name of
 * its own) and opens it in a new tab. The properties come from the core for the kanban view shown (the
 * first kanban view when another layout is shown); a base without one gets a note with only its title.
 */
export async function newTask(o: {
  vaultId: string;
  basePath: string;
  views: readonly Pick<BaseViewInfo, 'type'>[];
  viewIndex: number;
}): Promise<string> {
  const title = i18next.t('bases.kanban.newTaskTitle');
  const kanban =
    o.views[o.viewIndex]?.type === 'kanban'
      ? o.viewIndex
      : o.views.findIndex((v) => v.type === 'kanban');
  const dir = folderOf(o.basePath);
  const tree = await api.vault.listTree(o.vaultId);
  const path = uniqueName(tree, dir, title, '.md');
  const content =
    kanban >= 0
      ? await api.bases.newTaskContent(o.vaultId, o.basePath, kanban, title)
      : `# ${title}\n`;
  // No expected hash: a new file, which the core refuses to overwrite.
  await api.vault.writeNote(o.vaultId, path, content, '');
  invalidateVault(o.vaultId);
  useAppStore.getState().openNote(path, { newTab: true });
  return path;
}
