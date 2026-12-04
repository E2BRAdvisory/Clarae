// The deck tabs, for the palette commands (deck:undo, deck:present...): each view registers what a
// command may do while it is mounted, and a command reaches the one whose file is the active tab of
// the active pane (so a deck in a background tab or pane is never touched by mistake).
import { useAppStore } from '../state/store';
import { activeTab } from '../workspace/layout';

export interface DeckController {
  /** The vault path of the file this view shows. */
  path: string;
  readOnly(): boolean;
  canUndo(): boolean;
  canRedo(): boolean;
  undo(): void;
  redo(): void;
  addSlide(): void;
  duplicateSlide(): void;
  deleteSlide(): void;
  present(fromStart: boolean): void;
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
