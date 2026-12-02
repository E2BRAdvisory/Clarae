// Shapes returned by BasesAPI (Go: internal/bases + app/bindings_bases.go), as plain data.

export interface BaseCell {
  /** Value kind: text, number, checkbox, date, datetime, list, link, duration, null, error. */
  k: string;
  v?: unknown;
  e?: string;
}

export interface BaseColumn {
  id: string;
  /** Frontmatter key (note properties only). */
  key: string;
  name: string;
  kind: string;
  editable: boolean;
  formula: boolean;
}

export interface BaseRow {
  path: string;
  hash: string;
  cells: BaseCell[];
}

export interface BaseGroup {
  key: BaseCell;
  start: number;
  count: number;
}

/** The options of a kanban view (ADR-0072); mirrors bases.KanbanOptions in Go. */
export interface KanbanOptions {
  columns: string[];
  priority: string;
  due: string;
  statusChanged: string;
  order: string;
  /** The property holding the progress of a task, 0–100. */
  progress: string;
  meta: string[];
  dueWarnDays: number;
  doneColumns: string[];
  doneCutoffDays: number;
}

export interface BaseResult {
  view: string;
  type: string;
  /** The property the rows are grouped by. */
  groupBy?: string;
  kanban?: KanbanOptions;
  columns: BaseColumn[];
  rows: BaseRow[];
  groups: BaseGroup[];
  total: number;
  summaries: BaseCell[];
  notices: string[];
}

export interface BaseChip {
  text: string;
  /** A plain expression of the top-level "and" list: the UI may remove it. */
  simple: boolean;
  index: number;
  error?: string;
}

export interface SortSpec {
  property: string;
  direction: 'ASC' | 'DESC';
}

export interface BaseViewInfo {
  name: string;
  type: string;
  supported: boolean;
  notice: string;
  order: string[];
  sort: SortSpec[];
  groupBy: SortSpec | null;
  limit: number;
  filters: BaseChip[];
  baseFilters: BaseChip[];
  kanban?: KanbanOptions | null;
}

export interface BaseFormula {
  name: string;
  expr: string;
  error: string;
}

/** A range of lines, 1-based and inclusive (bases.LineRange in Go). */
export interface LineRange {
  from: number;
  to: number;
}

export interface BaseInfo {
  path: string;
  hash: string;
  parseError: string;
  views: BaseViewInfo[];
  formulas: BaseFormula[];
  notices: string[];
  /** A kanban created by the app: its marker and system filters belong to the core (ADR-0072). */
  managed: boolean;
  /** The two system filters of a managed kanban (shown locked, never edited). */
  systemFilters: string[];
  /** The lines of the YAML the editor locks (marker and system filters). */
  protectedLines: LineRange[];
}

/** Changes to one view; mirrors bases.ViewPatch in Go. */
export interface ViewPatch {
  order?: string[];
  sort?: SortSpec[];
  groupBy?: SortSpec;
  clearGroupBy?: boolean;
  limit?: number;
  addFilter?: string;
  removeFilter?: number;
  renameView?: string;
  setDisplayFor?: string;
  displayName?: string;
  kanban?: KanbanOptions;
  /** Removes a global filter by its index in filters.and (never a system filter). */
  removeBaseFilter?: number;
  /** Changes the layout of the view: table, cards, list or kanban. */
  setType?: ViewType;
  /** Replaces the filters of the view (an expression or a tree; empty removes them). */
  setFilters?: FilterSpec;
}

/** The layouts a view can have (bases.SupportedViewTypes in Go). */
export type ViewType = 'table' | 'cards' | 'list' | 'kanban';

/** A filter as the core takes it: one expression, or a group of conditions. */
export type FilterSpec = string | { op: 'and' | 'or' | 'not'; children: FilterSpec[] };

/** Changes to the base as a whole; mirrors bases.BasePatch in Go (one view operation per patch). */
export interface BasePatch {
  /** Appends a view: its index is the number of views before the patch. */
  addView?: { type: ViewType; name: string };
  removeView?: number;
  /** Inserts a copy of the view right after it. */
  duplicateView?: number;
  setBaseFilters?: FilterSpec;
}
