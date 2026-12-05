// The commands of the technical drawing editor (ADR-0078, M44) that act on the drawing tab in front: one
// per tool of the command line (cad:line, cad:trim, cad:dist...), generated from COMMANDS of
// commandParser.ts (the one source of the names), the zoom ones and the text editor. Spread into the
// registry (commands/registry.ts); titles are "commands.<id>" with ':' and '-' mapped to '_'.
//
// No tool has a default key: a single letter is the command line's alias (L, TR, F...) and typing starts
// the line while the drawing has the focus. The third wave (M45) adds HATCH (H, BH), the dimensions (DLI, DAL,
// DAN, DRA, DDI, DOR), BLOCK (B), INSERT (I), ARRAYRECT (AR), ARRAYPOLAR, DRAWORDER (DR) and MATCHPROP (MA), and
// the palette of blocks on Mod-Alt-b. The zoom ones take Mod-Alt-9 (previous) and Mod-Alt-0
// (extents); both are free in the registry. The keys the view handles itself while it has the focus:
// F3 (object snap), F7 (grid), F8 (ortho), F10 (polar), Tab (next snap candidate), Esc, Enter.
//
// The fourth wave adds the layouts and the plot (ADR-0084: cad:viewport-add is MVIEW, cad:layout-*, cad:viewport-scale and
// -freeze, cad:plot on Mod-Alt-p, free in the registry) and the constraints (ADR-0085: cad:constraint-<type>, one per
// type, and cad:constraints-show and cad:constraint-delete); the tools of the constraints take no key.
import type { Command } from '../commands/registry';
import { officeFlagOn } from '../office/flags';
import { textFieldHasFocus } from '../office/historyCommands';
import { commandTable } from './commandParser';
import { activeCad, type CadViewAction } from './controller';
import { isConstraintTool, CONSTRAINT_TOOLS } from './toolsConstraint';
import type { ToolName } from './tools';

type Feature =
  | 'cad.draw'
  | 'cad.modify'
  | 'cad.measure'
  | 'cad.view'
  | 'cad.hatch'
  | 'cad.dimension'
  | 'cad.block'
  | 'cad.array'
  | 'cad.draworder'
  | 'cad.matchprop'
  | 'cad.layouts'
  | 'cad.plot'
  | 'cad.constraints'
  | 'cad.dimconstraints';

const DRAW: readonly ToolName[] = [
  'line',
  'pline',
  'circle',
  'arc',
  'rect',
  'text',
  'ellipse',
  'point',
  'spline',
  'polygon',
  'mtext',
  'xline',
  'ray',
];
const MEASURE: readonly ToolName[] = ['dist', 'area', 'list', 'id'];

const DIMENSION: readonly ToolName[] = [
  'dimlinear',
  'dimaligned',
  'dimangular',
  'dimradius',
  'dimdiameter',
  'dimordinate',
];

/** The id of the command of a tool: the constraints are cad:constraint-<type>, MVIEW is cad:viewport-add. */
export function toolCommandId(tool: ToolName): string {
  if (isConstraintTool(tool)) return 'cad:constraint-' + CONSTRAINT_TOOLS[tool];
  if (tool === 'mview') return 'cad:viewport-add';
  return 'cad:' + tool;
}

const DIMENSIONAL_TOOLS: readonly ToolName[] = ['conDistance', 'conRadius', 'conAngle'];

const featureOf = (tool: ToolName): Feature => {
  if (tool === 'mview') return 'cad.layouts';
  if (isConstraintTool(tool))
    return DIMENSIONAL_TOOLS.includes(tool) ? 'cad.dimconstraints' : 'cad.constraints';
  if (DRAW.includes(tool)) return 'cad.draw';
  if (MEASURE.includes(tool)) return 'cad.measure';
  if (DIMENSION.includes(tool)) return 'cad.dimension';
  if (tool === 'hatch') return 'cad.hatch';
  if (tool === 'block' || tool === 'insert') return 'cad.block';
  if (tool === 'arrayrect' || tool === 'arraypolar') return 'cad.array';
  if (tool === 'draworder') return 'cad.draworder';
  if (tool === 'matchprop') return 'cad.matchprop';
  return tool === 'zoom' ? 'cad.view' : 'cad.modify';
};

const tool = (name: ToolName): Command => ({
  id: toolCommandId(name),
  group: 'editor',
  feature: featureOf(name),
  defaults: [],
  hotkeyBlocked: textFieldHasFocus,
  enabled: () => {
    const c = activeCad();
    return !!c && officeFlagOn('cad') && c.canTool(name);
  },
  run: () => activeCad()?.startTool(name),
});

const action = (
  id: string,
  a: CadViewAction,
  defaults: readonly string[],
  feature: Feature = 'cad.view',
): Command => ({
  id: 'cad:' + id,
  group: feature === 'cad.view' || feature === 'cad.plot' || id === 'blocks' ? 'view' : 'editor',
  feature,
  defaults,
  hotkeyBlocked: textFieldHasFocus,
  enabled: () => {
    const c = activeCad();
    return !!c && officeFlagOn('cad') && c.canAction(a);
  },
  run: () => activeCad()?.run(a),
});

/** The tools the registry offers, in the order of COMMANDS (the line's own table). */
export const CAD_TOOLS: readonly ToolName[] = commandTable().map((c) => c.tool);

export const cadCommands: Command[] = [
  ...CAD_TOOLS.map(tool),
  action('zoom-extents', 'zoom-extents', ['Mod-Alt-0']),
  action('zoom-previous', 'zoom-previous', ['Mod-Alt-9']),
  action('zoom-window', 'zoom-window', []),
  action('edit-text', 'edit-text', [], 'cad.modify'),
  action('repeat', 'repeat', [], 'cad.modify'),
  // the palette of blocks; Mod-Alt-b is free in the registry
  action('blocks', 'blocks', ['Mod-Alt-b'], 'cad.block'),
  action('draworder-front', 'draworder-front', [], 'cad.draworder'),
  action('draworder-back', 'draworder-back', [], 'cad.draworder'),
  // the layouts and the plot (ADR-0084): Mod-Alt-p is free in the registry
  action('plot', 'plot', ['Mod-Alt-p'], 'cad.plot'),
  action('layout-new', 'layout-new', [], 'cad.layouts'),
  action('layout-rename', 'layout-rename', [], 'cad.layouts'),
  action('layout-copy', 'layout-copy', [], 'cad.layouts'),
  action('layout-delete', 'layout-delete', [], 'cad.layouts'),
  action('viewport-scale', 'viewport-scale', [], 'cad.layouts'),
  action('viewport-freeze', 'viewport-freeze', [], 'cad.layouts'),
  // the constraints (ADR-0085): the tools are above, with the others
  action('constraints-show', 'constraints-show', [], 'cad.constraints'),
  action('constraint-delete', 'constraint-delete', [], 'cad.constraints'),
];
