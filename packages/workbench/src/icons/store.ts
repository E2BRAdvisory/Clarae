// The custom icons of the open vault (.clarae/icons.json, ADR-0071). Loaded and reset with the vault,
// saved after a short delay, reloaded when the file changes from outside (sync, another editor), like
// the bookmarks (bookmarks/store.ts).
import { create } from 'zustand';
import { api } from '../app/api';
import { Events } from '../app/events';
import { useAppStore } from '../state/store';
import { infoOf, useSync } from '../state/sync';
import { registerNoteFlusher } from '../workspaces/flush';
import { configFile } from '../platform/vaultPaths';
import {
  parseIcons,
  removePath,
  renamePaths,
  serializeIcons,
  setIcon,
  type IconMap,
} from './model';

export const ICONS_FILE = 'icons.json';
const SAVE_DELAY_MS = 300;

interface IconsState {
  vaultId: string | null;
  map: IconMap;
  /** Sets or (null) removes the icon of a path; false when the vault is read-only. */
  set: (path: string, id: string | null) => boolean;
  pathRenamed: (from: string, to: string) => void;
  pathRemoved: (path: string) => void;
  load: (vaultId: string) => Promise<void>;
  reset: () => void;
  flush: () => Promise<void>;
}

let timer: ReturnType<typeof setTimeout> | undefined;
let pending = false;
let lastWritten = '';
let off: (() => void) | null = null;

/** Icons of a read-only vault (a viewer's mount) are shown but cannot be changed. */
export function iconsReadOnly(vaultId: string | null): boolean {
  return !vaultId || infoOf(useSync.getState(), vaultId).readOnly;
}

export const useIcons = create<IconsState>((set, get) => {
  const write = async (): Promise<void> => {
    clearTimeout(timer);
    const { vaultId, map } = get();
    if (!pending || !vaultId) return;
    pending = false;
    const text = serializeIcons(map);
    lastWritten = text;
    try {
      await api.vault.writeConfig(vaultId, ICONS_FILE, text);
    } catch {
      /* the next change retries; the map in memory stays in force */
    }
  };
  const change = (map: IconMap): void => {
    if (map === get().map) return;
    set({ map });
    pending = true;
    clearTimeout(timer);
    timer = setTimeout(() => void write(), SAVE_DELAY_MS);
  };

  return {
    vaultId: null,
    map: {},

    set(path, id) {
      const { vaultId, map } = get();
      if (!vaultId || iconsReadOnly(vaultId)) return false;
      change(setIcon(map, path, id));
      return true;
    },

    // A rename or a deletion already happened on disk: the map follows even in a read-only vault.
    pathRenamed(from, to) {
      if (get().vaultId) change(renamePaths(get().map, from, to));
    },
    pathRemoved(path) {
      if (get().vaultId) change(removePath(get().map, path));
    },

    async load(vaultId) {
      off?.();
      off = api.on(Events.vaultFileChanged, (p) => {
        if (
          p.vaultId !== get().vaultId ||
          !p.paths.some((path) => configFile(path) === ICONS_FILE) ||
          pending
        )
          return;
        void api.vault
          .readConfig(p.vaultId, ICONS_FILE)
          .then((text) => {
            if (text === lastWritten || get().vaultId !== p.vaultId) return;
            lastWritten = text;
            set({ map: parseIcons(text) });
          })
          .catch(() => undefined);
      });
      set({ vaultId, map: {} });
      pending = false;
      try {
        const text = await api.vault.readConfig(vaultId, ICONS_FILE);
        if (get().vaultId !== vaultId) return;
        lastWritten = text;
        set({ map: parseIcons(text) });
      } catch {
        /* no icons: the defaults show */
      }
    },

    reset() {
      off?.();
      off = null;
      clearTimeout(timer);
      pending = false;
      lastWritten = '';
      set({ vaultId: null, map: {} });
    },

    flush: write,
  };
});

registerNoteFlusher(() => useIcons.getState().flush());

// The map follows the open vault.
useAppStore.subscribe((s, prev) => {
  if (s.vault?.id === prev.vault?.id) return;
  void useIcons.getState().flush(); // changes still waiting belong to the vault being left
  if (s.vault) void useIcons.getState().load(s.vault.id);
  else useIcons.getState().reset();
});

/** Which path the icon picker is open for (null = closed). */
export const useIconPicker = create<{
  target: string | null;
  open: (path: string) => void;
  close: () => void;
}>((set) => ({
  target: null,
  open: (path) => set({ target: path }),
  close: () => set({ target: null }),
}));
