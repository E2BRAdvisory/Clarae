import { useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, type Entry } from '../app/api';
import { downloadVaultFile, openExternally, openWithDefaultApp, opensInApp } from '../app/openFile';
import { can } from '../platform';
import { featureOn, useManaged } from '../state/managed';
import { useSharing } from '../state/sharing';
import { infoOf, useSync } from '../state/sync';
import { useRecovery } from '../recovery/store';
import { newCanvas } from '../canvas/commands';
import { newBase, newKanban } from '../bases/commands';
import { newPresentation } from '../marp/commands';
import { newDrawing } from '../drawing/commands';
import { newApplication } from '../webapp/commands';
import { newOffice } from '../office/commands';
import type { OfficeKind } from '../office/types';
import { createFolder, createNote, deleteEntry, promptRename, renameEntry } from '../app/actions';
import { selectActivePath, useAppStore, type FileSort } from '../state/store';
import { useTree } from '../state/queries';
import { bookmarkMenuItems } from '../bookmarks/actions';
import { useSettings } from '../state/settings';
import { ContextMenu, type MenuItem } from '../ui/ContextMenu';
import { dialog } from '../ui/dialogs';
import { useExpanded } from './expanded';
import { hiddenByRules, parseRules } from './hiddenRules';
import { PathIcon } from '../icons/CustomIcon';
import { useIconPicker, useIcons } from '../icons/store';
import { dirOfRow, edgeScrollSpeed, movedPath, resolveDrop, type DropResult } from './dropTarget';
import {
  classify,
  displayName,
  displayPath,
  KIND_ICON,
  useGatedKindsKey,
  openTarget,
  splitName,
} from '../embeds/media';
import { Icon, type IconName } from '../shell/icons';
import { DRAG_PATH } from '../util/dragTypes';
import { CollaboratorAvatars } from '../presence/CollaboratorAvatars';

interface TreeNode {
  entry: Entry;
  children: TreeNode[];
}

export type { FileSort };

const extOf = (e: Entry): string => (e.isDir ? '' : splitName(e.name).ext);

export function buildTree(entries: Entry[], sort: FileSort = 'name'): TreeNode[] {
  const byPath = new Map<string, TreeNode>();
  const roots: TreeNode[] = [];
  for (const entry of entries) {
    const node: TreeNode = { entry, children: [] };
    byPath.set(entry.path, node);
    const i = entry.path.lastIndexOf('/');
    const parent = i >= 0 ? byPath.get(entry.path.slice(0, i)) : undefined;
    (parent ? parent.children : roots).push(node);
  }
  const time = (e: Entry): number => new Date(e.mtime as string).getTime() || 0;
  const cmp = (a: TreeNode, b: TreeNode): number => {
    if (a.entry.isDir !== b.entry.isDir) return a.entry.isDir ? -1 : 1;
    // By the name the row shows; the extension only tells apart files that look alike ("Plan" the note
    // and "Plan" the canvas), so they stay together in a stable order.
    const collate = (x: string, y: string): number =>
      x.localeCompare(y, undefined, { sensitivity: 'base', numeric: true });
    const byName =
      collate(display(a.entry), display(b.entry)) || collate(extOf(a.entry), extOf(b.entry));
    if (sort === 'name-desc') return -byName;
    if (sort === 'modified' || sort === 'created') return time(b.entry) - time(a.entry) || byName;
    return byName;
  };
  const sortNodes = (nodes: TreeNode[]): void => {
    nodes.sort(cmp);
    nodes.forEach((n) => sortNodes(n.children));
  };
  sortNodes(roots);
  return roots;
}

/** Fixed row height of the tree (px): rows are windowed, so every row must have the same height. */
export const ROW_HEIGHT = 24;
const OVERSCAN = 12;
/** Viewport height assumed until the container is measured (and where layout does not exist, as in jsdom). */
const FALLBACK_VIEWPORT = 800;

export interface FlatRow {
  node: TreeNode;
  depth: number;
  /** Path of the containing folder, null at the top level (keyboard navigation goes there with ←). */
  parent: string | null;
  /** A folder whose children are listed right below it. */
  open: boolean;
}

/** The visible rows in display order; only the folders in `open` show their content. */
export function flattenTree(nodes: TreeNode[], open: ReadonlySet<string>): FlatRow[] {
  const out: FlatRow[] = [];
  const walk = (list: TreeNode[], depth: number, parent: string | null): void => {
    for (const node of list) {
      const isOpen = node.entry.isDir && open.has(node.entry.path);
      out.push({ node, depth, parent, open: isOpen });
      if (isOpen) walk(node.children, depth + 1, node.entry.path);
    }
  };
  walk(nodes, 0, null);
  return out;
}

/** The icon of a file in the tree: its kind, or a paper clip for a file the app does not show. */
export const fileIcon = (path: string): IconName =>
  openTarget(path) === 'external' ? 'attach' : KIND_ICON[classify(path)];

/** Dot-files and dot-folders (.clarae, .trash, .git) are not shown in the explorer. */
export const isHidden = (path: string): boolean => path.split('/').some((s) => s.startsWith('.'));

const parentDir = (path: string | null): string =>
  path && path.includes('/') ? path.slice(0, path.lastIndexOf('/')) : '';
/**
 * A row's text: a folder's name, a file that opens in a tab of the application (note, drawing, canvas,
 * base, application, image, PDF, audio, video) without its extension, any other file with it.
 */
export const display = (e: Entry): string => (e.isDir ? e.name : displayName(e.name));

/** How long the pointer rests on a closed folder, while dragging, before the folder opens (ms). */
const AUTO_EXPAND_MS = 700;

/** A compact drag image: the name of what is dragged (the default is a screenshot of the whole row). */
function setDragGhost(e: React.DragEvent, label: string): void {
  if (typeof e.dataTransfer.setDragImage !== 'function') return;
  const ghost = document.createElement('div');
  ghost.className = 'tree-drag-ghost';
  ghost.textContent = label;
  document.body.appendChild(ghost);
  e.dataTransfer.setDragImage(ghost, -10, -10);
  setTimeout(() => ghost.remove(), 0);
}

async function guard(p: Promise<unknown>): Promise<void> {
  try {
    await p;
  } catch (e) {
    await dialog.error(e);
  }
}

export function FileExplorer({ vaultId }: { vaultId: string }) {
  const { t } = useTranslation();
  const { data: entries = [] } = useTree(vaultId);
  const activePath = useAppStore(selectActivePath);
  const openNote = useAppStore((s) => s.openNote);
  const expanded = useExpanded((s) => s.open);
  const toggle = (path: string): void => useExpanded.getState().toggle(path);
  // The folder chosen by a click is where "New kanban" goes (app/targetFolder.ts), while the
  // active file is the one of that click; it is shown selected meanwhile.
  const explorerFocus = useAppStore((s) => s.explorerFocus);
  const chosenDir =
    explorerFocus?.isDir && explorerFocus.activePath === activePath ? explorerFocus.path : null;
  const choose = (entry: Entry): void =>
    useAppStore.getState().setExplorerFocus({
      path: entry.path,
      isDir: entry.isDir,
      activePath: selectActivePath(useAppStore.getState()),
    });
  const sort = useAppStore((s) => s.explorer.sort);
  const showHidden = useAppStore((s) => s.explorer.showHidden);
  const setExplorer = useAppStore((s) => s.setExplorer);
  const hiddenFolders = useSettings((s) => s.editor.hiddenFolders);
  const icons = useIcons((s) => s.map);
  const hideRules = useMemo(() => parseRules(hiddenFolders).rules, [hiddenFolders]);
  const scroller = useRef<HTMLDivElement>(null);
  const [scrollTop, setScrollTop] = useState(0);
  const [viewport, setViewport] = useState(FALLBACK_VIEWPORT);
  const [focusPath, setFocusPath] = useState<string | null>(null);
  const [menu, setMenu] = useState<{ x: number; y: number; items: MenuItem[] } | null>(null);
  // The drag in progress over the tree: where it would land, and where the pointer is (for the hint).
  const [drop, setDrop] = useState<{
    result: DropResult;
    x: number;
    y: number;
    /** The name of what is dragged, when it comes from this tree. */
    name: string;
  } | null>(null);
  /** The path being moved, while the core renames it. */
  const [pending, setPending] = useState<string | null>(null);
  /** The path dragged from this tree (the browser reveals a drag's data only on drop). */
  const dragFrom = useRef<string | null>(null);
  /** A closed folder the pointer rests on, opened after a moment. */
  const hoverOpen = useRef<{ path: string; timer: ReturnType<typeof setTimeout> } | null>(null);
  const scrollSpeed = useRef(0);
  const scrollFrame = useRef<number | null>(null);
  const info = useSync((st) => infoOf(st, vaultId));
  const sharingOn = useManaged((m) => featureOn(m.features, 'sharing'));
  const readOnly = info.readOnly;
  const drawingsOn = useManaged((m) => featureOn(m.features, 'drawings'));
  const canvasOn = useManaged((m) => featureOn(m.features, 'canvas'));
  const presentationsOn = useManaged((m) => featureOn(m.features, 'presentations'));
  // The same condition as the command `app:new` (canEditWebapps): the flag, and a vault that may be written
  // (the menus below are only built for a vault that may be written).
  const webappsOn = useManaged((m) => featureOn(m.features, 'web_viewer'));
  // The office documents (ADR-0074) are offered only with their reserved flags on.
  const sheetsOn = useManaged((m) => featureOn(m.features, 'sheets'));
  const documentsOn = useManaged((m) => featureOn(m.features, 'documents'));
  const decksOn = useManaged((m) => featureOn(m.features, 'decks'));
  const cadOn = useManaged((m) => featureOn(m.features, 'cad'));
  const officeKinds = (
    [
      [sheetsOn, 'sheet'],
      [documentsOn, 'textdoc'],
      [decksOn, 'deck'],
      [cadOn, 'cad'],
    ] as const
  )
    .filter(([on]) => on)
    .map(([, kind]) => kind);
  // Names and icons of spreadsheets, documents, decks and drawings depend on their flags (ADR-0074).
  const gatedKinds = useGatedKindsKey();
  const canShare = sharingOn && info.linked && info.kind === 'shared' && !info.mount;
  // Folders hidden by the rules: left out, or (with the eye button on) shown dimmed.
  const ruleHidden = useMemo(() => {
    const out = new Set<string>();
    for (const e of entries) if (hiddenByRules(e.path, e.isDir, hideRules)) out.add(e.path);
    return out;
  }, [entries, hideRules]);
  const hiddenCount = useMemo(
    () =>
      entries.filter(
        (e) =>
          e.isDir &&
          ruleHidden.has(e.path) &&
          !ruleHidden.has(parentDir(e.path)) &&
          !isHidden(e.path),
      ).length,
    [entries, ruleHidden],
  );
  const tree = useMemo(() => {
    // Names (and so the order by name) change with the flags of the gated kinds.
    void gatedKinds;
    return buildTree(
      entries.filter((e) => !isHidden(e.path) && (showHidden || !ruleHidden.has(e.path))),
      sort,
    );
  }, [entries, sort, showHidden, ruleHidden, gatedKinds]);

  // Only the rows in (or near) the viewport are mounted: with tens of thousands of notes the
  // full tree was 50,000 DOM nodes and seconds of render and toggle time.
  const rows = useMemo(() => flattenTree(tree, expanded), [tree, expanded]);

  useEffect(() => {
    const el = scroller.current;
    if (!el) return;
    const measure = (): void => setViewport(el.clientHeight || FALLBACK_VIEWPORT);
    measure();
    if (typeof ResizeObserver === 'undefined') return;
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  // The folder a new file goes to when nothing was asked for: the one of the open file.
  const dirForNew = (entry?: Entry): string =>
    entry ? (entry.isDir ? entry.path : parentDir(entry.path)) : parentDir(activePath);

  const newNote = async (dir: string) => {
    await guard(createNote({ dir }));
  };
  const newDrawingIn = async (dir: string) => {
    await guard(newDrawing({ dir }));
  };
  const newCanvasIn = async (dir: string) => {
    await guard(newCanvas({ dir }));
  };
  const newPresentationIn = async (dir: string) => {
    await guard(newPresentation({ dir }));
  };
  const newOfficeIn = async (kind: OfficeKind, dir: string) => {
    await guard(newOffice(kind, { dir }));
  };
  const newApplicationIn = async (dir: string) => {
    await guard(newApplication({ dir }));
  };
  const newKanbanIn = async (dir: string) => {
    await guard(newKanban({ dir }));
  };
  const newBaseIn = async (dir: string) => {
    await guard(newBase({ dir }));
  };
  const newFolder = async (dir: string) => {
    const name = await dialog.prompt(t('sidebar.promptFolderName'));
    if (name) await guard(createFolder((dir ? dir + '/' : '') + name));
  };
  const rename = async (entry: Entry) => {
    await guard(promptRename(entry));
  };
  const trash = async (entry: Entry) => {
    if (
      useSettings.getState().editor.confirmDelete &&
      !(await dialog.confirm(
        t('sidebar.trash'),
        entry.isDir ? entry.path : displayPath(entry.path),
        true,
      ))
    )
      return;
    await guard(deleteEntry(entry.path));
  };
  // Every path of the vault, the hidden ones too: a move never lands on a name already taken.
  const existing = useMemo(() => new Set(entries.map((e) => e.path)), [entries]);
  const move = async (from: string, intoDir: string) => {
    if (!resolveDrop(from, intoDir, existing, readOnly).ok) return;
    // Not optimistic: the tree changes when the core has renamed, so a failure leaves nothing to undo.
    setPending(from);
    try {
      await guard(
        renameEntry(from, movedPath(from, intoDir), ({ notes, links }) =>
          dialog.confirm(t('sidebar.rename'), t('sidebar.confirmLinkUpdate', { links, notes })),
        ),
      );
    } finally {
      setPending(null);
    }
  };

  const clearHoverOpen = (): void => {
    if (hoverOpen.current) clearTimeout(hoverOpen.current.timer);
    hoverOpen.current = null;
  };
  const stopScroll = (): void => {
    scrollSpeed.current = 0;
    if (scrollFrame.current !== null) cancelAnimationFrame(scrollFrame.current);
    scrollFrame.current = null;
  };
  const runScroll = (): void => {
    const el = scroller.current;
    if (!el || scrollSpeed.current === 0) {
      scrollFrame.current = null;
      return;
    }
    el.scrollTop += scrollSpeed.current;
    scrollFrame.current = requestAnimationFrame(runScroll);
  };
  const endDrag = (): void => {
    setDrop(null);
    clearHoverOpen();
    stopScroll();
  };
  useEffect(
    () => () => {
      if (hoverOpen.current) clearTimeout(hoverOpen.current.timer);
      if (scrollFrame.current !== null) cancelAnimationFrame(scrollFrame.current);
    },
    [],
  );
  /** Shows where a drag over the tree would land; only a valid destination accepts the drop. */
  const showDrop = (dir: string, e: React.DragEvent): DropResult => {
    const result = resolveDrop(dragFrom.current, dir, existing, readOnly);
    if (result.ok) e.preventDefault();
    e.dataTransfer.dropEffect = result.ok ? 'move' : 'none';
    const { clientX: x, clientY: y } = e;
    const dragged = entries.find((it) => it.path === dragFrom.current);
    const name = dragged ? display(dragged) : '';
    setDrop((d) =>
      d &&
      d.result.dir === result.dir &&
      d.result.reason === result.reason &&
      Math.abs(d.x - x) < 3 &&
      Math.abs(d.y - y) < 3
        ? d
        : { result, x, y, name },
    );
    return result;
  };
  const dropHint = (r: DropResult, name: string): string => {
    switch (r.reason) {
      case 'self':
        return t('sidebar.dropSelf');
      case 'descendant':
        return t('sidebar.dropDescendant');
      case 'same-parent':
        return t('sidebar.dropSameFolder');
      case 'exists':
        return t('sidebar.dropExists', { name });
      case 'read-only':
        return t('sidebar.dropReadOnly');
      default:
        return r.dir ? t('sidebar.dropInto', { dir: r.dir }) : t('sidebar.dropIntoRoot');
    }
  };

  const recoveryItem = (entry: Entry): MenuItem => ({
    label: t('commands.recovery_open'),
    onSelect: () => useRecovery.getState().openNote(entry.path),
  });
  // A file the app shows opens in a tab (or to the right); any other file opens outside it
  // (ADR-0047). On the desktop every file can also be opened with the system's default application
  // (the app's own types included) and shown in the file manager.
  const openItems = (entry: Entry, toTheRight: boolean): MenuItem[] => [
    ...(opensInApp(entry.path)
      ? [
          {
            label: t('sidebar.openNewTab'),
            onSelect: () => openNote(entry.path, { newTab: true }),
          },
          ...(toTheRight
            ? [
                {
                  label: t('sidebar.openRight'),
                  onSelect: () => openNote(entry.path, { split: 'row' }),
                },
              ]
            : []),
          can('openWithSystemApp')
            ? {
                label: t('openFile.openWithApp'),
                onSelect: () => void openWithDefaultApp(entry.path),
              }
            : {
                label: t('openFile.download'),
                onSelect: () => void downloadVaultFile(entry.path),
              },
        ]
      : [
          can('openWithSystemApp')
            ? {
                label: t('openFile.openWithApp'),
                onSelect: () => void openExternally(entry.path),
              }
            : {
                label: t('openFile.download'),
                onSelect: () => void downloadVaultFile(entry.path),
              },
        ]),
    ...(can('openWithSystemApp')
      ? [
          {
            label: t('openFile.reveal'),
            onSelect: () => void guard(api.vault.revealInFolder(vaultId, entry.path)),
          },
        ]
      : []),
  ];
  const contextFor = (entry: Entry): MenuItem[] =>
    readOnly
      ? [
          ...(!entry.isDir ? [...openItems(entry, false), recoveryItem(entry)] : []),
          {
            label: t('sidebar.copyPath'),
            onSelect: () => void navigator.clipboard?.writeText(entry.path),
          },
        ]
      : [
          ...(!entry.isDir ? [...openItems(entry, true), recoveryItem(entry)] : []),
          {
            label: t('sidebar.newNote'),
            onSelect: () => void newNote(dirForNew(entry)),
            separator: !entry.isDir,
          },
          ...(drawingsOn
            ? [
                {
                  label: t('sidebar.newDrawing'),
                  onSelect: () => void newDrawingIn(dirForNew(entry)),
                },
              ]
            : []),
          ...(canvasOn
            ? [
                {
                  label: t('sidebar.newCanvas'),
                  onSelect: () => void newCanvasIn(dirForNew(entry)),
                },
              ]
            : []),
          ...(presentationsOn
            ? [
                {
                  label: t('sidebar.newPresentation'),
                  onSelect: () => void newPresentationIn(dirForNew(entry)),
                },
              ]
            : []),
          ...officeKinds.map((kind) => ({
            label: t(`commands.${kind}_new`),
            onSelect: () => void newOfficeIn(kind, dirForNew(entry)),
          })),
          ...(webappsOn
            ? [
                {
                  label: t('commands.app_new'),
                  onSelect: () => void newApplicationIn(dirForNew(entry)),
                },
              ]
            : []),
          { label: t('bases.new'), onSelect: () => void newBaseIn(dirForNew(entry)) },
          { label: t('bases.kanban.new'), onSelect: () => void newKanbanIn(dirForNew(entry)) },
          { label: t('sidebar.newFolder'), onSelect: () => void newFolder(dirForNew(entry)) },
          ...(canShare
            ? [
                {
                  label: t('sharing.menuShare'),
                  onSelect: () =>
                    useSharing.getState().openShare({ path: entry.path, isDir: entry.isDir }),
                  separator: true,
                },
              ]
            : []),
          { label: t('sidebar.rename'), onSelect: () => void rename(entry), separator: !canShare },
          {
            label: t('icons.change'),
            onSelect: () => useIconPicker.getState().open(entry.path),
          },
          ...(Object.hasOwn(icons, entry.path)
            ? [
                {
                  label: t('icons.remove'),
                  onSelect: () => void useIcons.getState().set(entry.path, null),
                },
              ]
            : []),
          {
            label: t('sidebar.copyPath'),
            onSelect: () => void navigator.clipboard?.writeText(entry.path),
          },
          ...bookmarkMenuItems(entry.path, entry.isDir),
          {
            label: t('sidebar.trash'),
            onSelect: () => void trash(entry),
            danger: true,
            separator: true,
          },
        ];

  // The one row that is in the tab order (roving tabindex): the focused one, else the active note.
  const tabbable =
    rows.find((r) => r.node.entry.path === focusPath)?.node.entry.path ??
    rows.find((r) => r.node.entry.path === activePath)?.node.entry.path ??
    rows[0]?.node.entry.path;
  const focusRow = (path: string) => {
    const i = rows.findIndex((r) => r.node.entry.path === path);
    if (i < 0) return;
    setFocusPath(path);
    // The row may be outside the mounted window: scroll it in before focusing it.
    const el = scroller.current;
    if (el) {
      const top = i * ROW_HEIGHT;
      let next = el.scrollTop;
      if (top < next) next = top;
      else if (top + ROW_HEIGHT > next + viewport) next = top + ROW_HEIGHT - viewport;
      if (next !== el.scrollTop) {
        el.scrollTop = next;
        setScrollTop(next);
      }
    }
    requestAnimationFrame(() => {
      const items = [
        ...(scroller.current?.querySelectorAll<HTMLElement>('[role="treeitem"]') ?? []),
      ];
      items.find((x) => x.dataset['path'] === path)?.focus();
    });
  };
  // WAI-ARIA tree: arrows move/expand/collapse, Enter opens, F2 renames, Delete trashes,
  // the context-menu key (or Shift+F10) opens the same menu as a right click.
  const onTreeKey = (e: React.KeyboardEvent<HTMLElement>, entry: Entry) => {
    const i = rows.findIndex((r) => r.node.entry.path === entry.path);
    const row = rows[i];
    if (!row) return;
    const go = (to: number) => {
      const target = rows[Math.max(0, Math.min(rows.length - 1, to))];
      if (target) focusRow(target.node.entry.path);
    };
    switch (true) {
      case e.key === 'ArrowDown':
        go(i + 1);
        break;
      case e.key === 'ArrowUp':
        go(i - 1);
        break;
      case e.key === 'Home':
        go(0);
        break;
      case e.key === 'End':
        go(rows.length - 1);
        break;
      case e.key === 'ArrowRight':
        if (entry.isDir && !row.open) toggle(entry.path);
        else if (entry.isDir) go(i + 1);
        break;
      case e.key === 'ArrowLeft':
        if (entry.isDir && row.open) toggle(entry.path);
        else if (row.parent !== null) focusRow(row.parent);
        break;
      case e.key === 'Enter' || e.key === ' ':
        choose(entry);
        if (entry.isDir) toggle(entry.path);
        else openNote(entry.path, { newTab: e.metaKey || e.ctrlKey });
        break;
      case e.key === 'F2' && !readOnly:
        void rename(entry);
        break;
      case e.key === 'Delete' && !readOnly:
        void trash(entry);
        break;
      case e.key === 'ContextMenu' || (e.key === 'F10' && e.shiftKey): {
        const r = e.currentTarget.getBoundingClientRect();
        setMenu({ x: r.left + 24, y: r.bottom, items: contextFor(entry) });
        break;
      }
      default:
        return;
    }
    e.preventDefault();
    e.stopPropagation();
  };

  // The destination folder of the drag is marked, and its visible content banded; a refused one too.
  const dropClass = (path: string): string => {
    if (!drop) return '';
    const { dir, ok, reason } = drop.result;
    if (!ok) return path === dir && reason !== 'same-parent' && dir !== '' ? 'drop-invalid' : '';
    if (path === dir) return 'drop';
    return dir !== '' && path.startsWith(dir + '/') ? 'drop-band' : '';
  };

  const first = Math.max(0, Math.floor(scrollTop / ROW_HEIGHT) - OVERSCAN);
  const last = Math.min(rows.length, Math.ceil((scrollTop + viewport) / ROW_HEIGHT) + OVERSCAN);
  const renderRows = () =>
    rows.slice(first, last).map(({ node, depth, open }) => {
      const { entry } = node;
      return (
        <div
          key={entry.path}
          role="treeitem"
          aria-level={depth + 1}
          aria-expanded={entry.isDir ? open : undefined}
          aria-selected={activePath === entry.path}
          data-path={entry.path}
          tabIndex={tabbable === entry.path ? 0 : -1}
          onFocus={() => setFocusPath(entry.path)}
          onKeyDown={(e) => onTreeKey(e, entry)}
          className={[
            'node',
            entry.isDir ? 'folder' : 'file',
            activePath === entry.path ? 'active' : '',
            chosenDir === entry.path ? 'selected' : '',
            dropClass(entry.path),
            ruleHidden.has(entry.path) ? 'rule-hidden' : '',
            pending === entry.path ? 'pending' : '',
          ]
            .filter(Boolean)
            .join(' ')}
          style={{ paddingLeft: 8 + depth * 14, height: ROW_HEIGHT, boxSizing: 'border-box' }}
          draggable={!readOnly}
          onDragStart={(e) => {
            dragFrom.current = entry.path;
            e.dataTransfer.setData(DRAG_PATH, entry.path);
            // copy too: a drawing takes a dragged file as an embed (DrawingEditor).
            e.dataTransfer.effectAllowed = 'copyMove';
            setDragGhost(e, display(entry));
          }}
          onDragEnd={() => {
            dragFrom.current = null;
            endDrag();
          }}
          onDragOver={(e) => {
            if (!e.dataTransfer.types.includes(DRAG_PATH)) return;
            // The row decides: the tree below must not turn it into a drop on the root.
            e.stopPropagation();
            const result = showDrop(dirOfRow(entry), e);
            if (entry.isDir && !open && result.ok) {
              if (hoverOpen.current?.path !== entry.path) {
                clearHoverOpen();
                const path = entry.path;
                hoverOpen.current = {
                  path,
                  timer: setTimeout(() => {
                    hoverOpen.current = null;
                    if (!useExpanded.getState().open.has(path)) toggle(path);
                  }, AUTO_EXPAND_MS),
                };
              }
            } else if (hoverOpen.current?.path !== entry.path) clearHoverOpen();
          }}
          onDrop={(e) => {
            e.preventDefault();
            e.stopPropagation();
            const from = e.dataTransfer.getData(DRAG_PATH);
            dragFrom.current = null;
            endDrag();
            if (from) void move(from, dirOfRow(entry));
          }}
          onClick={(e) => {
            choose(entry);
            if (entry.isDir) toggle(entry.path);
            else openNote(entry.path, { newTab: e.metaKey || e.ctrlKey });
          }}
          onContextMenu={(e) => {
            e.preventDefault();
            e.stopPropagation();
            setMenu({ x: e.clientX, y: e.clientY, items: contextFor(entry) });
          }}
          title={entry.path}
        >
          <span className="caret" aria-hidden="true">
            <PathIcon
              path={entry.path}
              size={entry.isDir ? 18 : 16}
              fallback={
                <Icon
                  name={entry.isDir ? (open ? 'folderOpen' : 'folderClosed') : fileIcon(entry.path)}
                  {...(entry.isDir ? {} : { size: 16 })}
                />
              }
            />
          </span>
          <span className="name">{display(entry)}</span>
        </div>
      );
    });

  return (
    <>
      <div className="toolbar">
        <CollaboratorAvatars vaultId={vaultId} />
        <span className="spacer" />
        <button
          type="button"
          className="icon hidden-folders-toggle"
          aria-pressed={showHidden}
          disabled={hideRules.length === 0}
          aria-label={t(showHidden ? 'sidebar.hideHiddenFolders' : 'sidebar.showHiddenFolders')}
          title={
            hideRules.length === 0
              ? t('sidebar.noHiddenFolderRules')
              : t(showHidden ? 'sidebar.hideHiddenFolders' : 'sidebar.showHiddenFolders') +
                ' · ' +
                t('sidebar.hiddenFolderCount', { count: hiddenCount })
          }
          onClick={() => setExplorer({ showHidden: !showHidden })}
        >
          <Icon name={showHidden ? 'visible' : 'hidden'} size={16} />
        </button>
        <select
          aria-label={t('sidebar.sort')}
          value={sort}
          onChange={(e) => setExplorer({ sort: e.target.value as FileSort })}
        >
          <option value="name">{t('sidebar.sortName')}</option>
          <option value="name-desc">{t('sidebar.sortNameDesc')}</option>
          <option value="modified">{t('sidebar.sortModified')}</option>
        </select>
      </div>
      <div
        ref={scroller}
        role="tree"
        aria-label={t('sidebar.files')}
        className={`content tree ${drop?.result.ok && drop.result.dir === '' ? 'drop' : ''}`}
        onScroll={(e) => setScrollTop(e.currentTarget.scrollTop)}
        onContextMenu={(e) => {
          e.preventDefault();
          if (readOnly) return;
          setMenu({
            x: e.clientX,
            y: e.clientY,
            items: [
              { label: t('sidebar.newNote'), onSelect: () => void newNote('') },
              ...(drawingsOn
                ? [{ label: t('sidebar.newDrawing'), onSelect: () => void newDrawingIn('') }]
                : []),
              ...(canvasOn
                ? [{ label: t('sidebar.newCanvas'), onSelect: () => void newCanvasIn('') }]
                : []),
              ...(presentationsOn
                ? [
                    {
                      label: t('sidebar.newPresentation'),
                      onSelect: () => void newPresentationIn(''),
                    },
                  ]
                : []),
              ...officeKinds.map((kind) => ({
                label: t(`commands.${kind}_new`),
                onSelect: () => void newOfficeIn(kind, ''),
              })),
              ...(webappsOn
                ? [{ label: t('commands.app_new'), onSelect: () => void newApplicationIn('') }]
                : []),
              { label: t('bases.new'), onSelect: () => void newBaseIn('') },
              { label: t('bases.kanban.new'), onSelect: () => void newKanbanIn('') },
              { label: t('sidebar.newFolder'), onSelect: () => void newFolder('') },
            ],
          });
        }}
        onDragOverCapture={(e) => {
          // Auto-scroll near the edges, whatever row is under the pointer.
          if (!e.dataTransfer.types.includes(DRAG_PATH)) return;
          const r = e.currentTarget.getBoundingClientRect();
          scrollSpeed.current = r.height > 0 ? edgeScrollSpeed(e.clientY, r.top, r.bottom) : 0;
          if (scrollSpeed.current === 0) stopScroll();
          else if (scrollFrame.current === null)
            scrollFrame.current = requestAnimationFrame(runScroll);
        }}
        onDragOver={(e) => {
          if (!e.dataTransfer.types.includes(DRAG_PATH)) return;
          clearHoverOpen();
          showDrop('', e);
        }}
        onDragLeave={(e) => {
          // Moving between rows also leaves: only leaving the tree ends the feedback.
          if (e.relatedTarget instanceof Node && e.currentTarget.contains(e.relatedTarget)) return;
          endDrag();
        }}
        onDrop={(e) => {
          e.preventDefault();
          const from = e.dataTransfer.getData(DRAG_PATH);
          dragFrom.current = null;
          endDrag();
          if (from) void move(from, '');
        }}
      >
        <div style={{ height: rows.length * ROW_HEIGHT, position: 'relative' }}>
          <div style={{ position: 'absolute', top: first * ROW_HEIGHT, left: 0, right: 0 }}>
            {renderRows()}
          </div>
        </div>
      </div>
      {drop && (
        <div
          className={`tree-drop-hint${drop.result.ok ? '' : ' invalid'}`}
          style={{ left: drop.x + 14, top: drop.y + 14 }}
          aria-hidden="true"
        >
          {dropHint(drop.result, drop.name)}
        </div>
      )}
      <div className="sr-only" aria-live="polite">
        {drop ? dropHint(drop.result, drop.name) : ''}
      </div>
      {menu && (
        <ContextMenu x={menu.x} y={menu.y} items={menu.items} onClose={() => setMenu(null)} />
      )}
    </>
  );
}
