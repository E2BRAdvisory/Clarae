// "New spreadsheet / document / slide deck / technical drawing" (ADR-0074). The commands exist behind
// the reserved flags (features.sheets, documents, decks, cad: off by default), so nothing shows until
// M36 turns them on. The core makes the empty document (OfficeAPI.Blank), the file is written like any
// vault file and opens in a tab. Spread into the registry (commands/registry.ts); titles are
// "commands.<id>" with ':' and '-' mapped to '_'.
import i18next from 'i18next';
import { Feature } from '@clarae/api-client/features';
import { api } from '../app/api';
import { invalidateVault, uniqueName } from '../app/actions';
import { targetDir } from '../app/targetFolder';
import type { Command } from '../commands/registry';
import { featureOn, useManaged } from '../state/managed';
import { useAppStore } from '../state/store';
import { infoOf, useSync } from '../state/sync';
import { dialog } from '../ui/dialogs';
import { decodeBase64 } from '../util/base64';

/** The kinds of OfficeAPI.Blank, with the flag that turns each on. */
export type OfficeKind = 'sheet' | 'textdoc' | 'deck' | 'cad';

const FLAG: Record<OfficeKind, Feature> = {
  sheet: Feature.Sheets,
  textdoc: Feature.Documents,
  deck: Feature.Decks,
  cad: Feature.Cad,
};

const flagOn = (name: Feature): boolean => featureOn(useManaged.getState().features, name);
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

const command = (
  kind: OfficeKind,
  id: string,
  feature: 'sheets.edit' | 'documents.edit' | 'decks.edit' | 'cad.edit',
): Command => ({
  id,
  group: 'file',
  feature,
  defaults: [],
  enabled: () => canWrite() && flagOn(FLAG[kind]),
  run: () => guard(newOffice(kind)),
});

export const officeCommands: Command[] = [
  command('sheet', 'sheet:new', 'sheets.edit'),
  command('textdoc', 'textdoc:new', 'documents.edit'),
  command('deck', 'deck:new', 'decks.edit'),
  command('cad', 'cad:new', 'cad.edit'),
];
