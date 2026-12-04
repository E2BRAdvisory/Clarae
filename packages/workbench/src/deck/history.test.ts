import { describe, expect, it } from 'vitest';
import { CommandStack, MERGE_MS, snapshotCommand, type Command } from './history';

/** Commands over a number: add n, with an optional merge key. */
const add = (n: number, mergeKey?: string): Command<number> => ({
  label: `+${n}`,
  mergeKey,
  apply: (s) => s + n,
  revert: (s) => s - n,
});

function clockStack() {
  let t = 1000;
  const stack = new CommandStack<number>(() => t);
  return { stack, tick: (ms: number) => (t += ms) };
}

describe('CommandStack', () => {
  it('undoes and redoes, and a new command drops the redo branch', () => {
    const { stack } = clockStack();
    let s = stack.execute(add(1), 0);
    s = stack.execute(add(10), s);
    expect(s).toBe(11);
    expect(stack.undoLabel).toBe('+10');
    const u = stack.undo(s);
    expect(u?.state).toBe(1);
    expect(stack.canRedo).toBe(true);
    expect(stack.redo(1)?.state).toBe(11);
    stack.undo(11);
    s = stack.execute(add(100), 1);
    expect(stack.canRedo).toBe(false);
    expect(s).toBe(101);
  });

  it('folds commands with the same key inside the window into one step', () => {
    const { stack, tick } = clockStack();
    let s = stack.execute(add(1, 'drag'), 0);
    tick(MERGE_MS - 1);
    s = stack.execute(add(2, 'drag'), s);
    tick(MERGE_MS - 1); // measured from the last one: the window slides while the gesture goes on
    s = stack.execute(add(3, 'drag'), s);
    expect(s).toBe(6);
    expect(stack.undo(s)?.state).toBe(0);
    expect(stack.canUndo).toBe(false);
  });

  it('keeps steps apart past the window, with another key, or without a key', () => {
    const { stack, tick } = clockStack();
    let s = stack.execute(add(1, 'a'), 0);
    tick(MERGE_MS + 1);
    s = stack.execute(add(2, 'a'), s);
    s = stack.execute(add(4, 'b'), s);
    s = stack.execute(add(8), s);
    s = stack.execute(add(16), s);
    let n = 0;
    while (stack.canUndo) {
      s = stack.undo(s)!.state;
      n++;
    }
    expect(n).toBe(5);
    expect(s).toBe(0);
  });

  it('does not fold a command into one that was undone and redone', () => {
    const { stack } = clockStack();
    let s = stack.execute(add(1, 'k'), 0);
    s = stack.undo(s)!.state;
    s = stack.redo(s)!.state;
    s = stack.execute(add(2, 'k'), s);
    expect(stack.undo(s)?.state).toBe(1);
  });

  it('folds snapshot commands without growing: first before, last after', () => {
    const { stack, tick } = clockStack();
    let s = 0;
    for (let i = 1; i <= 500; i++) {
      tick(10);
      s = stack.execute(snapshotCommand('move', i - 1, i, { mergeKey: 'm' }), s);
    }
    expect(s).toBe(500);
    expect(stack.undo(s)?.state).toBe(0);
    expect(stack.canUndo).toBe(false);
  });

  it('maps the states the commands hold', () => {
    const { stack } = clockStack();
    stack.execute(snapshotCommand('b', 10, 20), stack.execute(snapshotCommand('a', 0, 10), 0));
    stack.remap((n) => n + 1000);
    const u = stack.undo(1020);
    expect(u?.state).toBe(1010);
    expect(stack.undo(1010)?.state).toBe(1000);
  });
});
