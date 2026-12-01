// Custom icons of files and folders (ADR-0071): a flat map path -> icon id in .clarae/icons.json,
// synced with the vault. Flat on purpose: the configuration files merge last-write-wins by top-level
// key (shared/go/merge), so two devices that set icons on two different files both keep theirs.
// An icon id is "<set>:<name>": "mui:RocketLaunch", "fa-solid:rocket", "fa-regular:star".

export type IconSet = 'mui' | 'fa-solid' | 'fa-regular';
export const ICON_SETS: readonly IconSet[] = ['mui', 'fa-solid', 'fa-regular'];

export type IconMap = Readonly<Record<string, string>>;

export interface IconId {
  set: IconSet;
  name: string;
}

/** The set and name of an id, or null for anything else (an unknown set, a missing name). */
export function parseIconId(id: string): IconId | null {
  const i = id.indexOf(':');
  if (i <= 0) return null;
  const set = id.slice(0, i) as IconSet;
  const name = id.slice(i + 1);
  return ICON_SETS.includes(set) && name ? { set, name } : null;
}

export const iconId = (set: IconSet, name: string): string => `${set}:${name}`;

/** The map of the file: string values with a valid id only, so a hand-edited file cannot break it. */
export function parseIcons(text: string): IconMap {
  if (!text.trim()) return {};
  try {
    const raw = JSON.parse(text) as unknown;
    if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return {};
    const out: Record<string, string> = {};
    for (const [path, id] of Object.entries(raw as Record<string, unknown>))
      if (path && typeof id === 'string' && parseIconId(id)) out[path] = id;
    return out;
  } catch {
    return {};
  }
}

/** The file's text, keys sorted so that two devices write the same bytes for the same map. */
export function serializeIcons(map: IconMap): string {
  const sorted: Record<string, string> = {};
  for (const k of Object.keys(map).sort()) sorted[k] = map[k]!;
  return JSON.stringify(sorted, null, 2) + '\n';
}

/** Sets (or, with null, removes) the icon of a path; the same map when nothing changes. */
export function setIcon(map: IconMap, path: string, id: string | null): IconMap {
  if (id === null) {
    if (!(path in map)) return map;
    const next = { ...map };
    delete next[path];
    return next;
  }
  return map[path] === id ? map : { ...map, [path]: id };
}

/** A file or folder was renamed or moved: its icon, and those of everything under a folder, follow. */
export function renamePaths(map: IconMap, from: string, to: string): IconMap {
  let changed = false;
  const next: Record<string, string> = {};
  for (const [path, id] of Object.entries(map)) {
    if (path === from || path.startsWith(from + '/')) {
      next[to + path.slice(from.length)] = id;
      changed = true;
    } else next[path] = id;
  }
  return changed ? next : map;
}

/** A file or folder was deleted: its icon, and those under it, go. */
export function removePath(map: IconMap, path: string): IconMap {
  const keys = Object.keys(map).filter((p) => p === path || p.startsWith(path + '/'));
  if (keys.length === 0) return map;
  const next = { ...map };
  for (const k of keys) delete next[k];
  return next;
}
