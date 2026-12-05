// Thin typed facade over the generated Wails bindings (wailsjs/, do not edit)
// so the rest of the frontend imports one module and tests can mock it.
// Model types are exposed as plain data shapes (without the generated
// `convertValues` helper) so literals and mocks type-check structurally.
//
// One facade, two hosts (ADR-0029, ADR-0030). On the desktop the wailsjs modules
// call window.go, installed by Wails. In the browser the very same modules run
// unchanged: web/src/workbench/bridge.ts installs window.go (and window.runtime)
// and forwards every call to the Go core compiled to WebAssembly, which serves
// the same App.Services(). So a binding added here exists on both hosts by
// construction; what can still differ is the host (Go `Host`, capabilities).
//
// A new binding (docs/desktop-web-sync.md, "Una funzione nuova, passo per passo"):
//   - the Go method in a service of App.Services(), then `task gen` (wailsjs and
//     the browser host's typed client, web/src/workbench/core.gen.ts);
//   - an entry in shared/parity/features.yaml (`bindings` of its feature), or
//     `task parity` fails;
//   - if it depends on the host, a capability declared by the core
//     (apps/desktop/internal/app/capabilities.go) and named by the command or
//     action that uses it (`requires`), never a check of the platform here;
//   - for cloud management, the OpenAPI types (internal/app/cloudapi) and a
//     CloudPort method (packages/cloud-features/src/port.ts) implemented by both
//     adapters, RestCloudPort and CoreCloudPort: settings and sharing panels go
//     through the port, not through this facade (ESLint).
import * as VaultAPI from '../../wailsjs/go/app/VaultAPI';
import * as SearchAPI from '../../wailsjs/go/app/SearchAPI';
import * as ExportAPI from '../../wailsjs/go/app/ExportAPI';
import * as SettingsAPI from '../../wailsjs/go/app/SettingsAPI';
import * as AuthAPI from '../../wailsjs/go/app/AuthAPI';
import * as LinksAPI from '../../wailsjs/go/app/LinksAPI';
import * as TagsAPI from '../../wailsjs/go/app/TagsAPI';
import * as PropertiesAPI from '../../wailsjs/go/app/PropertiesAPI';
import * as SyncAPI from '../../wailsjs/go/app/SyncAPI';
import * as VaultCryptoAPI from '../../wailsjs/go/app/VaultCryptoAPI';
import * as DrawingAPI from '../../wailsjs/go/app/DrawingAPI';
import * as SharingAPI from '../../wailsjs/go/app/SharingAPI';
import * as ConfigAPI from '../../wailsjs/go/app/ConfigAPI';
import * as GraphAPI from '../../wailsjs/go/app/GraphAPI';
import * as WebViewAPI from '../../wailsjs/go/app/WebViewAPI';
import * as TerminalAPI from '../../wailsjs/go/app/TerminalAPI';
import * as MCPAPI from '../../wailsjs/go/app/MCPAPI';
import * as PresenceAPI from '../../wailsjs/go/app/PresenceAPI';
import * as OfficeAPI from '../../wailsjs/go/app/OfficeAPI';
import * as SheetAPI from '../../wailsjs/go/app/SheetAPI';
import * as DocxAPI from '../../wailsjs/go/app/DocxAPI';
import * as PptxAPI from '../../wailsjs/go/app/PptxAPI';
import * as CadAPI from '../../wailsjs/go/app/CadAPI';
import type { GraphData, GraphOptions } from '../graph/types';
import * as BasesAPI from '../../wailsjs/go/app/BasesAPI';
import type { BaseInfo, BasePatch, BaseResult, ViewPatch } from '../bases/types';
import * as TemplatesAPI from '../../wailsjs/go/app/TemplatesAPI';
import * as ComposerAPI from '../../wailsjs/go/app/ComposerAPI';
import { EventsOn } from '../../wailsjs/runtime/runtime';
import type { EventName, EventPayload } from './events.gen';
import type { Capabilities } from '../platform';
import type { Schemas } from '@clarae/api-client';
import type {
  app,
  auth,
  composer,
  links,
  officeapi,
  search,
  sheet as sheetBinding,
  sync,
  vault,
} from '../../wailsjs/go/models';
import type * as SheetModel from './sheetModel';
import * as HistoryAPI from '../../wailsjs/go/app/HistoryAPI';
import type { history as localHistory } from '../../wailsjs/go/models';

type Plain<T> = Omit<T, 'convertValues'>;

/** A binding of the sheet engine whose reply is typed with the editor's plain model types (sheetModel.ts). */
const plain = <A extends unknown[], R>(f: (...a: A) => Promise<R>) =>
  f as unknown as (...a: A) => Promise<SheetModel.Deep<R>>;

/** Model namespaces of the office engines (ADR-0074), for the editors' types. */
export type { cad as CadModel, officeapi as OfficeModel } from '../../wailsjs/go/models';
export type * as SheetModel from './sheetModel';

export type VaultInfo = Plain<app.VaultInfo>;
export type ExportResult = Plain<app.ExportResult>;
export type WebViewStatus = Plain<app.WebViewStatus>;
export type WebViewOpened = Plain<app.WebViewOpened>;
export type TerminalSession = Plain<app.TerminalSession>;
export type TerminalSnapshot = Plain<app.TerminalSnapshot>;
export type TerminalOpenCheck = Plain<app.TerminalOpenCheck>;
/** A rectangle of the window as fractions (0..1) of its content view, origin top-left (WebViewAPI). */
export interface ViewBounds {
  x: number;
  y: number;
  width: number;
  height: number;
}
/** Where a collaborator is in a file, in the document (never screen pixels): a text position or a point of the scene. */
export type PresencePos =
  { kind: 'text'; line: number; col: number } | { kind: 'scene'; x: number; y: number };
/** Why a file is not watched: `not-shared` (private or not shared vault), `not-synced` (no `file_id` yet), `disabled` (flag), `offline`. */
export interface PresenceWatching {
  watching: boolean;
  reason: string;
}
export type NoteContent = Plain<app.NoteContent>;
export type WriteResult = Plain<app.WriteResult>;
/** The outcome of writing the text of a .base: `restored` when the core put back its system filters. */
export type SourceWriteResult = Plain<app.SourceWriteResult>;
export type MergeEditResult = Plain<app.MergeEditResult>;
export type DrawingPreview = Plain<app.DrawingPreview>;
export type AppSettings = Plain<app.AppSettings>;
/** The MCP server for external agents (ADR-0079): its settings (part of AppSettings) and its state. */
export type MCPSettings = Plain<app.MCPSettings>;
export type MCPStatus = Plain<app.MCPStatus>;
export type Entry = Plain<vault.Entry>;
export type SearchHit = Plain<search.Hit>;
export type SearchResults = Omit<Plain<search.Results>, 'hits'> & { hits: SearchHit[] };
export type SearchSort = 'relevance' | 'name' | 'modified';
export type BinaryContent = Plain<app.BinaryContent>;
/** An empty document of an office kind (ADR-0074): its bytes in base64 and its extension (".xlsx"). */
export type BlankDocument = Plain<officeapi.BlankDocument>;
export type TagCount = Plain<app.TagCount>;
export type PropertyKey = Plain<app.PropertyKey>;
export type Suggestion = Plain<links.Suggestion>;
export type SuggestKind = 'notes' | 'headings' | 'blocks' | 'tags' | 'properties' | 'all';
export type NoteLink = Plain<links.Link>;
export type Mention = Plain<links.Mention>;
export interface RenameEdit {
  line: number;
  start: number;
  end: number;
  old: string;
  new: string;
}
export interface RenameFileEdit {
  path: string;
  hash: string;
  edits: RenameEdit[];
  /** "kanban-system" marks the rewrite of a managed kanban's folder filter (not a link edit). */
  kind?: string;
}
export interface RenamePlan {
  from: string;
  to: string;
  moves: { from: string; to: string }[];
  files: RenameFileEdit[];
}
export type SyncLinkInfo = Plain<sync.LinkInfo>;
/** A SyncLinkInfo with every field present (an unlinked vault by default). */
export function linkInfo(over: Partial<SyncLinkInfo> = {}): SyncLinkInfo {
  return {
    linked: false,
    cloudVaultId: '',
    kind: '',
    name: '',
    serverUrl: '',
    locked: false,
    paused: false,
    pollSeconds: 0,
    mount: false,
    permission: '',
    readOnly: false,
    revoked: false,
    ownerName: '',
    shareId: '',
    ...over,
  };
}
export type PermissionLevel = 'viewer' | 'editor' | 'manager';
export type MountState = Omit<Plain<sync.MountState>, 'permission' | 'resourceType'> & {
  permission: PermissionLevel;
  resourceType: 'vault' | 'folder' | 'file';
};
export type ConfigState = Plain<app.ConfigState>;
/** What a template creates: its extension decides (.md, .excalidraw, .marp). */
export type TemplateKind = 'note' | 'drawing' | 'presentation';
export type TemplateInfo = Omit<Plain<app.TemplateInfo>, 'source' | 'kind'> & {
  source: 'vault' | 'library';
  kind: TemplateKind;
};
export type TemplateMigration = Omit<Plain<app.TemplateMigration>, 'blocked'> & {
  /** Why the move cannot run now; '' when it can. */
  blocked: '' | 'read-only' | 'mount' | 'shared-folder' | 'offline';
};
export type NoteResult = Plain<app.NoteResult>;
export type DailyOptions = Plain<app.DailyOptions>;
export type UniqueOptions = Plain<app.UniqueOptions>;
export type MergePlan = Plain<composer.MergePlan>;
export type MergeResult = Plain<composer.MergeResult>;
export type ExtractOptions = Plain<composer.ExtractOptions>;
export type ExtractResult = Plain<composer.ExtractResult>;
export type SyncLinkResult = Plain<sync.LinkResult>;
export type SyncPhase = 'idle' | 'syncing' | 'paused' | 'offline' | 'error' | 'locked';
export type SyncStatus = Omit<Plain<sync.Status>, 'phase' | 'lastSync'> & {
  phase: SyncPhase;
  lastSync: string;
};
export type SyncConflict = Omit<Plain<sync.Conflict>, 'createdAt'> & { createdAt: string };
/** A file (or folder) this device does not send to the cloud, with the reason (ADR-0066). */
export type UnsentItem = Plain<sync.UnsentItem>;
export type RevisionInfo = Omit<Plain<sync.RevisionInfo>, 'time'> & { time: string };
export type HistorySnapshot = Omit<Plain<localHistory.Snapshot>, 'time'> & { time: string };
export type HistoryDeleted = Omit<Plain<localHistory.Deleted>, 'time'> & { time: string };
export type HistorySettings = Plain<localHistory.Settings>;
// The cloud-management bindings speak the OpenAPI types (ADR-0045 §6): their models (package
// cloudapi of the core) equal these Schemas, which cloud/bindingTypes.test.ts asserts.
export type CloudVault = Schemas['Vault'];
/** A device of the account; `current` marks the device the core runs on. */
export type CloudDevice = Schemas['Device'] & { current: boolean };
export type CloudUsage = Schemas['Usage'];
export type Share = Schemas['Share'];
/** A page of shares (GET /shares): `next_cursor` is absent on the last page. */
export type SharePage = Schemas['SharePage'];
export type ShareGrant = Schemas['Grant'];
export type NewGrant = Schemas['NewGrant'];
export type ShareUpdate = Schemas['UpdateShare'];
export type DirectoryUser = Schemas['DirectoryUser'];
export type DirectoryGroup = Schemas['DirectoryGroup'];
export type ConflictTexts = Plain<app.ConflictTexts>;
export type ConflictAction = 'keep-remote' | 'keep-local' | 'keep-both' | 'merged';
export type VaultKind = 'private' | 'shared';
export type DiskEncryption = 'encrypted' | 'unencrypted' | 'unknown';
export type AuthProfile = Plain<auth.Profile>;
export type AuthState = Omit<Plain<auth.State>, 'profile'> & { profile: AuthProfile };

export const api = {
  vault: {
    listRecent: (): Promise<VaultInfo[]> => VaultAPI.ListRecent(),
    listOpen: (): Promise<VaultInfo[]> => VaultAPI.ListOpen(),
    pickFolder: (title: string): Promise<string> => VaultAPI.PickFolder(title),
    open: (path: string): Promise<VaultInfo> => VaultAPI.OpenVault(path),
    close: (vaultId: string): Promise<void> => VaultAPI.CloseVault(vaultId),
    /** Asks where to save (native dialog) and writes the vault as a ZIP file. */
    exportZip: (vaultId: string): Promise<ExportResult> => VaultAPI.ExportZip(vaultId),
    listTree: (vaultId: string): Promise<Entry[]> => VaultAPI.ListTree(vaultId),
    readNote: (vaultId: string, path: string): Promise<NoteContent> =>
      VaultAPI.ReadNote(vaultId, path),
    writeNote: (
      vaultId: string,
      path: string,
      content: string,
      expectedHash: string,
    ): Promise<WriteResult> => VaultAPI.WriteNote(vaultId, path, content, expectedHash),
    /**
     * The three-way merge of the sync for a file edited here (`ours`, from `base`) while it changed
     * on disk (`theirs`). Nothing is read or written: `merged` is saved over `theirs` when `clean`.
     */
    mergeEdit: (
      vaultId: string,
      path: string,
      base: string,
      ours: string,
      theirs: string,
    ): Promise<MergeEditResult> => VaultAPI.MergeEdit(vaultId, path, base, ours, theirs),
    createFolder: (vaultId: string, path: string): Promise<void> =>
      VaultAPI.CreateFolder(vaultId, path),
    rename: (vaultId: string, from: string, to: string): Promise<void> =>
      VaultAPI.Rename(vaultId, from, to),
    trash: (vaultId: string, path: string): Promise<string> => VaultAPI.Trash(vaultId, path),
    rebuildIndex: (vaultId: string): Promise<void> => VaultAPI.RebuildIndex(vaultId),
    readConfig: (vaultId: string, name: string): Promise<string> =>
      VaultAPI.ReadConfig(vaultId, name),
    writeConfig: (vaultId: string, name: string, content: string): Promise<void> =>
      VaultAPI.WriteConfig(vaultId, name, content),
    readBinary: (vaultId: string, path: string): Promise<BinaryContent> =>
      VaultAPI.ReadBinary(vaultId, path),
    /**
     * Writes a binary file (base64) like writeNote: atomic, `expectedHash` is the hash of the version
     * the caller read ("" creates, and fails if the file exists); a stale hash is a `conflict`.
     */
    writeBinary: (
      vaultId: string,
      path: string,
      dataBase64: string,
      expectedHash: string,
    ): Promise<WriteResult> => VaultAPI.WriteBinary(vaultId, path, dataBase64, expectedHash),
    saveAttachment: (vaultId: string, dir: string, name: string, base64: string): Promise<string> =>
      VaultAPI.SaveAttachment(vaultId, dir, name, base64),
    /** Opens a file with the system's application for its type (capability openWithSystemApp). */
    openWithSystemApp: (vaultId: string, path: string): Promise<void> =>
      VaultAPI.OpenWithSystemApp(vaultId, path),
    /** Shows a file selected in the system file manager (capability openWithSystemApp). */
    revealInFolder: (vaultId: string, path: string): Promise<void> =>
      VaultAPI.RevealInFolder(vaultId, path),
    /** Saves a copy of a file outside the vault: a download in the browser, "save as" on the desktop. */
    downloadFile: (vaultId: string, path: string): Promise<ExportResult> =>
      VaultAPI.DownloadFile(vaultId, path),
  },
  /**
   * The document engines of ADR-0074. On the web they live in a second WebAssembly module, loaded on
   * the first call; the facade does not tell: both hosts expose them as window.go.app.OfficeAPI.
   */
  office: {
    /** An empty document of a kind: "sheet" (.xlsx), "textdoc" (.docx), "deck" (.pptx), "cad" (.dxf). */
    blank: (kind: string): Promise<BlankDocument> => OfficeAPI.Blank(kind),
    kinds: (): Promise<string[]> => OfficeAPI.Kinds(),
  },
  /** Spreadsheet engine (ADR-0075): sessions in Go, a delta protocol over the visible window. */
  sheet: {
    // the commands and the queries are the editor's plain types; the binding wants the generated classes
    apply: (sid: string, ops: SheetModel.Op[], win: SheetModel.Window): Promise<SheetModel.Patch> =>
      SheetAPI.Apply(sid, ops as sheetBinding.Op[], win),
    cell: plain(SheetAPI.Cell),
    cfRules: plain(SheetAPI.CfRules),
    chartData: plain(SheetAPI.ChartData),
    charts: plain(SheetAPI.Charts),
    checkValue: plain(SheetAPI.CheckValue),
    close: SheetAPI.Close,
    exportCSV: SheetAPI.ExportCSV,
    filterValues: plain(SheetAPI.FilterValues),
    find: (sid: string, q: SheetModel.FindQuery): Promise<SheetModel.CellRef[]> =>
      SheetAPI.Find(sid, q as sheetBinding.FindQuery),
    functions: SheetAPI.Functions,
    importCSV: SheetAPI.ImportCSV,
    info: plain(SheetAPI.Info),
    invalidCells: plain(SheetAPI.InvalidCells),
    layout: plain(SheetAPI.Layout),
    names: plain(SheetAPI.Names),
    notes: plain(SheetAPI.Notes),
    open: SheetAPI.Open,
    pivots: plain(SheetAPI.Pivots),
    query: plain(SheetAPI.Query),
    queryFormulas: plain(SheetAPI.QueryFormulas),
    redo: plain(SheetAPI.Redo),
    serialize: SheetAPI.Serialize,
    setLocale: SheetAPI.SetLocale,
    sparklines: SheetAPI.Sparklines as unknown as (
      sid: string,
      sheet: string,
    ) => Promise<SheetModel.SparklineSet>,
    styles: SheetAPI.Styles,
    undo: plain(SheetAPI.Undo),
    validationList: plain(SheetAPI.ValidationList),
  },
  /** Document engine (ADR-0076): .docx to and from ProseMirror JSON (internal/office/docx/schema.md). */
  docx: {
    addDocxImage: DocxAPI.AddDocxImage,
    closeDocx: DocxAPI.CloseDocx,
    editableCopy: DocxAPI.EditableCopy,
    openDocx: DocxAPI.OpenDocx,
    readImage: DocxAPI.ReadImage,
    saveDocx: DocxAPI.SaveDocx,
    saveDocxFull: DocxAPI.SaveDocxFull,
  },
  /** Slide deck engine (ADR-0077): .pptx to and from the model of internal/office/pptx/model.md. */
  pptx: {
    closePptx: PptxAPI.ClosePptx,
    openPptx: PptxAPI.OpenPptx,
    /** The built-in themes ApplyPptxTheme takes (no session needed). */
    pptxThemes: PptxAPI.PptxThemes,
    /** A built-in theme on the file the session holds (save first, adopt the deck it returns). */
    applyPptxTheme: PptxAPI.ApplyPptxTheme,
    setPptxThemeColors: PptxAPI.SetPptxThemeColors,
    setPptxThemeFonts: PptxAPI.SetPptxThemeFonts,
    readMedia: PptxAPI.ReadMedia,
    savePptx: PptxAPI.SavePptx,
  },
  /** Technical drawing engine (ADR-0078): DXF sessions in Go, viewport queries, snap, undo. */
  cad: {
    apply: CadAPI.Apply,
    close: CadAPI.Close,
    /** The parametric constraints, their groups and degrees of freedom (ADR-0085). */
    constraints: CadAPI.Constraints,
    construct: CadAPI.Construct,
    describe: CadAPI.Describe,
    exportSVG: CadAPI.ExportSVG,
    grips: CadAPI.Grips,
    info: CadAPI.Info,
    measure: CadAPI.Measure,
    new: CadAPI.New,
    open: CadAPI.Open,
    openData: CadAPI.OpenData,
    pick: CadAPI.Pick,
    /** The drawing on a sheet at scale, as an SVG in millimetres (ADR-0084). */
    plot: CadAPI.Plot,
    /** A layout: the sheet, its viewports and the model seen through each one (ADR-0084). */
    queryLayout: CadAPI.QueryLayout,
    queryViewport: CadAPI.QueryViewport,
    redo: CadAPI.Redo,
    selectBox: CadAPI.SelectBox,
    serialize: CadAPI.Serialize,
    snap: CadAPI.Snap,
    snapWith: CadAPI.SnapWith,
    undo: CadAPI.Undo,
  },
  drawing: {
    /**
     * The content hash of a drawing as it is on disk and the SVG cached for it ("" when there is
     * none), in the light theme or the dark one. The core hashes the file: its content does not
     * come over.
     */
    preview: (vaultId: string, path: string, variant: '' | 'dark' = ''): Promise<DrawingPreview> =>
      DrawingAPI.Preview(vaultId, path, variant),
    /** Caches the SVG of a drawing hash; `variant` "dark" is the picture of the dark theme. */
    savePreview: (
      vaultId: string,
      hash: string,
      variant: '' | 'dark',
      svg: string,
    ): Promise<void> => DrawingAPI.SavePreview(vaultId, hash, variant, svg),
    /** (Over)writes "<drawing>.[light.|dark.]png|svg" next to the drawing; returns its path. */
    writeExport: (
      vaultId: string,
      drawingPath: string,
      variant: '' | 'light' | 'dark',
      format: 'png' | 'svg',
      base64: string,
    ): Promise<string> => DrawingAPI.WriteExport(vaultId, drawingPath, variant, format, base64),
    /** Converts a legacy ".excalidraw.md" into a ".excalidraw" next to it; returns its path. */
    importLegacy: (vaultId: string, path: string): Promise<string> =>
      DrawingAPI.ImportLegacy(vaultId, path),
  },
  search: {
    query: (
      vaultId: string,
      q: string,
      sort: SearchSort = 'relevance',
      limit = 100,
    ): Promise<SearchResults> => SearchAPI.Query(vaultId, q, sort, limit),
    explain: (q: string): Promise<string[]> => SearchAPI.Explain(q),
  },
  exporter: {
    /** Asks where to save (native dialog) and writes a standalone HTML document. */
    saveHtml: (vaultId: string, name: string, html: string): Promise<ExportResult> =>
      ExportAPI.SaveHTML(vaultId, name, html),
    /** Opens the system print dialog (PDF through "Save as PDF"). */
    print: (): Promise<void> => ExportAPI.Print(),
    /** Asks where to save (native dialog) a PNG, SVG, PDF or excalidraw JSON given as base64. */
    saveFile: (
      vaultId: string,
      name: string,
      mime: string,
      base64: string,
    ): Promise<ExportResult> => ExportAPI.SaveFile(vaultId, name, mime, base64),
  },
  settings: {
    get: (): Promise<AppSettings> => SettingsAPI.Get(),
    // The generated parameter is the model class (its helper method is of no use to the caller).
    set: (s: AppSettings): Promise<void> => SettingsAPI.Set(s as app.AppSettings),
    info: (): Promise<Record<string, string>> => SettingsAPI.Info(),
    /** What this host offers (ADR-0045 §1); typed against the platform layer, so the two cannot drift. */
    capabilities: (): Promise<Capabilities> => SettingsAPI.Capabilities(),
  },
  mcp: {
    /** Whether the MCP server listens, where, and why not when it should (desktop only: capability mcpServer). */
    status: (): Promise<MCPStatus> => MCPAPI.Status(),
  },
  tags: {
    list: (vaultId: string): Promise<TagCount[]> => TagsAPI.List(vaultId),
  },
  bases: {
    load: (vaultId: string, path: string): Promise<BaseInfo> =>
      BasesAPI.Load(vaultId, path) as unknown as Promise<BaseInfo>,
    run: (vaultId: string, path: string, viewIndex: number, thisPath = ''): Promise<BaseResult> =>
      BasesAPI.Run(vaultId, path, viewIndex, thisPath),
    updateView: (
      vaultId: string,
      path: string,
      viewIndex: number,
      patch: ViewPatch,
      expectedHash: string,
    ): Promise<WriteResult> =>
      BasesAPI.UpdateView(vaultId, path, viewIndex, JSON.stringify(patch), expectedHash),
    /** Runs a view over the notes matching a full-text search (an empty query is run). */
    runWithOptions: (
      vaultId: string,
      path: string,
      viewIndex: number,
      thisPath: string,
      options: { query: string },
    ): Promise<BaseResult> =>
      BasesAPI.RunWithOptions(vaultId, path, viewIndex, thisPath, JSON.stringify(options)),
    /** Adds, removes or duplicates a view, or sets the filters of every view. */
    updateBase: (
      vaultId: string,
      path: string,
      patch: BasePatch,
      expectedHash: string,
    ): Promise<WriteResult> =>
      BasesAPI.UpdateBase(vaultId, path, JSON.stringify(patch), expectedHash),
    /**
     * Replaces the text of a .base (the YAML editor). In a managed kanban the core puts back the
     * marker and the system filters (`restored`); elsewhere the text is written as it is.
     */
    writeSource: (
      vaultId: string,
      basePath: string,
      text: string,
      expectedHash: string,
    ): Promise<SourceWriteResult> => BasesAPI.WriteSource(vaultId, basePath, text, expectedHash),
    /** The text of a new task note for a kanban view (nothing is written). */
    newTaskContent: (
      vaultId: string,
      basePath: string,
      viewIndex: number,
      title: string,
    ): Promise<string> => BasesAPI.NewTaskContent(vaultId, basePath, viewIndex, title),
    updateProperty: (
      vaultId: string,
      notePath: string,
      key: string,
      value: unknown,
      expectedHash: string,
    ): Promise<WriteResult> =>
      BasesAPI.UpdateProperty(vaultId, notePath, key, JSON.stringify(value), expectedHash),
    /** Several properties of a note in one write; a null value removes the property (ADR-0072). */
    updateProperties: (
      vaultId: string,
      notePath: string,
      props: Record<string, unknown>,
      expectedHash: string,
    ): Promise<WriteResult> =>
      BasesAPI.UpdateProperties(vaultId, notePath, JSON.stringify(props), expectedHash),
    newContent: (folder: string): Promise<string> => BasesAPI.NewBaseContent(folder),
    newKanbanContent: (folder: string): Promise<string> => BasesAPI.NewKanbanContent(folder),
  },
  properties: {
    keys: (vaultId: string): Promise<PropertyKey[]> => PropertiesAPI.Keys(vaultId),
    schema: (vaultId: string): Promise<Record<string, string>> => PropertiesAPI.Schema(vaultId),
    setType: (vaultId: string, key: string, kind: string): Promise<void> =>
      PropertiesAPI.SetType(vaultId, key, kind),
    update: (
      vaultId: string,
      path: string,
      key: string,
      value: unknown,
      expectedHash: string,
    ): Promise<WriteResult> =>
      PropertiesAPI.Update(vaultId, path, key, JSON.stringify(value), expectedHash),
    remove: (
      vaultId: string,
      path: string,
      key: string,
      expectedHash: string,
    ): Promise<WriteResult> => PropertiesAPI.Remove(vaultId, path, key, expectedHash),
  },
  links: {
    resolve: (vaultId: string, from: string, target: string): Promise<string> =>
      LinksAPI.Resolve(vaultId, from, target),
    suggest: (
      vaultId: string,
      kind: SuggestKind,
      query: string,
      notePath = '',
      limit = 30,
    ): Promise<Suggestion[]> => LinksAPI.Suggest(vaultId, kind, query, notePath, limit),
    outgoing: (vaultId: string, path: string): Promise<NoteLink[]> =>
      LinksAPI.Outgoing(vaultId, path),
    backlinks: (vaultId: string, path: string): Promise<NoteLink[]> =>
      LinksAPI.Backlinks(vaultId, path),
    planRename: (vaultId: string, from: string, to: string): Promise<RenamePlan> =>
      LinksAPI.PlanRename(vaultId, from, to),
    applyRename: (vaultId: string, from: string, to: string): Promise<RenamePlan> =>
      LinksAPI.ApplyRename(vaultId, from, to),
    mentions: (vaultId: string, path: string): Promise<Mention[]> =>
      LinksAPI.UnlinkedMentions(vaultId, path),
  },
  sync: {
    info: (vaultId: string): Promise<SyncLinkInfo> => SyncAPI.Info(vaultId),
    status: (vaultId: string): Promise<SyncStatus> =>
      SyncAPI.Status(vaultId) as Promise<SyncStatus>,
    linkNew: (
      vaultId: string,
      name: string,
      kind: VaultKind,
      passphrase: string,
    ): Promise<SyncLinkResult> => SyncAPI.LinkNew(vaultId, name, kind, passphrase),
    listCloudVaults: (): Promise<CloudVault[]> => SyncAPI.ListCloudVaults(),
    /** Soft-deleted vaults of the account that can still be restored (deleted_at set). */
    listDeletedCloudVaults: (): Promise<CloudVault[]> => SyncAPI.ListDeletedCloudVaults(),
    renameCloudVault: (cloudVaultId: string, name: string): Promise<CloudVault> =>
      SyncAPI.RenameCloudVault(cloudVaultId, name),
    /** Soft delete; the vaults of this device linked to it are disconnected and keep their files. */
    deleteCloudVault: (cloudVaultId: string): Promise<void> =>
      SyncAPI.DeleteCloudVault(cloudVaultId),
    restoreCloudVault: (cloudVaultId: string): Promise<CloudVault> =>
      SyncAPI.RestoreCloudVault(cloudVaultId),
    linkExisting: (vaultId: string, cloudVaultId: string): Promise<void> =>
      SyncAPI.LinkExisting(vaultId, cloudVaultId),
    unlink: (vaultId: string): Promise<void> => SyncAPI.Unlink(vaultId),
    setPaused: (vaultId: string, paused: boolean): Promise<void> =>
      SyncAPI.SetPaused(vaultId, paused),
    setPollInterval: (vaultId: string, seconds: number): Promise<void> =>
      SyncAPI.SetPollInterval(vaultId, seconds),
    syncNow: (vaultId: string): Promise<void> => SyncAPI.SyncNow(vaultId),
    conflicts: (vaultId: string): Promise<SyncConflict[]> => SyncAPI.Conflicts(vaultId),
    /** What this device does not send to the cloud, grouped by reason (ADR-0066). */
    unsent: (vaultId: string): Promise<UnsentItem[]> => SyncAPI.Unsent(vaultId),
    /** Puts the parked files back in the queue (all of them with no paths) and starts a cycle. */
    retryUnsent: (vaultId: string, paths: string[]): Promise<void> =>
      SyncAPI.RetryUnsent(vaultId, paths),
    conflictTexts: (vaultId: string, id: number): Promise<ConflictTexts> =>
      SyncAPI.ConflictTexts(vaultId, id),
    resolveConflict: (
      vaultId: string,
      id: number,
      action: ConflictAction,
      merged = '',
    ): Promise<void> => SyncAPI.ResolveConflict(vaultId, id, action, merged),
    history: (vaultId: string, path: string): Promise<RevisionInfo[]> =>
      SyncAPI.History(vaultId, path),
    revisionText: (vaultId: string, path: string, rev: number): Promise<string> =>
      SyncAPI.RevisionText(vaultId, path, rev),
    restoreRevision: (vaultId: string, path: string, rev: number): Promise<void> =>
      SyncAPI.RestoreRevision(vaultId, path, rev),
    devices: (): Promise<CloudDevice[]> => SyncAPI.Devices(),
    revokeDevice: (id: string): Promise<void> => SyncAPI.RevokeDevice(id),
    usage: (): Promise<CloudUsage> => SyncAPI.Usage(),
  },
  history: {
    list: (vaultId: string, path: string): Promise<HistorySnapshot[]> =>
      HistoryAPI.List(vaultId, path),
    read: (
      vaultId: string,
      snapshotId: string,
    ): Promise<{ snapshot: HistorySnapshot; content: string }> =>
      HistoryAPI.Read(vaultId, snapshotId),
    restore: (vaultId: string, snapshotId: string): Promise<WriteResult> =>
      HistoryAPI.Restore(vaultId, snapshotId),
    listDeleted: (vaultId: string): Promise<HistoryDeleted[]> => HistoryAPI.ListDeleted(vaultId),
    getSettings: (vaultId: string): Promise<HistorySettings> => HistoryAPI.GetSettings(vaultId),
    setSettings: (vaultId: string, s: HistorySettings): Promise<HistorySettings> =>
      HistoryAPI.SetSettings(vaultId, s),
  },
  sharing: {
    invitations: (): Promise<Share[]> => SharingAPI.Invitations(),
    mounts: (): Promise<MountState[]> => SharingAPI.Mounts() as Promise<MountState[]>,
    accept: (shareId: string): Promise<MountState> =>
      SharingAPI.AcceptShare(shareId) as Promise<MountState>,
    decline: (shareId: string): Promise<void> => SharingAPI.DeclineShare(shareId),
    openMount: (shareId: string): Promise<VaultInfo> => SharingAPI.OpenMount(shareId),
    removeMount: (shareId: string, keepCopy: boolean): Promise<VaultInfo> =>
      SharingAPI.RemoveMount(shareId, keepCopy),
    vaultShares: (vaultId: string): Promise<Share[]> => SharingAPI.VaultShares(vaultId),
    create: (
      vaultId: string,
      path: string,
      isDir: boolean,
      name: string,
      grants: NewGrant[],
      expiresAt = '',
    ): Promise<Share> => SharingAPI.CreateShare(vaultId, path, isDir, name, grants, expiresAt),
    /**
     * A page of the shares of the account: created or managed by the user ("owned"), or received.
     * cursor is "" for the first page, then the `next_cursor` of the page before.
     */
    list: (scope: 'owned' | 'received', cursor = ''): Promise<SharePage> =>
      SharingAPI.ListShares(scope, cursor),
    /** Shares a whole cloud vault (empty pathPrefix) or one of its folders, by cloud vault id. */
    createCloud: (
      cloudVaultId: string,
      pathPrefix: string,
      name: string,
      grants: NewGrant[],
      expiresAt = '',
    ): Promise<Share> =>
      SharingAPI.CreateCloudShare(cloudVaultId, pathPrefix, name, grants, expiresAt),
    /** The body of PATCH /shares/{id}: a new name, a new expiry, or `clear_expiry`. */
    update: (shareId: string, change: ShareUpdate): Promise<Share> =>
      SharingAPI.UpdateShare(shareId, change),
    share: (shareId: string): Promise<Share> => SharingAPI.Share(shareId),
    revoke: (shareId: string): Promise<void> => SharingAPI.RevokeShare(shareId),
    setGrant: (
      shareId: string,
      principalType: 'user' | 'group',
      principalId: string,
      permission: PermissionLevel,
    ): Promise<ShareGrant> => SharingAPI.SetGrant(shareId, principalType, principalId, permission),
    removeGrant: (
      shareId: string,
      principalType: 'user' | 'group',
      principalId: string,
    ): Promise<void> => SharingAPI.RemoveGrant(shareId, principalType, principalId),
    /** Users to share with (GET /directory/users). */
    searchUsers: (query: string): Promise<DirectoryUser[]> =>
      SharingAPI.SearchDirectoryUsers(query),
    /** Groups to share with (GET /directory/groups). */
    searchGroups: (query: string): Promise<DirectoryGroup[]> =>
      SharingAPI.SearchDirectoryGroups(query),
  },
  config: {
    effective: (): Promise<ConfigState> => ConfigAPI.Effective(),
    refresh: (): Promise<ConfigState> => ConfigAPI.Refresh(),
  },
  templates: {
    /** Settings of daily notes, unique notes and templates (.clarae/daily.json; "" when unset). */
    readSettings: (vaultId: string): Promise<string> => TemplatesAPI.ReadSettings(vaultId),
    writeSettings: (vaultId: string, content: string): Promise<void> =>
      TemplatesAPI.WriteSettings(vaultId, content),
    /**
     * Templates of the vault (the notes, drawings and presentations of the templates folder of its
     * configuration folder, ADR-0068) plus the read-only group library when mounted.
     */
    list: (vaultId: string): Promise<TemplateInfo[]> =>
      TemplatesAPI.List(vaultId) as Promise<TemplateInfo[]>,
    /** Adds a template with this content to the vault (a taken name gets a numeric suffix). */
    create: (
      vaultId: string,
      name: string,
      kind: TemplateKind,
      content: string,
    ): Promise<TemplateInfo> =>
      TemplatesAPI.Create(vaultId, name, kind, content) as Promise<TemplateInfo>,
    /** What moving the templates of the folder they were in up to 1.8 would move; changes nothing. */
    migrationPlan: (vaultId: string): Promise<TemplateMigration> =>
      TemplatesAPI.MigrationPlan(vaultId) as Promise<TemplateMigration>,
    /** Moves those templates to the templates folder and rewrites the settings that name them. */
    migrate: (vaultId: string): Promise<TemplateMigration> =>
      TemplatesAPI.Migrate(vaultId) as Promise<TemplateMigration>,
    /** Records that the move was offered and declined: it is not offered again. */
    declineMigration: (vaultId: string): Promise<void> => TemplatesAPI.DeclineMigration(vaultId),
    expand: (vaultId: string, ref: string, title: string, lang: string): Promise<string> =>
      TemplatesAPI.Expand(vaultId, ref, title, lang),
    openDaily: (vaultId: string, o: DailyOptions): Promise<NoteResult> =>
      TemplatesAPI.OpenDaily(vaultId, o),
    dailyAdjacent: (
      path: string,
      folder: string,
      format: string,
      lang: string,
      delta: number,
    ): Promise<string> => TemplatesAPI.DailyAdjacent(path, folder, format, lang, delta),
    newUnique: (vaultId: string, o: UniqueOptions): Promise<NoteResult> =>
      TemplatesAPI.NewUnique(vaultId, o),
    createFromTemplate: (
      vaultId: string,
      dir: string,
      name: string,
      ref: string,
      lang: string,
    ): Promise<string> => TemplatesAPI.CreateFromTemplate(vaultId, dir, name, ref, lang),
  },
  composer: {
    planMerge: (vaultId: string, source: string, target: string): Promise<MergePlan> =>
      ComposerAPI.PlanMerge(vaultId, source, target),
    applyMerge: (
      vaultId: string,
      source: string,
      target: string,
      separator: string,
    ): Promise<MergeResult> => ComposerAPI.ApplyMerge(vaultId, source, target, separator),
    suggestTitle: (selection: string): Promise<string> => ComposerAPI.SuggestTitle(selection),
    extract: (vaultId: string, o: ExtractOptions): Promise<ExtractResult> =>
      ComposerAPI.Extract(vaultId, o),
  },
  crypto: {
    unlock: (vaultId: string, secret: string, isRecovery: boolean): Promise<boolean> =>
      VaultCryptoAPI.Unlock(vaultId, secret, isRecovery),
    lock: (vaultId: string): Promise<void> => VaultCryptoAPI.Lock(vaultId),
    /** User activity: restarts the idle timer of the unlocked private vaults (see app/activity). */
    activity: (): Promise<void> => VaultCryptoAPI.Activity(),
    setPassphrase: (vaultId: string, newPassphrase: string): Promise<void> =>
      VaultCryptoAPI.SetPassphrase(vaultId, newPassphrase),
    changePassphrase: (
      vaultId: string,
      oldPassphrase: string,
      newPassphrase: string,
    ): Promise<void> => VaultCryptoAPI.ChangePassphrase(vaultId, oldPassphrase, newPassphrase),
    regenerateRecoveryKey: (vaultId: string, passphrase: string): Promise<string> =>
      VaultCryptoAPI.RegenerateRecoveryKey(vaultId, passphrase),
    diskEncryption: (): Promise<DiskEncryption> =>
      VaultCryptoAPI.DiskEncryption() as Promise<DiskEncryption>,
  },
  auth: {
    status: (): Promise<AuthState> => AuthAPI.Status(),
    login: (serverUrl: string): Promise<AuthState> => AuthAPI.Login(serverUrl),
    logout: (): Promise<AuthState> => AuthAPI.Logout(),
    /** Replaces a device the cloud refuses as revoked with a new registration (status device_revoked). */
    reregisterDevice: (): Promise<AuthState> => AuthAPI.ReregisterDevice(),
  },
  graph: {
    /** Nodes and edges of the vault (or the neighbourhood of options.center) from the local index. */
    build: (vaultId: string, options: GraphOptions): Promise<GraphData> =>
      GraphAPI.Build(vaultId, options),
  },
  /**
   * The browser inside the tab of an application (a native view above the page: desktop with the
   * capability `embeddedBrowser` only; elsewhere every call is refused with `webview-unavailable`).
   * Only webapp/nativeViews.ts talks to it.
   */
  webview: {
    status: (): Promise<WebViewStatus> => WebViewAPI.Status(),
    open: (vaultId: string, url: string, bounds: ViewBounds): Promise<WebViewOpened> =>
      WebViewAPI.Open(vaultId, url, bounds),
    setBounds: (vaultId: string, viewId: string, bounds: ViewBounds): Promise<void> =>
      WebViewAPI.SetBounds(vaultId, viewId, bounds),
    setVisible: (vaultId: string, viewId: string, visible: boolean): Promise<void> =>
      WebViewAPI.SetVisible(vaultId, viewId, visible),
    navigate: (vaultId: string, viewId: string, url: string): Promise<void> =>
      WebViewAPI.Navigate(vaultId, viewId, url),
    back: (vaultId: string, viewId: string): Promise<void> => WebViewAPI.Back(vaultId, viewId),
    forward: (vaultId: string, viewId: string): Promise<void> =>
      WebViewAPI.Forward(vaultId, viewId),
    reload: (vaultId: string, viewId: string): Promise<void> => WebViewAPI.Reload(vaultId, viewId),
    focus: (vaultId: string, viewId: string): Promise<void> => WebViewAPI.Focus(vaultId, viewId),
    close: (vaultId: string, viewId: string): Promise<void> => WebViewAPI.Close(vaultId, viewId),
    closeVault: (vaultId: string): Promise<void> => WebViewAPI.CloseVault(vaultId),
    /** The key combinations a view hands to the application (accelerators of the core's grammar). */
    reserveKeys: (accelerators: string[]): Promise<void> => WebViewAPI.ReserveKeys(accelerators),
    /** Deletes the session data of the vault's applications on this device. */
    clearData: (vaultId: string): Promise<void> => WebViewAPI.ClearData(vaultId),
  },
  /**
   * The integrated terminal (desktop with the capability `terminal`; elsewhere every call is refused
   * with `terminal-unavailable`). The UI never names a program or a path: it passes the id of a vault and
   * the core starts the shell in its root. Only terminal/controller.ts talks to it.
   */
  terminal: {
    /** Starts a shell for the vault (`''` = the home directory) at the size of the panel. */
    open: (vaultId: string, cols: number, rows: number): Promise<TerminalSession> =>
      TerminalAPI.Open(vaultId, cols, rows),
    /** Whether `open` would start a shell: not for a vault the user may only read. */
    canOpen: (vaultId: string): Promise<TerminalOpenCheck> => TerminalAPI.CanOpen(vaultId),
    write: (id: string, data: string): Promise<void> => TerminalAPI.Write(id, data),
    resize: (id: string, cols: number, rows: number): Promise<void> =>
      TerminalAPI.Resize(id, cols, rows),
    close: (id: string): Promise<void> => TerminalAPI.Close(id),
    list: (): Promise<TerminalSession[]> => TerminalAPI.List(),
    /** What a session has shown and the `seq` of its last event (to redraw it in another window). */
    snapshot: (id: string): Promise<TerminalSnapshot> => TerminalAPI.Snapshot(id),
    /** Where the panel is shown: in the main window (`docked`) or in the window of its own (`detached`). */
    state: (): Promise<{ mode: string }> => TerminalAPI.State(),
    undock: (): Promise<void> => TerminalAPI.Undock(),
    dock: (): Promise<void> => TerminalAPI.Dock(),
  },
  /**
   * Live presence on shared vaults (ADR-0065, capability `presence`): who else has a file open and where their
   * pointer is. The core keeps a count per file (one Watch and one Unwatch per view) and throttles `move`; the
   * events are `Events.presenceMembers`, `presenceMove` and `presenceCleared`. Only presence/ talks to it.
   */
  presence: {
    /** Starts watching a file; when it cannot yet (`reason`), ask again once it is synced or the sync state changes. */
    watch: (vaultId: string, path: string): Promise<PresenceWatching> =>
      PresenceAPI.Watch(vaultId, path),
    unwatch: (vaultId: string, path: string): Promise<void> => PresenceAPI.Unwatch(vaultId, path),
    /** Where the pointer is, in the document. Latest wins. */
    move: (vaultId: string, path: string, pos: PresencePos): Promise<void> =>
      PresenceAPI.Move(vaultId, path, {
        kind: pos.kind,
        line: pos.kind === 'text' ? pos.line : 0,
        col: pos.kind === 'text' ? pos.col : 0,
        x: pos.kind === 'scene' ? pos.x : 0,
        y: pos.kind === 'scene' ? pos.y : 0,
      }),
  },
  /**
   * Subscribes to a backend event (`Events.<key>`; names and payload types are generated from the Go
   * registry, app/events.gen.ts); returns the unsubscribe function.
   */
  on<N extends EventName>(name: N, handler: (payload: EventPayload<N>) => void): () => void {
    return EventsOn(name, handler as (...data: unknown[]) => void);
  },
};

/** Backend errors are plain messages prefixed with a stable code ("conflict: …"). */
export function errorCode(err: unknown): string {
  const msg = err instanceof Error ? err.message : String(err);
  const i = msg.indexOf(':');
  return i > 0 ? msg.slice(0, i) : msg;
}
