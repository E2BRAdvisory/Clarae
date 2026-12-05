import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { api, type VaultInfo } from '../app/api';
import { commandById } from '../commands/registry';
import { initI18n } from '../i18n';
import { useManaged } from '../state/managed';
import { useAppStore } from '../state/store';
import { installWailsMock, type WailsMock } from '../test/wails-mock';
import { dialog } from '../ui/dialogs';
import { decodeBase64 } from '../util/base64';
import { emptyLayout } from '../workspace/layout';
import { activeExporter, registerExporter, saveTextExport, type OfficeExporter } from './exporters';

let mock: WailsMock;
let vault: VaultInfo;
const offs: (() => void)[] = [];
let alert: ReturnType<typeof vi.spyOn>;
let error: ReturnType<typeof vi.spyOn>;

beforeEach(async () => {
  initI18n('en');
  mock = installWailsMock();
  alert = vi.spyOn(dialog, 'alert').mockResolvedValue(undefined);
  error = vi.spyOn(dialog, 'error').mockResolvedValue(undefined);
  useManaged.setState({ features: {} });
  vault = await api.vault.open('/vaults/Export');
  useAppStore.getState().setVault(vault);
  useAppStore.setState({ layout: emptyLayout() });
});
afterEach(() => {
  vi.restoreAllMocks();
  for (const off of offs.splice(0)) off();
  useManaged.setState({ features: {} });
});

const CASES: [string, OfficeExporter['kind'], string, string, string][] = [
  ['sheet:export-csv', 'sheet', 'csv', 'sheets', 'sheets.edit'],
  ['sheet:export-pdf', 'sheet', 'pdf', 'sheets', 'sheets.edit'],
  ['textdoc:export-pdf', 'textdoc', 'pdf', 'documents', 'documents.edit'],
  ['textdoc:export-md', 'textdoc', 'md', 'documents', 'documents.edit'],
  ['deck:export-pdf', 'deck', 'pdf', 'decks', 'decks.edit'],
  ['cad:export-svg', 'cad', 'svg', 'cad', 'cad.edit'],
  ['cad:export-pdf', 'cad', 'pdf', 'cad', 'cad.edit'],
  ['cad:export-png', 'cad', 'png', 'cad', 'cad.edit'],
];

const exporter = (
  kind: OfficeExporter['kind'],
  path: string,
  run: OfficeExporter['run'] = () => Promise.resolve(),
): OfficeExporter => ({ kind, path, actions: ['csv', 'pdf', 'md', 'svg', 'png'], run });
const register = (e: OfficeExporter): void => {
  offs.push(registerExporter(e));
};
const openTab = (path: string): void => useAppStore.getState().openNote(path, { newTab: true });

describe('the export commands of the office documents', () => {
  for (const [id, kind, action, flag, feature] of CASES) {
    describe(id, () => {
      const file = `doc.${{ sheet: 'xlsx', textdoc: 'docx', deck: 'pptx', cad: 'dxf' }[kind]}`;

      it('is registered with its parity feature and works on any vault, read-only included', () => {
        expect(commandById.get(id)?.feature).toBe(feature);
        expect(commandById.get(id)?.group).toBe('file');
      });

      it('is disabled without the flag, without a view, and for the wrong kind', () => {
        const c = commandById.get(id)!;
        useManaged.setState({ features: { [flag]: true } });
        openTab(file);
        expect(c.enabled?.()).toBe(false); // nothing registered yet
        register(exporter(kind === 'sheet' ? 'cad' : 'sheet', file));
        expect(c.enabled?.()).toBe(false); // another kind
        register(exporter(kind, file));
        expect(c.enabled?.()).toBe(true);
        useManaged.setState({
          features: { sheets: false, documents: false, decks: false, cad: false },
        });
        expect(c.enabled?.()).toBe(false); // flag off
      });

      it('runs the export of the view of the active tab only', async () => {
        useManaged.setState({ features: { [flag]: true } });
        const here = vi.fn(() => Promise.resolve());
        const elsewhere = vi.fn(() => Promise.resolve());
        register(exporter(kind, 'other.' + file, elsewhere));
        register(exporter(kind, file, here));
        openTab(file);
        await commandById.get(id)!.run();
        expect(here).toHaveBeenCalledWith(action);
        expect(elsewhere).not.toHaveBeenCalled();
      });
    });
  }

  it('is enabled only for the actions the view offers', () => {
    useManaged.setState({ features: { sheets: true } });
    openTab('a.xlsx');
    register({ ...exporter('sheet', 'a.xlsx'), actions: ['csv'] });
    expect(commandById.get('sheet:export-csv')?.enabled?.()).toBe(true);
    expect(commandById.get('sheet:export-pdf')?.enabled?.()).toBe(false);
  });

  it('stops being available when the view unmounts', () => {
    openTab('a.xlsx');
    const off = registerExporter(exporter('sheet', 'a.xlsx'));
    expect(activeExporter('sheet')?.path).toBe('a.xlsx');
    off();
    expect(activeExporter('sheet')).toBeUndefined();
  });

  it('shows a failure of the export instead of throwing', async () => {
    useManaged.setState({ features: { sheets: true } });
    openTab('a.xlsx');
    register(exporter('sheet', 'a.xlsx', () => Promise.reject(new Error('boom'))));
    await expect(commandById.get('sheet:export-csv')!.run()).resolves.toBeUndefined();
    expect(error).toHaveBeenCalledTimes(1);
  });
});

describe('saveTextExport', () => {
  it('hands the UTF-8 text to the native save dialog with the document name and the MIME type', async () => {
    await saveTextExport(vault.id, 'Data/Budget.xlsx', 'text/csv', 'a,b\nè,1\n', ' - Q1');
    const f = mock.fileExports.at(-1)!;
    expect(f.mime).toBe('text/csv');
    expect(f.name).toBe('Budget - Q1');
    expect(new TextDecoder().decode(decodeBase64(f.base64))).toBe('a,b\nè,1\n');
    expect(alert).toHaveBeenCalledTimes(1); // says where the file went
  });

  it('does nothing more when the dialog is cancelled', async () => {
    mock.exportCancelled = true;
    await expect(
      saveTextExport(vault.id, 'a.dxf', 'image/svg+xml', '<svg/>'),
    ).resolves.toBeUndefined();
    expect(mock.fileExports).toHaveLength(0);
    expect(alert).not.toHaveBeenCalled();
  });
});
