// In-memory implementation of the Wails bindings used by unit tests (Vitest)
// and by Playwright runs in a plain browser, where there is no Go backend.
// It mirrors the observable behavior of the Go backend closely enough for UI
// work: link resolution, backlinks, search, suggestions, properties, rename
// with link updates, attachments and vault settings files.
// Install with installWailsMock() before the application modules are used.
import { parseDocument } from 'yaml';
import { extract, splitFrontmatter } from '@clarae/markdown';
import { linkInfo } from '../../app/api';
import type { FileChange } from '../../app/events';
import { Events } from '../../app/events';
import { buildMockGraph, nodeKind } from '../../graph/mockBuild';
import { capabilitiesFor, type Capabilities } from '../../platform';
import { checkPassphrase } from '../../sync/strength';
import { syntheticGraph } from '../../graph/synthetic';
import type { GraphData, GraphOptions } from '../../graph/types';
import { enforceSystem, isManaged, makeBasesAPI } from './bases';
import { notesMock } from './notes';
import { createHistoryAPI, newMockHistory, type MockHistory } from './history';
import { mockMergeEdit, type MergeEditResult } from './mergeEdit';
import { createImporterMock } from '../../importer/mock';
import { createUpdaterMock } from '../../updater/mock';
import { createWebViewMock, type MockWebView } from './webview';
import { createTerminalMock, type MockTerminal } from './terminal';
import { createMCPMock, type MockMCP } from './mcp';
import { createPresenceMock, type MockPresence } from './presence';
import { createOfficeEngine, officeEngineAvailable } from './officeEngine';
import type {
  AppSettings,
  ConfigState,
  DirectoryGroup,
  DirectoryUser,
  MountState,
  NewGrant,
  Share,
  ShareGrant,
  SharePage,
  ShareUpdate,
  AuthState,
  BinaryContent,
  CloudVault,
  ConflictAction,
  ConflictTexts,
  CloudDevice,
  CloudUsage,
  DiskEncryption,
  Entry,
  Mention,
  NoteContent,
  NoteLink,
  PropertyKey,
  RenamePlan,
  RevisionInfo,
  SearchHit,
  SearchResults,
  Suggestion,
  SyncConflict,
  ExportResult,
  SyncLinkInfo,
  SyncStatus,
  TagCount,
  UnsentItem,
  VaultInfo,
  WriteResult,
} from '../../app/api';

type Handler = (...data: unknown[]) => void;

export interface MockVault {
  info: VaultInfo;
  /** Text files: path -> content. Includes .clarae/*.json settings. */
  files: Map<string, string>;
  /** Binary attachments: path -> base64. */
  binaries: Map<string, string>;
}

/** State behind the SyncAPI/VaultCryptoAPI mock; tests seed and inspect it. */
export interface MockSync {
  /** Per local vault id: link info, plus the secrets of a private vault. */
  links: Map<string, SyncLinkInfo & { passphrase?: string; recoveryKey?: string }>;
  status: Map<string, SyncStatus>;
  conflicts: Map<string, SyncConflict[]>;
  conflictTexts: Map<number, ConflictTexts>;
  resolved: { vaultId: string; id: number; action: ConflictAction; merged: string }[];
  history: Map<string, RevisionInfo[]>; // key: vaultId + '|' + path
  revisionTexts: Map<string, string>; // key: vaultId + '|' + path + '|' + rev
  restored: { vaultId: string; path: string; rev: number }[];
  /** The cloud's vaults and the account's devices and usage, as the API describes them. */
  cloudVaults: CloudVault[];
  devices: CloudDevice[];
  usage: CloudUsage;
  disk: DiskEncryption;
  /** Passphrase and recovery key that unlock a cloud vault being linked on a new device. */
  secrets: Map<string, { passphrase: string; recoveryKey: string }>;
  /** Per local vault id: what the device does not send (SyncAPI.Unsent, ADR-0066). */
  unsent: Map<string, UnsentItem[]>;
  /** The calls of SyncAPI.RetryUnsent, in order. */
  retried: { vaultId: string; paths: string[] }[];
}

/**
 * State behind the SharingAPI mock: tests seed invitations and read what the UI did. Shares, grants
 * and the directory are the types of the API (ADR-0045 §6).
 */
export interface MockSharing {
  invitations: Share[];
  /** Accepted shares; accepting an invitation adds one. */
  mounts: MountState[];
  /** Shares created (or managed) by the user, on any vault; no `my_permission` for the owner. */
  owned: Share[];
  /** Received shares already answered (accepted or declined), as ListShares("received") lists them. */
  received: Share[];
  /** The directory: users and groups to share with. */
  users: DirectoryUser[];
  groups: DirectoryGroup[];
  /** Files that appear in a mount when it is opened: share id -> path -> text. */
  mountFiles: Map<string, Record<string, string>>;
  declined: string[];
  revoked: string[];
}

export interface WailsMock {
  /** The native views of the applications (WebViewAPI): what the UI asked for, and a way to answer. */
  webview: MockWebView;
  /** The shells of the integrated terminal (TerminalAPI): what the UI asked for, and a way to answer. */
  terminal: MockTerminal;
  /** The MCP server for external agents (MCPAPI, settings.mcp). */
  mcp: MockMCP;
  /** The presence hub (PresenceAPI, ADR-0065): what the UI watched and sent, and a way to say who is in a file. */
  presence: MockPresence;
  sync: MockSync;
  sharing: MockSharing;
  /** Local file snapshots (HistoryAPI). */
  history: MockHistory;
  /** The configuration of the (mock) server. */
  config: ConfigState;
  /** SVG previews of drawings by content hash, "<hash>.dark" for the dark theme (DrawingAPI cache). */
  previews: Map<string, string>;
  vaults: Map<string, MockVault>;
  /** Vaults exported to ZIP (VaultAPI.ExportZip); set `exportCancelled` to simulate a cancelled dialog. */
  exports: string[];
  exportCancelled: boolean;
  /** VaultAPI.OpenWithSystemApp / RevealInFolder / DownloadFile calls, as "vaultId:path". */
  systemOpens: string[];
  reveals: string[];
  downloads: string[];
  /** ExportAPI: standalone HTML files "saved" (cancelled when `exportCancelled`) and print requests. */
  htmlExports: { vaultId: string; name: string; html: string }[];
  /** ExportAPI.SaveFile: PNG/SVG/PDF/JSON files "saved" through the native dialog. */
  fileExports: { vaultId: string; name: string; mime: string; base64: string }[];
  /** DrawingAPI.WriteExport: auto-exported files by vault path. */
  drawingExports: Map<string, string>;
  /**
   * VaultAPI.MergeEdit: false stands for a change of the file by another user of a shared vault
   * (only Markdown is merged then); the calls are recorded as "path".
   */
  mergeSameAuthor: boolean;
  merges: string[];
  prints: number;
  /** Calls of the runtime Quit (the desktop window closing after a flush). */
  quits: number;
  /** Calls of VaultCryptoAPI.Activity (user activity reported for the idle lock). */
  activity: number;
  recent: VaultInfo[];
  settings: AppSettings;
  auth: AuthState;
  emit: (name: string, payload: unknown) => void;
  /** Handlers registered through EventsOn, for assertions. */
  listeners: (name: string) => number;
  /**
   * The cloud vault is deleted from the console or another device: like the core, the folders
   * linked to it are disconnected (their files stay), then `vault:cloud-deleted` and a `sync:status`
   * carrying the reason are emitted for each.
   */
  deleteCloudVaultElsewhere: (cloudVaultId: string) => void;
}

/**
 * sync.CloudVaultDeletedMessage: the Status.Error of a folder whose cloud vault was deleted
 * elsewhere.
 */
export const CLOUD_VAULT_DELETED_MESSAGE =
  'the cloud vault was deleted: this folder was disconnected and keeps its files (restore the vault from the console, then connect the folder again)';

/** The page size of the mock's ListShares: the server's default for GET /shares. */
const SHARE_PAGE = 100;

export function hashOf(s: string): string {
  let h = 2166136261;
  for (let i = 0; i < s.length; i++) {
    h ^= s.charCodeAt(i);
    h = Math.imul(h, 16777619) >>> 0;
  }
  return h.toString(16).padStart(8, '0').repeat(8);
}

const isNote = (p: string): boolean => p.endsWith('.md');
const isStructured = (p: string): boolean => /\.(excalidraw|canvas)$/.test(p);

/** The Markdown an indexer would read out of a drawing or canvas: its texts, links and files. */
function structuredSource(path: string, src: string): string {
  try {
    const o = JSON.parse(src) as {
      elements?: { text?: string; link?: string }[];
      nodes?: { type?: string; text?: string; file?: string }[];
    };
    const parts: string[] = [];
    for (const e of o.elements ?? []) parts.push(e.text ?? '', e.link ?? '');
    for (const n of o.nodes ?? [])
      parts.push(n.type === 'file' ? `![[${n.file ?? ''}]]` : (n.text ?? ''));
    return parts.filter(Boolean).join('\n\n');
  } catch {
    return '';
  }
}
const baseName = (p: string): string => p.slice(p.lastIndexOf('/') + 1);
const stem = (p: string): string => baseName(p).replace(/\.md$/, '');
const dirOf = (p: string): string => (p.includes('/') ? p.slice(0, p.lastIndexOf('/')) : '');
const lower = (s: string): string => s.toLowerCase();
/** The extension of a file name, without the dot and in lower case; "" for a name that has none. */
const extOf = (p: string): string => {
  const name = baseName(p);
  const i = name.lastIndexOf('.');
  return i <= 0 ? '' : lower(name.slice(i + 1));
};

/**
 * The Suggestion.Kind the core gives, in the quick switcher, to the files that are not Markdown
 * notes (links.SuggestFiles): by extension, whatever its case. A presentation is a note for the index.
 */
const SWITCHER_FILE_KINDS = new Map<string, string>([
  ['marp', 'note'],
  ['webapp', 'webapp'],
  ['canvas', 'canvas'],
  ['base', 'base'],
  ['excalidraw', 'drawing'],
]);

function entriesOf(v: MockVault): Entry[] {
  const out: Entry[] = [];
  const dirs = new Set<string>();
  // Device-local files inside .clarae/ are not part of the vault tree (pathrules.IsExcluded).
  const all = [...v.files.keys(), ...v.binaries.keys()].filter(
    (p) =>
      !/^\.clarae\/(workspace[^/]*\.json|(index|sync|app)\.db[^/]*|cache\/.*|snapshots\/.*)$/.test(
        p,
      ),
  );
  for (const path of all) {
    const parts = path.split('/');
    for (let i = 1; i < parts.length; i++) dirs.add(parts.slice(0, i).join('/'));
  }
  for (const d of dirs) {
    out.push({ path: d, name: baseName(d), isDir: true, kind: '', size: 0, mtime: new Date() });
  }
  for (const path of all) {
    const text = v.files.get(path);
    out.push({
      path,
      name: baseName(path),
      isDir: false,
      kind: isNote(path) ? 'md' : 'other',
      size: text?.length ?? 0,
      mtime: new Date(),
    });
  }
  return out.sort((a, b) => a.path.localeCompare(b.path));
}

function changeOf(v: MockVault, path: string, created: boolean): FileChange {
  const file = v.files.get(path) ?? v.binaries.get(path);
  const isDir =
    file === undefined &&
    [...v.files.keys(), ...v.binaries.keys()].some((p) => p.startsWith(path + '/'));
  if (file === undefined && !isDir) return { type: 'delete', path };
  const entry: Entry = {
    path,
    name: baseName(path),
    isDir,
    kind: isDir ? '' : isNote(path) ? 'md' : 'other',
    size: isDir ? 0 : (v.files.get(path)?.length ?? 0),
    mtime: new Date().toISOString(),
  };
  return { type: isDir || created ? 'create' : 'modify', path, entry };
}

function fuzzy(query: string, text: string): number {
  const q = lower(query.trim());
  const t = lower(text);
  if (!q) return 1;
  if (t === q) return 1000;
  if (t.startsWith(q)) return 800;
  if (t.split(/[^\p{L}\p{N}]+/u).some((w) => w.startsWith(q))) return 600;
  if (t.includes(q)) return 400;
  let i = 0;
  for (const c of q) {
    i = t.indexOf(c, i);
    if (i < 0) return 0;
    i++;
  }
  return 100;
}

/** Resolves a link target like internal/links.Resolver (shortest path, aliases). */
function resolve(v: MockVault, from: string, target: string): string {
  const t = target.trim().replace(/^\//, '');
  if (!t) return from;
  const paths = [...v.files.keys(), ...v.binaries.keys()];
  const byLower = new Map(paths.map((p) => [lower(p), p]));
  if (t.startsWith('./') || t.startsWith('../')) {
    const parts = [...(dirOf(from) ? dirOf(from).split('/') : []), ...t.split('/')];
    const stack: string[] = [];
    for (const p of parts) {
      if (p === '..') stack.pop();
      else if (p !== '.') stack.push(p);
    }
    const joined = stack.join('/');
    return byLower.get(lower(joined)) ?? byLower.get(lower(joined + '.md')) ?? '';
  }
  for (const c of [t, t + '.md']) if (byLower.has(lower(c))) return byLower.get(lower(c)) ?? '';
  const dir = dirOf(from);
  if (dir) {
    for (const c of [`${dir}/${t}`, `${dir}/${t}.md`]) {
      if (byLower.has(lower(c))) return byLower.get(lower(c)) ?? '';
    }
  }
  const key = lower(t.replace(/\.md$/, '').split('/').pop() ?? t);
  let cands = paths.filter((p) => (isNote(p) ? lower(stem(p)) : lower(baseName(p))) === key);
  if (t.includes('/')) {
    const suffix = '/' + lower(t.replace(/\.md$/, ''));
    cands = cands.filter((p) => ('/' + lower(p.replace(/\.md$/, ''))).endsWith(suffix));
  }
  if (cands.length === 0) {
    cands = [...v.files.entries()]
      .filter(
        ([p, c]) => isNote(p) && extract(stem(p), c).aliases.some((a) => lower(a) === lower(t)),
      )
      .map(([p]) => p);
  }
  cands.sort(
    (a, b) =>
      Number(dirOf(b) === dir) - Number(dirOf(a) === dir) ||
      a.length - b.length ||
      a.localeCompare(b),
  );
  return cands[0] ?? '';
}

/** Status.unsent as the core counts it: what calls for the user, not the informative entries nor
 * the files waiting for a server change to merge (Engine.unsentCount). */
export function unsentCount(items: UnsentItem[]): number {
  return items.filter((it) => !it.info && it.reason !== 'awaiting-merge').length;
}

export function installWailsMock(seed?: Partial<WailsMock>): WailsMock {
  const handlers = new Map<string, Set<Handler>>();
  const mock: WailsMock = {
    sync: seed?.sync ?? {
      links: new Map(),
      status: new Map(),
      conflicts: new Map(),
      conflictTexts: new Map(),
      resolved: [],
      history: new Map(),
      revisionTexts: new Map(),
      restored: [],
      cloudVaults: [],
      devices: [
        {
          id: 'dev-1',
          name: 'This computer',
          platform: 'macos',
          app_version: '0.0.1',
          created_at: '2026-01-01T00:00:00Z',
          current: true,
        },
      ],
      usage: { used_bytes: 0, quota_bytes: 5 * 1024 ** 3, level: 'ok' },
      disk: 'encrypted',
      secrets: new Map(),
      unsent: new Map(),
      retried: [],
    },
    history: seed?.history ?? newMockHistory(),
    sharing: {
      invitations: [],
      mounts: [],
      owned: [],
      received: [],
      users: [],
      groups: [],
      mountFiles: new Map(),
      declined: [],
      revoked: [],
    },
    config: { version: 0, config: {}, lockedKeys: [], managed: false, fetchedAt: '', features: {} },
    previews: new Map<string, string>(),
    vaults: seed?.vaults ?? new Map<string, MockVault>(),
    exports: [],
    systemOpens: [],
    reveals: [],
    downloads: [],
    exportCancelled: false,
    htmlExports: [],
    fileExports: [],
    drawingExports: new Map<string, string>(),
    mergeSameAuthor: true,
    merges: [],
    prints: 0,
    quits: 0,
    activity: 0,
    recent: seed?.recent ?? [],
    settings: seed?.settings ?? { language: '', theme: 'system', trashMode: 'vault' },
    auth: seed?.auth ?? {
      status: 'signed_out',
      serverUrl: '',
      profile: { userId: '', username: '', email: '', displayName: '', role: '' },
      deviceId: '',
      error: '',
    },
    emit: (name, payload) => {
      for (const h of handlers.get(name) ?? []) h(payload);
      // The profile turns applications off: the core closes their views (webview:closed, `disabled`).
      if (
        name === Events.configUpdated &&
        (payload as ConfigState).features?.['web_viewer'] === false
      )
        mock.webview?.endViews(null, 'disabled');
    },
    listeners: (name) => handlers.get(name)?.size ?? 0,
    deleteCloudVaultElsewhere: () => undefined, // set with the SyncAPI below
    webview: undefined as unknown as MockWebView, // set with the WebViewAPI below
    terminal: undefined as unknown as MockTerminal, // set with the TerminalAPI below
    mcp: undefined as unknown as MockMCP, // set with the MCPAPI below
    presence: undefined as unknown as MockPresence, // set with the PresenceAPI below
  };
  // A run that wants the desktop of a system without a driver says so before the page loads:
  // `window.__CLARAE_WEBVIEW__ = { available: false }`.
  const webviewSeed = (window as unknown as { __CLARAE_WEBVIEW__?: { available?: boolean } })
    .__CLARAE_WEBVIEW__;
  const seeded = webviewSeed ? { seed: webviewSeed } : {};
  const webviews = createWebViewMock({
    emit: (name, payload) => mock.emit(name, payload),
    vaultOpen: (id) => mock.vaults.has(id),
    // on unless a profile turns it off (the default of `web_viewer`, ADR-0060)
    enabled: () => mock.config.features?.['web_viewer'] !== false,
    ...seeded,
  });
  mock.webview = webviews.state;
  const terminals = createTerminalMock({
    emit: (name, payload) => mock.emit(name, payload),
    vaultPath: (id) => mock.vaults.get(id)?.info.path ?? '',
    readOnly: (id) => sy.links.get(id)?.readOnly === true,
  });
  mock.terminal = terminals.state;
  const presences = createPresenceMock({
    emit: (name, payload) => mock.emit(name, payload),
    link: (id) => sy.links.get(id),
  });
  mock.presence = presences.state;
  const vaultOf = (id: string): MockVault => {
    const v = mock.vaults.get(id);
    if (!v) throw new Error('vault is not open');
    return v;
  };
  const reject = (msg: string): Promise<never> => Promise.reject(new Error(msg));
  /**
   * The core's passphrase policy on a new passphrase (crypto.ValidatePassphrase): the same rule as
   * the dialogs' live check, refused with the core's message ("weak-passphrase: <reason>: …").
   */
  const weakPassphrase = async (passphrase: string): Promise<string | null> => {
    const c = await checkPassphrase(passphrase);
    if (c.ok) return null;
    return c.reason === 'too-short'
      ? 'weak-passphrase: too-short: the passphrase must have at least 12 characters'
      : 'weak-passphrase: guessable: the passphrase is too easy to guess: add words or make it longer';
  };
  /**
   * vault:file-changed as the core sends it: every path, classified (internal/app/changes.go). The
   * mock has no index to tell a creation from an edit, so callers name the paths they created.
   */
  const changed = (id: string, paths: string[], created: readonly string[] = []): void => {
    const v = mock.vaults.get(id);
    const changes = v ? paths.map((p) => changeOf(v, p, created.includes(p))) : undefined;
    mock.emit(Events.vaultFileChanged, { vaultId: id, paths, ...(changes ? { changes } : {}) });
  };

  const outgoing = (v: MockVault, path: string): NoteLink[] => {
    const raw = v.files.get(path);
    if (raw === undefined) return [];
    const src = isStructured(path) ? structuredSource(path, raw) : raw;
    return extract(stem(path), src)
      .links.filter((l) => l.kind !== 'external')
      .map((l) => {
        const res = resolve(v, path, l.target);
        return {
          path: res,
          line: l.line,
          raw: l.target,
          heading: l.heading,
          block: l.block,
          alias: l.alias,
          embed: l.embed,
          resolved: res !== '',
        };
      });
  };

  const VaultAPI = {
    ListRecent: (): Promise<VaultInfo[]> => Promise.resolve(mock.recent),
    ListOpen: (): Promise<VaultInfo[]> =>
      Promise.resolve([...mock.vaults.values()].map((v) => v.info)),
    PickFolder: (): Promise<string> => Promise.resolve('/mock/vault'),
    OpenVault: (path: string): Promise<VaultInfo> => {
      const id = hashOf(path).slice(0, 16);
      if (!mock.vaults.has(id)) {
        const info: VaultInfo = {
          id,
          name: baseName(path) || path,
          path,
          lastOpenedAt: new Date(),
        };
        mock.vaults.set(id, { info, files: new Map(), binaries: new Map() });
      }
      const info = vaultOf(id).info;
      if (!mock.recent.some((r) => r.path === info.path)) mock.recent.unshift(info);
      return Promise.resolve(info);
    },
    ExportZip: (id: string): Promise<ExportResult> => {
      const v = vaultOf(id);
      if (mock.exportCancelled)
        return Promise.resolve({ path: '', files: 0, bytes: 0, cancelled: true });
      mock.exports.push(id);
      return Promise.resolve({
        path: `/mock/exports/${v.info.name}.zip`,
        files: v.files.size + v.binaries.size,
        bytes: 1024,
        cancelled: false,
      });
    },
    CloseVault: (id: string): Promise<void> => {
      // the core ends the views of a vault that closes, and says so
      mock.webview.endViews(id, 'vault-closed');
      mock.vaults.delete(id);
      return Promise.resolve();
    },
    ListTree: (id: string): Promise<Entry[]> => Promise.resolve(entriesOf(vaultOf(id))),
    ReadNote: (id: string, path: string): Promise<NoteContent> => {
      const content = vaultOf(id).files.get(path);
      if (content === undefined) return reject('not-found: no such file');
      return Promise.resolve({ path, content, hash: hashOf(content), size: content.length });
    },
    WriteNote: (
      id: string,
      path: string,
      content: string,
      expectedHash: string,
    ): Promise<WriteResult> => {
      const v = vaultOf(id);
      const current = v.files.get(path);
      if (expectedHash === '' && current !== undefined)
        return reject('exists: destination already exists');
      if (expectedHash !== '' && (current === undefined || hashOf(current) !== expectedHash))
        return reject('conflict: file changed on disk');
      v.files.set(path, content);
      changed(id, [path], current === undefined ? [path] : []);
      return Promise.resolve({ path, hash: hashOf(content), size: content.length });
    },
    MergeEdit: (
      id: string,
      path: string,
      base: string,
      ours: string,
      theirs: string,
    ): Promise<MergeEditResult> => {
      vaultOf(id);
      mock.merges.push(path);
      return Promise.resolve(mockMergeEdit(path, base, ours, theirs, mock.mergeSameAuthor));
    },
    CreateFolder: (): Promise<void> => Promise.resolve(),
    Rename: (id: string, from: string, to: string): Promise<void> => VaultAPI.rename(id, from, to),
    rename: (id: string, from: string, to: string): Promise<void> => {
      const v = vaultOf(id);
      const moves = [...v.files.keys()].filter((p) => p === from || p.startsWith(from + '/'));
      if (v.files.has(from) === false && moves.length === 0 && !v.binaries.has(from))
        return reject('not-found: no such file');
      for (const p of moves) {
        const content = v.files.get(p) ?? '';
        v.files.delete(p);
        v.files.set(to + p.slice(from.length), content);
      }
      const bin = v.binaries.get(from);
      if (bin !== undefined) {
        v.binaries.delete(from);
        v.binaries.set(to, bin);
      }
      changed(id, [from, to], [to]);
      return Promise.resolve();
    },
    Trash: (id: string, path: string): Promise<string> => {
      const v = vaultOf(id);
      for (const p of [...v.files.keys()])
        if (p === path || p.startsWith(path + '/')) v.files.delete(p);
      v.binaries.delete(path);
      changed(id, [path]);
      return Promise.resolve('.trash/' + path);
    },
    RebuildIndex: (): Promise<void> => Promise.resolve(),
    ReadConfig: (id: string, name: string): Promise<string> =>
      Promise.resolve(vaultOf(id).files.get('.clarae/' + name) ?? ''),
    WriteConfig: (id: string, name: string, content: string): Promise<void> => {
      vaultOf(id).files.set('.clarae/' + name, content);
      return Promise.resolve();
    },
    ReadBinary: (id: string, path: string): Promise<BinaryContent> => {
      const data = vaultOf(id).binaries.get(path);
      if (data === undefined) return reject('not-found: no such file');
      const ext = path.split('.').pop()?.toLowerCase() ?? '';
      const mime =
        (
          {
            png: 'image/png',
            jpg: 'image/jpeg',
            gif: 'image/gif',
            svg: 'image/svg+xml',
            pdf: 'application/pdf',
          } as Record<string, string>
        )[ext] ?? 'application/octet-stream';
      return Promise.resolve({ path, mime, data, size: data.length, hash: hashOf(data) });
    },
    // Like WriteNote, over the binaries (base64): '' creates, a stale hash is a conflict.
    WriteBinary: (
      id: string,
      path: string,
      data: string,
      expectedHash: string,
    ): Promise<WriteResult> => {
      const v = vaultOf(id);
      const current = v.binaries.get(path);
      if (expectedHash === '' && current !== undefined)
        return reject('exists: destination already exists');
      if (expectedHash !== '' && (current === undefined || hashOf(current) !== expectedHash))
        return reject('conflict: file changed on disk');
      v.binaries.set(path, data);
      changed(id, [path], current === undefined ? [path] : []);
      return Promise.resolve({ path, hash: hashOf(data), size: atob(data).length });
    },
    OpenWithSystemApp: (id: string, path: string): Promise<void> => {
      const v = vaultOf(id);
      if (!v.files.has(path) && !v.binaries.has(path)) return reject('not-found: no such file');
      // The core refuses programs (pathrules.IsExecutable); a few extensions stand for the list.
      if (/\.(exe|bat|cmd|msi|sh|command|app|ps1|lnk)$/i.test(path))
        return reject(`executable: ${path} is a program: show it in the file manager to open it`);
      mock.systemOpens.push(`${id}:${path}`);
      return Promise.resolve();
    },
    RevealInFolder: (id: string, path: string): Promise<void> => {
      mock.reveals.push(`${id}:${path}`);
      return Promise.resolve();
    },
    DownloadFile: (id: string, path: string): Promise<ExportResult> => {
      const v = vaultOf(id);
      const data = v.binaries.get(path) ?? v.files.get(path);
      if (data === undefined) return reject('not-found: no such file');
      if (mock.exportCancelled)
        return Promise.resolve({ path: '', files: 0, bytes: 0, cancelled: true });
      mock.downloads.push(`${id}:${path}`);
      return Promise.resolve({
        path: `/mock/exports/${baseName(path)}`,
        files: 1,
        bytes: data.length,
        cancelled: false,
      });
    },
    SaveAttachment: (id: string, dir: string, name: string, base64: string): Promise<string> => {
      const v = vaultOf(id);
      let candidate = dir ? `${dir}/${name}` : name;
      const ext = name.includes('.') ? name.slice(name.lastIndexOf('.')) : '';
      for (let i = 1; v.binaries.has(candidate); i++) {
        candidate = `${dir ? dir + '/' : ''}${name.slice(0, name.length - ext.length)} ${i}${ext}`;
      }
      v.binaries.set(candidate, base64);
      changed(id, [candidate], [candidate]);
      return Promise.resolve(candidate);
    },
  };

  // The office engines are Go in the real hosts; here a few bytes tell the kinds apart (and the
  // payload of "cad" is a real DXF text, which the app writes as a note).
  const BLANK: Record<string, { text: string; ext: string }> = {
    sheet: { text: 'MOCK-XLSX', ext: '.xlsx' },
    textdoc: { text: 'MOCK-DOCX', ext: '.docx' },
    deck: { text: 'MOCK-PPTX', ext: '.pptx' },
    cad: { text: '0\nSECTION\n2\nENTITIES\n0\nENDSEC\n0\nEOF\n', ext: '.dxf' },
  };
  const OfficeAPI = {
    Blank: (kind: string): Promise<{ data: string; ext: string }> => {
      const b = BLANK[kind];
      if (!b) return reject(`invalid-argument: unknown kind ${kind}`);
      return Promise.resolve({ data: btoa(b.text), ext: b.ext });
    },
    Kinds: (): Promise<string[]> => Promise.resolve(Object.keys(BLANK)),
  };

  const ExportAPI = {
    SaveHTML: (id: string, name: string, html: string): Promise<ExportResult> => {
      if (mock.exportCancelled)
        return Promise.resolve({ path: '', files: 0, bytes: 0, cancelled: true });
      mock.htmlExports.push({ vaultId: id, name, html });
      return Promise.resolve({
        path: `/mock/exports/${name}.html`,
        files: 1,
        bytes: html.length,
        cancelled: false,
      });
    },
    SaveFile: (id: string, name: string, mime: string, base64: string): Promise<ExportResult> => {
      if (mock.exportCancelled)
        return Promise.resolve({ path: '', files: 0, bytes: 0, cancelled: true });
      mock.fileExports.push({ vaultId: id, name, mime, base64 });
      return Promise.resolve({
        path: `/mock/exports/${name}`,
        files: 1,
        bytes: base64.length,
        cancelled: false,
      });
    },
    Print: (): Promise<void> => {
      mock.prints++;
      return Promise.resolve();
    },
  };

  const SearchAPI = {
    Query: (id: string, q: string, _sort: string, limit: number): Promise<SearchResults> => {
      const v = vaultOf(id);
      const terms = q.split(/\s+/).filter(Boolean);
      const hits: SearchHit[] = [];
      for (const [path, content] of v.files) {
        if (!isNote(path)) continue;
        let ok = terms.length > 0;
        let snippet = '';
        let line = 0;
        for (const term of terms) {
          const neg = term.startsWith('-');
          const t = lower(neg ? term.slice(1) : term);
          let match: boolean;
          if (t.startsWith('tag:'))
            match = extract(stem(path), content).tags.some(
              (x) => lower(x.name) === t.slice(4).replace(/^#/, ''),
            );
          else if (t.startsWith('file:')) match = lower(baseName(path)).includes(t.slice(5));
          else if (t.startsWith('path:')) match = lower(path).includes(t.slice(5));
          else match = lower(path).includes(t) || lower(content).includes(t);
          if (neg ? match : !match) {
            ok = false;
            break;
          }
          if (!neg && !snippet) {
            const lines = content.split('\n');
            const idx = lines.findIndex((l) => lower(l).includes(t.replace(/^\w+:/, '')));
            if (idx >= 0) {
              snippet = (lines[idx] ?? '').trim();
              line = idx + 1;
            }
          }
        }
        if (ok) {
          // Like the backend: the ranges of the positive plain terms in the snippet, in UTF-16 units.
          const highlights: number[][] = [];
          for (const term of terms) {
            if (term.startsWith('-') || /^\w+:/.test(term)) continue;
            const t = lower(term);
            for (
              let i = lower(snippet).indexOf(t);
              t && i >= 0;
              i = lower(snippet).indexOf(t, i + t.length)
            )
              highlights.push([i, i + t.length]);
          }
          highlights.sort((a, b) => (a[0] ?? 0) - (b[0] ?? 0));
          hits.push({ path, title: stem(path), snippet, line, matches: 1, score: 1, highlights });
        }
      }
      const sliced = hits.slice(0, limit || 100);
      return Promise.resolve({ hits: sliced, total: hits.length, explain: [q] });
    },
    Explain: (q: string): Promise<string[]> => Promise.resolve([q]),
  };

  const LinksAPI = {
    Outgoing: (id: string, path: string): Promise<NoteLink[]> =>
      Promise.resolve(outgoing(vaultOf(id), path)),
    Backlinks: (id: string, path: string): Promise<NoteLink[]> => {
      const v = vaultOf(id);
      const out: NoteLink[] = [];
      for (const p of [...v.files.keys()].filter((f) => isNote(f) || isStructured(f)).sort()) {
        if (p === path) continue;
        for (const l of outgoing(v, p)) if (l.path === path) out.push({ ...l, path: p });
      }
      return Promise.resolve(out);
    },
    UnlinkedMentions: (id: string, path: string): Promise<Mention[]> => {
      const v = vaultOf(id);
      const name = stem(path);
      if (name.length < 3) return Promise.resolve([]);
      // Like the Go side: notes that already link here are not "unlinked" mentions.
      const linked = new Set(
        [...v.files.keys()].filter((p) => isNote(p) && outgoing(v, p).some((l) => l.path === path)),
      );
      return Promise.resolve(
        [...v.files.entries()]
          .filter(
            ([p, c]) => isNote(p) && p !== path && !linked.has(p) && lower(c).includes(lower(name)),
          )
          .map(([p, c]) => ({
            path: p,
            snippet: (c.split('\n').find((l) => lower(l).includes(lower(name))) ?? '').trim(),
          })),
      );
    },
    Resolve: (id: string, from: string, target: string): Promise<string> =>
      Promise.resolve(resolve(vaultOf(id), from, target)),
    Suggest: (
      id: string,
      kind: string,
      query: string,
      notePath: string,
      limit: number,
    ): Promise<Suggestion[]> => {
      const v = vaultOf(id);
      const out: Suggestion[] = [];
      // The quick switcher ('all') lists nothing of the trash or of a hidden folder (a path with a
      // segment that starts with a dot: .trash, .clarae, .git), as the core does.
      const hidden = (p: string): boolean => p.split('/').some((seg) => seg.startsWith('.'));
      const notes = [...v.files.entries()].filter(
        ([p]) => isNote(p) && !(kind === 'all' && hidden(p)),
      );
      if (kind === 'notes' || kind === 'all') {
        for (const [p, c] of notes) {
          const s = Math.max(fuzzy(query, stem(p)), Math.floor(fuzzy(query, p) / 2));
          if (s > 0)
            out.push({
              kind: 'note',
              label: stem(p),
              path: p,
              detail: dirOf(p),
              line: 0,
              score: s,
            });
          for (const a of extract(stem(p), c).aliases) {
            const sa = fuzzy(query, a);
            if (sa > 0)
              out.push({ kind: 'alias', label: a, path: p, detail: stem(p), line: 0, score: sa });
          }
        }
      }
      if (kind === 'all') {
        // What the quick switcher opens that is not a note (links.SuggestFiles): presentations count
        // as notes, and the files that open in a tab of their own come with a kind of their own.
        // Nothing else (a .txt, a .zip) is listed, and the wikilink completion ('notes') never sees these.
        for (const p of v.files.keys()) {
          const fileKind = hidden(p) ? undefined : SWITCHER_FILE_KINDS.get(extOf(p));
          const name = baseName(p).replace(/\.[^.]*$/, '');
          const s = Math.max(fuzzy(query, name), Math.floor(fuzzy(query, p) / 2));
          if (fileKind && s > 0)
            out.push({ kind: fileKind, label: name, path: p, detail: dirOf(p), line: 0, score: s });
        }
      }
      if (kind === 'headings' || (kind === 'all' && query.length >= 2)) {
        for (const [p, c] of notes) {
          if (notePath && p !== notePath) continue;
          for (const h of extract(stem(p), c).headings) {
            const s = fuzzy(query, h.text);
            if (s > 0)
              out.push({
                kind: 'heading',
                label: h.text,
                path: p,
                detail: '#'.repeat(h.level),
                line: h.line,
                score: s,
              });
          }
        }
      }
      if (kind === 'blocks') {
        const c = v.files.get(notePath) ?? '';
        const lines = c.split('\n');
        for (const b of extract(stem(notePath), c).blockIds) {
          out.push({
            kind: 'block',
            label: b.id,
            path: notePath,
            detail: (lines[b.line - 1] ?? '').replace(`^${b.id}`, '').trim(),
            line: b.line,
            score: 1,
          });
        }
      }
      if (kind === 'tags') {
        const counts = new Map<string, number>();
        for (const [p, c] of notes)
          for (const t of extract(stem(p), c).tags)
            counts.set(t.name, (counts.get(t.name) ?? 0) + 1);
        for (const [name, n] of counts) {
          const s = fuzzy(query.replace(/^#/, ''), name);
          if (s > 0)
            out.push({ kind: 'tag', label: name, path: '', detail: String(n), line: 0, score: s });
        }
      }
      out.sort((a, b) => b.score - a.score || a.label.localeCompare(b.label));
      return Promise.resolve(out.slice(0, limit || 30));
    },
    PlanRename: (id: string, from: string, to: string): Promise<RenamePlan> =>
      Promise.resolve(planRename(vaultOf(id), from, to)),
    ApplyRename: (id: string, from: string, to: string): Promise<RenamePlan> => {
      const v = vaultOf(id);
      const plan = planRename(v, from, to);
      for (const f of plan.files) {
        let c = v.files.get(f.path) ?? '';
        for (const e of [...f.edits].sort((a, b) => b.start - a.start))
          c = c.slice(0, e.start) + e.new + c.slice(e.end);
        v.files.set(f.path, c);
      }
      void VaultAPI.rename(id, from, to);
      return Promise.resolve(plan);
    },
  };

  function planRename(v: MockVault, from: string, to: string): RenamePlan {
    const moved = new Map<string, string>();
    for (const p of [...v.files.keys(), ...v.binaries.keys()]) {
      if (p === from) moved.set(p, to);
      else if (p.startsWith(from + '/')) moved.set(p, to + p.slice(from.length));
    }
    const files: RenamePlan['files'] = [];
    for (const [p, content] of v.files) {
      if (!isNote(p)) continue;
      const edits: RenamePlan['files'][number]['edits'] = [];
      for (const l of extract(stem(p), content).links) {
        if (l.kind === 'external' || !l.target) continue;
        const old = resolve(v, p, l.target);
        const np = moved.get(old);
        if (!old || !np) continue;
        const text = isNote(np) ? stem(np) : baseName(np);
        if (content.slice(l.targetStart, l.targetEnd) !== text) {
          edits.push({
            line: l.line,
            start: l.targetStart,
            end: l.targetEnd,
            old: content.slice(l.targetStart, l.targetEnd),
            new: text,
          });
        }
      }
      if (edits.length) files.push({ path: p, hash: hashOf(content), edits });
    }
    // A managed kanban that moves has its folder filter rewritten, as one edit of its own file
    // (links.PlanRename), so the explorer asks to confirm like it does with the core.
    for (const [old, np] of moved) {
      const content = v.files.get(old);
      if (!old.endsWith('.base') || content === undefined || !isManaged(content)) continue;
      const next = enforceSystem(content, np).text;
      if (next === content || files.some((f) => f.path === old)) continue;
      files.push({
        path: old,
        hash: hashOf(content),
        kind: 'kanban-system',
        edits: [{ line: 1, start: 0, end: content.length, old: content, new: next }],
      });
    }
    return { from, to, moves: [...moved].map(([f, t]) => ({ from: f, to: t })), files };
  }

  const TagsAPI = {
    List: (id: string): Promise<TagCount[]> => {
      const v = vaultOf(id);
      const counts = new Map<string, number>();
      for (const [p, c] of v.files) {
        if (!isNote(p)) continue;
        for (const name of new Set(extract(stem(p), c).tags.map((t) => t.name)))
          counts.set(name, (counts.get(name) ?? 0) + 1);
      }
      return Promise.resolve(
        [...counts]
          .map(([name, count]) => ({ name, count }))
          .sort((a, b) => lower(a.name).localeCompare(lower(b.name))),
      );
    },
  };

  const schemaOf = (v: MockVault): Record<string, string> => {
    try {
      return JSON.parse(v.files.get('.clarae/types.json') || '{}') as Record<string, string>;
    } catch {
      return {};
    }
  };
  const inferKind = (x: unknown): string =>
    typeof x === 'boolean'
      ? 'checkbox'
      : typeof x === 'number'
        ? 'number'
        : Array.isArray(x)
          ? 'list'
          : typeof x === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(x)
            ? 'date'
            : typeof x === 'string' && /^\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}/.test(x)
              ? 'datetime'
              : 'text';

  const PropertiesAPI = {
    Keys: (id: string): Promise<PropertyKey[]> => {
      const v = vaultOf(id);
      const schema = schemaOf(v);
      const keys = new Map<string, PropertyKey>();
      for (const [p, c] of v.files) {
        if (!isNote(p)) continue;
        for (const [k, val] of Object.entries(extract(stem(p), c).properties)) {
          const cur = keys.get(lower(k));
          if (cur) cur.count++;
          else keys.set(lower(k), { key: k, kind: schema[k] ?? inferKind(val), count: 1 });
        }
      }
      return Promise.resolve(
        [...keys.values()].sort((a, b) => lower(a.key).localeCompare(lower(b.key))),
      );
    },
    Schema: (id: string): Promise<Record<string, string>> => Promise.resolve(schemaOf(vaultOf(id))),
    SetType: (id: string, key: string, kind: string): Promise<void> => {
      const v = vaultOf(id);
      const s = schemaOf(v);
      if (kind) s[key] = kind;
      else delete s[key];
      v.files.set('.clarae/types.json', JSON.stringify(s, null, 2));
      return Promise.resolve();
    },
    Update: (
      id: string,
      path: string,
      key: string,
      valueJSON: string,
      expectedHash: string,
    ): Promise<WriteResult> => {
      const v = vaultOf(id);
      const cur = v.files.get(path);
      if (cur === undefined) return reject('not-found: no such file');
      if (expectedHash && hashOf(cur) !== expectedHash)
        return reject('conflict: file changed on disk');
      // Like the Go writer: a leading BOM stays the first character, the block is edited behind it.
      const bom = cur.startsWith('\uFEFF') ? '\uFEFF' : '';
      const fm = splitFrontmatter(cur);
      const doc = parseDocument(fm.yaml ?? '');
      doc.set(key, JSON.parse(valueJSON));
      const out = `${bom}---\n${doc.toString()}---\n${fm.body}`;
      v.files.set(path, out);
      changed(id, [path]);
      return Promise.resolve({ path, hash: hashOf(out), size: out.length });
    },
    Remove: (id: string, path: string, key: string, expectedHash: string): Promise<WriteResult> => {
      const v = vaultOf(id);
      const cur = v.files.get(path);
      if (cur === undefined) return reject('not-found: no such file');
      if (expectedHash && hashOf(cur) !== expectedHash)
        return reject('conflict: file changed on disk');
      const bom = cur.startsWith('\uFEFF') ? '\uFEFF' : '';
      const fm = splitFrontmatter(cur);
      if (fm.yaml === null) return Promise.resolve({ path, hash: hashOf(cur), size: cur.length });
      const doc = parseDocument(fm.yaml);
      doc.delete(key);
      // An empty mapping prints as "{}": the block goes away instead, as in the Go writer.
      const empty = Object.keys((doc.toJS() as Record<string, unknown> | null) ?? {}).length === 0;
      const out = bom + (empty ? fm.body : `---\n${doc.toString()}---\n${fm.body}`);
      v.files.set(path, out);
      changed(id, [path]);
      return Promise.resolve({ path, hash: hashOf(out), size: out.length });
    },
  };

  const BasesAPI = makeBasesAPI({
    files: (id) => vaultOf(id).files,
    hashOf,
    write: (id, path, content, hash) => VaultAPI.WriteNote(id, path, content, hash),
    updateProperty: (id, path, key, valueJSON, hash) =>
      PropertiesAPI.Update(id, path, key, valueJSON, hash),
    removeProperty: (id, path, key, hash) => PropertiesAPI.Remove(id, path, key, hash),
  });

  const mcps = createMCPMock((name, payload) => mock.emit(name, payload));
  mock.mcp = mcps.mock;

  const SettingsAPI = {
    Get: (): Promise<AppSettings> => Promise.resolve(structuredClone(mock.settings)),
    Set: (s: AppSettings): Promise<void> => {
      try {
        mcps.apply(s);
      } catch (e) {
        return Promise.reject(e instanceof Error ? e : new Error(String(e)));
      }
      // Like the core: settings sent without `mcp` keep the saved ones.
      const kept = mock.settings.mcp;
      mock.settings = s.mcp || !kept ? s : { ...s, mcp: kept };
      return Promise.resolve();
    },
    Info: (): Promise<Record<string, string>> =>
      Promise.resolve({ version: 'test', dataDir: '/mock/data' }),
    // The mock stands for the desktop core, which declares the desktop column (capabilities.go).
    // embeddedBrowser also needs a driver, which the core checks (SettingsAPI.Capabilities).
    Capabilities: (): Promise<Capabilities> =>
      Promise.resolve({ ...capabilitiesFor('desktop'), embeddedBrowser: mock.webview.available }),
  };

  const AuthAPI = {
    Status: (): Promise<AuthState> => Promise.resolve(mock.auth),
    Login: (server: string): Promise<AuthState> => {
      if (server.includes('fail')) return reject('login failed');
      // transport.CheckSecureURL: plain http only to this computer (a URL without scheme is https).
      const http = /^http:\/\/(?:[^@/]*@)?(\[[^\]]*\]|[^:/]*)/i.exec(server.trim());
      if (http && !/^(localhost|127(?:\.\d+){3}|\[::1\])$/i.test(http[1] ?? ''))
        return reject(
          `insecure-url: insecure url: use https (plain http is accepted only for localhost): "${server}"`,
        );
      mock.auth = {
        status: 'ready',
        serverUrl: server,
        deviceId: 'dev-1',
        error: '',
        profile: {
          userId: 'u1',
          username: 'user1',
          email: 'user1@clarae.local',
          displayName: 'Uno',
          role: 'user',
        },
      };
      mock.emit(Events.authState, mock.auth);
      return Promise.resolve(mock.auth);
    },
    Logout: (): Promise<AuthState> => {
      mock.auth = {
        ...mock.auth,
        status: 'signed_out',
        profile: { userId: '', username: '', email: '', displayName: '', role: '' },
        deviceId: '',
      };
      mock.emit(Events.authState, mock.auth);
      return Promise.resolve(mock.auth);
    },
    // A new device id for the same account; a server URL containing "fail" refuses it.
    ReregisterDevice: (): Promise<AuthState> => {
      if (mock.auth.status !== 'device_revoked') return Promise.resolve(mock.auth);
      if (mock.auth.serverUrl.includes('fail')) return reject('register device: network down');
      mock.auth = {
        ...mock.auth,
        status: 'ready',
        deviceId: `${mock.auth.deviceId}-new`,
        error: '',
      };
      mock.emit(Events.authState, mock.auth);
      return Promise.resolve(mock.auth);
    },
  };

  // --- cloud synchronization ----------------------------------------------------
  const sy = mock.sync;
  const linkOf = (id: string): SyncLinkInfo & { passphrase?: string; recoveryKey?: string } =>
    sy.links.get(id) ?? linkInfo();
  const setStatus = (id: string, patch: Partial<SyncStatus>): void => {
    const cur = sy.status.get(id) ?? {
      vaultId: id,
      phase: 'idle',
      lastSync: '',
      pending: 0,
      conflicts: 0,
      quarantined: 0,
      unsent: 0,
      done: 0,
      total: 0,
      error: '',
      kind: '',
    };
    const next = { ...cur, ...patch, vaultId: id } as SyncStatus;
    sy.status.set(id, next);
    mock.emit(Events.syncStatus, next);
  };
  const signedIn = (): boolean =>
    mock.auth.status === 'ready' || mock.auth.status === 'disconnected';
  const requireSignIn = (): Promise<never> | null =>
    signedIn() ? null : reject('not signed in to the cloud');
  const runFirstSync = (id: string): void => {
    setStatus(id, { phase: 'syncing', total: 3, done: 0 });
    setTimeout(
      () =>
        setStatus(id, {
          phase: 'idle',
          lastSync: new Date().toISOString(),
          total: 0,
          done: 0,
          pending: 0,
          conflicts: (sy.conflicts.get(id) ?? []).length,
        }),
      0,
    );
  };

  const unlink = (id: string): void => {
    sy.links.delete(id);
    sy.status.delete(id);
    mock.emit(Events.syncStatus, {
      vaultId: id,
      phase: 'idle',
      lastSync: '',
      pending: 0,
      conflicts: 0,
      quarantined: 0,
      unsent: 0,
      done: 0,
      total: 0,
      error: '',
      kind: '',
    });
  };

  const shownConflicts = new Map<number, string>();
  mock.deleteCloudVaultElsewhere = (cloudVaultId) => {
    const v = sy.cloudVaults.find((x) => x.id === cloudVaultId && !x.deleted_at);
    if (v) v.deleted_at = new Date().toISOString().replace(/\.\d+Z$/, 'Z');
    for (const [id, l] of [...sy.links]) {
      if (l.cloudVaultId !== cloudVaultId || l.mount) continue;
      sy.links.delete(id);
      sy.status.delete(id);
      sy.conflicts.delete(id);
      mock.emit(Events.vaultCloudDeleted, { vaultId: id, cloudVaultId, name: l.name });
      mock.emit(Events.syncStatus, {
        vaultId: id,
        phase: 'idle',
        lastSync: '',
        pending: 0,
        conflicts: 0,
        quarantined: 0,
        unsent: 0,
        done: 0,
        total: 0,
        error: CLOUD_VAULT_DELETED_MESSAGE,
        kind: '',
      });
    }
  };

  const SyncAPI = {
    Info: (id: string): Promise<SyncLinkInfo> => {
      const info: SyncLinkInfo & { passphrase?: string; recoveryKey?: string } = { ...linkOf(id) };
      delete info.passphrase;
      delete info.recoveryKey;
      return Promise.resolve(info);
    },
    Status: (id: string): Promise<SyncStatus> =>
      Promise.resolve(
        sy.status.get(id) ?? {
          vaultId: id,
          phase: 'idle',
          lastSync: '',
          pending: 0,
          conflicts: 0,
          quarantined: 0,
          unsent: 0,
          done: 0,
          total: 0,
          error: '',
          kind: linkOf(id).kind,
        },
      ),
    LinkNew: async (
      id: string,
      name: string,
      kind: string,
      passphrase: string,
    ): Promise<{ cloudVaultId: string; recoveryKey: string }> => {
      const weak = kind === 'private' ? await weakPassphrase(passphrase) : null;
      if (weak) return reject(weak);
      const err = requireSignIn();
      if (err) return err;
      if (linkOf(id).linked) return reject('this vault is already connected to the cloud');
      if (kind !== 'shared' && kind !== 'private') return reject(`unknown vault kind "${kind}"`);
      if (sy.cloudVaults.some((v) => v.name === name && !v.deleted_at))
        return reject('name-in-use: you already have a vault with this name');
      const cloudVaultId = `cloud-${sy.cloudVaults.length + 1}`;
      const recoveryKey =
        kind === 'private' ? 'ABCDE-FGHIJ-KLMNO-PQRST-UVWXY-Z2345-67ABC-DEFGH-IJKLM-NOPQR-STU' : '';
      sy.cloudVaults.push({
        id: cloudVaultId,
        owner_id: 'user-1',
        name,
        kind,
        total_bytes: 0,
        file_count: 0,
        last_seq: 0,
        created_at: new Date().toISOString(),
      });
      sy.links.set(id, {
        ...linkInfo({
          linked: true,
          cloudVaultId,
          kind,
          name,
          serverUrl: mock.auth.serverUrl,
          locked: false,
          paused: false,
          pollSeconds: 0,
        }),
        passphrase,
        recoveryKey,
      });
      sy.secrets.set(cloudVaultId, { passphrase, recoveryKey });
      runFirstSync(id);
      return Promise.resolve({ cloudVaultId, recoveryKey });
    },
    ListCloudVaults: (): Promise<CloudVault[]> =>
      requireSignIn() ?? Promise.resolve(sy.cloudVaults.filter((v) => !v.deleted_at)),
    ListDeletedCloudVaults: (): Promise<CloudVault[]> =>
      requireSignIn() ?? Promise.resolve(sy.cloudVaults.filter((v) => Boolean(v.deleted_at))),
    // The lifecycle of a cloud vault (ADR-0037 §2): like the server, a name is unique among the
    // owner's live vaults; like the core, a delete disconnects the vaults linked to it (files stay).
    RenameCloudVault: (cloudVaultId: string, name: string): Promise<CloudVault> => {
      const err = requireSignIn();
      if (err) return err;
      const v = sy.cloudVaults.find((x) => x.id === cloudVaultId && !x.deleted_at);
      if (!v) return reject('NOT_FOUND: vault not found');
      if (name.trim() === '') return reject('VALIDATION_FAILED: name is required');
      if (sy.cloudVaults.some((x) => x.id !== v.id && x.name === name && !x.deleted_at))
        return reject('NAME_IN_USE: a vault with this name already exists');
      v.name = name;
      for (const [id, l] of sy.links)
        if (l.cloudVaultId === cloudVaultId && !l.mount) {
          sy.links.set(id, { ...l, name });
          setStatus(id, {});
        }
      return Promise.resolve({ ...v });
    },
    DeleteCloudVault: (cloudVaultId: string): Promise<void> => {
      const err = requireSignIn();
      if (err) return err;
      const v = sy.cloudVaults.find((x) => x.id === cloudVaultId && !x.deleted_at);
      if (!v) return reject('NOT_FOUND: vault not found');
      v.deleted_at = new Date().toISOString().replace(/\.\d+Z$/, 'Z');
      for (const [id, l] of [...sy.links])
        if (l.cloudVaultId === cloudVaultId && !l.mount) unlink(id);
      return Promise.resolve();
    },
    RestoreCloudVault: (cloudVaultId: string): Promise<CloudVault> => {
      const err = requireSignIn();
      if (err) return err;
      const v = sy.cloudVaults.find((x) => x.id === cloudVaultId && x.deleted_at);
      if (!v) return reject('NOT_FOUND: vault not found');
      if (sy.cloudVaults.some((x) => x.id !== v.id && x.name === v.name && !x.deleted_at))
        return reject('NAME_IN_USE: a vault with this name already exists');
      delete v.deleted_at;
      return Promise.resolve({ ...v });
    },
    LinkExisting: (id: string, cloudVaultId: string): Promise<void> => {
      const err = requireSignIn();
      if (err) return err;
      const v = sy.cloudVaults.find((x) => x.id === cloudVaultId);
      if (!v) return reject('not-found: vault not found');
      sy.links.set(id, {
        ...linkInfo({
          linked: true,
          cloudVaultId,
          kind: v.kind,
          name: v.name,
          serverUrl: mock.auth.serverUrl,
          locked: v.kind === 'private',
          paused: false,
          pollSeconds: 0,
        }),
      });
      if (v.kind === 'private') setStatus(id, { phase: 'locked', kind: 'private' });
      else runFirstSync(id);
      return Promise.resolve();
    },
    Unlink: (id: string): Promise<void> => {
      unlink(id);
      return Promise.resolve();
    },
    SetPaused: (id: string, paused: boolean): Promise<void> => {
      const l = linkOf(id);
      if (!l.linked) return reject('this vault is not connected to the cloud');
      sy.links.set(id, { ...l, paused });
      setStatus(id, { phase: paused ? 'paused' : 'idle' });
      return Promise.resolve();
    },
    SetPollInterval: (id: string, seconds: number): Promise<void> => {
      const l = linkOf(id);
      if (!l.linked) return reject('this vault is not connected to the cloud');
      if (seconds < 0 || (seconds > 0 && seconds < 15))
        return reject('the interval must be 0 (automatic) or at least 15 seconds');
      sy.links.set(id, { ...l, pollSeconds: seconds });
      return Promise.resolve();
    },
    SyncNow: (id: string): Promise<void> => {
      if (!linkOf(id).linked) return reject('this vault is not connected to the cloud');
      runFirstSync(id);
      return Promise.resolve();
    },
    Conflicts: (id: string): Promise<SyncConflict[]> => Promise.resolve(sy.conflicts.get(id) ?? []),
    // The list of the files not sent (ADR-0066), seeded by the tests in sync.unsent. Like the core,
    // RetryUnsent puts back in the queue the retryable entries named (all of them with no paths),
    // and the status counts what is left (the non-informative entries).
    Unsent: (id: string): Promise<UnsentItem[]> => {
      if (!linkOf(id).linked) return reject('this vault is not connected to the cloud');
      return Promise.resolve((sy.unsent.get(id) ?? []).map((it) => ({ ...it })));
    },
    RetryUnsent: (id: string, paths: string[]): Promise<void> => {
      if (!linkOf(id).linked) return reject('this vault is not connected to the cloud');
      sy.retried.push({ vaultId: id, paths: [...paths] });
      const left = (sy.unsent.get(id) ?? []).filter(
        (it) => !it.retryable || (paths.length > 0 && !paths.includes(it.path)),
      );
      sy.unsent.set(id, left);
      // The cycle RetryUnsent starts ends with a new lastSync, as in the core.
      setStatus(id, { unsent: unsentCount(left), lastSync: new Date().toISOString() });
      return Promise.resolve();
    },
    // Like the core, ConflictTexts remembers the version of the file it showed, and keep-local and
    // merged refuse with a conflict error once the file holds another one (a test changes
    // conflictTexts' currentHash to simulate an edit made after the texts were read).
    ConflictTexts: (_id: string, cid: number): Promise<ConflictTexts> => {
      const t = sy.conflictTexts.get(cid);
      if (!t) return reject('conflict not found');
      shownConflicts.set(cid, t.currentHash);
      return Promise.resolve({ ...t });
    },
    ResolveConflict: (id: string, cid: number, action: string, merged: string): Promise<void> => {
      const list = sy.conflicts.get(id) ?? [];
      if (!list.some((c) => c.id === cid)) return reject('conflict not found or already resolved');
      const shown = shownConflicts.get(cid);
      if (
        (action === 'keep-local' || action === 'merged') &&
        shown !== undefined &&
        shown !== sy.conflictTexts.get(cid)?.currentHash
      )
        return reject('conflict: the file changed since this conflict was shown: review it again');
      shownConflicts.delete(cid);
      sy.resolved.push({ vaultId: id, id: cid, action: action as ConflictAction, merged });
      sy.conflicts.set(
        id,
        list.filter((c) => c.id !== cid),
      );
      setStatus(id, { conflicts: list.length - 1 });
      return Promise.resolve();
    },
    History: (id: string, path: string): Promise<RevisionInfo[]> =>
      Promise.resolve(sy.history.get(`${id}|${path}`) ?? []),
    RevisionText: (id: string, path: string, rev: number): Promise<string> => {
      const t = sy.revisionTexts.get(`${id}|${path}|${rev}`);
      return t === undefined ? reject('not-found: revision not found') : Promise.resolve(t);
    },
    RestoreRevision: (id: string, path: string, rev: number): Promise<void> => {
      sy.restored.push({ vaultId: id, path, rev });
      return Promise.resolve();
    },
    Devices: (): Promise<CloudDevice[]> => requireSignIn() ?? Promise.resolve(sy.devices),
    RevokeDevice: (devId: string): Promise<void> => {
      // The server lists only the active devices: a revoked one disappears.
      sy.devices = sy.devices.filter((d) => d.id !== devId);
      return Promise.resolve();
    },
    Usage: (): Promise<CloudUsage> => requireSignIn() ?? Promise.resolve(sy.usage),
  };

  // --- sharing and configuration ----------------------------------------------
  const sh = mock.sharing;
  /** A new recipient, named as the directory names them (a user by username, a group by name). */
  const newGrant = (g: NewGrant): ShareGrant => ({
    ...g,
    principal_name:
      (g.principal_type === 'user'
        ? sh.users.find((u) => u.id === g.principal_id)?.username
        : sh.groups.find((x) => x.id === g.principal_id)?.name) ?? g.principal_id,
    status: 'pending',
    created_at: new Date().toISOString(),
  });
  /** The directory's search: a name containing the query, without case. */
  const matches = (q: string, ...names: string[]) =>
    names.some((n) => n.toLowerCase().includes(q.toLowerCase()));
  const SharingAPI = {
    // Copies: the UI's query cache must see a different array after the test mutated the state.
    Invitations: (): Promise<Share[]> => Promise.resolve(structuredClone(sh.invitations)),
    Mounts: (): Promise<MountState[]> => Promise.resolve(structuredClone(sh.mounts)),
    AcceptShare: (shareId: string): Promise<MountState> => {
      const inv = sh.invitations.find((i) => i.id === shareId);
      if (!inv) return reject('not-found: no such invitation');
      sh.invitations = sh.invitations.filter((i) => i.id !== shareId);
      sh.received.push({ ...inv, my_status: 'accepted' });
      const m: MountState = {
        shareId,
        cloudVaultId: inv.vault_id,
        name: inv.display_name,
        ownerName: inv.owner_name,
        resourceType: inv.resource_type,
        permission: inv.my_permission ?? 'viewer',
        path: `/mock/mounts/${shareId}`,
        mounted: true,
        revoked: false,
        vaultId: '',
      };
      sh.mounts.push(m);
      mock.emit(Events.sharesChanged, { shareId, kind: 'granted' });
      return Promise.resolve(m);
    },
    DeclineShare: (shareId: string): Promise<void> => {
      const inv = sh.invitations.find((i) => i.id === shareId);
      sh.invitations = sh.invitations.filter((i) => i.id !== shareId);
      if (inv) sh.received.push({ ...inv, my_status: 'declined' });
      sh.declined.push(shareId);
      return Promise.resolve();
    },
    OpenMount: async (shareId: string): Promise<VaultInfo> => {
      const m = sh.mounts.find((x) => x.shareId === shareId);
      if (!m) return reject('not-found: this share is not available any more');
      const info = await VaultAPI.OpenVault(m.path);
      info.name = m.name;
      const v = vaultOf(info.id);
      for (const [p, text] of Object.entries(sh.mountFiles.get(shareId) ?? {}))
        v.files.set(p, text);
      m.vaultId = info.id;
      sy.links.set(
        info.id,
        linkInfo({
          linked: true,
          mount: true,
          kind: 'shared',
          name: m.name,
          cloudVaultId: m.cloudVaultId,
          permission: m.permission,
          readOnly: m.permission === 'viewer' || m.revoked,
          revoked: m.revoked,
          ownerName: m.ownerName,
          shareId,
        }),
      );
      return info;
    },
    RemoveMount: (shareId: string, keep: boolean): Promise<VaultInfo> => {
      const m = sh.mounts.find((x) => x.shareId === shareId);
      sh.mounts = sh.mounts.filter((x) => x.shareId !== shareId);
      if (m?.vaultId) mock.vaults.delete(m.vaultId);
      return Promise.resolve({
        id: keep ? `kept-${shareId}` : '',
        name: keep ? (m?.name ?? '') : '',
        path: keep ? `/mock/kept/${m?.name ?? shareId}` : '',
        lastOpenedAt: new Date(),
      });
    },
    VaultShares: (vaultId: string): Promise<Share[]> => {
      const cloud = sy.links.get(vaultId)?.cloudVaultId;
      return Promise.resolve(structuredClone(sh.owned.filter((s) => s.vault_id === cloud)));
    },
    CreateShare: (
      vaultId: string,
      path: string,
      isDir: boolean,
      name: string,
      grants: NewGrant[],
    ): Promise<Share> => {
      const link = sy.links.get(vaultId);
      if (!link?.linked)
        return reject('validation-failed: this vault is not connected to the cloud');
      const share: Share = {
        id: `share-${sh.owned.length + 1}`,
        vault_id: link.cloudVaultId,
        vault_name: link.name,
        resource_type: !isDir ? 'file' : path ? 'folder' : 'vault',
        ...(path ? { path_prefix: path } : {}),
        display_name: name || path || link.name,
        owner_id: mock.auth.profile.userId,
        owner_name: 'me',
        created_at: new Date().toISOString(),
        grants: grants.map(newGrant),
      };
      sh.owned.push(share);
      return Promise.resolve(share);
    },
    // A page of 100 shares at most, as the server's default (GET /shares is paginated); the
    // cursor is the index of the first share of the page.
    ListShares: (scope: string, cursor = ''): Promise<SharePage> => {
      if (scope !== 'owned' && scope !== 'received')
        return reject(`invalid: share scope "${scope}" (owned or received)`);
      const all = scope === 'owned' ? sh.owned : [...sh.invitations, ...sh.received];
      const from = Number(cursor || 0);
      const items = structuredClone(all.slice(from, from + SHARE_PAGE));
      return (
        requireSignIn() ??
        Promise.resolve(
          from + SHARE_PAGE < all.length
            ? { items, next_cursor: String(from + SHARE_PAGE) }
            : { items },
        )
      );
    },
    CreateCloudShare: (
      cloudVaultId: string,
      pathPrefix: string,
      name: string,
      grants: NewGrant[],
      expiresAt: string,
    ): Promise<Share> => {
      const signedOut = requireSignIn();
      if (signedOut) return signedOut;
      const prefix = pathPrefix.trim().replace(/^\/+|\/+$/g, '');
      const v = sy.cloudVaults.find((x) => x.id === cloudVaultId && !x.deleted_at);
      // Not the user's vault: a manager shares inside a share they manage (ADR-0041 §8), with the
      // server's rules (vault ⊇ folder ⊇ subfolder, path_key compared without case).
      const key = (p: string) => p.normalize('NFC').toLowerCase();
      const managed = v
        ? undefined
        : sh.owned.filter(
            (s) =>
              s.vault_id === cloudVaultId &&
              s.my_permission === 'manager' &&
              s.my_status === 'accepted',
          );
      if (!v && !managed?.length) return reject('NOT_FOUND: vault not found');
      if (v && v.kind !== 'shared')
        return reject('VAULT_ENCRYPTED: a private (end-to-end encrypted) vault cannot be shared');
      const via = managed?.find(
        (s) =>
          s.resource_type === 'vault' ||
          (s.resource_type === 'folder' &&
            prefix !== '' &&
            (key(prefix) === key(s.path_prefix ?? '') ||
              key(prefix).startsWith(`${key(s.path_prefix ?? '')}/`))),
      );
      if (managed && !via)
        return reject('FORBIDDEN: a manager can share only what lies inside a share they manage');
      if (expiresAt && new Date(expiresAt).getTime() <= Date.now())
        return reject('VALIDATION_FAILED: expires_at must be in the future');
      const vaultName = v?.name ?? via?.vault_name ?? '';
      const share: Share = {
        id: `share-${sh.owned.length + sh.revoked.length + 1}`,
        vault_id: cloudVaultId,
        vault_name: vaultName,
        resource_type: prefix ? 'folder' : 'vault',
        ...(prefix ? { path_prefix: prefix } : {}),
        display_name: name.trim() || (prefix ? (prefix.split('/').pop() ?? prefix) : vaultName),
        owner_id: via ? via.owner_id : mock.auth.profile.userId,
        owner_name: via ? via.owner_name : 'me',
        created_at: new Date().toISOString(),
        ...(expiresAt ? { expires_at: expiresAt } : {}),
        ...(via ? { my_permission: 'manager' as const, my_status: 'accepted' as const } : {}),
        grants: grants.map(newGrant),
      };
      sh.owned.push(share);
      return Promise.resolve(structuredClone(share));
    },
    // The body of PATCH /shares/{id}, with the server's rules (clear_expiry wins).
    UpdateShare: (id: string, change: ShareUpdate): Promise<Share> => {
      const s = sh.owned.find((x) => x.id === id);
      if (!s) return reject('NOT_FOUND: share not found');
      const { display_name: name, expires_at: expiresAt, clear_expiry: clear } = change;
      if (!clear && expiresAt && new Date(expiresAt).getTime() <= Date.now())
        return reject('VALIDATION_FAILED: expires_at must be in the future');
      if (name?.trim()) s.display_name = name.trim();
      if (clear) delete s.expires_at;
      else if (expiresAt) s.expires_at = expiresAt;
      return Promise.resolve(structuredClone(s));
    },
    Share: (id: string): Promise<Share> => {
      const s = sh.owned.find((x) => x.id === id);
      return s ? Promise.resolve(s) : reject('not-found: share not found');
    },
    RevokeShare: (id: string): Promise<void> => {
      const s = sh.owned.find((x) => x.id === id);
      if (s?.my_permission)
        return reject('FORBIDDEN: only the owner of the vault can revoke a share');
      sh.owned = sh.owned.filter((x) => x.id !== id);
      sh.revoked.push(id);
      return Promise.resolve();
    },
    SetGrant: (
      id: string,
      principalType: string,
      principalId: string,
      permission: string,
    ): Promise<ShareGrant> => {
      const s = sh.owned.find((x) => x.id === id);
      if (!s) return reject('not-found: share not found');
      const grants = (s.grants ??= []);
      let g = grants.find(
        (x) => x.principal_id === principalId && x.principal_type === principalType,
      );
      if (!g) {
        g = newGrant({
          principal_type: principalType as ShareGrant['principal_type'],
          principal_id: principalId,
          permission: permission as ShareGrant['permission'],
        });
        grants.push(g);
      }
      g.permission = permission as ShareGrant['permission'];
      return Promise.resolve(g);
    },
    RemoveGrant: (id: string, principalType: string, principalId: string): Promise<void> => {
      const s = sh.owned.find((x) => x.id === id);
      if (s)
        s.grants = (s.grants ?? []).filter(
          (g) => !(g.principal_id === principalId && g.principal_type === principalType),
        );
      return Promise.resolve();
    },
    SearchDirectoryUsers: (q: string): Promise<DirectoryUser[]> =>
      Promise.resolve(sh.users.filter((u) => matches(q, u.username, u.display_name ?? ''))),
    SearchDirectoryGroups: (q: string): Promise<DirectoryGroup[]> =>
      Promise.resolve(sh.groups.filter((g) => matches(q, g.name))),
  };
  const ConfigAPI = {
    Effective: (): Promise<ConfigState> => Promise.resolve(mock.config),
    Refresh: (): Promise<ConfigState> => Promise.resolve(mock.config),
  };

  /** The cache key of a preview: the hash for the light one, "<hash>.dark" for the dark one. */
  const previewKey = (hash: string, variant: string): string =>
    variant ? `${hash}.${variant}` : hash;
  const DrawingAPI = {
    Preview: (id: string, path: string, variant = ''): Promise<{ hash: string; svg: string }> => {
      const content = vaultOf(id).files.get(path);
      if (content === undefined) return reject('not-found: no such file');
      const hash = hashOf(content);
      return Promise.resolve({ hash, svg: mock.previews.get(previewKey(hash, variant)) ?? '' });
    },
    SavePreview: (_id: string, hash: string, variant: string, svg: string): Promise<void> => {
      mock.previews.set(previewKey(hash, variant), svg);
      return Promise.resolve();
    },
    WriteExport: (
      _id: string,
      drawingPath: string,
      variant: string,
      format: string,
      base64: string,
    ): Promise<string> => {
      const path = `${drawingPath}.${variant ? variant + '.' : ''}${format}`;
      mock.drawingExports.set(path, base64);
      return Promise.resolve(path);
    },
    /** Plain ```json blocks only (the real binding also reads LZ-string data and embedded files). */
    ImportLegacy: (id: string, src: string): Promise<string> => {
      const v = vaultOf(id);
      const md = v.files.get(src);
      if (md === undefined || !src.endsWith('.excalidraw.md'))
        return reject('invalid: not a legacy drawing');
      const block = /```json\s*\n([\s\S]*?)```/.exec(md)?.[1];
      if (!block) return reject('invalid: no drawing data found');
      const stem = src.slice(0, -'.excalidraw.md'.length);
      let out = `${stem}.excalidraw`;
      for (let i = 1; v.files.has(out); i++) out = `${stem} ${i}.excalidraw`;
      v.files.set(out, block);
      return Promise.resolve(out);
    },
  };

  const VaultCryptoAPI = {
    Unlock: (id: string, secret: string, isRecovery: boolean): Promise<boolean> => {
      const l = linkOf(id);
      if (!l.linked || l.kind !== 'private') return reject('only private vaults are encrypted');
      const keys = sy.secrets.get(l.cloudVaultId);
      const ok = isRecovery
        ? secret.replace(/[-\s]/g, '').toUpperCase() === (keys?.recoveryKey ?? '').replace(/-/g, '')
        : secret === keys?.passphrase;
      if (!ok) return reject('wrong-secret: wrong passphrase or recovery key');
      sy.links.set(id, { ...l, locked: false });
      setStatus(id, { phase: 'idle', kind: 'private' });
      return Promise.resolve(isRecovery);
    },
    Lock: (id: string): Promise<void> => {
      const l = linkOf(id);
      sy.links.set(id, { ...l, locked: true });
      mock.webview.endViews(id, 'vault-locked');
      setStatus(id, { phase: 'locked' });
      mock.emit(Events.vaultLocked, { vaultId: id, reason: 'manual', pending: 0, conflicts: 0 });
      return Promise.resolve();
    },
    Activity: (): Promise<void> => {
      mock.activity++;
      return Promise.resolve();
    },
    SetPassphrase: async (id: string, passphrase: string): Promise<void> => {
      const weak = await weakPassphrase(passphrase);
      if (weak) return reject(weak);
      const l = linkOf(id);
      const keys = sy.secrets.get(l.cloudVaultId);
      if (keys) sy.secrets.set(l.cloudVaultId, { ...keys, passphrase });
      return Promise.resolve();
    },
    ChangePassphrase: async (id: string, oldPass: string, newPass: string): Promise<void> => {
      const weak = await weakPassphrase(newPass);
      if (weak) return reject(weak);
      const l = linkOf(id);
      const keys = sy.secrets.get(l.cloudVaultId);
      if (!keys || keys.passphrase !== oldPass)
        return reject('wrong-secret: wrong passphrase or recovery key');
      sy.secrets.set(l.cloudVaultId, { ...keys, passphrase: newPass });
      return Promise.resolve();
    },
    RegenerateRecoveryKey: (id: string, passphrase: string): Promise<string> => {
      const l = linkOf(id);
      const keys = sy.secrets.get(l.cloudVaultId);
      if (!keys || keys.passphrase !== passphrase)
        return reject('wrong-secret: wrong passphrase or recovery key');
      const recoveryKey = 'ZZZZZ-YYYYY-XXXXX-WWWWW-VVVVV-UUUUU-TTTTT-SSSSS-RRRRR-QQQQQ-PPP';
      sy.secrets.set(l.cloudVaultId, { ...keys, recoveryKey });
      return Promise.resolve(recoveryKey);
    },
    DiskEncryption: (): Promise<DiskEncryption> => Promise.resolve(sy.disk),
  };

  const GraphAPI = {
    Build: (id: string, o: GraphOptions): Promise<GraphData> => {
      // Benchmarks and e2e runs can ask for a synthetic graph of a given size.
      const fixture = (window as unknown as { __CLARAE_GRAPH_FIXTURE__?: number })
        .__CLARAE_GRAPH_FIXTURE__;
      // __CLARAE_GRAPH_KINDS__: the same graph with a mix of kinds of document, not only notes.
      const kinds = !!(window as unknown as { __CLARAE_GRAPH_KINDS__?: boolean })
        .__CLARAE_GRAPH_KINDS__;
      if (fixture) return Promise.resolve(syntheticGraph(fixture, 3, 1, kinds));
      const v = vaultOf(id);
      // What the index knows as nodes: notes and presentations, drawings, canvases and bases.
      const inGraph = (p: string): boolean => nodeKind(p) !== 'attachment';
      const documents = [...v.files.keys()].filter(inGraph);
      return Promise.resolve(
        buildMockGraph(
          {
            paths: [...documents, ...v.binaries.keys()],
            links: (p) =>
              outgoing(v, p)
                .filter((l) => l.path === '' || inGraph(l.path) || v.binaries.has(l.path))
                .map((l) => ({ path: l.path, raw: l.raw })),
            // only notes carry tags
            tags: (p) =>
              isNote(p) ? extract(stem(p), v.files.get(p) ?? '').tags.map((t) => t.name) : [],
            text: (p) => v.files.get(p) ?? '',
          },
          o,
        ),
      );
    },
  };

  const w = window as unknown as Record<string, unknown>;
  w['go'] = {
    app: {
      VaultAPI,
      SearchAPI,
      ExportAPI,
      SettingsAPI,
      AuthAPI,
      LinksAPI,
      TagsAPI,
      PropertiesAPI,
      BasesAPI,
      SyncAPI,
      VaultCryptoAPI,
      DrawingAPI,
      SharingAPI,
      ConfigAPI,
      GraphAPI,
      WebViewAPI: webviews.api,
      TerminalAPI: terminals.api,
      MCPAPI: mcps.api,
      PresenceAPI: presences.api,
      OfficeAPI,
      // With the real engines when the build has them (office.ts), over the placeholder OfficeAPI above.
      ...(officeEngineAvailable() ? createOfficeEngine() : {}),
      ...notesMock({ vaultOf, resolve, changed }),
      HistoryAPI: createHistoryAPI(mock.history, {
        files: (id) => vaultOf(id).files,
        changed,
        hash: hashOf,
      }),
      ImporterAPI: createImporterMock((name, payload) => mock.emit(name, payload)),
      UpdaterAPI: createUpdaterMock((name, payload) => mock.emit(name, payload)),
    },
  };
  w['runtime'] = {
    EventsOnMultiple: (name: string, cb: Handler, _max: number) => {
      if (!handlers.has(name)) handlers.set(name, new Set());
      handlers.get(name)?.add(cb);
      return () => handlers.get(name)?.delete(cb);
    },
    EventsOff: (name: string) => handlers.delete(name),
    EventsEmit: (name: string, ...data: unknown[]) => mock.emit(name, data[0]),
    BrowserOpenURL: () => undefined,
    WindowShow: () => undefined,
    WindowSetTitle: () => undefined,
    Quit: () => {
      mock.quits++;
    },
  };
  return mock;
}
