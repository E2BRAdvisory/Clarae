// The undo stack of the deck editor (ADR-0077). A command knows how to apply and revert itself;
// commands with the same `mergeKey` executed within MERGE_MS of each other fold into one step, so a
// drag, a run of arrow keys or a burst of typing is a single undo.

/** Window in which commands with the same key become one step. */
export const MERGE_MS = 400;
const LIMIT = 200;

export interface Command<S> {
  label: string;
  mergeKey?: string | undefined;
  /** What to show when the command is undone or redone (a slide id). */
  focus?: string | undefined;
  apply(state: S): S;
  revert(state: S): S;
  /** Set on commands that hold the states before and after (see snapshotCommand). */
  snapshot?: { before: S; after: S };
  /** Folds this command into the one before it; null when the two cannot be folded that way. */
  mergeInto?(prev: Command<S>): Command<S> | null;
  /** The same command with the states it holds mapped (ids the core renumbered). */
  remap?(fn: (s: S) => S): Command<S>;
}

/**
 * A command made of the state before and after. Folding two keeps the first's before and the last's
 * after, so the cost of a long drag does not grow with its length.
 */
export function snapshotCommand<S>(
  label: string,
  before: S,
  after: S,
  opts: { mergeKey?: string | undefined; focus?: string | undefined } = {},
): Command<S> {
  return {
    label,
    ...opts,
    apply: () => after,
    revert: () => before,
    snapshot: { before, after },
    mergeInto: (prev) =>
      prev.snapshot ? snapshotCommand(label, prev.snapshot.before, after, opts) : null,
    remap: (fn) => snapshotCommand(label, fn(before), fn(after), opts),
  };
}

interface Entry<S> {
  cmd: Command<S>;
  at: number;
}

export class CommandStack<S> {
  private done: Entry<S>[] = [];
  private undone: Entry<S>[] = [];

  constructor(private readonly now: () => number = Date.now) {}

  get canUndo(): boolean {
    return this.done.length > 0;
  }
  get canRedo(): boolean {
    return this.undone.length > 0;
  }
  get undoLabel(): string {
    return this.done.at(-1)?.cmd.label ?? '';
  }
  get redoLabel(): string {
    return this.undone.at(-1)?.cmd.label ?? '';
  }
  /** The merge key of the last step (a drag, a burst of typing): what folds into it, if anything does. */
  get undoMergeKey(): string {
    return this.done.at(-1)?.cmd.mergeKey ?? '';
  }

  /** Applies a command to `state` and records it; returns the new state. */
  execute(cmd: Command<S>, state: S): S {
    const next = cmd.apply(state);
    const t = this.now();
    const top = this.done.at(-1);
    this.undone = [];
    if (top && cmd.mergeKey && top.cmd.mergeKey === cmd.mergeKey && t - top.at <= MERGE_MS) {
      const merged = cmd.mergeInto?.(top.cmd) ?? compose(top.cmd, cmd);
      this.done[this.done.length - 1] = { cmd: merged, at: t };
    } else {
      this.done.push({ cmd, at: t });
      if (this.done.length > LIMIT) this.done.shift();
    }
    return next;
  }

  undo(state: S): { state: S; cmd: Command<S> } | null {
    const e = this.done.pop();
    if (!e) return null;
    this.undone.push(e);
    this.seal();
    return { state: e.cmd.revert(state), cmd: e.cmd };
  }

  redo(state: S): { state: S; cmd: Command<S> } | null {
    const e = this.undone.pop();
    if (!e) return null;
    this.done.push(e);
    this.seal();
    return { state: e.cmd.apply(state), cmd: e.cmd };
  }

  clear(): void {
    this.done = [];
    this.undone = [];
  }

  /** Maps the states the commands hold (after the core renumbered ids at a save). */
  remap(fn: (s: S) => S): void {
    const map = (list: Entry<S>[]): Entry<S>[] =>
      list.map((e) => (e.cmd.remap ? { ...e, cmd: e.cmd.remap(fn) } : e));
    this.done = map(this.done);
    this.undone = map(this.undone);
  }

  // After an undo or redo the next command starts a step of its own, however soon it comes.
  private seal(): void {
    const top = this.done.at(-1);
    if (top) top.at = Number.NEGATIVE_INFINITY;
  }
}

function compose<S>(first: Command<S>, second: Command<S>): Command<S> {
  return {
    label: second.label,
    mergeKey: second.mergeKey,
    focus: second.focus,
    apply: (s) => second.apply(first.apply(s)),
    revert: (s) => first.revert(second.revert(s)),
  };
}
