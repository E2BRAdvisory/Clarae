// What the registry's drawing commands (cad/commands.ts) reach: the drawing in the active tab. The view
// registers it while it is mounted, and a command acts on the one whose file is the active tab of the
// active pane, never on one in the background (the same idea as office/controller.ts and sheet/controller.ts).
import { useAppStore } from '../state/store';
import { activeTab } from '../workspace/layout';
import type { ToolName } from './tools';

/** What a command can ask of the view besides starting a tool. */
export type CadViewAction =
  | 'zoom-extents'
  | 'zoom-previous'
  | 'zoom-window'
  | 'edit-text'
  | 'repeat'
  | 'blocks'
  | 'draworder-front'
  | 'draworder-back'
  // the layouts and the plot (ADR-0084)
  | 'plot'
  | 'layout-new'
  | 'layout-rename'
  | 'layout-copy'
  | 'layout-delete'
  | 'viewport-scale'
  | 'viewport-freeze'
  // the constraints (ADR-0085)
  | 'constraints-show'
  | 'constraint-delete';

export interface CadController {
  /** The vault path of the file this view shows. */
  path: string;
  readOnly(): boolean;
  /** Whether the tool can start now (the drawing is editable, or the tool only measures or zooms). */
  canTool(tool: ToolName): boolean;
  canAction(action: CadViewAction): boolean;
  startTool(tool: ToolName): void;
  run(action: CadViewAction): void;
}

const views: CadController[] = [];

/** Makes `c` available to the commands; returns the way to take it away. */
export function registerCad(c: CadController): () => void {
  views.push(c);
  return () => {
    const i = views.indexOf(c);
    if (i >= 0) views.splice(i, 1);
  };
}

/** The drawing of the active tab, when that tab is a technical drawing. */
export function activeCad(): CadController | null {
  const path = activeTab(useAppStore.getState().layout)?.path;
  if (path === undefined) return null;
  for (let i = views.length - 1; i >= 0; i--) if (views[i]!.path === path) return views[i]!;
  return null;
}

/** The tools that change nothing in the drawing: they run in a read-only one. */
export const READ_ONLY_TOOLS: ReadonlySet<ToolName> = new Set<ToolName>([
  'zoom',
  'dist',
  'area',
  'list',
  'id',
  // the window of a plot is drawn on the model, which a read-only drawing can still plot
  'plotwindow',
]);
