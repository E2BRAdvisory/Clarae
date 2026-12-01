// Where a file or folder dragged in the explorer would go, and whether it may. The tree is always
// sorted (by name or date), so a drop has no position: on a folder it means "into it", on a file "into
// the file's folder", on the empty space of the tree "into the root of the vault".

export type DropReason = 'self' | 'descendant' | 'same-parent' | 'exists' | 'read-only';

export interface DropResult {
  /** The destination folder ('' = the root of the vault). */
  dir: string;
  ok: boolean;
  /** Why the drop is refused (or is a no-op), when it is. */
  reason?: DropReason;
}

/** The folder that holds a path ('' at the top level). */
export const parentOf = (path: string): string =>
  path.includes('/') ? path.slice(0, path.lastIndexOf('/')) : '';

const nameOf = (path: string): string => path.slice(path.lastIndexOf('/') + 1);

/** The destination folder of a drop over a row (null = the empty space of the tree). */
export function dirOfRow(over: { path: string; isDir: boolean } | null): string {
  if (!over) return '';
  return over.isDir ? over.path : parentOf(over.path);
}

/**
 * Whether `from` may be moved into `dir`. `from` is null when the dragged path is not known yet (the
 * browser only reveals a drag's data on drop): then only the vault's state is checked. `existing`
 * holds every path of the vault, also the hidden ones, so a move never lands on a file not shown.
 */
export function resolveDrop(
  from: string | null,
  dir: string,
  existing: ReadonlySet<string>,
  readOnly: boolean,
): DropResult {
  if (readOnly) return { dir, ok: false, reason: 'read-only' };
  if (from === null) return { dir, ok: true };
  if (dir === from) return { dir, ok: false, reason: 'self' };
  if (dir.startsWith(from + '/')) return { dir, ok: false, reason: 'descendant' };
  if (parentOf(from) === dir) return { dir, ok: false, reason: 'same-parent' };
  const to = (dir ? dir + '/' : '') + nameOf(from);
  if (existing.has(to)) return { dir, ok: false, reason: 'exists' };
  return { dir, ok: true };
}

/** The path `from` gets once moved into `dir`. */
export const movedPath = (from: string, dir: string): string =>
  (dir ? dir + '/' : '') + nameOf(from);

/** Auto-scroll while dragging near an edge: pixels per frame, negative upwards, 0 away from the edges. */
export function edgeScrollSpeed(
  y: number,
  top: number,
  bottom: number,
  edge = 32,
  max = 12,
): number {
  if (y < top + edge) return -Math.ceil(((top + edge - y) / edge) * max);
  if (y > bottom - edge) return Math.ceil(((y - (bottom - edge)) / edge) * max);
  return 0;
}
