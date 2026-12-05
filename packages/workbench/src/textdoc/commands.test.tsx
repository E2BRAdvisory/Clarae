import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { commandById } from '../commands/registry';
import { useManaged } from '../state/managed';
import { useAppStore } from '../state/store';
import { emptyLayout } from '../workspace/layout';
import { TEXTDOC_ACTIONS, activeTextDoc, registerTextDoc, type TextDocAction } from './controller';
import { textdocCommands } from './commands';

let off: (() => void)[] = [];
beforeEach(() => {
  useManaged.setState({ features: { sheets: true, documents: true, decks: true, cad: true } });
  useAppStore.setState({ layout: emptyLayout() });
  useAppStore.getState().openNote('Report.docx');
});
afterEach(() => {
  off.forEach((f) => f());
  off = [];
});

describe('document commands', () => {
  it('has one command per action, under a feature of the registry', () => {
    expect(textdocCommands).toHaveLength(TEXTDOC_ACTIONS.length);
    for (const a of TEXTDOC_ACTIONS) {
      const c = commandById.get('textdoc:' + a);
      expect(c?.feature, a).toMatch(/^documents\./);
    }
    expect(commandById.get('textdoc:export-html')?.feature).toBe('documents.edit');
    expect(commandById.get('textdoc:editable-copy')?.feature).toBe('documents.copy');
    expect(commandById.get('textdoc:style-create')?.feature).toBe('documents.styles');
  });

  it('has the keys of the editor that are free in the registry, and none for the ones the notes already use', () => {
    expect(commandById.get('textdoc:size-up')?.defaults).toEqual(['Mod-Shift->']);
    expect(commandById.get('textdoc:size-down')?.defaults).toEqual(['Mod-Shift-<']);
    expect(commandById.get('textdoc:subscript')?.defaults).toEqual(['Mod-=']);
    expect(commandById.get('textdoc:superscript')?.defaults).toEqual(['Mod-Shift-+']);
    expect(commandById.get('textdoc:bold')?.defaults).toEqual([]);
  });

  it('has the review keys, free in the registry, and a feature for each review command', () => {
    expect(commandById.get('textdoc:comment-new')?.defaults).toEqual(['Mod-Alt-m']);
    expect(commandById.get('textdoc:track-changes')?.defaults).toEqual(['Mod-Alt-r']);
    expect(commandById.get('textdoc:footnote-insert')?.defaults).toEqual(['Mod-Alt-k']);
    expect(commandById.get('textdoc:table-col-wider')?.defaults).toEqual([
      'Mod-Alt-Shift-ArrowRight',
    ]);
    expect(commandById.get('textdoc:comment-new')?.feature).toBe('documents.comments');
    expect(commandById.get('textdoc:review-accept-all')?.feature).toBe('documents.revisions');
    expect(commandById.get('textdoc:endnote-insert')?.feature).toBe('documents.notes');
    expect(commandById.get('textdoc:table-col-narrower')?.feature).toBe('documents.tables');
  });

  it('runs on the registration of the active tab that can, and follows its answer and the flag', () => {
    const run = vi.fn();
    let can = false;
    off.push(registerTextDoc({ path: 'Report.docx', can: (a) => a === 'bold' && can, run }));
    const bold = commandById.get('textdoc:bold')!;
    expect(bold.enabled?.()).toBe(false);
    can = true;
    expect(bold.enabled?.()).toBe(true);
    void bold.run();
    expect(run).toHaveBeenCalledWith('bold');
    expect(commandById.get('textdoc:italic')?.enabled?.()).toBe(false);
    useManaged.setState({ features: { documents: false } });
    expect(bold.enabled?.()).toBe(false);
  });

  it('is not enabled for another tab, and the first registration that can wins', () => {
    const a = vi.fn();
    const b = vi.fn();
    const yes = (): boolean => true;
    const first = { path: 'Report.docx', can: yes, run: a };
    const second = {
      path: 'Report.docx',
      can: (x: TextDocAction) => x !== 'editable-copy',
      run: b,
    };
    off.push(registerTextDoc(first));
    off.push(registerTextDoc(second));
    expect(activeTextDoc('editable-copy')).toBe(first);
    expect(activeTextDoc('bold')).toBe(second);
    useAppStore.getState().openNote('Other.docx', { newTab: true });
    expect(activeTextDoc('bold')).toBeNull();
  });
});
