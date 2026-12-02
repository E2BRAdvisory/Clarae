// The folder where a file created from the ribbon or the palette goes: the folder chosen in the file
// explorer, or else the folder of the active document (M34-S1).
import { folderOf } from '../settings/locations';
import { selectActivePath, useAppStore, type ExplorerFocus } from '../state/store';

/**
 * The folder for a new file. A folder clicked in the explorer wins while the active file is still
 * the one of that moment (opening another file moves the target to that file's folder); a clicked
 * file means its folder; otherwise the folder of the active document, or the vault root.
 */
export function targetDir(
  focus: ExplorerFocus | null = useAppStore.getState().explorerFocus,
  activePath: string | null = selectActivePath(useAppStore.getState()),
): string {
  if (focus && focus.activePath === activePath) {
    return focus.isDir ? focus.path : folderOf(focus.path);
  }
  return folderOf(activePath);
}
