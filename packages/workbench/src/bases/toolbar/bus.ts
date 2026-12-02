// What the toolbar of the base in focus offers the command registry: a command (`bases:new-task`,
// `bases:focus-search`, `bases:add-view`) acts on the toolbar of the active tab, which registers
// its handlers while it is mounted. Keyed by vault and path; the toolbar mounted last wins when a
// base is open in two panes.

export interface BaseToolbarActions {
  /** Creates a task note in the folder of the base and opens it. */
  newTask: () => void;
  /** Moves the focus to the search field, expanding it. */
  focusSearch: () => void;
  /** Opens the view menu on its "add a view" step. */
  addView: () => void;
  /** The base can be written (not a read-only vault, a base that loaded). */
  canWrite: () => boolean;
}

const registered = new Map<string, BaseToolbarActions>();
const keyOf = (vaultId: string, path: string): string => `${vaultId}::${path}`;

/** Registers the actions of a toolbar; returns the function that withdraws them. */
export function registerBaseToolbar(
  vaultId: string,
  path: string,
  actions: BaseToolbarActions,
): () => void {
  const key = keyOf(vaultId, path);
  registered.set(key, actions);
  return () => {
    if (registered.get(key) === actions) registered.delete(key);
  };
}

export function baseToolbarFor(vaultId: string, path: string): BaseToolbarActions | null {
  return registered.get(keyOf(vaultId, path)) ?? null;
}
