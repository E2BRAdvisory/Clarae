// The deck tabs, for the palette commands (deck:slide-add, deck:present, deck:arrange-group...), beside
// the generic controller of office/controller.ts (undo, redo, find, clipboard): each view registers what a
// command may do while it is mounted, and a command reaches the one whose file is the active tab of
// the active pane (so a deck in a background tab or pane is never touched by mistake).
import { useAppStore } from '../state/store';
import { activeTab } from '../workspace/layout';

/** The actions of the deck commands; the command of an action is "deck:<id>". */
export const DECK_ACTIONS = [
  // text
  'bold',
  'italic',
  'underline',
  'strike',
  'size-up',
  'size-down',
  'align-left',
  'align-center',
  'align-right',
  'align-justify',
  'bullets',
  'numbering',
  'indent-more',
  'indent-less',
  'clear-format',
  // shapes and arrangement
  'arrange-align-left',
  'arrange-align-center',
  'arrange-align-right',
  'arrange-align-top',
  'arrange-align-middle',
  'arrange-align-bottom',
  'arrange-distribute-h',
  'arrange-distribute-v',
  'arrange-front',
  'arrange-forward',
  'arrange-backward',
  'arrange-back',
  'arrange-group',
  'arrange-ungroup',
  'arrange-flip-h',
  'arrange-flip-v',
  'insert-textbox',
  'insert-table',
  'picture-change',
  'format-pane',
  'selection-pane',
  'picture-crop',
  // video and sound (ADR-0086)
  'insert-video',
  'insert-audio',
  'media-options',
  // charts (ADR-0081)
  'insert-chart',
  'chart-options',
  // the schema view: master and layouts (ADR-0087)
  'master-view',
  'master-close',
  'layout-add',
  'layout-duplicate',
  'layout-rename',
  'layout-delete',
  'layout-move-up',
  'layout-move-down',
  'placeholder-add',
  'master-text-styles',
  // comments and design
  'comment-new',
  'comments-pane',
  'design-pane',
  // slides
  'slide-hide',
  'slide-layout',
  'slide-reset',
  'slide-background',
  'view-sorter',
  'view-normal',
  // tables
  'table-merge',
  'table-split',
  'table-row-add',
  'table-column-add',
  'table-row-delete',
  'table-column-delete',
] as const;

export type DeckAction = (typeof DECK_ACTIONS)[number];

/** Actions that change nothing in the file (a pane, a view): allowed in a read-only presentation. */
export const DECK_VIEW_ACTIONS: ReadonlySet<DeckAction> = new Set<DeckAction>([
  'format-pane',
  'selection-pane',
  'comments-pane',
  'design-pane',
  'view-sorter',
  'view-normal',
  'media-options',
  'chart-options',
  'master-view',
  'master-close',
  'master-text-styles',
]);

/** The actions that only make sense while the schema view is open (they work on its master and layouts). */
export const DECK_MASTER_ACTIONS: ReadonlySet<DeckAction> = new Set<DeckAction>([
  'master-close',
  'layout-add',
  'layout-duplicate',
  'layout-rename',
  'layout-delete',
  'layout-move-up',
  'layout-move-down',
  'placeholder-add',
  'master-text-styles',
]);

export interface DeckController {
  /** The vault path of the file this view shows. */
  path: string;
  readOnly(): boolean;
  addSlide(): void;
  duplicateSlide(): void;
  deleteSlide(): void;
  present(fromStart: boolean): void;
  /** Whether the action applies now (the selection, the view). */
  can(action: DeckAction): boolean;
  run(action: DeckAction): void;
}

const views: DeckController[] = [];

/** Makes `c` available to the commands; returns the way to take it away. */
export function registerDeck(c: DeckController): () => void {
  views.push(c);
  return () => {
    const i = views.indexOf(c);
    if (i >= 0) views.splice(i, 1);
  };
}

/** The view of the active tab, when that tab is a deck. */
export function activeDeck(): DeckController | undefined {
  const path = activeTab(useAppStore.getState().layout)?.path;
  if (path === undefined) return undefined;
  for (let i = views.length - 1; i >= 0; i--) if (views[i]!.path === path) return views[i];
  return undefined;
}
