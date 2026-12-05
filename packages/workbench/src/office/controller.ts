// The office tabs, for the generic commands (office:undo, office:redo...): each view registers what a
// command may do while it is mounted, and a command reaches the one whose file is the active tab of the
// active pane, so a document in a background tab or pane is never touched by mistake (the same idea as
// office/exporters.ts). deck/controller.ts keeps what only a deck does.
import { useAppStore } from '../state/store';
import { activeTab } from '../workspace/layout';
import type { OfficeFind, OfficeKind, OfficeSelectionInfo } from './types';

export interface OfficeController {
  kind: OfficeKind;
  /** The vault path of the file this view shows. */
  path: string;
  /** True while the document cannot be changed (protected file, read-only vault, not loaded yet). */
  readOnly(): boolean;
  canUndo(): boolean;
  canRedo(): boolean;
  undo(): void;
  redo(): void;
  /** Absent = the search commands are disabled. */
  find?: OfficeFind;
  /** Shows the search bar (with the replace field in front when asked); the editor draws it. */
  openFind?(replace: boolean): void;
  clipboard?: { copy(): void; cut(): void; paste(): void };
  selectionInfo?(): OfficeSelectionInfo;
}

const views: OfficeController[] = [];
const listeners = new Set<() => void>();
let version = 0;
const changed = (): void => {
  version++;
  listeners.forEach((l) => l());
};

/** Makes `c` available to the commands; returns the way to take it away. */
export function registerOffice(c: OfficeController): () => void {
  views.push(c);
  changed();
  return () => {
    const i = views.indexOf(c);
    if (i >= 0) views.splice(i, 1);
    changed();
  };
}

/** For useSyncExternalStore: re-reads when a view comes or goes. */
export const subscribeOffice = (l: () => void): (() => void) => {
  listeners.add(l);
  return () => listeners.delete(l);
};
export const officeVersion = (): number => version;

/** The view of the active tab, when that tab is an office document (of `kind`, when given). */
export function activeOffice(kind?: OfficeKind): OfficeController | null {
  const path = activeTab(useAppStore.getState().layout)?.path;
  if (path === undefined) return null;
  for (let i = views.length - 1; i >= 0; i--) {
    const v = views[i]!;
    if (v.path === path && (kind === undefined || v.kind === kind)) return v;
  }
  return null;
}
