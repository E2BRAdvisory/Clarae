import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { commands, commandById } from '../commands/registry';
import { useManaged } from '../state/managed';
import { useAppStore } from '../state/store';
import { emptyLayout } from '../workspace/layout';
import { cadCommands, CAD_TOOLS, toolCommandId } from './commands';
import { registerCad, type CadController } from './controller';
import { COMMAND_NAMES, commandTable, completeCommand, parseCommand } from './commandParser';

const PATH = 'Plan.dxf';
let started: string[];
let ro = false;
const controller = (path = PATH): CadController => ({
  path,
  readOnly: () => ro,
  canTool: (n) => !ro || ['zoom', 'dist', 'area', 'list', 'id'].includes(n),
  canAction: () => true,
  startTool: (n) => void started.push(n),
  run: (a) => void started.push('action:' + a),
});

let off = (): void => undefined;
beforeEach(() => {
  started = [];
  ro = false;
  useManaged.setState({ features: {} });
  useAppStore.setState({ layout: emptyLayout() });
  useAppStore.getState().openNote(PATH);
});
afterEach(() => {
  off();
  vi.restoreAllMocks();
});

describe('cad commands', () => {
  it('has one command per tool of the command line, registered', () => {
    expect(CAD_TOOLS.length).toBe(commandTable().length);
    for (const t of CAD_TOOLS) expect(commandById.get(toolCommandId(t))).toBeDefined();
    for (const c of cadCommands) expect(commands).toContain(c);
  });
  it('every tool of the command line has an alias and a one-letter or short name', () => {
    for (const { names } of commandTable()) expect(names.length).toBeGreaterThan(0);
    for (const a of [
      'tr',
      'ex',
      'f',
      'cha',
      'mi',
      's',
      'br',
      'j',
      'x',
      'el',
      'po',
      'pol',
      'spl',
      'mt',
      'xl',
      'ray',
      'di',
      'aa',
      'li',
      'id',
    ])
      expect(parseCommand(a)?.kind).toBe('tool');
    expect(COMMAND_NAMES).toContain('polygon');
  });
  it('completes the names that start with what is typed', () => {
    expect(completeCommand('pol')).toEqual(['polygon', 'polyline']);
    expect(completeCommand('zz')).toEqual([]);
    expect(completeCommand('line two')).toEqual([]);
  });
  it('is enabled only for a drawing in the active tab, with the flag on', () => {
    const c = commandById.get('cad:trim')!;
    expect(c.enabled?.()).toBe(false);
    off = registerCad(controller());
    expect(c.enabled?.()).toBe(true);
    void c.run();
    expect(started).toEqual(['trim']);
    useManaged.setState({ features: { cad: false } });
    expect(c.enabled?.()).toBe(false);
  });
  it('leaves the editing tools off in a read-only drawing but keeps measuring and zooming', () => {
    off = registerCad(controller());
    ro = true;
    expect(commandById.get('cad:trim')!.enabled?.()).toBe(false);
    expect(commandById.get('cad:dist')!.enabled?.()).toBe(true);
    expect(commandById.get('cad:zoom')!.enabled?.()).toBe(true);
  });
  it('ignores a drawing that is not the active tab', () => {
    off = registerCad(controller('Other.dxf'));
    expect(commandById.get('cad:line')!.enabled?.()).toBe(false);
  });
  it('has the commands of the third wave, each in its feature of the parity registry', () => {
    const features: Record<string, string> = {
      'cad:hatch': 'cad.hatch',
      'cad:dimlinear': 'cad.dimension',
      'cad:dimaligned': 'cad.dimension',
      'cad:dimangular': 'cad.dimension',
      'cad:dimradius': 'cad.dimension',
      'cad:dimdiameter': 'cad.dimension',
      'cad:dimordinate': 'cad.dimension',
      'cad:block': 'cad.block',
      'cad:insert': 'cad.block',
      'cad:blocks': 'cad.block',
      'cad:arrayrect': 'cad.array',
      'cad:arraypolar': 'cad.array',
      'cad:draworder': 'cad.draworder',
      'cad:draworder-front': 'cad.draworder',
      'cad:draworder-back': 'cad.draworder',
      'cad:matchprop': 'cad.matchprop',
    };
    for (const [id, feature] of Object.entries(features))
      expect(commandById.get(id)?.feature).toBe(feature);
    // the palette has a key; the tools have their aliases of the command line, not keys
    expect(commandById.get('cad:blocks')!.defaults).toEqual(['Mod-Alt-b']);
    expect(commandById.get('cad:hatch')!.defaults).toEqual([]);
  });
  it('the palette of blocks and the draw order run view actions; the order needs a selection', () => {
    off = registerCad({ ...controller(), canAction: (a) => a === 'blocks' });
    expect(commandById.get('cad:blocks')!.enabled?.()).toBe(true);
    expect(commandById.get('cad:draworder-front')!.enabled?.()).toBe(false);
    off();
    off = registerCad(controller());
    void commandById.get('cad:blocks')!.run();
    void commandById.get('cad:draworder-front')!.run();
    void commandById.get('cad:draworder-back')!.run();
    expect(started).toEqual(['action:blocks', 'action:draworder-front', 'action:draworder-back']);
  });
  it('the zoom commands run the view actions', () => {
    off = registerCad(controller());
    void commandById.get('cad:zoom-previous')!.run();
    void commandById.get('cad:zoom-extents')!.run();
    expect(started).toEqual(['action:zoom-previous', 'action:zoom-extents']);
  });
});
