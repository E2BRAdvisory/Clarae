// "New spreadsheet / document / slide deck / technical drawing" (ADR-0074). The commands exist behind
// the reserved flags (features.sheets, documents, decks, cad: off by default), so nothing shows until
// M36 turns them on. The core makes the empty document (OfficeAPI.Blank), the file is written like any
// vault file and opens in a tab. Spread into the registry (commands/registry.ts); titles are
// "commands.<id>" with ':' and '-' mapped to '_'.
import i18next from 'i18next';
import { api } from '../app/api';
import { invalidateVault, uniqueName } from '../app/actions';
import { targetDir } from '../app/targetFolder';
import type { Command } from '../commands/registry';
import { useAppStore } from '../state/store';
import { infoOf, useSync } from '../state/sync';
import { dialog } from '../ui/dialogs';
import { decodeBase64 } from '../util/base64';
import { OFFICE_PARITY, officeFlagOn } from './flags';
import type { OfficeKind } from './types';
const canWrite = (): boolean => {
  const v = useAppStore.getState().vault;
  return v !== null && !infoOf(useSync.getState(), v.id).readOnly;
};

/**
 * Creates an empty document of a kind in opts.dir (else the folder chosen in the explorer or the
 * active document's, targetDir) and opens it. A DXF is text, so it is written as a note; the others
 * are bytes. The file is created only (no expected hash): the core refuses to overwrite one.
 */
export async function newOffice(kind: OfficeKind, opts: { dir?: string } = {}): Promise<string> {
  const vault = useAppStore.getState().vault;
  if (!vault) throw new Error('no vault is open');
  const blank = await api.office.blank(kind);
  const tree = await api.vault.listTree(vault.id);
  const path = uniqueName(
    tree,
    opts.dir ?? targetDir(),
    i18next.t(`office.names.${kind}`),
    blank.ext,
  );
  if (kind === 'cad') {
    await api.vault.writeNote(
      vault.id,
      path,
      new TextDecoder().decode(decodeBase64(blank.data)),
      '',
    );
  } else {
    await api.vault.writeBinary(vault.id, path, blank.data, '');
  }
  invalidateVault(vault.id);
  useAppStore.getState().openNote(path, { newTab: true });
  return path;
}

async function guard(p: Promise<unknown>): Promise<void> {
  try {
    await p;
  } catch (e) {
    await dialog.error(e);
  }
}

const command = (kind: OfficeKind, id: string): Command => ({
  id,
  group: 'file',
  feature: OFFICE_PARITY[kind],
  defaults: [],
  enabled: () => canWrite() && officeFlagOn(kind),
  run: () => guard(newOffice(kind)),
});

export const officeCommands: Command[] = [
  command('sheet', 'sheet:new'),
  command('textdoc', 'textdoc:new'),
  command('deck', 'deck:new'),
  command('cad', 'cad:new'),
];
