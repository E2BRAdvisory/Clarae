// Types shared by the four office editors (sheet, document, slide deck, technical drawing; ADR-0074).

/** The kinds of OfficeAPI.Blank. */
export type OfficeKind = 'sheet' | 'textdoc' | 'deck' | 'cad';

/** What a search looks for (the same for every editor). */
export interface FindQuery {
  text: string;
  matchCase: boolean;
  wholeWord: boolean;
  regex: boolean;
}

/** The outcome of a search: how many matches and which one is current (0-based, -1 for none). */
export interface FindResult {
  count: number;
  current: number;
}

/** Search and replace in the document in front; an editor without it leaves `find` out. */
export interface OfficeFind {
  search(q: FindQuery): Promise<FindResult>;
  /** Moves to the next (previous) match; may report the new position, which the bar then shows. */
  next(): void | FindResult;
  prev(): void | FindResult;
  /** Replaces the current match, or all of them; resolves the number of replacements. */
  replace(replacement: string, all: boolean): Promise<number>;
}

/** A comment of the margin, as the comments pane shows it (the editor keeps the anchors). */
export interface OfficeComment {
  id: string;
  author: string;
  initials?: string;
  /** ISO date-time. */
  date?: string;
  /** Plain text, a newline between paragraphs. */
  text: string;
  /** The comment this one replies to (a reply has no anchor of its own). */
  parentId?: string;
  /** A resolved comment. */
  done?: boolean;
}

/** What a toolbar or pane needs to know about the selection (the keys are the editor's own). */
export type OfficeSelectionInfo = Readonly<Record<string, string | number | boolean | undefined>>;
