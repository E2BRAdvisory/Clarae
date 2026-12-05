// The export actions of the office documents (sheet, document, slide deck, technical drawing). Each
// view registers what it can export while it is mounted, from its live model (so unsaved edits are
// exported too); a command reaches the exporter whose file is the active tab of the active pane, never
// one in a background tab (the same idea as deck/controller.ts and drawing/actions/active.ts).
import i18next from 'i18next';
import { api } from '../app/api';
import { useAppStore } from '../state/store';
import { dialog } from '../ui/dialogs';
import { encodeBase64 } from '../util/base64';
import { activeTab } from '../workspace/layout';
import type { OfficeKind } from './types';

export type ExportAction = 'csv' | 'pdf' | 'md' | 'svg' | 'html' | 'png';

export interface OfficeExporter {
  kind: OfficeKind;
  /** The vault path of the file this view shows. */
  path: string;
  /** What this view can export (the others are disabled). */
  actions: readonly ExportAction[];
  /** Runs one export. Errors reach the caller, which shows them translated. */
  run(action: ExportAction): Promise<void>;
}

const views: OfficeExporter[] = [];
const listeners = new Set<() => void>();
let version = 0;

const bump = (): void => {
  version++;
  for (const l of listeners) l();
};

/** Makes `e` available to the commands; returns the way to take it away. */
export function registerExporter(e: OfficeExporter): () => void {
  views.push(e);
  bump();
  return () => {
    const i = views.indexOf(e);
    if (i >= 0) views.splice(i, 1);
    bump();
  };
}

/** For useSyncExternalStore: the ribbon enables its buttons when the (lazy) view registers. */
export const subscribeExporters = (l: () => void): (() => void) => {
  listeners.add(l);
  return () => listeners.delete(l);
};
export const exportersVersion = (): number => version;

/** The exporter of the active tab, when that tab is a file of `kind`. */
export function activeExporter(kind: OfficeKind): OfficeExporter | undefined {
  const path = activeTab(useAppStore.getState().layout)?.path;
  if (path === undefined) return undefined;
  for (let i = views.length - 1; i >= 0; i--)
    if (views[i]!.path === path && views[i]!.kind === kind) return views[i];
  return undefined;
}

/**
 * Asks where to save (native dialog) a picture of a document (PNG, given as base64) and says where it
 * went; cancelling the dialog is not an error. The name is the document's, without its extension.
 */
export async function savePictureExport(
  vaultId: string,
  path: string,
  base64: string,
  suffix = '',
): Promise<void> {
  const name = (path.split('/').pop() ?? path).replace(/\.[^./]+$/, '') + suffix;
  const res = await api.exporter.saveFile(vaultId, name, 'image/png', base64);
  if (res.cancelled) return;
  await dialog.alert(
    i18next.t('office.export.title'),
    i18next.t('office.export.done', { path: res.path }),
  );
}

/**
 * Asks where to save (native dialog) a text export of a document (CSV, Markdown, SVG) and says where
 * it went; cancelling the dialog is not an error. The name is the document's, without extension: the
 * MIME type decides it (ExportAPI.SaveFile).
 */
export async function saveTextExport(
  vaultId: string,
  path: string,
  mime: 'text/csv' | 'text/markdown' | 'image/svg+xml',
  text: string,
  suffix = '',
): Promise<void> {
  // the document's name without its extension, whatever the flags: the MIME type gives the new one
  const name = (path.split('/').pop() ?? path).replace(/\.[^./]+$/, '') + suffix;
  const res = await api.exporter.saveFile(
    vaultId,
    name,
    mime,
    encodeBase64(new TextEncoder().encode(text)),
  );
  if (res.cancelled) return;
  await dialog.alert(
    i18next.t('office.export.title'),
    i18next.t('office.export.done', { path: res.path }),
  );
}
