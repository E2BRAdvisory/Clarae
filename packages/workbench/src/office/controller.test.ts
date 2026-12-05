import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { useAppStore } from '../state/store';
import { emptyLayout } from '../workspace/layout';
import {
  activeOffice,
  officeVersion,
  registerOffice,
  subscribeOffice,
  type OfficeController,
} from './controller';

const view = (path: string, kind: OfficeController['kind'] = 'sheet'): OfficeController => ({
  kind,
  path,
  readOnly: () => false,
  canUndo: () => true,
  canRedo: () => false,
  undo: vi.fn(),
  redo: vi.fn(),
});

const offs: (() => void)[] = [];
const reg = (c: OfficeController): OfficeController => {
  offs.push(registerOffice(c));
  return c;
};

beforeEach(() => useAppStore.setState({ layout: emptyLayout() }));
afterEach(() => offs.splice(0).forEach((f) => f()));

describe('office controller', () => {
  it('reaches the view of the active tab, never one in the background', () => {
    const a = reg(view('A.xlsx'));
    const b = reg(view('B.docx', 'textdoc'));
    expect(activeOffice()).toBeNull();
    useAppStore.getState().openNote('A.xlsx');
    expect(activeOffice()).toBe(a);
    useAppStore.getState().openNote('B.docx', { newTab: true });
    expect(activeOffice()).toBe(b);
    // asked for another kind: none
    expect(activeOffice('sheet')).toBeNull();
    expect(activeOffice('textdoc')).toBe(b);
  });

  it('forgets a view when it is taken away, and tells the subscribers', () => {
    const l = vi.fn();
    const off = subscribeOffice(l);
    const before = officeVersion();
    const c = view('A.xlsx');
    const unregister = registerOffice(c);
    useAppStore.getState().openNote('A.xlsx');
    expect(activeOffice()).toBe(c);
    unregister();
    expect(activeOffice()).toBeNull();
    expect(l).toHaveBeenCalledTimes(2);
    expect(officeVersion()).toBe(before + 2);
    off();
  });

  it('prefers the latest view of a file (a second pane on the same file)', () => {
    reg(view('A.xlsx'));
    const second = reg(view('A.xlsx'));
    useAppStore.getState().openNote('A.xlsx');
    expect(activeOffice()).toBe(second);
  });
});
