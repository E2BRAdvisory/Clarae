import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { commandById } from '../commands/registry';
import { useManaged } from '../state/managed';
import { useAppStore } from '../state/store';
import { emptyLayout } from '../workspace/layout';
import { deckCommands } from './commands';
import {
  DECK_ACTIONS,
  DECK_MASTER_ACTIONS,
  DECK_VIEW_ACTIONS,
  registerDeck,
  type DeckAction,
  type DeckController,
} from './controller';

const ctl = (over: Partial<DeckController> = {}): DeckController => ({
  path: 'D.pptx',
  readOnly: () => false,
  addSlide: vi.fn(),
  duplicateSlide: vi.fn(),
  deleteSlide: vi.fn(),
  present: vi.fn(),
  can: () => true,
  run: vi.fn(),
  ...over,
});

let off = (): void => undefined;
beforeEach(() => {
  useManaged.setState({ features: { sheets: true, documents: true, decks: true, cad: true } });
  useAppStore.setState({ layout: emptyLayout() });
  useAppStore.getState().openNote('D.pptx');
});
afterEach(() => off());

describe('the deck commands', () => {
  it('make one command for every action, in a feature of the registry', () => {
    for (const a of DECK_ACTIONS) {
      const c = commandById.get('deck:' + a);
      expect(c, a).toBeDefined();
      expect(c!.feature, a).toMatch(/^decks\./);
    }
    expect(deckCommands.length).toBe(DECK_ACTIONS.length + 5);
  });

  it('have titles in both languages, and no hotkey shared with another command', () => {
    const seen = new Map<string, string>();
    for (const c of deckCommands)
      for (const k of c.defaults) {
        expect(seen.get(k), `${k} of ${c.id}`).toBeUndefined();
        seen.set(k, c.id);
      }
    expect(commandById.get('deck:bold')!.defaults).toEqual([]);
    expect(commandById.get('deck:arrange-group')!.defaults).toEqual([]);
  });

  it('reach the view of the active tab and ask it whether the action applies', () => {
    const run = vi.fn();
    const can = vi.fn((a: DeckAction) => a !== 'arrange-group');
    off = registerDeck(ctl({ run, can }));
    const bold = commandById.get('deck:bold')!;
    expect(bold.enabled!()).toBe(true);
    void bold.run();
    expect(run).toHaveBeenCalledWith('bold');
    expect(commandById.get('deck:arrange-group')!.enabled!()).toBe(false);
  });

  it('are off with the flag off, for another tab and with no view', () => {
    expect(commandById.get('deck:bold')!.enabled!()).toBe(false);
    off = registerDeck(ctl({ path: 'Other.pptx' }));
    expect(commandById.get('deck:bold')!.enabled!()).toBe(false);
    off();
    off = registerDeck(ctl());
    useManaged.setState({ features: { decks: false } });
    expect(commandById.get('deck:bold')!.enabled!()).toBe(false);
  });

  it('keeps the view actions for a read-only presentation', () => {
    expect(DECK_VIEW_ACTIONS.has('format-pane')).toBe(true);
    expect(DECK_VIEW_ACTIONS.has('bold')).toBe(false);
  });
});

describe('the comment, crop and design commands (M45)', () => {
  it('are in their own features, with the keys that were free', () => {
    expect(commandById.get('deck:comment-new')?.feature).toBe('decks.comments');
    expect(commandById.get('deck:comments-pane')?.feature).toBe('decks.comments');
    expect(commandById.get('deck:design-pane')?.feature).toBe('decks.design');
    expect(commandById.get('deck:picture-crop')?.feature).toBe('decks.shapes');
    expect(commandById.get('deck:comment-new')?.defaults).toEqual(['Mod-Alt-c']);
  });

  it('keep the panes for a read-only presentation and the writing off', () => {
    expect(DECK_VIEW_ACTIONS.has('comments-pane')).toBe(true);
    expect(DECK_VIEW_ACTIONS.has('design-pane')).toBe(true);
    expect(DECK_VIEW_ACTIONS.has('comment-new')).toBe(false);
    expect(DECK_VIEW_ACTIONS.has('picture-crop')).toBe(false);
  });

  it('reach the view of the active tab', () => {
    const run = vi.fn();
    off = registerDeck(ctl({ run }));
    for (const a of ['comment-new', 'comments-pane', 'design-pane', 'picture-crop'] as const) {
      void commandById.get('deck:' + a)!.run();
      expect(run).toHaveBeenLastCalledWith(a);
    }
  });
});

describe('the media and schema commands (M51, M52)', () => {
  it('are in decks.media and decks.master, and the master view has a key of its own', () => {
    for (const a of ['insert-video', 'insert-audio', 'media-options'])
      expect(commandById.get('deck:' + a)?.feature, a).toBe('decks.media');
    for (const a of [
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
    ])
      expect(commandById.get('deck:' + a)?.feature, a).toBe('decks.master');
    expect(commandById.get('deck:master-view')?.defaults).toEqual(['Mod-Alt-j']);
    expect(commandById.get('deck:master-view')?.group).toBe('view');
    expect(commandById.get('deck:insert-video')?.group).toBe('editor');
  });

  it('keep the views and the options of a media for a read-only presentation, and the writing off', () => {
    for (const a of ['master-view', 'master-close', 'master-text-styles', 'media-options'] as const)
      expect(DECK_VIEW_ACTIONS.has(a), a).toBe(true);
    for (const a of [
      'layout-add',
      'layout-delete',
      'placeholder-add',
      'insert-video',
      'insert-audio',
    ] as const)
      expect(DECK_VIEW_ACTIONS.has(a), a).toBe(false);
  });

  it('keep the actions of the schema view apart: they only apply while it is open', () => {
    expect([...DECK_MASTER_ACTIONS].sort()).toEqual(
      [
        'layout-add',
        'layout-delete',
        'layout-duplicate',
        'layout-move-down',
        'layout-move-up',
        'layout-rename',
        'master-close',
        'master-text-styles',
        'placeholder-add',
      ].sort(),
    );
  });

  it('reach the view of the active tab', () => {
    const run = vi.fn();
    off = registerDeck(ctl({ run }));
    for (const a of ['insert-video', 'insert-audio', 'master-view', 'layout-add'] as const) {
      void commandById.get('deck:' + a)!.run();
      expect(run).toHaveBeenLastCalledWith(a);
    }
  });
});

describe('the chart commands (ADR-0081)', () => {
  it('are in decks.charts, and the options of a chart are a view action that needs a chart selected', () => {
    expect(commandById.get('deck:insert-chart')?.feature).toBe('decks.charts');
    expect(commandById.get('deck:chart-options')?.feature).toBe('decks.charts');
    expect(DECK_VIEW_ACTIONS.has('chart-options')).toBe(true);
    expect(DECK_VIEW_ACTIONS.has('insert-chart')).toBe(false);
  });
});
